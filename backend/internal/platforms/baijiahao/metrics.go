package baijiahao

import (
	"context"
	"fmt"

	"media-hub/internal/platforms"
	"media-hub/internal/platforms/browserutil"
)

func (a *Adapter) FetchMetrics(ctx context.Context, in platforms.MetricsInput) (*platforms.MetricsResult, error) {
	cookie := browserutil.CookieHeader(in.Account.StoragePath, "baidu.com")
	if cookie == "" {
		cookie = browserutil.CookieHeader(in.Account.StoragePath, "baijiahao")
	}
	if cookie == "" {
		return nil, fmt.Errorf("baijiahao: 无登录 Cookie，请先完成浏览器登录")
	}
	headers := map[string]string{
		"Cookie":     cookie,
		"User-Agent": "Mozilla/5.0 (Macintosh; Intel Mac OS X 10_15_7) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/159.0.0.0 Safari/537.36",
		"Referer":    "https://baijiahao.baidu.com/",
	}
	endpoints := []string{
		"https://baijiahao.baidu.com/builderinner/api/content/account/info",
		"https://baijiahao.baidu.com/builder/app/appinfo",
		"https://baijiahao.baidu.com/pcui/account/info",
	}
	var lastErr error
	for _, u := range endpoints {
		body, code, err := platforms.GetJSON(ctx, u, headers)
		if err != nil {
			lastErr = err
			continue
		}
		m := platforms.DecodeMap(body)
		followers := platforms.DigInt(m,
			"data.fans", "data.fans_num", "data.follower", "data.fansCnt",
			"data.statistics.fans", "fans", "fans_num",
		)
		following := platforms.DigInt(m,
			"data.follows", "data.follow", "data.following", "follows",
		)
		posts := platforms.DigInt(m,
			"data.article_num", "data.articles", "data.publish_num", "data.total",
			"data.statistics.article", "article_num",
		)
		if followers > 0 || following > 0 || posts > 0 {
			return &platforms.MetricsResult{
				Followers: followers,
				Following: following,
				Posts:     posts,
				Raw: map[string]any{
					"platform":  "baijiahao",
					"source":    u,
					"http":      code,
					"followers": followers,
					"following": following,
					"posts":     posts,
				},
			}, nil
		}
		lastErr = fmt.Errorf("baijiahao: %s HTTP %d 未返回可用计数", u, code)
	}
	if lastErr == nil {
		lastErr = fmt.Errorf("baijiahao: 未能读取账号数据")
	}
	return nil, lastErr
}
