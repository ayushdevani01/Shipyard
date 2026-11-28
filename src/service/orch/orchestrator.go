package orch

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"sync"
	"time"

	"github.com/google/uuid"

	"github.com/ayushdevani01/shipyard/src/repo"
	"github.com/ayushdevani01/shipyard/src/service/agents"
	"github.com/ayushdevani01/shipyard/src/service/deploy"
	githubapp "github.com/ayushdevani01/shipyard/src/service/github"
	"github.com/ayushdevani01/shipyard/src/service/launchpad"
	"github.com/ayushdevani01/shipyard/src/service/microvm"
	"github.com/ayushdevani01/shipyard/src/service/modelrelay"
	"github.com/ayushdevani01/shipyard/src/service/postgres"
	"github.com/ayushdevani01/shipyard/src/service/publish"
	"github.com/ayushdevani01/shipyard/src/service/secrets"
	"github.com/ayushdevani01/shipyard/src/service/stream"
)

var slugRe = regexp.MustCompile(`^[a-z0-9]+(?:-[a-z0-9]+)*$`)

var (
	ErrInvalidInput = errors.New("orch: invalid input")
	ErrNotRunning   = errors.New("orch: project not running")
)

// Config wires orchestrator dependencies.
type Config struct {
	Store          repo.Store
	Postgres       postgres.Provisioner
	MicroVM        microvm.Client
	Hub            *stream.Hub
	Deployer       deploy.Deployer
	Envelope       *secrets.Envelope
	GitHub         *githubapp.App
	Templates      []Template
	TemplatesDir   string
	WorkspaceRoot  string
	PreviewBaseURL string
	DaemonAddr     string
	HooksAddr      string
	DialDaemon     func(ctx context.Context, addr, authToken string) (DaemonConn, error)
	WebhookSecret  []byte
	ModelRelayURL  string
}

// Orchestrator coordinates project lifecycle, sessions, and daemon I/O.
type Orchestrator struct {
	cfg            Config
	modelRelay     *modelrelay.Relay
	publisher      *publish.Service
	launchpad      *launchpad.Service
	settingsMu     sync.Mutex
	previewToolsMu sync.Mutex

	daemonMu    sync.Mutex
	daemons     map[string]DaemonConn // projectID -> conn
	breakerMu   sync.Mutex
	breakers    map[string]*agents.CircuitBreaker
	githubMu    sync.Mutex
	githubLocks map[string]*sync.Mutex

	autoPushMu sync.Mutex
	autoPush   *AutoPush
	runs       sync.Map
	starts     sync.Map
	// leases maps projectID to the compute unit it is using; lastUse is when the
	// project's daemon was last needed. Together they drive the idle reaper.
	leases  sync.Map
	lastUse sync.Map
}

// New returns an orchestrator with defaults applied.
func New(cfg Config) *Orchestrator {
	if cfg.Hub == nil {
		cfg.Hub = stream.NewHub()
	}
	cfg.TemplatesDir = ResolveTemplatesDir(cfg.TemplatesDir)
	if len(cfg.Templates) == 0 {
		cfg.Templates = append(DefaultTemplates(), importedTemplates(cfg.TemplatesDir)...)
	}
	if cfg.PreviewBaseURL == "" {
		cfg.PreviewBaseURL = "http://preview.local"
	}
	if cfg.DialDaemon == nil {
		cfg.DialDaemon = DialDaemon
	}
	if cfg.WorkspaceRoot == "" {
		cfg.WorkspaceRoot = os.TempDir()
	}
	o := &Orchestrator{
		cfg:     cfg,
		daemons: make(map[string]DaemonConn),
	}
	if cfg.ModelRelayURL != "" {
		o.modelRelay = modelrelay.New(o.modelProviderKey)
	}
	return o
}

func (o *Orchestrator) Hub() *stream.Hub {
	return o.cfg.Hub
}

// SetAutoPush attaches the optional ~10m batch exporter (SHIPYARD_GITHUB_AUTO_PUSH=1).
// When ap is non-nil and a store is configured, linked GitHub projects are registered
// so the ticker survives process restart without requiring a fresh Connect/Push.
func (o *Orchestrator) SetAutoPush(ap *AutoPush) {
	o.autoPushMu.Lock()
	o.autoPush = ap
	o.autoPushMu.Unlock()
	if ap != nil {
		o.bootstrapAutoPush(context.Background(), ap)
	}
}

