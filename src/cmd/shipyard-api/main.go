package main

import (
	"context"
	"log"
	"net/http"
	"os"
	"os/signal"
	"path/filepath"
	"strconv"
	"strings"
	"syscall"
	"time"

	httpapi "github.com/ayushdevani01/shipyard/src/handler/http"
	"github.com/ayushdevani01/shipyard/src/repo"
	"github.com/ayushdevani01/shipyard/src/service/auth"
	"github.com/ayushdevani01/shipyard/src/service/deploy"
	githubapp "github.com/ayushdevani01/shipyard/src/service/github"
	"github.com/ayushdevani01/shipyard/src/service/launchpad"
	"github.com/ayushdevani01/shipyard/src/service/microvm"
	"github.com/ayushdevani01/shipyard/src/service/orch"
	"github.com/ayushdevani01/shipyard/src/service/postgres"
	"github.com/ayushdevani01/shipyard/src/service/preview"
	"github.com/ayushdevani01/shipyard/src/service/ratelimit"
	"github.com/ayushdevani01/shipyard/src/service/secrets"
	"github.com/ayushdevani01/shipyard/src/service/stream"
)

func main() {
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	st, closeStore := openStore(ctx)
	defer closeStore()

	pg := openPostgres()
	if c, ok := pg.(interface{ Close() }); ok {
		defer c.Close()
	}

	kms := openKMS()

	limiter := openLimiter()
	githubCfg := auth.GitHubConfigFromEnv()
	if githubCfg.LocalDemo && !auth.IsLoopbackHost(envOr("SHIPYARD_API_ADDR", "127.0.0.1:8088")) {
		log.Fatal("local demo must bind to a loopback address")
	}
	githubAuth, err := auth.NewGitHubAuth(githubCfg)
	if err != nil {
		log.Fatalf("GitHub sign-in: %v", err)
	}

	deployer, deployMode := openDeployer()

	vmClient, vmMode, err := microvm.ClientFromEnv()
	if err != nil {
		log.Fatalf("microvm: %v", err)
	}

	o := orch.New(orch.Config{
		Store:          st,
		Postgres:       pg,
		MicroVM:        vmClient,
		Hub:            stream.NewHub(),
		Deployer:       deployer,
		Envelope:       secrets.NewEnvelope(kms),
		TemplatesDir:   envOr("SHIPYARD_TEMPLATES_DIR", "templates"),
		WorkspaceRoot:  envOr("SHIPYARD_WORKSPACE_ROOT", "workspace"),
		PreviewBaseURL: envOr("SHIPYARD_PREVIEW_BASE_URL", "http://127.0.0.1:3000"),
		DaemonAddr:     envOr("SHIPYARD_DAEMON_ADDR", "127.0.0.1:50051"),
		// SHIPYARD_HOOKS_ADDR: base URL control-plane uses to POST lifecycle hooks (not daemon bind).
		HooksAddr:     envOr("SHIPYARD_HOOKS_ADDR", "http://127.0.0.1:9100"),
		WebhookSecret: []byte(os.Getenv("GITHUB_WEBHOOK_SECRET")),
		ModelRelayURL: githubAuth.AppOrigin() + "/api/v1/model-relay",
	})
	startComputeReapers(ctx, o, vmClient, vmMode)
	if vmMode == "fargate" {
		root := envOr("SHIPYARD_PUBLISH_ROOT", filepath.Join(filepath.Dir(envOr("SHIPYARD_WORKSPACE_ROOT", "/var/lib/shipyard/workspace")), "state", "published"))
		if err := o.EnableStaticPublishing(ctx, root, envOr("SHIPYARD_BASE_DOMAIN", "ship-yard.page")); err != nil {
			log.Fatalf("static publishing: %v", err)
		}
		defer o.ClosePublishing()
		staticServer := &http.Server{Addr: "127.0.0.1:8090", Handler: o.WebsiteHandler(), ReadHeaderTimeout: 10 * time.Second, IdleTimeout: 60 * time.Second}
		go func() {
			if err := staticServer.ListenAndServe(); err != nil && err != http.ErrServerClosed {
				log.Fatalf("static gateway: %v", err)
			}
		}()
		defer staticServer.Close()
	}
	importApp, err := githubapp.LoadRepositoryApp("GITHUB_IMPORT")
	if err != nil {
		log.Fatalf("GitHub import configuration: %v", err)
	}
	publishApp, err := githubapp.LoadRepositoryApp("GITHUB_PUBLISH")
	if err != nil {
		log.Fatalf("GitHub publish configuration: %v", err)
	}
	githubAccess := githubapp.NewAccess(githubapp.AccessConfig{Import: importApp, Publish: publishApp, Store: st, Envelope: secrets.NewEnvelope(kms), Workspace: o, AppURL: githubCfg.AppURL})
	if os.Getenv("SHIPYARD_LAUNCHPAD_API_URL") != "" || os.Getenv("SHIPYARD_LAUNCHPAD_SECRET") != "" {
		metadata, ok := st.(*repo.MongoStore)
		if !ok {
			var err error
			metadata, err = repo.NewMongoStore(ctx, os.Getenv("MONGO_URI"), envOr("MONGO_DB", "shipyard"))
			if err != nil {
				log.Fatalf("LaunchPad metadata store: %v", err)
			}
			defer metadata.Close(context.Background())
		}
		jobs, err := launchpad.NewMongoStore(ctx, metadata.Database())
		if err != nil {
			log.Fatalf("LaunchPad indexes: %v", err)
		}
		if err := o.EnableLaunchPad(ctx, launchpad.Config{Store: jobs, GitHub: githubAccess, Origin: os.Getenv("SHIPYARD_LAUNCHPAD_API_URL"), Secret: os.Getenv("SHIPYARD_LAUNCHPAD_SECRET"), Root: envOr("SHIPYARD_LAUNCHPAD_STATE_DIR", "/var/lib/shipyard/state/launchpad"), Projects: launchpad.ProjectIDs(os.Getenv("SHIPYARD_LAUNCHPAD_PROJECT_IDS"))}); err != nil {
			log.Fatalf("LaunchPad configuration: %v", err)
		}
		defer o.CloseLaunchPad()
	}
	previewGateway, err := preview.New(envOr("SHIPYARD_PREVIEW_PUBLIC_URL", "http://127.0.0.1:8089"), o.PreviewTarget)
	if err != nil {
		log.Fatalf("preview: %v", err)
	}
	if previewGateway.BaseURL == githubAuth.AppOrigin() {
		log.Fatal("preview must use a separate browser origin from the dashboard")
	}
	previewRoutes := http.NewServeMux()
	previewRoutes.HandleFunc("GET /starters/{id}/{asset...}", func(w http.ResponseWriter, r *http.Request) {
		o.ServeStarterPreview(w, r, githubAuth.AppOrigin())
	})
	previewRoutes.Handle("/", previewGateway)
	previewServer := &http.Server{Addr: envOr("SHIPYARD_PREVIEW_ADDR", "127.0.0.1:8089"), Handler: previewRoutes, ReadHeaderTimeout: 10 * time.Second}
	go func() {
		if err := previewServer.ListenAndServe(); err != nil && err != http.ErrServerClosed {
			log.Printf("preview gateway: %v", err)
		}
	}()

	handler := httpapi.NewServer(httpapi.Config{
		Orchestrator: o,
		Limiter:      limiter,
		GitHubAuth:   githubAuth,
		GitHubAccess: githubAccess,
		Preview:      previewGateway,
		Profiles:     st,
	})

	addr := envOr("SHIPYARD_API_ADDR", "127.0.0.1:8088")
	srv := &http.Server{Addr: addr, Handler: handler}

	go func() {
		log.Printf("shipyard-api listening on %s (github_auth=%v memory_store=%v deploy_mode=%s microvm=%s)", addr, githubAuth.Configured(), os.Getenv("SHIPYARD_MEMORY_STORE") == "1", deployMode, vmMode)
		if err := srv.ListenAndServe(); err != nil && err != http.ErrServerClosed {
			log.Fatalf("listen: %v", err)
		}
	}()

	<-ctx.Done()
	shutdownCtx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	_ = previewServer.Shutdown(shutdownCtx)
	if err := srv.Shutdown(shutdownCtx); err != nil {
		log.Printf("shutdown: %v", err)
	}
}

