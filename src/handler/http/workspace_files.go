package httpapi

import (
	"encoding/json"
	"net/http"

	shipyardv1 "github.com/ayushdevani01/shipyard/gen/shipyard/v1"
	"github.com/ayushdevani01/shipyard/src/service/auth"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
)

func (s *Server) registerWorkspaceFileRoutes() {
	s.mux.HandleFunc("GET /v1/projects/{id}/files", s.handleWorkspaceFiles)
	s.mux.HandleFunc("GET /v1/projects/{id}/file", s.handleWorkspaceFiles)
	s.mux.HandleFunc("PUT /v1/projects/{id}/file", s.handleWorkspaceFiles)
	s.mux.HandleFunc("POST /v1/projects/{id}/workspace-action", s.handleWorkspaceFiles)
}

func (s *Server) handleWorkspaceFiles(w http.ResponseWriter, r *http.Request) {
	user, ok := auth.UserFromContext(r.Context())
	if !ok {
		writeError(w, http.StatusUnauthorized, "unauthorized")
		return
	}
	req := &shipyardv1.WorkspaceFilesRequest{Action: "read", Path: r.URL.Query().Get("path")}
	if r.Pattern == "GET /v1/projects/{id}/files" {
		req.Action = "list"
	}
	if r.Method == http.MethodPut {
		var body struct {
			Content  string `json:"content"`
			Revision string `json:"revision"`
		}
		decoder := json.NewDecoder(http.MaxBytesReader(w, r.Body, 7<<20))
		decoder.DisallowUnknownFields()
		if err := decoder.Decode(&body); err != nil {
			writeError(w, http.StatusBadRequest, "invalid file content")
			return
		}
		req.Action, req.Content, req.Revision = "write", body.Content, body.Revision
	}
	if r.Method == http.MethodPost {
		var body struct {
			Action   string `json:"action"`
			Path     string `json:"path"`
			Name     string `json:"name"`
			Revision string `json:"revision"`
		}
		if err := decodeJSON(r, &body); err != nil {
			writeError(w, http.StatusBadRequest, "invalid workspace action")
			return
		}
		switch body.Action {
		case "create", "rename", "delete", "build", "test", "stop-preview":
			req.Action, req.Path, req.Content, req.Revision = body.Action, body.Path, body.Name, body.Revision
		default:
			writeError(w, http.StatusBadRequest, "unsupported workspace action")
			return
		}
	}
	result, err := s.cfg.Orchestrator.WorkspaceFiles(r.Context(), user.Sub, user.Aud, r.PathValue("id"), req)
	if err != nil {
		switch status.Code(err) {
		case codes.InvalidArgument:
			writeError(w, http.StatusBadRequest, status.Convert(err).Message())
		case codes.PermissionDenied:
			writeError(w, http.StatusForbidden, "file is not editable")
		case codes.NotFound:
			writeError(w, http.StatusNotFound, "file not found")
		case codes.Aborted:
			writeError(w, http.StatusConflict, status.Convert(err).Message())
		case codes.AlreadyExists:
			writeError(w, http.StatusConflict, status.Convert(err).Message())
		case codes.Unavailable, codes.DeadlineExceeded, codes.FailedPrecondition:
			writeError(w, http.StatusServiceUnavailable, "workspace unavailable")
		default:
			s.writeOrchestratorError(w, err)
		}
		return
	}
	if req.Action == "list" {
		entries := make([]map[string]any, 0, len(result.GetEntries()))
		for _, entry := range result.GetEntries() {
			entries = append(entries, map[string]any{"path": entry.GetPath(), "kind": entry.GetKind(), "size": entry.GetSize()})
		}
		writeJSON(w, http.StatusOK, map[string]any{"entries": entries, "truncated": result.GetTruncated()})
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"path": result.GetPath(), "content": result.GetContent(), "revision": result.GetRevision()})
}
