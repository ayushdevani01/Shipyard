package agents

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"reflect"
	"runtime"
	"testing"

	"github.com/ayushdevani01/shipyard/src/service/daemon/opencode"
)

func TestOpenCodeRunArgsOneShot(t *testing.T) {
	got := openCodeRunArgs("openai/gpt-4", "build a todo app", "")
	want := []string{"run", "--format", "json", "--continue", "--model", "openai/gpt-4", "build a todo app"}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("openCodeRunArgs = %#v, want %#v", got, want)
	}
}

func TestOpenCodeRunArgsWithoutModel(t *testing.T) {
	got := openCodeRunArgs("", "hello", "")
	want := []string{"run", "--format", "json", "--continue", "hello"}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("openCodeRunArgs = %#v, want %#v", got, want)
	}
}

func TestOpenCodeRunArgsWithAttach(t *testing.T) {
	got := openCodeRunArgs("test/model", "prompt text", "http://127.0.0.1:4096")
	want := []string{
		"run",
		"--attach", "http://127.0.0.1:4096",
		"--format", "json",
		"--continue",
		"--model", "test/model",
		"prompt text",
	}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("openCodeRunArgs = %#v, want %#v", got, want)
	}
}

func TestOpenCodeServeURLFromEnvMap(t *testing.T) {
	got := openCodeServeURL(map[string]string{"OPENCODE_SERVE_URL": "http://localhost:4096"})
	if got != "http://localhost:4096" {
		t.Fatalf("openCodeServeURL = %q, want http://localhost:4096", got)
	}
}

func TestOpenCodeServeURLFromProcessEnv(t *testing.T) {
	t.Setenv("OPENCODE_SERVE_URL", "http://127.0.0.1:5000")
	got := openCodeServeURL(nil)
	if got != "http://127.0.0.1:5000" {
		t.Fatalf("openCodeServeURL = %q, want http://127.0.0.1:5000", got)
	}
}

func TestOpenCodeServeURLEmpty(t *testing.T) {
	t.Setenv("OPENCODE_SERVE_URL", "")
	if got := openCodeServeURL(nil); got != "" {
		t.Fatalf("openCodeServeURL = %q, want empty", got)
	}
	if got := openCodeServeURL(map[string]string{}); got != "" {
		t.Fatalf("openCodeServeURL = %q, want empty", got)
	}
}

func TestMapOpenCodeEventServeTypes(t *testing.T) {
	tests := []struct {
		eventType string
		text      string
		wantType  EventType
	}{
		{"thinking", "reasoning…", EventAgentThinking},
		{"error", "boom", EventError},
		{"log", "delta text", EventBuildLog},
		{"unknown", "misc", EventBuildLog},
	}
	for _, tc := range tests {
		got := mapOpenCodeEvent(tc.eventType, tc.text)
		if got.Type != tc.wantType || got.Text != tc.text {
			t.Fatalf("mapOpenCodeEvent(%q, %q) = %+v, want type=%q text=%q",
				tc.eventType, tc.text, got, tc.wantType, tc.text)
		}
	}
}

func TestErrServeUnavailableIsFallbackGate(t *testing.T) {
	// Document the contract: only ErrServeUnavailable triggers CLI fallback.
	if !errors.Is(opencode.ErrServeUnavailable, opencode.ErrServeUnavailable) {
		t.Fatal("ErrServeUnavailable must be detectable via errors.Is")
	}
	other := errors.New("some other failure")
	if errors.Is(other, opencode.ErrServeUnavailable) {
		t.Fatal("unrelated errors must not match ErrServeUnavailable")
	}
}

