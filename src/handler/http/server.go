package httpapi

import (
	"context"
	"errors"
	"io"
	"net/http"
	"strconv"
	"time"

	"github.com/gorilla/websocket"

	"github.com/ayushdevani01/shipyard/src/repo"
	"github.com/ayushdevani01/shipyard/src/service/auth"
	githubapp "github.com/ayushdevani01/shipyard/src/service/github"
	"github.com/ayushdevani01/shipyard/src/service/orch"
	"github.com/ayushdevani01/shipyard/src/service/preview"
	"github.com/ayushdevani01/shipyard/src/service/ratelimit"
	"github.com/ayushdevani01/shipyard/src/service/stream"
)

// WS keepalive: detect half-open browser connections.
const (
	wsPongWait   = 60 * time.Second
	wsPingPeriod = (wsPongWait * 9) / 10
	wsReadLimit  = 64 << 10 // client→CP frames are ignored; keep small
)

// Config wires the HTTP API server.
type Config struct {
	Orchestrator *orch.Orchestrator
	Auth         *auth.Verifier
	Limiter      ratelimit.Limiter
	GitHubAuth   *auth.GitHubAuth
	GitHubAccess *githubapp.Access
	Preview      *preview.Gateway
	Profiles     repo.ProfileStore
}

// Server is the control-plane HTTP API.
type Server struct {
	cfg Config
	mux *http.ServeMux
	up  websocket.Upgrader
}

// NewServer builds route handlers and middleware chain.
func NewServer(cfg Config) http.Handler {
	s := &Server{
		cfg: cfg,
		mux: http.NewServeMux(),
		up: websocket.Upgrader{
			CheckOrigin: func(_ *http.Request) bool { return true },
		},
	}
	s.routes()
	if cfg.GitHubAuth != nil {
		s.up.CheckOrigin = func(r *http.Request) bool {
			return r.Header.Get("Origin") == "" || r.Header.Get("Origin") == cfg.GitHubAuth.AppOrigin()
		}
	}

	var h http.Handler = s.mux
	if cfg.Limiter != nil {
		h = ratelimit.Middleware(cfg.Limiter)(h)
	}
	if cfg.GitHubAuth != nil {
		h = cfg.GitHubAuth.Middleware(h)
	} else if cfg.Auth != nil {
		h = auth.Middleware(cfg.Auth)(h)
	}
	if cfg.GitHubAuth != nil {
		h = corsForOrigin(h, cfg.GitHubAuth.AppOrigin())
	} else {
		h = CORSMiddleware(h)
	}
	// Model inference uses a turn-scoped capability instead of a browser cookie.
	root := http.NewServeMux()
	root.HandleFunc("POST /v1/model-relay/{provider}/{path...}", func(w http.ResponseWriter, r *http.Request) {
		cfg.Orchestrator.ServeModelRelay(w, r, r.PathValue("provider"), r.PathValue("path"))
	})
	root.HandleFunc("POST /v1/internal/launchpad/checkout", cfg.Orchestrator.ServeLaunchPadCheckout)
	root.HandleFunc("GET /v1/templates/{id}/preview", s.handleTemplatePreview)
	root.Handle("/", h)
	return root
}

