package harness

import (
	"encoding/json"
	"os"
	"path/filepath"
	"testing"

	"media-hub/internal/config"
)

func TestListDSHSchedulesReadsActiveTasks(t *testing.T) {
	home := t.TempDir()
	workspace := t.TempDir()
	accountID := "0ac48557-50e3-4aaa-b005-6aaccfd223da"
	accountPath := filepath.Join(workspace, "accounts", accountID)
	catalog := accountWorkspaceCatalog{Accounts: []AccountWorkspace{{
		ID: accountID, Platform: "wechat_mp", Title: "生财佑道", Path: accountPath,
	}}}
	raw, err := json.Marshal(catalog)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(home, accountWorkspaceFile), raw, 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(filepath.Join(home, "storages"), 0o700); err != nil {
		t.Fatal(err)
	}
	schedule := `{
	  "tables": {
	    "tasks": {
	      "schedule-daily": {
	        "record": {
	          "id": "schedule-daily",
	          "kind": "daily",
	          "title": "每日5点·生财佑道公众号爆文自动化",
	          "scheduledAt": "2026-12-22T21:00:00.000Z"
	        },
	        "status": "active",
	        "target": {"kind": "new", "create": {"cwd": "` + accountPath + `"}}
	      },
	      "schedule-xhs": {
	        "record": {
	          "id": "schedule-xhs",
	          "kind": "rrule",
	          "title": "馋老裴日更发布",
	          "rrule": "FREQ=DAILY",
	          "scheduledAt": "2026-12-22T03:30:00.000Z"
	        },
	        "status": "active",
	        "target": {"kind": "session"}
	      }
	    }
	  }
	}`
	if err := os.WriteFile(filepath.Join(home, "storages", "schedule.json"), []byte(schedule), 0o600); err != nil {
		t.Fatal(err)
	}

	xhsID := "2c68c3e4-a3b7-4e5a-aa3c-8e2ecfdbddff"
	catalog.Accounts = append(catalog.Accounts, AccountWorkspace{
		ID: xhsID, Platform: "xhs", Title: "馋老裴【养身版】", Path: filepath.Join(workspace, "accounts", xhsID),
	})
	raw, _ = json.Marshal(catalog)
	if err := os.WriteFile(filepath.Join(home, accountWorkspaceFile), raw, 0o600); err != nil {
		t.Fatal(err)
	}

	s := &Supervisor{Cfg: &config.Config{DSHEnabled: true, DSHHome: home, DSHWorkspace: workspace}}
	list, err := s.ListDSHSchedules()
	if err != nil {
		t.Fatal(err)
	}
	if len(list) != 2 {
		t.Fatalf("list=%+v", list)
	}
	byID := map[string]DSHSchedule{}
	for _, item := range list {
		byID[item.ID] = item
	}
	daily := byID["schedule-daily"]
	if daily.AccountName != "生财佑道" || daily.Status != "active" || daily.Kind != "daily" {
		t.Fatalf("daily=%+v", daily)
	}
	xhs := byID["schedule-xhs"]
	if xhs.AccountName != "馋老裴【养身版】" || xhs.Platform != "xhs" {
		t.Fatalf("xhs=%+v", xhs)
	}
	if daily.LastResult != "none" || len(daily.Runs) != 0 {
		t.Fatalf("daily runs=%+v", daily)
	}
}

func TestListDSHSchedulesReadsExecutionHistory(t *testing.T) {
	home := t.TempDir()
	workspace := t.TempDir()
	accountID := "2c68c3e4-a3b7-4e5a-aa3c-8e2ecfdbddff"
	accountPath := filepath.Join(workspace, "accounts", accountID)
	catalog := accountWorkspaceCatalog{Accounts: []AccountWorkspace{{
		ID: accountID, Platform: "xhs", Title: "馋老裴【养身版】", Path: accountPath,
	}}}
	raw, err := json.Marshal(catalog)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(filepath.Join(home, "storages", "session_projcache", "sessions"), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(home, accountWorkspaceFile), raw, 0o600); err != nil {
		t.Fatal(err)
	}
	sessionID := "session-schedule-run"
	schedule := `{
	  "tables": {
	    "tasks": {
	      "schedule-xhs": {
	        "record": {
	          "id": "schedule-xhs",
	          "kind": "rrule",
	          "title": "馋老裴日更发布",
	          "scheduledAt": "2026-12-22T08:30:00.000Z"
	        },
	        "status": "active",
	        "target": {"kind": "session"},
	        "deliveryHistory": {
	          "records": [
	            {"scheduledAt": "2026-12-21T03:30:00.000Z", "deliveredAt": "2026-12-21T03:30:00.112Z", "targetSessionId": "session-schedule-run"},
	            {"scheduledAt": "2026-12-22T03:30:00.000Z", "deliveredAt": "2026-12-22T03:30:00.164Z", "targetSessionId": "session-schedule-run"}
	          ]
	        }
	      }
	    }
	  }
	}`
	if err := os.WriteFile(filepath.Join(home, "storages", "schedule.json"), []byte(schedule), 0o600); err != nil {
		t.Fatal(err)
	}
	session := `{
	  "record": {
	    "rows": {
	      "turnBoundary": {"val": {"openTurnStartSeq": null}},
	      "turnOutline": {"val": {"turns": [
	        {"response": "脚本执行完成，状态为 published，视为成功。"},
	        {"response": "正式发表卡在微信验证，状态=阻塞，未发表。"}
	      ]}}
	    }
	  }
	}`
	if err := os.WriteFile(filepath.Join(home, "storages", "session_projcache", "sessions", sessionID+".json"), []byte(session), 0o600); err != nil {
		t.Fatal(err)
	}

	s := &Supervisor{Cfg: &config.Config{DSHEnabled: true, DSHHome: home, DSHWorkspace: workspace}}
	list, err := s.ListDSHSchedules()
	if err != nil {
		t.Fatal(err)
	}
	if len(list) != 1 {
		t.Fatalf("list=%+v", list)
	}
	item := list[0]
	if item.LastResult != "failed" || len(item.Runs) != 2 {
		t.Fatalf("schedule=%+v", item)
	}
	if item.Runs[0].Status != "failed" || item.Runs[1].Status != "success" {
		t.Fatalf("runs=%+v", item.Runs)
	}
	if item.Runs[0].FinishedAt != "2026-12-22T03:30:00.164Z" {
		t.Fatalf("latest=%+v", item.Runs[0])
	}

	openSession := `{
	  "record": {
	    "rows": {
	      "turnBoundary": {"val": {"openTurnStartSeq": 5}},
	      "turnOutline": {"val": {"turns": [
	        {"response": "脚本执行完成，状态为 published，视为成功。"},
	        {"response": ""}
	      ]}}
	    }
	  }
	}`
	if err := os.WriteFile(filepath.Join(home, "storages", "session_projcache", "sessions", sessionID+".json"), []byte(openSession), 0o600); err != nil {
		t.Fatal(err)
	}
	list, err = s.ListDSHSchedules()
	if err != nil {
		t.Fatal(err)
	}
	if list[0].LastResult != "running" || list[0].Runs[0].Status != "running" {
		t.Fatalf("running=%+v", list[0])
	}
}
