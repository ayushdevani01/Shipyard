package postgres_test

import (
	"strings"
	"testing"

	"github.com/ayushdevani01/shipyard/src/service/postgres"
)

func TestAdminURL_ignoresDatabaseURL(t *testing.T) {
	t.Setenv("POSTGRES_ADMIN_URL", "")
	t.Setenv("DATABASE_URL", "postgres://app:pass@127.0.0.1:5432/appdb?sslmode=disable")

	got := postgres.AdminURL()
	want := "postgres://shipyard:shipyard@127.0.0.1:5432/shipyard?sslmode=disable"
	if got != want {
		t.Fatalf("AdminURL() = %q, want default %q (must ignore DATABASE_URL)", got, want)
	}
}

func TestAdminURL_prefersPostgresAdminURL(t *testing.T) {
	want := "postgres://admin:secret@db:5432/shipyard?sslmode=require"
	t.Setenv("POSTGRES_ADMIN_URL", want)
	t.Setenv("DATABASE_URL", "postgres://should-not-win@127.0.0.1:5432/x")

	if got := postgres.AdminURL(); got != want {
		t.Fatalf("AdminURL() = %q, want %q", got, want)
	}
}

func TestAdminURL_defaultWhenUnset(t *testing.T) {
	t.Setenv("POSTGRES_ADMIN_URL", "")
	got := postgres.AdminURL()
	if !strings.Contains(got, "shipyard") {
		t.Fatalf("AdminURL() = %q, want default shipyard DSN", got)
	}
}
