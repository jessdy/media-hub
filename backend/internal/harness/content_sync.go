package harness

import (
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"time"

	"github.com/google/uuid"

	"media-hub/internal/models"
)

// StudioContent is one dsh-created or published item ready to enter Media Hub.
type StudioContent struct {
	AccountID   string
	AccountName string
	Platform    string
	DSHID       string
	Title       string
	Body        string
	Images      []string
	Topics      []string
	NoteID      string
	RemoteURL   string
	Status      string
	Published   bool
	PublishedAt time.Time
	SourceDir   string
}

type publishLedgerFile struct {
	Records []publishLedgerRecord `json:"records"`
}

type publishLedgerRecord struct {
	ID          string   `json:"id"`
	Title       string   `json:"title"`
	NoteID      string   `json:"noteId"`
	Status      string   `json:"status"`
	PublishedAt string   `json:"publishedAt"`
	Account     string   `json:"account"`
	Topics      []string `json:"topics"`
}

type studioManifest struct {
	Account   string   `json:"account"`
	ID        string   `json:"id"`
	Title     string   `json:"title"`
	Body      string   `json:"body"`
	Topics    []string `json:"topics"`
	Images    []string `json:"images"`
	PlannedAt string   `json:"plannedAt"`
}

func studioContentKey(item StudioContent) string {
	if item.NoteID != "" {
		return "note:" + item.NoteID
	}
	if item.Published {
		return "pub:" + item.AccountID + ":" + item.DSHID
	}
	return "draft:" + item.AccountID + ":" + item.DSHID
}

func publishedStatus(status string) bool {
	switch strings.ToLower(strings.TrimSpace(status)) {
	case "published", "reviewing", "already_published":
		return true
	default:
		return false
	}
}

func parseStudioTime(raw string) time.Time {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return time.Time{}
	}
	for _, layout := range []string{time.RFC3339, "2006-01-02T15:04:05Z07:00", "2006-01-02 15:04:05", "2006-01-02 15:04", "2006-01-02"} {
		if t, err := time.ParseInLocation(layout, raw, time.Local); err == nil {
			return t
		}
		if t, err := time.Parse(layout, raw); err == nil {
			return t
		}
	}
	return time.Time{}
}

func readJSONFile(path string, dst any) error {
	raw, err := os.ReadFile(path)
	if err != nil {
		return err
	}
	return json.Unmarshal(raw, dst)
}

func listPNG(dir string) []string {
	entries, err := os.ReadDir(dir)
	if err != nil {
		return nil
	}
	var out []string
	for _, entry := range entries {
		if entry.IsDir() {
			continue
		}
		name := entry.Name()
		if strings.HasSuffix(strings.ToLower(name), ".png") {
			out = append(out, filepath.Join(dir, name))
		}
	}
	sort.Strings(out)
	return out
}

func readCopyFile(dir string) string {
	for _, name := range []string{"copy.md", "文案.md", "body.md"} {
		raw, err := os.ReadFile(filepath.Join(dir, name))
		if err != nil {
			continue
		}
		text := strings.TrimSpace(string(raw))
		if text != "" {
			return text
		}
	}
	return ""
}

func absImages(dir string, rels []string) []string {
	var out []string
	for _, rel := range rels {
		rel = strings.TrimSpace(rel)
		if rel == "" {
			continue
		}
		path := rel
		if !filepath.IsAbs(rel) {
			path = filepath.Join(dir, rel)
		}
		if st, err := os.Stat(path); err == nil && !st.IsDir() {
			out = append(out, path)
		}
	}
	return out
}

func matchOutputDir(accountPath, dshID string) string {
	if accountPath == "" || dshID == "" {
		return ""
	}
	root := filepath.Join(accountPath, "output")
	exact := filepath.Join(root, dshID)
	if st, err := os.Stat(exact); err == nil && st.IsDir() {
		return exact
	}
	entries, err := os.ReadDir(root)
	if err != nil {
		return ""
	}
	prefix := dshID + "-"
	for _, entry := range entries {
		if entry.IsDir() && strings.HasPrefix(entry.Name(), prefix) {
			return filepath.Join(root, entry.Name())
		}
	}
	return ""
}

