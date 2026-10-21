package hooks_test

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/ayushdevani01/shipyard/src/handler/hooks"
)

func TestRunRejectsOversizedPayload(t *testing.T) {
	t.Parallel()

	dir := t.TempDir()
	srv := hooks.NewServer(hooks.WithEnvDir(dir))

	body, err := json.Marshal(map[string]string{
		"microvmId":      "vm-1",
		"runHookPayload": strings.Repeat("x", 4097),
	})
	if err != nil {
		t.Fatalf("marshal: %v", err)
	}

	req := httptest.NewRequest(http.MethodPost, "/aws/lambda-microvms/runtime/v1/run", bytes.NewReader(body))
	rec := httptest.NewRecorder()
	srv.Handler().ServeHTTP(rec, req)

	if rec.Code != http.StatusBadRequest {
		t.Fatalf("status = %d, want 400", rec.Code)
	}
}

func TestRunRejectsRawKeyValuePayload(t *testing.T) {
	t.Parallel()

	dir := t.TempDir()
	workDir := t.TempDir()
	srv := hooks.NewServer(hooks.WithEnvDir(dir), hooks.WithWorkDir(workDir))

	body, err := json.Marshal(map[string]string{
		"microvmId":      "vm-raw",
		"runHookPayload": "OPENAI_API_KEY=sk-secret",
	})
	if err != nil {
		t.Fatalf("marshal: %v", err)
	}

	req := httptest.NewRequest(http.MethodPost, "/aws/lambda-microvms/runtime/v1/run", bytes.NewReader(body))
	rec := httptest.NewRecorder()
	srv.Handler().ServeHTTP(rec, req)

	if rec.Code != http.StatusBadRequest {
		t.Fatalf("status = %d, want 400", rec.Code)
	}
	if !strings.Contains(rec.Body.String(), "REF:") {
		t.Fatalf("body = %q, want REF rejection message", rec.Body.String())
	}
}

func TestRunWritesRefPayloadToEnvFile(t *testing.T) {
	t.Parallel()

	dir := t.TempDir()
	workDir := t.TempDir()
	srv := hooks.NewServer(hooks.WithEnvDir(dir), hooks.WithWorkDir(workDir))

	payload := "REF:.shipyard/secrets.env"
	body, err := json.Marshal(map[string]string{
		"microvmId":      "vm-42",
		"runHookPayload": payload,
	})
	if err != nil {
		t.Fatalf("marshal: %v", err)
	}

	req := httptest.NewRequest(http.MethodPost, "/aws/lambda-microvms/runtime/v1/run", bytes.NewReader(body))
	rec := httptest.NewRecorder()
	srv.Handler().ServeHTTP(rec, req)

	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d, want 200; body=%s", rec.Code, rec.Body.String())
	}

	envPath := srv.LastEnvFile()
	if envPath == "" {
		t.Fatal("expected env file path to be recorded")
	}
	if !strings.HasPrefix(envPath, dir) {
		t.Fatalf("env file %q not under %q", envPath, dir)
	}

	data, err := os.ReadFile(envPath)
	if err != nil {
		t.Fatalf("read env file: %v", err)
	}
	if string(data) != payload {
		t.Fatalf("env file = %q, want %q", string(data), payload)
	}

	secretsPath := filepath.Join(workDir, ".shipyard", "secrets.env")
	if _, err := os.Stat(secretsPath); !os.IsNotExist(err) {
		t.Fatalf("secrets.env should not be created from REF payload, err=%v", err)
	}
}

