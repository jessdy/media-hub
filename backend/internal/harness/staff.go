package harness

import (
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"unicode/utf8"
)

type StaffSkill struct {
	ID   string `json:"id"`
	Name string `json:"name"`
}

type StaffAgent struct {
	ID      string       `json:"id"`
	Name    string       `json:"name"`
	Role    string       `json:"role"`
	Summary string       `json:"summary"`
	Skills  []StaffSkill `json:"skills"`
	Persona string       `json:"persona,omitempty"`
	Custom  bool         `json:"custom,omitempty"`
}

type customTemplateFile struct {
	Templates []StaffAgent `json:"templates"`
}

type CustomTemplateInput struct {
	Name      string `json:"name"`
	Role      string `json:"role"`
	Summary   string `json:"summary"`
	Persona   string `json:"persona"`
	SkillID   string `json:"skillId"`
	SkillName string `json:"skillName"`
	SkillDesc string `json:"skillDesc"`
	SkillBody string `json:"skillBody"`
}

type StaffMCP struct {
	ServerName string   `json:"serverName"`
	Transport  string   `json:"transport"`
	URL        string   `json:"url,omitempty"`
	Command    string   `json:"command,omitempty"`
	Args       []string `json:"args,omitempty"`
}

type StaffMCPStatus struct {
	ServerName string `json:"serverName"`
	State      string `json:"state"`
	Error      string `json:"error,omitempty"`
}

type StaffHire struct {
	ID          string           `json:"id"`
	PresetID    string           `json:"presetId"`
	TemplateID  string           `json:"templateId"`
	Name        string           `json:"name"`
	Role        string           `json:"role"`
	AccountID   string           `json:"accountId"`
	AccountName string           `json:"accountName"`
	AccountPath string           `json:"accountPath"`
	Skills      []StaffSkill     `json:"skills"`
	Memory      string           `json:"memory"`
	MCP         []StaffMCP       `json:"mcp"`
	MCPStatus   []StaffMCPStatus `json:"mcpStatus"`
	Ready       bool             `json:"ready"`
	Error       string           `json:"error,omitempty"`
}

type StaffAccount struct {
	ID          string `json:"id"`
	Platform    string `json:"platform"`
	Title       string `json:"title"`
	Path        string `json:"path"`
	Positioning string `json:"positioning"`
}

type StaffMarket struct {
	Templates []StaffAgent   `json:"templates"`
	Hires     []StaffHire    `json:"hires"`
	Accounts  []StaffAccount `json:"accounts"`
}

type accountProfile struct {
	Positioning string `json:"positioning"`
}

type hireIndex struct {
	Hires []hireRecord `json:"hires"`
}

type hireRecord struct {
	ID          string `json:"id"`
	PresetID    string `json:"presetId"`
	TemplateID  string `json:"templateId"`
	Name        string `json:"name"`
	Role        string `json:"role"`
	AccountID   string `json:"accountId"`
	AccountName string `json:"accountName"`
	AccountPath string `json:"accountPath"`
	Ready       bool   `json:"ready"`
	Error       string `json:"error,omitempty"`
}

type mcpFile struct {
	Servers []StaffMCP `json:"servers"`
}

type mcpStatusFile struct {
	Servers []StaffMCPStatus `json:"servers"`
}

var skillNamePattern = regexp.MustCompile(`^[a-z0-9]+(?:-[a-z0-9]+)*$`)
var mcpNamePattern = regexp.MustCompile(`^[A-Za-z0-9_-]{1,32}$`)

func (s *Supervisor) staffRoot() string {
	return filepath.Join(s.Cfg.DSHHome, "media-hub-staff")
}

