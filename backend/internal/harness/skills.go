package harness

import (
	"archive/zip"
	"bytes"
	"context"
	"fmt"
	"io"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"time"

	"gopkg.in/yaml.v3"
)

const (
	maxSkillArchiveBytes = 32 << 20
	maxSkillFiles        = 400
	maxSkillCopyBytes    = 32 << 20
)

type MarketSkill struct {
	ID          string `json:"id"`
	Name        string `json:"name"`
	Description string `json:"description"`
	Source      string `json:"source"`
	AccountID   string `json:"accountId,omitempty"`
}

type SkillMarket struct {
	Accounts  []StaffAccount `json:"accounts"`
	Skills    []MarketSkill  `json:"skills"`
	SkillRoot string         `json:"skillRoot,omitempty"`
}

type skillFrontmatter struct {
	Name        string `yaml:"name"`
	Description string `yaml:"description"`
}

type gitSkillRef struct {
	CloneURL string
	Ref      string
	Subdir   string
}

func (s *Supervisor) SkillMarket(accountID string) (SkillMarket, error) {
	market := SkillMarket{Accounts: []StaffAccount{}, Skills: []MarketSkill{}}
	staff, err := s.StaffMarket()
	if err != nil {
		return market, err
	}
	market.Accounts = staff.Accounts
	if err := s.harvestAccountSkills(staff.Accounts); err != nil {
		return market, err
	}
	market.Skills = s.listHomeSkills()
	market.SkillRoot = s.publicSkillDir()
	_ = accountID
	return market, nil
}

func (s *Supervisor) InstallSkillArchive(accountID, filename string, raw []byte) ([]MarketSkill, error) {
	_ = accountID
	if len(raw) == 0 {
		return nil, fmt.Errorf("请上传技能包")
	}
	if len(raw) > maxSkillArchiveBytes {
		return nil, fmt.Errorf("技能包请控制在 32MB 以内")
	}
	tmp, err := os.MkdirTemp("", "mh-skill-pack-*")
	if err != nil {
		return nil, err
	}
	defer os.RemoveAll(tmp)

	name := strings.ToLower(strings.TrimSpace(filename))
	switch {
	case strings.HasSuffix(name, ".zip"):
		if err := extractSkillZip(raw, tmp); err != nil {
			return nil, err
		}
	case strings.HasSuffix(name, ".md"):
		if err := os.WriteFile(filepath.Join(tmp, "SKILL.md"), raw, 0o600); err != nil {
			return nil, err
		}
	default:
		return nil, fmt.Errorf("请上传 zip 技能包或 SKILL.md")
	}
	return s.installDiscoveredSkills(tmp, "upload")
}

func (s *Supervisor) InstallSkillGit(ctx context.Context, accountID, rawURL string) ([]MarketSkill, error) {
	_ = accountID
	ref, err := parseGitSkillURL(rawURL)
	if err != nil {
		return nil, err
	}
	tmp, err := os.MkdirTemp("", "mh-skill-git-*")
	if err != nil {
		return nil, err
	}
	defer os.RemoveAll(tmp)

	cloneDir := filepath.Join(tmp, "repo")
	if err := cloneGitSkill(ctx, ref, cloneDir); err != nil {
		return nil, err
	}
	root := cloneDir
	if ref.Subdir != "" {
		root = filepath.Join(cloneDir, filepath.FromSlash(ref.Subdir))
		if err := ensureInside(cloneDir, root); err != nil {
			return nil, fmt.Errorf("Git 地址里的目录无效")
		}
	}
	return s.installDiscoveredSkills(root, "git")
}

func (s *Supervisor) DeleteAccountSkill(accountID, skillID string) error {
	_ = accountID
	return s.DeleteSkill(skillID)
}

func (s *Supervisor) RenameSkill(skillID, name string) (MarketSkill, error) {
	skillID = strings.TrimSpace(skillID)
	name = strings.Join(strings.Fields(name), " ")
	if !skillNamePattern.MatchString(skillID) {
		return MarketSkill{}, fmt.Errorf("技能名无效")
	}
	if name == "" {
		return MarketSkill{}, fmt.Errorf("请填写技能名字")
	}
	if len([]rune(name)) > 40 {
		return MarketSkill{}, fmt.Errorf("技能名字请控制在 40 个字以内")
	}
	dir := filepath.Join(s.publicSkillDir(), skillID)
	if err := ensureInside(s.publicSkillDir(), dir); err != nil {
		return MarketSkill{}, fmt.Errorf("技能不存在")
	}
	if err := rewriteSkillTitle(filepath.Join(dir, "SKILL.md"), name); err != nil {
		return MarketSkill{}, err
	}
	s.rewriteAccountSkillTitles(skillID, name)
	skill, ok := readSkillDir(dir, skillID)
	if !ok {
		return MarketSkill{}, fmt.Errorf("技能市场里没有这个技能")
	}
	if raw, err := os.ReadFile(filepath.Join(dir, ".media-hub-source")); err == nil {
		if label := strings.TrimSpace(string(raw)); label != "" {
			skill.Source = label
		}
	}
	return skill.MarketSkill, nil
}

