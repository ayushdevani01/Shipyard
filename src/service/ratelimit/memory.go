package ratelimit

import (
	"context"
	"sync"
	"time"
)

type window struct {
	count   int
	resetAt time.Time
}

// Memory implements fixed-window rate limiting in process for tests and local dev.
type Memory struct {
	cfg Config

	mu      sync.Mutex
	entries map[string]window
}

// NewMemory returns an in-memory fixed-window limiter.
func NewMemory(cfg Config) *Memory {
	return &Memory{
		cfg:     normalizeConfig(cfg),
		entries: make(map[string]window),
	}
}

// Allow reports whether the request is within the configured limit.
func (m *Memory) Allow(_ context.Context, sub, route string) (bool, error) {
	key := Key(sub, route)
	now := time.Now()

	m.mu.Lock()
	defer m.mu.Unlock()

	entry, ok := m.entries[key]
	if !ok || !now.Before(entry.resetAt) {
		m.entries[key] = window{count: 1, resetAt: now.Add(m.cfg.Window)}
		return true, nil
	}

	if entry.count >= m.cfg.Limit {
		return false, nil
	}

	entry.count++
	m.entries[key] = entry
	return true, nil
}
