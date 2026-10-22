package githubapp_test

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/ayushdevani01/shipyard/src/service/github"
)

func TestInstallationAccessToken(t *testing.T) {
	t.Parallel()

	const (
		appID          int64 = 99
		installationID int64 = 555
		wantToken            = "ghs_installation_token"
	)

	pemKey := testPrivateKeyPEM(t)
	var gotAuth string

	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost {
			t.Errorf("method = %s, want POST", r.Method)
		}
		if r.URL.Path != "/app/installations/555/access_tokens" {
			t.Errorf("path = %s", r.URL.Path)
		}
		gotAuth = r.Header.Get("Authorization")
		if !strings.HasPrefix(gotAuth, "Bearer ") {
			t.Errorf("Authorization = %q, want Bearer JWT", gotAuth)
		}
		if accept := r.Header.Get("Accept"); accept != "application/vnd.github+json" {
			t.Errorf("Accept = %q, want application/vnd.github+json", accept)
		}
		if version := r.Header.Get("X-GitHub-Api-Version"); version != "2026-03-10" {
			t.Errorf("X-GitHub-Api-Version = %q, want 2026-03-10", version)
		}
		if ua := r.Header.Get("User-Agent"); ua == "" {
			t.Errorf("User-Agent missing; GitHub rejects empty User-Agent")
		}

		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(map[string]string{
			"token":      wantToken,
			"expires_at": "2030-01-01T00:00:00Z",
		})
	}))
	t.Cleanup(srv.Close)

	app, err := githubapp.New(githubapp.Config{
		AppID:         appID,
		PrivateKeyPEM: pemKey,
		APIBaseURL:    srv.URL,
	})
	if err != nil {
		t.Fatalf("New: %v", err)
	}

	token, expiresAt, err := app.InstallationAccessToken(context.Background(), installationID)
	if err != nil {
		t.Fatalf("InstallationAccessToken: %v", err)
	}
	if token != wantToken {
		t.Fatalf("token = %q, want %q", token, wantToken)
	}
	if expiresAt.IsZero() {
		t.Fatal("expected non-zero expiresAt")
	}
	if gotAuth == "" {
		t.Fatal("mock server never received request")
	}
}

func TestInstallationAccessTokenPropagatesHTTPError(t *testing.T) {
	t.Parallel()

	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		http.Error(w, "forbidden", http.StatusForbidden)
	}))
	t.Cleanup(srv.Close)

	app, err := githubapp.New(githubapp.Config{
		AppID:         1,
		PrivateKeyPEM: testPrivateKeyPEM(t),
		APIBaseURL:    srv.URL,
	})
	if err != nil {
		t.Fatalf("New: %v", err)
	}

	_, _, err = app.InstallationAccessToken(context.Background(), 1)
	if err == nil {
		t.Fatal("expected error for 403 response")
	}
}

func TestInstallationAccessTokenRejectsInvalidInstallationID(t *testing.T) {
	t.Parallel()

	app, err := githubapp.New(githubapp.Config{
		AppID:         1,
		PrivateKeyPEM: testPrivateKeyPEM(t),
	})
	if err != nil {
		t.Fatalf("New: %v", err)
	}

	_, _, err = app.InstallationAccessToken(context.Background(), 0)
	if err == nil {
		t.Fatal("expected error for installationID 0")
	}
}
