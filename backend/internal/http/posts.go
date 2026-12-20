package httpapi

import (
	"encoding/json"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"
	"go.uber.org/zap"

	"media-hub/internal/models"
)

func (s *Server) syncStudioContent(r *http.Request) {
	if s.Harness == nil || !s.Harness.Enabled() {
		return
	}
	if err := s.Harness.SyncPublishedContent(r.Context()); err != nil && s.Log != nil {
		s.Log.Warn("dsh content sync", zap.Error(err))
	}
}

func (s *Server) handleListPosts(w http.ResponseWriter, r *http.Request) {
	s.syncStudioContent(r)
	list, err := s.Store.ListPosts(r.Context())
	if err != nil {
		writeErr(w, http.StatusInternalServerError, err)
		return
	}
	if list == nil {
		list = []models.Post{}
	}
	writeJSON(w, http.StatusOK, list)
}

func (s *Server) handleCreatePost(w http.ResponseWriter, r *http.Request) {
	var p models.Post
	if err := decodeJSON(r, &p); err != nil {
		writeErr(w, http.StatusBadRequest, err)
		return
	}
	if p.Status == "" {
		p.Status = models.PostDraft
	}
	if err := s.Store.CreatePost(r.Context(), &p); err != nil {
		writeErr(w, http.StatusInternalServerError, err)
		return
	}
	writeJSON(w, http.StatusCreated, p)
}

func (s *Server) handleGetPost(w http.ResponseWriter, r *http.Request) {
	id, err := uuid.Parse(chi.URLParam(r, "id"))
	if err != nil {
		writeErr(w, http.StatusBadRequest, err)
		return
	}
	p, err := s.Store.GetPost(r.Context(), id)
	if err != nil {
		writeErr(w, http.StatusNotFound, err)
		return
	}
	writeJSON(w, http.StatusOK, p)
}

func (s *Server) handleUpdatePost(w http.ResponseWriter, r *http.Request) {
	id, err := uuid.Parse(chi.URLParam(r, "id"))
	if err != nil {
		writeErr(w, http.StatusBadRequest, err)
		return
	}
	existing, err := s.Store.GetPost(r.Context(), id)
	if err != nil {
		writeErr(w, http.StatusNotFound, err)
		return
	}
	var p models.Post
	if err := decodeJSON(r, &p); err != nil {
		writeErr(w, http.StatusBadRequest, err)
		return
	}
	p.ID = existing.ID
	if p.MediaPaths == nil {
		p.MediaPaths = existing.MediaPaths
	}
	if p.PlatformFields == nil {
		p.PlatformFields = existing.PlatformFields
	}
	if p.Status == "" {
		p.Status = existing.Status
	}
	if err := s.Store.UpdatePost(r.Context(), &p); err != nil {
		writeErr(w, http.StatusInternalServerError, err)
		return
	}
	writeJSON(w, http.StatusOK, p)
}

