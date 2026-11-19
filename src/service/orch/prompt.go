package orch

import (
	"context"
	"fmt"
	shipyardv1 "github.com/ayushdevani01/shipyard/gen/shipyard/v1"
	"github.com/ayushdevani01/shipyard/src/repo"
	"github.com/google/uuid"
	"os"
	"strings"
	"sync"
	"time"

	"github.com/ayushdevani01/shipyard/src/service/agents"
	"github.com/ayushdevani01/shipyard/src/service/modelrelay"
	"github.com/ayushdevani01/shipyard/src/service/stream"
)

var defaultProviderFallbacks = []string{"opencode", "claude", "codex"}

func providerChain(preferred string) (string, []string) {
	if preferred == "" {
		preferred = "opencode"
	}
	seen := map[string]bool{preferred: true}
	fallbacks := make([]string, 0, len(defaultProviderFallbacks))
	for _, name := range defaultProviderFallbacks {
		if seen[name] {
			continue
		}
		seen[name] = true
		fallbacks = append(fallbacks, name)
	}
	return preferred, fallbacks
}

func (o *Orchestrator) breakerFor(name string) *agents.CircuitBreaker {
	o.breakerMu.Lock()
	defer o.breakerMu.Unlock()
	if o.breakers == nil {
		o.breakers = map[string]*agents.CircuitBreaker{}
	}
	if cb, ok := o.breakers[name]; ok {
		return cb
	}
	cb := agents.NewCircuitBreaker(3, time.Minute)
	o.breakers[name] = cb
	return cb
}

type daemonPromptRunner struct {
	conn     DaemonConn
	base     PromptInput
	provider string
	publish  func(stream.Event)
}

func (r *daemonPromptRunner) Name() string { return r.provider }

func (r *daemonPromptRunner) Run(ctx context.Context) error {
	in := r.base
	in.Provider = r.provider
	return r.conn.SendPrompt(ctx, in, r.publish)
}

func (o *Orchestrator) runPromptWithRouter(
	ctx context.Context,
	conn DaemonConn,
	in PromptInput,
	publish func(stream.Event),
) (string, error) {
	preferred, fallbacks := providerChain(in.Provider)
	// A model's native controls must not silently change engines on failure.
	if in.Provider == "opencode" || in.Variant != "" || in.Agent != "" || in.Command != "" || len(in.Attachments) > 0 {
		fallbacks = nil
	}

	runners := make(map[string]agents.Runner, len(defaultProviderFallbacks)+1)
	for _, name := range append([]string{preferred}, fallbacks...) {
		runners[name] = &daemonPromptRunner{
			conn:     conn,
			base:     in,
			provider: name,
			publish:  publish,
		}
	}

	router := agents.NewRouter(agents.RouterConfig{
		Preferred: preferred,
		Fallbacks: fallbacks,
	}, runners, o.breakerFor(preferred))

	for _, name := range append([]string{preferred}, fallbacks...) {
		router.SetBreaker(name, o.breakerFor(name))
	}

	return router.Run(ctx)
}

func (o *Orchestrator) CreateSession(ctx context.Context, ownerSub, appAud, projectID string) (*repo.Session, error) {
	if _, err := o.GetProject(ctx, ownerSub, appAud, projectID); err != nil {
		return nil, err
	}
	s := &repo.Session{
		ID:        uuid.NewString(),
		ProjectID: projectID,
		OwnerSub:  ownerSub,
		Status:    repo.SessionStatusActive,
		CreatedAt: time.Now().UTC(),
	}
	if err := o.cfg.Store.CreateSession(ctx, ownerSub, s); err != nil {
		return nil, err
	}
	out := *s
	return &out, nil
}

func (o *Orchestrator) GetSession(ctx context.Context, ownerSub, id string) (*repo.Session, error) {
	return o.cfg.Store.GetSession(ctx, ownerSub, id)
}

type ElementInput struct {
	File string `json:"file"`
	Line int32  `json:"line"`
	Col  int32  `json:"col"`
	Tag  string `json:"tag"`
	Text string `json:"text,omitempty"`
}