func (s *Supervisor) StaffMarket() (StaffMarket, error) {
	market := StaffMarket{
		Templates: []StaffAgent{},
		Hires:     []StaffHire{},
		Accounts:  []StaffAccount{},
	}
	if s == nil || s.Cfg == nil || strings.TrimSpace(s.Cfg.DSHHome) == "" {
		return market, nil
	}
	root := s.staffRoot()
	raw, err := os.ReadFile(filepath.Join(root, "roster.json"))
	if err != nil && !os.IsNotExist(err) {
		return StaffMarket{}, err
	}
	if err == nil {
		var roster struct {
			Agents []StaffAgent `json:"agents"`
		}
		if err := json.Unmarshal(raw, &roster); err != nil {
			return StaffMarket{}, err
		}
		if roster.Agents != nil {
			market.Templates = roster.Agents
		}
	}
	custom, err := s.readCustomTemplates()
	if err != nil {
		return StaffMarket{}, err
	}
	seen := map[string]bool{}
	for _, item := range market.Templates {
		seen[item.ID] = true
	}
	for _, item := range custom {
		if seen[item.ID] {
			continue
		}
		market.Templates = append(market.Templates, item)
	}
	accounts, err := s.readAccountCatalog()
	if err != nil {
		return StaffMarket{}, err
	}
	market.Accounts = make([]StaffAccount, 0, len(accounts))
	for _, account := range accounts {
		item, err := s.staffAccount(account)
		if err != nil {
			return StaffMarket{}, err
		}
		market.Accounts = append(market.Accounts, item)
	}
	hires, err := s.listHires()
	if err != nil {
		return StaffMarket{}, err
	}
	market.Hires = hires
	return market, nil
}

func (s *Supervisor) HireStaff(templateID, accountID string) (StaffHire, error) {
	template, err := s.findTemplate(templateID)
	if err != nil {
		return StaffHire{}, err
	}
	account, err := s.findAccountWorkspace(accountID)
	if err != nil {
		return StaffHire{}, err
	}
	id, err := newHireID()
	if err != nil {
		return StaffHire{}, err
	}
	record := hireRecord{
		ID:          id,
		PresetID:    id,
		TemplateID:  template.ID,
		Name:        template.Name,
		Role:        template.Role,
		AccountID:   account.ID,
		AccountName: account.Title,
		AccountPath: account.Path,
	}
	dir := filepath.Join(s.staffRoot(), "hires", id)
	if err := os.MkdirAll(filepath.Join(dir, "skills"), 0o700); err != nil {
		return StaffHire{}, err
	}
	if err := copyTemplateSkillsIfPresent(s.templateSkillSource(template), filepath.Join(dir, "skills")); err != nil {
		return StaffHire{}, err
	}
	if err := os.WriteFile(filepath.Join(dir, "memory.md"), nil, 0o600); err != nil {
		return StaffHire{}, err
	}
	if err := writeJSONFile(filepath.Join(dir, "mcp.json"), mcpFile{Servers: []StaffMCP{}}); err != nil {
		return StaffHire{}, err
	}
	if err := writeJSONFile(filepath.Join(dir, "hire.json"), record); err != nil {
		return StaffHire{}, err
	}
	index, err := s.readHireIndex()
	if err != nil {
		return StaffHire{}, err
	}
	index.Hires = append(index.Hires, record)
	if err := s.writeHireIndex(index); err != nil {
		return StaffHire{}, err
	}
	return s.readHire(id)
}

func (s *Supervisor) RenameHire(hireID, name string) (StaffHire, error) {
	hire, err := s.readHire(hireID)
	if err != nil {
		return StaffHire{}, err
	}
	name = strings.TrimSpace(name)
	if name == "" {
		return StaffHire{}, fmt.Errorf("员工名字不能为空")
	}
	if utf8.RuneCountInString(name) > 32 {
		return StaffHire{}, fmt.Errorf("员工名字请控制在 32 字以内")
	}
	dir := filepath.Join(s.staffRoot(), "hires", hire.ID)
	raw, err := os.ReadFile(filepath.Join(dir, "hire.json"))
	if err != nil {
		return StaffHire{}, err
	}
	var record hireRecord
	if err := json.Unmarshal(raw, &record); err != nil {
		return StaffHire{}, err
	}
	record.Name = name
	if err := writeJSONFile(filepath.Join(dir, "hire.json"), record); err != nil {
		return StaffHire{}, err
	}
	index, err := s.readHireIndex()
	if err != nil {
		return StaffHire{}, err
	}
	for i, item := range index.Hires {
		if item.ID == hire.ID {
			index.Hires[i].Name = name
			break
		}
	}
	if err := s.writeHireIndex(index); err != nil {
		return StaffHire{}, err
	}
	return s.readHire(hire.ID)
}

