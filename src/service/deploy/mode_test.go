package deploy_test

import (
	"testing"

	"github.com/ayushdevani01/shipyard/src/service/deploy"
)

func TestParseMode(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name    string
		in      string
		want    deploy.Mode
		wantErr bool
	}{
		{name: "empty", in: "", want: deploy.ModeFake},
		{name: "whitespace", in: "  ", want: deploy.ModeFake},
		{name: "fake", in: "fake", want: deploy.ModeFake},
		{name: "fake upper", in: "FAKE", want: deploy.ModeFake},
		{name: "docker", in: "docker", want: deploy.ModeDocker},
		{name: "docker mixed", in: "DoCkEr", want: deploy.ModeDocker},
		{name: "invalid", in: "kubernetes", wantErr: true},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			got, err := deploy.ParseMode(tt.in)
			if tt.wantErr {
				if err == nil {
					t.Fatalf("ParseMode(%q) error = nil, want error", tt.in)
				}
				return
			}
			if err != nil {
				t.Fatalf("ParseMode(%q): %v", tt.in, err)
			}
			if got != tt.want {
				t.Fatalf("ParseMode(%q) = %q, want %q", tt.in, got, tt.want)
			}
		})
	}
}

func TestComponentsFromEnvFake(t *testing.T) {
	t.Setenv("SHIPYARD_DEPLOY_MODE", "fake")

	builder, runner, router, mode, err := deploy.ComponentsFromEnv()
	if err != nil {
		t.Fatalf("ComponentsFromEnv: %v", err)
	}
	if mode != deploy.ModeFake {
		t.Fatalf("mode = %q, want %q", mode, deploy.ModeFake)
	}
	if _, ok := builder.(*deploy.FakeBuilder); !ok {
		t.Fatalf("builder type = %T, want *deploy.FakeBuilder", builder)
	}
	if _, ok := runner.(*deploy.FakeRunner); !ok {
		t.Fatalf("runner type = %T, want *deploy.FakeRunner", runner)
	}
	if _, ok := router.(*deploy.FakeRouter); !ok {
		t.Fatalf("router type = %T, want *deploy.FakeRouter", router)
	}
}

func TestComponentsFromEnvDocker(t *testing.T) {
	t.Setenv("SHIPYARD_DEPLOY_MODE", "docker")
	t.Setenv("SHIPYARD_CADDY_ADMIN_URL", "http://127.0.0.1:2019")
	t.Setenv("SHIPYARD_BASE_DOMAIN", "shipyard.local")
	t.Setenv("SHIPYARD_ECR_REPOSITORY", "")
	t.Setenv("SHIPYARD_ECR_PUSH", "")

	builder, runner, router, mode, err := deploy.ComponentsFromEnv()
	if err != nil {
		t.Fatalf("ComponentsFromEnv: %v", err)
	}
	if mode != deploy.ModeDocker {
		t.Fatalf("mode = %q, want %q", mode, deploy.ModeDocker)
	}
	if _, ok := builder.(*deploy.DockerBuilder); !ok {
		t.Fatalf("builder type = %T, want *deploy.DockerBuilder", builder)
	}
	if _, ok := runner.(*deploy.DockerRunner); !ok {
		t.Fatalf("runner type = %T, want *deploy.DockerRunner", runner)
	}
	if _, ok := router.(*deploy.CaddyRouter); !ok {
		t.Fatalf("router type = %T, want *deploy.CaddyRouter", router)
	}
}

func TestComponentsFromEnvDockerECR(t *testing.T) {
	t.Setenv("SHIPYARD_DEPLOY_MODE", "docker")
	t.Setenv("SHIPYARD_CADDY_ADMIN_URL", "http://127.0.0.1:2019")
	t.Setenv("SHIPYARD_BASE_DOMAIN", "shipyard.local")
	t.Setenv("SHIPYARD_ECR_REPOSITORY", "123.dkr.ecr.us-east-1.amazonaws.com/shipyard")
	t.Setenv("SHIPYARD_ECR_PUSH", "false")

	builder, _, _, mode, err := deploy.ComponentsFromEnv()
	if err != nil {
		t.Fatalf("ComponentsFromEnv: %v", err)
	}
	if mode != deploy.ModeDocker {
		t.Fatalf("mode = %q, want %q", mode, deploy.ModeDocker)
	}
	ecr, ok := builder.(*deploy.ECRBuilder)
	if !ok {
		t.Fatalf("builder type = %T, want *deploy.ECRBuilder", builder)
	}
	if ecr.DoPush {
		t.Fatal("DoPush should be false")
	}
}

func TestComponentsFromEnvDefaultFake(t *testing.T) {
	t.Setenv("SHIPYARD_DEPLOY_MODE", "")

	builder, runner, router, mode, err := deploy.ComponentsFromEnv()
	if err != nil {
		t.Fatalf("ComponentsFromEnv: %v", err)
	}
	if mode != deploy.ModeFake {
		t.Fatalf("mode = %q, want %q", mode, deploy.ModeFake)
	}
	if _, ok := builder.(*deploy.FakeBuilder); !ok {
		t.Fatalf("builder type = %T, want *deploy.FakeBuilder", builder)
	}
	if _, ok := runner.(*deploy.FakeRunner); !ok {
		t.Fatalf("runner type = %T, want *deploy.FakeRunner", runner)
	}
	if _, ok := router.(*deploy.FakeRouter); !ok {
		t.Fatalf("router type = %T, want *deploy.FakeRouter", router)
	}
}

func TestComponentsFromEnvInvalid(t *testing.T) {
	t.Setenv("SHIPYARD_DEPLOY_MODE", "lambda")

	_, _, _, _, err := deploy.ComponentsFromEnv()
	if err == nil {
		t.Fatal("ComponentsFromEnv error = nil, want error")
	}
}
