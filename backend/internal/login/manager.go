// Package login runs interactive platform logins in a real browser window and
// records the result: the session cookies go into the account's Obscura
// identity, and the account takes the name and ID of whoever logged in.
package login

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"

	"github.com/google/uuid"
	"go.uber.org/zap"

	"media-hub/internal/cdp"
	"media-hub/internal/models"
)

// PlaceholderName is the display name of an account nobody has logged into yet.
const PlaceholderName = "待登录账号"

type State string

const (
	StateWaiting   State = "waiting"   // window open, nobody logged in yet
	StateResolving State = "resolving" // logged in, reading the account's name and ID
	StateSuccess   State = "success"
	StateCancelled State = "cancelled"
	StateTimeout   State = "timeout"
	StateFailed    State = "failed"
)

type Status struct {
	State    State  `json:"state"`
	Message  string `json:"message,omitempty"`
	LoginURL string `json:"login_url,omitempty"`
	// Set on success.
	Name        string `json:"name,omitempty"`
	PlatformUID string `json:"platform_uid,omitempty"`
	// NameResolved is false when the login was recorded but the platform did
	// not reveal who logged in, so the name is a generic fallback.
	NameResolved bool `json:"name_resolved"`
	// DuplicateOf names another account that is logged into the same platform account.
	DuplicateOf string `json:"duplicate_of,omitempty"`
	// Mode is "natural" when the login window has no remote debugging (X).
	Mode string `json:"mode,omitempty"`
	// View is "remote" when the login window is shown inside the web page.
	View       string `json:"view,omitempty"`
	ViewWidth  int    `json:"view_width,omitempty"`
	ViewHeight int    `json:"view_height,omitempty"`
}

func (s Status) Active() bool { return s.State == StateWaiting || s.State == StateResolving }

type Store interface {
	GetAccount(ctx context.Context, id uuid.UUID) (*models.Account, error)
	UpdateAccount(ctx context.Context, a *models.Account) error
	FindAccountByPlatformUID(ctx context.Context, platform models.Platform, uid string, exclude uuid.UUID) (*models.Account, error)
}

// SessionStopper stops the Obscura process of an identity so that it cannot
// overwrite the cookie jar while a new one is being written.
type SessionStopper interface {
	Stop(identity string)
}

type Config struct {
	Store       Store
	Obscura     SessionStopper
	Log         *zap.Logger
	ProfilesDir string // one browser profile per account lives here
	BrowserPath string // optional override of the detected browser
	Specs       map[models.Platform]Spec
	ExtraArgs   []string      // extra browser flags
	Timeout     time.Duration // how long a window may wait for a login
}

type Manager struct {
	cfg Config

	mu       sync.Mutex
	sessions map[uuid.UUID]*session
	opening  map[uuid.UUID]bool
}

func NewManager(cfg Config) *Manager {
	if cfg.Specs == nil {
		cfg.Specs = DefaultSpecs
	}
	if cfg.Timeout <= 0 {
		cfg.Timeout = 10 * time.Minute
	}
	if cfg.Log == nil {
		cfg.Log = zap.NewNop()
	}
	// The browser resolves a relative profile path against its own working
	// directory, not ours.
	if abs, err := filepath.Abs(cfg.ProfilesDir); err == nil {
		cfg.ProfilesDir = abs
	}
	return &Manager{
		cfg:      cfg,
		sessions: make(map[uuid.UUID]*session),
		opening:  make(map[uuid.UUID]bool),
	}
}

func (m *Manager) profileDir(id uuid.UUID) string {
	return filepath.Join(m.cfg.ProfilesDir, id.String())
}