func (o *Orchestrator) bootstrapAutoPush(ctx context.Context, ap *AutoPush) {
	if ap == nil || o.cfg.Store == nil {
		return
	}
	projects, err := o.cfg.Store.ListGitHubConnectedProjects(ctx)
	if err != nil {
		autopushLogf("orch autopush: bootstrap linked projects: %v", err)
		return
	}
	for _, p := range projects {
		ap.Register(p.OwnerSub, p.ID)
	}
}

func (o *Orchestrator) registerAutoPush(ownerSub, projectID string) {
	o.autoPushMu.Lock()
	ap := o.autoPush
	o.autoPushMu.Unlock()
	if ap != nil {
		ap.Register(ownerSub, projectID)
	}
}

func (o *Orchestrator) unregisterAutoPush(ownerSub, projectID string) {
	o.autoPushMu.Lock()
	ap := o.autoPush
	o.autoPushMu.Unlock()
	if ap != nil {
		ap.Unregister(ownerSub, projectID)
	}
}

func (o *Orchestrator) ListTemplates() []Template {
	return append([]Template(nil), o.cfg.Templates...)
}

func (o *Orchestrator) TemplatePreviewPath(id string) (string, bool) {
	for _, template := range o.cfg.Templates {
		if template.ID == id && template.HasPreview && importedStarterSlug.MatchString(id) {
			folder := "previews"
			switch {
			case isAnimatedStarter(id):
				folder = filepath.Join("animated", folder)
			case strings.HasPrefix(id, "react-cento-"):
				folder = filepath.Join("cento", folder)
			}
			return filepath.Join(o.cfg.TemplatesDir, folder, id+".webp"), true
		}
	}
	return "", false
}

type CreateProjectInput struct {
	Name         string
	Slug         string
	Template     string
	DesignPreset string
}

func requireOwnerSub(ownerSub string) error {
	if strings.TrimSpace(ownerSub) == "" {
		return fmt.Errorf("%w: ownerSub required", ErrInvalidInput)
	}
	return nil
}

func requireAppAud(appAud string) error {
	if strings.TrimSpace(appAud) == "" {
		return fmt.Errorf("%w: appAud required", ErrInvalidInput)
	}
	return nil
}

// matchAppAud enforces AuthService aud tenancy on a stored project.
// Empty stored AppAud is treated as not found (fail closed) once a caller aud is required.
func matchAppAud(p *repo.Project, appAud string) error {
	if p == nil {
		return repo.ErrNotFound
	}
	if err := requireAppAud(appAud); err != nil {
		return err
	}
	if p.AppAud != appAud {
		return repo.ErrNotFound
	}
	return nil
}

func (o *Orchestrator) CreateProject(ctx context.Context, ownerSub, appAud string, in CreateProjectInput) (*repo.Project, error) {
	return o.createProject(ctx, ownerSub, appAud, in, func(dir, dsn string) error {
		return SeedTemplate(dir, in.Template, SeedTemplateOption{TemplatesDir: o.cfg.TemplatesDir, DatabaseURL: dsn, DesignPreset: in.DesignPreset})
	})
}

func (o *Orchestrator) createProject(ctx context.Context, ownerSub, appAud string, in CreateProjectInput, initialize func(string, string) error) (*repo.Project, error) {
	if err := requireOwnerSub(ownerSub); err != nil {
		return nil, err
	}
	if err := requireAppAud(appAud); err != nil {
		return nil, err
	}
	name := strings.TrimSpace(in.Name)
	slug := strings.TrimSpace(in.Slug)
	if name == "" {
		return nil, fmt.Errorf("%w: name required", ErrInvalidInput)
	}
	if slug == "" {
		slug = slugify(name)
	}
	if slug == "" || !slugRe.MatchString(slug) {
		return nil, fmt.Errorf("%w: invalid slug", ErrInvalidInput)
	}
	template, ok := templateByID(o.cfg.TemplatesDir, in.Template)
	if !ok {
		return nil, fmt.Errorf("%w: unknown template %q", ErrInvalidInput, in.Template)
	}
	if _, ok := designPresets[in.DesignPreset]; in.DesignPreset != "" && !ok {
		return nil, fmt.Errorf("%w: unknown design preset", ErrInvalidInput)
	}

	id := uuid.NewString()
	var dsn string
	if template.database {
		var err error
		dsn, err = o.cfg.Postgres.Provision(ctx, id)
		if err != nil {
			return nil, fmt.Errorf("orch: provision postgres: %w", err)
		}
	}

	p := &repo.Project{
		ID:          id,
		OwnerSub:    ownerSub,
		AppAud:      appAud,
		Name:        name,
		Slug:        slug,
		Template:    in.Template,
		PreviewURL:  o.previewURLForSlug(slug),
		DatabaseURL: dsn,
		CreatedAt:   time.Now().UTC(),
	}
	if err := o.cfg.Store.CreateProject(ctx, ownerSub, p); err != nil {
		if template.database {
			_ = o.cfg.Postgres.Drop(ctx, id)
		}
		return nil, err
	}

	seedDir := o.projectWorkspace(p.ID)
	if err := initialize(seedDir, dsn); err != nil {
		_ = o.cfg.Store.DeleteProject(ctx, ownerSub, id)
		if template.database {
			_ = o.cfg.Postgres.Drop(ctx, id)
		}
		_ = os.RemoveAll(seedDir)
		return nil, err
	}

	out := *p
	return &out, nil
}

