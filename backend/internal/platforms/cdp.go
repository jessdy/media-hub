package platforms

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"time"
)

// Minimal CDP helper: resolve websocket debugger URL then send one-shot Runtime.evaluate via HTTP is not enough.
// Obscura exposes CDP over WS; for MVP we use /json/version + instruct OpenLogin via documented URLs,
// and Publish/LoginCheck use HTTP checks against creator centers with cookie file awareness.
// For browser navigation we call obscura fetch when CDP WS client is unavailable.

type versionResp struct {
	WebSocketDebuggerURL string `json:"webSocketDebuggerUrl"`
}

func CDPWebSocketURL(ctx context.Context, httpEndpoint string) (string, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, httpEndpoint+"/json/version", nil)
	if err != nil {
		return "", err
	}
	client := &http.Client{Timeout: 5 * time.Second}
	resp, err := client.Do(req)
	if err != nil {
		return "", err
	}
	defer resp.Body.Close()
	body, _ := io.ReadAll(resp.Body)
	var v versionResp
	if err := json.Unmarshal(body, &v); err != nil {
		return "", fmt.Errorf("cdp version: %w body=%s", err, string(body))
	}
	if v.WebSocketDebuggerURL == "" {
		return "", fmt.Errorf("empty webSocketDebuggerUrl")
	}
	return v.WebSocketDebuggerURL, nil
}

// PostJSON is a small helper for platform HTTP APIs.
func PostJSON(ctx context.Context, url string, headers map[string]string, payload any) ([]byte, int, error) {
	b, err := json.Marshal(payload)
	if err != nil {
		return nil, 0, err
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, url, bytes.NewReader(b))
	if err != nil {
		return nil, 0, err
	}
	req.Header.Set("Content-Type", "application/json")
	for k, v := range headers {
		req.Header.Set(k, v)
	}
	client := &http.Client{Timeout: 60 * time.Second}
	resp, err := client.Do(req)
	if err != nil {
		return nil, 0, err
	}
	defer resp.Body.Close()
	body, _ := io.ReadAll(resp.Body)
	return body, resp.StatusCode, nil
}

func GetJSON(ctx context.Context, url string, headers map[string]string) ([]byte, int, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, url, nil)
	if err != nil {
		return nil, 0, err
	}
	for k, v := range headers {
		req.Header.Set(k, v)
	}
	client := &http.Client{Timeout: 60 * time.Second}
	resp, err := client.Do(req)
	if err != nil {
		return nil, 0, err
	}
	defer resp.Body.Close()
	body, _ := io.ReadAll(resp.Body)
	return body, resp.StatusCode, nil
}
