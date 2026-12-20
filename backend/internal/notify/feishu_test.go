package notify

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestFeishuSendTextUsesPlatformBot(t *testing.T) {
	var tokenHits, sendHits int
	var gotAuth, gotReceive, gotContent string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch {
		case r.URL.Path == "/open-apis/auth/v3/tenant_access_token/internal":
			tokenHits++
			_ = json.NewEncoder(w).Encode(map[string]any{
				"code": 0, "msg": "ok", "tenant_access_token": "t-test", "expire": 7200,
			})
		case r.URL.Path == "/open-apis/im/v1/messages":
			sendHits++
			if r.URL.Query().Get("receive_id_type") != "chat_id" {
				t.Errorf("receive_id_type = %s", r.URL.Query().Get("receive_id_type"))
			}
			gotAuth = r.Header.Get("Authorization")
			raw, _ := io.ReadAll(r.Body)
			var body struct {
				ReceiveID string `json:"receive_id"`
				MsgType   string `json:"msg_type"`
				Content   string `json:"content"`
			}
			_ = json.Unmarshal(raw, &body)
			gotReceive = body.ReceiveID
			gotContent = body.Content
			_ = json.NewEncoder(w).Encode(map[string]any{"code": 0, "msg": "ok"})
		default:
			http.NotFound(w, r)
		}
	}))
	defer srv.Close()

	client := &Feishu{HTTP: srv.Client(), BaseURL: srv.URL}
	cfg := FeishuSettings{AppID: "cli_test", AppSecret: "secret", ChatID: "oc_chat"}
	if err := client.SendText(context.Background(), cfg, "你好"); err != nil {
		t.Fatal(err)
	}
	if err := client.SendText(context.Background(), cfg, "第二条"); err != nil {
		t.Fatal(err)
	}
	if tokenHits != 1 {
		t.Fatalf("token hits = %d", tokenHits)
	}
	if sendHits != 2 {
		t.Fatalf("send hits = %d", sendHits)
	}
	if gotAuth != "Bearer t-test" {
		t.Fatalf("auth = %s", gotAuth)
	}
	if gotReceive != "oc_chat" {
		t.Fatalf("receive_id = %s", gotReceive)
	}
	if !strings.Contains(gotContent, "第二条") {
		t.Fatalf("content = %s", gotContent)
	}
}

func TestFeishuListChats(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/open-apis/auth/v3/tenant_access_token/internal":
			_ = json.NewEncoder(w).Encode(map[string]any{
				"code": 0, "tenant_access_token": "t-test", "expire": 7200,
			})
		case "/open-apis/im/v1/chats":
			_ = json.NewEncoder(w).Encode(map[string]any{
				"code": 0,
				"data": map[string]any{
					"items": []map[string]string{{"chat_id": "oc_1", "name": "运营群"}},
				},
			})
		default:
			http.NotFound(w, r)
		}
	}))
	defer srv.Close()

	client := &Feishu{HTTP: srv.Client(), BaseURL: srv.URL}
	chats, err := client.ListChats(context.Background(), FeishuSettings{AppID: "cli_test", AppSecret: "secret"})
	if err != nil {
		t.Fatal(err)
	}
	if len(chats) != 1 || chats[0].ChatID != "oc_1" || chats[0].Name != "运营群" {
		t.Fatalf("chats = %#v", chats)
	}
}
