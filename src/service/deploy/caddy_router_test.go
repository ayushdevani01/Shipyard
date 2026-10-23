package deploy_test

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"

	"github.com/ayushdevani01/shipyard/src/service/deploy"
)

func TestCaddyRouterSetRoute(t *testing.T) {
	t.Parallel()

	var (
		mu       sync.Mutex
		methods  []string
		paths    []string
		postBody []byte
	)

	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		body, _ := io.ReadAll(r.Body)
		mu.Lock()
		methods = append(methods, r.Method)
		paths = append(paths, r.URL.Path)
		if r.Method == http.MethodPost {
			postBody = append([]byte(nil), body...)
		}
		mu.Unlock()

		switch {
		case r.Method == http.MethodDelete:
			// First upsert: id does not exist yet.
			w.WriteHeader(http.StatusNotFound)
		case r.Method == http.MethodPost:
			w.WriteHeader(http.StatusOK)
		default:
			t.Errorf("unexpected method %s %s", r.Method, r.URL.Path)
			w.WriteHeader(http.StatusMethodNotAllowed)
		}
	}))
	t.Cleanup(srv.Close)

	router := deploy.NewCaddyRouter(srv.URL, "shipyard.local")
	if err := router.SetRoute(context.Background(), "my-app", 3456); err != nil {
		t.Fatalf("SetRoute: %v", err)
	}

	mu.Lock()
	defer mu.Unlock()

	if len(methods) != 2 || methods[0] != http.MethodDelete || methods[1] != http.MethodPost {
		t.Fatalf("methods = %v, want [DELETE POST]", methods)
	}
	if paths[0] != "/id/route-my-app" {
		t.Fatalf("delete path = %q, want /id/route-my-app", paths[0])
	}
	if paths[1] != "/config/apps/http/servers/srv0/routes" {
		t.Fatalf("post path = %q, want /config/apps/http/servers/srv0/routes", paths[1])
	}
	for _, p := range paths {
		if strings.Contains(p, "/load") {
			t.Fatalf("must not use /load, got path %q", p)
		}
	}

	var route map[string]any
	if err := json.Unmarshal(postBody, &route); err != nil {
		t.Fatalf("Unmarshal body: %v", err)
	}
	if route["@id"] != "route-my-app" {
		t.Fatalf("@id = %v, want route-my-app", route["@id"])
	}
	if route["terminal"] != true {
		t.Fatalf("terminal = %v, want true", route["terminal"])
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
	if !ok || len(hosts) != 1 || hosts[0] != "my-app.shipyard.local" {
		t.Fatalf("host = %v, want [my-app.shipyard.local]", hostMatcher["host"])
	}

	handle, ok := route["handle"].([]any)
	if !ok || len(handle) == 0 {
		t.Fatalf("handle = %v", route["handle"])
	}
	proxy, ok := handle[0].(map[string]any)
	if !ok || proxy["handler"] != "reverse_proxy" {
		t.Fatalf("handler = %v, want reverse_proxy", proxy["handler"])
	}
	upstreams, ok := proxy["upstreams"].([]any)
	if !ok || len(upstreams) == 0 {
		t.Fatalf("upstreams = %v", proxy["upstreams"])
	}
	up, ok := upstreams[0].(map[string]any)
	if !ok || up["dial"] != "127.0.0.1:3456" {
		t.Fatalf("dial = %v, want 127.0.0.1:3456", up["dial"])
	}
}

func TestCaddyRouterSetRouteUpsertReplacesExisting(t *testing.T) {
	t.Parallel()

	var (
		mu      sync.Mutex
		methods []string
		paths   []string
	)

	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		mu.Lock()
		methods = append(methods, r.Method)
		paths = append(paths, r.URL.Path)
		mu.Unlock()

		switch r.Method {
		case http.MethodDelete:
			w.WriteHeader(http.StatusOK) // existing @id removed
		case http.MethodPost:
			w.WriteHeader(http.StatusOK)
		default:
			t.Errorf("unexpected method %s", r.Method)
			w.WriteHeader(http.StatusMethodNotAllowed)
		}
	}))
	t.Cleanup(srv.Close)

	router := deploy.NewCaddyRouter(srv.URL, "shipyard.local")
	if err := router.SetRoute(context.Background(), "my-app", 4000); err != nil {
		t.Fatalf("SetRoute: %v", err)
	}

	mu.Lock()
	defer mu.Unlock()
	if len(methods) != 2 || methods[0] != http.MethodDelete || methods[1] != http.MethodPost {
		t.Fatalf("methods = %v, want [DELETE POST]", methods)
	}
	if paths[0] != "/id/route-my-app" {
		t.Fatalf("delete path = %q, want /id/route-my-app", paths[0])
	}
	if paths[1] != "/config/apps/http/servers/srv0/routes" {
		t.Fatalf("post path = %q, want /config/.../routes", paths[1])
	}
}