func (o *Orchestrator) ListProjects(ctx context.Context, ownerSub, appAud string) ([]repo.Project, error) {
	if err := requireOwnerSub(ownerSub); err != nil {
		return nil, err
	}
	if err := requireAppAud(appAud); err != nil {
		return nil, err
	}
	all, err := o.cfg.Store.ListProjects(ctx, ownerSub)
	if err != nil {
		return nil, err
	}
	out := make([]repo.Project, 0, len(all))
	for i := range all {
		if all[i].AppAud == appAud {
			o.websiteURL(&all[i])
			out = append(out, all[i])
		}
	}
	return out, nil
}

func (o *Orchestrator) GetProject(ctx context.Context, ownerSub, appAud, id string) (*repo.Project, error) {
	if err := requireOwnerSub(ownerSub); err != nil {
		return nil, err
	}
	p, err := o.cfg.Store.GetProject(ctx, ownerSub, id)
	if err != nil {
		return nil, err
	}
	if err := matchAppAud(p, appAud); err != nil {
		return nil, err
	}
	o.websiteURL(p)
	return p, nil
}

func (o *Orchestrator) GetProjectBySlug(ctx context.Context, ownerSub, appAud, slug string) (*repo.Project, error) {
	if err := requireOwnerSub(ownerSub); err != nil {
		return nil, err
	}
	p, err := o.cfg.Store.GetProjectBySlug(ctx, ownerSub, slug)
	if err != nil {
		return nil, err
	}
	if err := matchAppAud(p, appAud); err != nil {
		return nil, err
	}
	return p, nil
}

func (o *Orchestrator) StartProject(ctx context.Context, ownerSub, appAud, id string) (*repo.Project, error) {
	value, _ := o.starts.LoadOrStore(id, &sync.Mutex{})
	lock := value.(*sync.Mutex)
	lock.Lock()
	defer lock.Unlock()
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	p, err := o.GetProject(ctx, ownerSub, appAud, id)
	if err != nil {
		return nil, err
	}
	if p.MicroVMID != "" {
		if o.modelRelay != nil {
			if err := o.provisionSecretsAt(ctx, ownerSub, p, p.MicroVMID, ""); err != nil {
				return nil, err
			}
		}
		vm, getErr := o.cfg.MicroVM.Get(ctx, p.MicroVMID)
		if getErr == nil {
			switch vm.State {
			case microvm.StateRunning:
				if _, ok := o.daemonForProject(p.ID); ok {
					want := o.previewURLForSlug(p.Slug)
					if p.PreviewURL != want {
						p.PreviewURL = want
						if err := o.cfg.Store.UpdateProject(ctx, ownerSub, p); err != nil {
							return nil, err
						}
					}
					return p, nil
				}
				return o.connectDaemon(ctx, ownerSub, p)
			case microvm.StateSuspended:
				// Do not Run again — that orphans the suspended Fake/AWS VM.
				if err := o.cfg.MicroVM.Resume(ctx, p.MicroVMID); err != nil {
					return nil, fmt.Errorf("orch: resume microvm: %w", err)
				}
				return o.connectDaemon(ctx, ownerSub, p)
			}
		}
	}

	var vm *microvm.MicroVM
	if runner, ok := o.cfg.MicroVM.(microvm.ProjectRunner); ok {
		vm, err = runner.RunProject(ctx, p.ID, p.Template)
	} else {
		vm, err = o.cfg.MicroVM.Run(ctx, p.Template)
	}
	if err != nil {
		return nil, fmt.Errorf("orch: run microvm: %w", err)
	}
	connected := false
	defer func() {
		if connected {
			return
		}
		o.closeDaemon(p.ID)
		cleanup, cancel := context.WithTimeout(context.WithoutCancel(ctx), 15*time.Second)
		defer cancel()
		_ = o.cfg.MicroVM.Terminate(cleanup, vm.ID)
	}()

	daemonAddr := preferDaemonAddr(o.cfg.DaemonAddr, vm.Endpoint)
	if vm.Direct && vm.Endpoint != "" {
		daemonAddr = vm.Endpoint
	}

	hooksAddr := o.cfg.HooksAddr
	if vm.HooksAddr != "" {
		hooksAddr = vm.HooksAddr
	}
	if err := o.provisionSecretsAt(ctx, ownerSub, p, vm.ID, hooksAddr); err != nil {
		return nil, err
	}

	p.MicroVMID = vm.ID
	p.DaemonAddr = daemonAddr
	p.PreviewURL = o.previewURLForSlug(p.Slug)
	started, err := o.connectDaemon(ctx, ownerSub, p)
	connected = err == nil
	return started, err
}