func TestRunRefPayloadDoesNotOverwriteSecretsEnv(t *testing.T) {
	t.Parallel()

	dir := t.TempDir()
	workDir := t.TempDir()
	secretsDir := filepath.Join(workDir, ".shipyard")
	if err := os.MkdirAll(secretsDir, 0o700); err != nil {
		t.Fatalf("mkdir: %v", err)
	}
	existing := "OPENAI_API_KEY=already-there\n"
	if err := os.WriteFile(filepath.Join(secretsDir, "secrets.env"), []byte(existing), 0o600); err != nil {
		t.Fatalf("write: %v", err)
	}

	srv := hooks.NewServer(hooks.WithEnvDir(dir), hooks.WithWorkDir(workDir))
	body, err := json.Marshal(map[string]string{
		"microvmId":      "vm-ref",
		"runHookPayload": "REF:.shipyard/secrets.env",
	})
	if err != nil {
		t.Fatalf("marshal: %v", err)
	}

	req := httptest.NewRequest(http.MethodPost, "/aws/lambda-microvms/runtime/v1/run", bytes.NewReader(body))
	rec := httptest.NewRecorder()
	srv.Handler().ServeHTTP(rec, req)

	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d, want 200", rec.Code)
	}

	got, err := os.ReadFile(filepath.Join(secretsDir, "secrets.env"))
	if err != nil {
		t.Fatalf("read secrets.env: %v", err)
	}
	if string(got) != existing {
		t.Fatalf("secrets.env overwritten: got %q, want %q", string(got), existing)
	}
}

func TestRunAcceptsMaxRefPayload(t *testing.T) {
	t.Parallel()

	dir := t.TempDir()
	srv := hooks.NewServer(hooks.WithEnvDir(dir))

	payload := "REF:" + strings.Repeat("a", 4096-len("REF:"))
	body, err := json.Marshal(map[string]string{
		"microvmId":      "vm-max",
		"runHookPayload": payload,
	})
	if err != nil {
		t.Fatalf("marshal: %v", err)
	}

	req := httptest.NewRequest(http.MethodPost, "/aws/lambda-microvms/runtime/v1/run", bytes.NewReader(body))
	rec := httptest.NewRecorder()
	srv.Handler().ServeHTTP(rec, req)

	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d, want 200", rec.Code)
	}
}

func TestHealth(t *testing.T) {
	t.Parallel()

	srv := hooks.NewServer()
	req := httptest.NewRequest(http.MethodGet, "/health", nil)
	rec := httptest.NewRecorder()
	srv.Handler().ServeHTTP(rec, req)

	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d, want 200", rec.Code)
	}
}

func TestNoInitRoute(t *testing.T) {
	t.Parallel()

	srv := hooks.NewServer()
	req := httptest.NewRequest(http.MethodPost, "/init", nil)
	rec := httptest.NewRecorder()
	srv.Handler().ServeHTTP(rec, req)

	if rec.Code != http.StatusNotFound {
		t.Fatalf("status = %d, want 404", rec.Code)
	}
}

func TestReadyHook(t *testing.T) {
	t.Parallel()

	srv := hooks.NewServer()

	post := httptest.NewRequest(http.MethodPost, "/aws/lambda-microvms/runtime/v1/ready", io.NopCloser(strings.NewReader("{}")))
	postRec := httptest.NewRecorder()
	srv.Handler().ServeHTTP(postRec, post)
	if postRec.Code != http.StatusOK {
		t.Fatalf("POST status = %d, want 200", postRec.Code)
	}

	get := httptest.NewRequest(http.MethodGet, "/aws/lambda-microvms/runtime/v1/ready", nil)
	getRec := httptest.NewRecorder()
	srv.Handler().ServeHTTP(getRec, get)
	if getRec.Code != http.StatusMethodNotAllowed {
		t.Fatalf("GET status = %d, want 405", getRec.Code)
	}
}

func TestValidateHook(t *testing.T) {
	t.Parallel()

	srv := hooks.NewServer()

	post := httptest.NewRequest(http.MethodPost, "/aws/lambda-microvms/runtime/v1/validate", io.NopCloser(strings.NewReader("{}")))
	postRec := httptest.NewRecorder()
	srv.Handler().ServeHTTP(postRec, post)
	if postRec.Code != http.StatusOK {
		t.Fatalf("POST status = %d, want 200", postRec.Code)
	}

	get := httptest.NewRequest(http.MethodGet, "/aws/lambda-microvms/runtime/v1/validate", nil)
	getRec := httptest.NewRecorder()
	srv.Handler().ServeHTTP(getRec, get)
	if getRec.Code != http.StatusMethodNotAllowed {
		t.Fatalf("GET status = %d, want 405", getRec.Code)
	}
}

