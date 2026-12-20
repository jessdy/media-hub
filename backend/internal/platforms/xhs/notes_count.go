package xhs

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"io"
	"net"
	"net/http"
	"os"
	"os/exec"
	"strings"
	"sync"
	"time"

	"media-hub/internal/cdp"
	"media-hub/internal/platforms/browserutil"
)

// countPostedNotes opens a short-lived Chrome session, injects the account
// cookies, scrolls the public profile, and counts unique note IDs from the
// signed user_posted responses the page itself makes.
func countPostedNotes(ctx context.Context, storagePath, userID string) (int64, error) {
	if userID == "" {
		return 0, fmt.Errorf("xhs: 缺少 userId")
	}
	cookies := browserutil.Cookies(storagePath)
	if len(cookies) == 0 {
		return 0, fmt.Errorf("xhs: 无 Cookie")
	}
	bin, err := browserutil.FindChrome(os.Getenv("LOGIN_BROWSER_PATH"))
	if err != nil {
		return 0, err
	}

	port, err := freePort()
	if err != nil {
		return 0, err
	}
	profile, err := os.MkdirTemp("", "xhs-notes-*")
	if err != nil {
		return 0, err
	}
	defer os.RemoveAll(profile)

	cmd := exec.Command(bin,
		"--user-data-dir="+profile,
		fmt.Sprintf("--remote-debugging-port=%d", port),
		"--no-first-run",
		"--no-default-browser-check",
		"--disable-blink-features=AutomationControlled",
		"--headless=new",
		"--disable-gpu",
		"--window-size=1200,900",
		"about:blank",
	)
	if err := cmd.Start(); err != nil {
		return 0, fmt.Errorf("启动浏览器失败: %w", err)
	}
	exited := make(chan struct{})
	go func() { _ = cmd.Wait(); close(exited) }()
	defer func() {
		_ = cmd.Process.Kill()
		select {
		case <-exited:
		case <-time.After(4 * time.Second):
		}
	}()

	endpoint := fmt.Sprintf("http://127.0.0.1:%d", port)
	deadline := time.Now().Add(20 * time.Second)
	for {
		if _, err := cdp.BrowserURL(ctx, endpoint); err == nil {
			break
		}
		select {
		case <-exited:
			return 0, fmt.Errorf("浏览器已退出")
		case <-ctx.Done():
			return 0, ctx.Err()
		case <-time.After(150 * time.Millisecond):
			if time.Now().After(deadline) {
				return 0, fmt.Errorf("浏览器启动超时")
			}
		}
	}

	wanted := make(map[string]struct{})
	var wantedMu sync.Mutex
	bodies := make(chan string, 16)

	wsURL, err := cdp.BrowserURL(ctx, endpoint)
	if err != nil {
		return 0, err
	}
	client, err := cdp.Dial(ctx, wsURL, func(ev cdp.Event) {
		switch ev.Method {
		case "Network.responseReceived":
			var p struct {
				RequestID string `json:"requestId"`
				Response  struct {
					URL    string `json:"url"`
					Status int    `json:"status"`
				} `json:"response"`
			}
			if json.Unmarshal(ev.Params, &p) != nil {
				return
			}
			if p.Response.Status == 200 && strings.Contains(p.Response.URL, "user_posted") {
				wantedMu.Lock()
				wanted[p.RequestID] = struct{}{}
				wantedMu.Unlock()
			}
		case "Network.loadingFinished":
			var p struct {
				RequestID string `json:"requestId"`
			}
			if json.Unmarshal(ev.Params, &p) != nil {
				return
			}
			wantedMu.Lock()
			_, ok := wanted[p.RequestID]
			delete(wanted, p.RequestID)
			wantedMu.Unlock()
			if ok {
				select {
				case bodies <- p.RequestID:
				default:
				}
			}
		}
	})
	if err != nil {
		return 0, err
	}
	defer client.Close()

	pageID, err := firstPageTarget(ctx, endpoint)
	if err != nil {
		return 0, err
	}
	var attach struct {
		SessionID string `json:"sessionId"`
	}
	if err := client.Call(ctx, "", "Target.attachToTarget", map[string]any{
		"targetId": pageID,
		"flatten":  true,
	}, &attach); err != nil {
		return 0, err
	}
	sid := attach.SessionID
	_ = client.Call(ctx, sid, "Network.enable", nil, nil)
	_ = client.Call(ctx, sid, "Page.enable", nil, nil)
	_ = client.Call(ctx, sid, "Runtime.enable", nil, nil)

	for _, c := range cookies {
		name, _ := c["name"].(string)
		value, _ := c["value"].(string)
		if name == "" {
			continue
		}
		domain, _ := c["domain"].(string)
		if domain == "" {
			domain = ".xiaohongshu.com"
		}
		if !strings.HasPrefix(domain, ".") {
			domain = "." + strings.TrimPrefix(domain, ".")
		}
		path, _ := c["path"].(string)
		if path == "" {
			path = "/"
		}
		httpOnly, _ := c["httpOnly"].(bool)
		_ = client.Call(ctx, sid, "Network.setCookie", map[string]any{
			"name":     name,
			"value":    fmt.Sprint(value),
			"domain":   domain,
			"path":     path,
			"secure":   true,
			"httpOnly": httpOnly,
		}, nil)
	}

	profileURL := "https://www.xiaohongshu.com/user/profile/" + userID
	if err := client.Call(ctx, sid, "Page.navigate", map[string]any{"url": profileURL}, nil); err != nil {
		return 0, err
	}

	ids := map[string]struct{}{}
	hasMore := true
	apiPages := 0
	idle := 0

	drain := func() {
		for {
			select {
			case rid := <-bodies:
				var res struct {
					Body   string `json:"body"`
					Base64 bool   `json:"base64Encoded"`
				}
				callCtx, cancel := context.WithTimeout(ctx, 5*time.Second)
				err := client.Call(callCtx, sid, "Network.getResponseBody", map[string]any{"requestId": rid}, &res)
				cancel()
				if err != nil {
					continue
				}
				raw := []byte(res.Body)
				if res.Base64 {
					raw, err = base64.StdEncoding.DecodeString(res.Body)
					if err != nil {
						continue
					}
				}
				var payload struct {
					Success bool `json:"success"`
					Data    struct {
						Notes   []json.RawMessage `json:"notes"`
						HasMore *bool             `json:"has_more"`
					} `json:"data"`
				}
				if json.Unmarshal(raw, &payload) != nil || payload.Success == false {
					continue
				}
				if len(payload.Data.Notes) == 0 && payload.Data.HasMore == nil {
					continue
				}
				apiPages++
				for _, n := range payload.Data.Notes {
					if id := noteIDFromRaw(n); id != "" {
						ids[id] = struct{}{}
					}
				}
				if payload.Data.HasMore != nil {
					hasMore = *payload.Data.HasMore
				}
			default:
				return
			}
		}
	}

	// Wait for the first page of notes, then keep scrolling until exhausted.
	scrollDeadline := time.Now().Add(90 * time.Second)
	for time.Now().Before(scrollDeadline) {
		select {
		case <-ctx.Done():
			return 0, ctx.Err()
		case <-exited:
			return 0, fmt.Errorf("浏览器已退出")
		default:
		}
		before := len(ids)
		_ = client.Call(ctx, sid, "Runtime.evaluate", map[string]any{
			"expression":    `window.scrollTo(0, document.body.scrollHeight)`,
			"returnByValue": true,
		}, nil)
		select {
		case <-time.After(900 * time.Millisecond):
		case <-ctx.Done():
			return 0, ctx.Err()
		}
		drain()
		if len(ids) == before {
			idle++
		} else {
			idle = 0
		}
		if apiPages > 0 && !hasMore && idle >= 2 {
			break
		}
		if idle >= 8 {
			break
		}
	}
	drain()
	if len(ids) == 0 {
		return 0, fmt.Errorf("xhs: 未能统计发帖数")
	}
	return int64(len(ids)), nil
}

