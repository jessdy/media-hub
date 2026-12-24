package harness

import (
	"bufio"
	"bytes"
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"time"
)

func (s *Supervisor) listHostSchedules() []DSHSchedule {
	if s == nil || s.Cfg == nil || strings.TrimSpace(s.Cfg.DSHWorkspace) == "" {
		return nil
	}
	accountsRoot := filepath.Join(s.Cfg.DSHWorkspace, accountWorkspaceDir)
	byID, _, _ := s.accountIndex()
	var out []DSHSchedule
	_ = filepath.WalkDir(accountsRoot, func(path string, d os.DirEntry, err error) error {
		if err != nil {
			return nil
		}
		if d.IsDir() {
			if path != accountsRoot && skipStudioDir(d.Name()) {
				return filepath.SkipDir
			}
			return nil
		}
		if !strings.HasSuffix(d.Name(), ".timer") {
			return nil
		}
		item, ok := readHostTimer(path)
		if !ok {
			return nil
		}
		accountID := accountIDFromWorkspacePath(accountsRoot, path)
		if acc, exists := byID[accountID]; exists {
			item.AccountID = acc.ID
			item.AccountName = acc.Title
			item.Platform = acc.Platform
		} else if accountID != "" {
			item.AccountID = accountID
		}
		fillHostTimerRuntime(&item)
		out = append(out, item)
		return nil
	})
	return out
}

func readHostTimer(path string) (DSHSchedule, bool) {
	raw, err := os.ReadFile(path)
	if err != nil {
		return DSHSchedule{}, false
	}
	unit := strings.TrimSuffix(filepath.Base(path), ".timer")
	item := DSHSchedule{
		ID:         "host:" + unit,
		Title:      unit,
		Kind:       "timer",
		Status:     "active",
		Source:     "host",
		LastResult: "none",
		Runs:       []DSHScheduleRun{},
	}
	section := ""
	scanner := bufio.NewScanner(bytes.NewReader(raw))
	for scanner.Scan() {
		line := strings.TrimSpace(scanner.Text())
		if line == "" || strings.HasPrefix(line, "#") || strings.HasPrefix(line, ";") {
			continue
		}
		if strings.HasPrefix(line, "[") && strings.HasSuffix(line, "]") {
			section = strings.TrimSuffix(strings.TrimPrefix(line, "["), "]")
			continue
		}
		key, value, ok := strings.Cut(line, "=")
		if !ok {
			continue
		}
		key = strings.TrimSpace(key)
		value = strings.TrimSpace(value)
		switch {
		case section == "Unit" && key == "Description" && value != "":
			item.Title = value
		case section == "Timer" && key == "OnCalendar" && value != "":
			item.RRule = value
		}
	}
	return item, true
}

func fillHostTimerRuntime(item *DSHSchedule) {
	if item == nil {
		return
	}
	unit := strings.TrimPrefix(item.ID, "host:")
	if unit == "" || unit == item.ID {
		return
	}
	timer := unit + ".timer"
	service := unit + ".service"
	if props, err := systemctlShow(timer, "ActiveState", "NextElapseUSecRealtime", "LastTriggerUSec", "Description"); err == nil {
		if props["ActiveState"] != "" && props["ActiveState"] != "active" {
			item.Status = props["ActiveState"]
		}
		if title := strings.TrimSpace(props["Description"]); title != "" && item.Title == unit {
			item.Title = title
		}
		if next := parseSystemdTime(props["NextElapseUSecRealtime"]); !next.IsZero() {
			item.ScheduledAt = next.Format(time.RFC3339)
		}
		if last := parseSystemdTime(props["LastTriggerUSec"]); !last.IsZero() {
			item.LastRunAt = last.Format(time.RFC3339)
		}
	}
	if props, err := systemctlShow(service, "Result", "ExecMainStatus", "ExecMainStartTimestamp", "ExecMainExitTimestamp", "ActiveState"); err == nil {
		if props["ActiveState"] == "activating" || props["ActiveState"] == "active" {
			item.LastResult = "running"
			item.LastSummary = "正在执行"
		} else if item.LastRunAt != "" {
			item.LastResult, item.LastSummary = hostServiceResult(props["Result"], props["ExecMainStatus"])
		}
		if finished := parseSystemdTime(props["ExecMainExitTimestamp"]); !finished.IsZero() {
			item.LastRunAt = finished.Format(time.RFC3339)
		}
	}
	item.Runs = hostTimerRuns(service)
	if len(item.Runs) > 0 {
		last := item.Runs[0]
		item.LastRunAt = firstNonEmpty(last.FinishedAt, last.ScheduledAt, item.LastRunAt)
		item.LastResult = last.Status
		item.LastSummary = last.Summary
	} else if item.LastResult == "" {
		item.LastResult = "none"
	}
}

