package opencode

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestAnonymousFreeModelPolicy(t *testing.T) {
	decode := func(raw string) map[string]any {
		var value map[string]any
		_ = json.Unmarshal([]byte(raw), &value)
		return value
	}
	free := `{"enabled":true,"capabilities":{"tools":true},"cost":[{"input":0,"output":0,"cache":{"read":0,"write":0}}]}`
	if !anonymousFreeModel("opencode", decode(free)) {
		t.Fatal("public free model rejected")
	}
	for _, sample := range []struct{ provider, raw string }{
		{"openai", free}, {"openrouter", free},
		{"opencode", `{"enabled":true,"cost":[]}`},
		{"opencode", `{"enabled":true,"capabilities":{"tools":true},"cost":[{"input":0,"output":1,"cache":{"read":0,"write":0}}]}`},
		{"opencode", `{"enabled":true,"capabilities":{"tools":true},"cost":[{"input":0,"output":0}]}`},
	} {
		if anonymousFreeModel(sample.provider, decode(sample.raw)) {
			t.Fatalf("admitted unknown, paid or authenticated model: %s", sample.raw)
		}
	}
}

func TestFreeSelectionRejectsPaidModelBeforeAnyPost(t *testing.T) {
	posts := 0
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method == "POST" {
			posts++
			t.Error("paid request reached engine")
		}
		switch r.URL.Path {
		case "/api/model":
			fmt.Fprint(w, `{"data":[{"id":"public","providerID":"opencode","enabled":true,"capabilities":{"tools":true},"cost":[{"input":0,"output":0,"cache":{"read":0,"write":0}}],"variants":[{"id":"low"}]}]}`)
		default:
			fmt.Fprint(w, `{"data":[]}`)
		}
	}))
	defer server.Close()
	env := map[string]string{apiVersionEnv: "2", "SHIPYARD_FREE_MODELS_ONLY": "1"}
	if err := sendMessageV2(context.Background(), server.URL, server.Client(), env, "s1", "openai/paid", "hello"); err == nil || posts != 0 {
		t.Fatal("paid selection not blocked")
	}
	env[VariantEnv] = "not-a-variant"
	if err := sendMessageV2(context.Background(), server.URL, server.Client(), env, "s1", "opencode/public", "hello"); err == nil || posts != 0 {
		t.Fatal("invalid variant not blocked")
	}
}

func TestRelayCatalogNeverDefaultsToConnectedModel(t *testing.T) {
	response := `{"data":[{"id":"gpt-test","providerID":"openai","enabled":true,"capabilities":{"tools":true}},{"id":"claude-test","providerID":"anthropic","enabled":true,"capabilities":{"tools":true}}]}`
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/api/model" {
			_, _ = fmt.Fprint(w, response)
			return
		}
		_, _ = fmt.Fprint(w, `{"data":[]}`)
	}))
	defer server.Close()
	env := map[string]string{apiVersionEnv: "2"}
	if err := ConfigureModelConnection(env, "https://shipyard.example/relay", []string{"openai"}, ""); err != nil {
		t.Fatal(err)
	}
	s := &activeServer{base: server.URL, client: server.Client(), env: env}
	options, err := s.catalog(t.Context(), t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	if !options.Available || options.DefaultModel != "" || len(options.Models) != 1 || options.Models[0].ID != "openai/gpt-test" {
		t.Fatalf("unexpected paid-only catalog: %+v", options)
	}
	if _, err := s.validateSelection(t.Context(), t.TempDir(), ""); err == nil {
		t.Fatal("implicit selection must not use a connected provider")
	}
	if model, err := s.validateSelection(t.Context(), t.TempDir(), "openai/gpt-test"); err != nil || model != "openai/gpt-test" {
		t.Fatalf("explicit selection returned %q, %v", model, err)
	}
}
