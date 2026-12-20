package toutiao

import (
	"context"
	"fmt"
	"time"

	"media-hub/internal/platforms"
	"media-hub/internal/platforms/browserutil"
)

func (a *Adapter) FetchMetrics(ctx context.Context, in platforms.MetricsInput) (*platforms.MetricsResult, error) {
	cookie := browserutil.CookieHeader(in.Account.StoragePath, "toutiao.com")
	if cookie == "" {
		cookie = browserutil.CookieHeader(in.Account.StoragePath, "mp.toutiao.com")
	}
	if cookie == "" {
		cookie = browserutil.CookieHeader(in.Account.StoragePath, "bytedance")
	}
	if cookie == "" {
		return nil, fmt.Errorf("toutiao: 无登录 Cookie，请先完成浏览器登录")
	}
	headers := map[string]string{
		"Cookie":     cookie,
		"User-Agent": "Mozilla/5.0 (Macintosh; Intel Mac OS X 10_15_7) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/159.0.0.0 Safari/537.36",
		"Referer":    "https://mp.toutiao.com/",
		"Origin":     "https://mp.toutiao.com",
		"Accept":     "application/json, text/plain, */*",
	}

	followers, following, name, userID, source, err := fetchToutiaoProfile(ctx, headers)
	if err != nil {
		return nil, err
	}
	posts, views, postsNew, daily, postsSource := fetchToutiaoArticles(ctx, headers)

	return &platforms.MetricsResult{
		Followers: followers,
		Following: following,
		Posts:     posts,
		PostsNew:  postsNew,
		Views:     views,
		Daily:     daily,
		Raw: map[string]any{
			"platform":     "toutiao",
			"source":       source,
			"posts_source": postsSource,
			"name":         name,
			"user_id":      userID,
			"followers":    followers,
			"following":    following,
			"posts":        posts,
			"posts_new":    postsNew,
			"views":        views,
			"views_kind":   "cumulative_impressions",
		},
	}, nil
}

func fetchToutiaoProfile(ctx context.Context, headers map[string]string) (followers, following int64, name, userID, source string, err error) {
	endpoints := []string{
		"https://mp.toutiao.com/mp/agw/creator_center/user_info",
		"https://mp.toutiao.com/mp/agw/creator_center/user_info?app_id=1231",
	}
	var lastErr error
	for _, u := range endpoints {
		body, code, e := platforms.GetJSON(ctx, u, headers)
		if e != nil {
			lastErr = e
			continue
		}
		m := platforms.DecodeMap(body)
		if code >= 400 {
			lastErr = fmt.Errorf("toutiao: %s HTTP %d", u, code)
			continue
		}
		followers = platforms.DigInt(m,
			"total_fans_count", "fans_count", "follower_count", "followers_count",
			"data.total_fans_count", "data.fans_count", "data.follower_count",
		)
		following = platforms.DigInt(m,
			"follow_count", "following_count", "follows",
			"data.follow_count", "data.following_count",
		)
		if n, ok := m["name"].(string); ok {
			name = n
		}
		if id, ok := m["user_id_str"].(string); ok {
			userID = id
		} else if id := platforms.DigInt(m, "user_id"); id > 0 {
			userID = fmt.Sprintf("%d", id)
		}
		if followers > 0 || name != "" || userID != "" {
			return followers, following, name, userID, u, nil
		}
		lastErr = fmt.Errorf("toutiao: %s HTTP %d 未返回资料", u, code)
	}
	if lastErr == nil {
		lastErr = fmt.Errorf("toutiao: 未能读取账号资料")
	}
	return 0, 0, "", "", "", lastErr
}

func fetchToutiaoArticles(ctx context.Context, headers map[string]string) (posts, views, postsNew int64, daily []platforms.DayActivity, source string) {
	headers = cloneHeaders(headers)
	headers["Referer"] = "https://mp.toutiao.com/profile_v4/manage/article"

	seen := map[string]struct{}{}
	byDay := map[string]int64{}
	var totalViews int64
	var fromTime *int64
	loc := time.Local
	today := time.Now().In(loc).Format("2006-01-02")

	for page := 0; page < 100; page++ {
		u := "https://mp.toutiao.com/mp/agw/article/list?count=20"
		if fromTime != nil {
			u = fmt.Sprintf("%s&from_time=%d", u, *fromTime)
		}
		body, code, err := platforms.GetJSON(ctx, u, headers)
		if err != nil || code >= 400 {
			if len(seen) > 0 {
				source = "article_list_partial"
				break
			}
			return 0, 0, 0, nil, "article_list_error"
		}
		m := platforms.DecodeMap(body)
		data, _ := m["data"].(map[string]any)
		if data == nil {
			break
		}
		arts, _ := data["articles"].([]any)
		newCount := 0
		for _, raw := range arts {
			a, _ := raw.(map[string]any)
			if a == nil {
				continue
			}
			id := ""
			for _, key := range []string{"item_id", "id", "group_id", "pgc_id"} {
				switch v := a[key].(type) {
				case string:
					if v != "" {
						id = v
					}
				case float64:
					id = fmt.Sprintf("%.0f", v)
				}
				if id != "" {
					break
				}
			}
			if id == "" {
				continue
			}
			if _, ok := seen[id]; ok {
				continue
			}
			seen[id] = struct{}{}
			newCount++

			totalViews += platforms.DigInt(a, "impression_count", "go_detail_count_v2", "play_effective_count")
			ts := platforms.DigInt(a, "create_time", "verify_time", "modify_time")
			if ts > 0 {
				day := time.Unix(ts, 0).In(loc).Format("2006-01-02")
				byDay[day]++
			}
		}
		last := platforms.DigInt(data, "last_time")
		if len(arts) == 0 || newCount == 0 {
			break
		}
		if fromTime != nil && *fromTime == last {
			break
		}
		fromTime = &last
		if len(arts) < 20 {
			break
		}
	}

	posts = int64(len(seen))
	views = totalViews
	postsNew = byDay[today]
	daily = make([]platforms.DayActivity, 0, len(byDay))
	for date, n := range byDay {
		daily = append(daily, platforms.DayActivity{
			Date:     date,
			PostsNew: n,
			HasPosts: true,
		})
	}
	if source == "" {
		source = "article_list"
	}
	return posts, views, postsNew, daily, source
}

func cloneHeaders(in map[string]string) map[string]string {
	out := make(map[string]string, len(in))
	for k, v := range in {
		out[k] = v
	}
	return out
}
