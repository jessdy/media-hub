package modelcatalog

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"strings"
	"time"
)

func TestStoredModel(ctx context.Context, item *StoredModel) error {
	if item == nil {
		return NotFound("模型不存在")
	}
	if item.Kind != "http" {
		return Unprocessable("invalid_model", "模型需要通过接口地址接入")
	}
	payload, _ := json.Marshal(map[string]any{
		"model": item.ProviderModel,
		"messages": []map[string]string{
			{"role": "user", "content": "ping"},
		},
	})
	url := strings.TrimRight(item.BaseURL, "/") + "/chat/completions"
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, url, bytes.NewReader(payload))
	if err != nil {
		return err
	}
	req.Header.Set("Content-Type", "application/json")
	if key := item.APIKey(); key != "" {
		req.Header.Set("Authorization", "Bearer "+key)
	}
	client := &http.Client{Timeout: 30 * time.Second}
	resp, err := client.Do(req)
	if err != nil {
		return Unprocessable("model_unavailable", "模型接口不可用")
	}
	defer resp.Body.Close()
	body, _ := io.ReadAll(io.LimitReader(resp.Body, 1<<20))
	if resp.StatusCode == http.StatusUnauthorized || resp.StatusCode == http.StatusForbidden {
		return Unprocessable("model_auth", "模型接口拒绝访问，请检查 API Key")
	}
	if resp.StatusCode == http.StatusTooManyRequests {
		return Unprocessable("model_rate_limited", "模型接口额度不足或请求过于频繁")
	}
	if resp.StatusCode >= 400 {
		msg := strings.TrimSpace(string(body))
		if len(msg) > 180 {
			msg = msg[:180]
		}
		if msg == "" {
			msg = fmt.Sprintf("HTTP %d", resp.StatusCode)
		}
		return Unprocessable("model_rejected", "模型接口拒绝请求："+msg)
	}
	return nil
}
