package agents_test

import (
	"os"
	"path/filepath"
	"reflect"
	"testing"

	"github.com/ayushdevani01/shipyard/src/service/daemon/agents"
)

func TestBuildClaudeArgsOrderWithModel(t *testing.T) {
	got := agents.BuildClaudeArgs("sonnet", "fix the bug", 15)
	want := []string{
		"--model", "sonnet",
		"--permission-mode", "bypassPermissions",
		"--output-format", "json",
		"--max-turns", "15",
		"-p", "fix the bug",
	}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("BuildClaudeArgs() = %#v, want %#v", got, want)
	}
}

func TestBuildClaudeArgsOrderWithoutModel(t *testing.T) {
	got := agents.BuildClaudeArgs("", "hello", 10)
	want := []string{
		"--permission-mode", "bypassPermissions",
		"--output-format", "json",
		"--max-turns", "10",
		"-p", "hello",
	}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("BuildClaudeArgs() = %#v, want %#v", got, want)
	}
}

func TestBuildClaudeArgsDefaultMaxTurns(t *testing.T) {
	got := agents.BuildClaudeArgs("haiku", "ping", 0)
	// [--model haiku --permission-mode bypassPermissions --output-format json --max-turns 15 -p ping]
	if got[6] != "--max-turns" || got[7] != "15" || got[8] != "-p" {
		t.Fatalf("unexpected argv layout / default max-turns: %#v", got)
	}
}

// §9.22 / secrets: Claude uses bypassPermissions + setup-token/API key env — never device-code.
func TestBuildClaudeArgsOmitsDeviceCodeAndDeprecatedFlags(t *testing.T) {
	got := agents.BuildClaudeArgs("sonnet", "hi", 15)
	forbidden := []string{
		"device-code", "--device-code", "device_code",
		"--login", "login",
		"--dangerously-skip-permissions", // prefer explicit --permission-mode bypassPermissions
	}
	for _, arg := range got {
		for _, bad := range forbidden {
			if arg == bad {
				t.Fatalf("argv must not include %q; got %#v", bad, got)
			}
		}
	}
	foundMode := false
	for i := 0; i+1 < len(got); i++ {
		if got[i] == "--permission-mode" && got[i+1] == "bypassPermissions" {
			foundMode = true
			break
		}
	}
	if !foundMode {
		t.Fatalf("argv missing --permission-mode bypassPermissions: %#v", got)
	}
}

func TestClaudeAuthFromEnvPrefersOAuth(t *testing.T) {
	t.Setenv("CLAUDE_CODE_OAUTH_TOKEN", "oauth-token")
	t.Setenv("ANTHROPIC_API_KEY", "api-key")
	key, val := agents.ClaudeAuthFromEnv()
	if key != "CLAUDE_CODE_OAUTH_TOKEN" || val != "oauth-token" {
		t.Fatalf("ClaudeAuthFromEnv = (%q, %q), want OAuth", key, val)
	}
}

func TestClaudeAuthFromEnvFallsBackToAPIKey(t *testing.T) {
	t.Setenv("CLAUDE_CODE_OAUTH_TOKEN", "")
	t.Setenv("ANTHROPIC_API_KEY", "api-only")
	key, val := agents.ClaudeAuthFromEnv()
	if key != "ANTHROPIC_API_KEY" || val != "api-only" {
		t.Fatalf("ClaudeAuthFromEnv = (%q, %q), want API key", key, val)
	}
}

func TestInjectClaudeCredentialsPrefersOAuthOverAPIKeyFromProcess(t *testing.T) {
	t.Setenv("CLAUDE_CODE_OAUTH_TOKEN", "oauth-from-setup-token")
	t.Setenv("ANTHROPIC_API_KEY", "api-key")

	env := agents.InjectClaudeCredentials(nil)
	if env["CLAUDE_CODE_OAUTH_TOKEN"] != "oauth-from-setup-token" {
		t.Fatalf("OAuth = %q, want oauth-from-setup-token", env["CLAUDE_CODE_OAUTH_TOKEN"])
	}
	if _, ok := env["ANTHROPIC_API_KEY"]; ok {
		t.Fatal("ANTHROPIC_API_KEY must not be set when OAuth token is present")
	}
}

