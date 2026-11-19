package httpapi

import (
	"net/http"

	"github.com/ayushdevani01/shipyard/src/service/auth"
)

func (s *Server) registerWebsiteRoutes() {
	s.mux.HandleFunc("GET /v1/projects/{id}/website", s.handleWebsite)
	s.mux.HandleFunc("POST /v1/projects/{id}/website", s.handleWebsite)
	s.mux.HandleFunc("DELETE /v1/projects/{id}/website", s.handleWebsite)
	s.mux.HandleFunc("POST /v1/projects/{id}/website/{version}/activate", s.handleActivateWebsite)
}

func (s *Server) handleWebsite(w http.ResponseWriter, r *http.Request) {
	user, ok := auth.UserFromContext(r.Context())
	if !ok {
		writeError(w, http.StatusUnauthorized, "unauthorized")
		return
	}
	w.Header().Set("Cache-Control", "private, no-store")
	o := s.cfg.Orchestrator
	state, err := o.WebsiteStatus(r.Context(), user.Sub, user.Aud, r.PathValue("id"))
	code := http.StatusOK
	if err == nil {
		switch r.Method {
		case http.MethodPost:
			state, err = o.StartWebsite(r.Context(), user.Sub, user.Aud, r.PathValue("id"))
			code = http.StatusAccepted
		case http.MethodDelete:
			state, err = o.UnpublishWebsite(r.Context(), user.Sub, user.Aud, r.PathValue("id"))
		}
	}
	if err != nil {
		s.writeOrchestratorError(w, err)
		return
	}
	writeJSON(w, code, state)
}

func (s *Server) handleActivateWebsite(w http.ResponseWriter, r *http.Request) {
	user, ok := auth.UserFromContext(r.Context())
	if !ok {
		writeError(w, http.StatusUnauthorized, "unauthorized")
		return
	}
	state, err := s.cfg.Orchestrator.ActivateWebsite(r.Context(), user.Sub, user.Aud, r.PathValue("id"), r.PathValue("version"))
	if err != nil {
		s.writeOrchestratorError(w, err)
		return
	}
	w.Header().Set("Cache-Control", "private, no-store")
	writeJSON(w, http.StatusOK, state)
}