func TestCaddyRouterUpstreamHost(t *testing.T) {
	t.Parallel()

	var dial string

	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method == http.MethodDelete {
			w.WriteHeader(http.StatusNotFound)
			return
		}
		body, _ := io.ReadAll(r.Body)
		var route map[string]any
		if err := json.Unmarshal(body, &route); err != nil {
			t.Errorf("Unmarshal body: %v", err)
			http.Error(w, "bad json", http.StatusBadRequest)
			return
		}
		handle, _ := route["handle"].([]any)
		proxy, _ := handle[0].(map[string]any)
		upstreams, _ := proxy["upstreams"].([]any)
		up, _ := upstreams[0].(map[string]any)
		dial, _ = up["dial"].(string)
		w.WriteHeader(http.StatusOK)
	}))
	t.Cleanup(srv.Close)

	router := deploy.NewCaddyRouter(srv.URL, "shipyard.local").WithUpstreamHost("host.docker.internal")
	if err := router.SetRoute(context.Background(), "my-app", 3456); err != nil {
		t.Fatalf("SetRoute: %v", err)
	}
	if dial != "host.docker.internal:3456" {
		t.Fatalf("dial = %q, want host.docker.internal:3456", dial)
	}
}

func TestCaddyRouterCustomServerName(t *testing.T) {
	t.Parallel()

	var postPath string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method == http.MethodDelete {
			w.WriteHeader(http.StatusNotFound)
			return
		}
		postPath = r.URL.Path
		w.WriteHeader(http.StatusOK)
	}))
	t.Cleanup(srv.Close)

	router := deploy.NewCaddyRouter(srv.URL, "shipyard.local").WithServerName("edge")
	if err := router.SetRoute(context.Background(), "app", 90); err != nil {
		t.Fatalf("SetRoute: %v", err)
	}
	if postPath != "/config/apps/http/servers/edge/routes" {
		t.Fatalf("post path = %q, want /config/apps/http/servers/edge/routes", postPath)
	}
}

func TestCaddyRouterDeleteRoute(t *testing.T) {
	t.Parallel()

	var (
		method string
		path   string
	)

	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		method = r.Method
		path = r.URL.Path
		w.WriteHeader(http.StatusOK)
	}))
	t.Cleanup(srv.Close)

	router := deploy.NewCaddyRouter(srv.URL, "shipyard.local")
	if err := router.DeleteRoute(context.Background(), "gone-app"); err != nil {
		t.Fatalf("DeleteRoute: %v", err)
	}

	if method != http.MethodDelete {
		t.Fatalf("method = %q, want DELETE", method)
	}
	if path != "/id/route-gone-app" {
		t.Fatalf("path = %q, want /id/route-gone-app", path)
	}
}

func TestCaddyRouterDeleteRouteNotFound(t *testing.T) {
	t.Parallel()

	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusNotFound)
	}))
	t.Cleanup(srv.Close)

	router := deploy.NewCaddyRouter(srv.URL, "shipyard.local")
	if err := router.DeleteRoute(context.Background(), "missing"); err != nil {
		t.Fatalf("DeleteRoute 404: %v, want nil", err)
	}
}

func TestCaddyRouterSetRouteHTTPError(t *testing.T) {
	t.Parallel()

	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method == http.MethodDelete {
			w.WriteHeader(http.StatusNotFound)
			return
		}
		http.Error(w, "bad gateway", http.StatusBadGateway)
	}))
	t.Cleanup(srv.Close)

	router := deploy.NewCaddyRouter(srv.URL, "shipyard.local")
	err := router.SetRoute(context.Background(), "fail", 8080)
	if err == nil {
		t.Fatal("expected error")
	}
	if !strings.Contains(err.Error(), "502") {
		t.Fatalf("error = %v, want status 502 mentioned", err)
	}
}

func TestCaddyRouterSetRouteDeleteError(t *testing.T) {
	t.Parallel()

	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		http.Error(w, "unavailable", http.StatusServiceUnavailable)
	}))
	t.Cleanup(srv.Close)

	router := deploy.NewCaddyRouter(srv.URL, "shipyard.local")
	err := router.SetRoute(context.Background(), "fail", 8080)
	if err == nil {
		t.Fatal("expected error")
	}
	if !strings.Contains(err.Error(), "503") {
		t.Fatalf("error = %v, want status 503 mentioned", err)
	}
}
