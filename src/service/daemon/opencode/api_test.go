package opencode

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestV2PromptControlsAndAttachments(t *testing.T) {
	var calls []string
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		calls = append(calls, r.URL.Path)
		if r.Method != "POST" {
			t.Errorf("unexpected method %s", r.Method)
		}
		var body map[string]any
		if strings.HasSuffix(r.URL.Path, "/wait") {
			w.WriteHeader(204)
			return
		}
		json.NewDecoder(r.Body).Decode(&body)
		switch {
		case strings.HasSuffix(r.URL.Path, "/model"):
			ref := object(body["model"])
			if ref["providerID"] != "example" || ref["id"] != "model" || ref["variant"] != "deep" {
				t.Errorf("model controls lost %#v", body)
			}
		case strings.HasSuffix(r.URL.Path, "/agent"):
			if body["agent"] != "build" {
				t.Errorf("agent lost %#v", body)
			}
		case strings.HasSuffix(r.URL.Path, "/command"):
			if body["name"] != "review" || body["text"] != "review this" || object(array(body["files"])[0])["uri"] != "data:text/plain;base64,aGVsbG8=" {
				t.Errorf("command/files lost %#v", body)
			}
		default:
			t.Errorf("unexpected path %s", r.URL.Path)
		}
		fmt.Fprint(w, `{"data":{}}`)
	}))
	defer server.Close()
	env := map[string]string{apiVersionEnv: "2", VariantEnv: "deep", AgentEnv: "build", CommandEnv: "review", AttachmentsEnv: `[{"name":"note.txt","mime":"text/plain","content":"data:text/plain;base64,aGVsbG8="}]`}
	if err := sendMessageV2(context.Background(), server.URL, server.Client(), env, "s1", "example/model", "review this"); err != nil {
		t.Fatal(err)
	}
	if len(calls) != 4 || calls[3] != "/api/experimental/session/s1/wait" {
		t.Fatalf("wrong lifecycle %#v", calls)
	}
}

func TestAttachmentPathsRejectPrivateAndEscapingFiles(t *testing.T) {
	dir := t.TempDir()
	for _, name := range []string{"normal.ts", ".env.local", "secret.pem"} {
		if err := os.WriteFile(filepath.Join(dir, name), []byte("test"), 0600); err != nil {
			t.Fatal(err)
		}
	}
	for _, name := range []string{"../outside", ".env.local", "secret.pem", "C:/outside", "\\server\\share"} {
		raw, _ := json.Marshal([]Attachment{{Path: name, Mime: "text/plain", Name: name}})
		if _, err := promptAttachments(dir, map[string]string{AttachmentsEnv: string(raw)}); err == nil {
			t.Errorf("accepted unsafe attachment %s", name)
		}
	}
	files, err := promptAttachments(dir, map[string]string{AttachmentsEnv: `[{"path":"normal.ts","mime":"text/plain","name":"normal.ts"}]`})
	if err != nil || len(files) != 1 || files[0].Path != "" || files[0].Content != "data:text/plain;base64,dGVzdA==" {
		t.Fatalf("valid context not resolved %#v %v", files, err)
	}
}

func TestOptionsSanitizeProviderSecrets(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/api/model":
			fmt.Fprint(w, `{"data":[{"id":"sample","providerID":"example","name":"Sample","enabled":true,"variants":[{"id":"deep","headers":{"authorization":"secret-header"}}],"limit":{"context":1234},"settings":{"apiKey":"secret-provider-key"}}]}`)
		case "/api/agent":
			fmt.Fprint(w, `{"data":[{"id":"build","name":"Build","mode":"primary","hidden":false,"system":"private system prompt"}]}`)
		case "/api/command":
			fmt.Fprint(w, `{"data":[{"name":"review","template":"private command body"}]}`)
		default:
			t.Errorf("unexpected %s", r.URL.Path)
		}
	}))
	defer server.Close()
	raw, err := (&activeServer{base: server.URL, client: server.Client(), env: map[string]string{apiVersionEnv: "2"}}).options(context.Background(), t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	for _, secret := range []string{"secret-header", "secret-provider-key", "private system prompt", "private command body", "settings", "headers"} {
		if strings.Contains(string(raw), secret) {
			t.Fatalf("options leaked %s: %s", secret, raw)
		}
	}
	var options Options
	json.Unmarshal(raw, &options)
	if len(options.Models) != 1 || options.Models[0].ID != "example/sample" || options.Models[0].Variants[0] != "deep" || options.Models[0].Context != 1234 {
		t.Fatalf("options unusable %s", raw)
	}
}

func TestPermissionReplyCannotTargetDifferentSession(t *testing.T) {
	wrote := false
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method == "POST" {
			wrote = true
		}
		fmt.Fprint(w, `[{"id":"other-permission","sessionID":"other"}]`)
	}))
	defer server.Close()
	s := &activeServer{base: server.URL, client: server.Client(), env: map[string]string{}, session: "own"}
	_, err := s.reply(context.Background(), "permission.reply", json.RawMessage(`{"requestID":"other-permission","reply":"once"}`))
	if err == nil || wrote {
		t.Fatal("cross-session permission was approved")
	}
}