func (s *Supervisor) rewriteAccountSkillTitles(skillID, name string) {
	staff, err := s.StaffMarket()
	if err != nil {
		return
	}
	for _, account := range staff.Accounts {
		for _, root := range []string{
			filepath.Join(account.Path, ".agents", "skills"),
			accountSkillDir(account.Path),
		} {
			dir := filepath.Join(root, skillID)
			if err := ensureInside(root, dir); err != nil {
				continue
			}
			_ = rewriteSkillTitle(filepath.Join(dir, "SKILL.md"), name)
		}
	}
}

func rewriteSkillTitle(path, title string) error {
	raw, err := os.ReadFile(path)
	if err != nil {
		return fmt.Errorf("技能市场里没有这个技能")
	}
	text := string(raw)
	lines := strings.Split(text, "\n")
	replaced := false
	for i, line := range lines {
		if strings.HasPrefix(strings.TrimSpace(line), "# ") {
			lines[i] = "# " + title
			replaced = true
			break
		}
	}
	if !replaced {
		insertAt := 0
		if strings.HasPrefix(strings.TrimPrefix(text, "\ufeff"), "---") {
			for i := 1; i < len(lines); i++ {
				if strings.TrimSpace(lines[i]) == "---" {
					insertAt = i + 1
					break
				}
			}
		}
		next := make([]string, 0, len(lines)+2)
		next = append(next, lines[:insertAt]...)
		if insertAt > 0 && insertAt <= len(lines) && strings.TrimSpace(lines[insertAt-1]) == "---" {
			next = append(next, "")
		}
		next = append(next, "# "+title)
		next = append(next, lines[insertAt:]...)
		lines = next
	}
	return os.WriteFile(path, []byte(strings.Join(lines, "\n")), 0o600)
}

func (s *Supervisor) DeleteSkill(skillID string) error {
	skillID = strings.TrimSpace(skillID)
	if !skillNamePattern.MatchString(skillID) {
		return fmt.Errorf("技能名无效")
	}
	dir := filepath.Join(s.publicSkillDir(), skillID)
	if err := ensureInside(s.publicSkillDir(), dir); err != nil {
		return fmt.Errorf("技能不存在")
	}
	if _, err := os.Stat(filepath.Join(dir, "SKILL.md")); err != nil {
		return fmt.Errorf("技能市场里没有这个技能")
	}
	if err := os.RemoveAll(dir); err != nil {
		return err
	}
	s.removeAccountSkillCopies(skillID)
	return nil
}

func (s *Supervisor) listHomeSkills() []MarketSkill {
	if s == nil || s.Cfg == nil {
		return []MarketSkill{}
	}
	return listMarketSkills(s.publicSkillDir(), "studio")
}

func (s *Supervisor) publicSkillDir() string {
	if s == nil || s.Cfg == nil {
		return ""
	}
	return filepath.Join(s.Cfg.DSHHome, "skills")
}

func (s *Supervisor) harvestAccountSkills(accounts []StaffAccount) error {
	destRoot := s.publicSkillDir()
	if destRoot == "" {
		return nil
	}
	if err := os.MkdirAll(destRoot, 0o755); err != nil {
		return err
	}
	for _, account := range accounts {
		for _, root := range []string{
			filepath.Join(account.Path, ".agents", "skills"),
			accountSkillDir(account.Path),
		} {
			for _, item := range listDiscoveredSkills(root, "account") {
				dest := filepath.Join(destRoot, item.ID)
				if err := ensureInside(destRoot, dest); err != nil {
					return err
				}
				if _, err := os.Stat(filepath.Join(dest, "SKILL.md")); err == nil {
					continue
				}
				if err := copySkillDir(item.Dir, dest); err != nil {
					_ = os.RemoveAll(dest)
					return err
				}
				source := item.Source
				if source == "" {
					source = "account"
				}
				_ = os.WriteFile(filepath.Join(dest, ".media-hub-source"), []byte(source+"\n"), 0o600)
			}
		}
	}
	return nil
}

