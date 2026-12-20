package obscura

import (
	"context"
	"encoding/json"
	"fmt"
	"math/rand"
	"net"
	"os"
	"os/exec"
	"path/filepath"
	"sync"
	"time"

	"go.uber.org/zap"
)

type IdentityConfig struct {
	Name            string
	FingerprintSeed int64
	ProxyURL        string
	Timezone        string
	Geolocation     string
	Platform        string // macos / windows / linux for stealth profile
	Stealth         bool
}

type Session struct {
	Identity string
	Port     int
	Endpoint string
	Cmd      *exec.Cmd
	Cancel   context.CancelFunc
	LastUsed time.Time
}

type Manager struct {
	bin          string
	identitiesDir string
	log          *zap.Logger
	mu           sync.Mutex
	sessions     map[string]*Session
	idleTTL      time.Duration
}

func NewManager(bin, identitiesDir string, log *zap.Logger) *Manager {
	_ = os.MkdirAll(identitiesDir, 0o700)
	m := &Manager{
		bin:           bin,
		identitiesDir: identitiesDir,
		log:           log,
		sessions:      make(map[string]*Session),
		idleTTL:       15 * time.Minute,
	}
	go m.reaper()
	return m
}

func (m *Manager) IdentitiesDir() string { return m.identitiesDir }

func (m *Manager) IdentityPath(name string) string {
	return filepath.Join(m.identitiesDir, name)
}

func (m *Manager) StoragePath(name string) string {
	return filepath.Join(m.IdentityPath(name), "storage")
}

func RandomFingerprintSeed() int64 {
	return rand.Int63n(1<<32)
}

// EnsureIdentity creates identity.json + storage dir. Uses CLI when available, else writes files.
func (m *Manager) EnsureIdentity(cfg IdentityConfig) error {
	dir := m.IdentityPath(cfg.Name)
	if err := os.MkdirAll(filepath.Join(dir, "storage"), 0o700); err != nil {
		return err
	}

	identity := map[string]any{
		"fingerprint_seed": cfg.FingerprintSeed,
		"stealth":          cfg.Stealth,
		"storage_dir":      "storage",
	}
	if cfg.ProxyURL != "" {
		identity["proxy"] = cfg.ProxyURL
	}
	if cfg.Timezone != "" {
		identity["timezone"] = cfg.Timezone
	}
	if cfg.Geolocation != "" {
		identity["geolocation"] = cfg.Geolocation
	}
	if cfg.Platform != "" {
		identity["platform"] = cfg.Platform
	}

	path := filepath.Join(dir, "identity.json")
	b, _ := json.MarshalIndent(identity, "", "  ")
	if err := os.WriteFile(path, b, 0o600); err != nil {
		return err
	}

	// Prefer CLI so Obscura registers the identity if binary exists.
	if _, err := exec.LookPath(m.bin); err == nil {
		args := []string{"identity", "add", cfg.Name, "--force",
			"--fingerprint-seed", fmt.Sprintf("%d", cfg.FingerprintSeed),
			"--stealth",
		}
		if cfg.ProxyURL != "" {
			args = append(args, "--proxy", cfg.ProxyURL)
		}
		if cfg.Timezone != "" {
			args = append(args, "--timezone", cfg.Timezone)
		}
		cmd := exec.Command(m.bin, args...)
		cmd.Env = append(os.Environ(), "OBSCURA_IDENTITIES_DIR="+m.identitiesDir)
		if out, err := cmd.CombinedOutput(); err != nil {
			m.log.Warn("obscura identity add failed, using file identity",
				zap.Error(err), zap.ByteString("out", out))
		}
	}
	return nil
}

func (m *Manager) RemoveIdentity(name string) error {
	m.Stop(name)
	return os.RemoveAll(m.IdentityPath(name))
}

func freePort() (int, error) {
	l, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		return 0, err
	}
	defer l.Close()
	return l.Addr().(*net.TCPAddr).Port, nil
}

