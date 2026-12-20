package stats

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"
	"time"

	"github.com/google/uuid"

	"media-hub/internal/db"
	"media-hub/internal/models"
	"media-hub/internal/obscura"
	"media-hub/internal/platforms"
)

// Refresher collects profile counters for one account and persists them.
type Refresher struct {
	Store    *db.Store
	Registry *platforms.Registry
	Obscura  *obscura.Manager
}

type Result struct {
	AccountID uuid.UUID            `json:"account_id"`
	Followers int64                `json:"followers"`
	Following int64                `json:"following"`
	Posts     int64                `json:"posts"`
	PostsNew  int64                `json:"posts_new"`
	Views     int64                `json:"views"`
	FetchedAt string               `json:"fetched_at"`
	Stats     *models.AccountStats `json:"stats"`
	Raw       map[string]any       `json:"raw,omitempty"`
}

func (r *Refresher) RefreshAccount(ctx context.Context, accountID uuid.UUID) (*Result, error) {
	acc, err := r.Store.GetAccount(ctx, accountID)
	if err != nil {
		return nil, err
	}
	adapter, ok := r.Registry.Get(acc.Platform)
	if !ok {
		return nil, fmt.Errorf("平台 %s 不支持同步数据", acc.Platform)
	}
	creds, _ := r.Store.GetCredentials(ctx, acc.ID)
	cdp := ""
	if r.Obscura != nil {
		if sess := r.Obscura.Get(acc.ObscuraIdentity); sess != nil {
			cdp = sess.Endpoint
		}
	}
	res, err := adapter.FetchMetrics(ctx, platforms.MetricsInput{
		Account: acc,
		Creds:   creds,
		CDPURL:  cdp,
	})
	if err != nil {
		return nil, err
	}
	postsNew, views, err := r.persist(ctx, acc, res)
	if err != nil {
		return nil, err
	}
	fetched := time.Now().UTC().Format(time.RFC3339)
	stats := &models.AccountStats{
		Followers: res.Followers,
		Following: res.Following,
		Posts:     res.Posts,
		FetchedAt: fetched,
	}
	return &Result{
		AccountID: acc.ID,
		Followers: res.Followers,
		Following: res.Following,
		Posts:     res.Posts,
		PostsNew:  postsNew,
		Views:     views,
		FetchedAt: fetched,
		Stats:     stats,
		Raw:       res.Raw,
	}, nil
}

func (r *Refresher) persist(ctx context.Context, acc *models.Account, res *platforms.MetricsResult) (postsNew, views int64, err error) {
	raw, _ := json.Marshal(res.Raw)
	now := time.Now()
	today := time.Date(now.Year(), now.Month(), now.Day(), 0, 0, 0, 0, now.Location())

	yesterday, _ := r.Store.GetAccountMetricsOnDay(ctx, acc.ID, today.AddDate(0, 0, -1))
	todaySnap, _ := r.Store.GetAccountMetricsOnDay(ctx, acc.ID, today)
	if res.Posts == 0 {
		if todaySnap != nil && todaySnap.Posts > 0 {
			res.Posts = todaySnap.Posts
		} else if yesterday != nil && yesterday.Posts > 0 {
			res.Posts = yesterday.Posts
		}
	}

	postsNew = res.PostsNew
	if postsNew == 0 && yesterday != nil && res.Posts > yesterday.Posts {
		postsNew = res.Posts - yesterday.Posts
	}
	if published, err := r.Store.CountSuccessfulPublishesOnDay(ctx, acc.ID, today, acc.Timezone); err == nil && published > postsNew {
		postsNew = published
	}

	views = res.Views
	viewsKind, _ := res.Raw["views_kind"].(string)
	if strings.Contains(viewsKind, "cumulative") {
		// Persist daily increment; keep absolute total in raw for reference.
		if res.Raw != nil {
			res.Raw["views_total"] = res.Views
		}
		raw, _ = json.Marshal(res.Raw)
		if yesterday != nil {
			prevTotal := int64(0)
			if yesterday.Raw != nil {
				var prevRaw map[string]any
				_ = json.Unmarshal(yesterday.Raw, &prevRaw)
				if v, ok := prevRaw["views_total"].(float64); ok {
					prevTotal = int64(v)
				}
			}
			if prevTotal == 0 {
				prevTotal = yesterday.Views // legacy rows stored absolute in views
			}
			if res.Views >= prevTotal {
				views = res.Views - prevTotal
			} else {
				views = 0
			}
		} else {
			// First snapshot: daily unknown for cumulative counters.
			views = 0
		}
	}

	snap := &models.MetricsSnapshot{
		AccountID:  acc.ID,
		MetricDate: today,
		Followers:  res.Followers,
		Following:  res.Following,
		Posts:      res.Posts,
		PostsNew:   postsNew,
		Views:      views,
		Likes:      res.Likes,
		Comments:   res.Comments,
		Shares:     res.Shares,
		Raw:        raw,
	}
	if err := r.Store.UpsertMetrics(ctx, snap); err != nil {
		return 0, 0, fmt.Errorf("保存指标失败: %w", err)
	}

	for _, d := range res.Daily {
		if d.Date == "" || (!d.HasPosts && !d.HasViews) {
			continue
		}
		day, err := time.ParseInLocation("2006-01-02", d.Date, now.Location())
		if err != nil {
			continue
		}
		// Today's full snapshot already written above; only merge activity fields.
		dayRaw, _ := json.Marshal(map[string]any{
			"daily_source": true,
			"date":         d.Date,
			"posts_new":    d.PostsNew,
			"views":        d.Views,
		})
		if day.Equal(today) {
			continue
		}
		if err := r.Store.MergeDayActivity(ctx, acc.ID, day, d.PostsNew, d.Views, d.HasPosts, d.HasViews, dayRaw); err != nil {
			return 0, 0, fmt.Errorf("回填 %s 活动失败: %w", d.Date, err)
		}
	}

	acc.Meta = platforms.MergeAccountStats(acc.Meta, res)
	if err := r.Store.UpdateAccount(ctx, acc); err != nil {
		return 0, 0, fmt.Errorf("更新账号数据失败: %w", err)
	}
	return postsNew, views, nil
}
