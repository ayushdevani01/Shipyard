package deploy_test

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/ayushdevani01/shipyard/src/service/deploy"
)

func TestModeSwitch_DefaultUnset(t *testing.T) {
	t.Setenv("SHIPYARD_DEPLOY_MODE", "")

	mode, err := deploy.ParseMode("")
	if err != nil {
		t.Fatalf("ParseMode(\"\"): %v", err)
	}
	if mode != deploy.ModeFake {
		t.Fatalf("ParseMode(\"\") = %q, want %q", mode, deploy.ModeFake)
	}

	builder, runner, router, gotMode, err := deploy.ComponentsFromEnv()
	if err != nil {
		t.Fatalf("ComponentsFromEnv: %v", err)
	}
	if gotMode != deploy.ModeFake {
		t.Fatalf("mode = %q, want %q", gotMode, deploy.ModeFake)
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

func TestModeSwitch_DockerConstructors(t *testing.T) {
	t.Setenv("SHIPYARD_DEPLOY_MODE", "docker")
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
	// Constructor only — do not call Build/Run (no Docker daemon required).
}

func TestModeSwitch_DockerCaseInsensitive(t *testing.T) {
	t.Setenv("SHIPYARD_DEPLOY_MODE", "Docker")

	mode, err := deploy.ParseMode("Docker")
	if err != nil {
		t.Fatalf("ParseMode(\"Docker\"): %v", err)
	}
	if mode != deploy.ModeDocker {
		t.Fatalf("ParseMode(\"Docker\") = %q, want %q", mode, deploy.ModeDocker)
	}

	_, _, _, gotMode, err := deploy.ComponentsFromEnv()
	if err != nil {
		t.Fatalf("ComponentsFromEnv: %v", err)
	}
	if gotMode != deploy.ModeDocker {
		t.Fatalf("mode = %q, want %q", gotMode, deploy.ModeDocker)
	}
}

func TestModeSwitch_Invalid(t *testing.T) {
	t.Setenv("SHIPYARD_DEPLOY_MODE", "kubernetes")

	_, err := deploy.ParseMode("kubernetes")
	if err == nil {
		t.Fatal("ParseMode(\"kubernetes\") error = nil, want error")
	}

	_, _, _, _, err = deploy.ComponentsFromEnv()
	if err == nil {
		t.Fatal("ComponentsFromEnv error = nil, want error")
	}
}

func TestModeSwitch_DockerRespectsCaddyEnv(t *testing.T) {
	var (
		methods  []string
		paths    []string
		postBody []byte
	)
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		body, _ := io.ReadAll(r.Body)
		methods = append(methods, r.Method)
		paths = append(paths, r.URL.Path)
		if r.Method == http.MethodPost {
			postBody = append([]byte(nil), body...)
		}
		if r.Method == http.MethodDelete {
			w.WriteHeader(http.StatusNotFound)
			return
		}
		w.WriteHeader(http.StatusOK)
	}))
	t.Cleanup(srv.Close)

	t.Setenv("SHIPYARD_DEPLOY_MODE", "docker")
	t.Setenv("SHIPYARD_CADDY_ADMIN_URL", srv.URL)
	t.Setenv("SHIPYARD_BASE_DOMAIN", "apps.example.test")
	t.Setenv("SHIPYARD_CADDY_UPSTREAM_HOST", "host.docker.internal")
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

	// Exercise the router returned by ComponentsFromEnv (admin URL, base domain, upstream host).
	if err := router.SetRoute(context.Background(), "proj-1", 4100); err != nil {
		t.Fatalf("SetRoute: %v", err)
	}
	if len(methods) != 2 || methods[0] != http.MethodDelete || methods[1] != http.MethodPost {
		t.Fatalf("methods = %v, want [DELETE POST]", methods)
	}
	if paths[0] != "/id/route-proj-1" {
		t.Fatalf("delete path = %q, want /id/route-proj-1", paths[0])
	}
	if paths[1] != "/config/apps/http/servers/srv0/routes" {
		t.Fatalf("post path = %q, want /config/apps/http/servers/srv0/routes", paths[1])
	}

	var route map[string]any
	if err := json.Unmarshal(postBody, &route); err != nil {
		t.Fatalf("Unmarshal body: %v", err)
	}
	if route["@id"] != "route-proj-1" {
		t.Fatalf("@id = %v, want route-proj-1", route["@id"])
	}
	match, ok := route["match"].([]any)
	if !ok || len(match) == 0 {
		t.Fatalf("match = %v, want host matcher", route["match"])
	}
	hostMatcher, ok := match[0].(map[string]any)
	if !ok {
		t.Fatalf("match[0] type = %T", match[0])
	}
	hosts, ok := hostMatcher["host"].([]any)
	if !ok || len(hosts) != 1 || hosts[0] != "proj-1.apps.example.test" {
		t.Fatalf("host = %v, want [proj-1.apps.example.test]", hostMatcher["host"])
	}
	handle, ok := route["handle"].([]any)
	if !ok || len(handle) == 0 {
		t.Fatalf("handle = %v", route["handle"])
	}
	proxy, ok := handle[0].(map[string]any)
	if !ok {
		t.Fatalf("handle[0] type = %T", handle[0])
	}
	upstreams, ok := proxy["upstreams"].([]any)
	if !ok || len(upstreams) == 0 {
		t.Fatalf("upstreams = %v", proxy["upstreams"])
	}
	up, ok := upstreams[0].(map[string]any)
	if !ok || up["dial"] != "host.docker.internal:4100" {
		t.Fatalf("dial = %v, want host.docker.internal:4100", up["dial"])
	}
}
