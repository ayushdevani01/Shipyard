package deploy

import (
	"errors"
	"os"
	"path/filepath"
	"slices"
	"testing"
)

func TestDockerRunArgsOnFailureAndEnvFile(t *testing.T) {
	root := t.TempDir()
	t.Setenv("SHIPYARD_WORKSPACE_ROOT", root)
	t.Setenv("SHIPYARD_DEPLOY_ENV_FILE", "")
	t.Setenv("SHIPYARD_DEPLOY_APP_PORT", "")
	t.Setenv("SHIPYARD_DEPLOY_HEALTH_PATH", "")

	r := NewDockerRunner()
	args := r.dockerRunArgs("myproj", "shipyard/myproj:latest")
	restartIdx := slices.Index(args, "--restart")
	if restartIdx < 0 || restartIdx+1 >= len(args) || args[restartIdx+1] != "on-failure" {
		t.Fatalf("args = %v, want --restart on-failure", args)
	}
	if slices.Contains(args, "unless-stopped") {
		t.Fatalf("must not use unless-stopped: %v", args)
	}
	if slices.Contains(args, "--env-file") {
		t.Fatalf("no env file yet, got %v", args)
	}

	projEnv := filepath.Join(root, "myproj", ".env")
	if err := os.MkdirAll(filepath.Dir(projEnv), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(projEnv, []byte("X=1\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	args = r.dockerRunArgs("myproj", "shipyard/myproj:latest")
	efIdx := slices.Index(args, "--env-file")
	if efIdx < 0 || efIdx+1 >= len(args) || args[efIdx+1] != projEnv {
		t.Fatalf("args = %v, want --env-file %s", args, projEnv)
	}
	if args[len(args)-1] != "shipyard/myproj:latest" {
		t.Fatalf("image tag last = %q", args[len(args)-1])
	}
}

func TestParsePublishedPort(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name    string
		output  string
		want    int
		wantErr bool
	}{
		{
			name:   "ipv4 mapping",
			output: "0.0.0.0:49152",
			want:   49152,
		},
		{
			name:   "ipv6 mapping",
			output: "[::]:1234",
			want:   1234,
		},
		{
			name:   "trailing newline",
			output: "0.0.0.0:8080\n",
			want:   8080,
		},
		{
			name:    "empty",
			output:  "",
			wantErr: true,
		},
		{
			name:    "whitespace only",
			output:  "   \n",
			wantErr: true,
		},
		{
			name:    "garbage no colon",
			output:  "not-a-port",
			wantErr: true,
		},
		{
			name:    "garbage non-numeric port",
			output:  "0.0.0.0:abc",
			wantErr: true,
		},
	}

	for _, tt := range tests {
		tt := tt
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			got, err := parsePublishedPort(tt.output)
			if tt.wantErr {
				if err == nil {
					t.Fatalf("parsePublishedPort(%q) = %d, want error", tt.output, got)
				}
				return
			}
			if err != nil {
				t.Fatalf("parsePublishedPort(%q) unexpected error: %v", tt.output, err)
			}
			if got != tt.want {
				t.Fatalf("parsePublishedPort(%q) = %d, want %d", tt.output, got, tt.want)
			}
		})
	}
}

func TestInterpretHealthStatus(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name      string
		status    string
		wantNil   bool
		wantWait  bool
		wantUnhlthy bool
	}{
		{
			name:    "healthy",
			status:  "healthy",
			wantNil: true,
		},
		{
			name:     "starting",
			status:   "starting",
			wantWait: true,
		},
		{
			name:     "empty",
			status:   "",
			wantWait: true,
		},
		{
			name:        "unhealthy",
			status:      "unhealthy",
			wantUnhlthy: true,
		},
		{
			name:        "unknown status",
			status:      "weird",
			wantUnhlthy: true,
		},
	}

	for _, tt := range tests {
		tt := tt
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			err := interpretHealthStatus(tt.status)
			switch {
			case tt.wantNil:
				if err != nil {
					t.Fatalf("interpretHealthStatus(%q) = %v, want nil", tt.status, err)
				}
			case tt.wantWait:
				if !errors.Is(err, errHealthWaiting) {
					t.Fatalf("interpretHealthStatus(%q) = %v, want errHealthWaiting", tt.status, err)
				}
			case tt.wantUnhlthy:
				if err == nil || errors.Is(err, errHealthWaiting) {
					t.Fatalf("interpretHealthStatus(%q) = %v, want unhealthy error", tt.status, err)
				}
			}
		})
	}
}