func (s *Supervisor) CreateCustomTemplate(input CustomTemplateInput) (StaffAgent, error) {
	name := strings.TrimSpace(input.Name)
	if name == "" {
		return StaffAgent{}, fmt.Errorf("模板名字不能为空")
	}
	if utf8.RuneCountInString(name) > 32 {
		return StaffAgent{}, fmt.Errorf("模板名字请控制在 32 字以内")
	}
	role := strings.TrimSpace(input.Role)
	if role == "" {
		role = "自定义"
	}
	summary := strings.TrimSpace(input.Summary)
	if summary == "" {
		summary = "按这个模板雇佣后，服务当前账号。"
	}
	persona := strings.TrimSpace(input.Persona)
	if persona == "" {
		persona = fmt.Sprintf("你是沫沫工作台的%s。你只服务当前雇佣你的账号，只使用自己的技能、记忆和已连接的 MCP。", name)
	}
	id, err := newCustomTemplateID()
	if err != nil {
		return StaffAgent{}, err
	}
	template := StaffAgent{
		ID:      id,
		Name:    name,
		Role:    role,
		Summary: summary,
		Skills:  []StaffSkill{},
		Persona: persona,
		Custom:  true,
	}
	skillDir := filepath.Join(s.staffRoot(), "templates", id, "skills")
	if err := os.MkdirAll(skillDir, 0o700); err != nil {
		return StaffAgent{}, err
	}
	skillID := strings.TrimSpace(input.SkillID)
	skillDesc := strings.TrimSpace(input.SkillDesc)
	skillBody := strings.TrimSpace(input.SkillBody)
	if skillID != "" || skillDesc != "" || skillBody != "" || strings.TrimSpace(input.SkillName) != "" {
		if !skillNamePattern.MatchString(skillID) {
			return StaffAgent{}, fmt.Errorf("技能名需要是小写字母、数字和连字符")
		}
		if skillDesc == "" || skillBody == "" {
			return StaffAgent{}, fmt.Errorf("技能需要说明和正文")
		}
		skillName := strings.TrimSpace(input.SkillName)
		if skillName == "" {
			skillName = skillID
		}
		content := fmt.Sprintf("---\nname: %s\ndescription: %s\n---\n\n# %s\n\n%s\n", skillID, skillDesc, skillName, skillBody)
		target := filepath.Join(skillDir, skillID)
		if err := os.MkdirAll(target, 0o700); err != nil {
			return StaffAgent{}, err
		}
		if err := os.WriteFile(filepath.Join(target, "SKILL.md"), []byte(content), 0o600); err != nil {
			return StaffAgent{}, err
		}
		template.Skills = []StaffSkill{{ID: skillID, Name: skillName}}
	}
	custom, err := s.readCustomTemplates()
	if err != nil {
		return StaffAgent{}, err
	}
	custom = append(custom, template)
	if err := writeJSONFile(s.customTemplatePath(), customTemplateFile{Templates: custom}); err != nil {
		return StaffAgent{}, err
	}
	return template, nil
}

func (s *Supervisor) DeleteHire(hireID string) error {
	hire, err := s.readHire(hireID)
	if err != nil {
		return err
	}
	index, err := s.readHireIndex()
	if err != nil {
		return err
	}
	next := make([]hireRecord, 0, len(index.Hires))
	for _, item := range index.Hires {
		if item.ID == hire.ID {
			continue
		}
		next = append(next, item)
	}
	index.Hires = next
	if err := s.writeHireIndex(index); err != nil {
		return err
	}
	return os.RemoveAll(filepath.Join(s.staffRoot(), "hires", hire.ID))
}

func (s *Supervisor) AddHireSkill(hireID, skillID, title, description, body string) (StaffHire, error) {
	if _, err := s.readHire(hireID); err != nil {
		return StaffHire{}, err
	}
	skillID = strings.TrimSpace(skillID)
	if !skillNamePattern.MatchString(skillID) {
		return StaffHire{}, fmt.Errorf("技能名需要是小写字母、数字和连字符")
	}
	description = strings.TrimSpace(description)
	body = strings.TrimSpace(body)
	if description == "" || body == "" {
		return StaffHire{}, fmt.Errorf("技能需要说明和正文")
	}
	if title = strings.TrimSpace(title); title == "" {
		title = skillID
	}
	dir := filepath.Join(s.staffRoot(), "hires", hireID, "skills", skillID)
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return StaffHire{}, err
	}
	content := fmt.Sprintf("---\nname: %s\ndescription: %s\n---\n\n# %s\n\n%s\n", skillID, description, title, body)
	if err := os.WriteFile(filepath.Join(dir, "SKILL.md"), []byte(content), 0o600); err != nil {
		return StaffHire{}, err
	}
	return s.readHire(hireID)
}

