package httpapi

import (
	"encoding/json"
	"net/http"
	"strings"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"
	"go.uber.org/zap"

	"media-hub/internal/login"
	"media-hub/internal/models"
	"media-hub/internal/obscura"
	"media-hub/internal/platforms"
	"media-hub/internal/stats"
)

func (s *Server) handleListPlatforms(w http.ResponseWriter, _ *http.Request) {
	type item struct {
		ID   models.Platform `json:"id"`
		Name string          `json:"name"`
	}
	names := map[models.Platform]string{
		models.PlatformXHS:       "小红书",
		models.PlatformWechatMP:  "公众号",
		models.PlatformBaijiahao: "百家号",
		models.PlatformToutiao:   "头条",
		models.PlatformX:         "X",
	}
	out := make([]item, 0, len(models.AllPlatforms))
	for _, p := range models.AllPlatforms {
		out = append(out, item{ID: p, Name: names[p]})
	}
	writeJSON(w, http.StatusOK, out)
}

type createAccountReq struct {
	Platform    models.Platform `json:"platform"`
	DisplayName string          `json:"display_name"`
	ProxyURL    *string         `json:"proxy_url"`
	Timezone    string          `json:"timezone"`
}

func (s *Server) handleCreateAccount(w http.ResponseWriter, r *http.Request) {
	var req createAccountReq
	if err := decodeJSON(r, &req); err != nil {
		writeErr(w, http.StatusBadRequest, err)
		return
	}
	valid := false
	for _, p := range models.AllPlatforms {
		if p == req.Platform {
			valid = true
			break
		}
	}
	if !valid {
		http.Error(w, `{"error":"invalid platform"}`, http.StatusBadRequest)
		return
	}
	// The real name is taken from the platform once somebody logs in.
	if req.DisplayName == "" {
		req.DisplayName = login.PlaceholderName
	}
	if req.Timezone == "" {
		req.Timezone = "Asia/Shanghai"
	}

	id := uuid.New()
	seed := obscura.RandomFingerprintSeed()
	identity := id.String()
	storage := s.Obscura.StoragePath(identity)

	proxy := ""
	if req.ProxyURL != nil {
		proxy = *req.ProxyURL
	}
	if err := s.Obscura.EnsureIdentity(obscura.IdentityConfig{
		Name:            identity,
		FingerprintSeed: seed,
		ProxyURL:        proxy,
		Timezone:        req.Timezone,
		Platform:        "macos",
		Stealth:         true,
	}); err != nil {
		writeErr(w, http.StatusInternalServerError, err)
		return
	}

	acc := &models.Account{
		ID:              id,
		Platform:        req.Platform,
		DisplayName:     req.DisplayName,
		Status:          models.AccountPending,
		ObscuraIdentity: identity,
		FingerprintSeed: seed,
		StoragePath:     storage,
		ProxyURL:        req.ProxyURL,
		Timezone:        req.Timezone,
	}
	// Create with fixed UUID via raw insert override: store generates UUID — we need identity=id
	// So set obscura_identity first then insert; Store CreateAccount generates new UUID.
	// Fix: insert using our id.
	acc.ID = id
	err := s.Store.Pool.QueryRow(r.Context(), `
		INSERT INTO accounts (id, platform, display_name, status, obscura_identity, fingerprint_seed, storage_path, proxy_url, timezone)
		VALUES ($1,$2,$3,$4,$5,$6,$7,$8,$9)
		RETURNING created_at, updated_at`,
		id, acc.Platform, acc.DisplayName, acc.Status, acc.ObscuraIdentity, acc.FingerprintSeed, acc.StoragePath, acc.ProxyURL, acc.Timezone,
	).Scan(&acc.CreatedAt, &acc.UpdatedAt)
	if err != nil {
		_ = s.Obscura.RemoveIdentity(identity)
		writeErr(w, http.StatusInternalServerError, err)
		return
	}
	s.syncStudioAccounts()
	writeJSON(w, http.StatusCreated, acc)
}

