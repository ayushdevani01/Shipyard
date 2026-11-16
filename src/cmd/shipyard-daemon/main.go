package main

import (
	"context"
	"flag"
	"log"
	"net"
	"net/http"
	"os"
	"os/signal"
	"path/filepath"
	"syscall"
	"time"

	shipyardv1 "github.com/ayushdevani01/shipyard/gen/shipyard/v1"
	daemonrpc "github.com/ayushdevani01/shipyard/src/handler/grpc"
	"github.com/ayushdevani01/shipyard/src/handler/hooks"
	"github.com/ayushdevani01/shipyard/src/service/daemon/sync"
	"google.golang.org/grpc"
	"google.golang.org/grpc/keepalive"
)

func main() {
	defaultWorkDir := envOr("SHIPYARD_WORK_DIR", ".")
	workDirFlag := flag.String("work-dir", defaultWorkDir, "workspace directory for agent runs")
	flag.Parse()

	workDir, err := filepath.Abs(*workDirFlag)
	if err != nil {
		log.Fatalf("work-dir: %v", err)
	}
	if err := os.MkdirAll(workDir, 0o755); err != nil {
		log.Fatalf("mkdir work-dir: %v", err)
	}

	grpcAddr := envOr("SHIPYARD_DAEMON_GRPC", "127.0.0.1:50051")
	// SHIPYARD_HOOKS_LISTEN: local bind address (host:port) for the hooks HTTP server.
	// SHIPYARD_HOOKS_ADDR: advertised base URL for control-plane callers; only used here
	// as a listen fallback when LISTEN is unset (scheme/path stripped before bind).
	hooksListen := hooks.ResolveListenAddr(
		os.Getenv("SHIPYARD_HOOKS_LISTEN"),
		os.Getenv("SHIPYARD_HOOKS_ADDR"),
		"127.0.0.1:9100",
	)

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	hooksSrv := hooks.NewServer(
		hooks.WithEnvDir(filepath.Join(workDir, ".shipyard", "env")),
		hooks.WithWorkDir(workDir),
	)
	httpSrv := &http.Server{
		Addr:    hooksListen,
		Handler: hooksSrv.Handler(),
	}
	go func() {
		log.Printf("hooks listening on %s", hooksListen)
		if err := httpSrv.ListenAndServe(); err != nil && err != http.ErrServerClosed {
			log.Printf("hooks server: %v", err)
		}
	}()

	var syncDaemon *sync.Daemon
	if os.Getenv("SHIPYARD_SYNC") == "1" {
		store, location, storeErr := sync.StoreFromEnv(workDir)
		if storeErr != nil {
			log.Fatalf("sync store: %v", storeErr)
		}
		syncDaemon, err = sync.New(sync.Config{WorkDir: workDir, Store: store})
		if err != nil {
			log.Fatalf("sync: %v", err)
		}
		if err := syncDaemon.Restore(ctx); err != nil {
			log.Printf("sync restore: %v", err)
		}
		if err := syncDaemon.Start(ctx); err != nil {
			log.Fatalf("sync start: %v", err)
		}
		hooksSrv.SetLifecycleFlush(syncDaemon.Flush)
		log.Printf("sync enabled: work=%s store=%s", workDir, location)
	}

	// Keepalive detects dead bidi Session peers (partitions) without relying on TCP alone.
	grpcSrv := grpc.NewServer(
		grpc.KeepaliveParams(keepalive.ServerParameters{
			Time:    30 * time.Second,
			Timeout: 5 * time.Second,
		}),
		grpc.KeepaliveEnforcementPolicy(keepalive.EnforcementPolicy{
			MinTime:             5 * time.Second,
			PermitWithoutStream: true,
		}),
	)
	daemonSrv := daemonrpc.NewServer(daemonrpc.Config{
		WorkDir:         workDir,
		PreviewURL:      os.Getenv("SHIPYARD_PREVIEW_URL"),
		StartApp:        os.Getenv("SHIPYARD_START_APP") == "1",
		LocalWorkspaces: os.Getenv("SHIPYARD_LOCAL_WORKSPACES") == "1",
		PreviewHost:     os.Getenv("SHIPYARD_PREVIEW_HOST"),
	})
	// §9.18: suspend/terminate stop agents before flush.
	hooksSrv.SetLifecycleStop(func(context.Context) error {
		daemonSrv.KillAgents()
		return nil
	})
	shipyardv1.RegisterAgentDaemonServer(grpcSrv, daemonSrv)

	lis, err := net.Listen("tcp", grpcAddr)
	if err != nil {
		log.Fatalf("grpc listen: %v", err)
	}
	go func() {
		log.Printf("grpc listening on %s (work-dir=%s)", grpcAddr, workDir)
		if err := grpcSrv.Serve(lis); err != nil {
			log.Printf("grpc server: %v", err)
		}
	}()

	<-ctx.Done()
	log.Println("shutting down")
	daemonSrv.KillAgents()

	shutdownCtx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	_ = httpSrv.Shutdown(shutdownCtx)
	grpcSrv.GracefulStop()
	if syncDaemon != nil {
		_ = syncDaemon.Stop()
	}
}

func envOr(key, fallback string) string {
	if v := os.Getenv(key); v != "" {
		return v
	}
	return fallback
}
