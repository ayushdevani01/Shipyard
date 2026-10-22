package githubapp_test

import (
	"crypto/rand"
	"crypto/rsa"
	"crypto/x509"
	"encoding/pem"
	"errors"
	"testing"
	"time"

	"github.com/ayushdevani01/shipyard/src/service/github"
	"github.com/lestrrat-go/jwx/v3/jwa"
	"github.com/lestrrat-go/jwx/v3/jwk"
	"github.com/lestrrat-go/jwx/v3/jwt"
)

func testPrivateKeyPEM(t *testing.T) []byte {
	t.Helper()

	priv, err := rsa.GenerateKey(rand.Reader, 2048)
	if err != nil {
		t.Fatalf("GenerateKey: %v", err)
	}
	der, err := x509.MarshalPKCS8PrivateKey(priv)
	if err != nil {
		t.Fatalf("MarshalPKCS8PrivateKey: %v", err)
	}
	return pem.EncodeToMemory(&pem.Block{Type: "PRIVATE KEY", Bytes: der})
}

func TestNewRejectsOAuthStyleConfig(t *testing.T) {
	t.Parallel()

	_, err := githubapp.New(githubapp.Config{
		ClientID:     "oauth-client-id",
		ClientSecret: "oauth-secret",
	})
	if !errors.Is(err, githubapp.ErrOAuthConfig) {
		t.Fatalf("err = %v, want ErrOAuthConfig", err)
	}
}

func TestCreateJWT(t *testing.T) {
	t.Parallel()

	const appID int64 = 4242
	pemKey := testPrivateKeyPEM(t)

	app, err := githubapp.New(githubapp.Config{AppID: appID, PrivateKeyPEM: pemKey})
	if err != nil {
		t.Fatalf("New: %v", err)
	}

	now := time.Now().UTC()
	token, err := app.CreateJWT(now)
	if err != nil {
		t.Fatalf("CreateJWT: %v", err)
	}

	block, _ := pem.Decode(pemKey)
	privKey, err := x509.ParsePKCS8PrivateKey(block.Bytes)
	if err != nil {
		t.Fatalf("ParsePKCS8PrivateKey: %v", err)
	}
	pubJWK, err := jwk.Import(privKey.(*rsa.PrivateKey).Public())
	if err != nil {
		t.Fatalf("Import public key: %v", err)
	}

	parsed, err := jwt.Parse([]byte(token), jwt.WithKey(jwa.RS256(), pubJWK), jwt.WithValidate(false))
	if err != nil {
		t.Fatalf("Parse JWT: %v", err)
	}

	iss, ok := parsed.Issuer()
	if !ok || iss != "4242" {
		t.Fatalf("iss = %q, want 4242", iss)
	}

	wantIat := now.Add(-60 * time.Second)
	iat, ok := parsed.IssuedAt()
	if !ok || iat.Sub(wantIat).Abs() > time.Second {
		t.Fatalf("iat = %v, want ~%v (60s clock skew)", iat, wantIat)
	}

	exp, ok := parsed.Expiration()
	if !ok {
		t.Fatal("missing exp claim")
	}
	wantExp := now.Add(9 * time.Minute)
	if exp.Sub(wantExp).Abs() > time.Second {
		t.Fatalf("exp = %v, want ~%v", exp, wantExp)
	}
	if exp.Sub(now) > 10*time.Minute {
		t.Fatalf("exp is more than 10 minutes ahead of now: %v", exp.Sub(now))
	}
}

func TestCreateJWTRejectsInvalidPEM(t *testing.T) {
	t.Parallel()

	_, err := githubapp.New(githubapp.Config{AppID: 1, PrivateKeyPEM: []byte("not-a-key")})
	if err == nil {
		t.Fatal("expected error for invalid private key PEM")
	}
}
