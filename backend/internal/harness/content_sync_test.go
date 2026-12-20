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