func (s *Server) handleListAccounts(w http.ResponseWriter, r *http.Request) {
	platform := r.URL.Query().Get("platform")
	list, err := s.Store.ListAccounts(r.Context(), platform)
	if err != nil {
		writeErr(w, http.StatusInternalServerError, err)
		return
	}
	if list == nil {
		list = []models.Account{}
	}
	for i := range list {
		if sess := s.Obscura.Get(list[i].ObscuraIdentity); sess != nil {
			list[i].CDPEndpoint = sess.Endpoint
		}
	}
	writeJSON(w, http.StatusOK, list)
}

func (s *Server) handleGetAccount(w http.ResponseWriter, r *http.Request) {
	id, err := uuid.Parse(chi.URLParam(r, "id"))
	if err != nil {
		writeErr(w, http.StatusBadRequest, err)
		return
	}
	acc, err := s.Store.GetAccount(r.Context(), id)
	if err != nil {
		writeErr(w, http.StatusNotFound, err)
		return
	}
	if sess := s.Obscura.Get(acc.ObscuraIdentity); sess != nil {
		acc.CDPEndpoint = sess.Endpoint
	}
	writeJSON(w, http.StatusOK, acc)
}

type updateAccountReq struct {
	DisplayName *string               `json:"display_name"`
	Status      *models.AccountStatus `json:"status"`
	ProxyURL    *string               `json:"proxy_url"`
	Timezone    *string               `json:"timezone"`
}

func (s *Server) handleUpdateAccount(w http.ResponseWriter, r *http.Request) {
	id, err := uuid.Parse(chi.URLParam(r, "id"))
	if err != nil {
		writeErr(w, http.StatusBadRequest, err)
		return
	}
	acc, err := s.Store.GetAccount(r.Context(), id)
	if err != nil {
		writeErr(w, http.StatusNotFound, err)
		return
	}
	var req updateAccountReq
	if err := decodeJSON(r, &req); err != nil {
		writeErr(w, http.StatusBadRequest, err)
		return
	}
	if req.DisplayName != nil {
		acc.DisplayName = *req.DisplayName
	}
	if req.Status != nil {
		acc.Status = *req.Status
	}
	if req.ProxyURL != nil {
		acc.ProxyURL = req.ProxyURL
	}
	if req.Timezone != nil {
		acc.Timezone = *req.Timezone
	}
	if err := s.Store.UpdateAccount(r.Context(), acc); err != nil {
		writeErr(w, http.StatusInternalServerError, err)
		return
	}
	s.syncStudioAccounts()
	writeJSON(w, http.StatusOK, acc)
}

func (s *Server) handleDeleteAccount(w http.ResponseWriter, r *http.Request) {
	id, err := uuid.Parse(chi.URLParam(r, "id"))
	if err != nil {
		writeErr(w, http.StatusBadRequest, err)
		return
	}
	acc, err := s.Store.GetAccount(r.Context(), id)
	if err != nil {
		writeErr(w, http.StatusNotFound, err)
		return
	}
	if err := s.Store.DeleteAccount(r.Context(), id); err != nil {
		writeErr(w, http.StatusInternalServerError, err)
		return
	}
	if err := s.Login.Discard(id); err != nil {
		s.Log.Warn("remove login profile", zap.Error(err))
	}
	_ = s.Obscura.RemoveIdentity(acc.ObscuraIdentity)
	s.syncStudioAccounts()
	w.WriteHeader(http.StatusNoContent)
}

func (s *Server) handlePutCredentials(w http.ResponseWriter, r *http.Request) {
	id, err := uuid.Parse(chi.URLParam(r, "id"))
	if err != nil {
		writeErr(w, http.StatusBadRequest, err)
		return
	}
	var req struct {
		models.AccountCredentials
		APIProxy *string `json:"api_proxy"`
	}
	if err := decodeJSON(r, &req); err != nil {
		writeErr(w, http.StatusBadRequest, err)
		return
	}
	c := req.AccountCredentials
	c.AccountID = id
	if existing, err := s.Store.GetCredentials(r.Context(), id); err == nil && existing != nil {
		c.AppID = keepCredString(c.AppID, existing.AppID)
		c.AppSecret = keepCredSecret(c.AppSecret, existing.AppSecret)
		c.APIKey = keepCredString(c.APIKey, existing.APIKey)
		c.APISecret = keepCredSecret(c.APISecret, existing.APISecret)
		c.AccessToken = keepCredString(c.AccessToken, existing.AccessToken)
		c.RefreshToken = keepCredString(c.RefreshToken, existing.RefreshToken)
		c.Extra = existing.Extra
	}
	if req.APIProxy != nil {
		c.Extra = mergeCredExtra(c.Extra, map[string]any{"api_proxy": strings.TrimSpace(*req.APIProxy)})
	} else if len(c.Extra) == 0 {
		c.Extra = json.RawMessage(`{}`)
	}
	if err := s.Store.UpsertCredentials(r.Context(), &c); err != nil {
		writeErr(w, http.StatusInternalServerError, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]string{"ok": "true"})
}