func (s *Server) handleDeletePost(w http.ResponseWriter, r *http.Request) {
	id, err := uuid.Parse(chi.URLParam(r, "id"))
	if err != nil {
		writeErr(w, http.StatusBadRequest, err)
		return
	}
	if err := s.Store.DeletePost(r.Context(), id); err != nil {
		writeErr(w, http.StatusInternalServerError, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

type createTaskReq struct {
	PostID      uuid.UUID `json:"post_id"`
	AccountID   uuid.UUID `json:"account_id"`
	ScheduledAt time.Time `json:"scheduled_at"`
}

func (s *Server) handleListPublishTasks(w http.ResponseWriter, r *http.Request) {
	s.syncStudioContent(r)
	list, err := s.Store.ListPublishTasks(r.Context())
	if err != nil {
		writeErr(w, http.StatusInternalServerError, err)
		return
	}
	if list == nil {
		list = []models.PublishTask{}
	}
	writeJSON(w, http.StatusOK, list)
}

func (s *Server) handleCreatePublishTask(w http.ResponseWriter, r *http.Request) {
	var req createTaskReq
	if err := decodeJSON(r, &req); err != nil {
		writeErr(w, http.StatusBadRequest, err)
		return
	}
	if req.ScheduledAt.IsZero() {
		req.ScheduledAt = time.Now()
	}
	t := &models.PublishTask{
		PostID:      req.PostID,
		AccountID:   req.AccountID,
		ScheduledAt: req.ScheduledAt,
		Status:      models.TaskPending,
	}
	if err := s.Store.CreatePublishTask(r.Context(), t); err != nil {
		writeErr(w, http.StatusInternalServerError, err)
		return
	}
	writeJSON(w, http.StatusCreated, t)
}

func (s *Server) handleRetryPublishTask(w http.ResponseWriter, r *http.Request) {
	id, err := uuid.Parse(chi.URLParam(r, "id"))
	if err != nil {
		writeErr(w, http.StatusBadRequest, err)
		return
	}
	t, err := s.Store.GetPublishTask(r.Context(), id)
	if err != nil {
		writeErr(w, http.StatusNotFound, err)
		return
	}
	t.Status = models.TaskPending
	t.Error = nil
	t.StartedAt = nil
	t.FinishedAt = nil
	t.ScheduledAt = time.Now()
	if err := s.Store.UpdatePublishTask(r.Context(), t); err != nil {
		writeErr(w, http.StatusInternalServerError, err)
		return
	}
	// also reset scheduled_at via raw
	_, _ = s.Store.Pool.Exec(r.Context(), `UPDATE publish_tasks SET scheduled_at=now(), status='pending', error=NULL, started_at=NULL, finished_at=NULL, updated_at=now() WHERE id=$1`, id)
	writeJSON(w, http.StatusOK, map[string]string{"ok": "true"})
}

func (s *Server) handleCancelPublishTask(w http.ResponseWriter, r *http.Request) {
	id, err := uuid.Parse(chi.URLParam(r, "id"))
	if err != nil {
		writeErr(w, http.StatusBadRequest, err)
		return
	}
	t, err := s.Store.GetPublishTask(r.Context(), id)
	if err != nil {
		writeErr(w, http.StatusNotFound, err)
		return
	}
	t.Status = models.TaskCancelled
	now := time.Now()
	t.FinishedAt = &now
	if err := s.Store.UpdatePublishTask(r.Context(), t); err != nil {
		writeErr(w, http.StatusInternalServerError, err)
		return
	}
	writeJSON(w, http.StatusOK, t)
}

func (s *Server) handleListMetrics(w http.ResponseWriter, r *http.Request) {
	var accountID *uuid.UUID
	if v := r.URL.Query().Get("account_id"); v != "" {
		id, err := uuid.Parse(v)
		if err != nil {
			writeErr(w, http.StatusBadRequest, err)
			return
		}
		accountID = &id
	}
	var from, to *time.Time
	if v := r.URL.Query().Get("from"); v != "" {
		t, err := time.Parse("2006-01-02", v)
		if err == nil {
			from = &t
		}
	}
	if v := r.URL.Query().Get("to"); v != "" {
		t, err := time.Parse("2006-01-02", v)
		if err == nil {
			to = &t
		}
	}
	s.syncStudioContent(r)
	list, err := s.Store.ListMetrics(r.Context(), accountID, from, to)
	if err != nil {
		writeErr(w, http.StatusInternalServerError, err)
		return
	}
	if list == nil {
		list = []models.MetricsSnapshot{}
	}
	s.overlayPublishCounts(r, list)
	writeJSON(w, http.StatusOK, list)
}

func (s *Server) overlayPublishCounts(r *http.Request, list []models.MetricsSnapshot) {
	if s.Store == nil {
		return
	}
	accounts, err := s.Store.ListAccounts(r.Context(), "")
	if err != nil {
		return
	}
	tz := map[string]string{}
	for _, acc := range accounts {
		tz[acc.ID.String()] = acc.Timezone
	}
	for i := range list {
		if list[i].PostID != nil {
			continue
		}
		n, err := s.Store.CountSuccessfulPublishesOnDay(r.Context(), list[i].AccountID, list[i].MetricDate, tz[list[i].AccountID.String()])
		if err == nil && n > list[i].PostsNew {
			list[i].PostsNew = n
		}
	}
}

func (s *Server) handleCollectMetrics(w http.ResponseWriter, r *http.Request) {
	var body struct {
		AccountID *uuid.UUID `json:"account_id"`
	}
	_ = json.NewDecoder(r.Body).Decode(&body)
	payload := map[string]any{}
	if body.AccountID != nil {
		payload["account_id"] = body.AccountID.String()
	}
	id, err := s.Store.EnqueueJob(r.Context(), "collect_metrics", payload, time.Now())
	if err != nil {
		writeErr(w, http.StatusInternalServerError, err)
		return
	}
	writeJSON(w, http.StatusAccepted, map[string]any{"job_id": id})
}

func (s *Server) handleUpload(w http.ResponseWriter, r *http.Request) {
	if err := r.ParseMultipartForm(64 << 20); err != nil {
		writeErr(w, http.StatusBadRequest, err)
		return
	}
	file, hdr, err := r.FormFile("file")
	if err != nil {
		writeErr(w, http.StatusBadRequest, err)
		return
	}
	defer file.Close()
	_ = os.MkdirAll(s.UploadDir, 0o755)
	name := uuid.New().String() + "_" + filepath.Base(hdr.Filename)
	dst := filepath.Join(s.UploadDir, name)
	out, err := os.Create(dst)
	if err != nil {
		writeErr(w, http.StatusInternalServerError, err)
		return
	}
	defer out.Close()
	if _, err := io.Copy(out, file); err != nil {
		writeErr(w, http.StatusInternalServerError, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]string{"path": dst, "name": name})
}