func (s *Supervisor) removeAccountSkillCopies(skillID string) {
	staff, err := s.StaffMarket()
	if err != nil {
		return
	}
	for _, account := range staff.Accounts {
		for _, root := range []string{
			filepath.Join(account.Path, ".agents", "skills"),
			accountSkillDir(account.Path),
		} {
			dir := filepath.Join(root, skillID)
			if err := ensureInside(root, dir); err != nil {
				continue
			}
			_ = os.RemoveAll(dir)
		}
	}
}

func (s *Supervisor) installDiscoveredSkills(root, source string) ([]MarketSkill, error) {
	found, err := discoverSkillDirs(root)
	if err != nil {
		return nil, err
	}
	if len(found) == 0 {
		return nil, fmt.Errorf("没有找到可用技能，请确认包含 SKILL.md")
	}
	destRoot := s.publicSkillDir()
	if destRoot == "" {
		return nil, fmt.Errorf("技能市场还没准备好")
	}
	if err := os.MkdirAll(destRoot, 0o755); err != nil {
		return nil, err
	}
	installed := make([]MarketSkill, 0, len(found))
	for _, item := range found {
		dest := filepath.Join(destRoot, item.ID)
		if err := ensureInside(destRoot, dest); err != nil {
			return nil, err
		}
		if err := os.RemoveAll(dest); err != nil {
			return nil, err
		}
		if err := copySkillDir(item.Dir, dest); err != nil {
			_ = os.RemoveAll(dest)
			return nil, err
		}
		_ = os.WriteFile(filepath.Join(dest, ".media-hub-source"), []byte(source+"\n"), 0o600)
		item.Source = source
		item.Dir = ""
		installed = append(installed, item.MarketSkill)
	}
	return installed, nil
}

type discoveredSkill struct {
	MarketSkill
	Dir string
}

func discoverSkillDirs(root string) ([]discoveredSkill, error) {
	info, err := os.Stat(root)
	if err != nil {
		return nil, fmt.Errorf("技能目录不存在")
	}
	if !info.IsDir() {
		return nil, fmt.Errorf("技能包内容无效")
	}
	root = unwrapSingleDir(root)
	var found []discoveredSkill
	if skill, ok := readSkillDir(root, filepath.Base(root)); ok {
		return []discoveredSkill{skill}, nil
	}
	candidates := []string{root, filepath.Join(root, "skills")}
	seen := map[string]bool{}
	for _, dir := range candidates {
		entries, err := os.ReadDir(dir)
		if err != nil {
			continue
		}
		for _, entry := range entries {
			if !entry.IsDir() || strings.HasPrefix(entry.Name(), ".") {
				continue
			}
			skill, ok := readSkillDir(filepath.Join(dir, entry.Name()), entry.Name())
			if !ok || seen[skill.ID] {
				continue
			}
			seen[skill.ID] = true
			found = append(found, skill)
		}
	}
	return found, nil
}

func unwrapSingleDir(root string) string {
	entries, err := os.ReadDir(root)
	if err != nil {
		return root
	}
	var dirs []string
	hasSkill := false
	for _, entry := range entries {
		if entry.Name() == "SKILL.md" {
			hasSkill = true
		}
		if entry.IsDir() && !strings.HasPrefix(entry.Name(), ".") && entry.Name() != "__MACOSX" {
			dirs = append(dirs, entry.Name())
		}
	}
	if !hasSkill && len(dirs) == 1 {
		return filepath.Join(root, dirs[0])
	}
	return root
}

func readSkillDir(dir, fallback string) (discoveredSkill, bool) {
	raw, err := os.ReadFile(filepath.Join(dir, "SKILL.md"))
	if err != nil {
		return discoveredSkill{}, false
	}
	meta, body := parseSkillMarkdown(string(raw))
	id := strings.TrimSpace(meta.Name)
	if id == "" {
		id = fallback
	}
	if !skillNamePattern.MatchString(id) {
		return discoveredSkill{}, false
	}
	desc := strings.TrimSpace(meta.Description)
	if desc == "" {
		return discoveredSkill{}, false
	}
	name := skillTitle(body, id)
	return discoveredSkill{
		MarketSkill: MarketSkill{ID: id, Name: name, Description: desc},
		Dir:         dir,
	}, true
}

