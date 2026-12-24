package harness

import (
	"os"
	"path/filepath"
	"testing"

	"media-hub/internal/config"
)

func TestListStudioSchedulesReadsHostTimers(t *testing.T) {
	home := t.TempDir()
	workspace := t.TempDir()
	accountID := "d1cbff58-56f4-4af5-993d-884ae5a9088d"
	accountPath := filepath.Join(workspace, "accounts", accountID)
	timerDir := filepath.Join(accountPath, "aihot")
	if err := os.MkdirAll(timerDir, 0o755); err != nil {
		t.Fatal(err)
	}
	raw := []byte(`{"accounts":[{"id":"` + accountID + `","platform":"wechat_mp","title":"筠熙OPC","path":"` + accountPath + `"}]}`)
	if err := os.WriteFile(filepath.Join(home, accountWorkspaceFile), raw, 0o600); err != nil {
		t.Fatal(err)
	}
	timer := "[Unit]\nDescription=筠熙OPC 每8小时生成一篇公众号贴图\n\n[Timer]\nOnCalendar=*-*-* 00,08,16:17:00 Asia/Shanghai\n"
	if err := os.WriteFile(filepath.Join(timerDir, "yunxi-demo-aihot.timer"), []byte(timer), 0o600); err != nil {
		t.Fatal(err)
	}

	s := &Supervisor{Cfg: &config.Config{DSHEnabled: true, DSHHome: home, DSHWorkspace: workspace}}
	list, err := s.ListStudioSchedules()
	if err != nil {
		t.Fatal(err)
	}
	if len(list) != 1 {
		t.Fatalf("list=%+v", list)
	}
	item := list[0]
	if item.Source != "host" || item.AccountName != "筠熙OPC" || item.Title != "筠熙OPC 每8小时生成一篇公众号贴图" {
		t.Fatalf("item=%+v", item)
	}
	if item.RRule != "*-*-* 00,08,16:17:00 Asia/Shanghai" {
		t.Fatalf("rrule=%q", item.RRule)
	}
}

func TestClassifyScheduleResponse(t *testing.T) {
	if status, _ := classifyScheduleResponse("状态为 published，视为成功。"); status != "success" {
		t.Fatalf("success status=%s", status)
	}
	if status, _ := classifyScheduleResponse("状态=阻塞，未发表"); status != "failed" {
		t.Fatalf("failed status=%s", status)
	}
	if status, _ := classifyScheduleResponse("本次未选题、未发布。"); status != "skipped" {
		t.Fatalf("skipped status=%s", status)
	}
}