func (s *Server) routes() {
	s.registerAgentRoutes()
	s.registerWorkspaceFileRoutes()
	s.registerWorkspaceRecoveryRoutes()
	s.registerWebsiteRoutes()
	if s.cfg.Profiles != nil {
		s.mux.HandleFunc("GET /v1/settings/profile", s.handleProfile)
		s.mux.HandleFunc("PUT /v1/settings/profile", s.handleProfile)
	}
	if s.cfg.GitHubAuth != nil {
		s.cfg.GitHubAuth.Register(s.mux)
	}
	if s.cfg.GitHubAccess != nil {
		s.cfg.GitHubAccess.Register(s.mux)
	}
	s.mux.HandleFunc("GET /health", s.handleHealth)
	s.mux.HandleFunc("GET /v1/templates", s.handleListTemplates)
	s.mux.HandleFunc("POST /v1/templates", s.handleListTemplates)

	s.mux.HandleFunc("POST /v1/projects", s.handleCreateProject)
	s.mux.HandleFunc("GET /v1/projects", s.handleListProjects)
	s.mux.HandleFunc("GET /v1/projects/{id}", s.handleGetProject)

	s.mux.HandleFunc("POST /v1/projects/{id}/start", s.handleStartProject)
	s.mux.HandleFunc("POST /v1/projects/{id}/suspend", s.handleSuspendProject)
	s.mux.HandleFunc("POST /v1/projects/{id}/resume", s.handleResumeProject)
	s.mux.HandleFunc("POST /v1/projects/{id}/terminate", s.handleTerminateProject)
	s.mux.HandleFunc("POST /v1/projects/{id}/sessions", s.handleCreateSession)
	s.mux.HandleFunc("GET /v1/projects/{id}/sessions", s.handleListSessions)
	s.mux.HandleFunc("PUT /v1/projects/{id}/session", s.handleEnsureSession)
	s.mux.HandleFunc("POST /v1/projects/{id}/preview", s.handlePreview)
	s.mux.HandleFunc("GET /v1/sessions/{id}/events", s.handleSessionEvents)
	s.mux.HandleFunc("POST /v1/projects/{id}/deploy", s.handleDeployProject)
	s.mux.HandleFunc("GET /v1/projects/{id}/deploy", s.handleGetDeployStatus)
	s.mux.HandleFunc("DELETE /v1/projects/{id}/deploy", s.handleUndeployProject)
	// The old browser-supplied installation-ID endpoints are intentionally retired.
	for _, route := range []string{"POST /v1/projects/{id}/github/push", "POST /v1/projects/{id}/github/connect"} {
		s.mux.HandleFunc(route, func(w http.ResponseWriter, _ *http.Request) {
			writeError(w, http.StatusGone, "Use the selected-repository GitHub authorization flow.")
		})
	}

	s.mux.HandleFunc("POST /v1/sessions/{id}/prompt", s.handlePrompt)
	s.mux.HandleFunc("POST /v1/sessions/{id}/abort", s.handleAbort)
	s.mux.HandleFunc("GET /v1/sessions/{id}/ws", s.handleSessionWS)

	s.mux.HandleFunc("PUT /v1/settings/keys", s.handleUpdateSettingsKeys)
	s.mux.HandleFunc("GET /v1/settings/keys", s.handleGetSettingsKeys)
	s.mux.HandleFunc("POST /v1/github/webhook", s.handleGitHubWebhook)
}

func (s *Server) handleHealth(w http.ResponseWriter, _ *http.Request) {
	writeJSON(w, http.StatusOK, map[string]any{"ok": true})
}

func (s *Server) handleListTemplates(w http.ResponseWriter, _ *http.Request) {
	origin := ""
	if s.cfg.Preview != nil {
		origin = s.cfg.Preview.BaseURL
	}
	writeJSON(w, http.StatusOK, map[string]any{"templates": s.cfg.Orchestrator.LiveTemplateCatalog(origin)})
}

func (s *Server) handleTemplatePreview(w http.ResponseWriter, r *http.Request) {
	name, ok := s.cfg.Orchestrator.TemplatePreviewPath(r.PathValue("id"))
	if !ok {
		http.NotFound(w, r)
		return
	}
	w.Header().Set("Cache-Control", "public, max-age=3600")
	http.ServeFile(w, r, name)
}

func (s *Server) handleCreateProject(w http.ResponseWriter, r *http.Request) {
	user, ok := auth.UserFromContext(r.Context())
	if !ok {
		writeError(w, http.StatusUnauthorized, "unauthorized")
		return
	}

	var body struct {
		Name         string `json:"name"`
		Slug         string `json:"slug"`
		Template     string `json:"template"`
		DesignPreset string `json:"designPreset"`
	}
	if err := decodeJSON(r, &body); err != nil {
		writeError(w, http.StatusBadRequest, "invalid json")
		return
	}

	p, err := s.cfg.Orchestrator.CreateProject(r.Context(), user.Sub, user.Aud, orch.CreateProjectInput{
		Name: body.Name, Slug: body.Slug, Template: body.Template, DesignPreset: body.DesignPreset,
	})
	if err != nil {
		s.writeOrchestratorError(w, err)
		return
	}
	writeJSON(w, http.StatusCreated, projectResponse(p))
}

func (s *Server) handleListProjects(w http.ResponseWriter, r *http.Request) {
	user, ok := auth.UserFromContext(r.Context())
	if !ok {
		writeError(w, http.StatusUnauthorized, "unauthorized")
		return
	}
	projects, err := s.cfg.Orchestrator.ListProjects(r.Context(), user.Sub, user.Aud)
	if err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	out := make([]map[string]any, 0, len(projects))
	for i := range projects {
		out = append(out, projectResponse(&projects[i]))
	}
	writeJSON(w, http.StatusOK, map[string]any{"projects": out})
}

