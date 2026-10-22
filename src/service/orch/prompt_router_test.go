package orch

import (
	"context"
	"errors"
	"strings"
	"testing"

	"github.com/ayushdevani01/shipyard/src/service/stream"
)

func TestRunPromptWithRouterFallsBackOnPreferredFailure(t *testing.T) {
	t.Parallel()

	o := New(Config{})
	fake := &FakeDaemonConn{
		FailProviders: map[string]error{
			"opencode": errors.New("opencode unavailable"),
		},
	}

	used, err := o.runPromptWithRouter(context.Background(), fake, PromptInput{
		Text:     "hello",
		Provider: "",
	}, func(stream.Event) {})
	if err != nil {
		t.Fatalf("runPromptWithRouter: %v", err)
	}
	if used != "claude" {
		t.Fatalf("used provider = %q, want claude (first fallback)", used)
	}

	attempts := fake.AttemptedProviders()
	if len(attempts) < 2 || attempts[0] != "opencode" || attempts[1] != "claude" {
		t.Fatalf("attempts = %v, want [opencode claude ...]", attempts)
	}
}

func TestRunPromptWithRouterSkipsOpenCircuitBreaker(t *testing.T) {
	t.Parallel()

	o := New(Config{})
	cb := o.breakerFor("opencode")
	cb.RecordFailure()
	cb.RecordFailure()
	cb.RecordFailure() // threshold is 3 → open

	fake := &FakeDaemonConn{}

	used, err := o.runPromptWithRouter(context.Background(), fake, PromptInput{
		Text:     "hello",
		Provider: "",
	}, nil)
	if err != nil {
		t.Fatalf("runPromptWithRouter: %v", err)
	}
	if used != "claude" {
		t.Fatalf("used provider = %q, want claude when preferred breaker open", used)
	}

	attempts := fake.AttemptedProviders()
	for _, name := range attempts {
		if name == "opencode" {
			t.Fatalf("attempts = %v, opencode should be skipped while circuit open", attempts)
		}
	}
	if len(attempts) == 0 || attempts[0] != "claude" {
		t.Fatalf("attempts = %v, want claude first", attempts)
	}
}

func TestRunPromptWithRouterAllFailReturnsError(t *testing.T) {
	t.Parallel()

	o := New(Config{})
	fail := errors.New("provider down")
	fake := &FakeDaemonConn{
		FailProviders: map[string]error{
			"opencode": fail,
			"claude":   fail,
			"codex":    fail,
		},
	}

	used, err := o.runPromptWithRouter(context.Background(), fake, PromptInput{
		Text:     "hello",
		Provider: "",
	}, nil)
	if err == nil {
		t.Fatal("expected error when all providers fail")
	}
	if used != "" {
		t.Fatalf("used = %q, want empty on total failure", used)
	}
	if !strings.Contains(err.Error(), "all providers failed") {
		t.Fatalf("error = %q, want all providers failed", err)
	}

	attempts := fake.AttemptedProviders()
	if len(attempts) != 3 {
		t.Fatalf("attempts = %v, want all three providers tried", attempts)
	}
}

func TestExplicitOpenCodeDoesNotChangeEngineOnFailure(t *testing.T) {
	t.Parallel()
	o := New(Config{})
	fake := &FakeDaemonConn{FailProviders: map[string]error{"opencode": errors.New("native engine unavailable")}}
	_, err := o.runPromptWithRouter(context.Background(), fake, PromptInput{Text: "hello", Provider: "opencode"}, nil)
	if err == nil {
		t.Fatal("expected explicit OpenCode failure")
	}
	attempts := fake.AttemptedProviders()
	if len(attempts) != 1 || attempts[0] != "opencode" {
		t.Fatalf("silently changed agent engine: %v", attempts)
	}
}

func TestNativeControlsDisableLegacyFallback(t *testing.T) {
	t.Parallel()
	for _, input := range []PromptInput{{Variant: "deep"}, {Agent: "build"}, {Command: "review"}, {Attachments: []PromptAttachment{{Path: "app/page.tsx"}}}} {
		o := New(Config{})
		fake := &FakeDaemonConn{FailProviders: map[string]error{"opencode": errors.New("unavailable")}}
		input.Text = "hello"
		_, err := o.runPromptWithRouter(context.Background(), fake, input, nil)
		if err == nil || len(fake.AttemptedProviders()) != 1 {
			t.Fatalf("controls silently changed engine: %#v %v", input, fake.AttemptedProviders())
		}
	}
}
