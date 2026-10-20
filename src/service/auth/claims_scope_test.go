package auth_test

import (
	"context"
	"crypto/rsa"
	"testing"
	"time"

	"github.com/ayushdevani01/shipyard/src/service/auth"
	"github.com/lestrrat-go/jwx/v3/jwa"
	"github.com/lestrrat-go/jwx/v3/jwk"
	"github.com/lestrrat-go/jwx/v3/jwt"
)

// signTokenClaims builds a signed RS256 JWT with explicit claim control.
// Pass aud=nil to omit the audience claim entirely; empty slice sets aud=[].
func signTokenClaims(t *testing.T, priv *rsa.PrivateKey, kid, iss, sub string, aud []string, email string) string {
	t.Helper()

	builder := jwt.NewBuilder().
		Issuer(iss).
		IssuedAt(time.Now()).
		Expiration(time.Now().Add(time.Hour))
	if sub != "" {
		builder = builder.Subject(sub)
	}
	if aud != nil {
		builder = builder.Audience(aud)
	}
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

func TestVerifierIssuerMismatch(t *testing.T) {
	const (
		appID       = "app_test"
		trustedIss  = "https://auth.example.com"
		attackerIss = "https://evil.example.com"
		sub         = "user-iss"
	)

	keys := newTestKeySet(t, "key-iss")
	_, jwksURL := startJWKSServer(t, keys.publicJWK)

	v, err := auth.NewVerifier(context.Background(), auth.Config{
		AuthAPIURL:    trustedIss,
		AuthAppID:     appID,
		CustomJWKSURL: jwksURL,
	})
	if err != nil {
		t.Fatalf("NewVerifier: %v", err)
	}
	t.Cleanup(func() { _ = v.Close() })

	token := signToken(t, keys.privateKey, keys.kid, attackerIss, appID, sub, "")
	if _, err := v.Verify(context.Background(), token); err == nil {
		t.Fatal("expected issuer mismatch to be rejected")
	}
}

func TestVerifierIssuerTrailingSlashNormalization(t *testing.T) {
	const (
		appID = "app_test"
		sub   = "user-slash"
	)

	keys := newTestKeySet(t, "key-slash")
	_, jwksURL := startJWKSServer(t, keys.publicJWK)

	// Token iss is the canonical form without a trailing slash (AuthService style).
	const tokenIss = "https://auth.example.com"
	token := signToken(t, keys.privateKey, keys.kid, tokenIss, appID, sub, "")

	tests := []struct {
		name       string
		configIss  string
		tokenIss   string
		wantErr    bool
		wantAccept bool
	}{
		{
			name:       "config without slash matches token without slash",
			configIss:  "https://auth.example.com",
			tokenIss:   tokenIss,
			wantAccept: true,
		},
		{
			name:       "config with trailing slash normalized to match token",
			configIss:  "https://auth.example.com/",
			tokenIss:   tokenIss,
			wantAccept: true,
		},
		{
			name:      "token with trailing slash rejected against normalized config",
			configIss: "https://auth.example.com",
			tokenIss:  "https://auth.example.com/",
			wantErr:   true,
		},
		{
			name:      "config with slash still rejects token with slash (exact match after trim)",
			configIss: "https://auth.example.com/",
			tokenIss:  "https://auth.example.com/",
			wantErr:   true,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			tok := token
			if tt.tokenIss != tokenIss {
				tok = signToken(t, keys.privateKey, keys.kid, tt.tokenIss, appID, sub, "")
			}

			v, err := auth.NewVerifier(context.Background(), auth.Config{
				AuthAPIURL:    tt.configIss,
				AuthAppID:     appID,
				CustomJWKSURL: jwksURL,
			})
			if err != nil {
				t.Fatalf("NewVerifier: %v", err)
			}
			t.Cleanup(func() { _ = v.Close() })

			got, err := v.Verify(context.Background(), tok)
			if tt.wantErr {
				if err == nil {
					t.Fatal("expected issuer trailing-slash mismatch to be rejected")
				}
				return
			}
			if err != nil {
				t.Fatalf("Verify: %v", err)
			}
			if !tt.wantAccept {
				t.Fatal("test case misconfigured: wantAccept false without wantErr")
			}
			if got.Sub != sub {
				t.Fatalf("sub = %q, want %q", got.Sub, sub)
			}
		})
	}
}