// §9.22: serve preferred; fall back to `opencode run` only when serve is unavailable.
func TestOpenCodeFallsBackToRunOnServeUnavailable(t *testing.T) {
	t.Setenv(EnvMockAgents, "0")
	dir := t.TempDir()
	writeFakeBinary(t, dir, "opencode")
	t.Setenv("PATH", dir)

	prevServe := runViaServeFn
	prevCLI := runOpenCodeCLI
	defer func() {
		runViaServeFn = prevServe
		runOpenCodeCLI = prevCLI
	}()

	var serveCalls, cliCalls int
	var cliArgs []string
	runViaServeFn = func(context.Context, string, string, string, map[string]string, opencode.EmitFunc) error {
		serveCalls++
		return fmt.Errorf("%w: start serve: boom", opencode.ErrServeUnavailable)
	}
	runOpenCodeCLI = func(_ context.Context, args []string, _ string, _ map[string]string, _ chan<- Event) error {
		cliCalls++
		cliArgs = append([]string{}, args...)
		return nil
	}

	out := make(chan Event, 4)
	err := openCodeProvider{}.Run(context.Background(), t.TempDir(), "openai/gpt-4", "hello", nil, out)
	if err != nil {
		t.Fatalf("Run: %v", err)
	}
	if serveCalls != 1 {
		t.Fatalf("serve calls = %d, want 1", serveCalls)
	}
	if cliCalls != 1 {
		t.Fatalf("CLI fallback calls = %d, want 1", cliCalls)
	}
	want := []string{"run", "--format", "json", "--continue", "--model", "openai/gpt-4", "hello"}
	if !reflect.DeepEqual(cliArgs, want) {
		t.Fatalf("fallback argv = %#v, want %#v", cliArgs, want)
	}
}

func TestOpenCodeDoesNotFallbackOnNonUnavailableError(t *testing.T) {
	t.Setenv(EnvMockAgents, "0")
	dir := t.TempDir()
	writeFakeBinary(t, dir, "opencode")
	t.Setenv("PATH", dir)

	prevServe := runViaServeFn
	prevCLI := runOpenCodeCLI
	defer func() {
		runViaServeFn = prevServe
		runOpenCodeCLI = prevCLI
	}()

	serveErr := errors.New("send message: boom")
	runViaServeFn = func(context.Context, string, string, string, map[string]string, opencode.EmitFunc) error {
		return serveErr
	}
	runOpenCodeCLI = func(context.Context, []string, string, map[string]string, chan<- Event) error {
		t.Fatal("CLI must not run when error is not ErrServeUnavailable")
		return nil
	}

	out := make(chan Event, 4)
	err := openCodeProvider{}.Run(context.Background(), t.TempDir(), "", "hello", nil, out)
	if !errors.Is(err, serveErr) {
		t.Fatalf("err = %v, want %v", err, serveErr)
	}
}

func TestOpenCodeAttachSkipsServe(t *testing.T) {
	t.Setenv(EnvMockAgents, "0")
	t.Setenv(EnvOpenCodeServeURL, "")
	dir := t.TempDir()
	writeFakeBinary(t, dir, "opencode")
	t.Setenv("PATH", dir)

	prevServe := runViaServeFn
	prevCLI := runOpenCodeCLI
	defer func() {
		runViaServeFn = prevServe
		runOpenCodeCLI = prevCLI
	}()

	runViaServeFn = func(context.Context, string, string, string, map[string]string, opencode.EmitFunc) error {
		t.Fatal("RunViaServe must not run when OPENCODE_SERVE_URL is set")
		return nil
	}
	var cliArgs []string
	runOpenCodeCLI = func(_ context.Context, args []string, _ string, _ map[string]string, _ chan<- Event) error {
		cliArgs = append([]string{}, args...)
		return nil
	}

	out := make(chan Event, 4)
	err := openCodeProvider{}.Run(context.Background(), t.TempDir(), "m", "p", map[string]string{
		EnvOpenCodeServeURL: "http://127.0.0.1:4096",
	}, out)
	if err != nil {
		t.Fatalf("Run: %v", err)
	}
	want := []string{"run", "--attach", "http://127.0.0.1:4096", "--format", "json", "--continue", "--model", "m", "p"}
	if !reflect.DeepEqual(cliArgs, want) {
		t.Fatalf("attach argv = %#v, want %#v", cliArgs, want)
	}
}

func writeFakeBinary(t *testing.T, dir, name string) {
	t.Helper()
	path := filepath.Join(dir, name)
	if runtime.GOOS == "windows" {
		path += ".exe"
	}
	// LookPath only needs the file to exist with an executable extension.
	if err := os.WriteFile(path, []byte{}, 0o755); err != nil {
		t.Fatalf("write fake binary: %v", err)
	}
}
