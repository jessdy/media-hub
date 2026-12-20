package browserutil

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"

	"media-hub/internal/models"
)

// HasSessionCookies reports whether storage_dir/cookies.json looks non-empty.
func HasSessionCookies(storagePath string) bool {
	path := filepath.Join(storagePath, "cookies.json")
	st, err := os.Stat(path)
	if err != nil || st.Size() < 8 {
		return false
	}
	b, err := os.ReadFile(path)
	if err != nil {
		return false
	}
	var raw any
	if err := json.Unmarshal(b, &raw); err != nil {
		return len(strings.TrimSpace(string(b))) > 2
	}
	switch v := raw.(type) {
	case []any:
		return len(v) > 0
	case map[string]any:
		return len(v) > 0
	default:
		return true
	}
}

// LoggedIn is true when cookie jar has entries, or a live CDP session exists
// for an account already marked login_ok (Obscura may rewrite cookies.json to
// [] while the process is running).
func LoggedIn(account *models.Account, cdpURL string) bool {
	if HasSessionCookies(account.StoragePath) {
		return true
	}
	return cdpURL != "" && account.Status == models.AccountLoginOK
}

// CookieHeader builds a Cookie header for domains containing needle (best-effort).
func CookieHeader(storagePath, domainNeedle string) string {
	list := readCookies(storagePath)
	parts := make([]string, 0, len(list))
	for _, c := range list {
		domain, _ := c["domain"].(string)
		name, _ := c["name"].(string)
		value, _ := c["value"].(string)
		if name == "" {
			continue
		}
		if domainNeedle == "" || strings.Contains(domain, domainNeedle) {
			parts = append(parts, name+"="+value)
		}
	}
	return strings.Join(parts, "; ")
}

// CookieValue returns the first cookie with the given name (optional domain needle).
func CookieValue(storagePath, name, domainNeedle string) string {
	for _, c := range readCookies(storagePath) {
		n, _ := c["name"].(string)
		if n != name {
			continue
		}
		domain, _ := c["domain"].(string)
		if domainNeedle != "" && !strings.Contains(domain, domainNeedle) {
			continue
		}
		value, _ := c["value"].(string)
		return value
	}
	return ""
}

// Cookies returns the Obscura cookie jar entries for an identity storage path.
func Cookies(storagePath string) []map[string]any {
	return readCookies(storagePath)
}

func readCookies(storagePath string) []map[string]any {
	path := filepath.Join(storagePath, "cookies.json")
	b, err := os.ReadFile(path)
	if err != nil {
		return nil
	}
	var list []map[string]any
	if err := json.Unmarshal(b, &list); err != nil {
		return nil
	}
	return list
}