func noteIDFromRaw(raw json.RawMessage) string {
	var n map[string]any
	if json.Unmarshal(raw, &n) != nil {
		return ""
	}
	for _, key := range []string{"note_id", "noteId", "id"} {
		if s, ok := n[key].(string); ok && s != "" {
			return s
		}
	}
	if card, ok := n["note_card"].(map[string]any); ok {
		for _, key := range []string{"note_id", "noteId", "id"} {
			if s, ok := card[key].(string); ok && s != "" {
				return s
			}
		}
	}
	return ""
}

func firstPageTarget(ctx context.Context, endpoint string) (string, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, endpoint+"/json/list", nil)
	if err != nil {
		return "", err
	}
	resp, err := (&http.Client{Timeout: 5 * time.Second}).Do(req)
	if err != nil {
		return "", err
	}
	defer resp.Body.Close()
	body, err := io.ReadAll(io.LimitReader(resp.Body, 1<<20))
	if err != nil {
		return "", err
	}
	var list []struct {
		ID   string `json:"id"`
		Type string `json:"type"`
		URL  string `json:"url"`
	}
	if err := json.Unmarshal(body, &list); err != nil {
		return "", err
	}
	for _, t := range list {
		if t.Type == "page" && !strings.HasPrefix(t.URL, "devtools://") {
			return t.ID, nil
		}
	}
	return "", fmt.Errorf("无可用页面目标")
}

func freePort() (int, error) {
	l, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		return 0, err
	}
	defer l.Close()
	return l.Addr().(*net.TCPAddr).Port, nil
}
