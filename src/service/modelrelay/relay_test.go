package modelrelay

import (
	"context"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

type transportFunc func(*http.Request) (*http.Response, error)

func (f transportFunc) RoundTrip(r *http.Request) (*http.Response, error) { return f(r) }

func TestRelayScopesAndRevokesModelAccess(t *testing.T) {
	for _, tt := range []struct {
		id, path, model, body, header, key, upstreamPath string
	}{
		{"openai", "responses", "gpt-test", `{"model":"gpt-test"}`, "Authorization", "Bearer upstream-test-key", "/v1/responses"},
		{"anthropic", "messages", "claude-test", `{"model":"claude-test"}`, "X-Api-Key", "upstream-test-key", "/v1/messages"},
		{"google", "models/gemini-test:streamGenerateContent", "gemini-test", `{"contents":[]}`, "X-Goog-Api-Key", "upstream-test-key", "/v1beta/models/gemini-test:streamGenerateContent"},
	} {
		t.Run(tt.id, func(t *testing.T) {
			r := New(func(_ context.Context, owner, provider string) (string, error) {
				if owner != "alice" || provider != tt.id {
					t.Fatalf("unexpected credential lookup %q/%q", owner, provider)
				}
				return "upstream-test-key", nil
			})
			calls := 0
			r.client.Transport = transportFunc(func(upstream *http.Request) (*http.Response, error) {
				calls++
				if upstream.URL.Path != tt.upstreamPath || upstream.Header.Get(tt.header) != tt.key || upstream.Header.Get("Cookie") != "" {
					t.Fatal("relay forwarded an invalid request")
				}
				if tt.id == "google" && upstream.URL.Query().Get("alt") != "sse" {
					t.Fatal("Gemini stream needs alt=sse")
				}
				return &http.Response{
					StatusCode: http.StatusOK,
					Header:     http.Header{"Content-Type": []string{"text/event-stream"}},
					Body:       io.NopCloser(strings.NewReader("data: ok\n\n")),
				}, nil
			})
			token, revoke, err := r.Issue("alice", tt.id, tt.model)
			if err != nil {
				t.Fatal(err)
			}
			defer revoke()
			request := func(provider, path, body string) *httptest.ResponseRecorder {
				req := httptest.NewRequest(http.MethodPost, "/model-relay", strings.NewReader(body))
				req.Header.Set("Authorization", "Bearer "+token)
				req.Header.Set("Cookie", "session=discard")
				res := httptest.NewRecorder()
				r.Serve(res, req, provider, path)
				return res
			}
			if got := request(tt.id, "unapproved/path", tt.body).Code; got != http.StatusForbidden {
				t.Fatalf("unapproved path status = %d", got)
			}
			if tt.id != "google" {
				if got := request(tt.id, tt.path, `{"model":"other-model"}`).Code; got != http.StatusForbidden {
					t.Fatalf("wrong model status = %d", got)
				}
			}
			if res := request(tt.id, tt.path, tt.body); res.Code != http.StatusOK || res.Body.String() != "data: ok\n\n" || !res.Flushed {
				t.Fatal("expected a flushed provider stream")
			}
			revoke()
			if got := request(tt.id, tt.path, tt.body).Code; got != http.StatusUnauthorized || calls != 1 {
				t.Fatalf("revoked request status = %d, provider calls = %d", got, calls)
			}
		})
	}
}