func TestInjectClaudeCredentialsFallsBackToAPIKey(t *testing.T) {
	t.Setenv("CLAUDE_CODE_OAUTH_TOKEN", "")
	t.Setenv("ANTHROPIC_API_KEY", "api-key-only")

	env := agents.InjectClaudeCredentials(map[string]string{})
	if env["ANTHROPIC_API_KEY"] != "api-key-only" {
		t.Fatalf("API key = %q, want api-key-only", env["ANTHROPIC_API_KEY"])
	}
	if _, ok := env["CLAUDE_CODE_OAUTH_TOKEN"]; ok {
		t.Fatal("unexpected CLAUDE_CODE_OAUTH_TOKEN")
	}
}

func TestInjectClaudeCredentialsMapPrefersOAuth(t *testing.T) {
	t.Setenv("CLAUDE_CODE_OAUTH_TOKEN", "")
	t.Setenv("ANTHROPIC_API_KEY", "")

	env := agents.InjectClaudeCredentials(map[string]string{
		"CLAUDE_CODE_OAUTH_TOKEN": "map-oauth",
		"ANTHROPIC_API_KEY":       "map-key",
		"OTHER":                   "keep",
	})
	if env["CLAUDE_CODE_OAUTH_TOKEN"] != "map-oauth" {
		t.Fatalf("OAuth = %q, want map-oauth", env["CLAUDE_CODE_OAUTH_TOKEN"])
	}
	if _, ok := env["ANTHROPIC_API_KEY"]; ok {
		t.Fatal("ANTHROPIC_API_KEY must be dropped when OAuth is present")
	}
	if env["OTHER"] != "keep" {
		t.Fatalf("OTHER = %q, want keep", env["OTHER"])
	}
}

func TestInjectClaudeCredentialsMapOverridesProcess(t *testing.T) {
	t.Setenv("CLAUDE_CODE_OAUTH_TOKEN", "process-oauth")
	t.Setenv("ANTHROPIC_API_KEY", "process-key")

	env := agents.InjectClaudeCredentials(map[string]string{
		"CLAUDE_CODE_OAUTH_TOKEN": "map-oauth",
	})
	if env["CLAUDE_CODE_OAUTH_TOKEN"] != "map-oauth" {
		t.Fatalf("OAuth = %q, want map-oauth (map wins over process)", env["CLAUDE_CODE_OAUTH_TOKEN"])
	}
}

func TestPrepareClaudeRunEnvDropsAPIKeyAfterSecretsMerge(t *testing.T) {
	t.Setenv("CLAUDE_CODE_OAUTH_TOKEN", "")
	t.Setenv("ANTHROPIC_API_KEY", "")

	workDir := t.TempDir()
	shipyardDir := filepath.Join(workDir, ".shipyard")
	if err := os.MkdirAll(shipyardDir, 0o700); err != nil {
		t.Fatal(err)
	}
	content := "CLAUDE_CODE_OAUTH_TOKEN=oauth-from-secrets\nANTHROPIC_API_KEY=api-from-secrets\n"
	if err := os.WriteFile(filepath.Join(shipyardDir, "secrets.env"), []byte(content), 0o600); err != nil {
		t.Fatal(err)
	}

	// Old order (inject then remesh) reintroduces ANTHROPIC_API_KEY because
	// MergeRunEnv only lets callers win when the key is present — delete loses.
	premature := agents.InjectClaudeCredentials(agents.MergeRunEnv(workDir, nil))
	remeshed := agents.MergeRunEnv(workDir, premature)
	if remeshed["ANTHROPIC_API_KEY"] != "api-from-secrets" {
		t.Fatalf("precondition: remesh should restore API key, got %#v", remeshed)
	}

	env := agents.PrepareClaudeRunEnv(workDir, nil)
	if env["CLAUDE_CODE_OAUTH_TOKEN"] != "oauth-from-secrets" {
		t.Fatalf("OAuth = %q, want oauth-from-secrets", env["CLAUDE_CODE_OAUTH_TOKEN"])
	}
	if _, ok := env["ANTHROPIC_API_KEY"]; ok {
		t.Fatalf("ANTHROPIC_API_KEY must stay absent after PrepareClaudeRunEnv, got %#v", env)
	}
}
