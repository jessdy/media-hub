package login

import (
	"bytes"
	"context"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"sync"
	"time"
)

const (
	virtualWidth  = 1280
	virtualHeight = 900
)

// virtualDisplay is a private Xvfb screen used when the service has no desktop.
type virtualDisplay struct {
	name string
	cmd  *exec.Cmd
	wm   *exec.Cmd
}

var displayMu sync.Mutex

func headlessArgs(args []string) bool {
	for _, arg := range args {
		if arg == "--headless" || strings.HasPrefix(arg, "--headless=") {
			return true
		}
	}
	return false
}

func displayAlive(name string) bool {
	if name == "" {
		return false
	}
	socket := "/tmp/.X11-unix/X" + strings.TrimPrefix(name, ":")
	if _, err := os.Stat(socket); err != nil {
		return false
	}
	if _, err := exec.LookPath("xdpyinfo"); err != nil {
		return true
	}
	ctx, cancel := context.WithTimeout(context.Background(), 800*time.Millisecond)
	defer cancel()
	cmd := exec.CommandContext(ctx, "xdpyinfo", "-display", name)
	cmd.Env = append(os.Environ(), "DISPLAY="+name)
	return cmd.Run() == nil
}

// needsVirtualDisplay reports whether login windows must be drawn on a private
// screen and shown inside the web UI.
func needsVirtualDisplay(extraArgs []string) bool {
	if runtime.GOOS != "linux" || headlessArgs(extraArgs) {
		return false
	}
	return !displayAlive(os.Getenv("DISPLAY"))
}

func startVirtualDisplay() (*virtualDisplay, error) {
	if _, err := exec.LookPath("Xvfb"); err != nil {
		return nil, fmt.Errorf("服务器没有可用的图形界面，且未安装 Xvfb，无法打开登录窗口")
	}
	displayMu.Lock()
	defer displayMu.Unlock()

	var last error
	for n := 90; n < 120; n++ {
		prepareDisplaySlot(n)
	}
	for n := 90; n < 120; n++ {
		name := fmt.Sprintf(":%d", n)
		socket := fmt.Sprintf("/tmp/.X11-unix/X%d", n)
		if displayAlive(name) {
			continue
		}
		cmd := exec.Command("Xvfb", name, "-screen", "0", fmt.Sprintf("%dx%dx24", virtualWidth, virtualHeight), "-nolisten", "tcp", "-ac")
		if err := cmd.Start(); err != nil {
			last = err
			continue
		}
		deadline := time.Now().Add(3 * time.Second)
		for time.Now().Before(deadline) {
			if _, err := os.Stat(socket); err == nil && displayAlive(name) {
				return &virtualDisplay{name: name, cmd: cmd, wm: startWindowManager(name)}, nil
			}
			if cmd.ProcessState != nil && cmd.ProcessState.Exited() {
				break
			}
			time.Sleep(50 * time.Millisecond)
		}
		_ = cmd.Process.Kill()
		_, _ = cmd.Process.Wait()
		removeDisplayFiles(n)
		last = fmt.Errorf("Xvfb %s 启动超时", name)
	}
	if last == nil {
		last = fmt.Errorf("没有空闲的虚拟显示")
	}
	return nil, last
}

func startWindowManager(display string) *exec.Cmd {
	bin, err := exec.LookPath("xfwm4")
	if err != nil {
		return nil
	}
	cmd := exec.Command(bin, "--compositor=off")
	cmd.Env = append(os.Environ(), "DISPLAY="+display)
	if err := cmd.Start(); err != nil {
		return nil
	}
	time.Sleep(200 * time.Millisecond)
	return cmd
}

func (d *virtualDisplay) close() {
	if d == nil {
		return
	}
	if d.wm != nil && d.wm.Process != nil {
		_ = d.wm.Process.Kill()
		_, _ = d.wm.Process.Wait()
		d.wm = nil
	}
	if d.cmd != nil && d.cmd.Process != nil {
		_ = d.cmd.Process.Kill()
		_, _ = d.cmd.Process.Wait()
		d.cmd = nil
	}
	if n, ok := displayNumber(d.name); ok {
		removeDisplayFiles(n)
	}
	d.name = ""
}

func prepareDisplaySlot(n int) bool {
	name := fmt.Sprintf(":%d", n)
	if displayAlive(name) {
		return false
	}
	removeDisplayFiles(n)
	return true
}

func removeDisplayFiles(n int) {
	_ = os.Remove(fmt.Sprintf("/tmp/.X11-unix/X%d", n))
	_ = os.Remove(fmt.Sprintf("/tmp/.X%d-lock", n))
}

func displayNumber(name string) (int, bool) {
	var n int
	if _, err := fmt.Sscanf(name, ":%d", &n); err != nil {
		return 0, false
	}
	return n, true
}

