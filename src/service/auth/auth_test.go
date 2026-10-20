package auth_test

import (
	"context"
	"crypto/rand"
	"crypto/rsa"
	"crypto/x509"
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

type testKeySet struct {
	privateKey *rsa.PrivateKey
	publicJWK  jwk.Key
	kid        string
}

func newTestKeySet(t *testing.T, kid string) testKeySet {
	t.Helper()

	priv, err := rsa.GenerateKey(rand.Reader, 2048)
	if err != nil {
		t.Fatalf("GenerateKey: %v", err)
	}

	pubJWK, err := jwk.Import(&priv.PublicKey)
	if err != nil {
		t.Fatalf("Import public key: %v", err)
	}
	if err := pubJWK.Set(jwk.KeyIDKey, kid); err != nil {
		t.Fatalf("Set kid: %v", err)
	}
	if err := pubJWK.Set(jwk.AlgorithmKey, jwa.RS256()); err != nil {
		t.Fatalf("Set alg: %v", err)
	}

	return testKeySet{privateKey: priv, publicJWK: pubJWK, kid: kid}
}

func startJWKSServer(t *testing.T, keys ...jwk.Key) (*httptest.Server, string) {
	t.Helper()

	set := jwk.NewSet()
	for _, key := range keys {
		if err := set.AddKey(key); err != nil {
			t.Fatalf("AddKey: %v", err)
		}
	}
	payload, err := json.Marshal(set)
	if err != nil {
		t.Fatalf("Marshal JWKS: %v", err)
	}

	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write(payload)
	}))
	t.Cleanup(srv.Close)
	return srv, srv.URL
}

func signToken(t *testing.T, priv *rsa.PrivateKey, kid, iss, aud, sub, email string) string {
	t.Helper()

	builder := jwt.NewBuilder().
		Issuer(iss).
		Subject(sub).
		Audience([]string{aud}).
		IssuedAt(time.Now()).
		Expiration(time.Now().Add(time.Hour))
	if email != "" {
		builder = builder.Claim("email", email)
	}

	tok, err := builder.Build()
	if err != nil {
		t.Fatalf("Build token: %v", err)
	}

	privJWK, err := jwk.Import(priv)
	if err != nil {
		t.Fatalf("Import private key: %v", err)
	}
	if err := privJWK.Set(jwk.KeyIDKey, kid); err != nil {
		t.Fatalf("Set kid on private key: %v", err)
	}

	signed, err := jwt.Sign(tok, jwt.WithKey(jwa.RS256(), privJWK))
	if err != nil {
		t.Fatalf("Sign token: %v", err)
	}
	return string(signed)
}

func signTokenHS256(t *testing.T, secret []byte, iss, aud, sub string) string {
	t.Helper()

	builder := jwt.NewBuilder().
		Issuer(iss).
		Subject(sub).
		Audience([]string{aud}).
		IssuedAt(time.Now()).
		Expiration(time.Now().Add(time.Hour))

	tok, err := builder.Build()
	if err != nil {
		t.Fatalf("Build token: %v", err)
	}

	signed, err := jwt.Sign(tok, jwt.WithKey(jwa.HS256(), secret))
	if err != nil {
		t.Fatalf("Sign token: %v", err)
	}
	return string(signed)
}

func TestJWKSURL(t *testing.T) {
	tests := []struct {
		name   string
		apiURL string
		appID  string
		want   string
	}{
		{
			name:   "builds standard path",
			apiURL: "https://auth.example.com",
			appID:  "app_123",
			want:   "https://auth.example.com/api/v1/apps/app_123/jwks",
		},
		{
			name:   "trims trailing slash on api url",
			apiURL: "https://auth.example.com/",
			appID:  "app_123",
			want:   "https://auth.example.com/api/v1/apps/app_123/jwks",
		},
		{
			name:   "empty when api url missing",
			apiURL: "",
			appID:  "app_123",
			want:   "",
		},
		{
			name:   "empty when app id missing",
			apiURL: "https://auth.example.com",
			appID:  "",
			want:   "",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := auth.JWKSURL(tt.apiURL, tt.appID)
			if got != tt.want {
				t.Fatalf("JWKSURL() = %q, want %q", got, tt.want)
			}
		})
	}
}

