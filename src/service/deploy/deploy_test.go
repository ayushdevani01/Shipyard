package deploy_test

import (
	"context"
	"errors"
	"strings"
	"testing"

	"github.com/ayushdevani01/shipyard/src/service/deploy"
)

func TestServiceDeploy(t *testing.T) {
	t.Parallel()

	ctx := context.Background()
	builder := deploy.NewFakeBuilder()
	runner := deploy.NewFakeRunner()
	router := deploy.NewFakeRouter()

	svc := deploy.NewService(deploy.Config{
		BaseDomain: "shipyard.local",
	}, builder, runner, router)

	url, err := svc.Deploy(ctx, "proj-abc", "/tmp/workspace")
	if err != nil {
		t.Fatalf("Deploy: %v", err)
	}
	wantURL := "http://proj-abc.shipyard.local"
	if url != wantURL {
		t.Fatalf("url = %q, want %q", url, wantURL)
	}

	if got := builder.LastProjectID(); got != "proj-abc" {
		t.Fatalf("builder projectID = %q, want proj-abc", got)
	}
	if got := builder.LastWorkDir(); got != "/tmp/workspace" {
		t.Fatalf("builder workDir = %q, want /tmp/workspace", got)
	}
	if got := builder.LastImageTag(); got != "shipyard/proj-abc:latest" {
		t.Fatalf("builder imageTag = %q, want shipyard/proj-abc:latest", got)
	}

	if got := runner.LastProjectID(); got != "proj-abc" {
		t.Fatalf("runner projectID = %q, want proj-abc", got)
	}
	if got := runner.LastImageTag(); got != "shipyard/proj-abc:latest" {
		t.Fatalf("runner imageTag = %q, want shipyard/proj-abc:latest", got)
	}

	if got := router.LastProjectID(); got != "proj-abc" {
		t.Fatalf("router projectID = %q, want proj-abc", got)
	}
	if got := router.LastHostPort(); got != runner.AssignedPort("proj-abc") {
		t.Fatalf("router hostPort = %d, want %d", got, runner.AssignedPort("proj-abc"))
	}
}

func TestServiceUndeploy(t *testing.T) {
	t.Parallel()

	ctx := context.Background()
	builder := deploy.NewFakeBuilder()
	runner := deploy.NewFakeRunner()
	router := deploy.NewFakeRouter()
	svc := deploy.NewService(deploy.Config{BaseDomain: "shipyard.local"}, builder, runner, router)

	if _, err := svc.Deploy(ctx, "proj-xyz", "/work"); err != nil {
		t.Fatalf("Deploy: %v", err)
	}

	if err := svc.Undeploy(ctx, "proj-xyz"); err != nil {
		t.Fatalf("Undeploy: %v", err)
	}
	if !runner.Stopped("proj-xyz") {
		t.Fatal("expected runner to stop container for proj-xyz")
	}
	if router.Deleted("proj-xyz") != 1 {
		t.Fatalf("DeleteRoute calls = %d, want 1", router.Deleted("proj-xyz"))
	}
}

func TestServiceDeployBuildError(t *testing.T) {
	t.Parallel()

	ctx := context.Background()
	builder := deploy.NewFakeBuilder()
	builder.SetBuildErr(errors.New("build failed"))
	runner := deploy.NewFakeRunner()
	router := deploy.NewFakeRouter()
	svc := deploy.NewService(deploy.Config{BaseDomain: "shipyard.local"}, builder, runner, router)

	_, err := svc.Deploy(ctx, "proj-fail", "/work")
	if err == nil {
		t.Fatal("expected Deploy error")
	}
	if runner.RunCount() != 0 {
		t.Fatalf("RunCount = %d, want 0 when build fails", runner.RunCount())
	}
	if router.SetCount() != 0 {
		t.Fatalf("SetCount = %d, want 0 when build fails", router.SetCount())
	}
}

func TestServiceDeployRouteErrorStopsContainer(t *testing.T) {
	t.Parallel()

	ctx := context.Background()
	builder := deploy.NewFakeBuilder()
	runner := deploy.NewFakeRunner()
	router := deploy.NewFakeRouter()
	router.SetRouteErr(errors.New("caddy unavailable"))
	svc := deploy.NewService(deploy.Config{BaseDomain: "shipyard.local"}, builder, runner, router)

	_, err := svc.Deploy(ctx, "proj-route-fail", "/work")
	if err == nil {
		t.Fatal("expected Deploy error")
	}
	if !strings.Contains(err.Error(), "route") || !strings.Contains(err.Error(), "caddy unavailable") {
		t.Fatalf("error = %v, want wrapped route failure", err)
	}
	if router.SetCount() != 1 {
		t.Fatalf("SetCount = %d, want 1", router.SetCount())
	}
	if !runner.Stopped("proj-route-fail") {
		t.Fatal("expected runner.Stop after SetRoute failure (no orphaned container)")
	}
}

func TestFakeRunnerStopIdempotent(t *testing.T) {
	t.Parallel()

	ctx := context.Background()
	runner := deploy.NewFakeRunner()

	// Never started — must succeed (matches docker rm -f).
	if err := runner.Stop(ctx, "never-ran"); err != nil {
		t.Fatalf("Stop never-ran: %v", err)
	}

	if _, err := runner.Run(ctx, "proj-idem", "shipyard/proj-idem:latest"); err != nil {
		t.Fatalf("Run: %v", err)
	}
	if err := runner.Stop(ctx, "proj-idem"); err != nil {
		t.Fatalf("Stop: %v", err)
	}
	if err := runner.Stop(ctx, "proj-idem"); err != nil {
		t.Fatalf("second Stop: %v", err)
	}
	if !runner.Stopped("proj-idem") {
		t.Fatal("expected proj-idem stopped after double Stop")
	}
}