func (s *Server) handleGetProject(w http.ResponseWriter, r *http.Request) {
	user, ok := auth.UserFromContext(r.Context())
	if !ok {
		writeError(w, http.StatusUnauthorized, "unauthorized")
		return
	}
	key := r.PathValue("id")
	p, err := s.cfg.Orchestrator.GetProject(r.Context(), user.Sub, user.Aud, key)
	if err != nil && errors.Is(err, repo.ErrNotFound) {
		// Path may be a slug; always resolve under the authenticated ownerSub+aud.
		p, err = s.cfg.Orchestrator.GetProjectBySlug(r.Context(), user.Sub, user.Aud, key)
	}
	if err != nil {
		s.writeStoreError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, projectResponse(p))
}

func (s *Server) handleStartProject(w http.ResponseWriter, r *http.Request) {
	s.handleProjectAction(w, r, func(ctx context.Context, user auth.User, id string) (*repo.Project, error) {
		return s.cfg.Orchestrator.StartProject(ctx, user.Sub, user.Aud, id)
	})
}

func (s *Server) handleSuspendProject(w http.ResponseWriter, r *http.Request) {
	s.handleProjectAction(w, r, func(ctx context.Context, user auth.User, id string) (*repo.Project, error) {
		return s.cfg.Orchestrator.SuspendProject(ctx, user.Sub, user.Aud, id)
	})
}

func (s *Server) handleResumeProject(w http.ResponseWriter, r *http.Request) {
	s.handleProjectAction(w, r, func(ctx context.Context, user auth.User, id string) (*repo.Project, error) {
		return s.cfg.Orchestrator.ResumeProject(ctx, user.Sub, user.Aud, id)
	})
}

func (s *Server) handleTerminateProject(w http.ResponseWriter, r *http.Request) {
	s.handleProjectAction(w, r, func(ctx context.Context, user auth.User, id string) (*repo.Project, error) {
		return s.cfg.Orchestrator.TerminateProject(ctx, user.Sub, user.Aud, id)
	})
}

type projectAction func(ctx context.Context, user auth.User, id string) (*repo.Project, error)

func (s *Server) handleProjectAction(w http.ResponseWriter, r *http.Request, fn projectAction) {
	user, ok := auth.UserFromContext(r.Context())
	if !ok {
		writeError(w, http.StatusUnauthorized, "unauthorized")
		return
	}
	p, err := fn(r.Context(), user, r.PathValue("id"))
	if err != nil {
		s.writeOrchestratorError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, projectResponse(p))
}

func (s *Server) handleCreateSession(w http.ResponseWriter, r *http.Request) {
	user, ok := auth.UserFromContext(r.Context())
	if !ok {
		writeError(w, http.StatusUnauthorized, "unauthorized")
		return
	}
	sess, err := s.cfg.Orchestrator.CreateSession(r.Context(), user.Sub, user.Aud, r.PathValue("id"))
	if err != nil {
		s.writeStoreError(w, err)
		return
	}
	writeJSON(w, http.StatusCreated, sessionResponse(sess))
}

func (s *Server) handlePrompt(w http.ResponseWriter, r *http.Request) {
	user, ok := auth.UserFromContext(r.Context())
	if !ok {
		writeError(w, http.StatusUnauthorized, "unauthorized")
		return
	}

	var body orch.PromptInput
	if err := decodeJSON(r, &body); err != nil {
		writeError(w, http.StatusBadRequest, "invalid json")
		return
	}

	if err := s.cfg.Orchestrator.Prompt(r.Context(), user.Sub, r.PathValue("id"), body); err != nil {
		s.writeOrchestratorError(w, err)
		return
	}
	writeJSON(w, http.StatusAccepted, map[string]string{"status": "accepted"})
}

func (s *Server) handleAbort(w http.ResponseWriter, r *http.Request) {
	user, ok := auth.UserFromContext(r.Context())
	if !ok {
		writeError(w, http.StatusUnauthorized, "unauthorized")
		return
	}

	var body struct {
		Reason string `json:"reason"`
	}
	if r.Body != nil && r.ContentLength != 0 {
		if err := decodeJSON(r, &body); err != nil && !errors.Is(err, io.EOF) {
			writeError(w, http.StatusBadRequest, "invalid json")
			return
		}
	}

	if err := s.cfg.Orchestrator.Abort(r.Context(), user.Sub, r.PathValue("id"), body.Reason); err != nil {
		s.writeOrchestratorError(w, err)
		return
	}
	writeJSON(w, http.StatusAccepted, map[string]string{"status": "aborted"})
}

