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
