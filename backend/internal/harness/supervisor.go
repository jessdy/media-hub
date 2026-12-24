package harness

import (
	"bufio"
	"context"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"sync"
	"time"

	"go.uber.org/zap"

	"media-hub/internal/config"
	"media-hub/internal/db"
	"media-hub/internal/modelcatalog"
	"media-hub/internal/models"
)

// PublishNotifier receives a publish result after a task reaches success or failure.
type PublishNotifier interface {
	PublishResult(ctx context.Context, task *models.PublishTask, account *models.Account, post *models.Post)
}

type Supervisor struct {
	Cfg      *config.Config
	Catalog  *modelcatalog.Store
	Accounts *db.Store
	Notify   PublishNotifier
	Log      *zap.Logger

	mu            sync.Mutex
	restartMu     sync.Mutex
	cmd           *exec.Cmd
	token         string
	tokenConsumed bool
	launchURL     string
	ready         bool
	lastErr       string

	contentMu       sync.Mutex
	contentCancel   context.CancelFunc
	contentSyncedAt time.Time
	contentSyncErr  error
}

func (s *Supervisor) Enabled() bool {
	return s != nil && s.Cfg != nil && s.Cfg.DSHEnabled
}

func (s *Supervisor) Start(ctx context.Context) error {
	if !s.Enabled() {
		return nil
	}
	if err := os.MkdirAll(s.Cfg.DSHHome, 0o700); err != nil {
		return err
	}
	if err := os.MkdirAll(s.Cfg.DSHWorkspace, 0o755); err != nil {
		return err
	}
	if err := s.ensurePlugin(); err != nil {
		return err
	}
	if err := s.ensureBuiltinPlugin(); err != nil {
		return err
	}
	if err := s.syncCatalog(ctx); err != nil {
		return err
	}
	if err := s.SyncAccounts(ctx); err != nil {
		return err
	}
	s.startContentSync(ctx)
	if err := s.SyncPublishedContent(ctx); err != nil && s.Log != nil {
		s.Log.Warn("dsh content sync", zap.Error(err))
	}
	return s.launch()
}

func (s *Supervisor) Stop() {
	s.mu.Lock()
	cmd := s.cmd
	s.cmd = nil
	s.ready = false
	s.mu.Unlock()
	if cmd != nil && cmd.Process != nil {
		_ = cmd.Process.Signal(os.Interrupt)
		done := make(chan struct{})
		go func() {
			_ = cmd.Wait()
			close(done)
		}()
		select {
		case <-done:
		case <-time.After(3 * time.Second):
			_ = cmd.Process.Kill()
		}
	}
}

func (s *Supervisor) SyncNow(ctx context.Context) error {
	if !s.Enabled() {
		return nil
	}
	if err := s.syncCatalog(ctx); err != nil {
		return err
	}
	return s.reloadIfRunning()
}

