package opencode

import (
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

// This integration check only reads runtime capability metadata. It never sends
// a prompt, invokes a provider, or consumes model credits.
func TestInstalledOpenCodeOptions(t *testing.T) {
	if os.Getenv("SHIPYARD_TEST_OPENCODE_OPTIONS") != "1" {
		t.Skip("opt in to local OpenCode metadata check")
	}
	t.Setenv("SHIPYARD_MOCK_AGENTS", "0")
	dir := t.TempDir()
	state := filepath.Join(dir, ".opencode")
	env := map[string]string{"XDG_DATA_HOME": filepath.Join(state, "data"), "XDG_CONFIG_HOME": filepath.Join(state, "config"), "XDG_STATE_HOME": filepath.Join(state, "state"), "XDG_CACHE_HOME": filepath.Join(state, "cache"), "OPENCODE_CONFIG_DIR": filepath.Join(state, "config", "opencode")}
	ctx, cancel := context.WithTimeout(context.Background(), 40*time.Second)
	defer cancel()
	raw, err := Control(ctx, dir, "options", nil, env)
	if err != nil {
		t.Fatal(err)
	}
	var options Options
	if err := json.Unmarshal(raw, &options); err != nil {
		t.Fatal(err)
	}
	if !options.Available {
		t.Fatalf("installed runtime unavailable: %s", raw)
	}
	t.Logf("read-only options: %d models, %d agents, %d commands", len(options.Models), len(options.Agents), len(options.Commands))
	if freeModelsOnly(env) {
		for _, model := range options.Models {
			t.Logf("anonymous free model: %s (%s)", model.ID, model.Name)
		}
	}
}

// Opt-in live smoke uses only the anonymous, zero-cost allowlist. It never
// loads a user credential or falls back to a paid model.
func TestInstalledOpenCodeFreeTurn(t *testing.T) {
	if os.Getenv("SHIPYARD_TEST_OPENCODE_LIVE") != "1" {
		t.Skip("opt in to anonymous free-model inference")
	}
	t.Setenv("SHIPYARD_FREE_MODELS_ONLY", "1")
	t.Setenv("SHIPYARD_MOCK_AGENTS", "0")
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "hello.txt"), []byte("before\n"), 0600); err != nil {
		t.Fatal(err)
	}
	state := filepath.Join(dir, ".opencode")
	env := map[string]string{"XDG_DATA_HOME": filepath.Join(state, "data"), "XDG_CONFIG_HOME": filepath.Join(state, "config"), "XDG_STATE_HOME": filepath.Join(state, "state"), "XDG_CACHE_HOME": filepath.Join(state, "cache"), "OPENCODE_CONFIG_DIR": filepath.Join(state, "config", "opencode"), StructuredEnv: "1", AgentEnv: "build"}
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Minute)
	defer cancel()
	tools, texts, snapshots := 0, 0, 0
	err := RunViaServe(ctx, dir, "opencode/big-pickle", "Use the file editing tools to replace the entire content of hello.txt with exactly 'shipyard-live-ok' followed by a newline. Do not run shell commands. Then reply with 'Edited hello.txt'.", env, func(kind, value string) error {
		var envelope NativeEnvelope
		if kind == "native" && json.Unmarshal([]byte(value), &envelope) == nil {
			if envelope.Event.OriginalType == "session.tool.success" {
				tools++
			}
			if envelope.Event.OriginalType == "session.text.ended" {
				texts++
			}
			if envelope.Event.Type == "session.snapshot" {
				snapshots++
			}
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	raw, err := os.ReadFile(filepath.Join(dir, "hello.txt"))
	if err != nil || strings.TrimSpace(string(raw)) != "shipyard-live-ok" || tools == 0 || snapshots == 0 {
		t.Fatalf("live edit failed: content=%q tools=%d texts=%d snapshots=%d err=%v", raw, tools, texts, snapshots, err)
	}
	t.Logf("real anonymous turn: %d successful tools, %d text endings, %d authoritative snapshots; disk edit verified", tools, texts, snapshots)
}

func TestInstalledOpenCodeSessionCheckpoint(t *testing.T) {
	if os.Getenv("SHIPYARD_TEST_OPENCODE_OPTIONS") != "1" {
		t.Skip("opt in to local OpenCode metadata check")
	}
	dir := t.TempDir()
	state := filepath.Join(dir, ".opencode")
	env := privateEnv(map[string]string{"XDG_DATA_HOME": filepath.Join(state, "data"), "XDG_CONFIG_HOME": filepath.Join(state, "config"), "XDG_STATE_HOME": filepath.Join(state, "state"), "XDG_CACHE_HOME": filepath.Join(state, "cache"), "OPENCODE_CONFIG_DIR": filepath.Join(state, "config", "opencode"), "SHIPYARD_WORKSPACE_DIR": dir})
	ctx, cancel := context.WithTimeout(context.Background(), 40*time.Second)
	defer cancel()
	client := newHTTPClient()
	var id string
	for attempt := 0; attempt < 2; attempt++ {
		port := servePort(env)
		base := "http://127.0.0.1:" + port
		cmd, err := serveStarter(ctx, dir, port, env)
		if err != nil {
			t.Fatal(err)
		}
		if err := waitHealthy(ctx, base, client, env); err != nil {
			stopServe(cmd)
			t.Fatal(err)
		}
		current, err := projectSession(ctx, dir, base, client, env)
		stopServe(cmd)
		if err != nil {
			t.Fatal(err)
		}
		if attempt == 0 {
			id = current
		} else if current != id {
			t.Fatal("native session changed after restarting private server")
		}
	}
	t.Log("native session checkpoint survived a server restart without sending any prompt")
}
