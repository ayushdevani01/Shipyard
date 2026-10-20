package auth

import (
	"context"
	"crypto/rand"
	"crypto/rsa"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/lestrrat-go/jwx/v3/jwa"
	"github.com/lestrrat-go/jwx/v3/jwk"
	"github.com/lestrrat-go/jwx/v3/jwt"
)

func TestShouldRefreshJWKS(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name string
		err  error
		want bool
	}{
		{
			name: "nil error",
			err:  nil,
			want: false,
		},
		{
			name: "exact jwx kid miss",
			err:  fmt.Errorf(`failed to find key with key ID %q in key set`, "rotated-kid"),
			want: true,
		},
		{
			name: "wrapped auth invalid token",
			err: fmt.Errorf("auth: invalid token: %w",
				fmt.Errorf(`failed to find key with key ID %q in key set`, "new-kid")),
			want: true,
		},
		{
			name: "case mixed kid miss",
			err:  errors.New(`Failed To Find Key With Key ID "x" in key set`),
			want: true,
		},
		{
			name: "missing kid header is not a refresh trigger",
			err:  errors.New(`failed to find matching key: no key ID ("kid") specified in token`),
			want: false,
		},
		{
			name: "broad key substring alone is not enough",
			err:  errors.New("could not verify message using any of the signatures or keys"),
			want: false,
		},
		{
			name: "jwk substring alone is not enough",
			err:  errors.New("failed to parse jwk"),
			want: false,
		},
		{
			name: "kid substring alone is not enough",
			err:  errors.New("invalid kid claim format"),
			want: false,
		},
		{
			name: "signature failure wording",
			err:  errors.New("auth: invalid token: could not verify message"),
			want: false,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			if got := shouldRefreshJWKS(tt.err); got != tt.want {
				t.Fatalf("shouldRefreshJWKS(%v) = %v, want %v", tt.err, got, tt.want)
			}
		})
	}
}

func TestVerifierKidMissRefresh(t *testing.T) {
	const (
		appID = "app_test"
		iss   = "https://auth.example.com"
		sub   = "user-kid"
	)

	initial := mustTestRSAKey(t, "old-kid")
	rotated := mustTestRSAKey(t, "new-kid")

	var hits atomic.Int64
	var mu sync.Mutex
	current := jwk.NewSet()
	if err := current.AddKey(initial.pub); err != nil {
		t.Fatalf("AddKey initial: %v", err)
	}

	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		hits.Add(1)
		mu.Lock()
		payload, err := json.Marshal(current)
		mu.Unlock()
		if err != nil {
			http.Error(w, err.Error(), http.StatusInternalServerError)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write(payload)
	}))
	t.Cleanup(srv.Close)

	token := mustSignRS256(t, rotated.priv, rotated.kid, iss, appID, sub)

	v, err := NewVerifier(context.Background(), Config{
		AuthAPIURL:    iss,
		AuthAppID:     appID,
		CustomJWKSURL: srv.URL,
	})
	if err != nil {
		t.Fatalf("NewVerifier: %v", err)
	}
	t.Cleanup(func() { _ = v.Close() })

	beforeRotate := hits.Load()
	if _, err := v.Verify(context.Background(), token); err == nil {
		t.Fatal("expected failure before JWKS rotation")
	}
	if hits.Load() <= beforeRotate {
		t.Fatal("expected Refresh attempt on unknown kid before rotation")
	}

	rotatedSet := jwk.NewSet()
	if err := rotatedSet.AddKey(rotated.pub); err != nil {
		t.Fatalf("AddKey rotated: %v", err)
	}
	mu.Lock()
	current = rotatedSet
	mu.Unlock()

	got, err := v.Verify(context.Background(), token)
	if err != nil {
		t.Fatalf("Verify after kid refresh: %v", err)
	}
	if got.Sub != sub {
		t.Fatalf("sub = %q, want %q", got.Sub, sub)
	}
}

func TestVerifierSignatureFailureDoesNotRefreshOnBroadKeyMatch(t *testing.T) {
	const (
		appID = "app_test"
		iss   = "https://auth.example.com"
		kid   = "shared-kid"
	)

	good := mustTestRSAKey(t, kid)
	bad := mustTestRSAKey(t, kid) // same kid, different material → signature fail, not kid miss

	var hits atomic.Int64
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		hits.Add(1)
		set := jwk.NewSet()
		_ = set.AddKey(good.pub)
		payload, err := json.Marshal(set)
		if err != nil {
			http.Error(w, err.Error(), http.StatusInternalServerError)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write(payload)
	}))
	t.Cleanup(srv.Close)

	v, err := NewVerifier(context.Background(), Config{
		AuthAPIURL:    iss,
		AuthAppID:     appID,
		CustomJWKSURL: srv.URL,
	})
	if err != nil {
		t.Fatalf("NewVerifier: %v", err)
	}
	t.Cleanup(func() { _ = v.Close() })

	afterInit := hits.Load()
	token := mustSignRS256(t, bad.priv, kid, iss, appID, "user-1")
	if _, err := v.Verify(context.Background(), token); err == nil {
		t.Fatal("expected signature verification error")
	}
	if hits.Load() != afterInit {
		t.Fatalf("JWKS fetch count = %d, want %d (no refresh on signature failure)", hits.Load(), afterInit)
	}
}

func TestVerifierCloseIdempotent(t *testing.T) {
	keys := mustTestRSAKey(t, "close-kid")
	set := jwk.NewSet()
	if err := set.AddKey(keys.pub); err != nil {
		t.Fatalf("AddKey: %v", err)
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

	v, err := NewVerifier(context.Background(), Config{
		AuthAPIURL:    "https://auth.example.com",
		AuthAppID:     "app_test",
		CustomJWKSURL: srv.URL,
	})
	if err != nil {
		t.Fatalf("NewVerifier: %v", err)
	}

	if err := v.Close(); err != nil {
		t.Fatalf("Close #1: %v", err)
	}
	if err := v.Close(); err != nil {
		t.Fatalf("Close #2: %v", err)
	}
}

type rsaFixture struct {
	priv *rsa.PrivateKey
	pub  jwk.Key
	kid  string
}

func mustTestRSAKey(t *testing.T, kid string) rsaFixture {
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
	return rsaFixture{priv: priv, pub: pub, kid: kid}
}

func mustSignRS256(t *testing.T, priv *rsa.PrivateKey, kid, iss, aud, sub string) string {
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
		t.Fatalf("Import private: %v", err)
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
