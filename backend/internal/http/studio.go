package httpapi

import (
	"context"
	"io"
	"net/http"

	"github.com/go-chi/chi/v5"
	"go.uber.org/zap"

	"media-hub/internal/harness"
)

func (s *Server) syncStudioAccounts() {
	if s.Harness == nil {
		return
	}
	if err := s.Harness.SyncAccounts(context.Background()); err != nil && s.Log != nil {
		s.Log.Warn("dsh account workspace sync", zap.Error(err))
	}
}

func (s *Server) handleStudioStaff(w http.ResponseWriter, r *http.Request) {
	if s.Harness == nil || !s.Harness.Enabled() {
		writeErr(w, http.StatusServiceUnavailable, errString("工作室未启用"))
		return
	}
	market, err := s.Harness.StaffMarket()
	if err != nil {
		writeErr(w, http.StatusInternalServerError, err)
		return
	}
	writeJSON(w, http.StatusOK, market)
}

func (s *Server) handleStudioAccountPositioning(w http.ResponseWriter, r *http.Request) {
	if !s.studioReady(w) {
		return
	}
	var req struct {
		Positioning string `json:"positioning"`
	}
	if err := decodeJSON(r, &req); err != nil {
		writeErr(w, http.StatusBadRequest, errString("创作定位参数无效"))
		return
	}
	account, err := s.Harness.SaveAccountPositioning(chi.URLParam(r, "id"), req.Positioning)
	if err != nil {
		writeErr(w, http.StatusBadRequest, err)
		return
	}
	writeJSON(w, http.StatusOK, account)
}

func (s *Server) handleStudioCreateTemplate(w http.ResponseWriter, r *http.Request) {
	if !s.studioReady(w) {
		return
	}
	var req harness.CustomTemplateInput
	if err := decodeJSON(r, &req); err != nil {
		writeErr(w, http.StatusBadRequest, errString("模板参数无效"))
		return
	}
	template, err := s.Harness.CreateCustomTemplate(req)
	if err != nil {
		writeErr(w, http.StatusBadRequest, err)
		return
	}
	writeJSON(w, http.StatusOK, template)
}

func (s *Server) handleStudioRenameHire(w http.ResponseWriter, r *http.Request) {
	if !s.studioReady(w) {
		return
	}
	var req struct {
		Name string `json:"name"`
	}
	if err := decodeJSON(r, &req); err != nil {
		writeErr(w, http.StatusBadRequest, errString("员工名字无效"))
		return
	}
	hire, err := s.Harness.RenameHire(chi.URLParam(r, "id"), req.Name)
	if err != nil {
		writeErr(w, http.StatusBadRequest, err)
		return
	}
	writeJSON(w, http.StatusOK, hire)
}

func (s *Server) handleStudioHireStaff(w http.ResponseWriter, r *http.Request) {
	if !s.studioReady(w) {
		return
	}
	var req struct {
		TemplateID string `json:"templateId"`
		AccountID  string `json:"accountId"`
	}
	if err := decodeJSON(r, &req); err != nil {
		writeErr(w, http.StatusBadRequest, errString("雇佣参数无效"))
		return
	}
	hire, err := s.Harness.HireStaff(req.TemplateID, req.AccountID)
	if err != nil {
		writeErr(w, http.StatusBadRequest, err)
		return
	}
	writeJSON(w, http.StatusOK, hire)
}

func (s *Server) handleStudioDeleteHire(w http.ResponseWriter, r *http.Request) {
	if !s.studioReady(w) {
		return
	}
	if err := s.Harness.DeleteHire(chi.URLParam(r, "id")); err != nil {
		writeErr(w, http.StatusBadRequest, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"ok": true})
}

func (s *Server) handleStudioHireSkill(w http.ResponseWriter, r *http.Request) {
	if !s.studioReady(w) {
		return
	}
	var req struct {
		ID          string `json:"id"`
		Name        string `json:"name"`
		Description string `json:"description"`
		Body        string `json:"body"`
	}
	if err := decodeJSON(r, &req); err != nil {
		writeErr(w, http.StatusBadRequest, errString("技能参数无效"))
		return
	}
	hire, err := s.Harness.AddHireSkill(chi.URLParam(r, "id"), req.ID, req.Name, req.Description, req.Body)
	if err != nil {
		writeErr(w, http.StatusBadRequest, err)
		return
	}
	writeJSON(w, http.StatusOK, hire)
}

func (s *Server) handleStudioInjectMarketSkill(w http.ResponseWriter, r *http.Request) {
	if !s.studioReady(w) {
		return
	}
	var req struct {
		SkillID string `json:"skillId"`
	}
	if err := decodeJSON(r, &req); err != nil {
		writeErr(w, http.StatusBadRequest, errString("技能参数无效"))
		return
	}
	hire, err := s.Harness.InjectMarketSkillToHire(chi.URLParam(r, "id"), req.SkillID)
	if err != nil {
		writeErr(w, http.StatusBadRequest, err)
		return
	}
	writeJSON(w, http.StatusOK, hire)
}

func (s *Server) handleStudioRemoveHireSkill(w http.ResponseWriter, r *http.Request) {
	if !s.studioReady(w) {
		return
	}
	hire, err := s.Harness.RemoveHireSkill(chi.URLParam(r, "id"), chi.URLParam(r, "skillId"))
	if err != nil {
		writeErr(w, http.StatusBadRequest, err)
		return
	}
	writeJSON(w, http.StatusOK, hire)
}

