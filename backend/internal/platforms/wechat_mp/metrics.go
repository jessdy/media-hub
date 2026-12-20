package wechat_mp

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"regexp"
	"strings"
	"time"

	"media-hub/internal/models"
	"media-hub/internal/platforms"
	"media-hub/internal/platforms/browserutil"
)

var reMPToken = regexp.MustCompile(`(?:\?|&)token=(\d+)`)

func (a *Adapter) FetchMetrics(ctx context.Context, in platforms.MetricsInput) (*platforms.MetricsResult, error) {
	// Personal / subscription accounts usually cannot use Open API; prefer the
	//扫码登录 Cookie against mp.weixin.qq.com.
	if in.Account != nil && browserutil.CookieValue(in.Account.StoragePath, "slave_sid", "mp.weixin.qq.com") != "" {
		if res, err := a.fetchMetricsFromMP(ctx, in.Account.StoragePath); err == nil {
			return res, nil
		} else if !hasAPICreds(in.Creds) {
			return nil, err
		}
	}

	if !hasAPICreds(in.Creds) {
		return nil, fmt.Errorf("wechat_mp: 请先完成公众号扫码登录，或在「配置凭证」中填写 app_id / app_secret")
	}
	token, err := a.fetchAccessToken(ctx, in.Creds)
	if err != nil {
		return nil, err
	}
	followers, err := a.fetchFansTotal(ctx, in.Creds, token)
	if err != nil {
		return nil, err
	}
	posts, _ := a.fetchMaterialNewsCount(ctx, in.Creds, token)
	return &platforms.MetricsResult{
		Followers: followers,
		Following: 0,
		Posts:     posts,
		Raw: map[string]any{
			"platform":  "wechat_mp",
			"source":    "open_api",
			"api_base":  APIBase(in.Creds),
			"followers": followers,
			"posts":     posts,
			"note":      "following 对公众号不适用",
		},
	}, nil
}

func hasAPICreds(creds *models.AccountCredentials) bool {
	return creds != nil && creds.AppID != nil && creds.AppSecret != nil &&
		*creds.AppID != "" && *creds.AppSecret != ""
}

