package harness

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"

	"github.com/google/uuid"

	"media-hub/internal/models"
)

const (
	accountWorkspaceDir  = "accounts"
	accountWorkspaceFile = "media-hub-accounts.json"
)

// AccountWorkspace is one Media Hub account projected as a dsh workspace.
type AccountWorkspace struct {
	ID       string `json:"id"`
	Platform string `json:"platform"`
	Title    string `json:"title"`
	Path     string `json:"path"`
}

type accountWorkspaceCatalog struct {
	Accounts []AccountWorkspace `json:"accounts"`
}

func platformLabel(platform models.Platform) string {
	switch platform {
	case models.PlatformXHS:
		return "小红书"
	case models.PlatformWechatMP:
		return "公众号"
	case models.PlatformBaijiahao:
		return "百家号"
	case models.PlatformToutiao:
		return "头条"
	case models.PlatformX:
		return "X"
	default:
		return string(platform)
	}
}

func accountTitle(acc models.Account, nameCount map[string]int) string {
	name := strings.TrimSpace(acc.DisplayName)
	if name == "" {
		name = "未命名账号"
	}
	if nameCount[name] > 1 {
		return name + " · " + platformLabel(acc.Platform)
	}
	return name
}

// BuildAccountWorkspaces maps each account onto a dedicated directory.
func BuildAccountWorkspaces(workspaceRoot string, accounts []models.Account) []AccountWorkspace {
	nameCount := map[string]int{}
	for _, acc := range accounts {
		name := strings.TrimSpace(acc.DisplayName)
		if name == "" {
			name = "未命名账号"
		}
		nameCount[name]++
	}
	out := make([]AccountWorkspace, 0, len(accounts))
	for _, acc := range accounts {
		if acc.ID == uuid.Nil {
			continue
		}
		out = append(out, AccountWorkspace{
			ID:       acc.ID.String(),
			Platform: string(acc.Platform),
			Title:    accountTitle(acc, nameCount),
			Path:     filepath.Join(workspaceRoot, accountWorkspaceDir, acc.ID.String()),
		})
	}
	return out
}

// SyncAccountWorkspaces creates one folder per account and writes the catalog dsh reads.
func SyncAccountWorkspaces(home, workspaceRoot string, accounts []models.Account) error {
	if err := os.MkdirAll(home, 0o700); err != nil {
		return err
	}
	items := BuildAccountWorkspaces(workspaceRoot, accounts)
	for _, item := range items {
		if err := os.MkdirAll(item.Path, 0o755); err != nil {
			return err
		}
	}
	raw, err := json.MarshalIndent(accountWorkspaceCatalog{Accounts: items}, "", "  ")
	if err != nil {
		return err
	}
	path := filepath.Join(home, accountWorkspaceFile)
	tmp := path + ".tmp"
	if err := os.WriteFile(tmp, append(raw, '\n'), 0o600); err != nil {
		return err
	}
	return os.Rename(tmp, path)
}
