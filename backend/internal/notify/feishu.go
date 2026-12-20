package notify

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"
	"sync"
	"time"
)

// FeishuSettings is the persisted platform bot configuration.
type FeishuSettings struct {
	Enabled   bool         `json:"enabled"`
	AppID     string       `json:"app_id"`
	AppSecret string       `json:"app_secret,omitempty"`
	ChatID    string       `json:"chat_id"`
	Events    FeishuEvents `json:"events"`
}

type FeishuEvents struct {
	PublishSuccess bool `json:"publish_success"`
	PublishFailed  bool `json:"publish_failed"`
	LoginExpired   bool `json:"login_expired"`
	MetricsDone    bool `json:"metrics_done"`
}

type FeishuChat struct {
	ChatID string `json:"chat_id"`
	Name   string `json:"name"`
}

func DefaultFeishuSettings() FeishuSettings {
	return FeishuSettings{
		Events: FeishuEvents{
			PublishSuccess: true,
			PublishFailed:  true,
			LoginExpired:   true,
			MetricsDone:    false,
		},
	}
}

// Public returns a copy safe to send to the browser (secret masked).
func (s FeishuSettings) Public() FeishuSettings {
	out := s
	if out.AppSecret != "" {
		out.AppSecret = "********"
	}
	return out
}

func (s FeishuSettings) Ready() bool {
	return s.Enabled && s.Configured()
}

// Configured reports whether the platform bot can send, even if notifications are off.
func (s FeishuSettings) Configured() bool {
	return s.credentialsReady() && strings.TrimSpace(s.ChatID) != ""
}

func (s FeishuSettings) credentialsReady() bool {
	return strings.TrimSpace(s.AppID) != "" && strings.TrimSpace(s.AppSecret) != "" && s.AppSecret != "********"
}

// Feishu sends messages through a Feishu open-platform app bot.
type Feishu struct {
	HTTP    *http.Client
	BaseURL string

	mu        sync.Mutex
	token     string
	tokenKey  string
	tokenTill time.Time
}

func NewFeishu() *Feishu {
	return &Feishu{HTTP: &http.Client{Timeout: 15 * time.Second}}
}

func (f *Feishu) client() *http.Client {
	if f != nil && f.HTTP != nil {
		return f.HTTP
	}
	return &http.Client{Timeout: 15 * time.Second}
}

func (f *Feishu) base() string {
	if f != nil && strings.TrimSpace(f.BaseURL) != "" {
		return strings.TrimRight(f.BaseURL, "/")
	}
	return "https://open.feishu.cn"
}

// SendText posts a plain-text message to the configured chat.
func (f *Feishu) SendText(ctx context.Context, cfg FeishuSettings, text string) error {
	if !cfg.credentialsReady() || strings.TrimSpace(cfg.ChatID) == "" {
		return fmt.Errorf("未配置飞书消息")
	}
	token, err := f.tenantToken(ctx, cfg)
	if err != nil {
		return err
	}
	content, err := json.Marshal(map[string]string{"text": text})
	if err != nil {
		return err
	}
	endpoint := f.base() + "/open-apis/im/v1/messages?receive_id_type=chat_id"
	return f.postJSON(ctx, endpoint, token, map[string]any{
		"receive_id": strings.TrimSpace(cfg.ChatID),
		"msg_type":   "text",
		"content":    string(content),
	})
}

// ListChats returns groups the app bot has joined.
func (f *Feishu) ListChats(ctx context.Context, cfg FeishuSettings) ([]FeishuChat, error) {
	if !cfg.credentialsReady() {
		return nil, fmt.Errorf("请先填写 App ID 和 App Secret")
	}
	token, err := f.tenantToken(ctx, cfg)
	if err != nil {
		return nil, err
	}
	var chats []FeishuChat
	pageToken := ""
	for i := 0; i < 5; i++ {
		query := url.Values{}
		query.Set("page_size", "100")
		if pageToken != "" {
			query.Set("page_token", pageToken)
		}
		endpoint := f.base() + "/open-apis/im/v1/chats?" + query.Encode()
		var out struct {
			Code int    `json:"code"`
			Msg  string `json:"msg"`
			Data struct {
				Items []struct {
					ChatID string `json:"chat_id"`
					Name   string `json:"name"`
				} `json:"items"`
				HasMore   bool   `json:"has_more"`
				PageToken string `json:"page_token"`
			} `json:"data"`
		}
		if err := f.getJSON(ctx, endpoint, token, &out); err != nil {
			return nil, err
		}
		if out.Code != 0 {
			return nil, fmt.Errorf("读取飞书群失败: code=%d msg=%s", out.Code, out.Msg)
		}
		for _, item := range out.Data.Items {
			if strings.TrimSpace(item.ChatID) == "" {
				continue
			}
			name := strings.TrimSpace(item.Name)
			if name == "" {
				name = item.ChatID
			}
			chats = append(chats, FeishuChat{ChatID: item.ChatID, Name: name})
		}
		if !out.Data.HasMore || strings.TrimSpace(out.Data.PageToken) == "" {
			break
		}
		pageToken = out.Data.PageToken
	}
	if chats == nil {
		chats = []FeishuChat{}
	}
	return chats, nil
}

