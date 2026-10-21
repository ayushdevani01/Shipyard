package daemonrpc_test

import (
	"context"
	"fmt"
	"io"
	"net/http"
	"net/http/cookiejar"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
	"time"

	shipyardv1 "github.com/ayushdevani01/shipyard/gen/shipyard/v1"
	daemonrpc "github.com/ayushdevani01/shipyard/src/handler/grpc"
	"github.com/ayushdevani01/shipyard/src/service/preview"
	"github.com/gorilla/websocket"
)

func TestWorkspaceRejectsOutsideRoot(t *testing.T) {
	server := daemonrpc.NewServer(daemonrpc.Config{WorkDir: t.TempDir(), LocalWorkspaces: true})
	_, err := server.Workspace(context.Background(), &shipyardv1.WorkspaceRequest{ProjectId: "p1", WorkDir: t.TempDir(), BasePath: "/p/p1"})
	if err == nil {
		t.Fatal("outside workspace accepted")
	}
}

func TestNextPreviewIntegration(t *testing.T) {
	if os.Getenv("SHIPYARD_TEST_NEXT_PREVIEW") != "1" {
		t.Skip("set SHIPYARD_TEST_NEXT_PREVIEW=1; install template dependencies first")
	}
	dir, err := filepath.Abs("../../../templates/nextjs-postgres")
	if err != nil {
		t.Fatal(err)
	}
	server := daemonrpc.NewServer(daemonrpc.Config{WorkDir: dir, LocalWorkspaces: true})
	defer server.KillAgents()
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Minute)
	defer cancel()
	reply, err := server.Workspace(ctx, &shipyardv1.WorkspaceRequest{ProjectId: "nextsmoke", BasePath: "/p/nextsmoke"})
	if err != nil {
		t.Fatal(err)
	}
	target, _ := url.Parse(fmt.Sprintf("http://127.0.0.1:%d", reply.Port))
	gateway, _ := preview.New("http://preview.example", func(context.Context, string, string, string) (preview.Target, error) {
		return preview.Target{URL: target}, nil
	})
	proxy := httptest.NewServer(gateway)
	defer proxy.Close()
	gateway.BaseURL = proxy.URL
	exchange := httptest.NewRecorder()
	gateway.ServeHTTP(exchange, httptest.NewRequest("GET", gateway.Issue("test", "test", "nextsmoke"), nil))
	req, _ := http.NewRequest("GET", proxy.URL+"/p/nextsmoke/?parentOrigin=http://127.0.0.1:3100", nil)
	req.AddCookie(exchange.Result().Cookies()[0])
	jar, _ := cookiejar.New(nil)
	proxyURL, _ := url.Parse(proxy.URL)
	jar.SetCookies(proxyURL, exchange.Result().Cookies())
	client := &http.Client{Jar: jar, Timeout: 30 * time.Second}
	response, err := client.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer response.Body.Close()
	body, _ := io.ReadAll(response.Body)
	if response.StatusCode != 200 || !strings.Contains(string(body), "data-locatorjs") || !strings.Contains(string(body), "/p/nextsmoke/_next/") {
		t.Fatalf("preview status=%d missing locator or basePath assets: %.500s", response.StatusCode, body)
	}
	asset := regexp.MustCompile(`src="(/p/nextsmoke/_next/[^"?]+\.js)[^"]*"`).FindSubmatch(body)
	if len(asset) != 2 {
		t.Fatal("preview did not reference a JS asset")
	}
	assetResponse, err := client.Get(proxy.URL + string(asset[1]))
	if err != nil {
		t.Fatal(err)
	}
	_ = assetResponse.Body.Close()
	if assetResponse.StatusCode != 200 {
		t.Fatalf("JS asset returned %d", assetResponse.StatusCode)
	}
	apiResponse, err := client.Get(proxy.URL + "/p/nextsmoke/api/health")
	if err != nil {
		t.Fatal(err)
	}
	apiBody, _ := io.ReadAll(apiResponse.Body)
	_ = apiResponse.Body.Close()
	if apiResponse.StatusCode != 200 || !strings.Contains(string(apiBody), `"status":"ok"`) {
		t.Fatalf("Next API route failed: %d %s", apiResponse.StatusCode, apiBody)
	}
	headers := http.Header{"Origin": []string{proxy.URL}}
	dialer := websocket.Dialer{Jar: jar, HandshakeTimeout: 5 * time.Second}
	socket, _, err := dialer.Dial("ws"+strings.TrimPrefix(proxy.URL, "http")+"/p/nextsmoke/_next/webpack-hmr?id=shipyard-smoke", headers)
	if err != nil {
		t.Fatalf("real Next HMR websocket: %v", err)
	}
	_ = socket.SetReadDeadline(time.Now().Add(5 * time.Second))
	_, _, err = socket.ReadMessage()
	_ = socket.Close()
	if err != nil {
		t.Fatalf("real HMR message: %v", err)
	}
	again, err := server.Workspace(ctx, &shipyardv1.WorkspaceRequest{ProjectId: "nextsmoke", BasePath: "/p/nextsmoke"})
	if err != nil || again.Port != reply.Port {
		t.Fatal("preview restarted between requests")
	}
}
