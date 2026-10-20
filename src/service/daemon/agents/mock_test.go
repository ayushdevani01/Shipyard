package agents

import (
	"context"
	"errors"
	"strings"
	"testing"
	"time"
)

func collectMockEvents(t *testing.T, provider, prompt string) ([]Event, error) {
	t.Helper()
	out := make(chan Event, 32)
	ctx, cancel := context.WithTimeout(context.Background(), time.Second)
	defer cancel()

	errCh := make(chan error, 1)
	go func() {
		errCh <- emitMockEvents(ctx, provider, "", prompt, out)
		close(out)
	}()

	var got []Event
	for ev := range out {
		got = append(got, ev)
	}
	return got, <-errCh
}

func TestEmitMockEventsAllProviders(t *testing.T) {
	providers := []string{"claude", "codex", "opencode"}
	for _, provider := range providers {
		t.Run(provider, func(t *testing.T) {
			start := time.Now()
			events, err := collectMockEvents(t, provider, "build a todo app")
			if err != nil {
				t.Fatalf("emitMockEvents: %v", err)
			}
			// Keep mock streams snappy, but allow scheduler jitter under load.
			if elapsed := time.Since(start); elapsed > time.Second {
				t.Fatalf("mock stream took %v, want <1s", elapsed)
			}
			if len(events) < 3 {
				t.Fatalf("got %d events, want at least 3 (thinking + tools + completion)", len(events))
			}
			if events[0].Type != EventAgentThinking {
				t.Fatalf("first event type = %q, want %q", events[0].Type, EventAgentThinking)
			}
			if events[0].Text == "" {
				t.Fatal("first thinking event has empty text")
			}

			var logs int
			for i, ev := range events {
				if ev.Text == "" {
					t.Fatalf("event[%d] has empty text", i)
				}
				if ev.Type == EventError {
					t.Fatalf("unexpected error event: %s", ev.Text)
				}
				if ev.Type == EventBuildLog {
					logs++
				}
			}
			if logs == 0 {
				t.Fatal("expected at least one build_log event")
			}
			// Last event should be a completion-style build_log.
			last := events[len(events)-1]
			if last.Type != EventBuildLog {
				t.Fatalf("last event type = %q, want %q", last.Type, EventBuildLog)
			}
		})
	}
}

func TestEmitMockEventsProviderShapesDiffer(t *testing.T) {
	claude, err := collectMockEvents(t, "claude", "same prompt")
	if err != nil {
		t.Fatalf("claude: %v", err)
	}
	codex, err := collectMockEvents(t, "codex", "same prompt")
	if err != nil {
		t.Fatalf("codex: %v", err)
	}
	opencode, err := collectMockEvents(t, "opencode", "same prompt")
	if err != nil {
		t.Fatalf("opencode: %v", err)
	}

	if claude[0].Text == codex[0].Text && claude[0].Text == opencode[0].Text {
		t.Fatal("expected provider-specific thinking text, all identical")
	}
	if len(claude) != 4 || len(codex) != 4 || len(opencode) != 4 {
		t.Fatalf("event counts claude=%d codex=%d opencode=%d, want 4 each",
			len(claude), len(codex), len(opencode))
	}
}

func TestEmitMockEventsCancelMidStream(t *testing.T) {
	// Unbuffered so emit blocks after the first send until we receive — prevents
	// the full stream finishing into a buffer before cancel() runs (flake).
	out := make(chan Event)
	ctx, cancel := context.WithCancel(context.Background())

	errCh := make(chan error, 1)
	go func() {
		errCh <- emitMockEvents(ctx, "codex", "", "cancel me", out)
		close(out)
	}()

	first, ok := <-out
	if !ok {
		t.Fatal("expected at least one event before cancel")
	}
	if first.Type != EventAgentThinking {
		t.Fatalf("first event type = %q, want %q", first.Type, EventAgentThinking)
	}
	cancel()

	var rest []Event
	for ev := range out {
		rest = append(rest, ev)
	}
	err := <-errCh
	if !errors.Is(err, context.Canceled) {
		t.Fatalf("err = %v, want context.Canceled", err)
	}
	// May have received 0..n more events that were already in flight before cancel
	// landed between steps; must not have completed the full stream.
	if 1+len(rest) >= 4 {
		t.Fatalf("got full stream (%d events) after cancel", 1+len(rest))
	}
}

func TestEmitMockEventsSurfacesModel(t *testing.T) {
	for _, provider := range []string{"claude", "codex", "opencode"} {
		t.Run(provider, func(t *testing.T) {
			out := make(chan Event, 8)
			ctx, cancel := context.WithTimeout(context.Background(), time.Second)
			defer cancel()

			errCh := make(chan error, 1)
			go func() {
				errCh <- emitMockEvents(ctx, provider, "openai/gpt-4.1", "build ui", out)
				close(out)
			}()

			first, ok := <-out
			if !ok {
				t.Fatal("expected thinking event")
			}
			for range out {
			}
			if err := <-errCh; err != nil {
				t.Fatalf("emitMockEvents: %v", err)
			}
			if !strings.Contains(first.Text, "model=openai/gpt-4.1") {
				t.Fatalf("thinking %q missing model", first.Text)
			}
		})
	}
}

func TestEmitMockEventsEmptyModelOmitsPrefix(t *testing.T) {
	out := make(chan Event, 8)
	ctx, cancel := context.WithTimeout(context.Background(), time.Second)
	defer cancel()

	errCh := make(chan error, 1)
	go func() {
		errCh <- emitMockEvents(ctx, "claude", "  ", "hello", out)
		close(out)
	}()

	first, ok := <-out
	if !ok {
		t.Fatal("expected thinking event")
	}
	for range out {
	}
	if err := <-errCh; err != nil {
		t.Fatalf("emitMockEvents: %v", err)
	}
	if strings.Contains(first.Text, "model=") {
		t.Fatalf("empty/whitespace model should not surface, got %q", first.Text)
	}
}

func TestShouldMockEnvOrMissingBinary(t *testing.T) {
	t.Run("env=1", func(t *testing.T) {
		t.Setenv(EnvMockAgents, "1")
		if !shouldMock("definitely-not-a-real-agent-binary-xyz") {
			t.Fatal("shouldMock=true when SHIPYARD_MOCK_AGENTS=1")
		}
		// Even when a common binary exists on PATH, env forces mock.
		if !shouldMock("go") {
			t.Fatal("shouldMock=true when env=1 regardless of binary")
		}
	})
	t.Run("env off binary missing", func(t *testing.T) {
		t.Setenv(EnvMockAgents, "0")
		t.Setenv("PATH", t.TempDir())
		if shouldMock("codex") {
			t.Fatal("missing binary must fail, never silently simulate a successful run")
		}
	})
	t.Run("env off binary present", func(t *testing.T) {
		t.Setenv(EnvMockAgents, "0")
		// "go" is required to run these tests; LookPath must succeed.
		if !binaryAvailable("go") {
			t.Skip("go not on PATH")
		}
		if shouldMock("go") {
			t.Fatal("shouldMock=false when env!=1 and binary exists")
		}
	})
}

func TestEmitMockEventsUnknownProviderFallback(t *testing.T) {
	events, err := collectMockEvents(t, "unknown-agent", "hello")
	if err != nil {
		t.Fatalf("emitMockEvents: %v", err)
	}
	if len(events) != 3 {
		t.Fatalf("got %d events, want 3", len(events))
	}
	if events[0].Type != EventAgentThinking {
		t.Fatalf("first = %q, want thinking", events[0].Type)
	}
}