func (a *Adapter) fetchMetricsFromMP(ctx context.Context, storagePath string) (*platforms.MetricsResult, error) {
	cookie := browserutil.CookieHeader(storagePath, "weixin.qq.com")
	if cookie == "" {
		cookie = browserutil.CookieHeader(storagePath, "mp.weixin.qq.com")
	}
	if cookie == "" || !strings.Contains(cookie, "slave_sid=") {
		return nil, fmt.Errorf("wechat_mp: 无有效扫码登录 Cookie")
	}
	token, err := a.mpToken(ctx, cookie)
	if err != nil {
		return nil, err
	}
	home, err := a.mpJSON(ctx, cookie, fmt.Sprintf(
		"https://mp.weixin.qq.com/cgi-bin/home?t=ajax-getdataindex&lang=zh_CN&token=%s&f=json&ajax=1",
		url.QueryEscape(token),
	))
	if err != nil {
		return nil, err
	}
	followers := platforms.DigInt(home, "home_info.total_friend_cnt", "home_info.new_friend_cnt")
	if followers == 0 {
		// Fallback: user tags overview.
		if tags, e := a.mpJSON(ctx, cookie, fmt.Sprintf(
			"https://mp.weixin.qq.com/cgi-bin/user_tag?action=get_all_data&lang=zh_CN&token=%s&f=json&ajax=1",
			url.QueryEscape(token),
		)); e == nil {
			followers = platforms.DigInt(tags, "total_user_num")
		}
	}

	posts := int64(0)
	var publishPage map[string]any
	if raw, ok := home["publish_page"].(string); ok && raw != "" {
		if json.Unmarshal([]byte(raw), &publishPage) == nil {
			posts = platforms.DigInt(publishPage, "publish_count", "total_count", "masssend_count")
		}
	}
	if posts == 0 {
		if pub, e := a.mpJSON(ctx, cookie, fmt.Sprintf(
			"https://mp.weixin.qq.com/cgi-bin/appmsgpublish?sub=list&begin=0&count=20&token=%s&lang=zh_CN&f=json&ajax=1",
			url.QueryEscape(token),
		)); e == nil {
			if raw, ok := pub["publish_page"].(string); ok {
				if json.Unmarshal([]byte(raw), &publishPage) == nil {
					posts = platforms.DigInt(publishPage, "publish_count", "total_count")
				}
			}
		}
	}
	if posts == 0 {
		if msg, e := a.mpJSON(ctx, cookie, fmt.Sprintf(
			"https://mp.weixin.qq.com/cgi-bin/appmsg?begin=0&count=1&type=9&action=list_ex&token=%s&lang=zh_CN&f=json&ajax=1",
			url.QueryEscape(token),
		)); e == nil {
			posts = platforms.DigInt(msg, "app_msg_cnt")
		}
	}
	if followers == 0 && posts == 0 {
		return nil, fmt.Errorf("wechat_mp: 管理后台未返回粉丝/发帖数，请重新扫码登录后再试")
	}

	now := time.Now()
	today := now.Format("2006-01-02")
	yesterday := now.AddDate(0, 0, -1).Format("2006-01-02")
	dailyByDate := map[string]*platforms.DayActivity{}
	ensure := func(date string) *platforms.DayActivity {
		if d, ok := dailyByDate[date]; ok {
			return d
		}
		d := &platforms.DayActivity{Date: date}
		dailyByDate[date] = d
		return d
	}

	// Yesterday's page reads from homepage summary.
	yViews := platforms.DigInt(home, "yesterday_summary.pv")
	if yViews > 0 {
		d := ensure(yesterday)
		d.Views = yViews
		d.HasViews = true
	}

	// Recent publish timestamps → daily post counts.
	for date, n := range countWechatPublishByDay(publishPage) {
		d := ensure(date)
		d.PostsNew = n
		d.HasPosts = true
	}
	// Pull a couple more pages for a wider window.
	for begin := 20; begin < 60; begin += 20 {
		pub, e := a.mpJSON(ctx, cookie, fmt.Sprintf(
			"https://mp.weixin.qq.com/cgi-bin/appmsgpublish?sub=list&begin=%d&count=20&token=%s&lang=zh_CN&f=json&ajax=1",
			begin, url.QueryEscape(token),
		))
		if e != nil {
			break
		}
		raw, _ := pub["publish_page"].(string)
		if raw == "" {
			break
		}
		var page map[string]any
		if json.Unmarshal([]byte(raw), &page) != nil {
			break
		}
		batch := countWechatPublishByDay(page)
		if len(batch) == 0 {
			break
		}
		for date, n := range batch {
			d := ensure(date)
			d.PostsNew += n
			d.HasPosts = true
		}
	}

	postsNew := int64(0)
	if d := dailyByDate[today]; d != nil && d.HasPosts {
		postsNew = d.PostsNew
	}
	viewsToday := int64(0)
	if d := dailyByDate[today]; d != nil && d.HasViews {
		viewsToday = d.Views
	}

	daily := make([]platforms.DayActivity, 0, len(dailyByDate))
	for _, d := range dailyByDate {
		daily = append(daily, *d)
	}

	return &platforms.MetricsResult{
		Followers: followers,
		Following: 0,
		Posts:     posts,
		PostsNew:  postsNew,
		Views:     viewsToday,
		Daily:     daily,
		Raw: map[string]any{
			"platform":         "wechat_mp",
			"source":           "mp_console",
			"followers":        followers,
			"posts":            posts,
			"posts_new":        postsNew,
			"views":            viewsToday,
			"yesterday_views":  yViews,
			"views_kind":       "daily",
			"note":             "个人公众号通过管理后台 Cookie 拉取；阅读取昨日/分日，发帖按发布时间计当日",
		},
	}, nil
}

func countWechatPublishByDay(page map[string]any) map[string]int64 {
	out := map[string]int64{}
	if page == nil {
		return out
	}
	list, _ := page["publish_list"].([]any)
	loc := time.Local
	for _, raw := range list {
		item, _ := raw.(map[string]any)
		if item == nil {
			continue
		}
		infoStr, _ := item["publish_info"].(string)
		if infoStr == "" {
			continue
		}
		var info map[string]any
		if json.Unmarshal([]byte(infoStr), &info) != nil {
			continue
		}
		sent, _ := info["sent_info"].(map[string]any)
		if sent == nil {
			continue
		}
		ts := platforms.DigInt(sent, "time")
		if ts <= 0 {
			continue
		}
		day := time.Unix(ts, 0).In(loc).Format("2006-01-02")
		out[day]++
	}
	return out
}