func fillFromOutput(item *StudioContent, dir string) {
	if item == nil || dir == "" {
		return
	}
	item.SourceDir = dir
	var mf studioManifest
	if err := readJSONFile(filepath.Join(dir, "manifest.json"), &mf); err == nil {
		if item.Title == "" {
			item.Title = strings.TrimSpace(mf.Title)
		}
		if item.Body == "" {
			item.Body = strings.TrimSpace(mf.Body)
		}
		if len(item.Topics) == 0 {
			item.Topics = mf.Topics
		}
		if item.DSHID == "" {
			item.DSHID = strings.TrimSpace(mf.ID)
		}
		if len(item.Images) == 0 {
			item.Images = absImages(dir, mf.Images)
		}
		if item.PublishedAt.IsZero() {
			item.PublishedAt = parseStudioTime(mf.PlannedAt)
		}
	}
	if item.Body == "" {
		item.Body = readCopyFile(dir)
	}
	if len(item.Images) == 0 {
		if cards := listPNG(filepath.Join(dir, "cards")); len(cards) > 0 {
			item.Images = cards
		} else {
			item.Images = listPNG(dir)
		}
	}
}

func (s *Supervisor) accountIndex() (map[string]AccountWorkspace, map[string]AccountWorkspace, error) {
	byID := map[string]AccountWorkspace{}
	byName := map[string]AccountWorkspace{}
	list, err := s.readAccountCatalog()
	if err != nil {
		return byID, byName, err
	}
	for _, item := range list {
		byID[item.ID] = item
		if title := strings.TrimSpace(item.Title); title != "" {
			byName[title] = item
		}
	}
	return byID, byName, nil
}

func (s *Supervisor) hireAccount(hireID string) (accountID, accountName, accountPath string) {
	hire, err := s.readHire(hireID)
	if err != nil {
		return "", "", ""
	}
	return hire.AccountID, hire.AccountName, hire.AccountPath
}

