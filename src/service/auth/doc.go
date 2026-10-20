// Package auth validates AuthService JWTs via JWKS and attaches identity to requests.
//
// # Environment variables
//
// Control-plane auth reads only these environment variables (via ConfigFromEnv):
//
//   - AUTH_API_URL — Base URL of the AuthService API (scheme + host, optional port).
//     Do not include a trailing path. Example: https://auth.example.com
//   - AUTH_APP_ID — Publishable AuthService app id. Tokens must present this value
//     as JWT aud. Used to build the JWKS path segment.
//   - SHIPYARD_DEV_AUTH — When set to exactly "1" (after TrimSpace), forces DevMode
//     even if AUTH_API_URL and AUTH_APP_ID are present. Any other value (including
//     empty, "0", "true") leaves DevAuth false.
//
// All three values are TrimSpace'd on load. Surrounding whitespace does not count
// as a configured value.
//
// There is no AUTH_JWKS_URL (or similar) env var. Tests and local stubs may set
// Config.CustomJWKSURL in code to override the derived JWKS endpoint.
//
// # JWKS URL
//
// Production JWKS endpoint (AuthService app-scoped pattern):
//
//	{AUTH_API_URL}/api/v1/apps/{AUTH_APP_ID}/jwks
//
// Tokens are verified RS256 against that JWKS with cached keys (~15m refresh).
// Issuer and audience checks use AUTH_API_URL (iss) and AUTH_APP_ID (aud).
//
// # Dev mode
//
// DevMode is on when:
//
//  1. SHIPYARD_DEV_AUTH=1, or
//  2. The effective JWKS URL is empty (AUTH_API_URL or AUTH_APP_ID missing/blank,
//     and CustomJWKSURL unset).
//
// In DevMode the verifier accepts Bearer "dev" and unauthenticated requests as
// DevUser. Tenancy scopes by JWT sub (OwnerSub) and aud (AppAud); there is no
// tenant_id claim requirement.
package auth
