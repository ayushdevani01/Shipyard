package auth_test

import (
	"context"
	"crypto/rand"
	"crypto/rsa"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/ayushdevani01/shipyard/src/service/auth"
	"github.com/lestrrat-go/jwx/v3/jwa"
	"github.com/lestrrat-go/jwx/v3/jwk"
	"github.com/lestrrat-go/jwx/v3/jwt"
)

func mwTestKeys(t *testing.T, kid string) (*rsa.PrivateKey, jwk.Key) {
	t.Helper()
	priv, err := rsa.GenerateKey(rand.Reader, 2048)
	if err != nil {
		t.Fatalf("GenerateKey: %v", err)
	}
	pub, err := jwk.Import(&priv.PublicKey)
	if err != nil {
		t.Fatalf("Import: %v", err)
	}
	if err := pub.Set(jwk.KeyIDKey, kid); err != nil {
		t.Fatalf("Set kid: %v", err)
	}
	if err := pub.Set(jwk.AlgorithmKey, jwa.RS256()); err != nil {
		t.Fatalf("Set alg: %v", err)
	}
	return priv, pub
}

func mwJWKS(t *testing.T, keys ...jwk.Key) string {
	t.Helper()
	set := jwk.NewSet()
	for _, key := range keys {
		if err := set.AddKey(key); err != nil {
			t.Fatalf("AddKey: %v", err)
		}
	}
	payload, err := json.Marshal(set)
	if err != nil {
		t.Fatalf("Marshal: %v", err)
	}
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write(payload)
	}))
	t.Cleanup(srv.Close)
	return srv.URL
}

func mwSign(t *testing.T, priv *rsa.PrivateKey, kid, iss, aud, sub string) string {
	t.Helper()
	tok, err := jwt.NewBuilder().
		Issuer(iss).
		Subject(sub).
		Audience([]string{aud}).
		IssuedAt(time.Now()).
		Expiration(time.Now().Add(time.Hour)).
		Build()
	if err != nil {
		t.Fatalf("Build: %v", err)
	}
	privJWK, err := jwk.Import(priv)
	if err != nil {
		t.Fatalf("Import priv: %v", err)
	}
	if err := privJWK.Set(jwk.KeyIDKey, kid); err != nil {
		t.Fatalf("Set kid: %v", err)
	}
	signed, err := jwt.Sign(tok, jwt.WithKey(jwa.RS256(), privJWK))
	if err != nil {
		t.Fatalf("Sign: %v", err)
	}
	return string(signed)
}

func mwVerifier(t *testing.T, iss, appID, jwksURL string) *auth.Verifier {
	t.Helper()
	v, err := auth.NewVerifier(context.Background(), auth.Config{
		AuthAPIURL:    iss,
		AuthAppID:     appID,
		CustomJWKSURL: jwksURL,
	})
	if err != nil {
		t.Fatalf("NewVerifier: %v", err)
	}
	t.Cleanup(func() { _ = v.Close() })
	return v
}

func TestMiddlewareBearerCaseInsensitive(t *testing.T) {
	const iss = "https://auth.example.com"
	priv, pub := mwTestKeys(t, "mw-ci")
	jwks := mwJWKS(t, pub)
	token := mwSign(t, priv, "mw-ci", iss, "app_test", "user-ci")
	v := mwVerifier(t, iss, "app_test", jwks)

	var gotSub string
	handler := auth.Middleware(v)(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		u, ok := auth.UserFromContext(r.Context())
		if !ok {
			t.Fatal("expected user in context")
		}
		gotSub = u.Sub
		w.WriteHeader(http.StatusOK)
	}))

	for _, prefix := range []string{"Bearer ", "bearer ", "BEARER ", "BeArEr "} {
		t.Run(prefix, func(t *testing.T) {
			gotSub = ""
			req := httptest.NewRequest(http.MethodGet, "/api/projects", nil)
			req.Header.Set("Authorization", prefix+token)
			rr := httptest.NewRecorder()
			handler.ServeHTTP(rr, req)
			if rr.Code != http.StatusOK {
				t.Fatalf("status = %d, want 200", rr.Code)
			}
			if gotSub != "user-ci" {
				t.Fatalf("sub = %q, want user-ci", gotSub)
			}
		})
	}
}