// startComputeReapers bounds cost for backends that cannot suspend: projects idle
// longer than SHIPYARD_FARGATE_IDLE_MINUTES (default 30) are stopped, and any task
// older than SHIPYARD_FARGATE_MAX_AGE_HOURS (default 3) is stopped regardless, which
// also covers tasks left behind by an API restart. The workspace persists on EFS.
func startComputeReapers(ctx context.Context, o *orch.Orchestrator, client microvm.Client, mode string) {
	if mode != "fargate" {
		return
	}
	idle := time.Duration(envInt("SHIPYARD_FARGATE_IDLE_MINUTES", 30)) * time.Minute
	maxAge := time.Duration(envInt("SHIPYARD_FARGATE_MAX_AGE_HOURS", 3)) * time.Hour
	o.StartIdleReaper(ctx, idle, time.Minute)
	reaper, ok := client.(microvm.Reaper)
	if !ok {
		return
	}
	go func() {
		t := time.NewTicker(10 * time.Minute)
		defer t.Stop()
		for {
			select {
			case <-ctx.Done():
				return
			case <-t.C:
				if n, err := reaper.ReapOlderThan(ctx, maxAge); err != nil {
					log.Printf("compute reaper: %v", err)
				} else if n > 0 {
					log.Printf("compute reaper: stopped %d task(s) older than %s", n, maxAge)
				}
			}
		}
	}()
	log.Printf("compute reapers: idle=%s max-age=%s", idle, maxAge)
}

