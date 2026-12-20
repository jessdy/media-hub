package modelcatalog

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"sort"
	"strings"
	"time"
	"unicode"

	"github.com/google/uuid"
)

type RemoteModel struct {
	ID      string `json:"id"`
	OwnedBy string `json:"owned_by,omitempty"`
}

type DiscoverInput struct {
	BaseURL string `json:"base_url"`
	APIKey  string `json:"api_key"`
	ID      string `json:"id,omitempty"`
}

func (s *Store) DiscoverModels(ctx context.Context, in DiscoverInput) ([]RemoteModel, error) {
	base := strings.TrimRight(strings.TrimSpace(in.BaseURL), "/")
	key := strings.TrimSpace(in.APIKey)
	if strings.TrimSpace(in.ID) != "" && (key == "" || key == "********") {
		id, err := uuid.Parse(strings.TrimSpace(in.ID))
		if err != nil {
			return nil, BadRequest("模型 ID 无效")
		}
		item, err := s.GetStoredModel(ctx, id)
		if err != nil {
			return nil, err
		}
		if key == "" || key == "********" {
			key = item.apiKey
		}
		if base == "" {
			base = strings.TrimRight(strings.TrimSpace(item.BaseURL), "/")
		}
	}
	return DiscoverRemoteModels(ctx, base, key)
}

func DiscoverRemoteModels(ctx context.Context, baseURL, apiKey string) ([]RemoteModel, error) {
	base := strings.TrimRight(strings.TrimSpace(baseURL), "/")
	if err := ValidateModelEndpoint(base); err != nil {
		return nil, err
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, base+"/models", nil)
	if err != nil {
		return nil, BadRequest("模型接口地址无效")
	}
	if key := strings.TrimSpace(apiKey); key != "" {
		req.Header.Set("Authorization", "Bearer "+key)
	}
	client := &http.Client{Timeout: 20 * time.Second}
	resp, err := client.Do(req)
	if err != nil {
		return nil, Unprocessable("model_list_failed", "无法拉取模型列表，请检查接口地址")
	}
	defer resp.Body.Close()
	body, _ := io.ReadAll(io.LimitReader(resp.Body, 4<<20))
	if resp.StatusCode == http.StatusUnauthorized || resp.StatusCode == http.StatusForbidden {
		return nil, Unprocessable("model_list_failed", "接口拒绝访问，请检查 API Key")
	}
	if resp.StatusCode == http.StatusNotFound {
		return nil, Unprocessable("model_list_failed", "该接口没有提供 /models 列表")
	}
	if resp.StatusCode >= 400 {
		msg := strings.TrimSpace(string(body))
		if len(msg) > 180 {
			msg = msg[:180]
		}
		if msg == "" {
			msg = fmt.Sprintf("HTTP %d", resp.StatusCode)
		}
		return nil, Unprocessable("model_list_failed", "拉取模型列表失败："+msg)
	}
	list, err := ParseRemoteModels(body)
	if err != nil {
		return nil, err
	}
	if len(list) == 0 {
		return nil, Unprocessable("model_list_failed", "接口返回的模型列表为空")
	}
	return list, nil
}

func ParseRemoteModels(body []byte) ([]RemoteModel, error) {
	var root any
	if err := json.Unmarshal(body, &root); err != nil {
		return nil, Unprocessable("model_list_failed", "模型列表不是合法 JSON")
	}
	raw := extractModelItems(root)
	seen := map[string]RemoteModel{}
	for _, item := range raw {
		model, ok := coerceRemoteModel(item)
		if !ok {
			continue
		}
		if _, exists := seen[model.ID]; !exists {
			seen[model.ID] = model
		}
	}
	out := make([]RemoteModel, 0, len(seen))
	for _, item := range seen {
		out = append(out, item)
	}
	sort.Slice(out, func(i, j int) bool { return out[i].ID < out[j].ID })
	return out, nil
}

func extractModelItems(root any) []any {
	switch v := root.(type) {
	case []any:
		return v
	case map[string]any:
		for _, key := range []string{"data", "models", "items"} {
			if list, ok := v[key].([]any); ok {
				return list
			}
		}
	}
	return nil
}

func coerceRemoteModel(item any) (RemoteModel, bool) {
	switch v := item.(type) {
	case string:
		id := strings.TrimSpace(v)
		if id == "" {
			return RemoteModel{}, false
		}
		return RemoteModel{ID: id}, true
	case map[string]any:
		id := firstString(v, "id", "name", "model")
		if id == "" {
			return RemoteModel{}, false
		}
		return RemoteModel{ID: id, OwnedBy: firstString(v, "owned_by", "owner", "organization")}, true
	default:
		return RemoteModel{}, false
	}
}

func firstString(m map[string]any, keys ...string) string {
	for _, key := range keys {
		if s, ok := m[key].(string); ok {
			if trimmed := strings.TrimSpace(s); trimmed != "" {
				return trimmed
			}
		}
	}
	return ""
}

func slugModelAlias(raw string) string {
	var b strings.Builder
	lastDash := false
	for _, r := range strings.ToLower(strings.TrimSpace(raw)) {
		if (r >= 'a' && r <= 'z') || (r >= '0' && r <= '9') {
			b.WriteRune(r)
			lastDash = false
			continue
		}
		if unicode.IsLetter(r) || unicode.IsDigit(r) {
			continue
		}
		if b.Len() > 0 && !lastDash {
			b.WriteByte('-')
			lastDash = true
		}
	}
	out := strings.Trim(b.String(), "-")
	if out == "" {
		out = "model"
	}
	if out[0] < 'a' || out[0] > 'z' {
		out = "m-" + out
	}
	if len(out) < 2 {
		out += "x"
	}
	if len(out) > 63 {
		out = strings.Trim(out[:63], "-")
	}
	if !modelAliasRe.MatchString(out) {
		return "model"
	}
	return out
}

func withAliasSuffix(base string, n int) string {
	suffix := fmt.Sprintf("-%d", n)
	cut := 63 - len(suffix)
	if cut < 2 {
		cut = 2
	}
	stem := base
	if len(stem) > cut {
		stem = strings.Trim(stem[:cut], "-")
	}
	if stem == "" || stem[0] < 'a' || stem[0] > 'z' {
		stem = "model"
	}
	return stem + suffix
}