func (s *Supervisor) InjectMarketSkillToHire(hireID, skillID string) (StaffHire, error) {
	if _, err := s.readHire(hireID); err != nil {
		return StaffHire{}, err
	}
	skillID = strings.TrimSpace(skillID)
	if !skillNamePattern.MatchString(skillID) {
		return StaffHire{}, fmt.Errorf("技能名无效")
	}
	srcRoot := s.publicSkillDir()
	src := filepath.Join(srcRoot, skillID)
	if err := ensureInside(srcRoot, src); err != nil {
		return StaffHire{}, fmt.Errorf("技能市场里没有这个技能")
	}
	if _, err := os.Stat(filepath.Join(src, "SKILL.md")); err != nil {
		return StaffHire{}, fmt.Errorf("技能市场里没有这个技能")
	}
	destRoot := filepath.Join(s.staffRoot(), "hires", hireID, "skills")
	if _, err := findHireSkillDir(destRoot, skillID); err == nil {
		return StaffHire{}, fmt.Errorf("这名员工已经有这个技能")
	}
	if err := os.MkdirAll(destRoot, 0o700); err != nil {
		return StaffHire{}, err
	}
	dest := filepath.Join(destRoot, skillID)
	if err := ensureInside(destRoot, dest); err != nil {
		return StaffHire{}, fmt.Errorf("技能名无效")
	}
	if err := copySkillDir(src, dest); err != nil {
		_ = os.RemoveAll(dest)
		return StaffHire{}, err
	}
	return s.readHire(hireID)
}

func (s *Supervisor) RemoveHireSkill(hireID, skillID string) (StaffHire, error) {
	if _, err := s.readHire(hireID); err != nil {
		return StaffHire{}, err
	}
	destRoot := filepath.Join(s.staffRoot(), "hires", hireID, "skills")
	dir, err := findHireSkillDir(destRoot, skillID)
	if err != nil {
		return StaffHire{}, err
	}
	if err := os.RemoveAll(dir); err != nil {
		return StaffHire{}, err
	}
	return s.readHire(hireID)
}

func findHireSkillDir(skillsRoot, skillID string) (string, error) {
	skillID = strings.TrimSpace(skillID)
	if !skillNamePattern.MatchString(skillID) {
		return "", fmt.Errorf("技能名无效")
	}
	direct := filepath.Join(skillsRoot, skillID)
	if err := ensureInside(skillsRoot, direct); err == nil {
		if _, err := os.Stat(filepath.Join(direct, "SKILL.md")); err == nil {
			return direct, nil
		}
	}
	entries, err := os.ReadDir(skillsRoot)
	if err != nil {
		if os.IsNotExist(err) {
			return "", fmt.Errorf("这名员工没有这个技能")
		}
		return "", err
	}
	for _, entry := range entries {
		if !entry.IsDir() {
			continue
		}
		raw, err := os.ReadFile(filepath.Join(skillsRoot, entry.Name(), "SKILL.md"))
		if err != nil {
			continue
		}
		id := entry.Name()
		for _, line := range strings.Split(string(raw), "\n") {
			if strings.HasPrefix(line, "name:") {
				id = strings.TrimSpace(strings.TrimPrefix(line, "name:"))
				break
			}
		}
		if id != skillID {
			continue
		}
		dir := filepath.Join(skillsRoot, entry.Name())
		if err := ensureInside(skillsRoot, dir); err != nil {
			return "", fmt.Errorf("这名员工没有这个技能")
		}
		return dir, nil
	}
	return "", fmt.Errorf("这名员工没有这个技能")
}

