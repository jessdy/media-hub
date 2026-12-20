package harness

import (
	"archive/zip"
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"media-hub/internal/config"
)

func skillTestSupervisor(t *testing.T) (*Supervisor, AccountWorkspace) {
	t.Helper()
	home := t.TempDir()
	account := AccountWorkspace{
		ID:       "d86c8e79-e0d2-4c81-bba1-e04086eef8ba",
		Platform: "xhs",
		Title:    "馋老裴【养身版】",
		Path:     filepath.Join(home, "accounts", "d86c8e79-e0d2-4c81-bba1-e04086eef8ba"),
	}
	if err := os.MkdirAll(account.Path, 0o755); err != nil {
		t.Fatal(err)
	}
	raw := []byte(`{"accounts":[{"id":"` + account.ID + `","platform":"xhs","title":"馋老裴【养身版】","path":"` + account.Path + `"}]}`)
	if err := os.WriteFile(filepath.Join(home, accountWorkspaceFile), raw, 0o600); err != nil {
		t.Fatal(err)
	}
	return &Supervisor{Cfg: &config.Config{DSHHome: home}}, account
}

func TestInstallSkillArchiveAndList(t *testing.T) {
	s, _ := skillTestSupervisor(t)
	var buf bytes.Buffer
	zw := zip.NewWriter(&buf)
	w, err := zw.Create("cover-brief/SKILL.md")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := w.Write([]byte("---\nname: cover-brief\ndescription: 给笔记做封面方向。\n---\n\n# 封面简报\n\n先确认账号。\n")); err != nil {
		t.Fatal(err)
	}
	if err := zw.Close(); err != nil {
		t.Fatal(err)
	}

	installed, err := s.InstallSkillArchive("", "cover-brief.zip", buf.Bytes())
	if err != nil {
		t.Fatal(err)
	}
	if len(installed) != 1 || installed[0].ID != "cover-brief" {
		t.Fatalf("installed=%v", installed)
	}
	if installed[0].Source != "upload" {
		t.Fatalf("source=%s", installed[0].Source)
	}
	if _, err := os.Stat(filepath.Join(s.Cfg.DSHHome, "skills", "cover-brief", "SKILL.md")); err != nil {
		t.Fatal(err)
	}
	market, err := s.SkillMarket("")
	if err != nil {
		t.Fatal(err)
	}
	if len(market.Skills) != 1 || market.Skills[0].Name != "封面简报" {
		t.Fatalf("skills=%v", market.Skills)
	}
	if err := s.DeleteSkill("cover-brief"); err != nil {
		t.Fatal(err)
	}
	market, err = s.SkillMarket("")
	if err != nil {
		t.Fatal(err)
	}
	if len(market.Skills) != 0 {
		t.Fatalf("after delete=%v", market.Skills)
	}
}

func TestRenameSkillUpdatesDisplayName(t *testing.T) {
	s, account := skillTestSupervisor(t)
	dir := filepath.Join(s.Cfg.DSHHome, "skills", "cover-brief")
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	raw := "---\nname: cover-brief\ndescription: 给笔记做封面方向。\n---\n\n# 封面简报\n\n先确认账号。\n"
	if err := os.WriteFile(filepath.Join(dir, "SKILL.md"), []byte(raw), 0o600); err != nil {
		t.Fatal(err)
	}
	accountDir := filepath.Join(account.Path, ".dsh", "skills", "cover-brief")
	if err := os.MkdirAll(accountDir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(accountDir, "SKILL.md"), []byte(raw), 0o600); err != nil {
		t.Fatal(err)
	}

	skill, err := s.RenameSkill("cover-brief", "  封面检查  ")
	if err != nil {
		t.Fatal(err)
	}
	if skill.Name != "封面检查" || skill.ID != "cover-brief" {
		t.Fatalf("skill=%+v", skill)
	}
	for _, path := range []string{filepath.Join(dir, "SKILL.md"), filepath.Join(accountDir, "SKILL.md")} {
		body, err := os.ReadFile(path)
		if err != nil {
			t.Fatal(err)
		}
		if !strings.Contains(string(body), "# 封面检查") || strings.Contains(string(body), "# 封面简报") {
			t.Fatalf("%s = %s", path, body)
		}
	}
	if _, err := s.RenameSkill("cover-brief", "   "); err == nil {
		t.Fatal("expected empty name to fail")
	}
}