// DiscoverStudioContent scans dsh publish ledgers and account output folders.
func (s *Supervisor) DiscoverStudioContent() ([]StudioContent, error) {
	if s == nil || s.Cfg == nil {
		return nil, nil
	}
	byID, byName, err := s.accountIndex()
	if err != nil {
		return nil, err
	}
	merged := map[string]StudioContent{}
	put := func(item StudioContent) {
		if item.AccountID == "" && item.AccountName != "" {
			if acc, ok := byName[item.AccountName]; ok {
				item.AccountID = acc.ID
				item.Platform = acc.Platform
				if item.AccountName == "" {
					item.AccountName = acc.Title
				}
			}
		}
		if item.AccountID == "" || strings.TrimSpace(item.Title) == "" {
			return
		}
		if acc, ok := byID[item.AccountID]; ok {
			if item.AccountName == "" {
				item.AccountName = acc.Title
			}
			if item.Platform == "" {
				item.Platform = acc.Platform
			}
			if item.SourceDir == "" {
				fillFromOutput(&item, matchOutputDir(acc.Path, item.DSHID))
			}
		}
		key := item.AccountID + ":" + item.DSHID
		if item.DSHID == "" {
			key = studioContentKey(item)
		}
		prev, ok := merged[key]
		if !ok {
			merged[key] = item
			return
		}
		if item.Published && !prev.Published {
			prev.Published = true
			prev.Status = item.Status
			prev.NoteID = item.NoteID
			prev.PublishedAt = item.PublishedAt
		}
		if prev.Title == "" {
			prev.Title = item.Title
		}
		if prev.Body == "" {
			prev.Body = item.Body
		}
		if len(prev.Images) == 0 {
			prev.Images = item.Images
		}
		if len(prev.Topics) == 0 {
			prev.Topics = item.Topics
		}
		if prev.NoteID == "" {
			prev.NoteID = item.NoteID
		}
		if prev.RemoteURL == "" {
			prev.RemoteURL = item.RemoteURL
		}
		if prev.SourceDir == "" {
			prev.SourceDir = item.SourceDir
		}
		merged[key] = prev
	}

	hireRoot := filepath.Join(s.staffRoot(), "hires")
	_ = filepath.WalkDir(hireRoot, func(path string, d os.DirEntry, walkErr error) error {
		if walkErr != nil || d.IsDir() || d.Name() != "published.json" {
			return nil
		}
		var ledger publishLedgerFile
		if err := readJSONFile(path, &ledger); err != nil {
			return nil
		}
		hireID := hireIDFromPath(hireRoot, path)
		accountID, accountName, accountPath := s.hireAccount(hireID)
		for _, rec := range ledger.Records {
			if !publishedStatus(rec.Status) {
				continue
			}
			item := StudioContent{
				AccountID:   accountID,
				AccountName: firstNonEmpty(rec.Account, accountName),
				DSHID:       strings.TrimSpace(rec.ID),
				Title:       strings.TrimSpace(rec.Title),
				Topics:      rec.Topics,
				NoteID:      strings.TrimSpace(rec.NoteID),
				Status:      rec.Status,
				Published:   true,
				PublishedAt: parseStudioTime(rec.PublishedAt),
			}
			fillFromOutput(&item, matchOutputDir(accountPath, item.DSHID))
			put(item)
		}
		return nil
	})

	workspace := s.Cfg.DSHWorkspace
	accountsRoot := filepath.Join(workspace, accountWorkspaceDir)
	s.discoverWorkspaceLedgers(accountsRoot, put)
	s.discoverDailyResults(accountsRoot, put)
	s.discoverWechatPublishes(accountsRoot, put)
	s.discoverAIHotPublishes(accountsRoot, put)
	_ = filepath.WalkDir(accountsRoot, func(path string, d os.DirEntry, walkErr error) error {
		if walkErr != nil || d.IsDir() {
			return nil
		}
		if d.Name() != "manifest.json" && d.Name() != "copy.md" && d.Name() != "文案.md" {
			return nil
		}
		dir := filepath.Dir(path)
		rel, err := filepath.Rel(accountsRoot, dir)
		if err != nil {
			return nil
		}
		parts := strings.Split(rel, string(os.PathSeparator))
		if len(parts) < 2 || parts[1] != "output" {
			return nil
		}
		accountID := parts[0]
		folder := filepath.Base(dir)
		item := StudioContent{AccountID: accountID, SourceDir: dir, DSHID: folder}
		fillFromOutput(&item, dir)
		if item.Title == "" {
			item.Title = firstMarkdownTitle(item.Body)
		}
		if item.DSHID == "" || item.DSHID == folder {
			item.DSHID = folder
			for _, existing := range merged {
				if existing.AccountID == accountID && existing.DSHID != "" && studioFolderMatches(folder, existing.DSHID) {
					item.DSHID = existing.DSHID
					break
				}
			}
		}
		put(item)
		return nil
	})

	out := make([]StudioContent, 0, len(merged))
	for _, item := range merged {
		out = append(out, item)
	}
	sort.Slice(out, func(i, j int) bool {
		if out[i].PublishedAt.Equal(out[j].PublishedAt) {
			return out[i].Title < out[j].Title
		}
		return out[i].PublishedAt.Before(out[j].PublishedAt)
	})
	return out, nil
}

func hireIDFromPath(hireRoot, path string) string {
	rel, err := filepath.Rel(hireRoot, path)
	if err != nil {
		return ""
	}
	parts := strings.Split(rel, string(os.PathSeparator))
	if len(parts) == 0 {
		return ""
	}
	return parts[0]
}

func firstNonEmpty(values ...string) string {
	for _, value := range values {
		if strings.TrimSpace(value) != "" {
			return strings.TrimSpace(value)
		}
	}
	return ""
}

func firstMarkdownTitle(body string) string {
	for _, line := range strings.Split(body, "\n") {
		line = strings.TrimSpace(line)
		if strings.HasPrefix(line, "# ") {
			return strings.TrimSpace(strings.TrimPrefix(line, "# "))
		}
	}
	return ""
}

func remoteNoteURL(platform, noteID string) string {
	if noteID == "" {
		return ""
	}
	if platform == string(models.PlatformXHS) || platform == "xhs" {
		return "https://www.xiaohongshu.com/explore/" + noteID
	}
	return ""
}

