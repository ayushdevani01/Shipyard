package ratelimit_test

import (
	"context"
	"testing"
	"time"

	"github.com/alicebob/miniredis/v2"
	"github.com/ayushdevani01/shipyard/src/service/ratelimit"
	"github.com/redis/go-redis/v9"
)

func newTestRedis(t *testing.T) (*miniredis.Miniredis, redis.Cmdable) {
	t.Helper()

	mr, err := miniredis.Run()
	if err != nil {
		t.Fatalf("miniredis.Run: %v", err)
	}
	t.Cleanup(mr.Close)

	return mr, redis.NewClient(&redis.Options{Addr: mr.Addr()})
}

func TestRedisLimiterUsesRLPrefixKey(t *testing.T) {
	mr, rdb := newTestRedis(t)
	lim := ratelimit.NewRedis(rdb, ratelimit.Config{Limit: 5, Window: time.Minute})

	ok, err := lim.Allow(context.Background(), "user-42", "/api/projects")
	if err != nil {
		t.Fatalf("Allow: %v", err)
	}
	if !ok {
		t.Fatal("expected allow")
	}

	keys := mr.Keys()
	if len(keys) != 1 {
		t.Fatalf("keys = %v, want one rl: key", keys)
	}
	want := "rl:user-42:/api/projects"
	if keys[0] != want {
		t.Fatalf("key = %q, want %q", keys[0], want)
	}
	for _, key := range keys {
		if hasRouteKeyPrefix(key) {
			t.Fatalf("unexpected route: key: %q", key)
		}
	}
}

func TestRedisLimiterDeniesOverLimit(t *testing.T) {
	_, rdb := newTestRedis(t)
	lim := ratelimit.NewRedis(rdb, ratelimit.Config{Limit: 2, Window: time.Minute})
	ctx := context.Background()

	for i := 0; i < 2; i++ {
		ok, err := lim.Allow(ctx, "sub-a", "/api/x")
		if err != nil || !ok {
			t.Fatalf("Allow #%d: ok=%v err=%v", i+1, ok, err)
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

func TestRedisLimiterOnlyUsesRLKeys(t *testing.T) {
	mr, rdb := newTestRedis(t)
	lim := ratelimit.NewRedis(rdb, ratelimit.Config{Limit: 10, Window: time.Minute})
	ctx := context.Background()

	if _, err := lim.Allow(ctx, "u1", "/a"); err != nil {
		t.Fatalf("Allow /a: %v", err)
	}
	if _, err := lim.Allow(ctx, "u1", "/b"); err != nil {
		t.Fatalf("Allow /b: %v", err)
	}

	keys := mr.Keys()
	if len(keys) != 2 {
		t.Fatalf("keys = %v, want exactly two rl: keys", keys)
	}
	for _, key := range keys {
		if len(key) < 3 || key[:3] != "rl:" {
			t.Fatalf("unexpected non-rl key: %q", key)
		}
		if hasRouteKeyPrefix(key) {
			t.Fatalf("unexpected route: key: %q", key)
		}
	}
	want := map[string]struct{}{
		"rl:u1:/a": {},
		"rl:u1:/b": {},
	}
	for _, key := range keys {
		if _, ok := want[key]; !ok {
			t.Fatalf("unexpected key %q, want only %v", key, want)
		}
		delete(want, key)
	}
	if len(want) != 0 {
		t.Fatalf("missing expected keys: %v", want)
	}
}

func TestRedisLimiterRejectsRoutePrefixKeys(t *testing.T) {
	mr, rdb := newTestRedis(t)
	// Seed a legacy-shaped key; Allow must not create or touch route: keys.
	if err := mr.Set("route:u1:/legacy", "99"); err != nil {
		t.Fatalf("seed route: key: %v", err)
	}

	lim := ratelimit.NewRedis(rdb, ratelimit.Config{Limit: 5, Window: time.Minute})
	ok, err := lim.Allow(context.Background(), "u1", "/legacy")
	if err != nil {
		t.Fatalf("Allow: %v", err)
	}
	if !ok {
		t.Fatal("expected allow via rl: key, independent of seeded route: key")
	}

	var rlKeys, routeKeys []string
	for _, key := range mr.Keys() {
		switch {
		case len(key) >= 3 && key[:3] == "rl:":
			rlKeys = append(rlKeys, key)
		case hasRouteKeyPrefix(key):
			routeKeys = append(routeKeys, key)
		default:
			t.Fatalf("unexpected key shape: %q", key)
		}
	}
	if len(rlKeys) != 1 || rlKeys[0] != "rl:u1:/legacy" {
		t.Fatalf("rl keys = %v, want [rl:u1:/legacy]", rlKeys)
	}
	// Seeded legacy key may remain, but limiter must not write/update route: keys.
	if len(routeKeys) != 1 || routeKeys[0] != "route:u1:/legacy" {
		t.Fatalf("route keys = %v, want only the untouched seed route:u1:/legacy", routeKeys)
	}
	if got, err := mr.Get("route:u1:/legacy"); err != nil || got != "99" {
		t.Fatalf("seeded route: key mutated: got=%q err=%v", got, err)
	}
	if got, err := mr.Get("rl:u1:/legacy"); err != nil || got != "1" {
		t.Fatalf("rl: counter = %q err=%v, want 1", got, err)
	}
}
