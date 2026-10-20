package ratelimit

import (
	"fmt"
	"os"
	"strconv"
	"strings"
	"time"

	"github.com/redis/go-redis/v9"
)

// Backend identifies which Limiter [LimiterFromEnv] selected.
type Backend string

const (
	BackendMemory Backend = "memory"
	BackendRedis  Backend = "redis"
)

// DefaultConfig is the control-plane default rate limit (120 requests per minute).
func DefaultConfig() Config {
	return Config{Limit: 120, Window: time.Minute}
}

// LimiterFromEnv selects a [Limiter] from the environment.
//
// Recognized variables:
//
//   - SHIPYARD_MEMORY_STORE — when "1" or "true" (strconv.ParseBool), returns
//     an in-memory limiter for local/dev mode
//   - REDIS_URL — Redis connection URL; when unset/empty (and memory store is
//     not forced), falls back to Memory so local runs work without Redis
//
// Otherwise returns a Redis-backed limiter using REDIS_URL.
func LimiterFromEnv(cfg Config) (Limiter, Backend, error) {
	cfg = normalizeConfig(cfg)

	if memoryStoreEnabled() {
		return NewMemory(cfg), BackendMemory, nil
	}

	redisURL := strings.TrimSpace(os.Getenv("REDIS_URL"))
	if redisURL == "" {
		return NewMemory(cfg), BackendMemory, nil
	}

	opts, err := redis.ParseURL(redisURL)
	if err != nil {
		return nil, "", fmt.Errorf("ratelimit: parse REDIS_URL: %w", err)
	}
	return NewRedis(redis.NewClient(opts), cfg), BackendRedis, nil
}

func memoryStoreEnabled() bool {
	raw := strings.TrimSpace(os.Getenv("SHIPYARD_MEMORY_STORE"))
	if raw == "" {
		return false
	}
	ok, err := strconv.ParseBool(raw)
	return err == nil && ok
}
