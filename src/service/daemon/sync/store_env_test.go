package sync_test

import (
	"context"
	"os"
	"path/filepath"
	"testing"

	dsync "github.com/ayushdevani01/shipyard/src/service/daemon/sync"
)

func clearMinIOEnv(t *testing.T) {
	t.Helper()
	for _, k := range []string{
		"MINIO_ENDPOINT",
		"MINIO_BUCKET",
		"MINIO_ACCESS_KEY",
		"MINIO_SECRET_KEY",
		"MINIO_ROOT_USER",
		"MINIO_ROOT_PASSWORD",
		"MINIO_PREFIX",
		"SHIPYARD_SYNC_PREFIX",
		"MINIO_USE_SSL",
		"MINIO_REGION",
		"SHIPYARD_SYNC_MIRROR",
	} {
		t.Setenv(k, "")
	}
}

func TestResolveStoreBackendNoMinIOUsesLocalFS(t *testing.T) {
	clearMinIOEnv(t)

	workDir := t.TempDir()
	backend, err := dsync.ResolveStoreBackend(workDir)
	if err != nil {
		t.Fatalf("ResolveStoreBackend: %v", err)
	}
	if backend.Kind != dsync.StoreLocal {
		t.Fatalf("Kind = %q, want %q", backend.Kind, dsync.StoreLocal)
	}
	wantMirror := filepath.Join(workDir, ".shipyard-mirror")
	if backend.MirrorDir != wantMirror {
		t.Fatalf("MirrorDir = %q, want %q", backend.MirrorDir, wantMirror)
	}
}

func TestStoreFromEnvNoMinIOUsesLocalFSAtMirror(t *testing.T) {
	clearMinIOEnv(t)

	workDir := t.TempDir()
	store, location, err := dsync.StoreFromEnv(workDir)
	if err != nil {
		t.Fatalf("StoreFromEnv: %v", err)
	}

	wantMirror := filepath.Join(workDir, ".shipyard-mirror")
	if location != wantMirror {
		t.Fatalf("location = %q, want %q", location, wantMirror)
	}
	if _, ok := store.(*dsync.LocalFS); !ok {
		t.Fatalf("store type = %T, want *sync.LocalFS", store)
	}

	ctx := context.Background()
	if err := store.Put(ctx, "probe.txt", []byte("ok")); err != nil {
		t.Fatalf("Put: %v", err)
	}
	if _, err := os.Stat(filepath.Join(wantMirror, "probe.txt")); err != nil {
		t.Fatalf("mirror file missing: %v", err)
	}
}

func TestDefaultMirrorDirHonorsOverride(t *testing.T) {
	clearMinIOEnv(t)
	t.Setenv("SHIPYARD_SYNC_MIRROR", filepath.Join(string(filepath.Separator), "custom", "mirror"))

	workDir := t.TempDir()
	got := dsync.DefaultMirrorDir(workDir)
	want := filepath.Join(string(filepath.Separator), "custom", "mirror")
	if got != want {
		t.Fatalf("DefaultMirrorDir = %q, want %q", got, want)
	}
}

func TestS3ConfigFromEnvParsesMinIO(t *testing.T) {
	clearMinIOEnv(t)

	t.Setenv("MINIO_ENDPOINT", "http://127.0.0.1:9000")
	t.Setenv("MINIO_BUCKET", "shipyard-projects")
	t.Setenv("MINIO_ACCESS_KEY", "shipyard")
	t.Setenv("MINIO_SECRET_KEY", "shipyardsecret")
	t.Setenv("SHIPYARD_SYNC_PREFIX", "proj-abc")
	t.Setenv("MINIO_USE_SSL", "0")
	t.Setenv("MINIO_REGION", "us-east-1")

	cfg, ok, err := dsync.S3ConfigFromEnv()
	if err != nil {
		t.Fatalf("S3ConfigFromEnv: %v", err)
	}
	if !ok {
		t.Fatal("ok = false, want true")
	}
	if cfg.Endpoint != "127.0.0.1:9000" {
		t.Errorf("Endpoint = %q, want host:port without scheme", cfg.Endpoint)
	}
	if cfg.Bucket != "shipyard-projects" {
		t.Errorf("Bucket = %q", cfg.Bucket)
	}
	if cfg.AccessKey != "shipyard" || cfg.SecretKey != "shipyardsecret" {
		t.Errorf("credentials = (%q, %q)", cfg.AccessKey, cfg.SecretKey)
	}
	if cfg.Prefix != "proj-abc" {
		t.Errorf("Prefix = %q", cfg.Prefix)
	}
	if cfg.UseSSL {
		t.Error("UseSSL = true, want false")
	}
	if cfg.Region != "us-east-1" {
		t.Errorf("Region = %q", cfg.Region)
	}
}