func (s *Supervisor) InjectHireMemory(hireID, note string) (StaffHire, error) {
	hire, err := s.readHire(hireID)
	if err != nil {
		return StaffHire{}, err
	}
	note = strings.TrimSpace(note)
	if note == "" {
		return StaffHire{}, fmt.Errorf("记忆内容不能为空")
	}
	next := strings.TrimSpace(hire.Memory)
	if next != "" {
		next += "\n"
	}
	next += "- " + note
	if utf8.RuneCountInString(next) > 6000 {
		runes := []rune(next)
		next = string(runes[len(runes)-6000:])
	}
	path := filepath.Join(s.staffRoot(), "hires", hireID, "memory.md")
	if err := os.WriteFile(path, []byte(next+"\n"), 0o600); err != nil {
		return StaffHire{}, err
	}
	return s.readHire(hireID)
}

func (s *Supervisor) ConnectHireMCP(hireID string, server StaffMCP) (StaffHire, error) {
	if _, err := s.readHire(hireID); err != nil {
		return StaffHire{}, err
	}
	server.ServerName = strings.TrimSpace(server.ServerName)
	server.Transport = strings.TrimSpace(server.Transport)
	server.URL = strings.TrimSpace(server.URL)
	server.Command = strings.TrimSpace(server.Command)
	if !mcpNamePattern.MatchString(server.ServerName) {
		return StaffHire{}, fmt.Errorf("MCP 名称需要是 1 到 32 位字母、数字、下划线或连字符")
	}
	switch server.Transport {
	case "streamable-http":
		if !strings.HasPrefix(server.URL, "http://") && !strings.HasPrefix(server.URL, "https://") {
			return StaffHire{}, fmt.Errorf("MCP 地址需要是 http 或 https")
		}
		server.Command = ""
		server.Args = nil
	case "stdio":
		if server.Command == "" {
			return StaffHire{}, fmt.Errorf("stdio MCP 需要启动命令")
		}
		server.URL = ""
	default:
		return StaffHire{}, fmt.Errorf("MCP 传输方式只支持 streamable-http 或 stdio")
	}
	path := filepath.Join(s.staffRoot(), "hires", hireID, "mcp.json")
	file := mcpFile{Servers: []StaffMCP{}}
	if raw, err := os.ReadFile(path); err == nil {
		_ = json.Unmarshal(raw, &file)
	}
	replaced := false
	for i, item := range file.Servers {
		if item.ServerName == server.ServerName {
			file.Servers[i] = server
			replaced = true
			break
		}
	}
	if !replaced {
		file.Servers = append(file.Servers, server)
	}
	if err := writeJSONFile(path, file); err != nil {
		return StaffHire{}, err
	}
	return s.readHire(hireID)
}

func (s *Supervisor) readAccountCatalog() ([]AccountWorkspace, error) {
	raw, err := os.ReadFile(filepath.Join(s.Cfg.DSHHome, accountWorkspaceFile))
	if err != nil {
		if os.IsNotExist(err) {
			return []AccountWorkspace{}, nil
		}
		return nil, err
	}
	var catalog accountWorkspaceCatalog
	if err := json.Unmarshal(raw, &catalog); err != nil {
		return nil, err
	}
	if catalog.Accounts == nil {
		return []AccountWorkspace{}, nil
	}
	return catalog.Accounts, nil
}

func (s *Supervisor) accountProfilePath(accountID string) string {
	return filepath.Join(s.staffRoot(), "accounts", accountID, "profile.json")
}

func (s *Supervisor) readAccountPositioning(accountID string) (string, error) {
	raw, err := os.ReadFile(s.accountProfilePath(accountID))
	if err != nil {
		if os.IsNotExist(err) {
			return "", nil
		}
		return "", err
	}
	var profile accountProfile
	if err := json.Unmarshal(raw, &profile); err != nil {
		return "", err
	}
	return strings.TrimSpace(profile.Positioning), nil
}

func (s *Supervisor) staffAccount(account AccountWorkspace) (StaffAccount, error) {
	positioning, err := s.readAccountPositioning(account.ID)
	if err != nil {
		return StaffAccount{}, err
	}
	return StaffAccount{
		ID:          account.ID,
		Platform:    account.Platform,
		Title:       account.Title,
		Path:        account.Path,
		Positioning: positioning,
	}, nil
}

