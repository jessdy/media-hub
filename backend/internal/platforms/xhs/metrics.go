package xhs

import (
	"context"
	"fmt"

	"media-hub/internal/platforms"
	"media-hub/internal/platforms/browserutil"
)

func (a *Adapter) FetchMetrics(ctx context.Context, in platforms.MetricsInput) (*platforms.MetricsResult, error) {
	cookie := browserutil.CookieHeader(in.Account.StoragePath, "xiaohongshu.com")
	if cookie == "" {
		return nil, fmt.Errorf("xhs: 无登录 Cookie，请先完成浏览器登录")
	}
	headers := map[string]string{
		"Cookie":     cookie,
		"User-Agent": "Mozilla/5.0 (Macintosh; Intel Mac OS X 10_15_7) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/159.0.0.0 Safari/537.36",
		"Referer":    "https://creator.xiaohongshu.com/",
		"Origin":     "https://creator.xiaohongshu.com",
	}

	body, code, err := platforms.GetJSON(ctx, "https://creator.xiaohongshu.com/api/galaxy/creator/home/personal_info", headers)
	if err != nil {
		return nil, err
	}
	if code >= 400 {
		return nil, fmt.Errorf("xhs: personal_info HTTP %d", code)
	}
	m := platforms.DecodeMap(body)
	if m["success"] == false {
		return nil, fmt.Errorf("xhs: personal_info 失败")
	}
	followers := platforms.DigInt(m,
		"data.fans_count", "data.fan_count", "data.grow_info.fans_count",
	)
	following := platforms.DigInt(m, "data.follow_count", "data.follows")
	likes := platforms.DigInt(m, "data.faved_count", "data.liked_count")

	userID := ""
	if ubody, ucode, uerr := platforms.GetJSON(ctx, "https://creator.xiaohongshu.com/api/galaxy/user/info", headers); uerr == nil && ucode < 400 {
		um := platforms.DecodeMap(ubody)
		if id, ok := um["data"].(map[string]any); ok {
			if s, ok := id["userId"].(string); ok {
				userID = s
			}
		}
	}

	posts := int64(0)
	postsSource := ""
	if userID != "" {
		if n, err := countPostedNotes(ctx, in.Account.StoragePath, userID); err == nil {
			posts = n
			postsSource = "profile_user_posted"
		} else {
			postsSource = "unavailable: " + err.Error()
		}
	}

	views, viewsSource := fetchXHSViews(ctx, headers)

	return &platforms.MetricsResult{
		Followers: followers,
		Following: following,
		Posts:     posts,
		Views:     views,
		Likes:     likes,
		Raw: map[string]any{
			"platform":     "xhs",
			"source":       "creator.personal_info+profile",
			"user_id":      userID,
			"followers":    followers,
			"following":    following,
			"posts":        posts,
			"views":        views,
			"likes":        likes,
			"posts_source": postsSource,
			"views_source": viewsSource,
			"views_kind":   "period_total_read",
		},
	}, nil
}

func fetchXHSViews(ctx context.Context, headers map[string]string) (int64, string) {
	// Creator note analytics: time=1 ≈ today, time=7 ≈ last 7 days.
	for _, timeWin := range []struct {
		q      string
		label  string
	}{
		{"time=1", "note_detail_today"},
		{"time=7", "note_detail_7d"},
	} {
		u := "https://creator.xiaohongshu.com/api/galaxy/creator/data/note_detail?page=1&page_size=10&note_type=0&" + timeWin.q
		body, code, err := platforms.GetJSON(ctx, u, headers)
		if err != nil || code >= 400 {
			continue
		}
		m := platforms.DecodeMap(body)
		views := platforms.DigInt(m, "data.total_read", "data.normal_read", "data.video_read")
		if views > 0 {
			return views, timeWin.label
		}
	}
	return 0, "unavailable"
}