func keepCredString(next, prev *string) *string {
	if next == nil || strings.TrimSpace(*next) == "" {
		return prev
	}
	return next
}

func keepCredSecret(next, prev *string) *string {
	if next == nil || strings.TrimSpace(*next) == "" || *next == "******" {
		return prev
	}
	return next
}

func mergeCredExtra(raw json.RawMessage, patch map[string]any) json.RawMessage {
	meta := map[string]any{}
	_ = json.Unmarshal(raw, &meta)
	for k, v := range patch {
		if s, ok := v.(string); ok && s == "" {
			delete(meta, k)
			continue
		}
		meta[k] = v
	}
	out, err := json.Marshal(meta)
	if err != nil {
		return raw
	}
	return out
}

func (s *Server) handleGetCredentials(w http.ResponseWriter, r *http.Request) {
	id, err := uuid.Parse(chi.URLParam(r, "id"))
	if err != nil {
		writeErr(w, http.StatusBadRequest, err)
		return
	}
	c, err := s.Store.GetCredentials(r.Context(), id)
	if err != nil {
		writeErr(w, http.StatusInternalServerError, err)
		return
	}
	if c == nil {
		writeJSON(w, http.StatusOK, map[string]any{})
		return
	}
	// mask secrets lightly
	if c.AppSecret != nil && *c.AppSecret != "" {
		masked := "******"
		c.AppSecret = &masked
	}
	if c.APISecret != nil && *c.APISecret != "" {
		masked := "******"
		c.APISecret = &masked
	}
	out := map[string]any{
		"account_id":    c.AccountID,
		"app_id":        c.AppID,
		"app_secret":    c.AppSecret,
		"api_key":       c.APIKey,
		"api_secret":    c.APISecret,
		"access_token":  c.AccessToken,
		"refresh_token": c.RefreshToken,
		"extra":         c.Extra,
		"updated_at":    c.UpdatedAt,
	}
	if proxy := credAPIProxy(c.Extra); proxy != "" {
		out["api_proxy"] = proxy
	}
	writeJSON(w, http.StatusOK, out)
}

func credAPIProxy(raw json.RawMessage) string {
	var extra map[string]any
	if json.Unmarshal(raw, &extra) != nil {
		return ""
	}
	s, _ := extra["api_proxy"].(string)
	return strings.TrimSpace(s)
}

func (s *Server) handleStartSession(w http.ResponseWriter, r *http.Request) {
	id, err := uuid.Parse(chi.URLParam(r, "id"))
	if err != nil {
		writeErr(w, http.StatusBadRequest, err)
		return
	}
	acc, err := s.Store.GetAccount(r.Context(), id)
	if err != nil {
		writeErr(w, http.StatusNotFound, err)
		return
	}
	sess, err := s.Obscura.Start(r.Context(), acc.ObscuraIdentity)
	if err != nil {
		writeErr(w, http.StatusInternalServerError, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"cdp_endpoint": sess.Endpoint,
		"port":         sess.Port,
		"identity":     sess.Identity,
	})
}

func (s *Server) handleStopSession(w http.ResponseWriter, r *http.Request) {
	id, err := uuid.Parse(chi.URLParam(r, "id"))
	if err != nil {
		writeErr(w, http.StatusBadRequest, err)
		return
	}
	acc, err := s.Store.GetAccount(r.Context(), id)
	if err != nil {
		writeErr(w, http.StatusNotFound, err)
		return
	}
	s.Obscura.Stop(acc.ObscuraIdentity)
	writeJSON(w, http.StatusOK, map[string]string{"ok": "true"})
}