type PromptInput struct {
	modelConnection *shipyardv1.ModelConnection
	ChatID          string             `json:"-"`
	Text            string             `json:"text"`
	Model           string             `json:"model"`
	Provider        string             `json:"provider"`
	WorkDir         string             `json:"workDir,omitempty"`
	Element         *ElementInput      `json:"element,omitempty"`
	Elements        []ElementInput     `json:"elements,omitempty"`
	Variant         string             `json:"variant,omitempty"`
	Agent           string             `json:"agent,omitempty"`
	Command         string             `json:"command,omitempty"`
	Attachments     []PromptAttachment `json:"attachments,omitempty"`
}

type PromptAttachment struct {
	Path    string `json:"path,omitempty"`
	Mime    string `json:"mime,omitempty"`
	Name    string `json:"name,omitempty"`
	Content string `json:"content,omitempty"`
}

func (o *Orchestrator) setSessionStatus(ctx context.Context, ownerSub string, s *repo.Session, status string) error {
	s.Status = status
	return o.cfg.Store.UpdateSession(ctx, ownerSub, s)
}

func (o *Orchestrator) Prompt(ctx context.Context, ownerSub, sessionID string, in PromptInput) error {
	if err := normalizeElements(&in); err != nil {
		return err
	}
	managedModels := o.modelRelay != nil || os.Getenv("SHIPYARD_FREE_MODELS_ONLY") == "1"
	if managedModels && in.Provider == "" {
		in.Provider = "opencode"
	}
	if managedModels && in.Provider != "opencode" {
		return fmt.Errorf("%w: this workspace uses OpenCode for model selection", ErrInvalidInput)
	}
	if strings.TrimSpace(in.Text) == "" && in.Command == "" {
		return fmt.Errorf("%w: text required", ErrInvalidInput)
	}
	if len(in.Text) > 64<<10 {
		return fmt.Errorf("%w: prompt is too long", ErrInvalidInput)
	}
	if len(in.Attachments) > 12 || len(in.Variant) > 128 || len(in.Agent) > 128 || len(in.Command) > 128 {
		return fmt.Errorf("%w: prompt controls exceed limits", ErrInvalidInput)
	}
	totalBytes := 0
	for _, attachment := range in.Attachments {
		totalBytes += len(attachment.Content)
		if len(attachment.Content) > 2<<20 || len(attachment.Path) > 1024 || len(attachment.Name) > 256 {
			return fmt.Errorf("%w: attachment exceeds limits", ErrInvalidInput)
		}
	}
	if totalBytes > 3<<20 {
		return fmt.Errorf("%w: attachments exceed 3 MiB", ErrInvalidInput)
	}

	s, err := o.cfg.Store.GetSession(ctx, ownerSub, sessionID)
	if err != nil {
		return err
	}
	if s.Status != repo.SessionStatusActive && s.Status != repo.SessionStatusFailed {
		return fmt.Errorf("%w: session status %q", ErrInvalidInput, s.Status)
	}
	p, err := o.cfg.Store.GetProject(ctx, ownerSub, s.ProjectID)
	if err != nil {
		return err
	}

	if _, loaded := o.runs.LoadOrStore(p.ID, sessionID); loaded {
		return fmt.Errorf("%w: a run is already active for this project", repo.ErrConflict)
	}
	if s.Status == repo.SessionStatusFailed {
		if err := o.setSessionStatus(ctx, ownerSub, s, repo.SessionStatusActive); err != nil {
			o.runs.Delete(p.ID)
			return err
		}
	}
	accepted := false
	defer func() {
		if !accepted {
			o.runs.Delete(p.ID)
		}
	}()
	conn, ok := o.daemonForProject(p.ID)
	if !ok {
		if p.DaemonAddr == "" {
			return ErrNotRunning
		}
		token, tokErr := o.cfg.MicroVM.CreateAuthToken(ctx, p.MicroVMID, []int{daemonGRPCPort, 3000}, time.Hour)
		if tokErr != nil {
			return tokErr
		}
		conn, err = o.cfg.DialDaemon(ctx, p.DaemonAddr, token)
		if err != nil {
			return err
		}
		o.daemonMu.Lock()
		o.daemons[p.ID] = conn
		o.daemonMu.Unlock()
	}

	in.WorkDir = o.projectWorkspace(p.ID)
	in.ChatID = sessionID
	if isRemoteMicroVMEndpoint(p.DaemonAddr) {
		in.WorkDir = ""
	}
	if o.modelRelay != nil {
		if err := o.provisionSecretsAt(ctx, ownerSub, p, p.MicroVMID, ""); err != nil {
			return err
		}
	}
	connection, revoke, err := o.turnConnection(ctx, ownerSub, in.Model)
	if err != nil {
		return err
	}
	in.modelConnection = connection
	defer func() {
		if !accepted {
			revoke()
		}
	}()
	if err := o.checkpointBeforePrompt(ctx, p); err != nil {
		return fmt.Errorf("orch: create recovery checkpoint: %w", err)
	}
	attachmentRefs := make([]map[string]string, 0, len(in.Attachments))
	for _, file := range in.Attachments {
		attachmentRefs = append(attachmentRefs, map[string]string{"name": file.Name, "mime": file.Mime, "path": file.Path})
	}
	displayText := in.Text
	if in.Command != "" {
		displayText = "/" + in.Command
		if in.Text != "" {
			displayText += " " + in.Text
		}
	}
	userEvent, err := o.recordEvent(ctx, ownerSub, sessionID, stream.NewEvent("user_message", map[string]any{"text": displayText, "element": in.Element, "elements": in.Elements, "attachments": attachmentRefs, "model": in.Model, "variant": in.Variant, "agent": in.Agent, "command": in.Command}, time.Now().UnixMilli()))
	if err != nil {
		return err
	}
	_ = o.cfg.Hub.Publish(sessionID, userEvent)
	accepted = true

	go func() {
		defer o.runs.Delete(p.ID)
		defer revoke()
		bg, cancel := context.WithTimeout(context.Background(), modelrelay.MaxTurn)
		defer cancel()
		var persistMu sync.Mutex
		publish := func(evt stream.Event) {
			persistMu.Lock()
			defer persistMu.Unlock()
			persistCtx, persistCancel := context.WithTimeout(context.WithoutCancel(bg), 5*time.Second)
			defer persistCancel()
			persisted, persistErr := o.recordEvent(persistCtx, ownerSub, sessionID, evt)
			if persistErr != nil {
				cancel()
				return
			}
			_ = o.cfg.Hub.Publish(sessionID, persisted)
		}
		publish(stream.NewEvent(stream.EventSessionState, map[string]string{"state": "running"}, time.Now().UnixMilli()))
		if _, err := o.runPromptWithRouter(bg, conn, in, publish); err != nil {
			publish(stream.NewEvent(stream.EventError, map[string]string{
				"text": err.Error(),
			}, time.Now().UnixMilli()))
			publish(stream.NewEvent(stream.EventSessionState, map[string]string{"state": "error"}, time.Now().UnixMilli()))
			_ = o.setSessionStatus(context.WithoutCancel(bg), ownerSub, s, repo.SessionStatusFailed)
			return
		}
		// Stay active for multi-turn prompts; callers may mark completed via UpdateSession.
		// ExportAtBoundary no-ops when GitHub is unset/unlinked; run inline so a hung
		// nested goroutine cannot skip checkpoint creation after a successful prompt.
		if err := o.ExportAtBoundary(bg, ownerSub, p.ID); err != nil {
			autopushLogf("orch: boundary export after prompt %s/%s: %v", ownerSub, p.ID, err)
		}
	}()
	return nil
}

// Abort only cancels the selected chat's run, not a sibling chat in the project.
func (o *Orchestrator) Abort(ctx context.Context, ownerSub, sessionID, reason string) error {
	s, err := o.cfg.Store.GetSession(ctx, ownerSub, sessionID)
	if err != nil {
		return err
	}
	p, err := o.cfg.Store.GetProject(ctx, ownerSub, s.ProjectID)
	if err != nil {
		return err
	}

	conn, ok := o.daemonForProject(p.ID)
	if !ok {
		return ErrNotRunning
	}
	active, running := o.runs.Load(p.ID)
	if !running {
		return ErrNotRunning
	}
	if active != sessionID {
		return fmt.Errorf("%w: another chat is running in this project", repo.ErrConflict)
	}
	if reason == "" {
		reason = "user cancelled"
	}
	return conn.Abort(ctx, reason)
}
