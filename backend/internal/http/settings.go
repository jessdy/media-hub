package httpapi

import (
	"encoding/json"
	"net/http"
	"strings"

	"media-hub/internal/notify"
)

func (s *Server) handleGetFeishuSettings(w http.ResponseWriter, r *http.Request) {
	cfg, err := s.Store.GetFeishuSettings(r.Context())
	if err != nil {
		writeErr(w, http.StatusInternalServerError, err)
		return
	}
	writeJSON(w, http.StatusOK, cfg.Public())
}

func (s *Server) handlePutFeishuSettings(w http.ResponseWriter, r *http.Request) {
	var in notify.FeishuSettings
	if err := decodeJSON(r, &in); err != nil {
		writeErr(w, http.StatusBadRequest, err)
		return
	}
	in.AppID = strings.TrimSpace(in.AppID)
	in.AppSecret = strings.TrimSpace(in.AppSecret)
	in.ChatID = strings.TrimSpace(in.ChatID)

	cur, err := s.Store.GetFeishuSettings(r.Context())
	if err != nil {
		writeErr(w, http.StatusInternalServerError, err)
		return
	}
	// Keep existing secret when the client sends the masked placeholder.
	if in.AppSecret == "********" {
		in.AppSecret = cur.AppSecret
	}

	if err := s.Store.PutFeishuSettings(r.Context(), in); err != nil {
		writeErr(w, http.StatusInternalServerError, err)
		return
	}
	writeJSON(w, http.StatusOK, in.Public())
}

type feishuTestBody struct {
	Text string `json:"text"`
}

func (s *Server) handleTestFeishu(w http.ResponseWriter, r *http.Request) {
	cfg, err := s.Store.GetFeishuSettings(r.Context())
	if err != nil {
		writeErr(w, http.StatusInternalServerError, err)
		return
	}
	var body feishuTestBody
	if r.Body != nil {
		_ = json.NewDecoder(r.Body).Decode(&body)
	}
	text := strings.TrimSpace(body.Text)
	if text == "" {
		text = "沫沫工作台飞书消息测试：配置正常 ✅"
	}
	if !cfg.Configured() {
		writeErr(w, http.StatusBadRequest, errString("请先填写 App ID、App Secret 和接收群并保存"))
		return
	}
	client := s.Feishu
	if client == nil {
		client = notify.NewFeishu()
	}
	if err := client.SendText(r.Context(), cfg, text); err != nil {
		writeErr(w, http.StatusBadGateway, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"ok": true})
}

type feishuChatsBody struct {
	AppID     string `json:"app_id"`
	AppSecret string `json:"app_secret"`
}

func (s *Server) handleListFeishuChats(w http.ResponseWriter, r *http.Request) {
	cur, err := s.Store.GetFeishuSettings(r.Context())
	if err != nil {
		writeErr(w, http.StatusInternalServerError, err)
		return
	}
	var body feishuChatsBody
	if r.Body != nil {
		_ = json.NewDecoder(r.Body).Decode(&body)
	}
	cfg := cur
	if id := strings.TrimSpace(body.AppID); id != "" {
		cfg.AppID = id
	}
	secret := strings.TrimSpace(body.AppSecret)
	if secret != "" && secret != "********" {
		cfg.AppSecret = secret
	}
	if strings.TrimSpace(cfg.AppID) == "" || strings.TrimSpace(cfg.AppSecret) == "" || cfg.AppSecret == "********" {
		writeErr(w, http.StatusBadRequest, errString("请先填写 App ID 和 App Secret"))
		return
	}
	client := s.Feishu
	if client == nil {
		client = notify.NewFeishu()
	}
	chats, err := client.ListChats(r.Context(), cfg)
	if err != nil {
		writeErr(w, http.StatusBadGateway, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"items": chats})
}

type errString string

func (e errString) Error() string { return string(e) }