func envInt(key string, fallback int) int {
	if v, err := strconv.Atoi(strings.TrimSpace(os.Getenv(key))); err == nil && v > 0 {
		return v
	}
	return fallback
}

func openStore(ctx context.Context) (repo.Store, func()) {
	if os.Getenv("SHIPYARD_MEMORY_STORE") == "1" {
		if path := os.Getenv("SHIPYARD_LOCAL_STATE"); path != "" {
			store, err := repo.NewFileStore(path)
			if err != nil {
				log.Fatalf("local store: %v", err)
			}
			return store, func() {}
		}
		return repo.NewMemoryStore(), func() {}
	}
	uri := os.Getenv("MONGO_URI")
	if uri == "" {
		uri = "mongodb://127.0.0.1:27017"
	}
	dbName := envOr("MONGO_DB", "shipyard")
	ms, err := repo.NewMongoStore(ctx, uri, dbName)
	if err != nil {
		log.Fatalf("mongo: %v", err)
	}
	if err := ms.EnsureIndexes(ctx); err != nil {
		log.Fatalf("mongo indexes: %v", err)
	}
	return ms, func() { _ = ms.Close(context.Background()) }
}

func openPostgres() postgres.Provisioner {
	if os.Getenv("SHIPYARD_MEMORY_STORE") == "1" {
		return postgres.NewMemory()
	}
	admin, err := postgres.NewProvisioner(postgres.AdminURL())
	if err != nil {
		log.Fatalf("postgres: %v", err)
	}
	return admin
}

func openLimiter() ratelimit.Limiter {
	lim, backend, err := ratelimit.LimiterFromEnv(ratelimit.DefaultConfig())
	if err != nil {
		log.Fatalf("ratelimit: %v", err)
	}
	log.Printf("ratelimit: backend=%s", backend)
	return lim
}

func openDeployer() (*deploy.Service, string) {
	baseDomain := envOr("SHIPYARD_BASE_DOMAIN", "shipyard.local")
	builder, runner, router, mode, err := deploy.ComponentsFromEnv()
	if err != nil {
		log.Fatalf("deploy: %v", err)
	}
	return deploy.NewService(deploy.Config{BaseDomain: baseDomain}, builder, runner, router), string(mode)
}

func openKMS() secrets.KMS {
	if aws := secrets.NewAwsKMSFromEnv(); aws.Configured() {
		log.Print("secrets: using AWS KMS envelope")
		return aws
	}
	kms, err := secrets.NewLocalKMSFromEnv()
	if err != nil {
		if os.Getenv("GITHUB_IMPORT_CLIENT_ID") != "" || os.Getenv("GITHUB_PUBLISH_CLIENT_ID") != "" {
			log.Fatal("GitHub repository connections require SHIPYARD_AES_KEY or a configured KMS; the development fallback is disabled")
		}
		log.Printf("secrets: using dev envelope (%v)", err)
		key, keyErr := secrets.KeyFromBytes([]byte("dev-shipyard-local-master-key!!"))
		if keyErr != nil {
			log.Fatalf("secrets: %v", keyErr)
		}
		kms, err = secrets.NewLocalKMS(key)
		if err != nil {
			log.Fatalf("secrets: %v", err)
		}
	}
	return kms
}

func envOr(key, fallback string) string {
	if v := os.Getenv(key); v != "" {
		return v
	}
	return fallback
}
