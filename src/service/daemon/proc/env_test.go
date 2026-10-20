package proc

import (
	"context"
	"os"
	"strings"
	"testing"
)

func TestGroupCommandDoesNotInheritControlPlaneCredentials(t *testing.T) {
	t.Setenv("GITHUB_IMPORT_CLIENT_SECRET", "server-only")
	t.Setenv("SHIPYARD_AES_KEY", "master-key")
	cmd := NewGroupCommand(context.Background(), "unused", nil, StartConfig{})
	for _, entry := range cmd.Env {
		if strings.Contains(entry, "server-only") || strings.Contains(entry, "master-key") {
			t.Fatal("control-plane secret inherited")
		}
	}
	cmd = NewGroupCommand(context.Background(), "unused", nil, StartConfig{Env: append(os.Environ(), "github_publish_client_secret=explicit-secret", "OPENAI_API_KEY=agent-key", "DATABASE_URL=project-db")})
	joined := strings.Join(cmd.Env, "\n")
	if strings.Contains(joined, "explicit-secret") || !strings.Contains(joined, "OPENAI_API_KEY=agent-key") || !strings.Contains(joined, "DATABASE_URL=project-db") {
		t.Fatal("sandbox credential boundary incorrect")
	}
}
