package httpapi

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	shipyardv1 "github.com/ayushdevani01/shipyard/gen/shipyard/v1"
	"github.com/ayushdevani01/shipyard/src/service/orch"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
)

type agentControlDaemon struct {
	orch.FakeDaemonConn
	calls   int
	request *shipyardv1.AgentControlRequest
	err     error
}

func (d *agentControlDaemon) AgentControl(_ context.Context, req *shipyardv1.AgentControlRequest) (*shipyardv1.AgentControlReply, error) {
	d.calls++
	d.request = req
	return &shipyardv1.AgentControlReply{PayloadJson: `{"available":true,"models":[]}`}, d.err
}

func TestAgentRoutesOptionsAndActions(t *testing.T) {
	server, orchestrator := testServerWithOrch(t, "")
	project, err := orchestrator.CreateProject(context.Background(), "dev-user", "dev", orch.CreateProjectInput{Name: "Agent", Template: "nextjs-postgres"})
	if err != nil {
		t.Fatal(err)
	}
	daemon := &agentControlDaemon{}
	orchestrator.SetDaemonConn(project.ID, daemon)
	for _, test := range []struct{ method, route, body, action string }{
		{"GET", "options", "", "options"},
		{"POST", "action", `{"action":"permission.reply","payload":{"requestID":"permission-1","reply":"once"}}`, "permission.reply"},
		{"POST", "action", `{"action":"question.reply","payload":{"requestID":"question-1","answers":[["yes"]]}}`, "question.reply"},
		{"POST", "action", `{"action":"question.reject","payload":{"requestID":"question-1"}}`, "question.reject"},
	} {
		request := httptest.NewRequest(test.method, "/v1/projects/"+project.ID+"/agent/"+test.route, strings.NewReader(test.body))
		request.Header.Set("Authorization", "Bearer dev")
		response := httptest.NewRecorder()
		server.ServeHTTP(response, request)
		if response.Code != http.StatusOK || !json.Valid(response.Body.Bytes()) {
			t.Fatalf("%s status %d: %s", test.action, response.Code, response.Body.String())
		}
		if daemon.request.GetAction() != test.action || daemon.request.GetWorkDir() != orchestrator.ProjectWorkspace(project.ID) {
			t.Fatalf("invalid daemon request: %v", daemon.request)
		}
	}
}

func TestAgentRoutesRejectUnsafeInputAndOtherOwner(t *testing.T) {
	server, orchestrator := testServerWithOrch(t, "")
	project, err := orchestrator.CreateProject(context.Background(), "other-owner", "dev", orch.CreateProjectInput{Name: "Private", Template: "nextjs-postgres"})
	if err != nil {
		t.Fatal(err)
	}
	daemon := &agentControlDaemon{}
	orchestrator.SetDaemonConn(project.ID, daemon)
	for _, test := range []struct {
		body     string
		expected int
	}{
		{`{"action":"shell.exec","payload":{"command":"whoami"}}`, http.StatusBadRequest},
		{`{"action":"options","payload":{}}`, http.StatusBadRequest},
		{`{"action":"permission.reply","payload":null}`, http.StatusBadRequest},
		{`{"action":"permission.reply","payload":{}} {}`, http.StatusBadRequest},
		{`{"action":"permission.reply","payload":{},"workDir":"outside"}`, http.StatusBadRequest},
		{`{"action":"permission.reply","payload":{"text":"` + strings.Repeat("a", 65<<10) + `"}}`, http.StatusRequestEntityTooLarge},
		{`{"action":"permission.reply","payload":{}}`, http.StatusNotFound},
	} {
		request := httptest.NewRequest("POST", "/v1/projects/"+project.ID+"/agent/action", strings.NewReader(test.body))
		request.Header.Set("Authorization", "Bearer dev")
		response := httptest.NewRecorder()
		server.ServeHTTP(response, request)
		if response.Code != test.expected {
			t.Fatalf("status %d want %d: %s", response.Code, test.expected, response.Body.String())
		}
	}
	request := httptest.NewRequest("GET", "/v1/projects/"+project.ID+"/agent/options", nil)
	request.Header.Set("Authorization", "Bearer dev")
	response := httptest.NewRecorder()
	server.ServeHTTP(response, request)
	if response.Code != http.StatusNotFound || daemon.calls != 0 {
		t.Fatalf("unauthorized daemon access: status=%d calls=%d", response.Code, daemon.calls)
	}

	unauthenticated := NewServer(Config{Orchestrator: orchestrator})
	response = httptest.NewRecorder()
	unauthenticated.ServeHTTP(response, httptest.NewRequest("GET", "/v1/projects/"+project.ID+"/agent/options", nil))
	if response.Code != http.StatusUnauthorized {
		t.Fatalf("missing auth accepted: %d", response.Code)
	}
}