func TestS3ConfigFromEnvAcceptsRootCredentials(t *testing.T) {
	clearMinIOEnv(t)

	t.Setenv("MINIO_ENDPOINT", "localhost:9000")
	t.Setenv("MINIO_ROOT_USER", "shipyard")
	t.Setenv("MINIO_ROOT_PASSWORD", "shipyardsecret")

	cfg, ok, err := dsync.S3ConfigFromEnv()
	if err != nil {
		t.Fatalf("S3ConfigFromEnv: %v", err)
	}
	if !ok {
		t.Fatal("ok = false, want true")
	}
	if cfg.Bucket != "shipyard-projects" {
		t.Errorf("Bucket = %q, want default shipyard-projects", cfg.Bucket)
	}
	if cfg.AccessKey != "shipyard" || cfg.SecretKey != "shipyardsecret" {
		t.Fatalf("credentials = (%q, %q)", cfg.AccessKey, cfg.SecretKey)
	}
}

func TestResolveStoreBackendMinIOSelectsS3(t *testing.T) {
	clearMinIOEnv(t)

	t.Setenv("MINIO_ENDPOINT", "localhost:9000")
	t.Setenv("MINIO_BUCKET", "shipyard-projects")
	t.Setenv("MINIO_ACCESS_KEY", "k")
	t.Setenv("MINIO_SECRET_KEY", "s")

	backend, err := dsync.ResolveStoreBackend(t.TempDir())
	if err != nil {
		t.Fatalf("ResolveStoreBackend: %v", err)
	}
	if backend.Kind != dsync.StoreS3 {
		t.Fatalf("Kind = %q, want %q", backend.Kind, dsync.StoreS3)
	}
	if backend.S3.Endpoint != "localhost:9000" {
		t.Errorf("S3.Endpoint = %q", backend.S3.Endpoint)
	}

	store, err := dsync.NewStoreFromBackend(backend)
	if err != nil {
		t.Fatalf("NewStoreFromBackend: %v", err)
	}
	if _, ok := store.(*dsync.S3Store); !ok {
		t.Fatalf("store type = %T, want *sync.S3Store", store)
	}
}

func TestS3ConfigFromEnvPartialConfigErrors(t *testing.T) {
	clearMinIOEnv(t)
	t.Setenv("MINIO_ENDPOINT", "localhost:9000")

	_, ok, err := dsync.S3ConfigFromEnv()
	if err == nil {
		t.Fatal("error = nil, want partial-config error")
	}
	if ok {
		t.Fatal("ok = true, want false")
	}
}

func TestS3ConfigFromEnvSSLTrue(t *testing.T) {
	clearMinIOEnv(t)
	t.Setenv("MINIO_ENDPOINT", "localhost:9000")
	t.Setenv("MINIO_ACCESS_KEY", "k")
	t.Setenv("MINIO_SECRET_KEY", "s")
	t.Setenv("MINIO_USE_SSL", "true")

	cfg, ok, err := dsync.S3ConfigFromEnv()
	if err != nil {
		t.Fatalf("S3ConfigFromEnv: %v", err)
	}
	if !ok || !cfg.UseSSL {
		t.Fatalf("UseSSL = %v ok=%v, want true", cfg.UseSSL, ok)
	}
}

func TestS3ConfigFromEnvHTTPSInfersSSL(t *testing.T) {
	clearMinIOEnv(t)
	t.Setenv("MINIO_ENDPOINT", "https://minio.example.com:9000")
	t.Setenv("MINIO_ACCESS_KEY", "k")
	t.Setenv("MINIO_SECRET_KEY", "s")

	cfg, ok, err := dsync.S3ConfigFromEnv()
	if err != nil {
		t.Fatalf("S3ConfigFromEnv: %v", err)
	}
	if !ok {
		t.Fatal("ok = false, want true")
	}
	if cfg.Endpoint != "minio.example.com:9000" {
		t.Errorf("Endpoint = %q", cfg.Endpoint)
	}
	if !cfg.UseSSL {
		t.Error("UseSSL = false, want true when endpoint scheme is https")
	}
}

func TestS3ConfigFromEnvHTTPSOverrideSSLOff(t *testing.T) {
	clearMinIOEnv(t)
	t.Setenv("MINIO_ENDPOINT", "https://minio.example.com:9000")
	t.Setenv("MINIO_ACCESS_KEY", "k")
	t.Setenv("MINIO_SECRET_KEY", "s")
	t.Setenv("MINIO_USE_SSL", "0")

	cfg, ok, err := dsync.S3ConfigFromEnv()
	if err != nil {
		t.Fatalf("S3ConfigFromEnv: %v", err)
	}
	if !ok {
		t.Fatal("ok = false, want true")
	}
	if cfg.UseSSL {
		t.Error("UseSSL = true, want false when MINIO_USE_SSL=0 overrides https")
	}
}

func TestStoreFromEnvPartialConfigErrors(t *testing.T) {
	clearMinIOEnv(t)
	t.Setenv("MINIO_ENDPOINT", "localhost:9000")

	_, _, err := dsync.StoreFromEnv(t.TempDir())
	if err == nil {
		t.Fatal("error = nil, want partial-config error from StoreFromEnv")
	}
}
