package opencode

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestSnapshotMapsTranscriptAndRestoresPendingRequests(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/api/session/s1/message":
			fmt.Fprint(w, `{"data":[{"id":"u1","type":"user","text":"edit"},{"id":"a1","type":"assistant","content":[{"type":"text","text":"done"},{"type":"tool","id":"edit1","name":"edit","state":{"status":"completed","content":[{"type":"text","text":"updated"}],"metadata":{"files":[{"file":"app/page.tsx","patch":"-old\n+new"}]}}}],"time":{"created":10,"completed":20}}],"cursor":{}}`)
		case "/api/session/s1/permission":
			fmt.Fprint(w, `{"data":[{"id":"per1","sessionID":"s1","action":"edit","resources":["app/page.tsx"]}]}`)
		case "/api/session/s1/form":
			fmt.Fprint(w, `{"data":[{"id":"frm1","sessionID":"s1","metadata":{"kind":"question"},"fields":[{"key":"q0","type":"string","title":"Theme"}]}]}`)
		case "/api/session/active":
			fmt.Fprint(w, `{"data":{"s1":{"type":"running"}}}`)
		default:
			t.Errorf("unexpected route %s", r.URL.Path)
		}
	}))
	defer srv.Close()
	s := &activeServer{base: srv.URL, client: srv.Client(), session: "s1", env: map[string]string{apiVersionEnv: "2"}}
	event, err := s.snapshot(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	props := event.Event.Properties
	if len(array(props["messages"])) != 1 || len(array(props["requests"])) != 2 || props["status"] != "running" {
		t.Fatalf("wrong snapshot %#v", props)
	}
	parts := array(object(array(props["messages"])[0])["parts"])
	if object(parts[0])["id"] != "a1:text:0" || object(object(parts[1])["state"])["output"] != "updated" {
		t.Fatalf("wrong transcript mapping %#v", parts)
	}
}

func TestV2BareCommandForwardsEmptyText(t *testing.T) {
	called := false
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/api/session/s1/command" {
			var body map[string]any
			_ = json.NewDecoder(r.Body).Decode(&body)
			if body["text"] != "" || body["name"] != "init" {
				t.Errorf("wrong bare command %#v", body)
			}
			called = true
		}
		w.WriteHeader(204)
	}))
	defer srv.Close()
	if err := sendMessageV2(context.Background(), srv.URL, srv.Client(), map[string]string{apiVersionEnv: "2", CommandEnv: "init"}, "s1", "", ""); err != nil || !called {
		t.Fatalf("bare command failed: %v", err)
	}
}

func TestAPIRejectsHTMLFallbackAndPreservesErrorStatus(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/missing" {
			w.WriteHeader(404)
			fmt.Fprint(w, `{"_tag":"SessionNotFoundError","message":"gone"}`)
			return
		}
		fmt.Fprint(w, "<html>not an API</html>")
	}))
	defer srv.Close()
	if _, err := requestJSON(context.Background(), srv.Client(), nil, "GET", srv.URL, nil); err == nil {
		t.Fatal("accepted web UI fallback as an API response")
	}
	_, err := requestJSON(context.Background(), srv.Client(), nil, "GET", srv.URL+"/missing", nil)
	var upstream *HTTPError
	if !errors.As(err, &upstream) || upstream.Status != 404 || upstream.Tag != "SessionNotFoundError" {
		t.Fatalf("error taxonomy lost: %v", err)
	}
}