func (s *Supervisor) SyncPublishedContent(ctx context.Context) error {
	if s == nil || !s.Enabled() || s.Accounts == nil {
		return nil
	}
	s.contentMu.Lock()
	defer s.contentMu.Unlock()
	if time.Since(s.contentSyncedAt) < 2*time.Second && s.contentSyncErr == nil {
		return nil
	}
	err := s.syncPublishedContentLocked(ctx)
	s.contentSyncedAt = time.Now()
	s.contentSyncErr = err
	return err
}

func (s *Supervisor) syncPublishedContentLocked(ctx context.Context) error {
	items, err := s.DiscoverStudioContent()
	if err != nil {
		return err
	}
	accounts, err := s.Accounts.ListAccounts(ctx, "")
	if err != nil {
		return err
	}
	byID := map[string]models.Account{}
	for _, acc := range accounts {
		byID[acc.ID.String()] = acc
	}
	touched := map[string]map[string]struct{}{}
	for _, item := range items {
		acc, ok := byID[item.AccountID]
		if !ok {
			continue
		}
		post, err := s.upsertStudioPost(ctx, acc, item)
		if err != nil {
			return err
		}
		if !item.Published {
			continue
		}
		task, fresh, err := s.upsertStudioPublishTask(ctx, acc, post.ID, item)
		if err != nil {
			return err
		}
		if fresh && s.Notify != nil && studioPublishShouldNotify(item.PublishedAt, time.Now()) {
			account := acc
			s.Notify.PublishResult(ctx, task, &account, post)
		}
		day := item.PublishedAt
		if day.IsZero() {
			day = time.Now()
		}
		loc := accountLocation(acc.Timezone)
		keyDay := day.In(loc).Format("2006-01-02")
		if touched[acc.ID.String()] == nil {
			touched[acc.ID.String()] = map[string]struct{}{}
		}
		touched[acc.ID.String()][keyDay] = struct{}{}
	}
	for accountID, days := range touched {
		acc := byID[accountID]
		loc := accountLocation(acc.Timezone)
		for day := range days {
			parsed, err := time.ParseInLocation("2006-01-02", day, loc)
			if err != nil {
				continue
			}
			n, err := s.Accounts.CountSuccessfulPublishesOnDay(ctx, acc.ID, parsed, acc.Timezone)
			if err != nil {
				return err
			}
			existing, err := s.Accounts.GetAccountMetricsOnDay(ctx, acc.ID, parsed)
			if err != nil {
				return err
			}
			postsNew := n
			if existing != nil && existing.PostsNew > postsNew {
				postsNew = existing.PostsNew
			}
			raw, _ := json.Marshal(map[string]any{
				"dsh_sync":  true,
				"posts_new": postsNew,
				"date":      day,
			})
			if err := s.Accounts.MergeDayActivity(ctx, acc.ID, parsed, postsNew, 0, true, false, raw); err != nil {
				return err
			}
		}
	}
	return nil
}

func (s *Supervisor) upsertStudioPost(ctx context.Context, acc models.Account, item StudioContent) (*models.Post, error) {
	fields := map[string]any{
		"source":     "dsh",
		"dsh_key":    studioContentKey(item),
		"dsh_id":     item.DSHID,
		"account_id": acc.ID.String(),
		"note_id":    item.NoteID,
		"topics":     item.Topics,
		"platform":   acc.Platform,
	}
	rawFields, _ := json.Marshal(fields)
	media, _ := json.Marshal(item.Images)
	status := models.PostReady
	if item.Published {
		status = models.PostArchived
	}
	var cover *string
	if len(item.Images) > 0 {
		cover = &item.Images[0]
	}
	existing, err := s.Accounts.FindPostByStudioRef(ctx, studioContentKey(item), item.NoteID, acc.ID.String(), item.DSHID)
	if err != nil {
		return nil, err
	}
	stamp := item.PublishedAt
	if stamp.IsZero() {
		stamp = time.Now()
	}
	if existing == nil {
		post := &models.Post{
			Title:          item.Title,
			Body:           item.Body,
			CoverPath:      cover,
			MediaPaths:     media,
			PlatformFields: rawFields,
			Status:         status,
		}
		if err := s.Accounts.CreatePost(ctx, post); err != nil {
			return nil, err
		}
		_ = s.Accounts.StampPostTimes(ctx, post.ID, stamp, stamp)
		post.CreatedAt = stamp
		post.UpdatedAt = stamp
		return post, nil
	}
	existing.Title = item.Title
	if item.Body != "" {
		existing.Body = item.Body
	}
	if cover != nil {
		existing.CoverPath = cover
	}
	if len(item.Images) > 0 {
		existing.MediaPaths = media
	}
	existing.PlatformFields = rawFields
	if item.Published || existing.Status != models.PostArchived {
		existing.Status = status
	}
	if err := s.Accounts.UpdatePost(ctx, existing); err != nil {
		return nil, err
	}
	_ = s.Accounts.StampPostTimes(ctx, existing.ID, existing.CreatedAt, stamp)
	return existing, nil
}

