package login

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"time"
)

// agentBrowser drives one headed agent-browser session. On a Linux host with
// no display, agent-browser starts its own Xvfb and streams the page.
type agentBrowser struct {
	bin     string
	session string
	profile string
	proxy   string
}

func findAgentBrowser() (string, error) {
	if p, err := exec.LookPath("agent-browser"); err == nil {
		return p, nil
	}
	for _, dir := range []string{
		"/root/.nvm/versions/node/v24.24.0/bin",
		"/usr/local/bin",
		"/usr/bin",
	} {
		p := filepath.Join(dir, "agent-browser")
		if _, err := os.Stat(p); err == nil {
			return p, nil
		}
	}
	return "", fmt.Errorf("未找到 agent-browser")
}

func useAgentBrowserLogin() bool {
	if runtime.GOOS != "linux" || !needsVirtualDisplay(nil) {
		return false
	}
	_, err := findAgentBrowser()
	return err == nil
}

func startAgentBrowser(ctx context.Context, session, profile, proxy, startURL string) (*agentBrowser, error) {
	bin, err := findAgentBrowser()
	if err != nil {
		return nil, err
	}
	if err := os.MkdirAll(profile, 0o700); err != nil {
		return nil, err
	}
	a := &agentBrowser{bin: bin, session: session, profile: profile, proxy: strings.TrimSpace(proxy)}
	args := []string{"--profile", profile, "--headed", "--idle-timeout", "30m"}
	if a.proxy != "" {
		args = append(args, "--proxy", a.proxy)
	}
	args = append(args, "open", startURL)
	if _, err := a.run(ctx, args...); err != nil {
		_ = a.close()
		return nil, err
	}
	// A taller viewport keeps the login form on screen in the remote viewer.
	_, _ = a.run(ctx, "set", "viewport", "1280", "800")
	return a, nil
}

func (a *agentBrowser) run(ctx context.Context, args ...string) ([]byte, error) {
	if a == nil {
		return nil, fmt.Errorf("登录浏览器未启动")
	}
	all := append([]string{"--session", a.session}, args...)
	if len(args) > 0 && args[len(args)-1] == "--json" {
		all = append([]string{"--session", a.session, "--json"}, args[:len(args)-1]...)
	}
	cmd := exec.CommandContext(ctx, a.bin, all...)
	cmd.Env = os.Environ()
	var stdout, stderr bytes.Buffer
	cmd.Stdout = &stdout
	cmd.Stderr = &stderr
	if err := cmd.Run(); err != nil {
		msg := strings.TrimSpace(stderr.String())
		if msg == "" {
			msg = strings.TrimSpace(stdout.String())
		}
		if msg == "" {
			msg = err.Error()
		}
		return nil, fmt.Errorf("agent-browser %s: %s", args[0], msg)
	}
	return stdout.Bytes(), nil
}

func (a *agentBrowser) json(ctx context.Context, args ...string) (json.RawMessage, error) {
	out, err := a.run(ctx, append(args, "--json")...)
	if err != nil {
		return nil, err
	}
	var resp struct {
		Success bool            `json:"success"`
		Data    json.RawMessage `json:"data"`
		Error   string          `json:"error"`
	}
	if err := json.Unmarshal(out, &resp); err != nil {
		return nil, fmt.Errorf("agent-browser 返回无法解析")
	}
	if !resp.Success {
		if resp.Error == "" {
			resp.Error = "命令失败"
		}
		return nil, fmt.Errorf("%s", resp.Error)
	}
	return resp.Data, nil
}

func (a *agentBrowser) screenshot(ctx context.Context) ([]byte, error) {
	dir, err := os.MkdirTemp("", "media-hub-login-")
	if err != nil {
		return nil, err
	}
	defer os.RemoveAll(dir)
	path := filepath.Join(dir, "frame.png")
	if _, err := a.run(ctx, "screenshot", path); err != nil {
		return nil, err
	}
	return os.ReadFile(path)
}

func (a *agentBrowser) url(ctx context.Context) (string, error) {
	data, err := a.json(ctx, "get", "url")
	if err != nil {
		return "", err
	}
	var payload struct {
		URL string `json:"url"`
	}
	if err := json.Unmarshal(data, &payload); err != nil {
		return "", err
	}
	return payload.URL, nil
}

func (a *agentBrowser) eval(ctx context.Context, expr string, out any) error {
	data, err := a.json(ctx, "eval", expr)
	if err != nil {
		return err
	}
	var payload struct {
		Result json.RawMessage `json:"result"`
	}
	if err := json.Unmarshal(data, &payload); err != nil {
		return err
	}
	if len(payload.Result) == 0 || string(payload.Result) == "null" {
		return fmt.Errorf("页面没有返回结果")
	}
	if out == nil {
		return nil
	}
	return json.Unmarshal(payload.Result, out)
}

func (a *agentBrowser) cookies(ctx context.Context) ([]chromeCookie, error) {
	data, err := a.json(ctx, "cookies")
	if err != nil {
		return nil, err
	}
	var payload struct {
		Cookies []chromeCookie `json:"cookies"`
	}
	if err := json.Unmarshal(data, &payload); err != nil {
		return nil, err
	}
	return payload.Cookies, nil
}

func (a *agentBrowser) open(ctx context.Context, rawURL string) error {
	_, err := a.run(ctx, "open", rawURL)
	return err
}

func (a *agentBrowser) input(ctx context.Context, ev InputEvent) error {
	x := fmt.Sprintf("%d", int(ev.X+0.5))
	y := fmt.Sprintf("%d", int(ev.Y+0.5))
	switch ev.Type {
	case "move":
		_, err := a.run(ctx, "mouse", "move", x, y)
		return err
	case "down", "up", "click":
		if _, err := a.run(ctx, "mouse", "move", x, y); err != nil {
			return err
		}
		button := "left"
		switch ev.Button {
		case "middle", "right":
			button = ev.Button
		}
		switch ev.Type {
		case "down":
			_, err := a.run(ctx, "mouse", "down", button)
			return err
		case "up":
			_, err := a.run(ctx, "mouse", "up", button)
			return err
		default:
			if _, err := a.run(ctx, "mouse", "down", button); err != nil {
				return err
			}
			_, err := a.run(ctx, "mouse", "up", button)
			return err
		}
	case "wheel":
		if _, err := a.run(ctx, "mouse", "move", x, y); err != nil {
			return err
		}
		_, err := a.run(ctx, "mouse", "wheel", fmt.Sprintf("%d", int(ev.DeltaY)))
		return err
	case "key":
		key := agentBrowserKey(ev.Key)
		if key == "" {
			return nil
		}
		_, err := a.run(ctx, "press", key)
		return err
	case "text":
		if ev.Text == "" {
			return nil
		}
		_, err := a.run(ctx, "keyboard", "type", ev.Text)
		return err
	default:
		return fmt.Errorf("不支持的登录操作")
	}
}

func (a *agentBrowser) close() error {
	if a == nil {
		return nil
	}
	ctx, cancel := context.WithTimeout(context.Background(), 8*time.Second)
	defer cancel()
	_, err := a.run(ctx, "close")
	return err
}

func agentBrowserKey(key string) string {
	switch key {
	case " ":
		return "Space"
	case "Enter", "Backspace", "Escape", "Tab", "Delete", "Home", "End",
		"ArrowLeft", "ArrowRight", "ArrowUp", "ArrowDown":
		return key
	default:
		if len([]rune(key)) == 1 {
			return key
		}
		return ""
	}
}
