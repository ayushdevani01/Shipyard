package auth

import (
	"crypto/sha256"
	"encoding/base64"
	"fmt"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"
	"time"
)

func TestGitHubOAuthStatePKCEAndCookieSession(t *testing.T) {
	var challenge string
	var tokenCalls int
	provider := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/token":
			tokenCalls++
			_ = r.ParseForm()
			sum := sha256.Sum256([]byte(r.Form.Get("code_verifier")))
			if base64.RawURLEncoding.EncodeToString(sum[:]) != challenge {
				t.Error("PKCE verifier mismatch")
			}
			if r.Form.Get("client_secret") != "test-secret" || r.Form.Get("code") != "test-code" {
				t.Error("invalid token exchange")
			}
			fmt.Fprint(w, `{"access_token":"provider-token-not-for-browser"}`)
		case "/user":
			if r.Header.Get("Authorization") != "Bearer provider-token-not-for-browser" {
				t.Error("provider access token missing")
			}
			fmt.Fprint(w, `{"id":42,"login":"octocat","avatar_url":"https://avatars.example/42"}`)
		default:
			http.NotFound(w, r)
		}
	}))
	defer provider.Close()
	g, err := NewGitHubAuth(GitHubConfig{ClientID: "test-client", ClientSecret: "test-secret", SessionSecret: strings.Repeat("s", 32), AppURL: "https://shipyard.example", CallbackURL: "https://shipyard.example/auth/github/callback", TokenURL: provider.URL + "/token", UserURL: provider.URL + "/user"})
	if err != nil {
		t.Fatal(err)
	}
	login := httptest.NewRecorder()
	g.Login(login, httptest.NewRequest("GET", "/auth/github", nil))
	target, _ := url.Parse(login.Header().Get("Location"))
	challenge = target.Query().Get("code_challenge")
	if target.Query().Get("code_challenge_method") != "S256" || challenge == "" {
		t.Fatal("missing PKCE")
	}
	flow := login.Result().Cookies()[0]
	bad := httptest.NewRequest("GET", "/auth/github/callback?state=bad&code=test-code", nil)
	bad.AddCookie(flow)
	g.Callback(httptest.NewRecorder(), bad)
	if tokenCalls != 0 {
		t.Fatal("invalid state must not exchange code")
	}
	callback := httptest.NewRequest("GET", "/auth/github/callback?state="+target.Query().Get("state")+"&code=test-code", nil)
	callback.AddCookie(flow)
	result := httptest.NewRecorder()
	g.Callback(result, callback)
	if result.Header().Get("Location") != "https://shipyard.example/dashboard" {
		t.Fatal(result.Header())
	}
	var session *http.Cookie
	for _, cookie := range result.Result().Cookies() {
		if cookie.Name == "__Host-"+SessionCookie {
			session = cookie
		}
	}
	if session == nil || !session.HttpOnly || !session.Secure || session.SameSite != http.SameSiteLaxMode {
		t.Fatal("unsafe session cookie")
	}
	// __Host- requires Secure, Path=/ and no Domain, which stops a sibling
	// subdomain from planting or overwriting the session cookie.
	if session.Path != "/" || session.Domain != "" {
		t.Fatalf("session cookie not host-only: path=%q domain=%q", session.Path, session.Domain)
	}
	if strings.Contains(session.Value, "provider-token") {
		t.Fatal("provider token exposed")
	}
	req := httptest.NewRequest("GET", "/auth/me", nil)
	req.AddCookie(session)
	user, err := g.Authenticate(req)
	if err != nil || user.Sub != "github:42" || user.Login != "octocat" {
		t.Fatalf("user=%+v err=%v", user, err)
	}
	session.Value += "tampered"
	req = httptest.NewRequest("GET", "/auth/me", nil)
	req.AddCookie(session)
	if _, err = g.Authenticate(req); err == nil {
		t.Fatal("tampered cookie accepted")
	}
}

func TestGitHubAuthFailsClosedAndRejectsCrossOriginWrites(t *testing.T) {
	g, _ := NewGitHubAuth(GitHubConfig{})
	if _, err := g.Authenticate(httptest.NewRequest("GET", "/v1/projects", nil)); err == nil {
		t.Fatal("unconfigured auth bypass")
	}
	g, _ = NewGitHubAuth(GitHubConfig{ClientID: "id", ClientSecret: "secret", SessionSecret: strings.Repeat("s", 32), AppURL: "https://app.example", CallbackURL: "https://app.example/auth/github/callback"})
	cookie := g.cookie(SessionCookie, g.seal(sessionClaims{User: User{Sub: "github:42", Aud: "shipyard"}, Expires: time.Now().Add(time.Hour).Unix(), Purpose: "session"}), 3600)
	for _, origin := range []string{"https://evil.example", "null"} {
		req := httptest.NewRequest("POST", "/v1/projects", nil)
		req.Header.Set("Origin", origin)
		req.AddCookie(cookie)
		res := httptest.NewRecorder()
		g.Middleware(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { t.Error("cross-origin write reached handler") })).ServeHTTP(res, req)
		if res.Code != 403 {
			t.Fatalf("status %d", res.Code)
		}
	}
	expired := g.cookie(SessionCookie, g.seal(sessionClaims{User: User{Sub: "github:42", Aud: "shipyard"}, Expires: time.Now().Add(-time.Hour).Unix(), Purpose: "session"}), 3600)
	req := httptest.NewRequest("GET", "/auth/me", nil)
	req.AddCookie(expired)
	if _, err := g.Authenticate(req); err == nil {
		t.Fatal("expired cookie accepted")
	}
}
