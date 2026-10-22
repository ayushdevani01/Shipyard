package githubapp

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestLoadPrivateKeyPEMFromEnvInline(t *testing.T) {
	t.Setenv("GITHUB_APP_PRIVATE_KEY_PEM", "-----BEGIN PRIVATE KEY-----\nabc\n-----END PRIVATE KEY-----")
	t.Setenv("GITHUB_APP_PRIVATE_KEY_PATH", "")
	got, err := LoadPrivateKeyPEMFromEnv()
	if err != nil {
		t.Fatalf("LoadPrivateKeyPEMFromEnv: %v", err)
	}
	if !strings.Contains(string(got), "BEGIN PRIVATE KEY") {
		t.Fatalf("expected inline PEM, got %q", got)
	}
}

func TestLoadPrivateKeyPEMFromEnvPath(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "app.pem")
	want := []byte("-----BEGIN PRIVATE KEY-----\nfrom-path\n-----END PRIVATE KEY-----")
	if err := os.WriteFile(path, want, 0o600); err != nil {
		t.Fatalf("WriteFile: %v", err)
	}
	t.Setenv("GITHUB_APP_PRIVATE_KEY_PEM", "")
	t.Setenv("GITHUB_APP_PRIVATE_KEY_PATH", path)
	got, err := LoadPrivateKeyPEMFromEnv()
	if err != nil {
		t.Fatalf("LoadPrivateKeyPEMFromEnv: %v", err)
	}
	if string(got) != string(want) {
		t.Fatalf("got %q, want %q", got, want)
	}
}

func TestLoadPrivateKeyPEMFromEnvPemAsPath(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "via-pem-env.pem")
	want := []byte("-----BEGIN RSA PRIVATE KEY-----\nvia-pem\n-----END RSA PRIVATE KEY-----")
	if err := os.WriteFile(path, want, 0o600); err != nil {
		t.Fatalf("WriteFile: %v", err)
	}
	t.Setenv("GITHUB_APP_PRIVATE_KEY_PEM", path)
	t.Setenv("GITHUB_APP_PRIVATE_KEY_PATH", "")
	got, err := LoadPrivateKeyPEMFromEnv()
	if err != nil {
		t.Fatalf("LoadPrivateKeyPEMFromEnv: %v", err)
	}
	if string(got) != string(want) {
		t.Fatalf("got %q, want %q", got, want)
	}
}

func TestLoadPrivateKeyPEMFromEnvEmpty(t *testing.T) {
	t.Setenv("GITHUB_APP_PRIVATE_KEY_PEM", "")
	t.Setenv("GITHUB_APP_PRIVATE_KEY_PATH", "")
	got, err := LoadPrivateKeyPEMFromEnv()
	if err != nil {
		t.Fatalf("LoadPrivateKeyPEMFromEnv: %v", err)
	}
	if len(got) != 0 {
		t.Fatalf("expected empty, got %q", got)
	}
}
