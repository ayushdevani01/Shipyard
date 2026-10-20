package ratelimit_test

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/ayushdevani01/shipyard/src/service/auth"
	"github.com/ayushdevani01/shipyard/src/service/ratelimit"
)

type stubLimiter struct {
	allowed map[string]bool
	calls   []struct{ sub, route string }
}

func (s *stubLimiter) Allow(_ context.Context, sub, route string) (bool, error) {
	s.calls = append(s.calls, struct{ sub, route string }{sub, route})
	if s.allowed == nil {
		return true, nil
	}
	key := sub + "|" + route
	allowed, ok := s.allowed[key]
	if !ok {
		return true, nil
	}
	return allowed, nil
}

func devAuthHandler(t *testing.T, next http.Handler) http.Handler {
	t.Helper()

	v, err := auth.NewVerifier(context.Background(), auth.Config{DevAuth: true})
	if err != nil {
		t.Fatalf("NewVerifier: %v", err)
	}
	t.Cleanup(func() { _ = v.Close() })
	return auth.Middleware(v)(next)
}

func TestMiddlewareAllowsRequest(t *testing.T) {
	stub := &stubLimiter{}
	handler := devAuthHandler(t, ratelimit.Middleware(stub)(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write([]byte("ok"))
	})))

	req := httptest.NewRequest(http.MethodGet, "/api/projects", nil)
	rr := httptest.NewRecorder()
	handler.ServeHTTP(rr, req)

	if rr.Code != http.StatusOK {
		t.Fatalf("status = %d, want 200", rr.Code)
	}
	if len(stub.calls) != 1 || stub.calls[0].sub != auth.DevUser.Sub || stub.calls[0].route != "/api/projects" {
		t.Fatalf("calls = %+v, want sub=%s route=/api/projects", stub.calls, auth.DevUser.Sub)
	}
}

func TestMiddlewareReturns429WhenLimited(t *testing.T) {
	stub := &stubLimiter{
		allowed: map[string]bool{auth.DevUser.Sub + "|/api/projects": false},
	}
	handler := devAuthHandler(t, ratelimit.Middleware(stub)(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusOK)
	})))

	req := httptest.NewRequest(http.MethodGet, "/api/projects", nil)
	rr := httptest.NewRecorder()
	handler.ServeHTTP(rr, req)

	if rr.Code != http.StatusTooManyRequests {
		t.Fatalf("status = %d, want 429", rr.Code)
	}
	if !strings.Contains(rr.Body.String(), "rate limit") {
		t.Fatalf("body = %q, want rate limit message", rr.Body.String())
	}
}

func TestMiddlewareSkipsHealth(t *testing.T) {
	stub := &stubLimiter{allowed: map[string]bool{"|/health": false}}
	handler := ratelimit.Middleware(stub)(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusOK)
	}))

	req := httptest.NewRequest(http.MethodGet, "/health", nil)
	rr := httptest.NewRecorder()
	handler.ServeHTTP(rr, req)

	if rr.Code != http.StatusOK {
		t.Fatalf("status = %d, want 200", rr.Code)
	}
	if len(stub.calls) != 0 {
		t.Fatalf("expected no limiter calls for /health, got %+v", stub.calls)
	}
}

func TestMiddlewareSkipsWhenNoUser(t *testing.T) {
	stub := &stubLimiter{allowed: map[string]bool{"|/api/x": false}}
	handler := ratelimit.Middleware(stub)(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusOK)
	}))

	req := httptest.NewRequest(http.MethodGet, "/api/x", nil)
	rr := httptest.NewRecorder()
	handler.ServeHTTP(rr, req)

	if rr.Code != http.StatusOK {
		t.Fatalf("status = %d, want 200 without auth user", rr.Code)
	}
	if len(stub.calls) != 0 {
		t.Fatalf("expected no limiter calls without user, got %+v", stub.calls)
	}
}

func TestMiddlewareIntegrationWithMemoryLimiter(t *testing.T) {
	lim := ratelimit.NewMemory(ratelimit.Config{Limit: 1, Window: time.Minute})
	handler := devAuthHandler(t, ratelimit.Middleware(lim)(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusOK)
	})))

	req := httptest.NewRequest(http.MethodGet, "/api/run", nil)

	rr1 := httptest.NewRecorder()
	handler.ServeHTTP(rr1, req)
	if rr1.Code != http.StatusOK {
		t.Fatalf("first status = %d, want 200", rr1.Code)
	}

	rr2 := httptest.NewRecorder()
	handler.ServeHTTP(rr2, req)
	if rr2.Code != http.StatusTooManyRequests {
		t.Fatalf("second status = %d, want 429", rr2.Code)
	}
}