func TestMiddlewareRejectsMalformedAuthorization(t *testing.T) {
	const iss = "https://auth.example.com"
	priv, pub := mwTestKeys(t, "mw-mal")
	jwks := mwJWKS(t, pub)
	token := mwSign(t, priv, "mw-mal", iss, "app_test", "user-mal")
	v := mwVerifier(t, iss, "app_test", jwks)

	called := false
	handler := auth.Middleware(v)(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		called = true
		if _, ok := auth.UserFromContext(r.Context()); ok {
			t.Error("user must not be attached on unauthorized path")
		}
		w.WriteHeader(http.StatusOK)
	}))

	tests := []struct {
		name   string
		header string
		query  string
	}{
		{name: "bearer alone", header: "Bearer"},
		{name: "bearer empty token", header: "Bearer "},
		{name: "bearer no space", header: "Bearer" + token},
		{name: "malformed bearer ignores query token", header: "Bearer", query: token},
		{name: "malformed bearer empty ignores query", header: "Bearer ", query: token},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			called = false
			target := "/api/projects"
			if tt.query != "" {
				target += "?token=" + tt.query
			}
			req := httptest.NewRequest(http.MethodGet, target, nil)
			req.Header.Set("Authorization", tt.header)
			rr := httptest.NewRecorder()
			handler.ServeHTTP(rr, req)
			if rr.Code != http.StatusUnauthorized {
				t.Fatalf("status = %d, want 401", rr.Code)
			}
			if called {
				t.Fatal("handler must not run when Authorization is malformed")
			}
			if _, ok := auth.UserFromContext(req.Context()); ok {
				t.Fatal("user must not be attached to original request context")
			}
		})
	}
}

func TestMiddlewareSkipsWebhook(t *testing.T) {
	// Production verifier with no token — webhook path must still pass through.
	const iss = "https://auth.example.com"
	_, pub := mwTestKeys(t, "mw-wh")
	jwks := mwJWKS(t, pub)
	v := mwVerifier(t, iss, "app_test", jwks)

	handler := auth.Middleware(v)(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if _, ok := auth.UserFromContext(r.Context()); ok {
			t.Fatal("skipped paths must not attach a user")
		}
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write([]byte("webhook-ok"))
	}))

	req := httptest.NewRequest(http.MethodPost, "/v1/github/webhook", nil)
	rr := httptest.NewRecorder()
	handler.ServeHTTP(rr, req)

	if rr.Code != http.StatusOK {
		t.Fatalf("status = %d, want 200", rr.Code)
	}
	if strings.TrimSpace(rr.Body.String()) != "webhook-ok" {
		t.Fatalf("body = %q, want webhook-ok", rr.Body.String())
	}
}

func TestMiddlewareWrongIssuerOrAudienceNeverAttachesUser(t *testing.T) {
	const (
		iss   = "https://auth.example.com"
		appID = "app_test"
	)
	priv, pub := mwTestKeys(t, "mw-claims")
	jwks := mwJWKS(t, pub)
	v := mwVerifier(t, iss, appID, jwks)

	tests := []struct {
		name string
		iss  string
		aud  string
	}{
		{name: "wrong issuer", iss: "https://evil.example.com", aud: appID},
		{name: "wrong audience", iss: iss, aud: "other_app"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			token := mwSign(t, priv, "mw-claims", tt.iss, tt.aud, "user-bad")
			called := false
			handler := auth.Middleware(v)(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				called = true
				if _, ok := auth.UserFromContext(r.Context()); ok {
					t.Error("user must not be attached for invalid claims")
				}
				w.WriteHeader(http.StatusOK)
			}))

			req := httptest.NewRequest(http.MethodGet, "/api/projects", nil)
			req.Header.Set("Authorization", "Bearer "+token)
			rr := httptest.NewRecorder()
			handler.ServeHTTP(rr, req)

			if rr.Code != http.StatusUnauthorized {
				t.Fatalf("status = %d, want 401", rr.Code)
			}
			if called {
				t.Fatal("next handler must not run when Verify rejects iss/aud")
			}
		})
	}
}