// Open shows the platform's login page in a browser window for this account.
// If a window is already waiting for this account it is brought to the front.
func (m *Manager) Open(ctx context.Context, acc *models.Account, loginURL string) (Status, error) {
	spec, ok := m.cfg.Specs[acc.Platform]
	if !ok {
		return Status{}, fmt.Errorf("平台 %s 暂不支持浏览器登录", acc.Platform)
	}

	m.mu.Lock()
	if cur := m.sessions[acc.ID]; cur != nil && cur.status().Active() {
		m.mu.Unlock()
		cur.focus()
		return cur.status(), nil
	}
	if m.opening[acc.ID] {
		m.mu.Unlock()
		return Status{}, errors.New("登录窗口正在打开，请稍候")
	}
	m.opening[acc.ID] = true
	m.mu.Unlock()
	defer func() {
		m.mu.Lock()
		delete(m.opening, acc.ID)
		m.mu.Unlock()
	}()

	proxy := ""
	if acc.ProxyURL != nil {
		proxy = *acc.ProxyURL
	}
	profileDir := m.profileDir(acc.ID)
	if useAgentBrowserLogin() {
		return m.openAgent(ctx, acc, spec, loginURL, profileDir, proxy)
	}

	bin, err := findBrowser(m.cfg.BrowserPath)
	if err != nil {
		return Status{}, err
	}
	proc, err := launchBrowser(ctx, bin, profileDir, loginURL, launchOpts{
		CDP:       !spec.Natural,
		Proxy:     proxy,
		ExtraArgs: m.cfg.ExtraArgs,
	})
	if err != nil {
		return Status{}, err
	}

	runCtx, cancel := context.WithCancel(context.Background())
	msg := "已打开登录窗口，请在其中完成登录"
	mode := ""
	view := ""
	viewW, viewH := 0, 0
	if proc.remote() {
		view = "remote"
		viewW, viewH = virtualWidth, virtualHeight
		msg = "请在下方画面中完成登录"
	}
	if spec.Natural {
		mode = "natural"
		if view == "remote" {
			msg = "请在下方画面中完成登录，然后点「我已完成登录」"
		} else {
			msg = "已打开标准浏览器窗口。请完成登录后点「我已完成登录」，或直接关闭窗口"
		}
	}
	s := &session{
		m:          m,
		accountID:  acc.ID,
		spec:       spec,
		proc:       proc,
		bin:        bin,
		profile:    Profile{},
		profileDir: profileDir,
		ctx:        runCtx,
		cancel:     cancel,
		confirm:    make(chan struct{}, 1),
		events:     make(chan cdp.Event, 64),
		bodies:     make(chan sniffed, 64),
		finished:   make(chan struct{}),
		wanted:     make(map[string]int),
		pages:      make(map[string]string),
		st: Status{
			State:      StateWaiting,
			Message:    msg,
			LoginURL:   loginURL,
			Mode:       mode,
			View:       view,
			ViewWidth:  viewW,
			ViewHeight: viewH,
		},
	}
	if !spec.Natural {
		wsURL, err := cdp.BrowserURL(ctx, proc.endpoint)
		if err == nil {
			s.client, err = cdp.Dial(ctx, wsURL, s.onEvent)
		}
		if err != nil {
			cancel()
			proc.kill()
			proc.releaseDisplay()
			return Status{}, fmt.Errorf("连接登录浏览器失败: %w", err)
		}
	}

	m.mu.Lock()
	m.sessions[acc.ID] = s
	m.mu.Unlock()
	if spec.Natural {
		go s.runNatural()
	} else {
		go s.run()
	}
	return s.status(), nil
}

func (m *Manager) openAgent(ctx context.Context, acc *models.Account, spec Spec, loginURL, profileDir, proxy string) (Status, error) {
	agent, err := startAgentBrowser(ctx, "login-"+acc.ID.String(), profileDir, proxy, loginURL)
	if err != nil {
		return Status{}, fmt.Errorf("打开登录窗口失败: %w", err)
	}
	runCtx, cancel := context.WithCancel(context.Background())
	msg := "请在下方画面中完成登录"
	mode := ""
	if spec.Natural {
		mode = "natural"
		msg = "请在下方画面中完成登录，然后点「我已完成登录」"
	}
	s := &session{
		m:          m,
		accountID:  acc.ID,
		spec:       spec,
		agent:      agent,
		profileDir: profileDir,
		ctx:        runCtx,
		cancel:     cancel,
		confirm:    make(chan struct{}, 1),
		finished:   make(chan struct{}),
		st: Status{
			State:      StateWaiting,
			Message:    msg,
			LoginURL:   loginURL,
			Mode:       mode,
			View:       "remote",
			ViewWidth:  1280,
			ViewHeight: 800,
		},
	}
	m.mu.Lock()
	m.sessions[acc.ID] = s
	m.mu.Unlock()
	go s.runAgent()
	return s.status(), nil
}