func (s *Server) handleSessionWS(w http.ResponseWriter, r *http.Request) {
	user, ok := auth.UserFromContext(r.Context())
	if !ok {
		writeError(w, http.StatusUnauthorized, "unauthorized")
		return
	}

	sessionID := r.PathValue("id")
	after, cursorErr := strconv.ParseInt(r.URL.Query().Get("after"), 10, 64)
	if r.URL.Query().Get("after") != "" && (cursorErr != nil || after < 0) {
		writeError(w, 400, "invalid event cursor")
		return
	}
	if _, err := s.cfg.Orchestrator.GetSession(r.Context(), user.Sub, sessionID); err != nil {
		s.writeStoreError(w, err)
		return
	}

	hub := s.cfg.Orchestrator.Hub()
	if hub == nil {
		writeError(w, http.StatusInternalServerError, "stream hub unavailable")
		return
	}

	conn, err := s.up.Upgrade(w, r, nil)
	if err != nil {
		return
	}

	// Browser←CP: multiplex stream.Event JSON ({type,payload,ts}).
	// Browser→CP prompts use POST /v1/sessions/{id}/prompt; WS reads only
	// detect disconnect (client frames are ignored).
	writer := stream.NewWSWriter(conn)
	history := &historyWriter{writer: writer, cursor: after, load: func(cursor int64) ([]repo.SessionEvent, error) {
		return s.cfg.Orchestrator.SessionEvents(r.Context(), user.Sub, sessionID, cursor)
	}}
	history.mu.Lock()
	hub.Subscribe(sessionID, history)
	replayErr := history.replay()
	history.mu.Unlock()
	if replayErr != nil {
		hub.Unsubscribe(sessionID, history)
		_ = writer.Close()
		return
	}

	pingDone := make(chan struct{})
	defer func() {
		hub.Unsubscribe(sessionID, history)
		close(pingDone)
		_ = writer.Close()
	}()

	conn.SetReadLimit(wsReadLimit)
	_ = conn.SetReadDeadline(time.Now().Add(wsPongWait))
	conn.SetPongHandler(func(string) error {
		_ = conn.SetReadDeadline(time.Now().Add(wsPongWait))
		return nil
	})

	go s.wsPingLoop(writer, pingDone)

	for {
		if _, _, readErr := conn.ReadMessage(); readErr != nil {
			break
		}
	}
}

func (s *Server) wsPingLoop(writer *stream.WSWriter, done <-chan struct{}) {
	ticker := time.NewTicker(wsPingPeriod)
	defer ticker.Stop()
	for {
		select {
		case <-done:
			return
		case <-ticker.C:
			if err := writer.Ping(); err != nil {
				_ = writer.Close()
				return
			}
		}
	}
}

func (s *Server) handleGetSettingsKeys(w http.ResponseWriter, r *http.Request) {
	user, ok := auth.UserFromContext(r.Context())
	if !ok {
		writeError(w, http.StatusUnauthorized, "unauthorized")
		return
	}
	status, err := s.cfg.Orchestrator.GetSettingsStatus(r.Context(), user.Sub)
	if err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, status)
}

func (s *Server) handleUpdateSettingsKeys(w http.ResponseWriter, r *http.Request) {
	user, ok := auth.UserFromContext(r.Context())
	if !ok {
		writeError(w, http.StatusUnauthorized, "unauthorized")
		return
	}

	var body orch.SettingsKeysInput
	if err := decodeJSON(r, &body); err != nil {
		writeError(w, http.StatusBadRequest, "invalid json")
		return
	}
	status, err := s.cfg.Orchestrator.UpdateSettingsKeys(r.Context(), user.Sub, body)
	if err != nil {
		if errors.Is(err, orch.ErrInvalidInput) {
			writeError(w, http.StatusBadRequest, err.Error())
			return
		}
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, status)
}

func (s *Server) handleDeployProject(w http.ResponseWriter, r *http.Request) {
	if s.cfg.Orchestrator.PublishingEnabled() {
		s.handleWebsite(w, r)
		return
	}
	user, ok := auth.UserFromContext(r.Context())
	if !ok {
		writeError(w, http.StatusUnauthorized, "unauthorized")
		return
	}
	url, err := s.cfg.Orchestrator.DeployProject(r.Context(), user.Sub, user.Aud, r.PathValue("id"))
	if err != nil {
		s.writeOrchestratorError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]string{
		"url":       url,
		"deployUrl": url,
		"status":    "deployed",
	})
}

func (s *Server) handleGetDeployStatus(w http.ResponseWriter, r *http.Request) {
	user, ok := auth.UserFromContext(r.Context())
	if !ok {
		writeError(w, http.StatusUnauthorized, "unauthorized")
		return
	}
	st, err := s.cfg.Orchestrator.GetDeployStatus(r.Context(), user.Sub, user.Aud, r.PathValue("id"))
	if err != nil {
		s.writeOrchestratorError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, deployStatusResponse(st))
}

