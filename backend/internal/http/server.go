package httpapi

import (
	"encoding/json"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/go-chi/chi/v5/middleware"
	"github.com/go-chi/cors"
	"go.uber.org/zap"

	"media-hub/internal/db"
	"media-hub/internal/harness"
	"media-hub/internal/login"
	"media-hub/internal/modelcatalog"
	"media-hub/internal/notify"
	"media-hub/internal/obscura"
	"media-hub/internal/platforms"
	"media-hub/internal/version"
)

type Server struct {
	Store             *db.Store
	Obscura           *obscura.Manager
	Login             *login.Manager
	Registry          *platforms.Registry
	Notifier          *notify.Notifier
	Feishu            *notify.Feishu
	UploadDir         string
	Log               *zap.Logger
	HeroUIAgentAPIKey string
	HeroUIAgentID     string
	Catalog           *modelcatalog.Store
	Harness           *harness.Supervisor
	FrontendDir       string
	Root              string
}

func (s *Server) Router() http.Handler {
	r := chi.NewRouter()
	r.Use(middleware.RequestID)
	r.Use(middleware.RealIP)
	r.Use(middleware.Recoverer)
	r.Use(func(next http.Handler) http.Handler {
		timed := middleware.Timeout(120 * time.Second)(next)
		return http.HandlerFunc(func(w http.ResponseWriter, req *http.Request) {
			if strings.HasSuffix(req.URL.Path, "/events") || strings.HasPrefix(req.URL.Path, "/dsh") {
				next.ServeHTTP(w, req)
				return
			}
			timed.ServeHTTP(w, req)
		})
	})
	r.Use(cors.Handler(cors.Options{
		AllowedOrigins: []string{"http://localhost:5173", "http://127.0.0.1:5173", "http://localhost:5174", "http://127.0.0.1:5174", "*"},
		AllowedMethods: []string{"GET", "POST", "PUT", "PATCH", "DELETE", "OPTIONS"},
		AllowedHeaders: []string{
			"Accept", "Authorization", "Content-Type",
			"X-Account-ID", "Idempotency-Key", "If-Match", "Last-Event-ID", "X-Request-Id",
		},
		AllowCredentials: true,
	}))

	r.Get("/api/health", func(w http.ResponseWriter, _ *http.Request) {
		writeJSON(w, http.StatusOK, map[string]any{
			"ok":      true,
			"time":    time.Now(),
			"version": version.Read(s.Root),
		})
	})
	r.Get("/api/version", s.handleVersion)
	r.Get("/api/platforms", s.handleListPlatforms)

	r.Route("/api/accounts", func(r chi.Router) {
		r.Get("/", s.handleListAccounts)
		r.Post("/", s.handleCreateAccount)
		r.Post("/stats/refresh", s.handleRefreshAllAccountStats)
		r.Get("/{id}", s.handleGetAccount)
		r.Patch("/{id}", s.handleUpdateAccount)
		r.Delete("/{id}", s.handleDeleteAccount)
		r.Put("/{id}/credentials", s.handlePutCredentials)
		r.Get("/{id}/credentials", s.handleGetCredentials)
		r.Post("/{id}/session/start", s.handleStartSession)
		r.Post("/{id}/session/stop", s.handleStopSession)
		r.Post("/{id}/login/open", s.handleOpenLogin)
		r.Get("/{id}/login/status", s.handleLoginStatus)
		r.Get("/{id}/login/frame", s.handleLoginFrame)
		r.Post("/{id}/login/input", s.handleLoginInput)
		r.Post("/{id}/login/confirm", s.handleLoginConfirm)
		r.Post("/{id}/login/cancel", s.handleLoginCancel)
		r.Post("/{id}/login/check", s.handleLoginCheck)
		r.Post("/{id}/stats/refresh", s.handleRefreshAccountStats)
	})

	r.Route("/api/posts", func(r chi.Router) {
		r.Get("/", s.handleListPosts)
		r.Post("/", s.handleCreatePost)
		r.Get("/{id}", s.handleGetPost)
		r.Put("/{id}", s.handleUpdatePost)
		r.Delete("/{id}", s.handleDeletePost)
	})

	r.Route("/api/publish-tasks", func(r chi.Router) {
		r.Get("/", s.handleListPublishTasks)
		r.Post("/", s.handleCreatePublishTask)
		r.Post("/{id}/retry", s.handleRetryPublishTask)
		r.Post("/{id}/cancel", s.handleCancelPublishTask)
	})

	r.Route("/api/metrics", func(r chi.Router) {
		r.Get("/", s.handleListMetrics)
		r.Post("/collect", s.handleCollectMetrics)
	})

	r.Post("/api/uploads", s.handleUpload)
	r.Post("/api/heroui-agent/auth-token", s.handleHeroUIAgentAuthToken)

	r.Route("/api/settings", func(r chi.Router) {
		r.Get("/feishu", s.handleGetFeishuSettings)
		r.Put("/feishu", s.handlePutFeishuSettings)
		r.Post("/feishu/test", s.handleTestFeishu)
		r.Post("/feishu/chats", s.handleListFeishuChats)
		r.Get("/models", s.handleListModels)
		r.Post("/models/discover", s.handleDiscoverModels)
		r.Post("/models", s.handleCreateModel)
		r.Put("/models/{id}", s.handleUpdateModel)
		r.Post("/models/{id}/disable", s.handleDisableModel)
		r.Post("/models/{id}/enable", s.handleEnableModel)
		r.Post("/models/{id}/test", s.handleTestModel)
		r.Delete("/models/{id}", s.handleDeleteModel)
	})

	r.Get("/api/studio/bootstrap", s.handleStudioBootstrap)
	r.Get("/api/studio/staff", s.handleStudioStaff)
	r.Put("/api/studio/staff/accounts/{id}/positioning", s.handleStudioAccountPositioning)
	r.Post("/api/studio/staff/templates", s.handleStudioCreateTemplate)
	r.Post("/api/studio/staff/hire", s.handleStudioHireStaff)
	r.Put("/api/studio/staff/hires/{id}", s.handleStudioRenameHire)
	r.Delete("/api/studio/staff/hires/{id}", s.handleStudioDeleteHire)
	r.Post("/api/studio/staff/hires/{id}/skills", s.handleStudioHireSkill)
	r.Post("/api/studio/staff/hires/{id}/skills/market", s.handleStudioInjectMarketSkill)
	r.Delete("/api/studio/staff/hires/{id}/skills/{skillId}", s.handleStudioRemoveHireSkill)
	r.Post("/api/studio/staff/hires/{id}/memory", s.handleStudioHireMemory)
	r.Post("/api/studio/staff/hires/{id}/mcp", s.handleStudioHireMCP)
	r.Get("/api/studio/skills", s.handleStudioSkills)
	r.Post("/api/studio/skills/upload", s.handleStudioUploadSkill)
	r.Post("/api/studio/skills/git", s.handleStudioGitSkill)
	r.Put("/api/studio/skills/{id}", s.handleStudioRenameSkill)
	r.Delete("/api/studio/skills/{id}", s.handleStudioDeleteSkill)
	r.Get("/api/studio/schedules", s.handleStudioSchedules)
	r.Post("/api/studio/content/sync", s.handleStudioContentSync)
	if s.Harness != nil && s.Harness.Enabled() {
		r.Handle("/dsh", s.Harness.Proxy())
		r.Handle("/dsh/*", s.Harness.Proxy())
	}

	s.mountSPA(r)
	return r
}