func captureDisplayPNG(display string) ([]byte, error) {
	if _, err := exec.LookPath("xwd"); err != nil {
		return nil, fmt.Errorf("未安装 xwd，无法读取登录画面")
	}
	if _, err := exec.LookPath("ffmpeg"); err != nil {
		return nil, fmt.Errorf("未安装 ffmpeg，无法读取登录画面")
	}
	dir, err := os.MkdirTemp("", "media-hub-login-")
	if err != nil {
		return nil, err
	}
	defer os.RemoveAll(dir)
	xwdPath := filepath.Join(dir, "frame.xwd")
	pngPath := filepath.Join(dir, "frame.png")

	xwd := exec.Command("xwd", "-display", display, "-root", "-silent")
	out, err := os.Create(xwdPath)
	if err != nil {
		return nil, err
	}
	xwd.Stdout = out
	var xwdErr bytes.Buffer
	xwd.Stderr = &xwdErr
	runErr := xwd.Run()
	_ = out.Close()
	if runErr != nil {
		return nil, fmt.Errorf("截取登录画面失败: %s", strings.TrimSpace(xwdErr.String()))
	}

	ff := exec.Command("ffmpeg", "-y", "-loglevel", "error", "-i", xwdPath, pngPath)
	var ffErr bytes.Buffer
	ff.Stderr = &ffErr
	if err := ff.Run(); err != nil {
		return nil, fmt.Errorf("转换登录画面失败: %s", strings.TrimSpace(ffErr.String()))
	}
	return os.ReadFile(pngPath)
}

// InputEvent is a pointer or keyboard action forwarded into the remote login window.
type InputEvent struct {
	Type   string  `json:"type"`
	X      float64 `json:"x"`
	Y      float64 `json:"y"`
	Button string  `json:"button,omitempty"`
	DeltaY float64 `json:"delta_y,omitempty"`
	Key    string  `json:"key,omitempty"`
	Text   string  `json:"text,omitempty"`
}

func sendDisplayInput(display string, ev InputEvent) error {
	if _, err := exec.LookPath("xdotool"); err != nil {
		return fmt.Errorf("未安装 xdotool，无法操作登录窗口")
	}
	env := append(os.Environ(), "DISPLAY="+display)
	run := func(args ...string) error {
		cmd := exec.Command("xdotool", args...)
		cmd.Env = env
		out, err := cmd.CombinedOutput()
		if err != nil {
			return fmt.Errorf("操作登录窗口失败: %s", strings.TrimSpace(string(out)))
		}
		return nil
	}
	focusLoginWindow(env)

	x := fmt.Sprintf("%d", int(ev.X+0.5))
	y := fmt.Sprintf("%d", int(ev.Y+0.5))
	switch ev.Type {
	case "move":
		return run("mousemove", "--sync", x, y)
	case "down", "up", "click":
		button := "1"
		switch ev.Button {
		case "middle":
			button = "2"
		case "right":
			button = "3"
		}
		if err := run("mousemove", "--sync", x, y); err != nil {
			return err
		}
		switch ev.Type {
		case "down":
			return run("mousedown", button)
		case "up":
			return run("mouseup", button)
		default:
			return run("click", button)
		}
	case "wheel":
		if err := run("mousemove", "--sync", x, y); err != nil {
			return err
		}
		button := "5"
		if ev.DeltaY < 0 {
			button = "4"
		}
		return run("click", button)
	case "key":
		key := xdotoolKey(ev.Key)
		if key == "" {
			return nil
		}
		return run("key", "--clearmodifiers", key)
	case "text":
		if ev.Text == "" {
			return nil
		}
		return run("type", "--clearmodifiers", "--delay", "1", "--", ev.Text)
	default:
		return fmt.Errorf("不支持的登录操作")
	}
}

func fillLoginWindow(display string) {
	if _, err := exec.LookPath("xdotool"); err != nil {
		return
	}
	env := append(os.Environ(), "DISPLAY="+display)
	deadline := time.Now().Add(5 * time.Second)
	for time.Now().Before(deadline) {
		id := chromeWindowID(env)
		if id != "" {
			for _, args := range [][]string{
				{"windowmove", "--sync", id, "0", "0"},
				{"windowsize", "--sync", id, fmt.Sprintf("%d", virtualWidth), fmt.Sprintf("%d", virtualHeight)},
				{"windowstate", "--add", "MAXIMIZED_VERT", "MAXIMIZED_HORZ", id},
			} {
				cmd := exec.Command("xdotool", args...)
				cmd.Env = env
				_ = cmd.Run()
			}
			return
		}
		time.Sleep(100 * time.Millisecond)
	}
}

func chromeWindowID(env []string) string {
	for _, class := range []string{"chrome", "Google-chrome", "google-chrome", "Chromium", "chromium"} {
		cmd := exec.Command("xdotool", "search", "--onlyvisible", "--class", class)
		cmd.Env = env
		out, err := cmd.Output()
		if err != nil {
			continue
		}
		if id := strings.TrimSpace(strings.Split(string(out), "\n")[0]); id != "" {
			return id
		}
	}
	return ""
}

func focusLoginWindow(env []string) {
	id := chromeWindowID(env)
	if id == "" {
		return
	}
	focus := exec.Command("xdotool", "windowfocus", "--sync", id)
	focus.Env = env
	_ = focus.Run()
}

func xdotoolKey(key string) string {
	switch key {
	case "Enter":
		return "Return"
	case "Backspace":
		return "BackSpace"
	case "Escape":
		return "Escape"
	case "Tab":
		return "Tab"
	case "ArrowLeft":
		return "Left"
	case "ArrowRight":
		return "Right"
	case "ArrowUp":
		return "Up"
	case "ArrowDown":
		return "Down"
	case "Delete":
		return "Delete"
	case "Home":
		return "Home"
	case "End":
		return "End"
	case " ":
		return "space"
	default:
		if len([]rune(key)) == 1 {
			return key
		}
		return ""
	}
}