func parseSkillMarkdown(raw string) (skillFrontmatter, string) {
	raw = strings.TrimPrefix(raw, "\ufeff")
	if !strings.HasPrefix(raw, "---") {
		return skillFrontmatter{}, raw
	}
	rest := strings.TrimPrefix(raw, "---")
	end := strings.Index(rest, "\n---")
	if end < 0 {
		return skillFrontmatter{}, raw
	}
	var meta skillFrontmatter
	_ = yaml.Unmarshal([]byte(rest[:end]), &meta)
	body := strings.TrimSpace(rest[end+4:])
	return meta, body
}

func skillTitle(body, fallback string) string {
	for _, line := range strings.Split(body, "\n") {
		line = strings.TrimSpace(line)
		if strings.HasPrefix(line, "# ") {
			return strings.TrimSpace(strings.TrimPrefix(line, "# "))
		}
	}
	return fallback
}

func listMarketSkills(dir, source string) []MarketSkill {
	entries, err := os.ReadDir(dir)
	if err != nil {
		return []MarketSkill{}
	}
	out := make([]MarketSkill, 0, len(entries))
	for _, entry := range entries {
		if !entry.IsDir() || entry.Name() == ".system" {
			continue
		}
		skill, ok := readSkillDir(filepath.Join(dir, entry.Name()), entry.Name())
		if !ok {
			continue
		}
		skill.Source = source
		if raw, err := os.ReadFile(filepath.Join(dir, entry.Name(), ".media-hub-source")); err == nil {
			if label := strings.TrimSpace(string(raw)); label != "" {
				skill.Source = label
			}
		}
		out = append(out, skill.MarketSkill)
	}
	sortMarketSkills(out)
	return out
}

func sortMarketSkills(items []MarketSkill) {
	for i := 0; i < len(items); i++ {
		for j := i + 1; j < len(items); j++ {
			if items[j].ID < items[i].ID {
				items[i], items[j] = items[j], items[i]
			}
		}
	}
}

func listDiscoveredSkills(dir, source string) []discoveredSkill {
	entries, err := os.ReadDir(dir)
	if err != nil {
		return []discoveredSkill{}
	}
	out := make([]discoveredSkill, 0, len(entries))
	for _, entry := range entries {
		if !entry.IsDir() || entry.Name() == ".system" {
			continue
		}
		skill, ok := readSkillDir(filepath.Join(dir, entry.Name()), entry.Name())
		if !ok {
			continue
		}
		skill.Source = source
		if raw, err := os.ReadFile(filepath.Join(dir, entry.Name(), ".media-hub-source")); err == nil {
			if label := strings.TrimSpace(string(raw)); label != "" {
				skill.Source = label
			}
		}
		out = append(out, skill)
	}
	return out
}

func accountSkillDir(accountPath string) string {
	return filepath.Join(accountPath, ".dsh", "skills")
}

func parseGitSkillURL(raw string) (gitSkillRef, error) {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return gitSkillRef{}, fmt.Errorf("请填写技能的 Git 地址")
	}
	parsed, err := url.Parse(raw)
	if err != nil || parsed.Host == "" {
		return gitSkillRef{}, fmt.Errorf("Git 地址无效")
	}
	if parsed.Scheme != "https" && parsed.Scheme != "http" {
		return gitSkillRef{}, fmt.Errorf("Git 地址需要是 http 或 https")
	}
	if parsed.User != nil {
		return gitSkillRef{}, fmt.Errorf("Git 地址不能包含账号信息")
	}
	parts := strings.Split(strings.Trim(parsed.Path, "/"), "/")
	if len(parts) < 2 {
		return gitSkillRef{}, fmt.Errorf("Git 地址无效")
	}
	ref := gitSkillRef{}
	if len(parts) >= 4 && (parts[2] == "tree" || parts[2] == "blob") {
		ref.Ref = parts[3]
		if len(parts) > 4 {
			ref.Subdir = strings.Join(parts[4:], "/")
			if parts[2] == "blob" {
				ref.Subdir = strings.TrimSuffix(ref.Subdir, "/SKILL.md")
				ref.Subdir = strings.TrimSuffix(ref.Subdir, "SKILL.md")
				ref.Subdir = strings.Trim(ref.Subdir, "/")
			}
		}
		parsed.Path = "/" + parts[0] + "/" + strings.TrimSuffix(parts[1], ".git") + ".git"
	} else {
		parsed.Path = "/" + strings.TrimSuffix(strings.Join(parts, "/"), "/")
	}
	parsed.RawQuery = ""
	parsed.Fragment = ""
	ref.CloneURL = parsed.String()
	if strings.Contains(ref.Subdir, "..") {
		return gitSkillRef{}, fmt.Errorf("Git 地址里的目录无效")
	}
	return ref, nil
}