func (s *session) runAgent() {
	defer close(s.finished)
	defer s.closeBrowser()

	ctx, cancel := context.WithTimeout(context.Background(), 8*time.Second)
	baseline := map[string]string{}
	if cookies, err := s.agent.cookies(ctx); err == nil {
		baseline = s.spec.authValues(cookies)
	}
	cancel()

	tick := time.NewTicker(time.Second)
	defer tick.Stop()
	timeout := time.NewTimer(s.m.cfg.Timeout)
	defer timeout.Stop()

	var (
		authedAt  time.Time
		lastProbe time.Time
		urlHits   int
		wentHome  bool
	)
	for {
		select {
		case <-s.ctx.Done():
			s.end(StateCancelled, "已取消登录")
			return
		case <-timeout.C:
			s.end(StateTimeout, "等待登录超时，已关闭登录窗口")
			return
		case <-s.confirm:
			s.probeAgent()
			s.finalizeAgent()
			return
		case <-tick.C:
		}

		pollCtx, pollCancel := context.WithTimeout(context.Background(), 8*time.Second)
		pageURL, urlErr := s.agent.url(pollCtx)
		cookies, cookieErr := s.agent.cookies(pollCtx)
		pollCancel()
		if urlErr != nil && cookieErr != nil {
			s.end(StateCancelled, "登录窗口已关闭")
			return
		}
		if cookieErr != nil {
			continue
		}
		current := s.spec.authValues(cookies)
		fresh := false
		for name, value := range current {
			if baseline[name] != value {
				fresh = true
			}
		}
		onHome := s.spec.loggedInURL(pageURL)
		if onHome {
			urlHits++
		} else {
			urlHits = 0
		}
		if s.profile.Name == "" && (len(current) > 0 || onHome) && time.Since(lastProbe) >= 2*time.Second {
			s.probeAgent()
			lastProbe = time.Now()
		}
		if authedAt.IsZero() {
			if s.profile.Name == "" && !fresh && urlHits < 3 {
				continue
			}
			authedAt = time.Now()
			s.setStatus(func(st *Status) {
				st.State, st.Message = StateResolving, "已检测到登录，正在读取账号信息"
			})
		}
		elapsed := time.Since(authedAt)
		switch {
		case s.profile.Name != "" && (s.profile.ID != "" || elapsed > 4*time.Second),
			s.profile.ID != "" && elapsed > 8*time.Second,
			elapsed > 20*time.Second:
			s.finalizeAgent()
			return
		case !wentHome && !onHome && elapsed > 5*time.Second && s.spec.HomeURL != "":
			wentHome = true
			navCtx, navCancel := context.WithTimeout(context.Background(), 15*time.Second)
			_ = s.agent.open(navCtx, s.spec.HomeURL)
			navCancel()
		}
	}
}

func (s *session) probeAgent() {
	if s.agent == nil {
		return
	}
	ctx, cancel := context.WithTimeout(context.Background(), 12*time.Second)
	defer cancel()
	pageURL, _ := s.agent.url(ctx)
	if pageURL != "" && !s.spec.onHost(pageURL) && s.spec.Resolve == nil {
		return
	}
	var urls []string
	for _, r := range s.spec.Rules {
		if r.Probe != "" {
			urls = append(urls, r.Probe)
		}
	}
	if len(urls) > 0 && (pageURL == "" || s.spec.onHost(pageURL)) {
		arg, _ := json.Marshal(urls)
		var bodies map[string]string
		if err := s.agent.eval(ctx, fmt.Sprintf(fetchJS, arg), &bodies); err == nil {
			for _, r := range s.spec.Rules {
				if body, ok := bodies[r.Probe]; ok && r.Probe != "" {
					s.profile.merge(r.parse([]byte(body)))
				}
			}
		}
	}
	if s.spec.DOM != "" && (pageURL == "" || s.spec.onHost(pageURL)) {
		var p *Profile
		if err := s.agent.eval(ctx, s.spec.DOM, &p); err == nil && p != nil {
			s.profile.merge(*p)
		}
	}
	if s.spec.Resolve != nil && (s.profile.Name == "" || s.profile.ID == "") {
		if cookies, err := s.agent.cookies(ctx); err == nil {
			s.profile.merge(s.spec.Resolve(ctx, cookies))
		}
	}
}