func TestConfigDevMode(t *testing.T) {
	tests := []struct {
		name     string
		devAuth  string
		apiURL   string
		appID    string
		wantDev  bool
		wantJWKS string
	}{
		{
			name:     "explicit dev flag",
			devAuth:  "1",
			apiURL:   "https://auth.example.com",
			appID:    "app_123",
			wantDev:  true,
			wantJWKS: "https://auth.example.com/api/v1/apps/app_123/jwks",
		},
		{
			name:     "empty jwks url enables dev",
			devAuth:  "",
			apiURL:   "",
			appID:    "",
			wantDev:  true,
			wantJWKS: "",
		},
		{
			name:     "production config",
			devAuth:  "",
			apiURL:   "https://auth.example.com",
			appID:    "app_123",
			wantDev:  false,
			wantJWKS: "https://auth.example.com/api/v1/apps/app_123/jwks",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Setenv("SHIPYARD_DEV_AUTH", tt.devAuth)
			t.Setenv("AUTH_API_URL", tt.apiURL)
			t.Setenv("AUTH_APP_ID", tt.appID)

			cfg := auth.ConfigFromEnv()
			if cfg.DevMode() != tt.wantDev {
				t.Fatalf("DevMode() = %v, want %v", cfg.DevMode(), tt.wantDev)
			}
			if cfg.JWKSURL() != tt.wantJWKS {
				t.Fatalf("JWKSURL() = %q, want %q", cfg.JWKSURL(), tt.wantJWKS)
			}
		})
	}
}

func TestUserScopeAndTenantID(t *testing.T) {
	u := auth.User{Sub: "owner-1", Aud: "app_abc", Email: "a@example.com"}

	if u.TenantID() != "owner-1" {
		t.Fatalf("TenantID() = %q, want owner-1", u.TenantID())
	}

	scope := u.Scope()
	if scope.OwnerSub != "owner-1" || scope.AppAud != "app_abc" {
		t.Fatalf("Scope() = %+v, want OwnerSub=owner-1 AppAud=app_abc", scope)
	}
}

func TestVerifierValidToken(t *testing.T) {
	const (
		appID = "app_test"
		iss   = "https://auth.example.com"
		sub   = "user-42"
		email = "user@example.com"
	)

	keys := newTestKeySet(t, "key-1")
	_, jwksURL := startJWKSServer(t, keys.publicJWK)
	token := signToken(t, keys.privateKey, keys.kid, iss, appID, sub, email)

	v, err := auth.NewVerifier(context.Background(), auth.Config{
		AuthAPIURL:    iss,
		AuthAppID:     appID,
		CustomJWKSURL: jwksURL,
	})
	if err != nil {
		t.Fatalf("NewVerifier: %v", err)
	}
	t.Cleanup(func() { _ = v.Close() })

	got, err := v.Verify(context.Background(), token)
	if err != nil {
		t.Fatalf("Verify: %v", err)
	}
	if got.Sub != sub || got.Aud != appID || got.Email != email {
		t.Fatalf("Verify() = %+v, want sub=%s aud=%s email=%s", got, sub, appID, email)
	}
}

func TestVerifierClaims(t *testing.T) {
	tests := []struct {
		name    string
		sub     string
		aud     string
		email   string
		wantErr bool
	}{
		{name: "valid without email", sub: "user-1", aud: "app_test", email: "", wantErr: false},
		{name: "aud mismatch", sub: "user-1", aud: "other_app", email: "", wantErr: true},
		{name: "missing sub", sub: "", aud: "app_test", email: "", wantErr: true},
	}

	const iss = "https://auth.example.com"
	keys := newTestKeySet(t, "key-claims")
	_, jwksURL := startJWKSServer(t, keys.publicJWK)

	v, err := auth.NewVerifier(context.Background(), auth.Config{
		AuthAPIURL: iss,
		AuthAppID:  "app_test",
		CustomJWKSURL: jwksURL,
	})
	if err != nil {
		t.Fatalf("NewVerifier: %v", err)
	}
	t.Cleanup(func() { _ = v.Close() })

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			token := signToken(t, keys.privateKey, keys.kid, iss, tt.aud, tt.sub, tt.email)
			_, err := v.Verify(context.Background(), token)
			if tt.wantErr && err == nil {
				t.Fatal("expected error, got nil")
			}
			if !tt.wantErr && err != nil {
				t.Fatalf("unexpected error: %v", err)
			}
		})
	}
}