func (s *Supervisor) SaveAccountPositioning(accountID, positioning string) (StaffAccount, error) {
	account, err := s.findAccountWorkspace(accountID)
	if err != nil {
		return StaffAccount{}, err
	}
	positioning = strings.TrimSpace(positioning)
	if utf8.RuneCountInString(positioning) > 2000 {
		return StaffAccount{}, fmt.Errorf("创作定位请控制在 2000 字以内")
	}
	if err := os.MkdirAll(filepath.Dir(s.accountProfilePath(account.ID)), 0o700); err != nil {
		return StaffAccount{}, err
	}
	if err := writeJSONFile(s.accountProfilePath(account.ID), accountProfile{Positioning: positioning}); err != nil {
		return StaffAccount{}, err
	}
	return s.staffAccount(account)
}

func (s *Supervisor) findAccountWorkspace(accountID string) (AccountWorkspace, error) {
	accounts, err := s.readAccountCatalog()
	if err != nil {
		return AccountWorkspace{}, err
	}
	for _, account := range accounts {
		if account.ID == accountID {
			return account, nil
		}
	}
	return AccountWorkspace{}, fmt.Errorf("账号不存在")
}

func (s *Supervisor) customTemplatePath() string {
	return filepath.Join(s.staffRoot(), "templates.json")
}

func (s *Supervisor) readCustomTemplates() ([]StaffAgent, error) {
	raw, err := os.ReadFile(s.customTemplatePath())
	if err != nil {
		if os.IsNotExist(err) {
			return []StaffAgent{}, nil
		}
		return nil, err
	}
	var file customTemplateFile
	if err := json.Unmarshal(raw, &file); err != nil {
		return nil, err
	}
	if file.Templates == nil {
		return []StaffAgent{}, nil
	}
	for i := range file.Templates {
		file.Templates[i].Custom = true
		if file.Templates[i].Skills == nil {
			file.Templates[i].Skills = []StaffSkill{}
		}
	}
	return file.Templates, nil
}

func (s *Supervisor) templateSkillSource(template StaffAgent) string {
	if template.Custom || strings.HasPrefix(template.ID, "staff-custom-") {
		return filepath.Join(s.staffRoot(), "templates", template.ID, "skills")
	}
	return filepath.Join(s.pluginDir(), "staff", strings.TrimPrefix(template.ID, "staff-"), "skills")
}

func (s *Supervisor) findTemplate(templateID string) (StaffAgent, error) {
	market, err := s.StaffMarket()
	if err != nil {
		return StaffAgent{}, err
	}
	for _, item := range market.Templates {
		if item.ID == templateID {
			return item, nil
		}
	}
	return StaffAgent{}, fmt.Errorf("员工模板不存在")
}

func (s *Supervisor) listHires() ([]StaffHire, error) {
	index, err := s.readHireIndex()
	if err != nil {
		return nil, err
	}
	out := make([]StaffHire, 0, len(index.Hires))
	for _, item := range index.Hires {
		hire, err := s.readHire(item.ID)
		if err != nil {
			return nil, err
		}
		out = append(out, hire)
	}
	return out, nil
}

func (s *Supervisor) readHire(id string) (StaffHire, error) {
	if !strings.HasPrefix(id, "hire-") || strings.Contains(id, "/") || strings.Contains(id, "..") {
		return StaffHire{}, fmt.Errorf("雇佣员工不存在")
	}
	dir := filepath.Join(s.staffRoot(), "hires", id)
	raw, err := os.ReadFile(filepath.Join(dir, "hire.json"))
	if err != nil {
		if os.IsNotExist(err) {
			return StaffHire{}, fmt.Errorf("雇佣员工不存在")
		}
		return StaffHire{}, err
	}
	var record hireRecord
	if err := json.Unmarshal(raw, &record); err != nil {
		return StaffHire{}, err
	}
	memory, err := os.ReadFile(filepath.Join(dir, "memory.md"))
	if err != nil && !os.IsNotExist(err) {
		return StaffHire{}, err
	}
	mcp := mcpFile{Servers: []StaffMCP{}}
	if raw, err := os.ReadFile(filepath.Join(dir, "mcp.json")); err == nil {
		_ = json.Unmarshal(raw, &mcp)
	}
	status := mcpStatusFile{Servers: []StaffMCPStatus{}}
	if raw, err := os.ReadFile(filepath.Join(dir, "mcp-status.json")); err == nil {
		_ = json.Unmarshal(raw, &status)
	}
	if mcp.Servers == nil {
		mcp.Servers = []StaffMCP{}
	}
	if status.Servers == nil {
		status.Servers = []StaffMCPStatus{}
	}
	return StaffHire{
		ID:          record.ID,
		PresetID:    record.PresetID,
		TemplateID:  record.TemplateID,
		Name:        record.Name,
		Role:        record.Role,
		AccountID:   record.AccountID,
		AccountName: record.AccountName,
		AccountPath: record.AccountPath,
		Skills:      listSkillFiles(filepath.Join(dir, "skills")),
		Memory:      strings.TrimSpace(string(memory)),
		MCP:         mcp.Servers,
		MCPStatus:   status.Servers,
		Ready:       record.Ready,
		Error:       record.Error,
	}, nil
}