// handleOpenLogin opens the platform's login page in a browser window. The
// login is recorded in the background; clients follow it via login/status.
func (s *Server) handleOpenLogin(w http.ResponseWriter, r *http.Request) {
	id, err := uuid.Parse(chi.URLParam(r, "id"))
	if err != nil {
		writeErr(w, http.StatusBadRequest, err)
		return
	}
	acc, err := s.Store.GetAccount(r.Context(), id)
	if err != nil {
		writeErr(w, http.StatusNotFound, err)
		return
	}
	adapter, ok := s.Registry.Get(acc.Platform)
	if !ok {
		http.Error(w, `{"error":"adapter missing"}`, http.StatusInternalServerError)
		return
	}
	info, err := adapter.OpenLogin(r.Context(), acc, "")
	if err != nil {
		writeErr(w, http.StatusInternalServerError, err)
		return
	}
	st, err := s.Login.Open(r.Context(), acc, info.LoginURL)
	if err != nil {
		writeErr(w, http.StatusInternalServerError, err)
		return
	}
	writeJSON(w, http.StatusOK, struct {
		login.Status
		Hint string `json:"hint"`
	}{st, remoteLoginHint(acc.Platform, st.View, info.Hint)})
}

// remoteLoginHint rewrites window-oriented login copy when the page is shown
// inside the web dialog instead of a separate browser window.
func remoteLoginHint(platform models.Platform, view, hint string) string {
	if view != "remote" || hint == "" {
		return hint
	}
	if platform == models.PlatformX {
		return "请在下方画面中登录 X，完成后点「我已完成登录」。也可在「配置凭证」中填写 API Key。"
	}
	return strings.ReplaceAll(hint, "在弹出的浏览器窗口中", "在下方画面中")
}

func (s *Server) handleLoginFrame(w http.ResponseWriter, r *http.Request) {
	id, err := uuid.Parse(chi.URLParam(r, "id"))
	if err != nil {
		writeErr(w, http.StatusBadRequest, err)
		return
	}
	png, err := s.Login.Frame(id)
	if err != nil {
		writeErr(w, http.StatusConflict, err)
		return
	}
	contentType := "image/png"
	if len(png) >= 3 && png[0] == 0xff && png[1] == 0xd8 && png[2] == 0xff {
		contentType = "image/jpeg"
	}
	w.Header().Set("Content-Type", contentType)
	w.Header().Set("Cache-Control", "no-store")
	w.WriteHeader(http.StatusOK)
	_, _ = w.Write(png)
}

func (s *Server) handleLoginInput(w http.ResponseWriter, r *http.Request) {
	id, err := uuid.Parse(chi.URLParam(r, "id"))
	if err != nil {
		writeErr(w, http.StatusBadRequest, err)
		return
	}
	var ev login.InputEvent
	if err := json.NewDecoder(r.Body).Decode(&ev); err != nil {
		writeErr(w, http.StatusBadRequest, err)
		return
	}
	if err := s.Login.Input(id, ev); err != nil {
		writeErr(w, http.StatusConflict, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]string{"ok": "true"})
}

func (s *Server) handleLoginStatus(w http.ResponseWriter, r *http.Request) {
	id, err := uuid.Parse(chi.URLParam(r, "id"))
	if err != nil {
		writeErr(w, http.StatusBadRequest, err)
		return
	}
	st, ok := s.Login.Status(id)
	if !ok {
		writeJSON(w, http.StatusOK, map[string]string{"state": "idle"})
		return
	}
	writeJSON(w, http.StatusOK, st)
}

// handleLoginConfirm records the login right away, for when the user has
// logged in but it was not detected automatically.
func (s *Server) handleLoginConfirm(w http.ResponseWriter, r *http.Request) {
	id, err := uuid.Parse(chi.URLParam(r, "id"))
	if err != nil {
		writeErr(w, http.StatusBadRequest, err)
		return
	}
	if !s.Login.Confirm(id) {
		http.Error(w, `{"error":"没有正在等待登录的窗口"}`, http.StatusConflict)
		return
	}
	writeJSON(w, http.StatusAccepted, map[string]string{"ok": "true"})
}

