package ratelimit_test

import (
	"testing"
	"time"

	"github.com/ayushdevani01/shipyard/src/service/ratelimit"
)

func TestLimiterFromEnvMemoryWhenMemoryStoreOne(t *testing.T) {
	t.Setenv("SHIPYARD_MEMORY_STORE", "1")
	t.Setenv("REDIS_URL", "redis://127.0.0.1:6379/0")

	lim, backend, err := ratelimit.LimiterFromEnv(ratelimit.DefaultConfig())
	if err != nil {
		t.Fatalf("LimiterFromEnv: %v", err)
	}
	if backend != ratelimit.BackendMemory {
		t.Fatalf("backend = %q, want %q", backend, ratelimit.BackendMemory)
	}
	if _, ok := lim.(*ratelimit.Memory); !ok {
		t.Fatalf("limiter type = %T, want *ratelimit.Memory", lim)
	}
}

func TestLimiterFromEnvMemoryWhenMemoryStoreTrue(t *testing.T) {
	t.Setenv("SHIPYARD_MEMORY_STORE", "true")
	t.Setenv("REDIS_URL", "redis://127.0.0.1:6379/0")

	lim, backend, err := ratelimit.LimiterFromEnv(ratelimit.Config{Limit: 10, Window: time.Minute})
	if err != nil {
		t.Fatalf("LimiterFromEnv: %v", err)
	}
	if backend != ratelimit.BackendMemory {
		t.Fatalf("backend = %q, want %q", backend, ratelimit.BackendMemory)
	}
	if _, ok := lim.(*ratelimit.Memory); !ok {
		t.Fatalf("limiter type = %T, want *ratelimit.Memory", lim)
	}
}

func TestLimiterFromEnvMemoryWhenRedisURLUnset(t *testing.T) {
	t.Setenv("SHIPYARD_MEMORY_STORE", "")
	t.Setenv("REDIS_URL", "")

	lim, backend, err := ratelimit.LimiterFromEnv(ratelimit.DefaultConfig())
	if err != nil {
		t.Fatalf("LimiterFromEnv: %v", err)
	}
	if backend != ratelimit.BackendMemory {
		t.Fatalf("backend = %q, want %q", backend, ratelimit.BackendMemory)
	}
	if _, ok := lim.(*ratelimit.Memory); !ok {
		t.Fatalf("limiter type = %T, want *ratelimit.Memory", lim)
	}
}

func TestLimiterFromEnvRedisWhenURLSet(t *testing.T) {
	t.Setenv("SHIPYARD_MEMORY_STORE", "0")
	t.Setenv("REDIS_URL", "redis://127.0.0.1:6379/0")

	lim, backend, err := ratelimit.LimiterFromEnv(ratelimit.DefaultConfig())
	if err != nil {
		t.Fatalf("LimiterFromEnv: %v", err)
	}
	if backend != ratelimit.BackendRedis {
		t.Fatalf("backend = %q, want %q", backend, ratelimit.BackendRedis)
	}
	if _, ok := lim.(*ratelimit.Redis); !ok {
		t.Fatalf("limiter type = %T, want *ratelimit.Redis", lim)
	}
}

func TestLimiterFromEnvInvalidRedisURL(t *testing.T) {
	t.Setenv("SHIPYARD_MEMORY_STORE", "")
	t.Setenv("REDIS_URL", "://bad")

	_, _, err := ratelimit.LimiterFromEnv(ratelimit.DefaultConfig())
	if err == nil {
		t.Fatal("LimiterFromEnv error = nil, want parse error")
	}
}

func TestLimiterFromEnvMemoryStoreTakesPrecedenceOverRedisURL(t *testing.T) {
	t.Setenv("SHIPYARD_MEMORY_STORE", "1")
	t.Setenv("REDIS_URL", "redis://127.0.0.1:6379/0")

	_, backend, err := ratelimit.LimiterFromEnv(ratelimit.DefaultConfig())
	if err != nil {
		t.Fatalf("LimiterFromEnv: %v", err)
	}
	if backend != ratelimit.BackendMemory {
		t.Fatalf("backend = %q, want memory (SHIPYARD_MEMORY_STORE wins)", backend)
	}
}
