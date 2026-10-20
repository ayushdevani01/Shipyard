package auth_test

import (
	"testing"

	"github.com/ayushdevani01/shipyard/src/service/auth"
)

func TestConfigFromEnvTrimming(t *testing.T) {
	t.Setenv("AUTH_API_URL", "  https://auth.example.com  ")
	t.Setenv("AUTH_APP_ID", "  app_123  ")
	t.Setenv("SHIPYARD_DEV_AUTH", "  1  ")

	cfg := auth.ConfigFromEnv()
	if cfg.AuthAPIURL != "https://auth.example.com" {
		t.Fatalf("AuthAPIURL = %q, want trimmed URL", cfg.AuthAPIURL)
	}
	if cfg.AuthAppID != "app_123" {
		t.Fatalf("AuthAppID = %q, want trimmed app id", cfg.AuthAppID)
	}
	if !cfg.DevAuth {
		t.Fatal("DevAuth = false, want true for trimmed SHIPYARD_DEV_AUTH=1")
	}
	if !cfg.DevMode() {
		t.Fatal("DevMode() = false, want true when DevAuth is set")
	}
	wantJWKS := "https://auth.example.com/api/v1/apps/app_123/jwks"
	if cfg.JWKSURL() != wantJWKS {
		t.Fatalf("JWKSURL() = %q, want %q", cfg.JWKSURL(), wantJWKS)
	}
}

func TestConfigFromEnvDevAuthOnlyExactOne(t *testing.T) {
	tests := []struct {
		name    string
		devAuth string
		want    bool
	}{
		{name: "empty", devAuth: "", want: false},
		{name: "zero", devAuth: "0", want: false},
		{name: "true string", devAuth: "true", want: false},
		{name: "exact one", devAuth: "1", want: true},
		{name: "padded one", devAuth: " 1 ", want: true},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Setenv("AUTH_API_URL", "https://auth.example.com")
			t.Setenv("AUTH_APP_ID", "app_123")
			t.Setenv("SHIPYARD_DEV_AUTH", tt.devAuth)

			cfg := auth.ConfigFromEnv()
			if cfg.DevAuth != tt.want {
				t.Fatalf("DevAuth = %v, want %v", cfg.DevAuth, tt.want)
			}
		})
	}
}

func TestConfigCustomJWKSURLOverride(t *testing.T) {
	cfg := auth.Config{
		AuthAPIURL:    "https://auth.example.com",
		AuthAppID:     "app_123",
		CustomJWKSURL: "http://127.0.0.1:9/custom-jwks",
	}
	if got := cfg.JWKSURL(); got != "http://127.0.0.1:9/custom-jwks" {
		t.Fatalf("JWKSURL() = %q, want custom override", got)
	}
	if cfg.DevMode() {
		t.Fatal("DevMode() = true, want false when CustomJWKSURL is set")
	}

	cfg.CustomJWKSURL = "  http://127.0.0.1:9/padded  "
	if got := cfg.JWKSURL(); got != "http://127.0.0.1:9/padded" {
		t.Fatalf("JWKSURL() = %q, want trimmed custom URL", got)
	}

	cfg.CustomJWKSURL = "   "
	wantDerived := "https://auth.example.com/api/v1/apps/app_123/jwks"
	if got := cfg.JWKSURL(); got != wantDerived {
		t.Fatalf("JWKSURL() = %q, want derived %q when CustomJWKSURL is blank", got, wantDerived)
	}
}

func TestConfigDevModeEdgeCases(t *testing.T) {
	tests := []struct {
		name    string
		cfg     auth.Config
		wantDev bool
		wantURL string
	}{
		{
			name:    "missing api url only",
			cfg:     auth.Config{AuthAppID: "app_123"},
			wantDev: true,
			wantURL: "",
		},
		{
			name:    "missing app id only",
			cfg:     auth.Config{AuthAPIURL: "https://auth.example.com"},
			wantDev: true,
			wantURL: "",
		},
		{
			name:    "whitespace-only env-like fields",
			cfg:     auth.Config{AuthAPIURL: "  ", AuthAppID: "\t"},
			wantDev: true,
			wantURL: "",
		},
		{
			name: "custom jwks without auth env exits dev",
			cfg: auth.Config{
				CustomJWKSURL: "http://127.0.0.1:9/jwks",
			},
			wantDev: false,
			wantURL: "http://127.0.0.1:9/jwks",
		},
		{
			name: "dev auth with full production config",
			cfg: auth.Config{
				AuthAPIURL: "https://auth.example.com",
				AuthAppID:  "app_123",
				DevAuth:    true,
			},
			wantDev: true,
			wantURL: "https://auth.example.com/api/v1/apps/app_123/jwks",
		},
		{
			name: "production config",
			cfg: auth.Config{
				AuthAPIURL: "https://auth.example.com",
				AuthAppID:  "app_123",
			},
			wantDev: false,
			wantURL: "https://auth.example.com/api/v1/apps/app_123/jwks",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := tt.cfg.DevMode(); got != tt.wantDev {
				t.Fatalf("DevMode() = %v, want %v", got, tt.wantDev)
			}
			if got := tt.cfg.JWKSURL(); got != tt.wantURL {
				t.Fatalf("JWKSURL() = %q, want %q", got, tt.wantURL)
			}
		})
	}
}

func TestJWKSURLWhitespaceAndSlash(t *testing.T) {
	tests := []struct {
		name   string
		apiURL string
		appID  string
		want   string
	}{
		{
			name:   "trims spaces and trailing slash",
			apiURL: "  https://auth.example.com/  ",
			appID:  "  app_123  ",
			want:   "https://auth.example.com/api/v1/apps/app_123/jwks",
		},
		{
			name:   "whitespace-only api url",
			apiURL: "   ",
			appID:  "app_123",
			want:   "",
		},
		{
			name:   "whitespace-only app id",
			apiURL: "https://auth.example.com",
			appID:  "  ",
			want:   "",
		},
		{
			name:   "multiple trailing slashes",
			apiURL: "https://auth.example.com///",
			appID:  "app_123",
			want:   "https://auth.example.com/api/v1/apps/app_123/jwks",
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