func (s *Server) mountSPA(r chi.Router) {
	if strings.TrimSpace(s.FrontendDir) == "" {
		return
	}
	index := filepath.Join(s.FrontendDir, "index.html")
	if _, err := os.Stat(index); err != nil {
		return
	}
	files := http.FileServer(http.Dir(s.FrontendDir))
	r.NotFound(func(w http.ResponseWriter, req *http.Request) {
		if strings.HasPrefix(req.URL.Path, "/api") || strings.HasPrefix(req.URL.Path, "/dsh") {
			http.NotFound(w, req)
			return
		}
		clean := filepath.Clean("/" + req.URL.Path)
		full := filepath.Join(s.FrontendDir, clean)
		if rel, err := filepath.Rel(s.FrontendDir, full); err != nil || strings.HasPrefix(rel, "..") {
			http.NotFound(w, req)
			return
		}
		if info, err := os.Stat(full); err == nil && !info.IsDir() {
			files.ServeHTTP(w, req)
			return
		}
		http.ServeFile(w, req, index)
	})
}

func (s *Server) handleVersion(w http.ResponseWriter, _ *http.Request) {
	writeJSON(w, http.StatusOK, map[string]any{
		"version":   version.Read(s.Root),
		"changelog": version.Changelog(s.Root),
	})
}

func writeJSON(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(v)
}

func writeErr(w http.ResponseWriter, status int, err error) {
	writeJSON(w, status, map[string]string{"error": err.Error()})
}

func decodeJSON(r *http.Request, dst any) error {
	defer r.Body.Close()
	dec := json.NewDecoder(r.Body)
	dec.DisallowUnknownFields()
	return dec.Decode(dst)
}
