package agents

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"

	"github.com/ayushdevani01/shipyard/src/service/daemon/opencode"
)

type openCodeProvider struct{}

// runViaServeFn / runOpenCodeCLI are overridable in tests (§9.22 serve→run fallback).
var runViaServeFn = opencode.RunViaServe

var runOpenCodeCLI = func(ctx context.Context, args []string, workDir string, env map[string]string, out chan<- Event) error {
	return runCommand(ctx, "opencode", args, workDir, env, out)
}

func (openCodeProvider) Run(ctx context.Context, workDir, model, prompt string, env map[string]string, out chan<- Event) error {
	env, err := OpenCodeRunEnv(workDir, env)
	if err != nil {
		return err
	}
	// Mock mode is always explicit; missing tools are real errors.
	if shouldMock("opencode") {
		return emitMockEvents(ctx, "opencode", model, prompt, out)
	}

	emit := func(eventType, text string) error {
		select {
		case <-ctx.Done():
			return ctx.Err()
		case out <- mapOpenCodeEvent(eventType, text):
			return nil
		}
	}
	if attach := openCodeServeURL(env); attach != "" {
		if env["SHIPYARD_FREE_MODELS_ONLY"] == "1" || os.Getenv("SHIPYARD_FREE_MODELS_ONLY") == "1" {
			return fmt.Errorf("free-only mode requires Shipyard's private OpenCode server")
		}
		if env[opencode.VariantEnv] != "" || env[opencode.AgentEnv] != "" || env[opencode.CommandEnv] != "" || env[opencode.AttachmentsEnv] != "" {
			return fmt.Errorf("native prompt controls require Shipyard's private OpenCode server; unset OPENCODE_SERVE_URL")
		}
		return runOpenCodeCLI(ctx, openCodeRunArgs(model, prompt, attach), workDir, env, out)
	}
	err = runViaServeFn(ctx, workDir, model, prompt, env, emit)
	if err == nil {
		return nil
	}
	if !errors.Is(err, opencode.ErrServeUnavailable) {
		return err
	}
	if env["SHIPYARD_FREE_MODELS_ONLY"] == "1" || os.Getenv("SHIPYARD_FREE_MODELS_ONLY") == "1" {
		return err
	}
	if env[opencode.VariantEnv] != "" || env[opencode.AgentEnv] != "" || env[opencode.CommandEnv] != "" || env[opencode.AttachmentsEnv] != "" {
		return fmt.Errorf("OpenCode HTTP unavailable; selected agent controls cannot be sent through legacy CLI fallback: %w", err)
	}
	return runOpenCodeCLI(ctx, openCodeRunArgs(model, prompt, ""), workDir, env, out)
}

// OpenCodeRunEnv isolates native state per project for turns and control requests.
func OpenCodeRunEnv(workDir string, env map[string]string) (map[string]string, error) {
	env = MergeRunEnv(workDir, env)
	if env == nil {
		env = make(map[string]string)
	}
	root, err := filepath.Abs(filepath.Join(workDir, ".opencode"))
	if err != nil {
		return nil, err
	}
	for key, directory := range map[string]string{"XDG_DATA_HOME": "data", "XDG_CONFIG_HOME": "config", "XDG_STATE_HOME": "state", "XDG_CACHE_HOME": "cache"} {
		env[key] = filepath.Join(root, directory)
	}
	env["OPENCODE_CONFIG_DIR"] = filepath.Join(root, "config", "opencode")
	env[opencode.StructuredEnv] = "1"
	return env, nil
}

// openCodeServeURL returns OPENCODE_SERVE_URL from the run env map or process env.
// When set, the provider attaches via `opencode run --attach` rather than starting serve.
func openCodeServeURL(env map[string]string) string {
	if env != nil {
		if v := env[EnvOpenCodeServeURL]; v != "" {
			return v
		}
	}
	return os.Getenv(EnvOpenCodeServeURL)
}

// openCodeRunArgs builds the one-shot / attach CLI argv:
//
//	opencode run [--attach URL] --format json [--model X] <prompt>
func openCodeRunArgs(model, prompt, attachURL string) []string {
	args := []string{"run"}
	if attachURL != "" {
		args = append(args, "--attach", attachURL)
	}
	args = append(args, "--format", "json")
	args = append(args, "--continue")
	if model != "" {
		args = append(args, "--model", model)
	}
	args = append(args, prompt)
	return args
}

// mapOpenCodeEvent maps serve EmitFunc event types to agent Event values.
// Serve emits: "thinking" → EventAgentThinking, "error" → EventError, else EventBuildLog.
func mapOpenCodeEvent(eventType, text string) Event {
	switch eventType {
	case "native":
		return Event{Type: EventAgentEvent, Text: text}
	case "answer":
		return Event{Type: EventAgentMessage, Text: text}
	case "thinking":
		return Event{Type: EventAgentThinking, Text: text}
	case "error":
		return Event{Type: EventError, Text: text}
	default:
		return Event{Type: EventBuildLog, Text: text}
	}
}
