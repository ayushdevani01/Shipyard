package opencode

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestSubagentReadIsDescendantScopedAndReadOnly(t *testing.T) {
	reads := 0
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != "GET" {
			t.Fatalf("read-only child route performed %s", r.Method)
		}
		switch r.URL.Path {
		case "/api/session/ses_child":
			fmt.Fprint(w, `{"data":{"parentID":"ses_root"}}`)
		case "/api/session/ses_other":
			fmt.Fprint(w, `{"data":{"parentID":"ses_foreign"}}`)
		case "/api/session/ses_foreign":
			fmt.Fprint(w, `{"data":{}}`)
		case "/api/session/ses_nested":
			fmt.Fprint(w, `{"data":{"parentID":"ses_child"}}`)
		case "/api/session/ses_child/message", "/api/session/ses_nested/message":
			reads++
			fmt.Fprint(w, `{"data":[{"id":"u1","type":"user","text":"child task","time":{"created":1}},{"id":"a1","type":"assistant","content":[{"type":"reasoning","text":"checking"},{"type":"text","text":"done"}],"time":{"created":2}}]}`)
		case "/api/session/active":
			fmt.Fprint(w, `{"data":{"ses_child":{"type":"running"}}}`)
		default:
			fmt.Fprint(w, `{"data":[]}`)
		}
	}))
	defer srv.Close()
	s := &activeServer{base: srv.URL, client: srv.Client(), session: "ses_root", env: map[string]string{apiVersionEnv: "2"}}
	for _, id := range []string{"ses_child", "ses_nested"} {
		raw, err := s.readSubagent(context.Background(), json.RawMessage(`{"sessionID":"`+id+`"}`))
		if err != nil || !strings.Contains(string(raw), `"includeUsers":true`) || !strings.Contains(string(raw), "child task") || !strings.Contains(string(raw), "checking") {
			t.Fatalf("child transcript missing: %s %v", raw, err)
		}
	}
	for _, id := range []string{"ses_other", "ses_root", "../ses_child", "https://example.com"} {
		if _, err := s.readSubagent(context.Background(), json.RawMessage(`{"sessionID":"`+id+`"}`)); err == nil {
			t.Fatalf("unscoped child accepted: %s", id)
		}
	}
	if reads != 2 {
		t.Fatalf("unauthorized transcript reads: %d", reads)
	}
}

func TestChatCheckpointsAreSeparateAndLegacyIsPreserved(t *testing.T) {
	dir := t.TempDir()
	legacy, _ := chatCheckpoint(dir, nil)
	canonical, _ := chatCheckpoint(dir, map[string]string{ChatEnv: "project-test"})
	first, _ := chatCheckpoint(dir, map[string]string{ChatEnv: "chat-1"})
	second, _ := chatCheckpoint(dir, map[string]string{ChatEnv: "chat-2"})
	if legacy != canonical || first == second || first == legacy {
		t.Fatal("native chat identities overlap")
	}
	for _, id := range []string{"../escape", "project-../../escape", "C:/escape"} {
		if _, err := chatCheckpoint(dir, map[string]string{ChatEnv: id}); err == nil {
			t.Fatalf("accepted path %s", id)
		}
	}
}

func TestPrivateRuntimeEnablesTodosWithoutDroppingConfig(t *testing.T) {
	input := map[string]string{"OPENCODE_CONFIG_CONTENT": `{"experimental":{"subagent_depth":2},"theme":"dark","permissions":[{"action":"shell","resource":"git push *","effect":"ask"}]}`}
	result := privateEnv(input)
	var config map[string]any
	if err := json.Unmarshal([]byte(result["OPENCODE_CONFIG_CONTENT"]), &config); err != nil {
		t.Fatal(err)
	}
	if object(config["experimental"])["todo"] != true || object(config["experimental"])["subagent_depth"] != float64(2) || config["theme"] != "dark" {
		t.Fatal("todo config lost existing options")
	}
	if strings.Contains(input["OPENCODE_CONFIG_CONTENT"], `"todo"`) {
		t.Fatal("input config mutated")
	}
	permissions := config["permissions"].([]any)
	if len(permissions) != 4 || object(permissions[0])["action"] != "shell" {
		t.Fatal("environment read policy dropped existing permissions")
	}
	for i, pattern := range []string{"*.env", "*.env.*", "*.env.example"} {
		rule := object(permissions[i+1])
		effect := "deny"
		if i == 2 {
			effect = "allow"
		}
		if rule["action"] != "read" || rule["resource"] != pattern || rule["effect"] != effect {
			t.Fatalf("unexpected environment read rule: %v", rule)
		}
	}
}