func (s *session) finalizeAgent() {
	ctx, cancel := context.WithTimeout(context.Background(), 8*time.Second)
	defer cancel()
	cookies, err := s.agent.cookies(ctx)
	if err != nil {
		s.end(StateFailed, "读取登录状态失败: "+err.Error())
		return
	}
	if len(s.spec.authValues(cookies)) == 0 {
		s.end(StateFailed, "未检测到登录状态，请确认已在窗口中完成登录后再试")
		return
	}
	if s.spec.Resolve != nil {
		s.profile.merge(s.spec.Resolve(ctx, cookies))
	}
	s.finalizeWith(cookies)
}

// Status reports the latest login attempt for the account, if there was one.
func (m *Manager) Status(id uuid.UUID) (Status, bool) {
	m.mu.Lock()
	s := m.sessions[id]
	m.mu.Unlock()
	if s == nil {
		return Status{}, false
	}
	return s.status(), true
}

// Confirm records the login now, for when the user has logged in but it was
// not detected automatically. It reports whether a window was waiting.
func (m *Manager) Confirm(id uuid.UUID) bool {
	m.mu.Lock()
	s := m.sessions[id]
	m.mu.Unlock()
	if s == nil || !s.status().Active() {
		return false
	}
	select {
	case s.confirm <- struct{}{}:
	default:
	}
	return true
}

// Cancel closes the login window, if any, and waits for the browser to exit.
func (m *Manager) Cancel(id uuid.UUID) {
	m.mu.Lock()
	s := m.sessions[id]
	m.mu.Unlock()
	if s != nil {
		s.stop()
	}
}

// Discard cancels any login and deletes the account's browser profile.
func (m *Manager) Discard(id uuid.UUID) error {
	m.Cancel(id)
	m.mu.Lock()
	delete(m.sessions, id)
	m.mu.Unlock()
	return os.RemoveAll(m.profileDir(id))
}

// Frame returns a PNG of the remote login window, if this session uses one.
func (m *Manager) Frame(id uuid.UUID) ([]byte, error) {
	m.mu.Lock()
	s := m.sessions[id]
	m.mu.Unlock()
	if s == nil || !s.status().Active() {
		return nil, errors.New("没有正在显示的登录画面")
	}
	if s.agent != nil {
		ctx, cancel := context.WithTimeout(context.Background(), 8*time.Second)
		defer cancel()
		return s.agent.screenshot(ctx)
	}
	if s.proc == nil || !s.proc.remote() {
		return nil, errors.New("没有正在显示的登录画面")
	}
	return captureDisplayPNG(s.proc.displayName())
}

// Input forwards a pointer or keyboard action into the remote login window.
func (m *Manager) Input(id uuid.UUID, ev InputEvent) error {
	m.mu.Lock()
	s := m.sessions[id]
	m.mu.Unlock()
	if s == nil || !s.status().Active() {
		return errors.New("没有正在显示的登录画面")
	}
	if s.agent != nil {
		ctx, cancel := context.WithTimeout(context.Background(), 8*time.Second)
		defer cancel()
		return s.agent.input(ctx, ev)
	}
	if s.proc == nil || !s.proc.remote() {
		return errors.New("没有正在显示的登录画面")
	}
	return sendDisplayInput(s.proc.displayName(), ev)
}

// CloseAll closes every login window; call it on shutdown.
func (m *Manager) CloseAll() {
	m.mu.Lock()
	all := make([]*session, 0, len(m.sessions))
	for _, s := range m.sessions {
		all = append(all, s)
	}
	m.mu.Unlock()
	for _, s := range all {
		s.stop()
	}
}

// sniffed identifies a finished response that one of the spec's rules wants.
type sniffed struct {
	sessionID string
	requestID string
	rule      int
}

