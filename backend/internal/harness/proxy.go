package harness

import (
	"io"
	"net/http"
	"net/http/httputil"
	"net/url"
	"strings"
)

type TokenSource interface {
	LaunchToken() (token string, consumed bool)
	MarkTokenConsumed()
	EnsureFreshToken() error
}

func NewProxy(target string, tokens TokenSource) http.Handler {
	upstream, err := url.Parse(target)
	if err != nil {
		return http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
			http.Error(w, "工作室上游地址无效", http.StatusBadGateway)
		})
	}
	proxy := httputil.NewSingleHostReverseProxy(upstream)
	original := proxy.Director
	proxy.Director = func(req *http.Request) {
		host := req.Host
		original(req)
		req.Host = host
		req.URL.Host = upstream.Host
		req.URL.Scheme = upstream.Scheme
		path := req.URL.Path
		if path == "/dsh" {
			path = "/"
		} else {
			path = strings.TrimPrefix(path, "/dsh")
			if path == "" {
				path = "/"
			}
		}
		req.URL.Path = path
	}
	proxy.ModifyResponse = func(resp *http.Response) error {
		if resp.StatusCode == http.StatusUnauthorized && resp.Request != nil && hasDSHAuthCookie(resp.Request) && isUpstreamStudioDocument(resp.Request) {
			resp.StatusCode = http.StatusFound
			resp.Status = "302 Found"
			resp.Header.Set("Location", "/dsh/")
			resp.Body = io.NopCloser(strings.NewReader(""))
			resp.ContentLength = 0
			resp.Header.Del("Content-Length")
			for _, cookie := range resp.Request.Cookies() {
				if strings.HasPrefix(cookie.Name, "dsh-auth-") {
					resp.Header.Add("Set-Cookie", cookie.Name+"=; Path=/dsh/; Max-Age=0; HttpOnly; SameSite=Strict")
				}
			}
			return nil
		}
		cookies := resp.Header.Values("Set-Cookie")
		if len(cookies) == 0 {
			return nil
		}
		resp.Header.Del("Set-Cookie")
		consumed := false
		for _, cookie := range cookies {
			if strings.Contains(cookie, "dsh-auth-") {
				consumed = true
			}
			resp.Header.Add("Set-Cookie", rewriteCookiePath(cookie))
		}
		if consumed && tokens != nil {
			tokens.MarkTokenConsumed()
		}
		return nil
	}
	proxy.FlushInterval = -1
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/dsh" {
			http.Redirect(w, r, "/dsh/", http.StatusTemporaryRedirect)
			return
		}
		if tokens != nil && isStudioDocument(r) && !hasDSHAuthCookie(r) {
			token, _ := tokens.LaunchToken()
			// The DSH launch token stays valid until the process restarts.
			// Reattach it for a cookieless document request. Restarting here
			// would SIGTERM in-flight tool calls.
			if token == "" {
				if err := tokens.EnsureFreshToken(); err != nil {
					http.Error(w, "工作室登录凭证刷新失败", http.StatusBadGateway)
					return
				}
				token, _ = tokens.LaunchToken()
			}
			if token != "" && r.URL.Query().Get("token") == "" {
				q := r.URL.Query()
				q.Set("token", token)
				r.URL.RawQuery = q.Encode()
			}
		}
		proxy.ServeHTTP(w, r)
	})
}

func isStudioDocument(r *http.Request) bool {
	if r.Method != http.MethodGet {
		return false
	}
	path := r.URL.Path
	return path == "/dsh" || path == "/dsh/" || path == "/dsh/index.html"
}

func isUpstreamStudioDocument(r *http.Request) bool {
	if r.Method != http.MethodGet {
		return false
	}
	path := r.URL.Path
	return path == "/" || path == "/index.html"
}

func hasDSHAuthCookie(r *http.Request) bool {
	for _, cookie := range r.Cookies() {
		if strings.HasPrefix(cookie.Name, "dsh-auth-") {
			return true
		}
	}
	return false
}

func rewriteCookiePath(cookie string) string {
	parts := strings.Split(cookie, ";")
	found := false
	for i, part := range parts {
		trimmed := strings.TrimSpace(part)
		if strings.HasPrefix(strings.ToLower(trimmed), "path=") {
			parts[i] = " Path=/dsh/"
			found = true
		}
	}
	if !found {
		parts = append(parts, " Path=/dsh/")
	}
	return strings.Join(parts, ";")
}
