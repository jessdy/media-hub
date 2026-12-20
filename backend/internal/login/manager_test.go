package login

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"sync"
	"testing"
	"time"

	"github.com/google/uuid"

	"media-hub/internal/models"
)

const fakePlatform models.Platform = "fake"

// fakeSite is a stand-in platform: /login logs the visitor in by itself
// after a moment (as a user would), /home shows the account via /api/me.
type fakeSite struct {
	*httptest.Server
	mu        sync.Mutex
	session   string // the only valid session id
	autoLogin bool
}

func newFakeSite(t *testing.T) *fakeSite {
	site := &fakeSite{session: "s1", autoLogin: true}
	valid := func(r *http.Request) bool {
		c, err := r.Cookie("sid")
		site.mu.Lock()
		defer site.mu.Unlock()
		return err == nil && c.Value == site.session
	}
	mux := http.NewServeMux()
	mux.HandleFunc("/login", func(w http.ResponseWriter, r *http.Request) {
		if valid(r) {
			http.Redirect(w, r, "/home", http.StatusFound)
			return
		}
		site.mu.Lock()
		auto := site.autoLogin
		site.mu.Unlock()
		script := ""
		if auto {
			script = `<script>setTimeout(async () => { await fetch('/do-login'); location = '/home' }, 1500)</script>`
		}
		fmt.Fprintf(w, `<html><body>login%s</body></html>`, script)
	})
	mux.HandleFunc("/do-login", func(w http.ResponseWriter, r *http.Request) {
		site.mu.Lock()
		sid := site.session
		site.mu.Unlock()
		http.SetCookie(w, &http.Cookie{Name: "sid", Value: sid, Path: "/", MaxAge: 3600, HttpOnly: true})
	})
	mux.HandleFunc("/home", func(w http.ResponseWriter, r *http.Request) {
		if !valid(r) {
			http.Redirect(w, r, "/login", http.StatusFound)
			return
		}
		fmt.Fprint(w, `<html><body>home<script>fetch('/api/me')</script></body></html>`)
	})
	mux.HandleFunc("/api/me", func(w http.ResponseWriter, r *http.Request) {
		if !valid(r) {
			http.Error(w, `{"code":401}`, http.StatusUnauthorized)
			return
		}
		fmt.Fprint(w, `{"data":{"nick":"测试账号","uid":7412345678901234567}}`)
	})
	site.Server = httptest.NewServer(mux)
	t.Cleanup(site.Close)
	return site
}

func fakeSpec() Spec {
	return Spec{
		Label:        "测试平台",
		Hosts:        []string{"127.0.0.1"},
		AuthCookies:  []CookieRef{{"127.0.0.1", "sid"}},
		LoggedInURLs: []string{"/home"},
		Rules: []Rule{{
			Match: "/api/me",
			Probe: "/api/me",
			Name:  []string{"data.nick"},
			ID:    []string{"data.uid"},
		}},
	}
}

type memStore struct {
	mu       sync.Mutex
	accounts map[uuid.UUID]models.Account
}

func (m *memStore) GetAccount(_ context.Context, id uuid.UUID) (*models.Account, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	a, ok := m.accounts[id]
	if !ok {
		return nil, errors.New("not found")
	}
	return &a, nil
}

func (m *memStore) UpdateAccount(_ context.Context, a *models.Account) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.accounts[a.ID] = *a
	return nil
}

func (m *memStore) FindAccountByPlatformUID(_ context.Context, platform models.Platform, uid string, exclude uuid.UUID) (*models.Account, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	for id, a := range m.accounts {
		var meta struct {
			UID string `json:"platform_uid"`
		}
		_ = json.Unmarshal(a.Meta, &meta)
		if id != exclude && a.Platform == platform && meta.UID == uid {
			return &a, nil
		}
	}
	return nil, nil
}

type stopRecorder struct {
	mu      sync.Mutex
	stopped []string
}

func (s *stopRecorder) Stop(identity string) {
	s.mu.Lock()
	s.stopped = append(s.stopped, identity)
	s.mu.Unlock()
}

type fixture struct {
	mgr   *Manager
	store *memStore
	stops *stopRecorder
	acc   *models.Account
}

func newFixture(t *testing.T) *fixture {
	t.Helper()
	if testing.Short() {
		t.Skip("needs a browser")
	}
	if _, err := findBrowser(""); err != nil {
		t.Skip("no Chromium-family browser installed")
	}
	dir := t.TempDir()
	acc := &models.Account{
		ID:              uuid.New(),
		Platform:        fakePlatform,
		DisplayName:     PlaceholderName,
		Status:          models.AccountPending,
		ObscuraIdentity: "identity-1",
		StoragePath:     filepath.Join(dir, "storage"),
		Meta:            json.RawMessage(`{"keep":"me"}`),
	}
	f := &fixture{
		store: &memStore{accounts: map[uuid.UUID]models.Account{acc.ID: *acc}},
		stops: &stopRecorder{},
		acc:   acc,
	}
	f.mgr = NewManager(Config{
		Store:       f.store,
		Obscura:     f.stops,
		ProfilesDir: filepath.Join(dir, "profiles"),
		Specs:       map[models.Platform]Spec{fakePlatform: fakeSpec()},
		ExtraArgs:   []string{"--headless=new"},
		Timeout:     time.Minute,
	})
	t.Cleanup(f.mgr.CloseAll)
	return f
}

