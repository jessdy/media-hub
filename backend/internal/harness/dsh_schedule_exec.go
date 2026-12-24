package harness

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"unicode/utf8"
)

type scheduleSessionView struct {
	Open  bool
	Turns []string
}

type scheduleSessionFile struct {
	Record struct {
		Rows struct {
			TurnBoundary struct {
				Val struct {
					OpenTurnStartSeq *int `json:"openTurnStartSeq"`
				} `json:"val"`
			} `json:"turnBoundary"`
			TurnOutline struct {
				Val struct {
					Turns []struct {
						Response string `json:"response"`
					} `json:"turns"`
				} `json:"val"`
			} `json:"turnOutline"`
		} `json:"rows"`
	} `json:"record"`
}

func (s *Supervisor) scheduleRuns(task dshScheduleTask, sessions map[string]scheduleSessionView) []DSHScheduleRun {
	deliveries := scheduleDeliveries(task)
	if len(deliveries) == 0 && task.PendingDelivery == nil {
		return []DSHScheduleRun{}
	}
	bySession := map[string][]int{}
	for i, delivery := range deliveries {
		sid := strings.TrimSpace(delivery.TargetSessionID)
		bySession[sid] = append(bySession[sid], i)
	}
	runs := make([]DSHScheduleRun, 0, len(deliveries)+1)
	for i, delivery := range deliveries {
		run := DSHScheduleRun{
			ScheduledAt: strings.TrimSpace(delivery.ScheduledAt),
			FinishedAt:  strings.TrimSpace(delivery.DeliveredAt),
			Status:      "delivered",
			Summary:     "已触发，等待执行结果",
		}
		sid := strings.TrimSpace(delivery.TargetSessionID)
		view := s.scheduleSession(sid, sessions)
		indexes := bySession[sid]
		latestForSession := len(indexes) > 0 && indexes[len(indexes)-1] == i
		if view.Open && latestForSession && i == len(deliveries)-1 {
			run.Status = "running"
			run.Summary = "正在执行"
			runs = append(runs, run)
			continue
		}
		if response, ok := matchScheduleTurn(view.Turns, indexes, i); ok && strings.TrimSpace(response) != "" {
			run.Status, run.Summary = classifyScheduleResponse(response)
		} else if latestForSession && len(view.Turns) > 0 && strings.TrimSpace(view.Turns[len(view.Turns)-1]) != "" {
			run.Status, run.Summary = classifyScheduleResponse(view.Turns[len(view.Turns)-1])
		}
		runs = append(runs, run)
	}
	if task.PendingDelivery != nil && (len(runs) == 0 || runs[len(runs)-1].Status != "running") {
		runs = append(runs, DSHScheduleRun{
			Status:  "running",
			Summary: "已排队，等待执行",
		})
	}
	for i, j := 0, len(runs)-1; i < j; i, j = i+1, j-1 {
		runs[i], runs[j] = runs[j], runs[i]
	}
	return runs
}

func scheduleDeliveries(task dshScheduleTask) []dshDelivery {
	if task.DeliveryHistory != nil && len(task.DeliveryHistory.Records) > 0 {
		return task.DeliveryHistory.Records
	}
	if task.LastDelivery != nil {
		return []dshDelivery{*task.LastDelivery}
	}
	return nil
}

func matchScheduleTurn(turns []string, indexes []int, deliveryIndex int) (string, bool) {
	if len(turns) == 0 || len(turns) != len(indexes) {
		return "", false
	}
	for i, idx := range indexes {
		if idx == deliveryIndex {
			return turns[i], true
		}
	}
	return "", false
}

func (s *Supervisor) scheduleSession(sessionID string, cache map[string]scheduleSessionView) scheduleSessionView {
	sessionID = strings.TrimSpace(sessionID)
	if sessionID == "" || s == nil || s.Cfg == nil {
		return scheduleSessionView{}
	}
	if view, ok := cache[sessionID]; ok {
		return view
	}
	path := filepath.Join(s.Cfg.DSHHome, "storages", "session_projcache", "sessions", sessionID+".json")
	raw, err := os.ReadFile(path)
	if err != nil {
		cache[sessionID] = scheduleSessionView{}
		return scheduleSessionView{}
	}
	var file scheduleSessionFile
	if err := json.Unmarshal(raw, &file); err != nil {
		cache[sessionID] = scheduleSessionView{}
		return scheduleSessionView{}
	}
	view := scheduleSessionView{Open: file.Record.Rows.TurnBoundary.Val.OpenTurnStartSeq != nil}
	for _, turn := range file.Record.Rows.TurnOutline.Val.Turns {
		view.Turns = append(view.Turns, turn.Response)
	}
	cache[sessionID] = view
	return view
}

func classifyScheduleResponse(response string) (string, string) {
	text := strings.TrimSpace(response)
	summary := scheduleSummary(text)
	if text == "" {
		return "completed", "已完成"
	}
	lower := strings.ToLower(text)
	for _, mark := range []string{"未发表", "阻塞", "失败", "aborted", "未完成", "没有发出", "发布失败"} {
		if strings.Contains(text, mark) || strings.Contains(lower, mark) {
			return "failed", summary
		}
	}
	for _, mark := range []string{"未发布", "未选题", "待命"} {
		if strings.Contains(text, mark) {
			return "skipped", summary
		}
	}
	for _, mark := range []string{"published", "已发表", "视为成功", "发布成功", "正式发表完成"} {
		if strings.Contains(lower, mark) || strings.Contains(text, mark) {
			return "success", summary
		}
	}
	return "completed", summary
}

func scheduleSummary(text string) string {
	text = strings.TrimSpace(text)
	if text == "" {
		return ""
	}
	text = strings.ReplaceAll(text, "\n", " ")
	text = strings.Join(strings.Fields(text), " ")
	const limit = 72
	if utf8.RuneCountInString(text) <= limit {
		return text
	}
	runes := []rune(text)
	return string(runes[:limit]) + "…"
}