func TestLifecycleHooksExist(t *testing.T) {
	t.Parallel()

	srv := hooks.NewServer()
	paths := []string{
		"/aws/lambda-microvms/runtime/v1/ready",
		"/aws/lambda-microvms/runtime/v1/validate",
		"/aws/lambda-microvms/runtime/v1/resume",
		"/aws/lambda-microvms/runtime/v1/suspend",
		"/aws/lambda-microvms/runtime/v1/terminate",
	}

	for _, path := range paths {
		req := httptest.NewRequest(http.MethodPost, path, io.NopCloser(strings.NewReader("{}")))
		rec := httptest.NewRecorder()
		srv.Handler().ServeHTTP(rec, req)
		if rec.Code != http.StatusOK {
			t.Fatalf("%s status = %d, want 200", path, rec.Code)
		}
	}
}

func TestSuspendTerminateInvokeLifecycleFlush(t *testing.T) {
	t.Parallel()

	var calls int
	srv := hooks.NewServer(hooks.WithLifecycleFlush(func(ctx context.Context) error {
		calls++
		return nil
	}))
	h := srv.Handler()
	for _, path := range []string{
		"/aws/lambda-microvms/runtime/v1/suspend",
		"/aws/lambda-microvms/runtime/v1/terminate",
	} {
		req := httptest.NewRequest(http.MethodPost, path, io.NopCloser(strings.NewReader("{}")))
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, req)
		if rec.Code != http.StatusOK {
			t.Fatalf("%s status = %d, want 200", path, rec.Code)
		}
	}
	if calls != 2 {
		t.Fatalf("flush calls = %d, want 2", calls)
	}

	// ready/resume must not flush
	for _, path := range []string{
		"/aws/lambda-microvms/runtime/v1/ready",
		"/aws/lambda-microvms/runtime/v1/resume",
	} {
		req := httptest.NewRequest(http.MethodPost, path, io.NopCloser(strings.NewReader("{}")))
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, req)
		if rec.Code != http.StatusOK {
			t.Fatalf("%s status = %d, want 200", path, rec.Code)
		}
	}
	if calls != 2 {
		t.Fatalf("flush calls after ready/resume = %d, want 2", calls)
	}
}

func TestSuspendStopBeforeFlush(t *testing.T) {
	t.Parallel()

	var order []string
	srv := hooks.NewServer(
		hooks.WithLifecycleStop(func(ctx context.Context) error {
			order = append(order, "stop")
			return nil
		}),
		hooks.WithLifecycleFlush(func(ctx context.Context) error {
			order = append(order, "flush")
			return nil
		}),
	)
	req := httptest.NewRequest(http.MethodPost, "/aws/lambda-microvms/runtime/v1/suspend", io.NopCloser(strings.NewReader("{}")))
	rec := httptest.NewRecorder()
	srv.Handler().ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d, want 200", rec.Code)
	}
	if len(order) != 2 || order[0] != "stop" || order[1] != "flush" {
		t.Fatalf("order = %v, want [stop flush]", order)
	}
}

func TestSuspendStopErrorReturns500WithoutFlush(t *testing.T) {
	t.Parallel()

	var flushed bool
	srv := hooks.NewServer(
		hooks.WithLifecycleStop(func(ctx context.Context) error {
			return errors.New("kill failed")
		}),
		hooks.WithLifecycleFlush(func(ctx context.Context) error {
			flushed = true
			return nil
		}),
	)
	req := httptest.NewRequest(http.MethodPost, "/aws/lambda-microvms/runtime/v1/terminate", io.NopCloser(strings.NewReader("{}")))
	rec := httptest.NewRecorder()
	srv.Handler().ServeHTTP(rec, req)
	if rec.Code != http.StatusInternalServerError {
		t.Fatalf("status = %d, want 500", rec.Code)
	}
	if flushed {
		t.Fatal("flush must not run after stop error")
	}
}