func hostServiceResult(result, status string) (string, string) {
	if result == "success" || status == "0" {
		return "success", "执行成功"
	}
	if result == "" && status == "" {
		return "unknown", "已触发"
	}
	if result != "" {
		return "failed", "执行失败：" + result
	}
	return "failed", "执行失败"
}

func hostTimerRuns(service string) []DSHScheduleRun {
	if _, err := exec.LookPath("journalctl"); err != nil {
		return nil
	}
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancel()
	cmd := exec.CommandContext(ctx, "journalctl", "-u", service, "--since", "14 days ago", "-o", "short-iso", "--no-pager")
	raw, err := cmd.Output()
	if err != nil {
		return nil
	}
	var runs []DSHScheduleRun
	var started string
	scanner := bufio.NewScanner(bytes.NewReader(raw))
	for scanner.Scan() {
		line := scanner.Text()
		stamp, message, ok := splitJournalLine(line)
		if !ok {
			continue
		}
		switch {
		case strings.Contains(message, "Starting "+service) || strings.Contains(message, "Started "+service):
			started = stamp
		case strings.Contains(message, "Finished "+service):
			runs = append(runs, DSHScheduleRun{
				ScheduledAt: started,
				FinishedAt:  stamp,
				Status:      "success",
				Summary:     "执行成功",
			})
			started = ""
		case strings.Contains(message, "Failed with result") || strings.Contains(message, service+": Failed"):
			runs = append(runs, DSHScheduleRun{
				ScheduledAt: started,
				FinishedAt:  stamp,
				Status:      "failed",
				Summary:     "执行失败",
			})
			started = ""
		}
	}
	for i, j := 0, len(runs)-1; i < j; i, j = i+1, j-1 {
		runs[i], runs[j] = runs[j], runs[i]
	}
	if len(runs) > 20 {
		runs = runs[:20]
	}
	return runs
}

func splitJournalLine(line string) (string, string, bool) {
	line = strings.TrimSpace(line)
	if line == "" {
		return "", "", false
	}
	stamp, rest, ok := strings.Cut(line, " ")
	if !ok {
		return "", "", false
	}
	if _, err := time.Parse(time.RFC3339, stamp); err != nil {
		if _, err := time.Parse("2006-01-02T15:04:05-0700", stamp); err != nil {
			return "", "", false
		}
	}
	_, message, ok := strings.Cut(rest, ": ")
	if !ok {
		message = rest
	}
	return stamp, message, true
}

func systemctlShow(unit string, keys ...string) (map[string]string, error) {
	if _, err := exec.LookPath("systemctl"); err != nil {
		return nil, err
	}
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancel()
	args := []string{"show", unit, "--no-pager"}
	for _, key := range keys {
		args = append(args, "-p", key)
	}
	cmd := exec.CommandContext(ctx, "systemctl", args...)
	raw, err := cmd.Output()
	if err != nil {
		return nil, err
	}
	out := map[string]string{}
	scanner := bufio.NewScanner(bytes.NewReader(raw))
	for scanner.Scan() {
		key, value, ok := strings.Cut(scanner.Text(), "=")
		if ok {
			out[key] = value
		}
	}
	return out, nil
}

func parseSystemdTime(raw string) time.Time {
	raw = strings.TrimSpace(raw)
	if raw == "" || raw == "n/a" {
		return time.Time{}
	}
	if t, err := time.Parse(time.RFC3339, raw); err == nil {
		return t
	}
	loc := time.Local
	if strings.HasSuffix(raw, " CST") {
		if shanghai, err := time.LoadLocation("Asia/Shanghai"); err == nil {
			loc = shanghai
		}
		raw = strings.TrimSuffix(raw, " CST")
		if t, err := time.ParseInLocation("Mon 2006-01-02 15:04:05", raw, loc); err == nil {
			return t
		}
	}
	if t, err := time.ParseInLocation("Mon 2006-01-02 15:04:05 MST", strings.TrimSpace(raw), loc); err == nil {
		return t
	}
	return time.Time{}
}