func TestVerifierRejectsNonRS256(t *testing.T) {
	const (
		appID = "app_test"
		iss   = "https://auth.example.com"
		sub   = "user-1"
	)

	keys := newTestKeySet(t, "key-1")
	_, jwksURL := startJWKSServer(t, keys.publicJWK)

	v, err := auth.NewVerifier(context.Background(), auth.Config{
		AuthAPIURL:    iss,
		AuthAppID:     appID,
		CustomJWKSURL: jwksURL,
	})
	if err != nil {
		t.Fatalf("NewVerifier: %v", err)
	}
	t.Cleanup(func() { _ = v.Close() })

	pubDER, err := x509.MarshalPKIXPublicKey(&keys.privateKey.PublicKey)
	if err != nil {
		t.Fatalf("MarshalPKIXPublicKey: %v", err)
	}
	hs256Token := signTokenHS256(t, pubDER, iss, appID, sub)

	if _, err := v.Verify(context.Background(), hs256Token); err == nil {
		t.Fatal("expected HS256 algorithm confusion token to be rejected")
	}
}

func TestVerifierRejectsAlglessRSAJWKS(t *testing.T) {
	const (
		appID = "app_test"
		iss   = "https://auth.example.com"
		sub   = "user-1"
		kid   = "algless"
	)

	priv, err := rsa.GenerateKey(rand.Reader, 2048)
	if err != nil {
		t.Fatalf("GenerateKey: %v", err)
	}
	pubJWK, err := jwk.Import(&priv.PublicKey)
	if err != nil {
		t.Fatalf("Import public key: %v", err)
	}
	if err := pubJWK.Set(jwk.KeyIDKey, kid); err != nil {
		t.Fatalf("Set kid: %v", err)
	}
	// Intentionally omit alg — strict RS256 filter must reject kty=RSA without alg=RS256.

	_, jwksURL := startJWKSServer(t, pubJWK)
	token := signToken(t, priv, kid, iss, appID, sub, "")

	v, err := auth.NewVerifier(context.Background(), auth.Config{
		AuthAPIURL:    iss,
		AuthAppID:     appID,
		CustomJWKSURL: jwksURL,
	})
	if err != nil {
		t.Fatalf("NewVerifier: %v", err)
	}
	t.Cleanup(func() { _ = v.Close() })

	_, err = v.Verify(context.Background(), token)
	if err == nil {
		t.Fatal("expected alg-less RSA JWKS key to be rejected")
	}
	if !strings.Contains(err.Error(), "no RS256 keys") && !strings.Contains(err.Error(), "invalid token") {
		t.Fatalf("unexpected error: %v", err)
	}
}

func TestVerifierInvalidSignature(t *testing.T) {
	const (
		iss = "https://auth.example.com"
		kid = "key-1"
	)
	keys := newTestKeySet(t, kid)
	other := newTestKeySet(t, kid) // same kid, different key material
	_, jwksURL := startJWKSServer(t, keys.publicJWK)

	v, err := auth.NewVerifier(context.Background(), auth.Config{
		AuthAPIURL: iss,
		AuthAppID:  "app_test",
		CustomJWKSURL: jwksURL,
	})
	if err != nil {
		t.Fatalf("NewVerifier: %v", err)
	}
	t.Cleanup(func() { _ = v.Close() })

	token := signToken(t, other.privateKey, kid, iss, "app_test", "user-1", "")
	if _, err := v.Verify(context.Background(), token); err == nil {
		t.Fatal("expected signature verification error")
	}
}

func TestVerifierDevMode(t *testing.T) {
	v, err := auth.NewVerifier(context.Background(), auth.Config{DevAuth: true})
	if err != nil {
		t.Fatalf("NewVerifier: %v", err)
	}
	t.Cleanup(func() { _ = v.Close() })

	tests := []struct {
		name  string
		token string
		want  auth.User
	}{
		{
			name:  "bearer dev token",
			token: "dev",
			want:  auth.DevUser,
		},
		{
			name:  "empty token",
			token: "",
			want:  auth.DevUser,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, err := v.Verify(context.Background(), tt.token)
			if err != nil {
				t.Fatalf("Verify: %v", err)
			}
			if got != tt.want {
				t.Fatalf("Verify() = %+v, want %+v", got, tt.want)
			}
		})
	}
}

