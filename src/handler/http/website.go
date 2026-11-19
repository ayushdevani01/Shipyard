package httpapi

import (
	"encoding/json"
	"io"
	"net/http"

	"github.com/ayushdevani01/shipyard/src/service/auth"
)

func (s *Server) registerWebsiteRoutes() {
	s.mux.HandleFunc("GET /v1/projects/{id}/website", s.handleWebsite)
	s.mux.HandleFunc("POST /v1/projects/{id}/website", s.handleWebsite)
	s.mux.HandleFunc("DELETE /v1/projects/{id}/website", s.handleWebsite)
	s.mux.HandleFunc("POST /v1/projects/{id}/website/{version}/activate", s.handleActivateWebsite)
	s.mux.HandleFunc("POST /v1/projects/{id}/website/{version}/retry", s.handleRetryWebsite)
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
			if o.LaunchPadProject(r.Context(), user.Sub, user.Aud, r.PathValue("id")) {
				var input websiteInput
				if !decodeWebsite(w, r, &input) {
					return
				}
				state, err = o.StartLaunchPad(r.Context(), user.Sub, user.Aud, r.PathValue("id"), input.OperationID, input.RepositoryID, "")
			} else {
				state, err = o.StartWebsite(r.Context(), user.Sub, user.Aud, r.PathValue("id"))
			}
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

type websiteInput struct {
	RepositoryID int64  `json:"repositoryId"`
	OperationID  string `json:"operationId"`
}

func decodeWebsite(w http.ResponseWriter, r *http.Request, input *websiteInput) bool {
	decoder := json.NewDecoder(http.MaxBytesReader(w, r.Body, 4096))
	decoder.DisallowUnknownFields()
	if decoder.Decode(input) != nil || decoder.Decode(&struct{}{}) != io.EOF {
		writeError(w, 400, "Invalid publishing request")
		return false
	}
	return true
}
func (s *Server) handleRetryWebsite(w http.ResponseWriter, r *http.Request) {
	user, ok := auth.UserFromContext(r.Context())
	if !ok {
		writeError(w, 401, "unauthorized")
		return
	}
	if _, err := s.cfg.Orchestrator.GetProject(r.Context(), user.Sub, user.Aud, r.PathValue("id")); err != nil {
		s.writeOrchestratorError(w, err)
		return
	}
	var input websiteInput
	if !decodeWebsite(w, r, &input) {
		return
	}
	status, err := s.cfg.Orchestrator.StartLaunchPad(r.Context(), user.Sub, user.Aud, r.PathValue("id"), input.OperationID, input.RepositoryID, r.PathValue("version"))
	if err != nil {
		s.writeOrchestratorError(w, err)
		return
	}
	w.Header().Set("Cache-Control", "private, no-store")
	writeJSON(w, 202, status)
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
