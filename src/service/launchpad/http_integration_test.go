package launchpad

import (
	"bufio"
	"bytes"
	"context"
	"encoding/hex"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"
)

func TestRealLaunchPadHTTPBrokerAndExactCommit(t *testing.T) {
	script := os.Getenv("SHIPYARD_TEST_LAUNCHPAD_NODE_FIXTURE")
	if script == "" {
		t.Skip("set SHIPYARD_TEST_LAUNCHPAD_NODE_FIXTURE for the two-service HTTP test")
	}
	var service *Service
	// Exercise the public /api path with the same strip performed by Next.js.
	mux := http.NewServeMux()
	mux.HandleFunc("POST /v1/internal/launchpad/checkout", func(w http.ResponseWriter, r *http.Request) {
		if service == nil {
			http.Error(w, "not ready", 503)
			return
		}
		service.Checkout(w, r)
	})
	callback := httptest.NewServer(http.StripPrefix("/api", mux))
	defer callback.Close()
	ctx, cancel := context.WithTimeout(t.Context(), 30*time.Second)
	defer cancel()
	command := exec.CommandContext(ctx, "node", script)
	command.Env = append(os.Environ(), "SHIPYARD_TEST_CHECKOUT_URL="+callback.URL+"/api/v1/internal/launchpad/checkout")
	stdout, err := command.StdoutPipe()
	if err != nil {
		t.Fatal(err)
	}
	var stderr bytes.Buffer
	command.Stderr = &stderr
	if err := command.Start(); err != nil {
		t.Fatal(err)
	}
	defer func() { _ = command.Process.Kill(); _ = command.Wait() }()
	scanner := bufio.NewScanner(stdout)
	if !scanner.Scan() {
		t.Fatal("LaunchPad fixture did not start", stderr.String())
	}
	var ready struct {
		Port int `json:"port"`
	}
	if json.Unmarshal(scanner.Bytes(), &ready) != nil || ready.Port == 0 {
		t.Fatal("invalid fixture startup")
	}
	h := newHarness(t)
	service = h.s
	service.origin = "http://127.0.0.1:" + strconv.Itoa(ready.Port)
	op, err := service.Start(t.Context(), "owner", "shipyard", h.project, uuid.NewString(), 42, "")
	if err != nil {
		t.Fatal(err)
	}
	service.run(t.Context(), h.store.claim(t))
	op, _ = h.store.Get(t.Context(), op.ID)
	if !op.RefConfirmed || op.DeploymentID == "" || op.Phase != "handed_off" {
		t.Fatal(op)
	}
	// The real Node worker broker signs a callback to the Go service and redeems
	// one-use authorization before a mocked build result is persisted in Mongo.
	response, err := http.Post(service.origin+"/fixture/build/"+op.DeploymentID, "application/json", strings.NewReader(`{}`))
	if err != nil {
		t.Fatal(err)
	}
	defer response.Body.Close()
	if response.StatusCode != 200 {
		t.Fatal("cross-service checkout failed", response.StatusCode)
	}
	service.run(t.Context(), h.store.claim(t))
	op, _ = h.store.Get(t.Context(), op.ID)
	if op.Phase != "ready" || op.Active || op.LiveID != op.DeploymentID {
		t.Fatal(op)
	}
	// Go and Node agree on the fixed 32-byte key representation.
	if hex.EncodeToString(service.key) != strings.Repeat("01", 32) {
		t.Fatal("integration key changed representation")
	}
}
