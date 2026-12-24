package harness

import (
	"encoding/json"
	"os"
	"path/filepath"
	"testing"

	"media-hub/internal/config"
)

func TestDiscoverStudioContentReadsLedgerAndOutput(t *testing.T) {
	home := t.TempDir()
	workspace := t.TempDir()
	accountID := "d86c8e79-e0d2-4c81-bba1-e04086eef8ba"
	accountPath := filepath.Join(workspace, "accounts", accountID)
	hireID := "hire-b8bc248d0f44"

	catalog := accountWorkspaceCatalog{
		Accounts: []AccountWorkspace{{
			ID:       accountID,
			Platform: "xhs",
			Title:    "馋老裴【养身版】",
			Path:     accountPath,
		}},
	}
	raw, err := json.Marshal(catalog)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(home, accountWorkspaceFile), raw, 0o600); err != nil {
		t.Fatal(err)
	}

	hireDir := filepath.Join(home, "media-hub-staff", "hires", hireID)
	if err := os.MkdirAll(filepath.Join(hireDir, "skills", "xhs-publish", "state"), 0o700); err != nil {
		t.Fatal(err)
	}
	hireRaw, _ := json.Marshal(map[string]any{
		"id":          hireID,
		"accountId":   accountID,
		"accountName": "馋老裴【养身版】",
		"accountPath": accountPath,
	})
	if err := os.WriteFile(filepath.Join(hireDir, "hire.json"), hireRaw, 0o600); err != nil {
		t.Fatal(err)
	}
	ledger := `{
	  "records": [
	    {
	      "id": "cinnamon-apple-oat-milk",
	      "title": "肉桂苹果燕麦奶｜一杯热饮配方",
	      "noteId": "6b26875e0000000004025315",
	      "status": "published",
	      "publishedAt": "2026-12-19T21:32:00+08:00",
	      "account": "馋老裴【养身版】"
	    },
	    {
	      "id": "pear-ginger-drink",
	      "title": "热梨姜饮｜一杯做法",
	      "noteId": "6b26b50e0000000014018b86",
	      "status": "published",
	      "publishedAt": "2026-12-20T00:47:00+08:00",
	      "account": "馋老裴【养身版】"
	    }
	  ]
	}`
	if err := os.WriteFile(filepath.Join(hireDir, "skills", "xhs-publish", "state", "published.json"), []byte(ledger), 0o600); err != nil {
		t.Fatal(err)
	}

	cinnamon := filepath.Join(accountPath, "output", "cinnamon-apple-oat-milk-hy-image-3.5")
	if err := os.MkdirAll(filepath.Join(cinnamon, "cards"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(cinnamon, "copy.md"), []byte("# 肉桂苹果燕麦奶｜一杯热饮配方\n\n配方正文，图片为AI合成示意。"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(cinnamon, "cards", "01-cover.png"), []byte("png"), 0o600); err != nil {
		t.Fatal(err)
	}

	pear := filepath.Join(accountPath, "output", "pear-ginger-drink")
	if err := os.MkdirAll(filepath.Join(pear, "cards"), 0o755); err != nil {
		t.Fatal(err)
	}
	manifest := `{
	  "account": "馋老裴【养身版】",
	  "id": "pear-ginger-drink",
	  "title": "热梨姜饮｜一杯做法",
	  "body": "热梨姜饮正文，图片为AI合成示意。",
	  "images": ["cards/01-cover.png"]
	}`
	if err := os.WriteFile(filepath.Join(pear, "manifest.json"), []byte(manifest), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(pear, "cards", "01-cover.png"), []byte("png"), 0o600); err != nil {
		t.Fatal(err)
	}

	draft := filepath.Join(accountPath, "output", "tomorrow-drink")
	if err := os.MkdirAll(draft, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(draft, "manifest.json"), []byte(`{"id":"tomorrow-drink","title":"明日热饮草稿","body":"还没发布的草稿正文，图片为AI合成示意。"}`), 0o600); err != nil {
		t.Fatal(err)
	}

	s := &Supervisor{Cfg: &config.Config{DSHEnabled: true, DSHHome: home, DSHWorkspace: workspace}}
	items, err := s.DiscoverStudioContent()
	if err != nil {
		t.Fatal(err)
	}
	if len(items) != 3 {
		t.Fatalf("items=%d %+v", len(items), items)
	}
	byID := map[string]StudioContent{}
	for _, item := range items {
		byID[item.DSHID] = item
	}
	cinnamonItem := byID["cinnamon-apple-oat-milk"]
	if !cinnamonItem.Published || cinnamonItem.NoteID != "6b26875e0000000004025315" || cinnamonItem.Body == "" || len(cinnamonItem.Images) == 0 {
		t.Fatalf("cinnamon=%+v", cinnamonItem)
	}
	pearItem := byID["pear-ginger-drink"]
	if !pearItem.Published || pearItem.Body == "" || pearItem.Title != "热梨姜饮｜一杯做法" {
		t.Fatalf("pear=%+v", pearItem)
	}
	draftItem := byID["tomorrow-drink"]
	if draftItem.Published || draftItem.Title != "明日热饮草稿" {
		t.Fatalf("draft=%+v", draftItem)
	}
}

func TestDiscoverStudioContentReadsWorkspacePublishes(t *testing.T) {
	home := t.TempDir()
	workspace := t.TempDir()
	xhsID := "2c68c3e4-a3b7-4e5a-aa3c-8e2ecfdbddff"
	wechatID := "0ac48557-50e3-4aaa-b005-6aaccfd223da"
	opcID := "d1cbff58-56f4-4af5-993d-884ae5a9088d"
	xhsPath := filepath.Join(workspace, "accounts", xhsID)
	wechatPath := filepath.Join(workspace, "accounts", wechatID)
	opcPath := filepath.Join(workspace, "accounts", opcID)

	catalog := accountWorkspaceCatalog{Accounts: []AccountWorkspace{
		{ID: xhsID, Platform: "xhs", Title: "馋老裴【养身版】", Path: xhsPath},
		{ID: wechatID, Platform: "wechat_mp", Title: "生财佑道", Path: wechatPath},
		{ID: opcID, Platform: "wechat_mp", Title: "筠熙OPC", Path: opcPath},
	}}
	raw, err := json.Marshal(catalog)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(home, accountWorkspaceFile), raw, 0o600); err != nil {
		t.Fatal(err)
	}

	ledgerDir := filepath.Join(xhsPath, "skills", "xhs-publish-runnable", "state")
	if err := os.MkdirAll(ledgerDir, 0o700); err != nil {
		t.Fatal(err)
	}
	ledger := `{"records":[{"id":"roasted-sweet-potato-oat-milk","title":"烤红薯燕麦奶｜一杯暖甜做法","noteId":"6b289d53000000002a00c4b6","status":"published","publishedAt":"2026-12-21T03:31:18.134Z","account":"馋老裴【养身版】"}]}`
	if err := os.WriteFile(filepath.Join(ledgerDir, "published.json"), []byte(ledger), 0o600); err != nil {
		t.Fatal(err)
	}
	dailyDir := filepath.Join(xhsPath, "output", "daily", "2026-12-21-roasted-sweet-potato-oat-milk")
	if err := os.MkdirAll(dailyDir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dailyDir, "manifest.json"), []byte(`{"id":"roasted-sweet-potato-oat-milk","title":"烤红薯燕麦奶｜一杯暖甜做法","body":"日更正文"}`), 0o600); err != nil {
		t.Fatal(err)
	}

	if err := os.MkdirAll(wechatPath, 0o755); err != nil {
		t.Fatal(err)
	}
	log := "# 发布日志\n\n- 2026-12-21 10:23 | 4组栅格舵，落点1.72米 | 后台正式发表完成 | 状态=已发表 | 文章链接=https://mp.weixin.qq.com/s/Q5Q_Yq7tQDpOzHGD52EGeQ\n- 2026-12-22 05:10 | 比光模块更难锁的芯片 | 后台正式发表（agent-browser） | 状态=阻塞，未发表\n"
	if err := os.WriteFile(filepath.Join(wechatPath, "publish_log.md"), []byte(log), 0o600); err != nil {
		t.Fatal(err)
	}

	batchDir := filepath.Join(opcPath, "aihot", "batches", "2026-12-22-0817")
	if err := os.MkdirAll(filepath.Join(batchDir, "output"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(batchDir, "run-result.json"), []byte(`{"status":"published","published":true,"at":"2026-12-22T08:18:07+08:00","batch":"2026-12-22-0817","title":"语音里的改期和催办，怎么排进下周","url":"https://mp.weixin.qq.com/s/demo"}`), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(batchDir, "manifest.json"), []byte(`{"title":"语音里的改期和催办，怎么排进下周","content":"批次正文","images":["output/01.png"]}`), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(batchDir, "output", "01.png"), []byte("png"), 0o600); err != nil {
		t.Fatal(err)
	}

	s := &Supervisor{Cfg: &config.Config{DSHEnabled: true, DSHHome: home, DSHWorkspace: workspace}}
	items, err := s.DiscoverStudioContent()
	if err != nil {
		t.Fatal(err)
	}
	byID := map[string]StudioContent{}
	for _, item := range items {
		byID[item.DSHID] = item
	}
	xhs := byID["roasted-sweet-potato-oat-milk"]
	if !xhs.Published || xhs.NoteID != "6b289d53000000002a00c4b6" || xhs.Body == "" {
		t.Fatalf("xhs=%+v items=%+v", xhs, items)
	}
	wechat := byID["wechat:4组栅格舵，落点1.72米"]
	if !wechat.Published || wechat.RemoteURL == "" {
		t.Fatalf("wechat=%+v", wechat)
	}
	if _, blocked := byID["wechat:比光模块更难锁的芯片"]; blocked {
		t.Fatalf("blocked wechat publish should stay unpublished")
	}
	aihot := byID["2026-12-22-0817"]
	if !aihot.Published || aihot.RemoteURL == "" || aihot.Body == "" || len(aihot.Images) == 0 {
		t.Fatalf("aihot=%+v", aihot)
	}
}
