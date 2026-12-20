package wechat_mp

import (
	"encoding/json"
	"testing"

	"media-hub/internal/models"
)

func TestAPIBase(t *testing.T) {
	if got := APIBase(nil); got != defaultAPIBase {
		t.Fatalf("nil: %s", got)
	}
	creds := &models.AccountCredentials{Extra: json.RawMessage(`{}`)}
	if got := APIBase(creds); got != defaultAPIBase {
		t.Fatalf("empty: %s", got)
	}
	creds.Extra = json.RawMessage(`{"api_proxy":" https://wx.example.com/ "}`)
	if got := APIBase(creds); got != "https://wx.example.com" {
		t.Fatalf("proxy: %s", got)
	}
	if got := apiURL(creds, "cgi-bin/token"); got != "https://wx.example.com/cgi-bin/token" {
		t.Fatalf("url: %s", got)
	}
}