type session struct {
	m          *Manager
	accountID  uuid.UUID
	spec       Spec
	proc       *browserProc
	agent      *agentBrowser
	client     *cdp.Client
	bin        string
	profileDir string
	ctx        context.Context
	cancel     context.CancelFunc
	confirm    chan struct{}
	events     chan cdp.Event
	bodies     chan sniffed
	finished   chan struct{}

	wantedMu sync.Mutex
	wanted   map[string]int // "<session>|<request>" -> rule index

	mu sync.Mutex
	st Status

	// Owned by run().
	pages   map[string]string // page target ID -> CDP session ID
	profile Profile
}

func (s *session) status() Status {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.st
}

func (s *session) setStatus(update func(*Status)) {
	s.mu.Lock()
	update(&s.st)
	s.mu.Unlock()
}

func (s *session) end(state State, msg string) {
	s.setStatus(func(st *Status) { st.State, st.Message = state, msg })
}

func (s *session) stop() {
	s.cancel()
	select {
	case <-s.finished:
	case <-time.After(8 * time.Second):
	}
}

func (s *session) call(sessionID, method string, params, out any) error {
	ctx, cancel := context.WithTimeout(s.ctx, 8*time.Second)
	defer cancel()
	return s.client.Call(ctx, sessionID, method, params, out)
}

// onEvent runs on the CDP read loop, so it only filters and forwards.
func (s *session) onEvent(ev cdp.Event) {
	switch ev.Method {
	case "Target.attachedToTarget", "Target.detachedFromTarget":
		select {
		case s.events <- ev:
		default:
		}
	case "Network.responseReceived":
		var p struct {
			RequestID string `json:"requestId"`
			Response  struct {
				URL string `json:"url"`
			} `json:"response"`
		}
		if json.Unmarshal(ev.Params, &p) != nil {
			return
		}
		if i := s.spec.ruleFor(p.Response.URL); i >= 0 {
			s.wantedMu.Lock()
			s.wanted[ev.SessionID+"|"+p.RequestID] = i
			s.wantedMu.Unlock()
		}
	case "Network.loadingFinished":
		var p struct {
			RequestID string `json:"requestId"`
		}
		if json.Unmarshal(ev.Params, &p) != nil {
			return
		}
		key := ev.SessionID + "|" + p.RequestID
		s.wantedMu.Lock()
		rule, ok := s.wanted[key]
		delete(s.wanted, key)
		s.wantedMu.Unlock()
		if ok {
			select {
			case s.bodies <- sniffed{sessionID: ev.SessionID, requestID: p.RequestID, rule: rule}:
			default:
			}
		}
	}
}

func (s *session) handleTargetEvent(ev cdp.Event) {
	var p struct {
		SessionID  string `json:"sessionId"`
		TargetInfo struct {
			TargetID string `json:"targetId"`
			Type     string `json:"type"`
		} `json:"targetInfo"`
	}
	if json.Unmarshal(ev.Params, &p) != nil {
		return
	}
	if ev.Method == "Target.detachedFromTarget" {
		for target, sid := range s.pages {
			if sid == p.SessionID {
				delete(s.pages, target)
			}
		}
		return
	}
	if p.TargetInfo.Type != "page" {
		return
	}
	s.pages[p.TargetInfo.TargetID] = p.SessionID
	_ = s.call(p.SessionID, "Network.enable", nil, nil)
}

func (s *session) readBody(b sniffed) {
	var res struct {
		Body   string `json:"body"`
		Base64 bool   `json:"base64Encoded"`
	}
	// Fails for responses without a body, such as CORS preflights.
	if err := s.call(b.sessionID, "Network.getResponseBody", map[string]any{"requestId": b.requestID}, &res); err != nil {
		return
	}
	body := []byte(res.Body)
	if res.Base64 {
		dec, err := base64.StdEncoding.DecodeString(res.Body)
		if err != nil {
			return
		}
		body = dec
	}
	s.profile.merge(s.spec.Rules[b.rule].parse(body))
}

type pageTarget struct {
	ID  string `json:"targetId"`
	URL string `json:"url"`
}

