package ratelimit

import (
	"context"
	"time"
)

// Limiter decides whether a request is within rate limits for a subject and route.
type Limiter interface {
	Allow(ctx context.Context, sub, route string) (bool, error)
}

// Config holds fixed-window rate limit parameters.
type Config struct {
	Limit  int
	Window time.Duration
}

func normalizeConfig(cfg Config) Config {
	if cfg.Limit < 1 {
		cfg.Limit = 1
	}
	if cfg.Window <= 0 {
		cfg.Window = time.Minute
	}
	return cfg
}

// Key returns the Redis key for a subject and route.
func Key(sub, route string) string {
	return "rl:" + sub + ":" + route
}
