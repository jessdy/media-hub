package main

import (
	"context"
	"net/http"
	"os"
	"os/signal"
	"path/filepath"
	"syscall"
	"time"

	"go.uber.org/zap"

	"media-hub/internal/config"
	"media-hub/internal/db"
	"media-hub/internal/harness"
	httpapi "media-hub/internal/http"
	"media-hub/internal/login"
	"media-hub/internal/modelcatalog"
	"media-hub/internal/notify"
	"media-hub/internal/obscura"
	"media-hub/internal/platforms"
	"media-hub/internal/platforms/baijiahao"
	"media-hub/internal/platforms/toutiao"
	"media-hub/internal/platforms/wechat_mp"
	"media-hub/internal/platforms/x"
	"media-hub/internal/platforms/xhs"
	"media-hub/internal/worker"
)

func main() {
	log, _ := zap.NewProduction()
	defer log.Sync()

	root := findRoot()
	cfg, err := config.Load(root)
	if err != nil {
		log.Fatal("config", zap.Error(err))
	}
	if err := cfg.ValidateDSH(); err != nil {
		log.Fatal("dsh config", zap.Error(err))
	}
	_ = os.MkdirAll(cfg.UploadDir, 0o755)
	_ = os.MkdirAll(cfg.ObscuraIdentitiesDir, 0o700)

	ctx := context.Background()

	if err := db.Migrate(cfg.DatabaseURL); err != nil {
		log.Fatal("migrate", zap.Error(err), zap.String("url", redactDSN(cfg.DatabaseURL)))
	}
	pool, err := db.Connect(ctx, cfg.DatabaseURL)
	if err != nil {
		log.Fatal("db", zap.Error(err))
	}
	defer pool.Close()

	store := db.NewStore(pool)
	obs := obscura.NewManager(cfg.ObscuraPath, cfg.ObscuraIdentitiesDir, log)
	defer obs.StopAll()

	reg := platforms.NewRegistry(
		xhs.New(),
		wechat_mp.New(),
		baijiahao.New(),
		toutiao.New(),
		x.New(),
	)

	logins := login.NewManager(login.Config{
		Store:       store,
		Obscura:     obs,
		Log:         log,
		ProfilesDir: filepath.Join(cfg.DataDir, "login-profiles"),
		BrowserPath: cfg.LoginBrowserPath,
	})
	defer logins.CloseAll()

	feishuClient := notify.NewFeishu()
	notifier := &notify.Notifier{Settings: store, Feishu: feishuClient, Log: log}
	catalog := modelcatalog.NewStore(pool)
	studio := &harness.Supervisor{Cfg: cfg, Catalog: catalog, Accounts: store, Notify: notifier, Log: log}

	srv := &httpapi.Server{
		Store:             store,
		Obscura:           obs,
		Login:             logins,
		Registry:          reg,
		Notifier:          notifier,
		Feishu:            feishuClient,
		UploadDir:         cfg.UploadDir,
		Log:               log,
		HeroUIAgentAPIKey: cfg.HeroUIAgentAPIKey,
		HeroUIAgentID:     cfg.HeroUIAgentID,
		Catalog:           catalog,
		Harness:           studio,
		FrontendDir:       filepath.Join(root, "frontend", "dist"),
		Root:              root,
	}

	wctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	go (&worker.Worker{
		Store:    store,
		Obscura:  obs,
		Registry: reg,
		Notify:   notifier,
		Log:      log,
	}).Run(wctx)

	if cfg.DSHEnabled {
		if err := studio.Start(ctx); err != nil {
			log.Fatal("dsh", zap.Error(err))
		}
		defer studio.Stop()
	}

	httpServer := &http.Server{
		Addr:              cfg.HTTPAddr,
		Handler:           srv.Router(),
		ReadHeaderTimeout: 10 * time.Second,
	}

	go func() {
		log.Info("listening", zap.String("addr", cfg.HTTPAddr))
		if err := httpServer.ListenAndServe(); err != nil && err != http.ErrServerClosed {
			log.Fatal("http", zap.Error(err))
		}
	}()

	ch := make(chan os.Signal, 1)
	signal.Notify(ch, syscall.SIGINT, syscall.SIGTERM)
	<-ch
	cancel()
	shutdownCtx, c := context.WithTimeout(context.Background(), 10*time.Second)
	defer c()
	_ = httpServer.Shutdown(shutdownCtx)
}

func findRoot() string {
	wd, _ := os.Getwd()
	candidates := []string{wd, filepath.Join(wd, ".."), filepath.Join(wd, "../..")}
	for _, c := range candidates {
		if _, err := os.Stat(filepath.Join(c, ".env")); err == nil {
			abs, _ := filepath.Abs(c)
			return abs
		}
		if _, err := os.Stat(filepath.Join(c, ".env.example")); err == nil {
			abs, _ := filepath.Abs(c)
			return abs
		}
		if _, err := os.Stat(filepath.Join(c, "VERSION")); err == nil {
			abs, _ := filepath.Abs(c)
			return abs
		}
	}
	abs, _ := filepath.Abs(wd)
	return abs
}

func redactDSN(s string) string {
	return s
}