func (s *Server) handleUndeployProject(w http.ResponseWriter, r *http.Request) {
	user, ok := auth.UserFromContext(r.Context())
	if !ok {
		writeError(w, http.StatusUnauthorized, "unauthorized")
		return
	}
	if err := s.cfg.Orchestrator.UndeployProject(r.Context(), user.Sub, user.Aud, r.PathValue("id")); err != nil {
		s.writeOrchestratorError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]string{
		"status":    "none",
		"url":       "",
		"deployUrl": "",
	})
}

func deployStatusResponse(st *orch.DeployStatus) map[string]any {
	return map[string]any{
		"status":     st.Status,
		"url":        st.DeployURL,
		"deployUrl":  st.DeployURL,
		"previewUrl": st.PreviewURL,
	}
}

func (s *Server) handleGitHubWebhook(w http.ResponseWriter, r *http.Request) {
	payload, err := io.ReadAll(http.MaxBytesReader(w, r.Body, 1<<20))
	if err != nil {
		writeError(w, http.StatusBadRequest, "invalid body")
		return
	}

	sig := r.Header.Get("X-Hub-Signature-256")
	eventHeader := r.Header.Get("X-GitHub-Event")
	_ = githubapp.DeliveryID(r.Header.Get("X-GitHub-Delivery"))

	if err := s.cfg.Orchestrator.HandleGitHubWebhook(payload, sig); err != nil {
		if errors.Is(err, githubapp.ErrInvalidSignature) {
			writeError(w, http.StatusUnauthorized, "invalid signature")
			return
		}
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}

	ev, err := githubapp.ParseWebhook(eventHeader, payload)
	if err != nil {
		if errors.Is(err, githubapp.ErrInvalidPayload) {
			writeError(w, http.StatusBadRequest, "invalid payload")
			return
		}
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}

	if ev.Kind == githubapp.EventKindPing {
		writeJSON(w, http.StatusOK, map[string]string{"status": "ok", "event": "ping"})
		return
	}
	writeJSON(w, http.StatusOK, map[string]string{"status": "ok"})
}

func projectResponse(p *repo.Project) map[string]any {
	out := map[string]any{
		"id":          p.ID,
		"name":        p.Name,
		"slug":        p.Slug,
		"template":    p.Template,
		"microVmId":   p.MicroVMID,
		"previewUrl":  p.PreviewURL,
		"daemonAddr":  p.DaemonAddr,
		"databaseUrl": p.DatabaseURL,
		"deployUrl":   p.DeployURL,
		"createdAt":   p.CreatedAt,
	}
	if p.GitHubInstallationID > 0 {
		out["githubInstallationId"] = p.GitHubInstallationID
		out["githubOwner"] = p.GitHubOwner
		out["githubRepo"] = p.GitHubRepo
		if p.GitHubBranch != "" {
			out["githubBranch"] = p.GitHubBranch
		}
	}
	return out
}

func sessionResponse(s *repo.Session) map[string]any {
	return map[string]any{
		"id":        s.ID,
		"projectId": s.ProjectID,
		"status":    s.Status,
		"createdAt": s.CreatedAt,
	}
}

func checkpointResponse(c *repo.Checkpoint) map[string]any {
	out := map[string]any{
		"id":        c.ID,
		"projectId": c.ProjectID,
		"seq":       c.Seq,
		"summary":   c.Summary,
		"createdAt": c.CreatedAt,
	}
	if c.SnapshotRef != nil {
		out["snapshotRef"] = *c.SnapshotRef
	}
	return out
}

func (s *Server) writeStoreError(w http.ResponseWriter, err error) {
	if errors.Is(err, repo.ErrNotFound) {
		writeError(w, http.StatusNotFound, "not found")
		return
	}
	if errors.Is(err, repo.ErrConflict) {
		writeError(w, http.StatusConflict, "conflict")
		return
	}
	writeError(w, http.StatusInternalServerError, err.Error())
}

func (s *Server) writeOrchestratorError(w http.ResponseWriter, err error) {
	if errors.Is(err, repo.ErrNotFound) {
		writeError(w, http.StatusNotFound, "not found")
		return
	}
	if errors.Is(err, repo.ErrConflict) {
		writeError(w, http.StatusConflict, "conflict")
		return
	}
	if errors.Is(err, orch.ErrInvalidInput) {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	if errors.Is(err, orch.ErrNotRunning) {
		writeError(w, http.StatusConflict, err.Error())
		return
	}
	writeError(w, http.StatusInternalServerError, err.Error())
}