func (s *session) pageTargets() ([]pageTarget, error) {
	var res struct {
		Infos []struct {
			pageTarget
			Type string `json:"type"`
		} `json:"targetInfos"`
	}
	if err := s.call("", "Target.getTargets", nil, &res); err != nil {
		return nil, err
	}
	var out []pageTarget
	for _, t := range res.Infos {
		if t.Type == "page" && !strings.HasPrefix(t.URL, "devtools://") {
			out = append(out, t.pageTarget)
		}
	}
	return out, nil
}

func (s *session) cookies() ([]chromeCookie, error) {
	var res struct {
		Cookies []chromeCookie `json:"cookies"`
	}
	err := s.call("", "Storage.getCookies", nil, &res)
	return res.Cookies, err
}

func (s *session) evaluate(sessionID, expr string, out any) error {
	var res struct {
		Result struct {
			Value json.RawMessage `json:"value"`
		} `json:"result"`
		Exception json.RawMessage `json:"exceptionDetails"`
	}
	params := map[string]any{"expression": expr, "awaitPromise": true, "returnByValue": true}
	if err := s.call(sessionID, "Runtime.evaluate", params, &res); err != nil {
		return err
	}
	if len(res.Exception) > 0 || len(res.Result.Value) == 0 {
		return errors.New("evaluate: no value")
	}
	return json.Unmarshal(res.Result.Value, out)
}

const fetchJS = `(async (urls) => {
	const out = {};
	for (const u of urls) {
		try {
			const r = await fetch(u, { credentials: 'include' });
			out[u] = (await r.text()).slice(0, 400000);
		} catch (e) {}
	}
	return out;
})(%s)`

// probe asks pages on the platform's own origin who is logged in.
func (s *session) probe(pages []pageTarget) {
	var urls []string
	for _, r := range s.spec.Rules {
		if r.Probe != "" {
			urls = append(urls, r.Probe)
		}
	}
	for _, page := range pages {
		sid := s.pages[page.ID]
		if sid == "" || !s.spec.onHost(page.URL) {
			continue
		}
		if len(urls) > 0 {
			arg, _ := json.Marshal(urls)
			var bodies map[string]string
			if err := s.evaluate(sid, fmt.Sprintf(fetchJS, arg), &bodies); err == nil {
				for _, r := range s.spec.Rules {
					if body, ok := bodies[r.Probe]; ok && r.Probe != "" {
						s.profile.merge(r.parse([]byte(body)))
					}
				}
			}
		}
		if s.spec.DOM != "" {
			var p *Profile
			if err := s.evaluate(sid, s.spec.DOM, &p); err == nil && p != nil {
				s.profile.merge(*p)
			}
		}
		if s.profile.Name != "" && s.profile.ID != "" {
			return
		}
	}
}

func (s *session) focus() {
	if s.agent != nil {
		return
	}
	if s.client == nil {
		activateBrowser()
		return
	}
	pages, err := s.pageTargets()
	if err != nil || len(pages) == 0 {
		return
	}
	_ = s.call("", "Target.activateTarget", map[string]any{"targetId": pages[0].ID}, nil)
}

