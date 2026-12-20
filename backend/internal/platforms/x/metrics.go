package x

import (
	"context"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"regexp"
	"strconv"
	"strings"
	"time"

	"media-hub/internal/platforms"
	"media-hub/internal/platforms/browserutil"
)

const xBearer = "Bearer AAAAAAAAAAAAAAAAAAAAANRILgAAAAAAnNwIzUejRCOuH5E6I8xnZz4puTs%3D1Zv7ttfk8LF81IUq16cHjhLTvJu4FA33AGWWjCpTnA"

var (
	reFollowers = regexp.MustCompile(`"followers_count"\s*:\s*(\d+)`)
	reFriends   = regexp.MustCompile(`"friends_count"\s*:\s*(\d+)`)
	reStatuses  = regexp.MustCompile(`"statuses_count"\s*:\s*(\d+)`)
	reScreen    = regexp.MustCompile(`"screen_name"\s*:\s*"([^"]+)"`)
	reName      = regexp.MustCompile(`"name"\s*:\s*"([^"]+)"`)
)

func (a *Adapter) FetchMetrics(ctx context.Context, in platforms.MetricsInput) (*platforms.MetricsResult, error) {
	cookie := browserutil.CookieHeader(in.Account.StoragePath, "x.com")
	if cookie == "" {
		cookie = browserutil.CookieHeader(in.Account.StoragePath, "twitter.com")
	}
	if cookie == "" {
		return nil, fmt.Errorf("x: 无登录 Cookie，请先完成浏览器登录")
	}
	if !strings.Contains(cookie, "auth_token=") {
		return nil, fmt.Errorf("x: Cookie 中缺少 auth_token，请重新登录")
	}

	headers := map[string]string{
		"Authorization":             xBearer,
		"Cookie":                    cookie,
		"User-Agent":                "Mozilla/5.0 (Macintosh; Intel Mac OS X 10_15_7) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/159.0.0.0 Safari/537.36",
		"x-twitter-auth-type":       "OAuth2Session",
		"x-twitter-active-user":     "yes",
		"x-twitter-client-language": "zh-cn",
		"Origin":                    "https://x.com",
		"Referer":                   "https://x.com/home",
	}
	if ct0 := browserutil.CookieValue(in.Account.StoragePath, "ct0", "x.com"); ct0 != "" {
		headers["x-csrf-token"] = ct0
	} else if ct0 := browserutil.CookieValue(in.Account.StoragePath, "ct0", "twitter.com"); ct0 != "" {
		headers["x-csrf-token"] = ct0
	}

	// Prefer the classic credentials API when it still works.
	if res, err := fetchXVerifyCredentials(ctx, headers); err == nil {
		return res, nil
	}

	// Fallback: X currently serves profile counters inside the logged-in HTML shell.
	userID := xUserID(in.Account.StoragePath)
	return fetchXFromHomeHTML(ctx, cookie, userID)
}

func fetchXVerifyCredentials(ctx context.Context, headers map[string]string) (*platforms.MetricsResult, error) {
	for _, u := range []string{
		"https://api.x.com/1.1/account/verify_credentials.json",
		"https://x.com/i/api/1.1/account/verify_credentials.json",
		"https://api.twitter.com/1.1/account/verify_credentials.json",
	} {
		body, code, err := platforms.GetJSON(ctx, u, headers)
		if err != nil || code >= 400 {
			continue
		}
		m := platforms.DecodeMap(body)
		followers := platforms.DigInt(m, "followers_count")
		following := platforms.DigInt(m, "friends_count")
		posts := platforms.DigInt(m, "statuses_count")
		if followers == 0 && following == 0 && posts == 0 {
			continue
		}
		return &platforms.MetricsResult{
			Followers: followers,
			Following: following,
			Posts:     posts,
			Raw: map[string]any{
				"platform":    "x",
				"source":      u,
				"screen_name": m["screen_name"],
				"name":        m["name"],
				"followers":   followers,
				"following":   following,
				"posts":       posts,
			},
		}, nil
	}
	return nil, fmt.Errorf("x: verify_credentials unavailable")
}

func fetchXFromHomeHTML(ctx context.Context, cookie, userID string) (*platforms.MetricsResult, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, "https://x.com/home", nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set("Cookie", cookie)
	req.Header.Set("User-Agent", "Mozilla/5.0 (Macintosh; Intel Mac OS X 10_15_7) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/159.0.0.0 Safari/537.36")
	req.Header.Set("Accept", "text/html,application/xhtml+xml")
	client := &http.Client{Timeout: 30 * time.Second}
	resp, err := client.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	body, _ := io.ReadAll(io.LimitReader(resp.Body, 4<<20))
	if resp.StatusCode >= 400 {
		return nil, fmt.Errorf("x: home HTTP %d", resp.StatusCode)
	}
	html := string(body)

	snippet := html
	if userID != "" {
		marker := `"` + userID + `":{`
		if i := strings.Index(html, marker); i >= 0 {
			end := i + 2500
			if end > len(html) {
				end = len(html)
			}
			snippet = html[i:end]
		}
	}

	followers := firstInt(reFollowers, snippet)
	following := firstInt(reFriends, snippet)
	posts := firstInt(reStatuses, snippet)
	if followers == 0 && following == 0 && posts == 0 {
		return nil, fmt.Errorf("x: 主页未解析到账号计数，请重新登录后再试")
	}
	screen := firstString(reScreen, snippet)
	name := firstString(reName, snippet)
	return &platforms.MetricsResult{
		Followers: followers,
		Following: following,
		Posts:     posts,
		Raw: map[string]any{
			"platform":    "x",
			"source":      "x.com/home",
			"user_id":     userID,
			"screen_name": screen,
			"name":        name,
			"followers":   followers,
			"following":   following,
			"posts":       posts,
		},
	}, nil
}

func xUserID(storagePath string) string {
	v := browserutil.CookieValue(storagePath, "twid", "x.com")
	if v == "" {
		v = browserutil.CookieValue(storagePath, "twid", "twitter.com")
	}
	if dec, err := url.QueryUnescape(v); err == nil {
		v = dec
	}
	return strings.TrimPrefix(v, "u=")
}

func firstInt(re *regexp.Regexp, s string) int64 {
	m := re.FindStringSubmatch(s)
	if len(m) < 2 {
		return 0
	}
	n, _ := strconv.ParseInt(m[1], 10, 64)
	return n
}

func firstString(re *regexp.Regexp, s string) string {
	m := re.FindStringSubmatch(s)
	if len(m) < 2 {
		return ""
	}
	return m[1]
}
