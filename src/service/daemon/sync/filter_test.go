package sync_test

import (
	"testing"

	dsync "github.com/ayushdevani01/shipyard/src/service/daemon/sync"
)

func TestShouldSyncIncludesProjectFiles(t *testing.T) {
	t.Parallel()

	cases := []struct {
		path string
		want bool
	}{
		{"README.md", true},
		{"src/main.go", true},
		{".git/config", true},
		{".git/HEAD", true},
		{".claude/memory/session.json", true},
		{".opencode/state.json", true},
		{".codex/history.json", true},
	}

	for _, tc := range cases {
		if got := dsync.ShouldSync(tc.path); got != tc.want {
			t.Errorf("ShouldSync(%q) = %v, want %v", tc.path, got, tc.want)
		}
	}
}

func TestShouldSyncIgnoresTransientDirs(t *testing.T) {
	t.Parallel()

	cases := []string{
		"node_modules/lodash/index.js",
		"frontend/node_modules/react/index.js",
		".next/server/pages/index.js",
		".cache/webpack/stats.json",
		"pkg/.cache/build/output",
		".shipyard-mirror/README.md",
		".shipyard/secrets.env",
		".shipyard/env/shipyard-run.env",
	}

	for _, path := range cases {
		if dsync.ShouldSync(path) {
			t.Errorf("ShouldSync(%q) = true, want false", path)
		}
	}
}

func TestShouldSyncExcludesCredentialFiles(t *testing.T) {
	t.Parallel()

	cases := []string{
		".credentials.json",
		"subdir/.credentials.json",
		"deep/a/b/c/.credentials.json",
		".claude/.credentials.json",
		".claude/auth.json",
		".claude/memory/auth.json",
		".claude/subdir/.credentials.json",
		".claude/subdir/auth.json",
		"home/.claude/.credentials.json",
		"home/.claude/auth.json",
		".local/share/opencode/auth.json",
		"prefix/.local/share/opencode/auth.json",
		".codex/auth.json",
		"nested/.codex/config/auth.json",
		".opencode/auth.json",
		"apps/.opencode/auth.json",
		`.claude\.credentials.json`,
		`.opencode\auth.json`,
	}

	for _, path := range cases {
		if dsync.ShouldSync(path) {
			t.Errorf("ShouldSync(%q) = true, want false (credential file)", path)
		}
	}
}

func TestShouldSyncIncludesNonCredentialClaudeFiles(t *testing.T) {
	t.Parallel()

	cases := []string{
		".claude/projects/foo.json",
		".claude/settings.json",
		".claude/config.json",
		".claude/memory/session.json",
		"auth.json",
		"src/auth.json",
		"packages/api/auth.json",
		// Substring lookalikes must NOT count as agent homes (§9.5 = path segments).
		"vendor/my.claude/auth.json",
		"tools.opencode/auth.json",
		"lib.codex/auth.json",
	}

	for _, path := range cases {
		if !dsync.ShouldSync(path) {
			t.Errorf("ShouldSync(%q) = false, want true", path)
		}
	}
}
