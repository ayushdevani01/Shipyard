package postgres_test

import (
	"context"
	"strings"
	"testing"

	"github.com/ayushdevani01/shipyard/src/service/postgres"
)

func TestMemoryProvision_returnsDeterministicDSN(t *testing.T) {
	ctx := context.Background()
	m := postgres.NewMemory()

	dsn1, err := m.Provision(ctx, "proj-abc")
	if err != nil {
		t.Fatalf("Provision: %v", err)
	}
	dsn2, err := m.Provision(ctx, "proj-abc")
	if err != nil {
		t.Fatalf("Provision again: %v", err)
	}
	if dsn1 != dsn2 {
		t.Fatalf("expected deterministic DSN, got %q and %q", dsn1, dsn2)
	}
	want := "postgres://p_projabc:fakepass@127.0.0.1:5432/db_projabc?sslmode=disable"
	if dsn1 != want {
		t.Fatalf("got DSN %q, want %q", dsn1, want)
	}
}

func TestMemoryDrop_removesProvisionedDSN(t *testing.T) {
	ctx := context.Background()
	m := postgres.NewMemory()

	if _, err := m.Provision(ctx, "drop-me"); err != nil {
		t.Fatalf("Provision: %v", err)
	}
	if err := m.Drop(ctx, "drop-me"); err != nil {
		t.Fatalf("Drop: %v", err)
	}
	// Re-provision after drop should succeed with same deterministic DSN.
	dsn, err := m.Provision(ctx, "drop-me")
	if err != nil {
		t.Fatalf("Provision after drop: %v", err)
	}
	want := "postgres://p_dropme:fakepass@127.0.0.1:5432/db_dropme?sslmode=disable"
	if dsn != want {
		t.Fatalf("got %q, want %q", dsn, want)
	}
}

func TestMemoryProvision_emptySafeIDReturnsError(t *testing.T) {
	ctx := context.Background()
	m := postgres.NewMemory()

	for _, id := range []string{"", "---", "!@#", " \t"} {
		dsn, err := m.Provision(ctx, id)
		if err == nil {
			t.Fatalf("Provision(%q): expected error, got dsn %q", id, dsn)
		}
		if !strings.Contains(err.Error(), "empty project id after sanitization") {
			t.Fatalf("Provision(%q): got %v, want empty-after-sanitization error", id, err)
		}
		if dsn != "" {
			t.Fatalf("Provision(%q): got non-empty dsn %q on error", id, dsn)
		}
	}
}

func TestMemoryDrop_emptySafeIDReturnsError(t *testing.T) {
	ctx := context.Background()
	m := postgres.NewMemory()

	for _, id := range []string{"", "---", "!@#", " \t"} {
		if err := m.Drop(ctx, id); err == nil {
			t.Fatalf("Drop(%q): expected empty-after-sanitization error", id)
		} else if !strings.Contains(err.Error(), "empty project id after sanitization") {
			t.Fatalf("Drop(%q): got %v, want empty-after-sanitization error", id, err)
		}
	}
}
