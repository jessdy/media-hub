package wechat_mp

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"
	"time"

	"media-hub/internal/models"
	"media-hub/internal/platforms"
	"media-hub/internal/platforms/browserutil"
)

type Adapter struct{}

func New() *Adapter { return &Adapter{} }

func (a *Adapter) Platform() models.Platform { return models.PlatformWechatMP }

func (a *Adapter) OpenLogin(_ context.Context, _ *models.Account, cdpURL string) (*platforms.LoginInfo, error) {
	return &platforms.LoginInfo{
		LoginURL:    "https://mp.weixin.qq.com/",
		CDPEndpoint: cdpURL,
		Hint:        "在弹出的浏览器窗口中用管理员微信扫码登录公众平台。登录态以 Cookie 为准；发布/采数可在「配置凭证」填写 app_id / app_secret，并可选填接口反代地址。",
	}, nil
}

func (a *Adapter) LoginCheck(ctx context.Context, account *models.Account, creds *models.AccountCredentials, cdpURL string) (bool, error) {
	// Prefer the扫码登录 session written into the Obscura cookie jar.
	if account != nil && browserutil.CookieValue(account.StoragePath, "slave_sid", "mp.weixin.qq.com") != "" {
		if ok, err := a.sessionAlive(ctx, account.StoragePath); err == nil && ok {
			return true, nil
		}
	}
	if browserutil.LoggedIn(account, cdpURL) &&
		browserutil.CookieValue(account.StoragePath, "slave_sid", "mp.weixin.qq.com") != "" {
		return true, nil
	}
	// Optional API credentials: valid even without a browser session.
	if creds != nil && creds.AppID != nil && creds.AppSecret != nil && *creds.AppID != "" && *creds.AppSecret != "" {
		token, err := a.fetchAccessToken(ctx, creds)
		if err != nil {
			return false, err
		}
		return token != "", nil
	}
	return false, nil
}

// sessionAlive hits mp.weixin.qq.com with stored cookies and checks that we
// land on the creator home (not the login page).
func (a *Adapter) sessionAlive(ctx context.Context, storagePath string) (bool, error) {
	cookie := browserutil.CookieHeader(storagePath, "weixin.qq.com")
	if cookie == "" {
		cookie = browserutil.CookieHeader(storagePath, "mp.weixin.qq.com")
	}
	if cookie == "" || !strings.Contains(cookie, "slave_sid=") {
		return false, nil
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, "https://mp.weixin.qq.com/", nil)
	if err != nil {
		return false, err
	}
	req.Header.Set("Cookie", cookie)
	req.Header.Set("User-Agent", "Mozilla/5.0 (Macintosh; Intel Mac OS X 10_15_7) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/159.0.0.0 Safari/537.36")
	client := &http.Client{Timeout: 20 * time.Second}
	resp, err := client.Do(req)
	if err != nil {
		return false, err
	}
	defer resp.Body.Close()
	body, _ := io.ReadAll(io.LimitReader(resp.Body, 1<<20))
	final := resp.Request.URL.String()
	text := string(body)
	if strings.Contains(final, "/cgi-bin/home") && (strings.Contains(text, "nick_name") || strings.Contains(text, "gh_")) {
		return true, nil
	}
	if strings.Contains(text, "nick_name") && strings.Contains(text, "token=") {
		return true, nil
	}
	return false, nil
}

func (a *Adapter) fetchAccessToken(ctx context.Context, creds *models.AccountCredentials) (string, error) {
	if creds == nil || creds.AppID == nil || creds.AppSecret == nil {
		return "", fmt.Errorf("wechat_mp: app_id/app_secret required")
	}
	u := apiURL(creds, fmt.Sprintf(
		"/cgi-bin/token?grant_type=client_credential&appid=%s&secret=%s",
		url.QueryEscape(*creds.AppID), url.QueryEscape(*creds.AppSecret),
	))
	body, code, err := platforms.GetJSON(ctx, u, nil)
	if err != nil {
		return "", err
	}
	var resp struct {
		AccessToken string `json:"access_token"`
		ErrCode     int    `json:"errcode"`
		ErrMsg      string `json:"errmsg"`
	}
	_ = json.Unmarshal(body, &resp)
	if code != 200 || resp.AccessToken == "" {
		return "", fmt.Errorf("wechat token: code=%d err=%d %s base=%s", code, resp.ErrCode, resp.ErrMsg, APIBase(creds))
	}
	return resp.AccessToken, nil
}

func (a *Adapter) Publish(ctx context.Context, in platforms.PublishInput) (*platforms.PublishResult, error) {
	if in.Creds == nil || in.Creds.AppID == nil || in.Creds.AppSecret == nil {
		return nil, fmt.Errorf("wechat_mp: app_id/app_secret required")
	}
	token, err := a.fetchAccessToken(ctx, in.Creds)
	if err != nil {
		return nil, err
	}

	// Draft add (简化：单图文，封面需 media_id；无封面时仍创建草稿结构供后续完善)
	payload := map[string]any{
		"articles": []map[string]any{{
			"title":                 in.Post.Title,
			"author":                "",
			"digest":                truncate(in.Post.Body, 120),
			"content":               in.Post.Body,
			"content_source_url":    "",
			"thumb_media_id":        "",
			"need_open_comment":     0,
			"only_fans_can_comment": 0,
		}},
	}
	api := apiURL(in.Creds, "/cgi-bin/draft/add?access_token="+url.QueryEscape(token))
	body, code, err := platforms.PostJSON(ctx, api, nil, payload)
	if err != nil {
		return nil, err
	}
	var resp struct {
		MediaID string `json:"media_id"`
		ErrCode int    `json:"errcode"`
		ErrMsg  string `json:"errmsg"`
	}
	_ = json.Unmarshal(body, &resp)
	if resp.ErrCode != 0 && resp.MediaID == "" {
		return nil, fmt.Errorf("wechat draft/add: http=%d err=%d %s body=%s", code, resp.ErrCode, resp.ErrMsg, string(body))
	}
	remote := "https://mp.weixin.qq.com/"
	if resp.MediaID != "" {
		remote = "draft://" + resp.MediaID
	}
	return &platforms.PublishResult{
		RemoteURL: remote,
		Raw: map[string]any{
			"media_id": resp.MediaID,
			"api_base": APIBase(in.Creds),
			"response": json.RawMessage(body),
		},
	}, nil
}

func truncate(s string, n int) string {
	r := []rune(s)
	if len(r) <= n {
		return s
	}
	return string(r[:n])
}
