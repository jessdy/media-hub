package harness

import (
	"encoding/json"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"time"
)

type DSHScheduleRun struct {
	ScheduledAt string `json:"scheduled_at,omitempty"`
	FinishedAt  string `json:"finished_at,omitempty"`
	Status      string `json:"status"`
	Summary     string `json:"summary,omitempty"`
}

type DSHSchedule struct {
	ID          string           `json:"id"`
	Title       string           `json:"title"`
	Kind        string           `json:"kind"`
	Status      string           `json:"status"`
	Source      string           `json:"source,omitempty"`
	AccountID   string           `json:"account_id,omitempty"`
	AccountName string           `json:"account_name,omitempty"`
	Platform    string           `json:"platform,omitempty"`
	ScheduledAt string           `json:"scheduled_at,omitempty"`
	RRule       string           `json:"rrule,omitempty"`
	LastRunAt   string           `json:"last_run_at,omitempty"`
	LastResult  string           `json:"last_result,omitempty"`
	LastSummary string           `json:"last_summary,omitempty"`
	Runs        []DSHScheduleRun `json:"runs,omitempty"`
}

type dshScheduleFile struct {
	Tables struct {
		Tasks map[string]dshScheduleTask `json:"tasks"`
	} `json:"tables"`
}

type dshDelivery struct {
	ScheduledAt     string `json:"scheduledAt"`
	DeliveredAt     string `json:"deliveredAt"`
	TargetSessionID string `json:"targetSessionId"`
}

type dshScheduleTask struct {
	Record struct {
		ID          string `json:"id"`
		Kind        string `json:"kind"`
		Title       string `json:"title"`
		RRule       string `json:"rrule"`
		ScheduledAt string `json:"scheduledAt"`
	} `json:"record"`
	Status          string `json:"status"`
	PendingDelivery *struct {
		TargetSessionID string `json:"targetSessionId"`
	} `json:"pendingDelivery"`
	LastDelivery    *dshDelivery `json:"lastDelivery"`
	DeliveryHistory *struct {
		Records []dshDelivery `json:"records"`
	} `json:"deliveryHistory"`
	Target struct {
		Kind   string `json:"kind"`
		Create struct {
			CWD string `json:"cwd"`
		} `json:"create"`
	} `json:"target"`
}

func (s *Supervisor) ListStudioSchedules() ([]DSHSchedule, error) {
	list, err := s.ListDSHSchedules()
	if err != nil {
		return nil, err
	}
	list = append(list, s.listHostSchedules()...)
	sort.Slice(list, func(i, j int) bool {
		left, _ := time.Parse(time.RFC3339, list[i].ScheduledAt)
		right, _ := time.Parse(time.RFC3339, list[j].ScheduledAt)
		if left.Equal(right) {
			return list[i].Title < list[j].Title
		}
		if left.IsZero() {
			return false
		}
		if right.IsZero() {
			return true
		}
		return left.Before(right)
	})
	return list, nil
}

func (s *Supervisor) ListDSHSchedules() ([]DSHSchedule, error) {
	if s == nil || s.Cfg == nil || strings.TrimSpace(s.Cfg.DSHHome) == "" {
		return []DSHSchedule{}, nil
	}
	path := filepath.Join(s.Cfg.DSHHome, "storages", "schedule.json")
	raw, err := os.ReadFile(path)
	if err != nil {
		if os.IsNotExist(err) {
			return []DSHSchedule{}, nil
		}
		return nil, err
	}
	var file dshScheduleFile
	if err := json.Unmarshal(raw, &file); err != nil {
		return nil, err
	}
	byPath := map[string]AccountWorkspace{}
	byID, _, _ := s.accountIndex()
	for _, acc := range byID {
		if path := strings.TrimSpace(acc.Path); path != "" {
			byPath[filepath.Clean(path)] = acc
		}
	}
	sessions := map[string]scheduleSessionView{}
	out := make([]DSHSchedule, 0, len(file.Tables.Tasks))
	for id, task := range file.Tables.Tasks {
		item := DSHSchedule{
			ID:          firstNonEmpty(task.Record.ID, id),
			Title:       strings.TrimSpace(task.Record.Title),
			Kind:        strings.TrimSpace(task.Record.Kind),
			Status:      strings.TrimSpace(task.Status),
			Source:      "dsh",
			ScheduledAt: strings.TrimSpace(task.Record.ScheduledAt),
			RRule:       strings.TrimSpace(task.Record.RRule),
			Runs:        []DSHScheduleRun{},
		}
		if item.Title == "" {
			item.Title = item.ID
		}
		if acc, ok := byPath[filepath.Clean(task.Target.Create.CWD)]; ok {
			item.AccountID = acc.ID
			item.AccountName = acc.Title
			item.Platform = acc.Platform
		} else if acc, ok := accountFromWorkspaceCWD(task.Target.Create.CWD, byID); ok {
			item.AccountID = acc.ID
			item.AccountName = acc.Title
			item.Platform = acc.Platform
		} else if item.AccountID == "" {
			if acc, ok := matchScheduleAccount(item.Title, byID); ok {
				item.AccountID = acc.ID
				item.AccountName = acc.Title
				item.Platform = acc.Platform
			}
		}
		item.Runs = s.scheduleRuns(task, sessions)
		if n := len(item.Runs); n > 0 {
			last := item.Runs[0]
			item.LastRunAt = firstNonEmpty(last.FinishedAt, last.ScheduledAt)
			item.LastResult = last.Status
			item.LastSummary = last.Summary
		} else {
			item.LastResult = "none"
		}
		out = append(out, item)
	}
	sort.Slice(out, func(i, j int) bool {
		left, _ := time.Parse(time.RFC3339, out[i].ScheduledAt)
		right, _ := time.Parse(time.RFC3339, out[j].ScheduledAt)
		if left.Equal(right) {
			return out[i].Title < out[j].Title
		}
		return left.After(right)
	})
	return out, nil
}

func accountFromWorkspaceCWD(cwd string, byID map[string]AccountWorkspace) (AccountWorkspace, bool) {
	cwd = filepath.Clean(strings.TrimSpace(cwd))
	if cwd == "" || cwd == "." {
		return AccountWorkspace{}, false
	}
	parts := strings.Split(cwd, string(os.PathSeparator))
	for i := 0; i < len(parts)-1; i++ {
		if parts[i] != accountWorkspaceDir {
			continue
		}
		if acc, ok := byID[parts[i+1]]; ok {
			return acc, true
		}
	}
	return AccountWorkspace{}, false
}

func matchScheduleAccount(title string, byID map[string]AccountWorkspace) (AccountWorkspace, bool) {
	title = strings.TrimSpace(title)
	if title == "" {
		return AccountWorkspace{}, false
	}
	var matched AccountWorkspace
	found := false
	for _, acc := range byID {
		name := strings.TrimSpace(acc.Title)
		stem := name
		if i := strings.Index(name, "【"); i > 0 {
			stem = strings.TrimSpace(name[:i])
		}
		if name == "" || (!strings.Contains(title, name) && (stem == "" || !strings.Contains(title, stem))) {
			continue
		}
		if found && len(name) <= len(matched.Title) {
			continue
		}
		matched = acc
		found = true
	}
	return matched, found
}