func (s *session) run() {
	defer close(s.finished)
	defer s.closeBrowser()

	err := s.call("", "Target.setAutoAttach", map[string]any{
		"autoAttach":             true,
		"waitForDebuggerOnStart": false,
		"flatten":                true,
	}, nil)
	if err != nil {
		s.end(StateFailed, "无法接管登录窗口: "+err.Error())
		return
	}

	// A browser started by a background process opens behind other windows.
	s.focus()

	// A profile is reused across logins, so cookies of an earlier session may
	// still be there. Only a new value proves that someone logged in just now.
	baseline := map[string]string{}
	if cookies, err := s.cookies(); err == nil {
		baseline = s.spec.authValues(cookies)
	}

	tick := time.NewTicker(time.Second)
	defer tick.Stop()
	timeout := time.NewTimer(s.m.cfg.Timeout)
	defer timeout.Stop()

	var (
		authedAt  time.Time
		lastProbe time.Time
		urlHits   int
		sawPage   bool
		wentHome  bool
	)
	for {
		select {
		case <-s.ctx.Done():
			s.end(StateCancelled, "已取消登录")
			return
		case <-s.client.Done():
			s.end(StateCancelled, "登录窗口已关闭")
			return
		case <-s.proc.exited:
			s.end(StateCancelled, "登录窗口已关闭")
			return
		case <-timeout.C:
			s.end(StateTimeout, "等待登录超时，已关闭登录窗口")
			return
		case ev := <-s.events:
			s.handleTargetEvent(ev)
			continue
		case b := <-s.bodies:
			s.readBody(b)
			continue
		case <-s.confirm:
			if pages, err := s.pageTargets(); err == nil {
				s.probe(pages)
			}
			s.finalize()
			return
		case <-tick.C:
		}

		pages, err := s.pageTargets()
		if err != nil {
			continue
		}
		if len(pages) == 0 {
			if sawPage {
				s.end(StateCancelled, "登录窗口已关闭")
				return
			}
			continue
		}
		sawPage = true

		cookies, err := s.cookies()
		if err != nil {
			continue
		}
		current := s.spec.authValues(cookies)
		fresh := false
		for name, value := range current {
			if baseline[name] != value {
				fresh = true
			}
		}
		onHome := false
		for _, p := range pages {
			if s.spec.loggedInURL(p.URL) {
				onHome = true
			}
		}
		if onHome {
			urlHits++
		} else {
			urlHits = 0
		}

		// Ask the page who is logged in, but only once something suggests
		// that somebody is, and not more often than every other second.
		if s.profile.Name == "" && (len(current) > 0 || onHome) && time.Since(lastProbe) >= 2*time.Second {
			s.probe(pages)
			lastProbe = time.Now()
		}

		if authedAt.IsZero() {
			// Logged-out visits to a logged-in URL bounce back to the login
			// page at once, so staying there for a few seconds counts.
			if s.profile.Name == "" && !fresh && urlHits < 3 {
				continue
			}
			authedAt = time.Now()
			s.setStatus(func(st *Status) {
				st.State, st.Message = StateResolving, "已检测到登录，正在读取账号信息"
			})
		}

		elapsed := time.Since(authedAt)
		switch {
		case s.profile.Name != "" && (s.profile.ID != "" || elapsed > 4*time.Second),
			s.profile.ID != "" && elapsed > 8*time.Second,
			elapsed > 20*time.Second:
			s.finalize()
			return
		case !wentHome && !onHome && elapsed > 5*time.Second && s.spec.HomeURL != "":
			// The profile usually loads with the platform's home page.
			wentHome = true
			if sid := s.pages[pages[0].ID]; sid != "" {
				_ = s.call(sid, "Page.navigate", map[string]any{"url": s.spec.HomeURL}, nil)
			}
		}
	}
}

// finalize records the login: cookies into the Obscura identity, name and ID
// onto the account.
func (s *session) finalize() {
	cookies, err := s.cookies()
	if err != nil {
		s.end(StateFailed, "读取登录状态失败: "+err.Error())
		return
	}
	s.finalizeWith(cookies)
}

// mergeMeta stores what the platform revealed, keeping earlier values for
// anything it did not reveal this time.
func mergeMeta(raw json.RawMessage, p Profile) json.RawMessage {
	meta := map[string]any{}
	_ = json.Unmarshal(raw, &meta)
	if p.ID != "" {
		meta["platform_uid"] = p.ID
	}
	if p.Name != "" {
		meta["platform_name"] = p.Name
	}
	if p.Avatar != "" {
		meta["avatar_url"] = p.Avatar
	}
	out, err := json.Marshal(meta)
	if err != nil {
		return raw
	}
	return out
}

func (s *session) closeBrowser() {
	if s.agent != nil {
		_ = s.agent.close()
		s.agent = nil
		s.cancel()
		return
	}
	if s.client != nil {
		ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
		_ = s.client.Call(ctx, "", "Browser.close", nil, nil)
		cancel()
		s.client.Close()
	}
	if s.proc != nil {
		select {
		case <-s.proc.exited:
		case <-time.After(4 * time.Second):
			s.proc.kill()
			<-s.proc.exited
		}
		s.proc.releaseDisplay()
	}
	s.cancel()
}

