package harness

import (
	"os"
	"path/filepath"
	"regexp"
	"strings"
)

type dailyLastResult struct {
	At      string `json:"at"`
	TopicID string `json:"topicId"`
	Title   string `json:"title"`
	OK      bool   `json:"ok"`
	Status  string `json:"status"`
	NoteID  string `json:"noteId"`
	PostDir string `json:"postDir"`
}

type wechatPublishResult struct {
	PublishedAt string `json:"published_at"`
	Mode        string `json:"mode"`
	Title       string `json:"title"`
	FullTitle   string `json:"full_title"`
}

type aihotRunResult struct {
	Status    string `json:"status"`
	Published bool   `json:"published"`
	At        string `json:"at"`
	Batch     string `json:"batch"`
	Title     string `json:"title"`
	URL       string `json:"url"`
}

type aihotManifest struct {
	Title   string   `json:"title"`
	Content string   `json:"content"`
	Images  []string `json:"images"`
}

var wechatLogLine = regexp.MustCompile(`^-\s+(\d{4}-\d{2}-\d{2} \d{2}:\d{2}(?::\d{2})?)\s+\|\s+([^|]+?)\s+\|\s+(.+)$`)
var wechatArticleURL = regexp.MustCompile(`https://mp\.weixin\.qq\.com/s[^\s|]+`)

func studioFolderMatches(folder, dshID string) bool {
	folder = strings.TrimSpace(folder)
	dshID = strings.TrimSpace(dshID)
	if folder == "" || dshID == "" {
		return false
	}
	return folder == dshID || strings.HasPrefix(folder, dshID+"-") || strings.HasSuffix(folder, "-"+dshID)
}

func skipStudioDir(name string) bool {
	return strings.HasPrefix(name, ".") || name == "node_modules" || name == "reference" || name == "_incoming"
}

func (s *Supervisor) discoverWorkspaceLedgers(accountsRoot string, put func(StudioContent)) {
	_ = filepath.WalkDir(accountsRoot, func(path string, d os.DirEntry, walkErr error) error {
		if walkErr != nil {
			return nil
		}
		if d.IsDir() {
			if path != accountsRoot && skipStudioDir(d.Name()) {
				return filepath.SkipDir
			}
			return nil
		}
		if d.Name() != "published.json" {
			return nil
		}
		accountID := accountIDFromWorkspacePath(accountsRoot, path)
		if accountID == "" {
			return nil
		}
		var ledger publishLedgerFile
		if err := readJSONFile(path, &ledger); err != nil {
			return nil
		}
		for _, rec := range ledger.Records {
			if !publishedStatus(rec.Status) {
				continue
			}
			item := StudioContent{
				AccountID:   accountID,
				AccountName: strings.TrimSpace(rec.Account),
				DSHID:       strings.TrimSpace(rec.ID),
				Title:       strings.TrimSpace(rec.Title),
				Topics:      rec.Topics,
				NoteID:      strings.TrimSpace(rec.NoteID),
				Status:      rec.Status,
				Published:   true,
				PublishedAt: parseStudioTime(rec.PublishedAt),
			}
			put(item)
		}
		return nil
	})
}

func (s *Supervisor) discoverDailyResults(accountsRoot string, put func(StudioContent)) {
	entries, err := os.ReadDir(accountsRoot)
	if err != nil {
		return
	}
	for _, entry := range entries {
		if !entry.IsDir() || skipStudioDir(entry.Name()) {
			continue
		}
		path := filepath.Join(accountsRoot, entry.Name(), "state", "daily-last-result.json")
		var result dailyLastResult
		if err := readJSONFile(path, &result); err != nil {
			continue
		}
		if !result.OK || !publishedStatus(result.Status) || strings.TrimSpace(result.Title) == "" {
			continue
		}
		item := StudioContent{
			AccountID:   entry.Name(),
			DSHID:       firstNonEmpty(result.TopicID, result.NoteID, result.Title),
			Title:       strings.TrimSpace(result.Title),
			NoteID:      strings.TrimSpace(result.NoteID),
			Status:      result.Status,
			Published:   true,
			PublishedAt: parseStudioTime(result.At),
			SourceDir:   strings.TrimSpace(result.PostDir),
		}
		if item.SourceDir != "" {
			fillFromOutput(&item, item.SourceDir)
		}
		put(item)
	}
}