func TestAgentRouteErrorStatuses(t *testing.T) {
	server, orchestrator := testServerWithOrch(t, "")
	project, err := orchestrator.CreateProject(context.Background(), "dev-user", "dev", orch.CreateProjectInput{Name: "Errors", Template: "nextjs-postgres"})
	if err != nil {
		t.Fatal(err)
	}
	daemon := &agentControlDaemon{}
	orchestrator.SetDaemonConn(project.ID, daemon)
	for _, test := range []struct {
		code     codes.Code
		expected int
	}{{codes.InvalidArgument, 400}, {codes.NotFound, 404}, {codes.PermissionDenied, 403}, {codes.FailedPrecondition, 409}, {codes.Unavailable, 503}, {codes.DeadlineExceeded, 504}} {
		daemon.err = status.Error(test.code, "sensitive internal details")
		request := httptest.NewRequest("GET", "/v1/projects/"+project.ID+"/agent/options", nil)
		request.Header.Set("Authorization", "Bearer dev")
		response := httptest.NewRecorder()
		server.ServeHTTP(response, request)
		if response.Code != test.expected || strings.Contains(response.Body.String(), "sensitive") {
			t.Fatalf("code %s -> %d %s", test.code, response.Code, response.Body.String())
		}
	}
}

func TestProjectChatsAndAgentControlsAreScoped(t *testing.T) {
	server, orchestrator := testServerWithOrch(t, "")
	ctx := context.Background()
	project, err := orchestrator.CreateProject(ctx, "dev-user", "dev", orch.CreateProjectInput{Name: "Chats", Template: "nextjs-postgres"})
	if err != nil {
		t.Fatal(err)
	}
	other, err := orchestrator.CreateProject(ctx, "dev-user", "dev", orch.CreateProjectInput{Name: "Other", Template: "nextjs-postgres"})
	if err != nil {
		t.Fatal(err)
	}
	first, err := orchestrator.EnsureProjectSession(ctx, "dev-user", "dev", project.ID)
	if err != nil {
		t.Fatal(err)
	}
	second, err := orchestrator.CreateSession(ctx, "dev-user", "dev", project.ID)
	if err != nil {
		t.Fatal(err)
	}
	foreign, err := orchestrator.CreateSession(ctx, "dev-user", "dev", other.ID)
	if err != nil {
		t.Fatal(err)
	}
	daemon := &agentControlDaemon{}
	orchestrator.SetDaemonConn(project.ID, daemon)
	request := httptest.NewRequest("GET", "/v1/projects/"+project.ID+"/sessions", nil)
	request.Header.Set("Authorization", "Bearer dev")
	response := httptest.NewRecorder()
	server.ServeHTTP(response, request)
	if response.Code != 200 || !strings.Contains(response.Body.String(), first.ID) || !strings.Contains(response.Body.String(), second.ID) || strings.Contains(response.Body.String(), foreign.ID) {
		t.Fatalf("bad chat listing: %d %s", response.Code, response.Body.String())
	}
	for _, chat := range []string{second.ID, foreign.ID, "missing-chat"} {
		body := `{"action":"subagent.read","payload":{"chatID":"` + chat + `","sessionID":"ses_child"}}`
		request = httptest.NewRequest("POST", "/v1/projects/"+project.ID+"/agent/action", strings.NewReader(body))
		request.Header.Set("Authorization", "Bearer dev")
		response = httptest.NewRecorder()
		server.ServeHTTP(response, request)
		if chat == second.ID {
			if response.Code != 200 || daemon.request.GetChatId() != chat {
				t.Fatalf("selected chat not forwarded: %d", response.Code)
			}
		} else if response.Code == 200 {
			t.Fatal("foreign chat accepted")
		}
	}
	if daemon.calls != 1 {
		t.Fatalf("unscoped daemon calls: %d", daemon.calls)
	}
}
