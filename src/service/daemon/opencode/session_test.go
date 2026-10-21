package opencode

import (
	"context"
	"fmt"
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestProjectSessionReuseAndMissingCheckpointFailClosed(t *testing.T) {
	creates := 0
	missing := false
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch {
		case r.Method == "POST" && r.URL.Path == "/session":
			creates++
			fmt.Fprintf(w, `{"id":"session-%d"}`, creates)
		case r.Method == "GET" && r.URL.Path == "/session/session-1":
			if missing {
				http.NotFound(w, r)
			} else {
				fmt.Fprint(w, `{"id":"session-1"}`)
			}
		default:
			t.Errorf("unexpected request %s %s", r.Method, r.URL.Path)
			http.NotFound(w, r)
		}
	}))
	defer server.Close()
	dir := t.TempDir()
	ctx := context.Background()
	first, err := projectSession(ctx, dir, server.URL, server.Client(), nil)
	if err != nil {
		t.Fatal(err)
	}
	second, err := projectSession(ctx, dir, server.URL, server.Client(), nil)
	if err != nil || first != second || creates != 1 {
		t.Fatalf("session not reused: %s %s %d %v", first, second, creates, err)
	}
	missing = true
	if _, err = projectSession(ctx, dir, server.URL, server.Client(), nil); err == nil || creates != 1 {
		t.Fatal("lost native context silently replaced")
	}
	third, err := projectSession(ctx, t.TempDir(), server.URL, server.Client(), nil)
	if err != nil || third == first {
		t.Fatal("projects share native session")
	}
}