func TestSuspendFlushErrorReturns500(t *testing.T) {
	t.Parallel()

	srv := hooks.NewServer(hooks.WithLifecycleFlush(func(ctx context.Context) error {
		return errors.New("flush failed")
	}))
	req := httptest.NewRequest(http.MethodPost, "/aws/lambda-microvms/runtime/v1/suspend", io.NopCloser(strings.NewReader("{}")))
	rec := httptest.NewRecorder()
	srv.Handler().ServeHTTP(rec, req)
	if rec.Code != http.StatusInternalServerError {
		t.Fatalf("status = %d, want 500", rec.Code)
	}
}

func TestUnknownRoute404(t *testing.T) {
	t.Parallel()

	srv := hooks.NewServer()
	req := httptest.NewRequest(http.MethodGet, "/aws/lambda-microvms/runtime/v1/unknown", nil)
	rec := httptest.NewRecorder()
	srv.Handler().ServeHTTP(rec, req)

	if rec.Code != http.StatusNotFound {
		t.Fatalf("status = %d, want 404", rec.Code)
	}
}

func TestLifecycleMethodGuardsAndStalePaths(t *testing.T) {
	t.Parallel()

	srv := hooks.NewServer()
	h := srv.Handler()

	lifecycle := []string{
		"/aws/lambda-microvms/runtime/v1/run",
		"/aws/lambda-microvms/runtime/v1/resume",
		"/aws/lambda-microvms/runtime/v1/suspend",
		"/aws/lambda-microvms/runtime/v1/terminate",
	}
	for _, path := range lifecycle {
		req := httptest.NewRequest(http.MethodGet, path, nil)
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, req)
		if rec.Code != http.StatusMethodNotAllowed {
			t.Fatalf("GET %s status = %d, want 405", path, rec.Code)
		}
	}

	postHealth := httptest.NewRequest(http.MethodPost, "/health", nil)
	healthRec := httptest.NewRecorder()
	h.ServeHTTP(healthRec, postHealth)
	if healthRec.Code != http.StatusMethodNotAllowed {
		t.Fatalf("POST /health status = %d, want 405", healthRec.Code)
	}

	stale := []string{"/run", "/resume", "/suspend", "/terminate", "/init"}
	for _, path := range stale {
		req := httptest.NewRequest(http.MethodPost, path, io.NopCloser(strings.NewReader("{}")))
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, req)
		if rec.Code != http.StatusNotFound {
			t.Fatalf("POST %s status = %d, want 404", path, rec.Code)
		}
	}
}

func TestRunRejectsInvalidJSON(t *testing.T) {
	t.Parallel()

	srv := hooks.NewServer(hooks.WithEnvDir(t.TempDir()))
	req := httptest.NewRequest(http.MethodPost, "/aws/lambda-microvms/runtime/v1/run", strings.NewReader("{"))
	rec := httptest.NewRecorder()
	srv.Handler().ServeHTTP(rec, req)
	if rec.Code != http.StatusBadRequest {
		t.Fatalf("status = %d, want 400", rec.Code)
	}
}

func TestEnvFileUsesTempWhenDirUnset(t *testing.T) {
	t.Parallel()

	srv := hooks.NewServer()
	body, err := json.Marshal(map[string]string{
		"microvmId":      "vm-tmp",
		"runHookPayload": "REF:.shipyard/secrets.env",
	})
	if err != nil {
		t.Fatalf("marshal: %v", err)
	}

	req := httptest.NewRequest(http.MethodPost, "/aws/lambda-microvms/runtime/v1/run", bytes.NewReader(body))
	rec := httptest.NewRecorder()
	srv.Handler().ServeHTTP(rec, req)

	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d, want 200", rec.Code)
	}

	envPath := srv.LastEnvFile()
	if envPath == "" {
		t.Fatal("expected env file path")
	}
	if filepath.Base(filepath.Dir(envPath)) == "" {
		t.Fatalf("unexpected env path %q", envPath)
	}
}