func (a *Adapter) mpToken(ctx context.Context, cookie string) (string, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, "https://mp.weixin.qq.com/", nil)
	if err != nil {
		return "", err
	}
	req.Header.Set("Cookie", cookie)
	req.Header.Set("User-Agent", "Mozilla/5.0 (Macintosh; Intel Mac OS X 10_15_7) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/159.0.0.0 Safari/537.36")
	client := &http.Client{Timeout: 25 * time.Second}
	resp, err := client.Do(req)
	if err != nil {
		return "", err
	}
	defer resp.Body.Close()
	body, _ := io.ReadAll(io.LimitReader(resp.Body, 2<<20))
	final := resp.Request.URL.String()
	if m := reMPToken.FindStringSubmatch(final); len(m) == 2 {
		return m[1], nil
	}
	if m := reMPToken.FindStringSubmatch(string(body)); len(m) == 2 {
		return m[1], nil
	}
	return "", fmt.Errorf("wechat_mp: 未能从管理后台取得 token，登录可能已过期")
}

func (a *Adapter) mpJSON(ctx context.Context, cookie, rawURL string) (map[string]any, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, rawURL, nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set("Cookie", cookie)
	req.Header.Set("User-Agent", "Mozilla/5.0 (Macintosh; Intel Mac OS X 10_15_7) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/159.0.0.0 Safari/537.36")
	req.Header.Set("Referer", "https://mp.weixin.qq.com/")
	req.Header.Set("X-Requested-With", "XMLHttpRequest")
	req.Header.Set("Accept", "application/json, text/javascript, */*; q=0.01")
	client := &http.Client{Timeout: 25 * time.Second}
	resp, err := client.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	body, err := io.ReadAll(io.LimitReader(resp.Body, 2<<20))
	if err != nil {
		return nil, err
	}
	if resp.StatusCode >= 400 {
		return nil, fmt.Errorf("wechat_mp: HTTP %d", resp.StatusCode)
	}
	m := platforms.DecodeMap(body)
	if len(m) == 0 {
		return nil, fmt.Errorf("wechat_mp: 空响应")
	}
	return m, nil
}

func (a *Adapter) fetchFansTotal(ctx context.Context, creds *models.AccountCredentials, token string) (int64, error) {
	u := apiURL(creds, "/cgi-bin/user/get?access_token="+url.QueryEscape(token))
	body, code, err := platforms.GetJSON(ctx, u, nil)
	if err != nil {
		return 0, err
	}
	var resp struct {
		Total   int64  `json:"total"`
		ErrCode int    `json:"errcode"`
		ErrMsg  string `json:"errmsg"`
	}
	_ = json.Unmarshal(body, &resp)
	if code >= 400 || resp.ErrCode != 0 {
		return 0, fmt.Errorf("wechat user/get: http=%d err=%d %s", code, resp.ErrCode, resp.ErrMsg)
	}
	return resp.Total, nil
}

func (a *Adapter) fetchMaterialNewsCount(ctx context.Context, creds *models.AccountCredentials, token string) (int64, error) {
	u := apiURL(creds, "/cgi-bin/material/get_materialcount?access_token="+url.QueryEscape(token))
	body, code, err := platforms.GetJSON(ctx, u, nil)
	if err != nil {
		return 0, err
	}
	m := platforms.DecodeMap(body)
	if code >= 400 || platforms.DigInt(m, "errcode") != 0 {
		u2 := apiURL(creds, "/cgi-bin/freepublish/batchget?access_token="+url.QueryEscape(token))
		body2, _, err2 := platforms.PostJSON(ctx, u2, nil, map[string]any{"offset": 0, "count": 1, "no_content": 1})
		if err2 != nil {
			return 0, nil
		}
		return platforms.DigInt(platforms.DecodeMap(body2), "total_count"), nil
	}
	return platforms.DigInt(m, "news_count"), nil
}
