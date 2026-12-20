package login

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"net"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"time"

	"media-hub/internal/cdp"
)

// ErrNoBrowser means no Chromium-family browser could be found for the login window.
var ErrNoBrowser = errors.New("未找到可用于登录的浏览器，请安装 Chrome/Edge，或在 .env 中设置 LOGIN_BROWSER_PATH")

// findBrowser returns the Chromium-family browser used for the login window.
func findBrowser(override string) (string, error) {
	if override != "" {
		if _, err := os.Stat(override); err != nil {
			return "", fmt.Errorf("LOGIN_BROWSER_PATH 无效: %w", err)
		}
		return override, nil
	}
	var candidates []string
	switch runtime.GOOS {
	case "darwin":
		home, _ := os.UserHomeDir()
		for _, root := range []string{"/Applications", filepath.Join(home, "Applications")} {
			candidates = append(candidates,
				filepath.Join(root, "Google Chrome.app/Contents/MacOS/Google Chrome"),
				filepath.Join(root, "Microsoft Edge.app/Contents/MacOS/Microsoft Edge"),
				filepath.Join(root, "Chromium.app/Contents/MacOS/Chromium"),
				filepath.Join(root, "Brave Browser.app/Contents/MacOS/Brave Browser"),
			)
		}
	case "windows":
		for _, root := range []string{os.Getenv("ProgramFiles"), os.Getenv("ProgramFiles(x86)"), os.Getenv("LocalAppData")} {
			if root == "" {
				continue
			}
			candidates = append(candidates,
				filepath.Join(root, `Google\Chrome\Application\chrome.exe`),
				filepath.Join(root, `Microsoft\Edge\Application\msedge.exe`),
			)
		}
	default:
		for _, name := range []string{"google-chrome", "google-chrome-stable", "chromium", "chromium-browser", "microsoft-edge"} {
			if p, err := exec.LookPath(name); err == nil {
				return p, nil
			}
		}
	}
	for _, c := range candidates {
		if _, err := os.Stat(c); err == nil {
			return c, nil
		}
	}
	return "", ErrNoBrowser
}

type browserProc struct {
	cmd      *exec.Cmd
	exited   chan struct{}
	endpoint string // DevTools HTTP endpoint; empty when CDP is off
	display  *virtualDisplay
	stderr   *bytes.Buffer
}

func (b *browserProc) remote() bool {
	return b != nil && b.display != nil
}

func (b *browserProc) displayName() string {
	if b == nil || b.display == nil {
		return ""
	}
	return b.display.name
}

func (b *browserProc) kill() {
	if b.cmd != nil && b.cmd.Process != nil {
		_ = b.cmd.Process.Kill()
	}
}

func (b *browserProc) releaseDisplay() {
	if b == nil || b.display == nil {
		return
	}
	b.display.close()
	b.display = nil
}

func (b *browserProc) exitDetail() string {
	if b == nil || b.stderr == nil {
		return ""
	}
	lines := strings.Split(strings.TrimSpace(b.stderr.String()), "\n")
	for i := len(lines) - 1; i >= 0; i-- {
		line := strings.TrimSpace(lines[i])
		if line != "" {
			return line
		}
	}
	return ""
}

func (b *browserProc) waitExit(timeout time.Duration) {
	select {
	case <-b.exited:
	case <-time.After(timeout):
		b.kill()
		<-b.exited
	}
}

func freePort() (int, error) {
	l, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		return 0, err
	}
	defer l.Close()
	return l.Addr().(*net.TCPAddr).Port, nil
}

type launchOpts struct {
	CDP       bool
	Proxy     string
	ExtraArgs []string
}

