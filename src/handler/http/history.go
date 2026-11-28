package httpapi

import (
	"context"
	"net/http"
	"strconv"
	"time"

	"github.com/ayushdevani01/shipyard/src/service/auth"
)

func (s *Server) handleEnsureSession(w http.ResponseWriter, r *http.Request) {
	u, ok := auth.UserFromContext(r.Context())
	if !ok {
		writeError(w, 401, "unauthorized")
		return
	}
	session, err := s.cfg.Orchestrator.EnsureProjectSession(r.Context(), u.Sub, u.Aud, r.PathValue("id"))
	if err != nil {
		s.writeOrchestratorError(w, err)
		return
	}
	writeJSON(w, 200, sessionResponse(session))
}

func (s *Server) handleListSessions(w http.ResponseWriter, r *http.Request) {
	u, ok := auth.UserFromContext(r.Context())
	if !ok {
		writeError(w, 401, "unauthorized")
		return
	}
	sessions, err := s.cfg.Orchestrator.ListProjectSessions(r.Context(), u.Sub, u.Aud, r.PathValue("id"))
	if err != nil {
		s.writeOrchestratorError(w, err)
		return
	}
	out := make([]any, 0, len(sessions))
	for i := range sessions {
		out = append(out, sessionResponse(&sessions[i]))
	}
	w.Header().Set("Cache-Control", "no-store")
	writeJSON(w, 200, map[string]any{"sessions": out})
}

func (s *Server) handlePreview(w http.ResponseWriter, r *http.Request) {
	u, ok := auth.UserFromContext(r.Context())
	if !ok {
		writeError(w, 401, "unauthorized")
		return
	}
	if s.cfg.Preview == nil {
		writeError(w, 503, "preview gateway is not configured")
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), 3*time.Minute)
	defer cancel()
	if _, err := s.cfg.Orchestrator.PreparePreview(ctx, u.Sub, u.Aud, r.PathValue("id")); err != nil {
		s.writeOrchestratorError(w, err)
		return
	}
	writeJSON(w, 200, map[string]string{"url": s.cfg.Preview.Issue(u.Sub, u.Aud, r.PathValue("id"))})
}

func (s *Server) handleSessionEvents(w http.ResponseWriter, r *http.Request) {
	u, ok := auth.UserFromContext(r.Context())
	if !ok {
		writeError(w, 401, "unauthorized")
		return
	}
	after, err := strconv.ParseInt(r.URL.Query().Get("after"), 10, 64)
	if r.URL.Query().Get("after") != "" && (err != nil || after < 0) {
		writeError(w, 400, "invalid event cursor")
		return
	}
	limit := 500
	if value := r.URL.Query().Get("limit"); value != "" {
		limit, err = strconv.Atoi(value)
		if err != nil || limit < 1 || limit > 500 {
			writeError(w, 400, "invalid event page size")
			return
		}
	}
	events, running, err := s.cfg.Orchestrator.SessionEventPage(r.Context(), u.Sub, r.PathValue("id"), after, limit)
	if err != nil {
		s.writeStoreError(w, err)
		return
	}
	w.Header().Set("Cache-Control", "no-store")
	writeJSON(w, 200, map[string]any{"events": events, "running": running})
}
