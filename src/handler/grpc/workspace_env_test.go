package daemonrpc

import (
	"strings"
	"testing"
)

func TestPreviewProcessDoesNotInheritControlPlaneSecrets(t *testing.T) {
	t.Setenv("GITHUB_OAUTH_CLIENT_SECRET", "do-not-forward")
	t.Setenv("AWS_SECRET_ACCESS_KEY", "do-not-forward")
	t.Setenv("SHIPYARD_SESSION_SECRET", "do-not-forward")
	t.Setenv("OPENAI_API_KEY", "do-not-forward")
	t.Setenv("PATH", "test-path")
	env := strings.Join(previewEnvironment(), "\n")
	if strings.Contains(env, "do-not-forward") || !strings.Contains(env, "PATH=test-path") {
		t.Fatal("unsafe preview environment")
	}
}