// launchBrowser opens startURL in a window backed by its own profile directory.
// When opts.CDP is true it also waits until the browser accepts DevTools connections.
func launchBrowser(ctx context.Context, bin, profileDir, startURL string, opts launchOpts) (*browserProc, error) {
	if err := os.MkdirAll(profileDir, 0o700); err != nil {
		return nil, err
	}
	ensureLoginChromePolicy()
	args := []string{
		"--user-data-dir=" + profileDir,
		"--no-first-run",
		"--no-default-browser-check",
		"--hide-crash-restore-bubble",
		// Stops Chrome from advertising itself as automation-controlled.
		"--disable-blink-features=AutomationControlled",
		"--disable-component-update",
		"--check-for-update-interval=31536000",
	}
	if needsVirtualDisplay(opts.ExtraArgs) {
		args = append(args, fmt.Sprintf("--window-size=%d,%d", virtualWidth, virtualHeight))
	} else {
		args = append(args, "--window-size=1180,860")
	}
	var port int
	if opts.CDP {
		// A fixed port, not 0: Chrome sets navigator.webdriver when asked to
		// pick the port itself, which platforms treat as automation.
		var err error
		port, err = freePort()
		if err != nil {
			return nil, err
		}
		args = append(args, fmt.Sprintf("--remote-debugging-port=%d", port))
	}
	if p := proxyServer(opts.Proxy); p != "" {
		args = append(args, "--proxy-server="+p)
	}
	args = append(args, opts.ExtraArgs...)
	if runtime.GOOS == "linux" {
		// The login window is a throwaway profile on the server. Keep Chrome's
		// update and translate bubbles from covering the platform login form.
		args = append(args,
			"--lang=zh-CN",
			"--accept-lang=zh-CN,zh",
			"--disable-translate",
			"--disable-features=Translate,TranslateUI",
			"--simulate-outdated-no-au=Tue, 31 Dec 2099 23:59:59 GMT",
		)
	}
	if runtime.GOOS == "linux" && os.Geteuid() == 0 {
		// Root cannot use the Chrome sandbox. --test-type hides the warning bar
		// that would otherwise cover the login page on the virtual screen.
		args = append(args, "--no-sandbox", "--disable-dev-shm-usage", "--test-type")
	}

	var display *virtualDisplay
	if needsVirtualDisplay(opts.ExtraArgs) {
		var err error
		display, err = startVirtualDisplay()
		if err != nil {
			return nil, err
		}
		args = append(args, "--start-maximized", "--window-position=0,0")
	}
	args = append(args, "--new-window", startURL)

	cmd := exec.Command(bin, args...)
	if display != nil {
		cmd.Env = append(os.Environ(), "DISPLAY="+display.name)
	}
	stderr := &bytes.Buffer{}
	cmd.Stderr = stderr
	if err := cmd.Start(); err != nil {
		display.close()
		return nil, fmt.Errorf("启动登录浏览器失败: %w", err)
	}
	b := &browserProc{
		cmd:     cmd,
		exited:  make(chan struct{}),
		display: display,
		stderr:  stderr,
	}
	if opts.CDP {
		b.endpoint = fmt.Sprintf("http://127.0.0.1:%d", port)
	}
	go func() {
		_ = cmd.Wait()
		close(b.exited)
	}()

	fail := func(msg string) error {
		if detail := b.exitDetail(); detail != "" {
			msg += "：" + detail
		}
		b.releaseDisplay()
		return errors.New(msg)
	}

	if !opts.CDP {
		// Give the window a moment to appear before we return to the UI.
		select {
		case <-b.exited:
			return nil, fail("登录浏览器已退出：该账号可能还有未关闭的登录窗口，请关闭后重试")
		case <-ctx.Done():
			b.kill()
			b.releaseDisplay()
			return nil, ctx.Err()
		case <-time.After(800 * time.Millisecond):
		}
		if display != nil {
			fillLoginWindow(display.name)
			time.Sleep(400 * time.Millisecond)
			fillLoginWindow(display.name)
		}
		return b, nil
	}

	deadline := time.After(20 * time.Second)
	for {
		if _, err := cdp.BrowserURL(ctx, b.endpoint); err == nil {
			if display != nil {
				fillLoginWindow(display.name)
				time.Sleep(400 * time.Millisecond)
				fillLoginWindow(display.name)
			}
			return b, nil
		}
		select {
		case <-b.exited:
			return nil, fail("登录浏览器已退出：该账号可能还有未关闭的登录窗口，请关闭后重试")
		case <-deadline:
			b.kill()
			b.releaseDisplay()
			return nil, errors.New("登录浏览器启动超时")
		case <-ctx.Done():
			b.kill()
			b.releaseDisplay()
			return nil, ctx.Err()
		case <-time.After(150 * time.Millisecond):
		}
	}
}

// harvestCookies briefly opens the profile over CDP (about:blank only) and
// reads the cookie jar. Call it after the natural login window has exited so
// the profile is not locked.
func harvestCookies(ctx context.Context, bin, profileDir string, extraArgs []string) ([]chromeCookie, error) {
	proc, err := launchBrowser(ctx, bin, profileDir, "about:blank", launchOpts{
		CDP:       true,
		ExtraArgs: extraArgs,
	})
	if err != nil {
		return nil, err
	}
	defer func() {
		proc.waitExit(4 * time.Second)
		proc.releaseDisplay()
	}()

	wsURL, err := cdp.BrowserURL(ctx, proc.endpoint)
	if err != nil {
		proc.kill()
		return nil, err
	}
	client, err := cdp.Dial(ctx, wsURL, nil)
	if err != nil {
		proc.kill()
		return nil, err
	}
	defer client.Close()

	var res struct {
		Cookies []chromeCookie `json:"cookies"`
	}
	callCtx, cancel := context.WithTimeout(ctx, 8*time.Second)
	err = client.Call(callCtx, "", "Storage.getCookies", nil, &res)
	cancel()
	closeCtx, closeCancel := context.WithTimeout(context.Background(), 2*time.Second)
	_ = client.Call(closeCtx, "", "Browser.close", nil, nil)
	closeCancel()
	if err != nil {
		return nil, err
	}
	return res.Cookies, nil
}

// proxyServer drops credentials, which --proxy-server does not accept; Chrome
// asks for them in the window instead.
// ensureLoginChromePolicy turns off the translate bubble for the server login
// browser. Current Chrome builds ignore the old command-line switches.
func ensureLoginChromePolicy() {
	if runtime.GOOS != "linux" || os.Geteuid() != 0 {
		return
	}
	dir := "/etc/opt/chrome/policies/managed"
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return
	}
	_ = os.WriteFile(filepath.Join(dir, "media-hub-login.json"), []byte("{\n  \"TranslateEnabled\": false\n}\n"), 0o644)
}

func proxyServer(raw string) string {
	if raw == "" {
		return ""
	}
	u, err := url.Parse(raw)
	if err != nil || u.Host == "" {
		return ""
	}
	u.User = nil
	return u.Scheme + "://" + u.Host
}

func activateBrowser() {
	if runtime.GOOS != "darwin" {
		return
	}
	_ = exec.Command("osascript", "-e", `tell application "Google Chrome" to activate`).Start()
}
