package postgres

import (
	"context"
	"fmt"
	"sync"
)

// Memory is an in-memory [Provisioner] for unit tests.
// It returns deterministic fake DSNs using the same p_/db_ naming as [Admin]
// and does not connect to a real Postgres server.
type Memory struct {
	mu      sync.Mutex
	active  map[string]string
}

// NewMemory returns an empty in-memory provisioner.
func NewMemory() *Memory {
	return &Memory{
		active: make(map[string]string),
	}
}

func (m *Memory) Provision(_ context.Context, projectID string) (string, error) {
	safe := SafeID(projectID)
	if safe == "" {
		return "", fmt.Errorf("postgres: empty project id after sanitization")
	}
	dsn := fmt.Sprintf("postgres://p_%s:fakepass@127.0.0.1:5432/db_%s?sslmode=disable", safe, safe)
	m.mu.Lock()
	m.active[safe] = dsn
	m.mu.Unlock()
	return dsn, nil
}

func (m *Memory) Drop(_ context.Context, projectID string) error {
	safe := SafeID(projectID)
	if safe == "" {
		return fmt.Errorf("postgres: empty project id after sanitization")
	}
	m.mu.Lock()
	delete(m.active, safe)
	m.mu.Unlock()
	return nil
}

var _ Provisioner = (*Memory)(nil)