func (s *Supervisor) Bootstrap() (map[string]any, error) {
	if !s.Enabled() {
		return nil, fmt.Errorf("工作室未启用")
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if !s.ready || s.token == "" {
		msg := s.lastErr
		if msg == "" {
			msg = "工作室正在启动"
		}
		return nil, fmt.Errorf("%s", msg)
	}
	return map[string]any{
		"ok":         true,
		"iframe_url": "/dsh/",
		"public_url": s.Cfg.DSHPublicURL,
	}, nil
}

func (s *Supervisor) LaunchToken() (string, bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.token, s.tokenConsumed
}

func (s *Supervisor) MarkTokenConsumed() {
	s.mu.Lock()
	s.tokenConsumed = true
	s.mu.Unlock()
}

func (s *Supervisor) EnsureFreshToken() error {
	s.mu.Lock()
	need := s.token == ""
	s.mu.Unlock()
	if !need {
		return nil
	}
	return s.restart()
}

func (s *Supervisor) reloadIfRunning() error {
	s.mu.Lock()
	running := s.cmd != nil
	s.mu.Unlock()
	if !running {
		return nil
	}
	return s.restart()
}

func (s *Supervisor) restart() error {
	s.restartMu.Lock()
	defer s.restartMu.Unlock()
	s.Stop()
	return s.launch()
}

func (s *Supervisor) Proxy() http.Handler {
	return NewProxy("http://127.0.0.1:"+s.Cfg.DSHPort, s)
}

func (s *Supervisor) syncCatalog(ctx context.Context) error {
	if s.Catalog == nil {
		return nil
	}
	list, err := s.Catalog.ListSyncModels(ctx)
	if err != nil {
		return err
	}
	return SyncCatalog(s.Cfg.DSHHome, list)
}

func (s *Supervisor) SyncAccounts(ctx context.Context) error {
	if !s.Enabled() {
		return nil
	}
	var accounts []models.Account
	if s.Accounts != nil {
		list, err := s.Accounts.ListAccounts(ctx, "")
		if err != nil {
			return err
		}
		accounts = list
	}
	return SyncAccountWorkspaces(s.Cfg.DSHHome, s.Cfg.DSHWorkspace, accounts)
}

func (s *Supervisor) dshBin() string {
	candidates := []string{
		filepath.Join(s.Cfg.Root, "harness", "node_modules", ".bin", "dsh"),
		filepath.Join(s.Cfg.Root, "harness", "node_modules", "@deepseek-ai", "dsh", "lib", "bin.js"),
	}
	for _, path := range candidates {
		if _, err := os.Stat(path); err == nil {
			return path
		}
	}
	return "dsh"
}

func (s *Supervisor) pluginDir() string {
	return filepath.Join(s.Cfg.Root, "harness", "media-hub-dsh")
}

func (s *Supervisor) commandEnv() []string {
	env := os.Environ()
	env = append(env, "DSH_HOME="+s.Cfg.DSHHome)
	env = append(env, "DSH_WORKSPACE="+s.Cfg.DSHWorkspace)
	env = append(env, "MEDIA_HUB_API="+mediaHubAPI(s.Cfg.HTTPAddr))
	if nodeBin := strings.TrimSpace(os.Getenv("DSH_NODE_BIN")); nodeBin != "" {
		env = append(env, "PATH="+nodeBin+string(os.PathListSeparator)+os.Getenv("PATH"))
	} else if node := nodeExecutable(); node != "" && node != "node" {
		env = append(env, "PATH="+filepath.Dir(node)+string(os.PathListSeparator)+os.Getenv("PATH"))
	}
	return env
}

func (s *Supervisor) ensurePlugin() error {
	bin := s.dshBin()
	args := []string{"plugin", "--profile", "web", "add", s.pluginDir()}
	var cmd *exec.Cmd
	if strings.HasSuffix(bin, ".js") {
		cmd = exec.Command(nodeExecutable(), append([]string{bin}, args...)...)
	} else {
		cmd = exec.Command(bin, args...)
	}
	cmd.Dir = s.Cfg.DSHWorkspace
	cmd.Env = s.commandEnv()
	out, err := cmd.CombinedOutput()
	if err != nil {
		return fmt.Errorf("安装工作室插件失败: %v: %s", err, strings.TrimSpace(string(out)))
	}
	return s.ensureBuiltinPlugin()
}

func (s *Supervisor) launch() error {
	bin := s.dshBin()
	args := []string{
		"web",
		"--patch", s.builtinPatchPath(),
		"--port", s.Cfg.DSHPort,
		"--no-open",
		"--public-url", s.Cfg.DSHPublicURL,
		"--trusted-host", "127.0.0.1",
		"--trusted-host", "localhost",
	}
	if host := publicHost(s.Cfg.DSHPublicURL); host != "" && host != "127.0.0.1" && host != "localhost" {
		args = append(args, "--trusted-host", host)
	}
	var cmd *exec.Cmd
	if strings.HasSuffix(bin, ".js") {
		cmd = exec.Command(nodeExecutable(), append([]string{bin}, args...)...)
	} else {
		cmd = exec.Command(bin, args...)
	}
	cmd.Dir = s.Cfg.DSHWorkspace
	cmd.Env = s.commandEnv()
	stdout, err := cmd.StdoutPipe()
	if err != nil {
		return err
	}
	stderr, err := cmd.StderrPipe()
	if err != nil {
		return err
	}
	if err := cmd.Start(); err != nil {
		return err
	}
	s.mu.Lock()
	s.cmd = cmd
	s.ready = false
	s.token = ""
	s.tokenConsumed = false
	s.lastErr = ""
	s.mu.Unlock()

	go s.watchOutput(stdout)
	go s.watchOutput(stderr)
	go func() {
		err := cmd.Wait()
		s.mu.Lock()
		if s.cmd == cmd {
			s.ready = false
			if err != nil {
				s.lastErr = "工作室进程已退出"
			}
		}
		s.mu.Unlock()
	}()

	deadline := time.Now().Add(45 * time.Second)
	for time.Now().Before(deadline) {
		s.mu.Lock()
		ready := s.ready
		token := s.token
		s.mu.Unlock()
		if ready && token != "" {
			return nil
		}
		if conn, err := net.DialTimeout("tcp", "127.0.0.1:"+s.Cfg.DSHPort, 300*time.Millisecond); err == nil {
			_ = conn.Close()
			s.mu.Lock()
			if s.token != "" {
				s.ready = true
			}
			s.mu.Unlock()
		}
		time.Sleep(250 * time.Millisecond)
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.token == "" {
		s.lastErr = "工作室启动超时，未拿到登录凭证"
		return fmt.Errorf("%s", s.lastErr)
	}
	s.ready = true
	return nil
}

func (s *Supervisor) watchOutput(r io.Reader) {
	scanner := bufio.NewScanner(r)
	scanner.Buffer(make([]byte, 0, 64*1024), 1024*1024)
	for scanner.Scan() {
		line := scanner.Text()
		if s.Log != nil {
			s.Log.Info("dsh", zap.String("line", line))
		}
		if token := extractToken(line); token != "" {
			s.mu.Lock()
			s.token = token
			s.tokenConsumed = false
			s.launchURL = line
			s.ready = true
			s.mu.Unlock()
		}
	}
}

func extractToken(line string) string {
	idx := strings.Index(line, "token=")
	if idx < 0 {
		return ""
	}
	raw := line[idx+len("token="):]
	raw = strings.TrimSpace(raw)
	for i, r := range raw {
		if r == ' ' || r == '"' || r == '\'' || r == '&' {
			raw = raw[:i]
			break
		}
	}
	return strings.TrimSpace(raw)
}

func nodeExecutable() string {
	if v := strings.TrimSpace(os.Getenv("DSH_NODE")); v != "" {
		return v
	}
	return "node"
}

func publicHost(raw string) string {
	u, err := url.Parse(strings.TrimSpace(raw))
	if err != nil {
		return ""
	}
	return u.Hostname()
}

func mediaHubAPI(addr string) string {
	addr = strings.TrimSpace(addr)
	if addr == "" {
		return "http://127.0.0.1:8088"
	}
	if strings.HasPrefix(addr, "http://") || strings.HasPrefix(addr, "https://") {
		return strings.TrimRight(addr, "/")
	}
	if strings.HasPrefix(addr, ":") {
		return "http://127.0.0.1" + addr
	}
	return "http://" + addr
}