func TestVerifierProductionRejectsDevToken(t *testing.T) {
	const iss = "https://auth.example.com"
	keys := newTestKeySet(t, "key-1")
	_, jwksURL := startJWKSServer(t, keys.publicJWK)

	v, err := auth.NewVerifier(context.Background(), auth.Config{
		AuthAPIURL: iss,
		AuthAppID:  "app_test",
		CustomJWKSURL: jwksURL,
	})
	if err != nil {
		t.Fatalf("NewVerifier: %v", err)
	}
	t.Cleanup(func() { _ = v.Close() })

	if _, err := v.Verify(context.Background(), "dev"); err == nil {
		t.Fatal("expected error for dev token in production mode")
	}
	if _, err := v.Verify(context.Background(), ""); err == nil {
		t.Fatal("expected error for empty token in production mode")
	}
}

func TestMiddleware(t *testing.T) {
	const iss = "https://auth.example.com"
	keys := newTestKeySet(t, "mw-key")
	_, jwksURL := startJWKSServer(t, keys.publicJWK)
	token := signToken(t, keys.privateKey, keys.kid, iss, "app_test", "user-mw", "mw@example.com")

	v, err := auth.NewVerifier(context.Background(), auth.Config{
		AuthAPIURL: iss,
		AuthAppID:  "app_test",
		CustomJWKSURL: jwksURL,
	})
	if err != nil {
		t.Fatalf("NewVerifier: %v", err)
	}
	t.Cleanup(func() { _ = v.Close() })

	handler := auth.Middleware(v)(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		u, ok := auth.UserFromContext(r.Context())
		if !ok {
			http.Error(w, "no user", http.StatusInternalServerError)
			return
		}
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write([]byte(u.Sub))
	}))

	healthHandler := auth.Middleware(v)(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write([]byte("ok"))
	}))

	tests := []struct {
		name       string
		path       string
		authHeader string
		queryToken string
		useHealth  bool
		wantCode   int
		wantBody   string
	}{
		{
			name:      "skips health",
			path:      "/health",
			useHealth: true,
			wantCode:  http.StatusOK,
			wantBody:  "ok",
		},
		{
			name:       "bearer token",
			path:       "/api/projects",
			authHeader: "Bearer " + token,
			wantCode:   http.StatusOK,
			wantBody:   "user-mw",
		},
		{
			name:       "query token for websocket",
			path:       "/ws/sessions/1",
			queryToken: token,
			wantCode:   http.StatusOK,
			wantBody:   "user-mw",
		},
		{
			name:     "missing token unauthorized",
			path:     "/api/projects",
			wantCode: http.StatusUnauthorized,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			target := tt.path
			if tt.queryToken != "" {
				target += "?token=" + tt.queryToken
			}

			req := httptest.NewRequest(http.MethodGet, target, nil)
			if tt.authHeader != "" {
				req.Header.Set("Authorization", tt.authHeader)
			}

			h := handler
			if tt.useHealth {
				h = healthHandler
			}

			rr := httptest.NewRecorder()
			h.ServeHTTP(rr, req)

			if rr.Code != tt.wantCode {
				t.Fatalf("status = %d, want %d body=%q", rr.Code, tt.wantCode, rr.Body.String())
			}
			if tt.wantBody != "" && strings.TrimSpace(rr.Body.String()) != tt.wantBody {
				t.Fatalf("body = %q, want %q", rr.Body.String(), tt.wantBody)
			}
		})
	}
}

func TestMiddlewareDevMode(t *testing.T) {
	v, err := auth.NewVerifier(context.Background(), auth.Config{DevAuth: true})
	if err != nil {
		t.Fatalf("NewVerifier: %v", err)
	}
	t.Cleanup(func() { _ = v.Close() })

	handler := auth.Middleware(v)(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		u, ok := auth.UserFromContext(r.Context())
		if !ok {
			http.Error(w, "no user", http.StatusInternalServerError)
			return
		}
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write([]byte(u.Sub))
	}))

	req := httptest.NewRequest(http.MethodGet, "/api/projects", nil)
	rr := httptest.NewRecorder()
	handler.ServeHTTP(rr, req)

	if rr.Code != http.StatusOK {
		t.Fatalf("status = %d, want 200", rr.Code)
	}
	if strings.TrimSpace(rr.Body.String()) != auth.DevUser.Sub {
		t.Fatalf("body = %q, want %q", rr.Body.String(), auth.DevUser.Sub)
	}
}

