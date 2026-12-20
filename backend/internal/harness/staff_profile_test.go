package harness

import (
	"encoding/json"
	"os"
	"path/filepath"
	"testing"

	"media-hub/internal/config"
)

func TestSaveAccountPositioningAppearsInStaffMarket(t *testing.T) {
	home := t.TempDir()
	accountID := "d86c8e79-e0d2-4c81-bba1-e04086eef8ba"
	catalog := accountWorkspaceCatalog{
		Accounts: []AccountWorkspace{{
			ID:       accountID,
			Platform: "xhs",
			Title:    "馋老裴【养身版】",
			Path:     filepath.Join(home, "accounts", accountID),
		}},
	}
	raw, err := json.Marshal(catalog)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(home, accountWorkspaceFile), raw, 0o600); err != nil {
		t.Fatal(err)
	}

	s := &Supervisor{Cfg: &config.Config{DSHHome: home}}
	saved, err := s.SaveAccountPositioning(accountID, "  养身日常，语气克制  ")
	if err != nil {
		t.Fatal(err)
	}
	if saved.Positioning != "养身日常，语气克制" {
		t.Fatalf("saved=%q", saved.Positioning)
	}

	market, err := s.StaffMarket()
	if err != nil {
		t.Fatal(err)
	}
	if len(market.Accounts) != 1 || market.Accounts[0].Positioning != "养身日常，语气克制" {
		t.Fatalf("market=%+v", market.Accounts)
	}
}

func TestDeleteHireRemovesIndexAndDirectory(t *testing.T) {
	home := t.TempDir()
	hireID := "hire-abc123def456"
	dir := filepath.Join(home, "media-hub-staff", "hires", hireID)
	if err := os.MkdirAll(filepath.Join(dir, "skills"), 0o700); err != nil {
		t.Fatal(err)
	}
	record := hireRecord{
		ID:          hireID,
		PresetID:    hireID,
		TemplateID:  "staff-ceo",
		Name:        "CEO",
		Role:        "经营决策",
		AccountID:   "d86c8e79-e0d2-4c81-bba1-e04086eef8ba",
		AccountName: "馋老裴【养身版】",
	}
	raw, err := json.Marshal(record)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "hire.json"), raw, 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "memory.md"), nil, 0o600); err != nil {
		t.Fatal(err)
	}
	indexRaw, err := json.Marshal(hireIndex{Hires: []hireRecord{record}})
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(home, "media-hub-staff", "hires.json"), indexRaw, 0o600); err != nil {
		t.Fatal(err)
	}

	s := &Supervisor{Cfg: &config.Config{DSHHome: home}}
	if err := s.DeleteHire(hireID); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(dir); !os.IsNotExist(err) {
		t.Fatalf("hire dir still exists: %v", err)
	}
	market, err := s.StaffMarket()
	if err != nil {
		t.Fatal(err)
	}
	if len(market.Hires) != 0 {
		t.Fatalf("hires=%+v", market.Hires)
	}
}

func TestRenameHireUpdatesMarket(t *testing.T) {
	home := t.TempDir()
	hireID := "hire-rename000001"
	dir := filepath.Join(home, "media-hub-staff", "hires", hireID)
	if err := os.MkdirAll(filepath.Join(dir, "skills"), 0o700); err != nil {
		t.Fatal(err)
	}
	record := hireRecord{
		ID:          hireID,
		PresetID:    hireID,
		TemplateID:  "staff-layout",
		Name:        "排版编辑",
		Role:        "成稿排版",
		AccountID:   "d86c8e79-e0d2-4c81-bba1-e04086eef8ba",
		AccountName: "馋老裴【养身版】",
	}
	raw, err := json.Marshal(record)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "hire.json"), raw, 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "memory.md"), nil, 0o600); err != nil {
		t.Fatal(err)
	}
	indexRaw, err := json.Marshal(hireIndex{Hires: []hireRecord{record}})
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(home, "media-hub-staff", "hires.json"), indexRaw, 0o600); err != nil {
		t.Fatal(err)
	}

	s := &Supervisor{Cfg: &config.Config{DSHHome: home}}
	renamed, err := s.RenameHire(hireID, "  成稿编辑  ")
	if err != nil {
		t.Fatal(err)
	}
	if renamed.Name != "成稿编辑" {
		t.Fatalf("name=%q", renamed.Name)
	}
	market, err := s.StaffMarket()
	if err != nil {
		t.Fatal(err)
	}
	if len(market.Hires) != 1 || market.Hires[0].Name != "成稿编辑" {
		t.Fatalf("hires=%+v", market.Hires)
	}
}

func TestCreateCustomTemplateAppearsInMarket(t *testing.T) {
	home := t.TempDir()
	s := &Supervisor{Cfg: &config.Config{DSHHome: home}}
	created, err := s.CreateCustomTemplate(CustomTemplateInput{
		Name:      "封面设计",
		Role:      "视觉设计",
		Summary:   "给笔记做封面方向。",
		SkillID:   "cover-brief",
		SkillName: "封面简报",
		SkillDesc: "需要封面方向时使用",
		SkillBody: "先看标题，再给封面构图。",
	})
	if err != nil {
		t.Fatal(err)
	}
	if !created.Custom || created.Name != "封面设计" || len(created.Skills) != 1 {
		t.Fatalf("created=%+v", created)
	}
	market, err := s.StaffMarket()
	if err != nil {
		t.Fatal(err)
	}
	found := false
	for _, item := range market.Templates {
		if item.ID == created.ID && item.Custom {
			found = true
		}
	}
	if !found {
		t.Fatalf("templates=%+v", market.Templates)
	}
}