func (s *Server) handleLoginCancel(w http.ResponseWriter, r *http.Request) {
	id, err := uuid.Parse(chi.URLParam(r, "id"))
	if err != nil {
		writeErr(w, http.StatusBadRequest, err)
		return
	}
	s.Login.Cancel(id)
	writeJSON(w, http.StatusOK, map[string]string{"ok": "true"})
}

func (s *Server) handleLoginCheck(w http.ResponseWriter, r *http.Request) {
	id, err := uuid.Parse(chi.URLParam(r, "id"))
	if err != nil {
		writeErr(w, http.StatusBadRequest, err)
		return
	}
	acc, err := s.Store.GetAccount(r.Context(), id)
	if err != nil {
		writeErr(w, http.StatusNotFound, err)
		return
	}
	adapter, ok := s.Registry.Get(acc.Platform)
	if !ok {
		http.Error(w, `{"error":"adapter missing"}`, http.StatusInternalServerError)
		return
	}
	creds, _ := s.Store.GetCredentials(r.Context(), id)
	cdp := ""
	if sess := s.Obscura.Get(acc.ObscuraIdentity); sess != nil {
		cdp = sess.Endpoint
		s.Obscura.Touch(acc.ObscuraIdentity)
	}
	prevStatus := acc.Status
	okLogin, err := adapter.LoginCheck(r.Context(), acc, creds, cdp)
	if err != nil {
		writeErr(w, http.StatusBadRequest, err)
		return
	}
	if okLogin {
		now := time.Now()
		acc.Status = models.AccountLoginOK
		acc.LastLoginAt = &now
	} else {
		acc.Status = models.AccountExpired
	}
	_ = s.Store.UpdateAccount(r.Context(), acc)
	s.syncStudioAccounts()
	if !okLogin && prevStatus != models.AccountExpired && s.Notifier != nil {
		s.Notifier.LoginExpired(r.Context(), acc)
	}
	writeJSON(w, http.StatusOK, map[string]any{"ok": okLogin, "status": acc.Status})
}

func (s *Server) statsRefresher() *stats.Refresher {
	return &stats.Refresher{Store: s.Store, Registry: s.Registry, Obscura: s.Obscura}
}

func (s *Server) handleRefreshAccountStats(w http.ResponseWriter, r *http.Request) {
	id, err := uuid.Parse(chi.URLParam(r, "id"))
	if err != nil {
		writeErr(w, http.StatusBadRequest, err)
		return
	}
	res, err := s.statsRefresher().RefreshAccount(r.Context(), id)
	if err != nil {
		writeErr(w, http.StatusBadRequest, err)
		return
	}
	writeJSON(w, http.StatusOK, res)
}

func (s *Server) handleRefreshAllAccountStats(w http.ResponseWriter, r *http.Request) {
	list, err := s.Store.ListAccounts(r.Context(), "")
	if err != nil {
		writeErr(w, http.StatusInternalServerError, err)
		return
	}
	ref := s.statsRefresher()
	type item struct {
		AccountID   uuid.UUID `json:"account_id"`
		DisplayName string    `json:"display_name"`
		Platform    string    `json:"platform"`
		OK          bool      `json:"ok"`
		Error       string    `json:"error,omitempty"`
		Followers   int64     `json:"followers,omitempty"`
		Following   int64     `json:"following,omitempty"`
		Posts       int64     `json:"posts,omitempty"`
	}
	out := make([]item, 0, len(list))
	okCount := 0
	for i := range list {
		acc := &list[i]
		row := item{AccountID: acc.ID, DisplayName: acc.DisplayName, Platform: string(acc.Platform)}
		res, err := ref.RefreshAccount(r.Context(), acc.ID)
		if err != nil {
			row.Error = err.Error()
		} else {
			row.OK = true
			row.Followers = res.Followers
			row.Following = res.Following
			row.Posts = res.Posts
			okCount++
		}
		out = append(out, row)
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"total":   len(out),
		"success": okCount,
		"results": out,
	})
}

// ensure Registry type used
var _ = platforms.LoginInfo{}