func cloneGitSkill(ctx context.Context, ref gitSkillRef, dest string) error {
	if ctx == nil {
		ctx = context.Background()
	}
	ctx, cancel := context.WithTimeout(ctx, 60*time.Second)
	defer cancel()
	args := []string{"clone", "--depth", "1"}
	if ref.Ref != "" {
		args = append(args, "--branch", ref.Ref)
	}
	args = append(args, ref.CloneURL, dest)
	cmd := exec.CommandContext(ctx, "git", args...)
	cmd.Env = append(os.Environ(), "GIT_TERMINAL_PROMPT=0", "GIT_ASKPASS=echo")
	out, err := cmd.CombinedOutput()
	if err != nil {
		msg := strings.TrimSpace(string(out))
		if msg == "" {
			msg = err.Error()
		}
		if len(msg) > 240 {
			msg = msg[:240]
		}
		return fmt.Errorf("拉取技能仓库失败：%s", msg)
	}
	return nil
}

func extractSkillZip(raw []byte, dest string) error {
	reader, err := zip.NewReader(bytes.NewReader(raw), int64(len(raw)))
	if err != nil {
		return fmt.Errorf("技能包不是有效的 zip")
	}
	if len(reader.File) > maxSkillFiles {
		return fmt.Errorf("技能包文件过多")
	}
	var written int64
	for _, file := range reader.File {
		name := filepath.Clean(file.Name)
		if name == "." || strings.HasPrefix(name, "..") {
			return fmt.Errorf("技能包路径无效")
		}
		target := filepath.Join(dest, name)
		if err := ensureInside(dest, target); err != nil {
			return fmt.Errorf("技能包路径无效")
		}
		if file.FileInfo().IsDir() {
			if err := os.MkdirAll(target, 0o755); err != nil {
				return err
			}
			continue
		}
		if err := os.MkdirAll(filepath.Dir(target), 0o755); err != nil {
			return err
		}
		src, err := file.Open()
		if err != nil {
			return err
		}
		out, err := os.OpenFile(target, os.O_CREATE|os.O_WRONLY|os.O_TRUNC, 0o600)
		if err != nil {
			src.Close()
			return err
		}
		n, copyErr := io.Copy(out, io.LimitReader(src, maxSkillCopyBytes-written+1))
		src.Close()
		out.Close()
		if copyErr != nil {
			return copyErr
		}
		written += n
		if written > maxSkillCopyBytes {
			return fmt.Errorf("技能包解压后过大")
		}
	}
	return nil
}

func copySkillDir(src, dest string) error {
	var files int
	var written int64
	return filepath.Walk(src, func(path string, info os.FileInfo, err error) error {
		if err != nil {
			return err
		}
		rel, err := filepath.Rel(src, path)
		if err != nil {
			return err
		}
		if rel == "." {
			return os.MkdirAll(dest, 0o755)
		}
		base := filepath.Base(path)
		if base == ".git" || base == "__MACOSX" {
			if info.IsDir() {
				return filepath.SkipDir
			}
			return nil
		}
		target := filepath.Join(dest, rel)
		if err := ensureInside(dest, target); err != nil {
			return err
		}
		if info.IsDir() {
			return os.MkdirAll(target, 0o755)
		}
		if !info.Mode().IsRegular() {
			return nil
		}
		files++
		if files > maxSkillFiles {
			return fmt.Errorf("技能文件过多")
		}
		if err := os.MkdirAll(filepath.Dir(target), 0o755); err != nil {
			return err
		}
		in, err := os.Open(path)
		if err != nil {
			return err
		}
		defer in.Close()
		out, err := os.OpenFile(target, os.O_CREATE|os.O_WRONLY|os.O_TRUNC, 0o600)
		if err != nil {
			return err
		}
		n, copyErr := io.Copy(out, io.LimitReader(in, maxSkillCopyBytes-written+1))
		out.Close()
		if copyErr != nil {
			return copyErr
		}
		written += n
		if written > maxSkillCopyBytes {
			return fmt.Errorf("技能内容过大")
		}
		return nil
	})
}

func ensureInside(root, target string) error {
	absRoot, err := filepath.Abs(root)
	if err != nil {
		return err
	}
	absTarget, err := filepath.Abs(target)
	if err != nil {
		return err
	}
	rel, err := filepath.Rel(absRoot, absTarget)
	if err != nil {
		return err
	}
	if rel == ".." || strings.HasPrefix(rel, ".."+string(os.PathSeparator)) {
		return fmt.Errorf("路径无效")
	}
	return nil
}