func TestUserFromContextMissing(t *testing.T) {
	if _, ok := auth.UserFromContext(context.Background()); ok {
		t.Fatal("expected false when user not in context")
	}
}

func TestVerifierRejectsExpiredToken(t *testing.T) {
	const iss = "https://auth.example.com"
	keys := newTestKeySet(t, "exp-key")
	_, jwksURL := startJWKSServer(t, keys.publicJWK)

	v, err := auth.NewVerifier(context.Background(), auth.Config{
		AuthAPIURL:    iss,
		AuthAppID:     "app_test",
		CustomJWKSURL: jwksURL,
	})
	if err != nil {
		t.Fatalf("NewVerifier: %v", err)
	}
	t.Cleanup(func() { _ = v.Close() })

	tok, err := jwt.NewBuilder().
		Issuer(iss).
		Subject("user-exp").
		Audience([]string{"app_test"}).
		IssuedAt(time.Now().Add(-2 * time.Hour)).
		Expiration(time.Now().Add(-2 * time.Minute)). // beyond 60s skew
		Build()
	if err != nil {
		t.Fatalf("Build: %v", err)
	}
	privJWK, err := jwk.Import(keys.privateKey)
	if err != nil {
		t.Fatalf("Import: %v", err)
	}
	if err := privJWK.Set(jwk.KeyIDKey, keys.kid); err != nil {
		t.Fatalf("Set kid: %v", err)
	}
	signed, err := jwt.Sign(tok, jwt.WithKey(jwa.RS256(), privJWK))
	if err != nil {
		t.Fatalf("Sign: %v", err)
	}

	if _, err := v.Verify(context.Background(), string(signed)); err == nil {
		t.Fatal("expected expired token to be rejected")
	}
}

func TestVerifierRejectsMissingExp(t *testing.T) {
	const iss = "https://auth.example.com"
	keys := newTestKeySet(t, "no-exp-key")
	_, jwksURL := startJWKSServer(t, keys.publicJWK)

	v, err := auth.NewVerifier(context.Background(), auth.Config{
		AuthAPIURL:    iss,
		AuthAppID:     "app_test",
		CustomJWKSURL: jwksURL,
	})
	if err != nil {
		t.Fatalf("NewVerifier: %v", err)
	}
	t.Cleanup(func() { _ = v.Close() })

	// No Expiration claim — must be rejected (non-expiring tokens are forbidden).
	tok, err := jwt.NewBuilder().
		Issuer(iss).
		Subject("user-no-exp").
		Audience([]string{"app_test"}).
		IssuedAt(time.Now()).
		Build()
	if err != nil {
		t.Fatalf("Build: %v", err)
	}
	privJWK, err := jwk.Import(keys.privateKey)
	if err != nil {
		t.Fatalf("Import: %v", err)
	}
	if err := privJWK.Set(jwk.KeyIDKey, keys.kid); err != nil {
		t.Fatalf("Set kid: %v", err)
	}
	signed, err := jwt.Sign(tok, jwt.WithKey(jwa.RS256(), privJWK))
	if err != nil {
		t.Fatalf("Sign: %v", err)
	}

	if _, err := v.Verify(context.Background(), string(signed)); err == nil {
		t.Fatal("expected missing exp claim to be rejected")
	}
}

func TestNewVerifierRequiresAppAndIssuerOutsideDev(t *testing.T) {
	_, err := auth.NewVerifier(context.Background(), auth.Config{
		CustomJWKSURL: "http://127.0.0.1:9/jwks",
	})
	if err == nil {
		t.Fatal("expected error when CustomJWKSURL set without AUTH_API_URL/AUTH_APP_ID")
	}
	if !strings.Contains(err.Error(), "AUTH_API_URL") && !strings.Contains(err.Error(), "AUTH_APP_ID") {
		t.Fatalf("error = %v, want AUTH_API_URL or AUTH_APP_ID mention", err)
	}
}