// preferDaemonAddr picks the AWS MicroVM HTTPS endpoint when present; otherwise
// the configured local daemon address (Fake / tests).
func preferDaemonAddr(configured, endpoint string) string {
	configured = strings.TrimSpace(configured)
	endpoint = strings.TrimSpace(endpoint)
	if isRemoteMicroVMEndpoint(endpoint) {
		return endpoint
	}
	if configured != "" {
		return configured
	}
	if endpoint != "" {
		return endpoint
	}
	return fmt.Sprintf("127.0.0.1:%d", daemonGRPCPort)
}

func isRemoteMicroVMEndpoint(ep string) bool {
	if strings.Contains(ep, "://") {
		return true
	}
	return strings.Contains(strings.ToLower(ep), "lambda-microvm")
}

// previewURLForSlug builds the dashboard preview URL: {PreviewBaseURL}/{slug}.
func (o *Orchestrator) previewURLForSlug(slug string) string {
	return fmt.Sprintf("%s/%s", strings.TrimRight(o.cfg.PreviewBaseURL, "/"), slug)
}

func (o *Orchestrator) SuspendProject(ctx context.Context, ownerSub, appAud, id string) (*repo.Project, error) {
	p, err := o.GetProject(ctx, ownerSub, appAud, id)
	if err != nil {
		return nil, err
	}
	if p.MicroVMID == "" {
		return nil, ErrNotRunning
	}
	if err := o.cfg.MicroVM.Suspend(ctx, p.MicroVMID); err != nil {
		return nil, err
	}
	o.closeDaemon(p.ID)
	return p, nil
}

func (o *Orchestrator) ResumeProject(ctx context.Context, ownerSub, appAud, id string) (*repo.Project, error) {
	p, err := o.GetProject(ctx, ownerSub, appAud, id)
	if err != nil {
		return nil, err
	}
	if p.MicroVMID == "" {
		return nil, ErrNotRunning
	}
	if err := o.cfg.MicroVM.Resume(ctx, p.MicroVMID); err != nil {
		return nil, err
	}
	// Remint JWE + redial — Suspend closed the prior gRPC conn; StartProject's
	// already-running short-circuit must not skip reconnect.
	return o.connectDaemon(ctx, ownerSub, p)
}

// connectDaemon mints X-aws-proxy-auth (ports 50051+3000) and dials the daemon.
func (o *Orchestrator) connectDaemon(ctx context.Context, ownerSub string, p *repo.Project) (*repo.Project, error) {
	daemonAddr := p.DaemonAddr
	if daemonAddr == "" {
		daemonAddr = o.cfg.DaemonAddr
	}
	if daemonAddr == "" {
		daemonAddr = fmt.Sprintf("127.0.0.1:%d", daemonGRPCPort)
	}

	token, err := o.cfg.MicroVM.CreateAuthToken(ctx, p.MicroVMID, []int{daemonGRPCPort, 3000}, time.Hour)
	if err != nil {
		return nil, fmt.Errorf("orch: create auth token: %w", err)
	}

	conn, err := o.cfg.DialDaemon(ctx, daemonAddr, token)
	if err != nil {
		return nil, err
	}

	o.daemonMu.Lock()
	if old, ok := o.daemons[p.ID]; ok {
		_ = old.Close()
	}
	o.daemons[p.ID] = conn
	o.daemonMu.Unlock()
	o.leases.Store(p.ID, p.MicroVMID)
	o.touch(p.ID)

	p.DaemonAddr = daemonAddr
	want := o.previewURLForSlug(p.Slug)
	if p.PreviewURL != want {
		p.PreviewURL = want
	}
	if err := o.cfg.Store.UpdateProject(ctx, ownerSub, p); err != nil {
		return nil, err
	}
	return p, nil
}

