package auth

import (
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestLocalDemoRequiresOptInAndLoopbackTraffic(t *testing.T) {
	config := GitHubConfig{DevAuth: true, LocalDemo: true, AppURL: "http://127.0.0.1:3100"}
	g, err := NewGitHubAuth(config)
	if err != nil {
		t.Fatal(err)
	}
	local := func() *http.Request {
		r := httptest.NewRequest("GET", "http://127.0.0.1:8088/auth/me", nil)
		r.RemoteAddr = "127.0.0.1:12345"
		return r
	}
	if user, err := g.Authenticate(local()); err != nil || !user.DevMode {
		t.Fatalf("local demo rejected: %+v %v", user, err)
	}
	cases := []struct{ name, remote, header, value string }{
		{name: "remote peer", remote: "203.0.113.1:12345"},
		{name: "public forwarded host", header: "X-Forwarded-Host", value: "demo.example.com"},
		{name: "remote forwarded IP", header: "X-Forwarded-For", value: "203.0.113.1, 127.0.0.1"},
		{name: "tunnel", header: "Cf-Ray", value: "test"},
		{name: "preview origin", header: "Origin", value: "http://127.0.0.1:8089"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			r := local()
			if tc.remote != "" {
				r.RemoteAddr = tc.remote
			}
			if tc.header != "" {
				r.Header.Set(tc.header, tc.value)
			}
			r.Header.Set("Authorization", "Bearer dev")
			if _, err := g.Authenticate(r); err == nil {
				t.Fatal("nonlocal demo access accepted")
			}
		})
	}
	normal, _ := NewGitHubAuth(GitHubConfig{})
	if _, err := normal.Authenticate(local()); err == nil {
		t.Fatal("normal mode bypassed auth")
	}
	if _, err := NewGitHubAuth(GitHubConfig{LocalDemo: true}); err == nil {
		t.Fatal("demo accepted without dev auth")
	}
	if _, err := NewGitHubAuth(GitHubConfig{DevAuth: true, LocalDemo: true, AppURL: "https://app.example.com"}); err == nil {
		t.Fatal("demo accepted with public app URL")
	}
}
