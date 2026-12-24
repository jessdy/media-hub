package harness

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"sync"
	"testing"
	"time"

	"media-hub/internal/config"
	"media-hub/internal/db"
	"media-hub/internal/models"
)

type recordingNotifier struct {
	mu    sync.Mutex
	calls []string
}

func (n *recordingNotifier) PublishResult(_ context.Context, task *models.PublishTask, account *models.Account, post *models.Post) {
	n.mu.Lock()
	defer n.mu.Unlock()
	title := ""
	if post != nil {
		title = post.Title
	}
	name := ""
	if account != nil {
		name = account.DisplayName
	}
	status := ""
	if task != nil {
		status = string(task.Status)
	}
	n.calls = append(n.calls, status+"|"+name+"|"+title)
}

func (n *recordingNotifier) snapshot() []string {
	n.mu.Lock()
	defer n.mu.Unlock()
	out := make([]string, len(n.calls))
	copy(out, n.calls)
	return out
}

func TestStudioPublishSyncNotifiesOnce(t *testing.T) {
	url := os.Getenv("AI_TEST_DATABASE_URL")
	if url == "" {
		url = "postgres://jessdy@127.0.0.1:5432/media_hub_agent_test?sslmode=disable"
	}
	if err := db.Migrate(url); err != nil {
		t.Skipf("test database unavailable: %v", err)
	}
	ctx := context.Background()
	pool, err := db.Connect(ctx, url)
	if err != nil {
		t.Skipf("test database unavailable: %v", err)
	}
	store := db.NewStore(pool)
	t.Cleanup(pool.Close)

	account := &models.Account{
		Platform:        models.PlatformXHS,
		DisplayName:     "通知测试账号",
		Status:          models.AccountLoginOK,
		ObscuraIdentity: "notify-test-" + time.Now().Format("150405.000000000"),
		FingerprintSeed: 1,
		StoragePath:     t.TempDir(),
		Timezone:        "Asia/Shanghai",
	}
	if err := store.CreateAccount(ctx, account); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if err := store.DeleteAccount(context.Background(), account.ID); err != nil {
			t.Errorf("cleanup account: %v", err)
		}
	})

	home := t.TempDir()
	workspace := t.TempDir()
	accountPath := filepath.Join(workspace, "accounts", account.ID.String())
	hireID := "hire-notify-test"
	catalog, _ := json.Marshal(accountWorkspaceCatalog{Accounts: []AccountWorkspace{{
		ID: account.ID.String(), Platform: "xhs", Title: account.DisplayName, Path: accountPath,
	}}})
	if err := os.WriteFile(filepath.Join(home, accountWorkspaceFile), catalog, 0o600); err != nil {
		t.Fatal(err)
	}
	hireDir := filepath.Join(home, "media-hub-staff", "hires", hireID)
	if err := os.MkdirAll(filepath.Join(hireDir, "skills", "xhs-publish", "state"), 0o700); err != nil {
		t.Fatal(err)
	}
	hireRaw, _ := json.Marshal(map[string]any{
		"id": hireID, "accountId": account.ID.String(), "accountName": account.DisplayName, "accountPath": accountPath,
	})
	if err := os.WriteFile(filepath.Join(hireDir, "hire.json"), hireRaw, 0o600); err != nil {
		t.Fatal(err)
	}
	ledger := fmt.Sprintf(`{
	  "records": [{
	    "id": "notify-note",
	    "title": "飞书通知测试稿",
	    "noteId": "note-notify-1",
	    "status": "published",
	    "publishedAt": %q,
	    "account": "通知测试账号"
	  }, {
	    "id": "notify-old-note",
	    "title": "历史回填测试稿",
	    "noteId": "note-notify-old",
	    "status": "published",
	    "publishedAt": "2026-12-20T21:00:00+08:00",
	    "account": "通知测试账号"
	  }]
	}`, time.Now().UTC().Format(time.RFC3339))
	if err := os.WriteFile(filepath.Join(hireDir, "skills", "xhs-publish", "state", "published.json"), []byte(ledger), 0o600); err != nil {
		t.Fatal(err)
	}

	notes := &recordingNotifier{}
	s := &Supervisor{
		Cfg:      &config.Config{DSHEnabled: true, DSHHome: home, DSHWorkspace: workspace},
		Accounts: store,
		Notify:   notes,
	}
	if err := s.SyncPublishedContent(ctx); err != nil {
		t.Fatal(err)
	}
	if got := notes.snapshot(); len(got) != 1 || got[0] != "success|通知测试账号|飞书通知测试稿" {
		t.Fatalf("first sync notices = %v", got)
	}
	var oldTasks int
	if err := pool.QueryRow(ctx, `SELECT count(*) FROM publish_tasks t JOIN posts p ON p.id = t.post_id WHERE p.platform_fields->>'dsh_id' = 'notify-old-note'`).Scan(&oldTasks); err != nil {
		t.Fatal(err)
	}
	if oldTasks != 1 {
		t.Fatalf("historical publish tasks = %d", oldTasks)
	}

	s.contentSyncedAt = time.Time{}
	if err := s.SyncPublishedContent(ctx); err != nil {
		t.Fatal(err)
	}
	if got := notes.snapshot(); len(got) != 1 {
		t.Fatalf("repeat sync notices = %v", got)
	}

	var postID string
	if err := pool.QueryRow(ctx, `SELECT id FROM posts WHERE platform_fields->>'dsh_id' = 'notify-note'`).Scan(&postID); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if _, err := pool.Exec(context.Background(), `DELETE FROM posts WHERE id = $1`, postID); err != nil {
			t.Errorf("cleanup post: %v", err)
		}
		if _, err := pool.Exec(context.Background(), `DELETE FROM posts WHERE platform_fields->>'dsh_id' = 'notify-old-note'`); err != nil {
			t.Errorf("cleanup old post: %v", err)
		}
	})
}

func TestStudioPublishShouldNotifyRecentOnly(t *testing.T) {
	now := time.Date(2026, 12, 22, 11, 0, 0, 0, time.FixedZone("CST", 8*3600))
	if studioPublishShouldNotify(time.Time{}, now) {
		t.Fatal("zero publish time should not notify")
	}
	if !studioPublishShouldNotify(now.Add(-2*time.Minute), now) {
		t.Fatal("recent publish should notify")
	}
	if studioPublishShouldNotify(now.Add(-16*time.Minute), now) {
		t.Fatal("historical publish should not notify")
	}
	if studioPublishShouldNotify(now.Add(3*time.Minute), now) {
		t.Fatal("future publish time should not notify")
	}
}
