package ratelimit

import (
	"net/http"

	"github.com/ayushdevani01/shipyard/src/service/auth"
)

// Middleware rate-limits authenticated requests and returns 429 when over limit.
// /health is skipped. Unauthenticated requests pass through (auth middleware
// should run first).
func Middleware(l Limiter) func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			if r.URL.Path == "/health" {
				next.ServeHTTP(w, r)
				return
			}

			user, ok := auth.UserFromContext(r.Context())
			if !ok {
				next.ServeHTTP(w, r)
				return
			}

			allowed, err := l.Allow(r.Context(), user.Sub, r.URL.Path)
			if err != nil {
				http.Error(w, "rate limit unavailable", http.StatusServiceUnavailable)
				return
			}
			if !allowed {
				http.Error(w, "rate limit exceeded", http.StatusTooManyRequests)
				return
			}

			next.ServeHTTP(w, r)
		})
	}
}
