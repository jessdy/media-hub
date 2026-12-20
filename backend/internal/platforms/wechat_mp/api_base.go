package wechat_mp

import (
	"encoding/json"
	"strings"

	"media-hub/internal/models"
)

const defaultAPIBase = "https://api.weixin.qq.com"

// APIBase returns the WeChat Open API origin. When credentials include
// extra.api_proxy, that value replaces https://api.weixin.qq.com (trailing
// slash stripped). Paths such as /cgi-bin/token are appended unchanged.
func APIBase(creds *models.AccountCredentials) string {
	if creds == nil || len(creds.Extra) == 0 {
		return defaultAPIBase
	}
	var extra map[string]any
	if json.Unmarshal(creds.Extra, &extra) != nil {
		return defaultAPIBase
	}
	raw, _ := extra["api_proxy"].(string)
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return defaultAPIBase
	}
	return strings.TrimRight(raw, "/")
}

func apiURL(creds *models.AccountCredentials, pathAndQuery string) string {
	if !strings.HasPrefix(pathAndQuery, "/") {
		pathAndQuery = "/" + pathAndQuery
	}
	return APIBase(creds) + pathAndQuery
}
