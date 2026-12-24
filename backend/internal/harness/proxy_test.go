package harness

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestRewriteCookiePath(t *testing.T) {
	got := rewriteCookiePath("dsh_session=abc; Path=/; HttpOnly")
	if got != "dsh_session=abc; Path=/dsh/; HttpOnly" {
		t.Fatalf("got %q", got)
	}
	got = rewriteCookiePath("dsh_session=abc; HttpOnly")
	if got != "dsh_session=abc; HttpOnly; Path=/dsh/" {
		t.Fatalf("got %q", got)
	}
}

type stubTokens struct {
	token     string
	consumed  bool
	refreshes int
}

func (s *stubTokens) LaunchToken() (string, bool) { return s.token, s.consumed }
func (s *stubTokens) MarkTokenConsumed()          { s.consumed = true }
func (s *stubTokens) EnsureFreshToken() error {
	s.refreshes++
	s.token = "fresh-token"
	s.consumed = false
	return nil
}

func TestProxyReusesLaunchTokenWithoutRestart(t *testing.T) {
	var sawToken string
	upstream := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		sawToken = r.URL.Query().Get("token")
		http.SetCookie(w, &http.Cookie{Name: "dsh-auth-test", Value: "ok", Path: "/"})
		w.WriteHeader(http.StatusOK)
	}))
	defer upstream.Close()

	tokens := &stubTokens{token: "launch-token", consumed: true}
	proxy := NewProxy(upstream.URL, tokens)
	req := httptest.NewRequest(http.MethodGet, "/dsh/", nil)
	rec := httptest.NewRecorder()
	proxy.ServeHTTP(rec, req)
	if tokens.refreshes != 0 {
		t.Fatalf("refreshes = %d", tokens.refreshes)
	}
	if sawToken != "launch-token" {
		t.Fatalf("token = %q", sawToken)
	}
	if rec.Code != http.StatusOK {
		t.Fatalf("status %d", rec.Code)
	}
}

func TestProxyExpiresStaleStudioCookie(t *testing.T) {
	upstream := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		http.Error(w, "unauthorized", http.StatusUnauthorized)
	}))
	defer upstream.Close()

	proxy := NewProxy(upstream.URL, nil)
	req := httptest.NewRequest(http.MethodGet, "/dsh/", nil)
	req.AddCookie(&http.Cookie{Name: "dsh-auth-test", Value: "stale"})
	rec := httptest.NewRecorder()
	proxy.ServeHTTP(rec, req)
	if rec.Code != http.StatusFound {
		t.Fatalf("status %d", rec.Code)
	}
	if rec.Header().Get("Location") != "/dsh/" {
		t.Fatalf("location %q", rec.Header().Get("Location"))
	}
	got := rec.Header().Get("Set-Cookie")
	if got == "" || !strings.Contains(got, "dsh-auth-test=") || !strings.Contains(got, "Max-Age=0") || !strings.Contains(got, "Path=/dsh/") {
		t.Fatalf("cookie %q", got)
	}
}
