package httpapi

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"time"

	"github.com/ayushdevani01/shipyard/src/repo"
	"github.com/ayushdevani01/shipyard/src/service/auth"
	"github.com/ayushdevani01/shipyard/src/service/orch"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
)

func (s *Server) registerAgentRoutes() {
	s.mux.HandleFunc("GET /v1/projects/{id}/agent/options", s.handleAgentOptions)
	s.mux.HandleFunc("POST /v1/projects/{id}/agent/action", s.handleAgentAction)
}

func (s *Server) handleAgentOptions(w http.ResponseWriter, r *http.Request) {
	payload, _ := json.Marshal(map[string]string{"chatID": r.URL.Query().Get("chatID")})
	s.handleAgentControl(w, r, "options", payload)
}

func (s *Server) handleAgentAction(w http.ResponseWriter, r *http.Request) {
	if _, ok := auth.UserFromContext(r.Context()); !ok {
		writeError(w, http.StatusUnauthorized, "unauthorized")
		return
	}
	var body struct {
		Action  string          `json:"action"`
		Payload json.RawMessage `json:"payload"`
	}
	decoder := json.NewDecoder(http.MaxBytesReader(w, r.Body, 64<<10))
	decoder.DisallowUnknownFields()
	err := decoder.Decode(&body)
	if err != nil {
		var tooLarge *http.MaxBytesError
		if errors.As(err, &tooLarge) {
			writeError(w, http.StatusRequestEntityTooLarge, "agent action is too large")
		} else {
			writeError(w, http.StatusBadRequest, "invalid agent action")
		}
		return
	}
	if err := decoder.Decode(new(any)); err != io.EOF {
		writeError(w, http.StatusBadRequest, "invalid agent action")
		return
	}
	switch body.Action {
	case "permission.reply", "question.reply", "question.reject", "session.sync", "session.interrupt", "subagent.read":
	default:
		writeError(w, http.StatusBadRequest, "unsupported agent action")
		return
	}
	payload := bytes.TrimSpace(body.Payload)
	if len(payload) < 2 || payload[0] != '{' || payload[len(payload)-1] != '}' {
		writeError(w, http.StatusBadRequest, "agent action payload must be an object")
		return
	}
	s.handleAgentControl(w, r, body.Action, payload)
}

func (s *Server) handleAgentControl(w http.ResponseWriter, r *http.Request, action string, payload json.RawMessage) {
	user, ok := auth.UserFromContext(r.Context())
	if !ok {
		writeError(w, http.StatusUnauthorized, "unauthorized")
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), 25*time.Second)
	defer cancel()
	response, err := s.cfg.Orchestrator.AgentControl(ctx, user.Sub, user.Aud, r.PathValue("id"), action, payload)
	if err != nil {
		s.writeAgentControlError(w, err)
		return
	}
	if len(response) > 2<<20 || !json.Valid(response) {
		writeError(w, http.StatusBadGateway, "invalid agent response")
		return
	}
	writeJSON(w, http.StatusOK, response)
}

func (s *Server) writeAgentControlError(w http.ResponseWriter, err error) {
	switch {
	case errors.Is(err, repo.ErrNotFound):
		writeError(w, http.StatusNotFound, "not found")
	case errors.Is(err, orch.ErrInvalidInput):
		writeError(w, http.StatusBadRequest, "invalid agent action")
	case errors.Is(err, orch.ErrNotRunning):
		writeError(w, http.StatusConflict, "project is not running")
	case errors.Is(err, context.DeadlineExceeded), status.Code(err) == codes.DeadlineExceeded:
		writeError(w, http.StatusGatewayTimeout, "agent request timed out")
	case status.Code(err) == codes.PermissionDenied:
		writeError(w, http.StatusForbidden, "agent request denied")
	case status.Code(err) == codes.InvalidArgument:
		writeError(w, http.StatusBadRequest, "invalid agent action")
	case status.Code(err) == codes.NotFound:
		writeError(w, http.StatusNotFound, "agent request no longer exists")
	case status.Code(err) == codes.FailedPrecondition:
		writeError(w, http.StatusConflict, "agent is unavailable or the request is no longer active")
	case status.Code(err) == codes.Unavailable:
		writeError(w, http.StatusServiceUnavailable, "agent unavailable")
	default:
		writeError(w, http.StatusBadGateway, "agent request failed")
	}
}