func (s *Supervisor) discoverWechatPublishes(accountsRoot string, put func(StudioContent)) {
	entries, err := os.ReadDir(accountsRoot)
	if err != nil {
		return
	}
	for _, entry := range entries {
		if !entry.IsDir() || skipStudioDir(entry.Name()) {
			continue
		}
		accountID := entry.Name()
		accountPath := filepath.Join(accountsRoot, accountID)
		published := map[string]StudioContent{}
		logPath := filepath.Join(accountPath, "publish_log.md")
		if raw, err := os.ReadFile(logPath); err == nil {
			for _, line := range strings.Split(string(raw), "\n") {
				item, ok := parseWechatPublishLogLine(accountID, line)
				if !ok {
					continue
				}
				published[item.Title] = item
			}
		}
		for _, item := range published {
			put(item)
		}
		matches, _ := filepath.Glob(filepath.Join(accountPath, "publish_result_*.json"))
		for _, path := range matches {
			var result wechatPublishResult
			if err := readJSONFile(path, &result); err != nil {
				continue
			}
			title := firstNonEmpty(result.Title, result.FullTitle)
			if title == "" {
				continue
			}
			if _, ok := published[title]; ok {
				continue
			}
			put(StudioContent{
				AccountID:   accountID,
				DSHID:       "wechat-draft:" + title,
				Title:       title,
				Body:        strings.TrimSpace(result.FullTitle),
				Status:      firstNonEmpty(result.Mode, "draft"),
				Published:   false,
				PublishedAt: parseStudioTime(result.PublishedAt),
			})
		}
	}
}

func parseWechatPublishLogLine(accountID, line string) (StudioContent, bool) {
	match := wechatLogLine.FindStringSubmatch(strings.TrimSpace(line))
	if match == nil {
		return StudioContent{}, false
	}
	when, title, detail := match[1], strings.TrimSpace(match[2]), match[3]
	if title == "" {
		return StudioContent{}, false
	}
	published := strings.Contains(detail, "状态=已发表") || strings.Contains(detail, "后台正式发表完成")
	if strings.Contains(detail, "未发表") {
		published = false
	}
	if !published {
		return StudioContent{}, false
	}
	url := ""
	if found := wechatArticleURL.FindString(detail); found != "" {
		url = found
	}
	return StudioContent{
		AccountID:   accountID,
		DSHID:       "wechat:" + title,
		Title:       title,
		NoteID:      url,
		RemoteURL:   url,
		Status:      "published",
		Published:   true,
		PublishedAt: parseStudioTime(when),
	}, true
}

func (s *Supervisor) discoverAIHotPublishes(accountsRoot string, put func(StudioContent)) {
	entries, err := os.ReadDir(accountsRoot)
	if err != nil {
		return
	}
	for _, entry := range entries {
		if !entry.IsDir() || skipStudioDir(entry.Name()) {
			continue
		}
		batchRoot := filepath.Join(accountsRoot, entry.Name(), "aihot", "batches")
		batches, err := os.ReadDir(batchRoot)
		if err != nil {
			continue
		}
		for _, batch := range batches {
			if !batch.IsDir() {
				continue
			}
			dir := filepath.Join(batchRoot, batch.Name())
			var result aihotRunResult
			if err := readJSONFile(filepath.Join(dir, "run-result.json"), &result); err != nil {
				continue
			}
			if !result.Published && !publishedStatus(result.Status) {
				continue
			}
			item := StudioContent{
				AccountID:   entry.Name(),
				DSHID:       firstNonEmpty(result.Batch, batch.Name()),
				Title:       strings.TrimSpace(result.Title),
				RemoteURL:   strings.TrimSpace(result.URL),
				Status:      firstNonEmpty(result.Status, "published"),
				Published:   true,
				PublishedAt: parseStudioTime(result.At),
				SourceDir:   dir,
			}
			var manifest aihotManifest
			if err := readJSONFile(filepath.Join(dir, "manifest.json"), &manifest); err == nil {
				if item.Title == "" {
					item.Title = strings.TrimSpace(manifest.Title)
				}
				if item.Body == "" {
					item.Body = strings.TrimSpace(manifest.Content)
				}
				if len(item.Images) == 0 {
					item.Images = absImages(dir, manifest.Images)
				}
			}
			if item.Title == "" {
				continue
			}
			put(item)
		}
	}
}

func accountIDFromWorkspacePath(accountsRoot, path string) string {
	rel, err := filepath.Rel(accountsRoot, path)
	if err != nil {
		return ""
	}
	parts := strings.Split(rel, string(os.PathSeparator))
	if len(parts) == 0 || parts[0] == "." || parts[0] == ".." {
		return ""
	}
	return parts[0]
}
