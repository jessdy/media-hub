package httpapi

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"time"
)

type herouiAuthRequest struct {
	AnonymousID string `json:"anonymousId"`
	AgentID     string `json:"agentId"`
}

func (s *Server) handleHeroUIAgentAuthToken(w http.ResponseWriter, r *http.Request) {
	if s.HeroUIAgentAPIKey == "" || s.HeroUIAgentID == "" {
		writeJSON(w, http.StatusServiceUnavailable, map[string]string{
			"error": "HeroUI Agent is not configured on the server",
			"code":  "not_configured",
		})
		return
	}

	var req herouiAuthRequest
	if err := decodeJSON(r, &req); err != nil {
		writeErr(w, http.StatusBadRequest, err)
		return
	}
	if req.AnonymousID == "" || req.AgentID == "" {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "anonymousId and agentId required"})
		return
	}
	if req.AgentID != s.HeroUIAgentID {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "Invalid agent"})
		return
	}

	payload := map[string]any{
		"anonymousId": req.AnonymousID,
		"identity": map[string]string{
			"id":   req.AnonymousID,
			"type": "anonymous",
		},
	}
	body, _ := json.Marshal(payload)
	url := fmt.Sprintf("https://api.heroui.pro/v1/agents/%s/auth-tokens", req.AgentID)
	upstream, err := http.NewRequestWithContext(r.Context(), http.MethodPost, url, bytes.NewReader(body))
	if err != nil {
		writeErr(w, http.StatusInternalServerError, err)
		return
	}
	upstream.Header.Set("Content-Type", "application/json")
	upstream.Header.Set("X-HeroUI-Agent-Key", s.HeroUIAgentAPIKey)

	client := &http.Client{Timeout: 20 * time.Second}
	resp, err := client.Do(upstream)
	if err != nil {
		writeErr(w, http.StatusBadGateway, err)
		return
	}
	defer resp.Body.Close()
	respBody, _ := io.ReadAll(resp.Body)

	w.Header().Set("Content-Type", "application/json")
	w.Header().Set("Cache-Control", "no-store")
	w.WriteHeader(resp.StatusCode)
	_, _ = w.Write(respBody)
}
