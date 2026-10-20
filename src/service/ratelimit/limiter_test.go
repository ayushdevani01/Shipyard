package ratelimit_test

import (
	"context"
	"testing"
	"time"

	"github.com/ayushdevani01/shipyard/src/service/ratelimit"
)

func TestKeyFormat(t *testing.T) {
	got := ratelimit.Key("user-1", "/api/projects")
	want := "rl:user-1:/api/projects"
	if got != want {
		t.Fatalf("Key() = %q, want %q", got, want)
	}
	if len(got) < 3 || got[:3] != "rl:" {
		t.Fatalf("Key() = %q, want rl: prefix", got)
	}
	if hasRouteKeyPrefix(got) {
		t.Fatalf("Key() = %q must not use route: prefix", got)
	}
}

func hasRouteKeyPrefix(key string) bool {
	return len(key) >= 6 && key[:6] == "route:"
}

func TestMemoryLimiterSharesKeySemanticsWithRedisPrefix(t *testing.T) {
	// Memory and Redis both call Key(sub, route) → rl:{sub}:{route}.
	lim := ratelimit.NewMemory(ratelimit.Config{Limit: 1, Window: time.Minute})
	ctx := context.Background()
	sub, route := "alice", "/api/projects"
	wantKey := ratelimit.Key(sub, route)
	if wantKey != "rl:alice:/api/projects" {
		t.Fatalf("Key() = %q, want rl:alice:/api/projects", wantKey)
	}
	if ok, err := lim.Allow(ctx, sub, route); err != nil || !ok {
		t.Fatalf("first Allow: ok=%v err=%v", ok, err)
	}
	if ok, err := lim.Allow(ctx, sub, route); err != nil || ok {
		t.Fatalf("second Allow same key: ok=%v err=%v (want deny)", ok, err)
	}
}

func TestMemoryLimiterAllowsWithinLimit(t *testing.T) {
	lim := ratelimit.NewMemory(ratelimit.Config{Limit: 3, Window: time.Minute})
	ctx := context.Background()

	for i := 0; i < 3; i++ {
		ok, err := lim.Allow(ctx, "sub-a", "/api/x")
		if err != nil {
			t.Fatalf("Allow #%d: %v", i+1, err)
		}
		if !ok {
			t.Fatalf("Allow #%d: expected true within limit", i+1)
		}
	}
}

func TestMemoryLimiterDeniesOverLimit(t *testing.T) {
	lim := ratelimit.NewMemory(ratelimit.Config{Limit: 2, Window: time.Minute})
	ctx := context.Background()

	for i := 0; i < 2; i++ {
		ok, err := lim.Allow(ctx, "sub-a", "/api/x")
		if err != nil || !ok {
			t.Fatalf("Allow #%d: expected allow, ok=%v err=%v", i+1, ok, err)
		}
	}

	ok, err := lim.Allow(ctx, "sub-a", "/api/x")
	if err != nil {
		t.Fatalf("Allow over limit: %v", err)
	}
	if ok {
		t.Fatal("expected deny when over limit")
	}
}

func TestMemoryLimiterScopesBySubAndRoute(t *testing.T) {
	lim := ratelimit.NewMemory(ratelimit.Config{Limit: 1, Window: time.Minute})
	ctx := context.Background()

	if ok, err := lim.Allow(ctx, "sub-a", "/api/x"); err != nil || !ok {
		t.Fatalf("sub-a /api/x: ok=%v err=%v", ok, err)
	}
	if ok, err := lim.Allow(ctx, "sub-a", "/api/x"); err != nil || ok {
		t.Fatalf("sub-a /api/x second: ok=%v err=%v", ok, err)
	}
	if ok, err := lim.Allow(ctx, "sub-b", "/api/x"); err != nil || !ok {
		t.Fatalf("sub-b /api/x: ok=%v err=%v", ok, err)
	}
	if ok, err := lim.Allow(ctx, "sub-a", "/api/y"); err != nil || !ok {
		t.Fatalf("sub-a /api/y: ok=%v err=%v", ok, err)
	}
}

func TestMemoryLimiterResetsAfterWindow(t *testing.T) {
	lim := ratelimit.NewMemory(ratelimit.Config{Limit: 1, Window: 20 * time.Millisecond})
	ctx := context.Background()

	if ok, err := lim.Allow(ctx, "sub-a", "/api/x"); err != nil || !ok {
		t.Fatalf("first allow: ok=%v err=%v", ok, err)
	}
	if ok, err := lim.Allow(ctx, "sub-a", "/api/x"); err != nil || ok {
		t.Fatalf("second allow in window: ok=%v err=%v", ok, err)
	}

	time.Sleep(25 * time.Millisecond)

	ok, err := lim.Allow(ctx, "sub-a", "/api/x")
	if err != nil {
		t.Fatalf("after window: %v", err)
	}
	if !ok {
		t.Fatal("expected allow after window reset")
	}
}