func (s *Supervisor) readHireIndex() (hireIndex, error) {
	raw, err := os.ReadFile(filepath.Join(s.staffRoot(), "hires.json"))
	if err != nil {
		if os.IsNotExist(err) {
			return hireIndex{Hires: []hireRecord{}}, nil
		}
		return hireIndex{}, err
	}
	var index hireIndex
	if err := json.Unmarshal(raw, &index); err != nil {
		return hireIndex{}, err
	}
	if index.Hires == nil {
		index.Hires = []hireRecord{}
	}
	return index, nil
}

func (s *Supervisor) writeHireIndex(index hireIndex) error {
	if err := os.MkdirAll(s.staffRoot(), 0o700); err != nil {
		return err
	}
	return writeJSONFile(filepath.Join(s.staffRoot(), "hires.json"), index)
}

func listSkillFiles(dir string) []StaffSkill {
	entries, err := os.ReadDir(dir)
	if err != nil {
		return []StaffSkill{}
	}
	out := make([]StaffSkill, 0, len(entries))
	for _, entry := range entries {
		if !entry.IsDir() {
			continue
		}
		raw, err := os.ReadFile(filepath.Join(dir, entry.Name(), "SKILL.md"))
		if err != nil {
			continue
		}
		id := entry.Name()
		name := entry.Name()
		for _, line := range strings.Split(string(raw), "\n") {
			if strings.HasPrefix(line, "name:") {
				id = strings.TrimSpace(strings.TrimPrefix(line, "name:"))
			}
			if strings.HasPrefix(line, "# ") {
				name = strings.TrimSpace(strings.TrimPrefix(line, "# "))
				break
			}
		}
		out = append(out, StaffSkill{ID: id, Name: name})
	}
	return out
}

func copyTemplateSkillsIfPresent(source, dest string) error {
	if _, err := os.Stat(source); err != nil {
		if os.IsNotExist(err) {
			return nil
		}
		return err
	}
	return copyTemplateSkills(source, dest)
}

func copyTemplateSkills(source, dest string) error {
	entries, err := os.ReadDir(source)
	if err != nil {
		return err
	}
	for _, entry := range entries {
		if !entry.IsDir() {
			continue
		}
		from := filepath.Join(source, entry.Name(), "SKILL.md")
		raw, err := os.ReadFile(from)
		if err != nil {
			return err
		}
		targetDir := filepath.Join(dest, entry.Name())
		if err := os.MkdirAll(targetDir, 0o700); err != nil {
			return err
		}
		if err := os.WriteFile(filepath.Join(targetDir, "SKILL.md"), raw, 0o600); err != nil {
			return err
		}
	}
	return nil
}

func writeJSONFile(path string, value any) error {
	raw, err := json.MarshalIndent(value, "", "  ")
	if err != nil {
		return err
	}
	return os.WriteFile(path, append(raw, '\n'), 0o600)
}

func newHireID() (string, error) {
	var buf [6]byte
	if _, err := rand.Read(buf[:]); err != nil {
		return "", err
	}
	return "hire-" + hex.EncodeToString(buf[:]), nil
}

func newCustomTemplateID() (string, error) {
	var buf [6]byte
	if _, err := rand.Read(buf[:]); err != nil {
		return "", err
	}
	return "staff-custom-" + hex.EncodeToString(buf[:]), nil
}
