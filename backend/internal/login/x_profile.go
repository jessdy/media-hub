package login

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/url"
	"strings"
	"time"
)

// Public web bearer used by x.com itself; enough to call account APIs with a session.
const xBearer = "Bearer AAAAAAAAAAAAAAAAAAAAANRILgAAAAAAnNwIzUejRCOuH5E6I8xnZz4puTs%3D1Zv7ttfk8LF81IUq16cHjhLTvJu4FA33AGWWjCpTnA"

// Overridable in tests. verify_credentials and settings currently answer 404,
// while account/multi/list.json still returns the signed-in name and handle.
var (
	xMultiListURLs = []string{
		"https://x.com/i/api/1.1/account/multi/list.json",
		"https://api.x.com/1.1/account/multi/list.json",
	}
	xVerifyURLs = []string{
		"https://x.com/i/api/1.1/account/verify_credentials.json",
		"https://api.x.com/1.1/account/verify_credentials.json",
		"https://api.twitter.com/1.1/account/verify_credentials.json",
	}
	xSettingsURLs = []string{
		"https://x.com/i/api/1.1/account/settings.json",
		"https://api.x.com/1.1/account/settings.json",
	}
)

func resolveXProfile(ctx context.Context, cookies []chromeCookie) Profile {
	out := Profile{}
	auth, ct0 := "", ""
	var parts []string
	for _, c := range cookies {
		domain := strings.TrimPrefix(c.Domain, ".")
		if !(domain == "x.com" || strings.HasSuffix(domain, ".x.com") ||
			domain == "twitter.com" || strings.HasSuffix(domain, ".twitter.com")) {
			continue
		}
		parts = append(parts, c.Name+"="+c.Value)
		switch c.Name {
		case "auth_token":
			auth = c.Value
		case "ct0":
			ct0 = c.Value
		case "twid":
			v := c.Value
			if dec, err := url.QueryUnescape(v); err == nil {
				v = dec
			}
			out.ID = clean(strings.TrimPrefix(v, "u="))
		}
	}
	if auth == "" {
		return out
	}

	client := &http.Client{Timeout: 12 * time.Second}
	headers := xProfileHeaders(strings.Join(parts, "; "), ct0)
	userID := out.ID

	for _, rawURL := range xMultiListURLs {
		body, err := xGetJSON(ctx, client, rawURL, headers)
		if err != nil {
			continue
		}
		if p := profileFromXMultiList(body, userID); p.Name != "" || strings.HasPrefix(p.ID, "@") {
			return mergeXProfile(out, p)
		}
	}
	for _, rawURL := range xVerifyURLs {
		body, err := xGetJSON(ctx, client, rawURL, headers)
		if err != nil {
			continue
		}
		if p := profileFromXUser(body); p.Name != "" || strings.HasPrefix(p.ID, "@") {
			return mergeXProfile(out, p)
		}
	}
	for _, rawURL := range xSettingsURLs {
		body, err := xGetJSON(ctx, client, rawURL, headers)
		if err != nil {
			continue
		}
		if p := profileFromXUser(body); p.Name != "" || strings.HasPrefix(p.ID, "@") {
			return mergeXProfile(out, p)
		}
	}
	return out
}

func xProfileHeaders(cookie, ct0 string) http.Header {
	headers := http.Header{}
	headers.Set("Authorization", xBearer)
	headers.Set("Cookie", cookie)
	headers.Set("User-Agent", "Mozilla/5.0 (Macintosh; Intel Mac OS X 10_15_7) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/159.0.0.0 Safari/537.36")
	headers.Set("x-twitter-auth-type", "OAuth2Session")
	headers.Set("x-twitter-active-user", "yes")
	headers.Set("x-twitter-client-language", "zh-cn")
	headers.Set("Origin", "https://x.com")
	headers.Set("Referer", "https://x.com/home")
	if ct0 != "" {
		headers.Set("x-csrf-token", ct0)
	}
	return headers
}

func xGetJSON(ctx context.Context, client *http.Client, rawURL string, headers http.Header) ([]byte, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, rawURL, nil)
	if err != nil {
		return nil, err
	}
	req.Header = headers.Clone()
	resp, err := client.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	body, err := io.ReadAll(io.LimitReader(resp.Body, 1<<20))
	if err != nil {
		return nil, err
	}
	if resp.StatusCode >= 400 {
		return nil, errors.New("x profile status")
	}
	return body, nil
}

func mergeXProfile(base, got Profile) Profile {
	if got.Name != "" {
		base.Name = got.Name
	}
	if got.ID != "" {
		base.ID = got.ID
	}
	if got.Avatar != "" {
		base.Avatar = got.Avatar
	}
	return base
}

func profileFromXMultiList(body []byte, userID string) Profile {
	var doc struct {
		Users []map[string]any `json:"users"`
	}
	dec := json.NewDecoder(bytes.NewReader(body))
	dec.UseNumber()
	if dec.Decode(&doc) != nil || len(doc.Users) == 0 {
		return Profile{}
	}
	chosen := doc.Users[0]
	if userID != "" {
		matched := false
		for _, user := range doc.Users {
			if xScalar(user["user_id"]) == userID || xScalar(user["id_str"]) == userID || xScalar(user["id"]) == userID {
				chosen = user
				matched = true
				break
			}
		}
		if !matched && len(doc.Users) > 1 {
			return Profile{}
		}
	}
	return profileFromXFields(chosen)
}

func profileFromXUser(body []byte) Profile {
	var user map[string]any
	dec := json.NewDecoder(bytes.NewReader(body))
	dec.UseNumber()
	if dec.Decode(&user) != nil {
		return Profile{}
	}
	return profileFromXFields(user)
}

func profileFromXFields(user map[string]any) Profile {
	var p Profile
	if name := clean(xScalar(user["name"])); name != "" {
		p.Name = name
	}
	if screen := strings.TrimPrefix(xScalar(user["screen_name"]), "@"); screen != "" {
		p.ID = "@" + screen
		if p.Name == "" {
			p.Name = clean(screen)
		}
	}
	if avatar := strings.TrimSpace(xScalar(user["avatar_image_url"])); avatar != "" {
		p.Avatar = avatar
	} else if avatar := strings.TrimSpace(xScalar(user["profile_image_url_https"])); avatar != "" {
		p.Avatar = avatar
	}
	return p
}

func xScalar(v any) string {
	switch t := v.(type) {
	case string:
		return strings.TrimSpace(t)
	case json.Number:
		if s := t.String(); s != "" && s != "0" {
			return s
		}
	}
	return ""
}