func (m *Manager) Start(ctx context.Context, identity string) (*Session, error) {
	m.mu.Lock()
	if s, ok := m.sessions[identity]; ok && s.Cmd != nil && s.Cmd.Process != nil {
		s.LastUsed = time.Now()
		m.mu.Unlock()
		return s, nil
	}
	m.mu.Unlock()

	port, err := freePort()
	if err != nil {
		return nil, err
	}

	runCtx, cancel := context.WithCancel(context.Background())
	cmd := exec.CommandContext(runCtx, m.bin,
		"serve",
		"--port", fmt.Sprintf("%d", port),
		"--identity", identity,
	)
	cmd.Env = append(os.Environ(), "OBSCURA_IDENTITIES_DIR="+m.identitiesDir)
	cmd.Stdout = os.Stdout
	cmd.Stderr = os.Stderr

	if err := cmd.Start(); err != nil {
		cancel()
		return nil, fmt.Errorf("start obscura: %w (is %s installed?)", err, m.bin)
	}

	endpoint := fmt.Sprintf("http://127.0.0.1:%d", port)
	// Wait briefly for CDP to come up.
	deadline := time.Now().Add(8 * time.Second)
	for time.Now().Before(deadline) {
		conn, err := net.DialTimeout("tcp", fmt.Sprintf("127.0.0.1:%d", port), 200*time.Millisecond)
		if err == nil {
			_ = conn.Close()
			break
		}
		select {
		case <-ctx.Done():
			cancel()
			_ = cmd.Process.Kill()
			return nil, ctx.Err()
		case <-time.After(150 * time.Millisecond):
		}
	}

	s := &Session{
		Identity: identity,
		Port:     port,
		Endpoint: endpoint,
		Cmd:      cmd,
		Cancel:   cancel,
		LastUsed: time.Now(),
	}
	m.mu.Lock()
	m.sessions[identity] = s
	m.mu.Unlock()

	go func() {
		_ = cmd.Wait()
		m.mu.Lock()
		if cur, ok := m.sessions[identity]; ok && cur == s {
			delete(m.sessions, identity)
		}
		m.mu.Unlock()
	}()

	m.log.Info("obscura session started", zap.String("identity", identity), zap.String("endpoint", endpoint))
	return s, nil
}

func (m *Manager) Touch(identity string) {
	m.mu.Lock()
	defer m.mu.Unlock()
	if s, ok := m.sessions[identity]; ok {
		s.LastUsed = time.Now()
	}
}

func (m *Manager) Get(identity string) *Session {
	m.mu.Lock()
	defer m.mu.Unlock()
	return m.sessions[identity]
}

func (m *Manager) Stop(identity string) {
	m.mu.Lock()
	s, ok := m.sessions[identity]
	if ok {
		delete(m.sessions, identity)
	}
	m.mu.Unlock()
	if !ok {
		return
	}
	if s.Cancel != nil {
		s.Cancel()
	}
	if s.Cmd != nil && s.Cmd.Process != nil {
		_ = s.Cmd.Process.Kill()
	}
}

func (m *Manager) StopAll() {
	m.mu.Lock()
	ids := make([]string, 0, len(m.sessions))
	for id := range m.sessions {
		ids = append(ids, id)
	}
	m.mu.Unlock()
	for _, id := range ids {
		m.Stop(id)
	}
}

func (m *Manager) reaper() {
	t := time.NewTicker(1 * time.Minute)
	defer t.Stop()
	for range t.C {
		m.mu.Lock()
		var stale []string
		now := time.Now()
		for id, s := range m.sessions {
			if now.Sub(s.LastUsed) > m.idleTTL {
				stale = append(stale, id)
			}
		}
		m.mu.Unlock()
		for _, id := range stale {
			m.log.Info("reaping idle obscura session", zap.String("identity", id))
			m.Stop(id)
		}
	}
}

// CookiesExist reports whether a persisted cookie jar is present.
func (m *Manager) CookiesExist(identity string) bool {
	_, err := os.Stat(filepath.Join(m.StoragePath(identity), "cookies.json"))
	return err == nil
}