func (s *Supervisor) upsertStudioPublishTask(ctx context.Context, acc models.Account, postID uuid.UUID, item StudioContent) (*models.PublishTask, bool, error) {
	when := item.PublishedAt
	if when.IsZero() {
		when = time.Now()
	}
	url := strings.TrimSpace(item.RemoteURL)
	if url == "" {
		url = remoteNoteURL(string(acc.Platform), item.NoteID)
	}
	var remote *string
	if url != "" {
		remote = &url
	}
	existing, err := s.Accounts.FindPublishTaskByPostAccount(ctx, postID, acc.ID)
	if err != nil {
		return nil, false, err
	}
	if existing == nil {
		task := &models.PublishTask{
			PostID:      postID,
			AccountID:   acc.ID,
			ScheduledAt: when,
			Status:      models.TaskSuccess,
			RemoteURL:   remote,
			StartedAt:   &when,
			FinishedAt:  &when,
		}
		if err := s.Accounts.InsertPublishTask(ctx, task); err != nil {
			return nil, false, err
		}
		return task, true, nil
	}
	fresh := existing.Status != models.TaskSuccess
	existing.Status = models.TaskSuccess
	existing.ScheduledAt = when
	existing.RemoteURL = remote
	existing.StartedAt = &when
	existing.FinishedAt = &when
	existing.Error = nil
	if err := s.Accounts.UpdatePublishTask(ctx, existing); err != nil {
		return nil, false, err
	}
	return existing, fresh, nil
}

const studioNotifyWindow = 15 * time.Minute

// studioPublishShouldNotify keeps a live DSH publish eligible for Feishu.
// Backfilling older records into the schedule must not fan out notices.
func studioPublishShouldNotify(publishedAt, now time.Time) bool {
	if publishedAt.IsZero() || now.IsZero() {
		return false
	}
	if publishedAt.After(now.Add(2 * time.Minute)) {
		return false
	}
	return now.Sub(publishedAt) <= studioNotifyWindow
}

func accountLocation(timezone string) *time.Location {
	if timezone == "" {
		timezone = "Asia/Shanghai"
	}
	loc, err := time.LoadLocation(timezone)
	if err != nil {
		loc, _ = time.LoadLocation("Asia/Shanghai")
	}
	if loc == nil {
		return time.FixedZone("CST", 8*3600)
	}
	return loc
}

func (s *Supervisor) startContentSync(ctx context.Context) {
	if s == nil || !s.Enabled() {
		return
	}
	s.mu.Lock()
	if s.contentCancel != nil {
		s.contentCancel()
	}
	loopCtx, cancel := context.WithCancel(ctx)
	s.contentCancel = cancel
	s.mu.Unlock()
	go func() {
		_ = s.SyncPublishedContent(loopCtx)
		ticker := time.NewTicker(5 * time.Second)
		defer ticker.Stop()
		for {
			select {
			case <-loopCtx.Done():
				return
			case <-ticker.C:
				_ = s.SyncPublishedContent(loopCtx)
			}
		}
	}()
}

func (s *Supervisor) stopContentSync() {
	s.mu.Lock()
	cancel := s.contentCancel
	s.contentCancel = nil
	s.mu.Unlock()
	if cancel != nil {
		cancel()
	}
}