func (f *fixture) waitDone(t *testing.T) Status {
	t.Helper()
	deadline := time.Now().Add(45 * time.Second)
	for time.Now().Before(deadline) {
		if st, ok := f.mgr.Status(f.acc.ID); ok && !st.Active() {
			return st
		}
		time.Sleep(200 * time.Millisecond)
	}
	st, _ := f.mgr.Status(f.acc.ID)
	t.Fatalf("login did not finish, last status %+v", st)
	return st
}

func (f *fixture) jar(t *testing.T) []obscuraCookie {
	t.Helper()
	data, err := os.ReadFile(filepath.Join(f.acc.StoragePath, "cookies.json"))
	if err != nil {
		t.Fatal(err)
	}
	var jar []obscuraCookie
	if err := json.Unmarshal(data, &jar); err != nil {
		t.Fatal(err)
	}
	return jar
}

func TestLoginRecordsSessionAndIdentity(t *testing.T) {
	f := newFixture(t)
	site := newFakeSite(t)

	st, err := f.mgr.Open(context.Background(), f.acc, site.URL+"/login")
	if err != nil {
		t.Fatal(err)
	}
	if st.State != StateWaiting {
		t.Fatalf("state after open = %s", st.State)
	}

	st = f.waitDone(t)
	if st.State != StateSuccess || st.Name != "测试账号" || st.PlatformUID != "7412345678901234567" || !st.NameResolved {
		t.Fatalf("status = %+v", st)
	}

	saved, _ := f.store.GetAccount(context.Background(), f.acc.ID)
	if saved.DisplayName != "测试账号" || saved.Status != models.AccountLoginOK || saved.LastLoginAt == nil {
		t.Errorf("account = %+v", saved)
	}
	var meta map[string]string
	_ = json.Unmarshal(saved.Meta, &meta)
	if meta["platform_uid"] != "7412345678901234567" || meta["keep"] != "me" {
		t.Errorf("meta = %v", meta)
	}

	var sid *obscuraCookie
	for _, c := range f.jar(t) {
		if c.Name == "sid" {
			sid = &c
		}
	}
	if sid == nil || sid.Value != "s1" || sid.Domain != "127.0.0.1" || !sid.HostOnly || !sid.HTTPOnly || sid.Expires == nil {
		t.Errorf("sid cookie in jar = %+v", sid)
	}
	if len(f.stops.stopped) != 1 || f.stops.stopped[0] != "identity-1" {
		t.Errorf("obscura stops = %v", f.stops.stopped)
	}

	// Logging in again with a profile whose session is still valid needs no
	// new cookie: the platform showing the account is proof enough.
	if _, err := f.mgr.Open(context.Background(), f.acc, site.URL+"/login"); err != nil {
		t.Fatal(err)
	}
	if st := f.waitDone(t); st.State != StateSuccess || st.Name != "测试账号" {
		t.Fatalf("re-login status = %+v", st)
	}
}

func TestStaleSessionCookieIsNotALogin(t *testing.T) {
	f := newFixture(t)
	site := newFakeSite(t)

	if _, err := f.mgr.Open(context.Background(), f.acc, site.URL+"/login"); err != nil {
		t.Fatal(err)
	}
	if st := f.waitDone(t); st.State != StateSuccess {
		t.Fatalf("first login = %+v", st)
	}

	// The platform invalidates the session and nobody logs in again.
	site.mu.Lock()
	site.session, site.autoLogin = "s2", false
	site.mu.Unlock()

	if _, err := f.mgr.Open(context.Background(), f.acc, site.URL+"/login"); err != nil {
		t.Fatal(err)
	}
	time.Sleep(6 * time.Second)
	if st, _ := f.mgr.Status(f.acc.ID); st.State != StateWaiting {
		t.Fatalf("leftover cookie was taken for a login: %+v", st)
	}

	f.mgr.Cancel(f.acc.ID)
	if st, _ := f.mgr.Status(f.acc.ID); st.State != StateCancelled {
		t.Fatalf("after cancel = %+v", st)
	}
}

func TestConfirmRecordsLoginThatWasNotDetected(t *testing.T) {
	f := newFixture(t)
	site := newFakeSite(t)
	site.autoLogin = false

	if _, err := f.mgr.Open(context.Background(), f.acc, site.URL+"/login"); err != nil {
		t.Fatal(err)
	}
	time.Sleep(2 * time.Second)
	if !f.mgr.Confirm(f.acc.ID) {
		t.Fatal("confirm found no waiting window")
	}
	st := f.waitDone(t)
	if st.State != StateSuccess || st.NameResolved || st.Name != "测试平台账号" {
		t.Fatalf("status = %+v", st)
	}
	if f.mgr.Confirm(f.acc.ID) {
		t.Error("confirm accepted after the login finished")
	}
}

func TestDiscardRemovesProfile(t *testing.T) {
	f := newFixture(t)
	site := newFakeSite(t)
	site.autoLogin = false

	if _, err := f.mgr.Open(context.Background(), f.acc, site.URL+"/login"); err != nil {
		t.Fatal(err)
	}
	if err := f.mgr.Discard(f.acc.ID); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(f.mgr.profileDir(f.acc.ID)); !os.IsNotExist(err) {
		t.Errorf("profile dir still exists: %v", err)
	}
	if _, ok := f.mgr.Status(f.acc.ID); ok {
		t.Error("session still tracked after discard")
	}
}