func (f *Feishu) tenantToken(ctx context.Context, cfg FeishuSettings) (string, error) {
	key := strings.TrimSpace(cfg.AppID) + "\n" + cfg.AppSecret
	f.mu.Lock()
	if f.token != "" && f.tokenKey == key && time.Now().Before(f.tokenTill) {
		token := f.token
		f.mu.Unlock()
		return token, nil
	}
	f.mu.Unlock()

	raw, err := json.Marshal(map[string]string{
		"app_id":     strings.TrimSpace(cfg.AppID),
		"app_secret": cfg.AppSecret,
	})
	if err != nil {
		return "", err
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, f.base()+"/open-apis/auth/v3/tenant_access_token/internal", bytes.NewReader(raw))
	if err != nil {
		return "", err
	}
	req.Header.Set("Content-Type", "application/json; charset=utf-8")
	resp, err := f.client().Do(req)
	if err != nil {
		return "", err
	}
	defer resp.Body.Close()
	body, _ := io.ReadAll(io.LimitReader(resp.Body, 1<<20))
	var out struct {
		Code              int    `json:"code"`
		Msg               string `json:"msg"`
		TenantAccessToken string `json:"tenant_access_token"`
		Expire            int    `json:"expire"`
	}
	_ = json.Unmarshal(body, &out)
	if resp.StatusCode >= 400 {
		return "", fmt.Errorf("飞书 HTTP %d: %s", resp.StatusCode, strings.TrimSpace(string(body)))
	}
	if out.Code != 0 || strings.TrimSpace(out.TenantAccessToken) == "" {
		msg := strings.TrimSpace(out.Msg)
		if msg == "" {
			msg = strings.TrimSpace(string(body))
		}
		return "", fmt.Errorf("获取飞书访问凭证失败: %s", msg)
	}
	ttl := out.Expire
	if ttl <= 0 {
		ttl = 7200
	}
	// Refresh a minute early so a send does not race token expiry.
	hold := time.Duration(ttl-60) * time.Second
	if hold < time.Minute {
		hold = time.Minute
	}
	f.mu.Lock()
	f.token = out.TenantAccessToken
	f.tokenKey = key
	f.tokenTill = time.Now().Add(hold)
	f.mu.Unlock()
	return out.TenantAccessToken, nil
}

func (f *Feishu) postJSON(ctx context.Context, endpoint, token string, payload map[string]any) error {
	raw, err := json.Marshal(payload)
	if err != nil {
		return err
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, endpoint, bytes.NewReader(raw))
	if err != nil {
		return err
	}
	req.Header.Set("Content-Type", "application/json; charset=utf-8")
	req.Header.Set("Authorization", "Bearer "+token)
	resp, err := f.client().Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	body, _ := io.ReadAll(io.LimitReader(resp.Body, 1<<20))
	var out struct {
		Code int    `json:"code"`
		Msg  string `json:"msg"`
	}
	_ = json.Unmarshal(body, &out)
	if resp.StatusCode >= 400 {
		return fmt.Errorf("飞书 HTTP %d: %s", resp.StatusCode, strings.TrimSpace(string(body)))
	}
	if out.Code != 0 {
		return fmt.Errorf("飞书消息发送失败: code=%d msg=%s", out.Code, out.Msg)
	}
	return nil
}

func (f *Feishu) getJSON(ctx context.Context, endpoint, token string, dest any) error {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, endpoint, nil)
	if err != nil {
		return err
	}
	req.Header.Set("Authorization", "Bearer "+token)
	resp, err := f.client().Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	body, _ := io.ReadAll(io.LimitReader(resp.Body, 1<<20))
	if resp.StatusCode >= 400 {
		return fmt.Errorf("飞书 HTTP %d: %s", resp.StatusCode, strings.TrimSpace(string(body)))
	}
	if err := json.Unmarshal(body, dest); err != nil {
		return fmt.Errorf("飞书返回无法解析")
	}
	return nil
}
