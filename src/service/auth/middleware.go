package auth

import (
	"net/http"
	"strings"
)

// Middleware authenticates requests and attaches User to the request context.
// Skips /health and /v1/github/webhook (GitHub signs those separately).
// Tokens may be sent via Authorization Bearer or ?token= (WebSocket browsers
// cannot set custom headers on the upgrade request). Prefer Bearer for HTTP;
// ?token= is a WS compatibility path and may appear in access logs.
func Middleware(v *Verifier) func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			if r.URL.Path == "/health" || r.URL.Path == "/v1/github/webhook" {
				next.ServeHTTP(w, r)
				return
			}

			token := tokenFromRequest(r)
			user, err := v.Verify(r.Context(), token)
			if err != nil {
				http.Error(w, "unauthorized", http.StatusUnauthorized)
				return
			}

			next.ServeHTTP(w, r.WithContext(withUser(r.Context(), user)))
		})
	}
}

// tokenFromRequest extracts a bearer credential from Authorization, or falls
// back to the ?token= query parameter for WebSocket handshakes.
//
// Per RFC 6750 / OAuth 2.1, the "Bearer" scheme is case-insensitive.
// Malformed Authorization values that claim the Bearer scheme (missing space,
// empty credential) return "" and do not fall through to ?token=.
// Non-Bearer Authorization schemes still allow ?token= fallback.
func tokenFromRequest(r *http.Request) string {
	if header := strings.TrimSpace(r.Header.Get("Authorization")); header != "" {
		const scheme = "bearer"
		if len(header) >= len(scheme) && strings.EqualFold(header[:len(scheme)], scheme) {
			rest := header[len(scheme):]
			// credentials = "Bearer" 1*SP token — require a space after the scheme.
			if rest == "" || rest[0] != ' ' {
				return ""
			}
			return strings.TrimSpace(rest)
		}
		// Non-Bearer scheme (e.g. Basic): allow ?token= for WS clients.
	}
	return strings.TrimSpace(r.URL.Query().Get("token"))
}
