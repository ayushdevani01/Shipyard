package postgres_test

import (
	"strings"
	"testing"

	"github.com/ayushdevani01/shipyard/src/service/postgres"
)

func TestSafeID_alphanumericOnly(t *testing.T) {
	tests := []struct {
		in   string
		want string
	}{
		{"abc123", "abc123"},
		{"my-project-1", "myproject1"},
		{"UPPER_case", "uppercase"},
		{"a@b#c$d%", "abcd"},
		{"", ""},
	}
	for _, tc := range tests {
		got := postgres.SafeID(tc.in)
		if got != tc.want {
			t.Errorf("SafeID(%q) = %q, want %q", tc.in, got, tc.want)
		}
	}
}

func TestSafeID_emptyAndWeirdChars(t *testing.T) {
	tests := []struct {
		name string
		in   string
		want string
	}{
		{"empty", "", ""},
		{"only dashes", "---", ""},
		{"only underscores", "___", ""},
		{"whitespace", " \t\n", ""},
		{"punctuation", "!@#$%^&*()", ""},
		{"unicode", "项目-αβγ", ""},
		{"mixed unicode and ascii", "foo-项目-bar", "foobar"},
		{"leading trailing junk", "--abc--", "abc"},
		{"spaces between", "a b c", "abc"},
		{"dots and slashes", "org/repo.name", "orgreponame"},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			got := postgres.SafeID(tc.in)
			if got != tc.want {
				t.Errorf("SafeID(%q) = %q, want %q", tc.in, got, tc.want)
			}
		})
	}
}

func TestSafeID_truncatesToPostgresIdentifierBudget(t *testing.T) {
	// db_ + SafeID must fit in 63-byte Postgres identifier limit → SafeID ≤ 60.
	const maxLen = 60

	long := strings.Repeat("a", 100)
	got := postgres.SafeID(long)
	if len(got) != maxLen {
		t.Fatalf("SafeID(100 a's) len = %d, want %d", len(got), maxLen)
	}
	if got != strings.Repeat("a", maxLen) {
		t.Fatalf("SafeID truncated incorrectly: %q", got)
	}

	// Hyphens inflate input length but only alphanumerics count toward the cap.
	withJunk := strings.Repeat("b-", 80) // 80 alphanumerics + 80 hyphens
	got = postgres.SafeID(withJunk)
	if len(got) != maxLen {
		t.Fatalf("SafeID(hyphenated) len = %d, want %d", len(got), maxLen)
	}
	if got != strings.Repeat("b", maxLen) {
		t.Fatalf("SafeID hyphenated truncate = %q, want %d b's", got, maxLen)
	}

	// Exactly at the limit is unchanged.
	exact := strings.Repeat("c", maxLen)
	if got := postgres.SafeID(exact); got != exact {
		t.Fatalf("SafeID(exact %d) = %q, want unchanged", maxLen, got)
	}

	// One over the limit truncates deterministically to the prefix.
	over := strings.Repeat("d", maxLen+1)
	want := strings.Repeat("d", maxLen)
	if got := postgres.SafeID(over); got != want {
		t.Fatalf("SafeID(over) = %q, want %q", got, want)
	}
}

func TestSafeID_truncationIsDeterministic(t *testing.T) {
	in := strings.Repeat("xy-z!", 30) // long, with junk
	a := postgres.SafeID(in)
	b := postgres.SafeID(in)
	if a != b {
		t.Fatalf("non-deterministic: %q vs %q", a, b)
	}
	if len(a) != 60 {
		t.Fatalf("len = %d, want 60", len(a))
	}
}

func TestSafeID_lowercasesForDSNCompatibility(t *testing.T) {
	// Unquoted DSN usernames/dbnames are folded to lowercase by Postgres.
	// SafeID must lowercase so quoted CREATE ROLE/DATABASE names match the DSN.
	got := postgres.SafeID("MyProject-ABC")
	want := "myprojectabc"
	if got != want {
		t.Fatalf("SafeID(%q) = %q, want %q", "MyProject-ABC", got, want)
	}
}

func TestSafeID_stripsSQLInjectionPayloads(t *testing.T) {
	tests := []struct {
		in   string
		want string
	}{
		{`'; DROP TABLE users;--`, "droptableusers"},
		{`1' OR '1'='1`, "1or11"},
		{"proj\"; DROP ROLE p_x;--", "projdroprolepx"},
		{"db_evil); CREATE ROLE hacked LOGIN;--", "dbevilcreaterolehackedlogin"},
		{"$1; SELECT pg_sleep(10)", "1selectpgsleep10"},
	}
	for _, tc := range tests {
		got := postgres.SafeID(tc.in)
		if got != tc.want {
			t.Errorf("SafeID(%q) = %q, want %q", tc.in, got, tc.want)
		}
		if strings.ContainsAny(got, ` "'\;()-`) {
			t.Errorf("SafeID(%q) retained SQL metacharacters: %q", tc.in, got)
		}
	}
}
