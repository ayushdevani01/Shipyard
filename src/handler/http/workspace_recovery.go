package httpapi

import (
	"mime"
	"net/http"

	"github.com/ayushdevani01/shipyard/src/service/auth"
)

func (s *Server) registerWorkspaceRecoveryRoutes() {
	s.mux.HandleFunc("GET /v1/projects/{id}/export.zip", s.handleWorkspaceZIP)
	s.mux.HandleFunc("GET /v1/projects/{id}/checkpoints", s.handleCheckpoints)
	s.mux.HandleFunc("POST /v1/projects/{id}/checkpoints", s.handleCheckpoints)
	s.mux.HandleFunc("POST /v1/projects/{id}/checkpoints/{checkpoint}/restore", s.handleRestoreCheckpoint)
}

func (s *Server) handleWorkspaceZIP(w http.ResponseWriter, r *http.Request) {
	user, ok := auth.UserFromContext(r.Context())
	if !ok {
		writeError(w, http.StatusUnauthorized, "unauthorized")
		return
	}
	slug, data, err := s.cfg.Orchestrator.WorkspaceZIP(r.Context(), user.Sub, user.Aud, r.PathValue("id"))
	if err != nil {
		s.writeOrchestratorError(w, err)
		return
	}
	w.Header().Set("Cache-Control", "private, no-store")
	w.Header().Set("Content-Type", "application/zip")
	w.Header().Set("Content-Disposition", mime.FormatMediaType("attachment", map[string]string{"filename": slug + ".zip"}))
	_, _ = w.Write(data)
}

func (s *Server) handleCheckpoints(w http.ResponseWriter, r *http.Request) {
	user, ok := auth.UserFromContext(r.Context())
	if !ok {
		writeError(w, http.StatusUnauthorized, "unauthorized")
		return
	}
	if r.Method == http.MethodPost {
		point, err := s.cfg.Orchestrator.CaptureCheckpoint(r.Context(), user.Sub, user.Aud, r.PathValue("id"))
		if err != nil {
			s.writeOrchestratorError(w, err)
			return
		}
		writeJSON(w, http.StatusCreated, point)
		return
	}
	points, err := s.cfg.Orchestrator.Checkpoints(r.Context(), user.Sub, user.Aud, r.PathValue("id"))
	if err != nil {
		s.writeOrchestratorError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"checkpoints": points})
}

func (s *Server) handleRestoreCheckpoint(w http.ResponseWriter, r *http.Request) {
	user, ok := auth.UserFromContext(r.Context())
	if !ok {
		writeError(w, http.StatusUnauthorized, "unauthorized")
		return
	}
	point, err := s.cfg.Orchestrator.RestoreCheckpoint(r.Context(), user.Sub, user.Aud, r.PathValue("id"), r.PathValue("checkpoint"))
	if err != nil {
		s.writeOrchestratorError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"undo": point})
}
