package auth

import (
	"os"
	"strings"
)

// Config holds AuthService verification settings.
//
// Env-backed fields are loaded by ConfigFromEnv. CustomJWKSURL is not an env
// var; it is a test/override hook so verifiers can point at a local JWKS server
// without changing AUTH_API_URL / AUTH_APP_ID.
type Config struct {
	AuthAPIURL    string
	AuthAppID     string
	DevAuth       bool
	CustomJWKSURL string
}

// JWKSURL builds the AuthService JWKS endpoint for an app:
//
//	{AUTH_API_URL}/api/v1/apps/{AUTH_APP_ID}/jwks
//
// Trailing slashes and surrounding whitespace on apiURL/appID are stripped.
// Returns "" when either value is empty after trimming (production JWKS
// unavailable → DevMode when DevAuth is also false).
func JWKSURL(apiURL, appID string) string {
	apiURL = strings.TrimRight(strings.TrimSpace(apiURL), "/")
	appID = strings.TrimSpace(appID)
	if apiURL == "" || appID == "" {
		return ""
	}
	return apiURL + "/api/v1/apps/" + appID + "/jwks"
}

// ConfigFromEnv loads auth settings from the environment.
//
// Recognized variables (values are TrimSpace'd):
//
//   - AUTH_API_URL — AuthService API base URL (no path suffix)
//   - AUTH_APP_ID — publishable app id; also used as JWT aud
//   - SHIPYARD_DEV_AUTH — set to "1" to force local/dev auth bypass
//
// CustomJWKSURL is never read from the environment.
func ConfigFromEnv() Config {
	return Config{
		AuthAPIURL: strings.TrimSpace(os.Getenv("AUTH_API_URL")),
		AuthAppID:  strings.TrimSpace(os.Getenv("AUTH_APP_ID")),
		DevAuth:    strings.TrimSpace(os.Getenv("SHIPYARD_DEV_AUTH")) == "1",
	}
}

// JWKSURL returns CustomJWKSURL when set (after TrimSpace), otherwise the
// AuthService-derived endpoint from AuthAPIURL + AuthAppID.
func (c Config) JWKSURL() string {
	if u := strings.TrimSpace(c.CustomJWKSURL); u != "" {
		return u
	}
	return JWKSURL(c.AuthAPIURL, c.AuthAppID)
}

// DevMode is true when SHIPYARD_DEV_AUTH=1 was set (DevAuth) or when no JWKS
// endpoint can be resolved (missing AUTH_API_URL and/or AUTH_APP_ID, and no
// CustomJWKSURL override). In DevMode the verifier accepts Bearer "dev" and
// unauthenticated requests as the local DevUser.
func (c Config) DevMode() bool {
	return c.DevAuth || c.JWKSURL() == ""
}
