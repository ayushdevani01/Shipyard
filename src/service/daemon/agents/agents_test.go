package agents_test

import (
	"context"
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/ayushdevani01/shipyard/src/service/daemon/agents"
)

func collectEvents(t *testing.T, p agents.Provider, prompt string) []agents.Event {
	t.Helper()
	t.Setenv("SHIPYARD_MOCK_AGENTS", "1")

	out := make(chan agents.Event, 32)
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()

	errCh := make(chan error, 1)
	go func() {
		errCh <- p.Run(ctx, t.TempDir(), "test-model", prompt, nil, out)
		close(out)
	}()

	var got []agents.Event
	for ev := range out {
		got = append(got, ev)
	}
	if err := <-errCh; err != nil {
		t.Fatalf("Run: %v", err)
	}
	return got
}

func TestRegistryReturnsKnownProviders(t *testing.T) {
	reg := agents.Registry()
	for _, name := range []string{"opencode", "codex", "claude"} {
		if _, ok := reg[name]; !ok {
			t.Fatalf("registry missing %q", name)
		}
	}
}

func TestGetKnownAndUnknownProviders(t *testing.T) {
	for _, name := range []string{"opencode", "codex", "claude"} {
		p, ok := agents.Get(name)
		if !ok || p == nil {
			t.Fatalf("Get(%q) ok=%v provider=%v", name, ok, p)
		}
	}
	if _, ok := agents.Get("unknown"); ok {
		t.Fatal("Get(unknown) should be false")
	}
	if _, ok := agents.Get(""); ok {
		t.Fatal("Get(\"\") should be false")
	}
}

func TestOpenCodeMockEmitsEvents(t *testing.T) {
	p, ok := agents.Get("opencode")
	if !ok {
		t.Fatal("Get(opencode) missing")
	}
	events := collectEvents(t, p, "build a todo app")

	if len(events) == 0 {
		t.Fatal("expected mock events")
	}
	if events[0].Type != agents.EventAgentThinking {
		t.Fatalf("first event type = %q, want agent_thinking", events[0].Type)
	}
	if !strings.Contains(events[0].Text, "model=test-model") {
		t.Fatalf("thinking %q missing model=test-model", events[0].Text)
	}
}

func TestCodexMockEmitsEvents(t *testing.T) {
	p, ok := agents.Get("codex")
	if !ok {
		t.Fatal("Get(codex) missing")
	}
	events := collectEvents(t, p, "fix the bug")

	foundLog := false
	for _, ev := range events {
		if ev.Type == agents.EventBuildLog {
			foundLog = true
			break
		}
	}
	if !foundLog {
		t.Fatal("expected at least one build_log event")
	}
}

func TestClaudeMockUsesEnvCredentials(t *testing.T) {
	p, ok := agents.Get("claude")
	if !ok {
		t.Fatal("Get(claude) missing")
	}
	t.Setenv("SHIPYARD_MOCK_AGENTS", "1")

	out := make(chan agents.Event, 32)
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()

	err := p.Run(ctx, t.TempDir(), "claude-sonnet", "hello", map[string]string{
		"ANTHROPIC_API_KEY": "test-key",
	}, out)
	close(out)

	if err != nil {
		t.Fatalf("Run: %v", err)
	}
	sawModel := false
	for ev := range out {
		if ev.Type == agents.EventError {
			t.Fatalf("unexpected error event: %s", ev.Text)
		}
		if ev.Type == agents.EventAgentThinking && strings.Contains(ev.Text, "model=claude-sonnet") {
			sawModel = true
		}
	}
	if !sawModel {
		t.Fatal("expected claude mock thinking to surface model=claude-sonnet")
	}
}

func TestProviderMockAbortMidStream(t *testing.T) {
	t.Setenv("SHIPYARD_MOCK_AGENTS", "1")

	for _, name := range []string{"opencode", "codex", "claude"} {
		t.Run(name, func(t *testing.T) {
			p, ok := agents.Get(name)
			if !ok {
				t.Fatalf("Get(%q) missing", name)
			}

			// Unbuffered: block after first event so cancel lands mid-stream.
			out := make(chan agents.Event)
			ctx, cancel := context.WithCancel(context.Background())

			errCh := make(chan error, 1)
			go func() {
				errCh <- p.Run(ctx, t.TempDir(), "abort-model", "cancel mid mock", nil, out)
				close(out)
			}()

			first, ok := <-out
			if !ok {
				t.Fatal("expected at least one event before cancel")
			}
			if first.Type != agents.EventAgentThinking {
				t.Fatalf("first type = %q, want thinking", first.Type)
			}
			cancel()

			count := 1
			for range out {
				count++
			}
			err := <-errCh
			if !errors.Is(err, context.Canceled) {
				t.Fatalf("err = %v, want context.Canceled", err)
			}
			if count >= 4 {
				t.Fatalf("got full stream (%d events) after cancel", count)
			}
		})
	}
}

func TestMissingBinaryFailsWithoutMockEvents(t *testing.T) {
	t.Setenv("SHIPYARD_MOCK_AGENTS", "0")
	t.Setenv("PATH", t.TempDir())

	p, ok := agents.Get("codex")
	if !ok {
		t.Fatal("Get(codex) missing")
	}
	out := make(chan agents.Event, 16)
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()

	err := p.Run(ctx, t.TempDir(), "", "missing binary", nil, out)
	close(out)
	if err == nil {
		t.Fatal("missing binary must return an error")
	}

	count := 0
	for range out {
		count++
	}
	if count != 0 {
		t.Fatal("missing binary must not emit simulated success")
	}
}