func (s *Server) handleStudioHireMemory(w http.ResponseWriter, r *http.Request) {
	if !s.studioReady(w) {
		return
	}
	var req struct {
		Note string `json:"note"`
	}
	if err := decodeJSON(r, &req); err != nil {
		writeErr(w, http.StatusBadRequest, errString("记忆参数无效"))
		return
	}
	hire, err := s.Harness.InjectHireMemory(chi.URLParam(r, "id"), req.Note)
	if err != nil {
		writeErr(w, http.StatusBadRequest, err)
		return
	}
	writeJSON(w, http.StatusOK, hire)
}

func (s *Server) handleStudioHireMCP(w http.ResponseWriter, r *http.Request) {
	if !s.studioReady(w) {
		return
	}
	var req harness.StaffMCP
	if err := decodeJSON(r, &req); err != nil {
		writeErr(w, http.StatusBadRequest, errString("MCP 参数无效"))
		return
	}
	hire, err := s.Harness.ConnectHireMCP(chi.URLParam(r, "id"), req)
	if err != nil {
		writeErr(w, http.StatusBadRequest, err)
		return
	}
	writeJSON(w, http.StatusOK, hire)
}

func (s *Server) studioReady(w http.ResponseWriter) bool {
	if s.Harness == nil || !s.Harness.Enabled() {
		writeErr(w, http.StatusServiceUnavailable, errString("工作室未启用"))
		return false
	}
	return true
}

func (s *Server) handleStudioSchedules(w http.ResponseWriter, r *http.Request) {
	if s.Harness == nil || !s.Harness.Enabled() {
		writeJSON(w, http.StatusOK, []harness.DSHSchedule{})
		return
	}
	list, err := s.Harness.ListStudioSchedules()
	if err != nil {
		writeErr(w, http.StatusInternalServerError, err)
		return
	}
	if list == nil {
		list = []harness.DSHSchedule{}
	}
	writeJSON(w, http.StatusOK, list)
}

func (s *Server) handleStudioContentSync(w http.ResponseWriter, r *http.Request) {
	if !s.studioReady(w) {
		return
	}
	if err := s.Harness.SyncPublishedContent(r.Context()); err != nil {
		writeErr(w, http.StatusInternalServerError, err)
		return
	}
	items, err := s.Harness.DiscoverStudioContent()
	if err != nil {
		writeErr(w, http.StatusInternalServerError, err)
		return
	}
	published := 0
	for _, item := range items {
		if item.Published {
			published++
		}
	}
	writeJSON(w, http.StatusOK, map[string]any{"ok": true, "items": len(items), "published": published})
}

func (s *Server) handleStudioSkills(w http.ResponseWriter, r *http.Request) {
	if !s.studioReady(w) {
		return
	}
	market, err := s.Harness.SkillMarket(r.URL.Query().Get("accountId"))
	if err != nil {
		writeErr(w, http.StatusBadRequest, err)
		return
	}
	writeJSON(w, http.StatusOK, market)
}

func (s *Server) handleStudioUploadSkill(w http.ResponseWriter, r *http.Request) {
	if !s.studioReady(w) {
		return
	}
	if err := r.ParseMultipartForm(32 << 20); err != nil {
		writeErr(w, http.StatusBadRequest, errString("技能包无效"))
		return
	}
	file, hdr, err := r.FormFile("file")
	if err != nil {
		writeErr(w, http.StatusBadRequest, errString("请上传技能包"))
		return
	}
	defer file.Close()
	raw, err := io.ReadAll(io.LimitReader(file, 32<<20+1))
	if err != nil {
		writeErr(w, http.StatusBadRequest, errString("读取技能包失败"))
		return
	}
	installed, err := s.Harness.InstallSkillArchive(r.FormValue("accountId"), hdr.Filename, raw)
	if err != nil {
		writeErr(w, http.StatusBadRequest, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"skills": installed})
}

func (s *Server) handleStudioGitSkill(w http.ResponseWriter, r *http.Request) {
	if !s.studioReady(w) {
		return
	}
	var req struct {
		AccountID string `json:"accountId"`
		URL       string `json:"url"`
	}
	if err := decodeJSON(r, &req); err != nil {
		writeErr(w, http.StatusBadRequest, errString("Git 地址无效"))
		return
	}
	installed, err := s.Harness.InstallSkillGit(r.Context(), req.AccountID, req.URL)
	if err != nil {
		writeErr(w, http.StatusBadRequest, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"skills": installed})
}

func (s *Server) handleStudioRenameSkill(w http.ResponseWriter, r *http.Request) {
	if !s.studioReady(w) {
		return
	}
	var req struct {
		Name string `json:"name"`
	}
	if err := decodeJSON(r, &req); err != nil {
		writeErr(w, http.StatusBadRequest, errString("技能名字无效"))
		return
	}
	skill, err := s.Harness.RenameSkill(chi.URLParam(r, "id"), req.Name)
	if err != nil {
		writeErr(w, http.StatusBadRequest, err)
		return
	}
	writeJSON(w, http.StatusOK, skill)
}

func (s *Server) handleStudioDeleteSkill(w http.ResponseWriter, r *http.Request) {
	if !s.studioReady(w) {
		return
	}
	if err := s.Harness.DeleteAccountSkill(r.URL.Query().Get("accountId"), chi.URLParam(r, "id")); err != nil {
		writeErr(w, http.StatusBadRequest, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"ok": true})
}

func (s *Server) handleStudioBootstrap(w http.ResponseWriter, r *http.Request) {
	if s.Harness == nil || !s.Harness.Enabled() {
		writeErr(w, http.StatusServiceUnavailable, errString("工作室未启用"))
		return
	}
	payload, err := s.Harness.Bootstrap()
	if err != nil {
		writeErr(w, http.StatusServiceUnavailable, err)
		return
	}
	writeJSON(w, http.StatusOK, payload)
}
