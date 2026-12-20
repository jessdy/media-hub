package harness

import (
	"encoding/json"
	"os"
	"path/filepath"
	"testing"

	"github.com/google/uuid"

	"media-hub/internal/models"
)

func TestBuildAccountWorkspacesDedupesTitles(t *testing.T) {
	root := "/tmp/dsh-workspace"
	a := models.Account{ID: uuid.MustParse("18b412e6-21f0-4d89-b9e6-70b35d6b55a1"), Platform: models.PlatformXHS, DisplayName: "同名"}
	b := models.Account{ID: uuid.MustParse("54a1ae8c-340d-43cb-b057-e67e3de736da"), Platform: models.PlatformWechatMP, DisplayName: "同名"}
	c := models.Account{ID: uuid.MustParse("ee8c888b-bb22-43eb-80cf-680db6bb63ac"), Platform: models.PlatformXHS, DisplayName: "独立"}
	got := BuildAccountWorkspaces(root, []models.Account{a, b, c})
	if len(got) != 3 {
		t.Fatalf("len=%d", len(got))
	}
	if got[0].Title != "同名 · 小红书" || got[1].Title != "同名 · 公众号" || got[2].Title != "独立" {
		t.Fatalf("titles=%q %q %q", got[0].Title, got[1].Title, got[2].Title)
	}
	if got[0].Path != filepath.Join(root, "accounts", a.ID.String()) {
		t.Fatalf("path=%s", got[0].Path)
	}
}

func TestSyncAccountWorkspacesWritesCatalogAndDirs(t *testing.T) {
	home := t.TempDir()
	root := t.TempDir()
	acc := models.Account{
		ID:          uuid.MustParse("18b412e6-21f0-4d89-b9e6-70b35d6b55a1"),
		Platform:    models.PlatformXHS,
		DisplayName: "A",
	}
	if err := SyncAccountWorkspaces(home, root, []models.Account{acc}); err != nil {
		t.Fatal(err)
	}
	dir := filepath.Join(root, "accounts", acc.ID.String())
	if st, err := os.Stat(dir); err != nil || !st.IsDir() {
		t.Fatalf("missing account dir: %v", err)
	}
	raw, err := os.ReadFile(filepath.Join(home, accountWorkspaceFile))
	if err != nil {
		t.Fatal(err)
	}
	var file accountWorkspaceCatalog
	if err := json.Unmarshal(raw, &file); err != nil {
		t.Fatal(err)
	}
	if len(file.Accounts) != 1 || file.Accounts[0].Title != "A" {
		t.Fatalf("catalog=%s", raw)
	}
}