// runNatural drives a login window that has no remote debugging: wait for the
// user to finish, then harvest cookies from the profile.
func (s *session) runNatural() {
	defer close(s.finished)
	defer s.closeBrowser()

	activateBrowser()
	timeout := time.NewTimer(s.m.cfg.Timeout)
	defer timeout.Stop()

	for {
		select {
		case <-s.ctx.Done():
			s.end(StateCancelled, "已取消登录")
			return
		case <-timeout.C:
			s.end(StateTimeout, "等待登录超时，已关闭登录窗口")
			return
		case <-s.proc.exited:
			s.finishNatural(false)
			return
		case <-s.confirm:
			s.finishNatural(true)
			return
		}
	}
}

func (s *session) finishNatural(confirmed bool) {
	s.setStatus(func(st *Status) {
		st.State, st.Message = StateResolving, "正在读取登录状态"
	})
	// The profile must not be locked by the login window.
	if s.proc != nil {
		select {
		case <-s.proc.exited:
		default:
			s.proc.kill()
			select {
			case <-s.proc.exited:
			case <-time.After(6 * time.Second):
			}
		}
	}

	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	cookies, err := harvestCookies(ctx, s.bin, s.profileDir, s.m.cfg.ExtraArgs)
	if err != nil {
		s.end(StateFailed, "读取登录状态失败: "+err.Error())
		return
	}
	auth := s.spec.authValues(cookies)
	if len(auth) == 0 {
		if confirmed {
			s.end(StateFailed, "未检测到登录状态，请确认已在窗口中完成登录后再试")
		} else {
			s.end(StateCancelled, "登录窗口已关闭")
		}
		return
	}
	if s.spec.Resolve != nil {
		s.profile.merge(s.spec.Resolve(ctx, cookies))
	}
	if s.profile.ID == "" {
		s.profile.ID = s.spec.idFromCookies(cookies)
	}
	s.finalizeWith(cookies)
}

// finalizeWith records the login using an already harvested cookie jar.
func (s *session) finalizeWith(cookies []chromeCookie) {
	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()
	log := s.m.cfg.Log.With(zap.String("account", s.accountID.String()))

	if s.profile.ID == "" {
		s.profile.ID = s.spec.idFromCookies(cookies)
	}

	acc, err := s.m.cfg.Store.GetAccount(ctx, s.accountID)
	if err != nil {
		s.end(StateFailed, "账号不存在或已删除")
		return
	}
	s.m.cfg.Obscura.Stop(acc.ObscuraIdentity)
	if err := writeJar(acc.StoragePath, toObscura(cookies)); err != nil {
		log.Error("write cookie jar", zap.Error(err))
		s.end(StateFailed, "保存登录状态失败: "+err.Error())
		return
	}

	resolved := s.profile.Name != "" || s.profile.ID != ""
	switch {
	case s.profile.Name != "":
		acc.DisplayName = s.profile.Name
	case s.profile.ID != "":
		acc.DisplayName = strings.TrimPrefix(s.profile.ID, "@")
	case acc.DisplayName == PlaceholderName:
		acc.DisplayName = s.spec.Label + "账号"
	}
	acc.Meta = mergeMeta(acc.Meta, s.profile)
	now := time.Now()
	acc.Status = models.AccountLoginOK
	acc.LastLoginAt = &now
	if err := s.m.cfg.Store.UpdateAccount(ctx, acc); err != nil {
		log.Error("update account after login", zap.Error(err))
		s.end(StateFailed, "保存账号失败: "+err.Error())
		return
	}

	duplicate := ""
	if s.profile.ID != "" {
		if other, err := s.m.cfg.Store.FindAccountByPlatformUID(ctx, acc.Platform, s.profile.ID, acc.ID); err == nil && other != nil {
			duplicate = other.DisplayName
		}
	}
	log.Info("login recorded", zap.String("platform", string(acc.Platform)),
		zap.Bool("resolved", resolved), zap.Int("cookies", len(cookies)),
		zap.Bool("natural", s.spec.Natural))
	s.setStatus(func(st *Status) {
		st.State = StateSuccess
		st.Message = "登录成功"
		st.Name = acc.DisplayName
		st.PlatformUID = s.profile.ID
		st.NameResolved = resolved
		st.DuplicateOf = duplicate
	})
}
