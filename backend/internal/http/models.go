package httpapi

import (
	"context"
	"net/http"

	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"
	"go.uber.org/zap"

	"media-hub/internal/modelcatalog"
)

func (s *Server) modelStore() *modelcatalog.Store {
	if s.Catalog != nil {
		return s.Catalog
	}
	return modelcatalog.NewStore(s.Store.Pool)
}

func (s *Server) syncHarness() {
	if s.Harness == nil {
		return
	}
	if err := s.Harness.SyncNow(context.Background()); err != nil && s.Log != nil {
		s.Log.Warn("dsh catalog sync", zap.Error(err))
	}
}

func (s *Server) handleListModels(w http.ResponseWriter, r *http.Request) {
	list, err := s.modelStore().ListStoredModels(r.Context(), true)
	if err != nil {
		writeErr(w, http.StatusInternalServerError, err)
		return
	}
	out := make([]modelcatalog.StoredModel, 0, len(list))
	for _, item := range list {
		if item.Kind == "http" {
			out = append(out, item)
		}
	}
	writeJSON(w, http.StatusOK, out)
}

func (s *Server) handleDiscoverModels(w http.ResponseWriter, r *http.Request) {
	var in modelcatalog.DiscoverInput
	if err := decodeJSON(r, &in); err != nil {
		writeErr(w, http.StatusBadRequest, err)
		return
	}
	list, err := s.modelStore().DiscoverModels(r.Context(), in)
	if err != nil {
		writeModelErr(w, err)
		return
	}
	writeJSON(w, http.StatusOK, list)
}

func (s *Server) handleCreateModel(w http.ResponseWriter, r *http.Request) {
	var in modelcatalog.ModelInput
	if err := decodeJSON(r, &in); err != nil {
		writeErr(w, http.StatusBadRequest, err)
		return
	}
	in.Kind = "http"
	item, err := s.modelStore().CreateStoredModel(r.Context(), in)
	if err != nil {
		writeModelErr(w, err)
		return
	}
	s.syncHarness()
	writeJSON(w, http.StatusCreated, item)
}

func (s *Server) handleUpdateModel(w http.ResponseWriter, r *http.Request) {
	id, err := uuid.Parse(chi.URLParam(r, "id"))
	if err != nil {
		writeErr(w, http.StatusBadRequest, errString("模型 ID 无效"))
		return
	}
	var in modelcatalog.ModelInput
	if err := decodeJSON(r, &in); err != nil {
		writeErr(w, http.StatusBadRequest, err)
		return
	}
	in.Kind = "http"
	item, err := s.modelStore().UpdateStoredModel(r.Context(), id, in)
	if err != nil {
		writeModelErr(w, err)
		return
	}
	s.syncHarness()
	writeJSON(w, http.StatusOK, item)
}

func (s *Server) handleDisableModel(w http.ResponseWriter, r *http.Request) {
	id, err := uuid.Parse(chi.URLParam(r, "id"))
	if err != nil {
		writeErr(w, http.StatusBadRequest, errString("模型 ID 无效"))
		return
	}
	if err := s.modelStore().DisableStoredModel(r.Context(), id); err != nil {
		writeModelErr(w, err)
		return
	}
	s.syncHarness()
	writeJSON(w, http.StatusOK, map[string]any{"ok": true})
}

func (s *Server) handleDeleteModel(w http.ResponseWriter, r *http.Request) {
	id, err := uuid.Parse(chi.URLParam(r, "id"))
	if err != nil {
		writeErr(w, http.StatusBadRequest, errString("模型 ID 无效"))
		return
	}
	if err := s.modelStore().DeleteStoredModel(r.Context(), id); err != nil {
		writeModelErr(w, err)
		return
	}
	s.syncHarness()
	writeJSON(w, http.StatusOK, map[string]any{"ok": true})
}

func (s *Server) handleEnableModel(w http.ResponseWriter, r *http.Request) {
	id, err := uuid.Parse(chi.URLParam(r, "id"))
	if err != nil {
		writeErr(w, http.StatusBadRequest, errString("模型 ID 无效"))
		return
	}
	if err := s.modelStore().EnableStoredModel(r.Context(), id); err != nil {
		writeModelErr(w, err)
		return
	}
	s.syncHarness()
	writeJSON(w, http.StatusOK, map[string]any{"ok": true})
}

func (s *Server) handleTestModel(w http.ResponseWriter, r *http.Request) {
	id, err := uuid.Parse(chi.URLParam(r, "id"))
	if err != nil {
		writeErr(w, http.StatusBadRequest, errString("模型 ID 无效"))
		return
	}
	item, err := s.modelStore().GetStoredModel(r.Context(), id)
	if err != nil {
		writeModelErr(w, err)
		return
	}
	if err := modelcatalog.TestStoredModel(r.Context(), item); err != nil {
		writeErr(w, http.StatusBadGateway, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"ok": true})
}

func writeModelErr(w http.ResponseWriter, err error) {
	if de := modelcatalog.AsError(err); de != nil {
		writeErr(w, de.HTTP, errString(de.Message))
		return
	}
	writeErr(w, http.StatusInternalServerError, err)
}