func (o *Orchestrator) TerminateProject(ctx context.Context, ownerSub, appAud, id string) (*repo.Project, error) {
	p, err := o.GetProject(ctx, ownerSub, appAud, id)
	if err != nil {
		return nil, err
	}
	if p.MicroVMID != "" {
		if err := o.cfg.MicroVM.Terminate(ctx, p.MicroVMID); err != nil {
			return nil, err
		}
	}
	o.closeDaemon(p.ID)
	p.MicroVMID = ""
	p.DaemonAddr = ""
	p.PreviewURL = ""
	if p.DeployURL != "" && o.cfg.Deployer != nil && (o.publisher == nil || !o.publisher.HasProject(p.ID)) {
		if err := o.cfg.Deployer.Undeploy(ctx, p.ID); err != nil {
			return nil, err
		}
		p.DeployURL = ""
	}
	if err := o.cfg.Store.UpdateProject(ctx, ownerSub, p); err != nil {
		return nil, err
	}
	return p, nil
}

func (o *Orchestrator) closeDaemon(projectID string) {
	o.leases.Delete(projectID)
	o.lastUse.Delete(projectID)
	o.daemonMu.Lock()
	defer o.daemonMu.Unlock()
	if conn, ok := o.daemons[projectID]; ok {
		_ = conn.Close()
		delete(o.daemons, projectID)
	}
}

func (o *Orchestrator) daemonForProject(projectID string) (DaemonConn, bool) {
	o.daemonMu.Lock()
	defer o.daemonMu.Unlock()
	conn, ok := o.daemons[projectID]
	if ok {
		o.touch(projectID)
	}
	return conn, ok
}

func slugify(name string) string {
	name = strings.ToLower(strings.TrimSpace(name))
	var b strings.Builder
	lastHyphen := false
	for _, r := range name {
		switch {
		case r >= 'a' && r <= 'z', r >= '0' && r <= '9':
			b.WriteRune(r)
			lastHyphen = false
		case r == ' ' || r == '_' || r == '-':
			if b.Len() > 0 && !lastHyphen {
				b.WriteByte('-')
				lastHyphen = true
			}
		}
	}
	out := strings.Trim(b.String(), "-")
	if len(out) > 48 {
		out = strings.Trim(out[:48], "-")
	}
	return out
}

func (o *Orchestrator) HandleGitHubWebhook(payload []byte, signatureHeader string) error {
	if len(o.cfg.WebhookSecret) == 0 {
		return githubapp.ErrInvalidSignature
	}
	return githubapp.VerifySignature(o.cfg.WebhookSecret, payload, signatureHeader)
}

func (o *Orchestrator) projectWorkspace(projectID string) string {
	return filepath.Join(o.cfg.WorkspaceRoot, projectID)
}

// ProjectWorkspace returns the on-disk workspace path for a project.
func (o *Orchestrator) ProjectWorkspace(projectID string) string {
	return o.projectWorkspace(projectID)
}

func readWorkspaceFiles(root string) (map[string][]byte, error) {
	info, err := os.Stat(root)
	if err != nil {
		if errors.Is(err, fs.ErrNotExist) {
			return map[string][]byte{"README.md": []byte("# shipyard\n")}, nil
		}
		return nil, err
	}
	if !info.IsDir() {
		return nil, fmt.Errorf("orch: workspace is not a directory")
	}

	out := make(map[string][]byte)
	err = filepath.WalkDir(root, func(path string, d fs.DirEntry, walkErr error) error {
		if walkErr != nil {
			return walkErr
		}
		if d.IsDir() {
			name := d.Name()
			if name == ".git" || name == "node_modules" || name == ".next" || name == ".shipyard" || name == ".opencode" || name == ".claude" || name == ".codex" {
				return filepath.SkipDir
			}
			return nil
		}
		if d.Type()&os.ModeSymlink != 0 || (strings.HasPrefix(d.Name(), ".env") && d.Name() != ".env.example") || d.Name() == ".credentials.json" {
			return nil
		}
		rel, relErr := filepath.Rel(root, path)
		if relErr != nil {
			return relErr
		}
		rel = filepath.ToSlash(rel)
		data, readErr := os.ReadFile(path)
		if readErr != nil {
			return readErr
		}
		out[rel] = data
		return nil
	})
	return out, err
}