func TestMiddlewareQueryTokenStillWorks(t *testing.T) {
	const iss = "https://auth.example.com"
	priv, pub := mwTestKeys(t, "mw-q")
	jwks := mwJWKS(t, pub)
	token := mwSign(t, priv, "mw-q", iss, "app_test", "user-ws")
	v := mwVerifier(t, iss, "app_test", jwks)

	handler := auth.Middleware(v)(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		u, ok := auth.UserFromContext(r.Context())
		if !ok {
			t.Fatal("expected user from ?token=")
		}
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write([]byte(u.Sub))
	}))

	req := httptest.NewRequest(http.MethodGet, "/ws/sessions/1?token="+token, nil)
	rr := httptest.NewRecorder()
	handler.ServeHTTP(rr, req)

	if rr.Code != http.StatusOK {
		t.Fatalf("status = %d, want 200", rr.Code)
	}
	if strings.TrimSpace(rr.Body.String()) != "user-ws" {
		t.Fatalf("body = %q, want user-ws", rr.Body.String())
	}
}

func TestMiddlewareNonBearerFallsThroughToQuery(t *testing.T) {
	const iss = "https://auth.example.com"
	priv, pub := mwTestKeys(t, "mw-basic")
	jwks := mwJWKS(t, pub)
	token := mwSign(t, priv, "mw-basic", iss, "app_test", "user-basic")
	v := mwVerifier(t, iss, "app_test", jwks)

	handler := auth.Middleware(v)(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		u, ok := auth.UserFromContext(r.Context())
		if !ok {
			t.Fatal("expected user from ?token= when Authorization is non-Bearer")
		}
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write([]byte(u.Sub))
	}))

	req := httptest.NewRequest(http.MethodGet, "/ws/sessions/1?token="+token, nil)
	req.Header.Set("Authorization", "Basic dXNlcjpwYXNz")
	rr := httptest.NewRecorder()
	handler.ServeHTTP(rr, req)

	if rr.Code != http.StatusOK {
		t.Fatalf("status = %d, want 200", rr.Code)
	}
	if strings.TrimSpace(rr.Body.String()) != "user-basic" {
		t.Fatalf("body = %q, want user-basic", rr.Body.String())
	}
}

func TestMiddlewareQueryTokenUnauthorized(t *testing.T) {
	const iss = "https://auth.example.com"
	_, pub := mwTestKeys(t, "mw-bad")
	jwks := mwJWKS(t, pub)
	v := mwVerifier(t, iss, "app_test", jwks)

	called := false
	handler := auth.Middleware(v)(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		called = true
		w.WriteHeader(http.StatusOK)
	}))

	tests := []struct {
		name  string
		query string
	}{
		{name: "missing token", query: ""},
		{name: "garbage token", query: "not-a-jwt"},
		{name: "dev token rejected in prod", query: "dev"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			called = false
			target := "/v1/sessions/1/ws"
			if tt.query != "" {
				target += "?token=" + tt.query
			}
			req := httptest.NewRequest(http.MethodGet, target, nil)
			rr := httptest.NewRecorder()
			handler.ServeHTTP(rr, req)
			if rr.Code != http.StatusUnauthorized {
				t.Fatalf("status = %d, want 401", rr.Code)
			}
			if called {
				t.Fatal("next handler must not run when ?token= is missing/invalid")
			}
		})
	}
}

func TestMiddlewareDevModeBearerDev(t *testing.T) {
	v, err := auth.NewVerifier(context.Background(), auth.Config{DevAuth: true})
	if err != nil {
		t.Fatalf("NewVerifier: %v", err)
	}
	t.Cleanup(func() { _ = v.Close() })

	handler := auth.Middleware(v)(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		u, ok := auth.UserFromContext(r.Context())
		if !ok {
			t.Fatal("expected DevUser")
		}
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write([]byte(u.Sub))
	}))

	req := httptest.NewRequest(http.MethodGet, "/v1/projects", nil)
	req.Header.Set("Authorization", "Bearer dev")
	rr := httptest.NewRecorder()
	handler.ServeHTTP(rr, req)

	if rr.Code != http.StatusOK {
		t.Fatalf("status = %d, want 200", rr.Code)
	}
	if strings.TrimSpace(rr.Body.String()) != auth.DevUser.Sub {
		t.Fatalf("body = %q, want %q", rr.Body.String(), auth.DevUser.Sub)
	}
}
