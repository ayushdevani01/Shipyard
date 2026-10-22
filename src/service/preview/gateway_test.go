package preview

import (
	"context"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"

	"github.com/gorilla/websocket"
)

func TestPreviewGrantProxyAndCredentialIsolation(t *testing.T) {
	upstream := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/p/project1/api/hello" || r.URL.Query().Get("q") != "one" {
			t.Errorf("path changed: %s", r.URL)
		}
		if r.Header.Get("Authorization") != "" || strings.Contains(r.Header.Get("Cookie"), "shipyard_") {
			t.Error("control-plane credentials leaked")
		}
		if c, err := r.Cookie("app_session"); err != nil || c.Value != "allowed" {
			t.Error("app cookie missing")
		}
		http.SetCookie(w, &http.Cookie{Name: "shipyard_session", Value: "overwrite"})
		http.SetCookie(w, &http.Cookie{Name: "app_session", Value: "new", Domain: "example.com", Path: "/"})
		fmt.Fprint(w, "preview-ok")
	}))
	defer upstream.Close()
	target, _ := url.Parse(upstream.URL)
	g, _ := New("http://preview.example", func(_ context.Context, owner, aud, project string) (Target, error) {
		if owner != "github:42" || aud != "shipyard" || project != "project1" {
			t.Error("incorrect scope")
		}
		return Target{URL: target}, nil
	})
	grant, _ := url.Parse(g.Issue("github:42", "shipyard", "project1"))
	exchange := httptest.NewRecorder()
	g.ServeHTTP(exchange, httptest.NewRequest("GET", grant.String()+"&parentOrigin=http%3A%2F%2Fapp.example", nil))
	if exchange.Code != 303 || strings.Contains(exchange.Header().Get("Location"), "ticket=") {
		t.Fatal("ticket not removed")
	}
	cookie := exchange.Result().Cookies()[0]
	if !cookie.HttpOnly || cookie.Path != "/p/project1" {
		t.Fatal("unsafe grant cookie")
	}
	replay := httptest.NewRecorder()
	g.ServeHTTP(replay, httptest.NewRequest("GET", grant.String(), nil))
	if replay.Code != 401 {
		t.Fatal("ticket replay accepted")
	}
	for _, path := range []string{"/p/project2/", "/p/project1/"} {
		req := httptest.NewRequest("GET", path, nil)
		if strings.Contains(path, "project2") {
			req.AddCookie(cookie)
		}
		result := httptest.NewRecorder()
		g.ServeHTTP(result, req)
		if result.Code != 401 {
			t.Fatal("missing or wrong project grant accepted")
		}
	}
	req := httptest.NewRequest("GET", "/p/project1/api/hello?q=one", nil)
	req.AddCookie(cookie)
	req.AddCookie(&http.Cookie{Name: "shipyard_session", Value: "master"})
	req.AddCookie(&http.Cookie{Name: "app_session", Value: "allowed"})
	req.Header.Set("Authorization", "Bearer master")
	result := httptest.NewRecorder()
	g.ServeHTTP(result, req)
	body, _ := io.ReadAll(result.Result().Body)
	if string(body) != "preview-ok" {
		t.Fatalf("proxy result %d %s", result.Code, body)
	}
	cookies := result.Result().Cookies()
	if len(cookies) != 1 || cookies[0].Name != "app_session" || cookies[0].Domain != "" || cookies[0].Path != "/p/project1" {
		t.Fatalf("unsafe upstream cookies: %+v", cookies)
	}
}

func TestPreviewWebSocketUpgrade(t *testing.T) {
	upstream := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		up := websocket.Upgrader{CheckOrigin: func(*http.Request) bool { return true }}
		socket, err := up.Upgrade(w, r, nil)
		if err != nil {
			return
		}
		defer socket.Close()
		kind, data, err := socket.ReadMessage()
		if err == nil {
			_ = socket.WriteMessage(kind, data)
		}
	}))
	defer upstream.Close()
	target, _ := url.Parse(upstream.URL)
	g, _ := New("http://preview.example", func(context.Context, string, string, string) (Target, error) { return Target{URL: target}, nil })
	exchange := httptest.NewRecorder()
	g.ServeHTTP(exchange, httptest.NewRequest("GET", g.Issue("owner", "aud", "p1"), nil))
	gateway := httptest.NewServer(g)
	defer gateway.Close()
	headers := http.Header{}
	headers.Set("Cookie", exchange.Result().Cookies()[0].String())
	conn, _, err := websocket.DefaultDialer.Dial("ws"+strings.TrimPrefix(gateway.URL, "http")+"/p/p1/_next/webpack-hmr", headers)
	if err != nil {
		t.Fatal(err)
	}
	defer conn.Close()
	if err = conn.WriteMessage(websocket.TextMessage, []byte("hmr")); err != nil {
		t.Fatal(err)
	}
	_, data, err := conn.ReadMessage()
	if err != nil || string(data) != "hmr" {
		t.Fatalf("websocket: %s %v", data, err)
	}
}