func TestHarvestAccountSkillIntoPublicMarket(t *testing.T) {
	s, account := skillTestSupervisor(t)
	dir := filepath.Join(account.Path, ".dsh", "skills", "hook-check")
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "SKILL.md"), []byte("---\nname: hook-check\ndescription: 检查开头是否抓人。\n---\n\n# 开头检查\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	market, err := s.SkillMarket(account.ID)
	if err != nil {
		t.Fatal(err)
	}
	if len(market.Skills) != 1 || market.Skills[0].ID != "hook-check" {
		t.Fatalf("skills=%v", market.Skills)
	}
	if _, err := os.Stat(filepath.Join(s.Cfg.DSHHome, "skills", "hook-check", "SKILL.md")); err != nil {
		t.Fatal(err)
	}
}

func TestInstallSkillArchiveRejectsZipSlip(t *testing.T) {
	s, _ := skillTestSupervisor(t)
	var buf bytes.Buffer
	zw := zip.NewWriter(&buf)
	w, err := zw.Create("../escape/SKILL.md")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := w.Write([]byte("---\nname: escape\ndescription: bad\n---\n")); err != nil {
		t.Fatal(err)
	}
	if err := zw.Close(); err != nil {
		t.Fatal(err)
	}
	if _, err := s.InstallSkillArchive("", "bad.zip", buf.Bytes()); err == nil {
		t.Fatal("expected zip slip to fail")
	}
}

func TestParseGitSkillURL(t *testing.T) {
	ref, err := parseGitSkillURL("https://github.com/example/skills/tree/main/cover-brief")
	if err != nil {
		t.Fatal(err)
	}
	if ref.CloneURL != "https://github.com/example/skills.git" || ref.Ref != "main" || ref.Subdir != "cover-brief" {
		t.Fatalf("ref=%+v", ref)
	}
	if _, err := parseGitSkillURL("file:///tmp/skills"); err == nil {
		t.Fatal("expected file url to fail")
	}
	if _, err := parseGitSkillURL("https://user:pass@github.com/example/skills"); err == nil {
		t.Fatal("expected credential url to fail")
	}
}

func TestInjectAndRemoveHireMarketSkill(t *testing.T) {
	s, _ := skillTestSupervisor(t)
	hireID := "hire-injectcheck01"
	hireDir := filepath.Join(s.Cfg.DSHHome, "media-hub-staff", "hires", hireID)
	if err := os.MkdirAll(filepath.Join(hireDir, "skills"), 0o700); err != nil {
		t.Fatal(err)
	}
	record := hireRecord{
		ID:          hireID,
		PresetID:    hireID,
		TemplateID:  "staff-ceo",
		Name:        "内容编辑",
		Role:        "成稿",
		AccountID:   "d86c8e79-e0d2-4c81-bba1-e04086eef8ba",
		AccountName: "馋老裴【养身版】",
	}
	raw, err := json.Marshal(record)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(hireDir, "hire.json"), raw, 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(hireDir, "memory.md"), nil, 0o600); err != nil {
		t.Fatal(err)
	}

	skillDir := filepath.Join(s.Cfg.DSHHome, "skills", "cover-brief")
	if err := os.MkdirAll(filepath.Join(skillDir, "scripts"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(skillDir, "SKILL.md"), []byte("---\nname: cover-brief\ndescription: 给笔记做封面方向。\n---\n\n# 封面简报\n\n先确认账号。\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(skillDir, "scripts", "check.sh"), []byte("#!/bin/sh\necho ok\n"), 0o600); err != nil {
		t.Fatal(err)
	}

	hire, err := s.InjectMarketSkillToHire(hireID, "cover-brief")
	if err != nil {
		t.Fatal(err)
	}
	if len(hire.Skills) != 1 || hire.Skills[0].ID != "cover-brief" || hire.Skills[0].Name != "封面简报" {
		t.Fatalf("skills=%v", hire.Skills)
	}
	copied := filepath.Join(hireDir, "skills", "cover-brief", "scripts", "check.sh")
	if _, err := os.Stat(copied); err != nil {
		t.Fatal(err)
	}
	if _, err := s.InjectMarketSkillToHire(hireID, "cover-brief"); err == nil {
		t.Fatal("expected duplicate inject to fail")
	}
	if _, err := s.InjectMarketSkillToHire(hireID, "missing-skill"); err == nil {
		t.Fatal("expected missing market skill to fail")
	}

	hire, err = s.RemoveHireSkill(hireID, "cover-brief")
	if err != nil {
		t.Fatal(err)
	}
	if len(hire.Skills) != 0 {
		t.Fatalf("after remove=%v", hire.Skills)
	}
	if _, err := os.Stat(filepath.Join(hireDir, "skills", "cover-brief")); !os.IsNotExist(err) {
		t.Fatalf("skill dir still exists: %v", err)
	}
}