func TestVerifierAudienceScoping(t *testing.T) {
	const (
		appID = "app_test"
		iss   = "https://auth.example.com"
		sub   = "user-aud"
	)

	keys := newTestKeySet(t, "key-aud")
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

	tests := []struct {
		name    string
		aud     []string // nil omits claim
		wantErr bool
	}{
		{name: "correct single audience accepted", aud: []string{appID}, wantErr: false},
		{name: "wrong audience rejected", aud: []string{"other_app"}, wantErr: true},
		{name: "missing aud claim rejected", aud: nil, wantErr: true},
		{name: "empty aud array rejected", aud: []string{}, wantErr: true},
		{name: "empty string audience rejected", aud: []string{""}, wantErr: true},
		{
			name:    "multi-audience including AUTH_APP_ID accepted",
			aud:     []string{"other_app", appID},
			wantErr: false,
		},
		{
			name:    "multi-audience without AUTH_APP_ID rejected",
			aud:     []string{"other_app", "yet_another"},
			wantErr: true,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			token := signTokenClaims(t, keys.privateKey, keys.kid, iss, sub, tt.aud, "")
			got, err := v.Verify(context.Background(), token)
			if tt.wantErr {
				if err == nil {
					t.Fatal("expected audience error, got nil")
				}
				return
			}
			if err != nil {
				t.Fatalf("unexpected error: %v", err)
			}
			if got.Sub != sub {
				t.Fatalf("sub = %q, want %q", got.Sub, sub)
			}
			// Verified audience for tenancy must be AUTH_APP_ID, not merely audiences[0].
			if got.Aud != appID {
				t.Fatalf("Aud = %q, want AUTH_APP_ID %q (Scope AppAud tenancy)", got.Aud, appID)
			}
		})
	}
}

func TestVerifierEmptySubRejected(t *testing.T) {
	const (
		appID = "app_test"
		iss   = "https://auth.example.com"
	)

	keys := newTestKeySet(t, "key-sub")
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

	// Omit sub entirely.
	tokenMissing := signTokenClaims(t, keys.privateKey, keys.kid, iss, "", []string{appID}, "")
	if _, err := v.Verify(context.Background(), tokenMissing); err == nil {
		t.Fatal("expected missing sub to be rejected")
	}

	// Explicit empty string sub via builder still omits/empties — also rejected by signToken path.
	tokenEmpty := signToken(t, keys.privateKey, keys.kid, iss, appID, "", "")
	if _, err := v.Verify(context.Background(), tokenEmpty); err == nil {
		t.Fatal("expected empty sub to be rejected")
	}
}

func TestUserScopeTenancyNoTenantIDClaim(t *testing.T) {
	const (
		appID = "app_scope"
		iss   = "https://auth.example.com"
		sub   = "owner-scope-9"
		email = "scope@example.com"
	)

	keys := newTestKeySet(t, "key-scope")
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

	scope := got.Scope()
	if scope.OwnerSub != sub {
		t.Fatalf("Scope().OwnerSub = %q, want %q", scope.OwnerSub, sub)
	}
	if scope.AppAud != appID {
		t.Fatalf("Scope().AppAud = %q, want %q", scope.AppAud, appID)
	}
	if got.TenantID() != sub {
		t.Fatalf("TenantID() = %q, want sub %q (no tenant_id claim)", got.TenantID(), sub)
	}
}

func TestVerifierMultiAudienceScopeUsesAppID(t *testing.T) {
	const (
		appID = "app_test"
		iss   = "https://auth.example.com"
		sub   = "user-multi"
	)

	keys := newTestKeySet(t, "key-multi")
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

	// AUTH_APP_ID is present but not first — Scope.AppAud must still be the verified app.
	token := signTokenClaims(t, keys.privateKey, keys.kid, iss, sub, []string{"gateway", appID, "extra"}, "")
	got, err := v.Verify(context.Background(), token)
	if err != nil {
		t.Fatalf("Verify: %v", err)
	}

	scope := got.Scope()
	if scope.OwnerSub != sub || scope.AppAud != appID {
		t.Fatalf("Scope() = %+v, want OwnerSub=%s AppAud=%s", scope, sub, appID)
	}
	if got.Aud != appID {
		t.Fatalf("User.Aud = %q, want %q for tenancy", got.Aud, appID)
	}
}
