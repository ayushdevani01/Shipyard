package agents_test

import (
	"context"
	"errors"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/ayushdevani01/shipyard/src/service/agents"
)

// stubRunner is a test double that counts calls and optionally respects ctx.
type stubRunner struct {
	name  string
	err   error
	calls atomic.Int32

	// If blockUntilCancel is set, Run waits until ctx is done and returns ctx.Err().
	blockUntilCancel bool
	// If delay > 0, Run waits up to delay (or until ctx cancel) before returning err.
	delay time.Duration
}

func (s *stubRunner) Name() string { return s.name }

func (s *stubRunner) Run(ctx context.Context) error {
	s.calls.Add(1)

	if s.blockUntilCancel {
		<-ctx.Done()
		return ctx.Err()
	}

	if s.delay > 0 {
		timer := time.NewTimer(s.delay)
		defer timer.Stop()
		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-timer.C:
		}
	}

	if err := ctx.Err(); err != nil {
		return err
	}
	return s.err
}

func (s *stubRunner) callCount() int { return int(s.calls.Load()) }

func TestRouterUsesPreferredProvider(t *testing.T) {
	preferred := &stubRunner{name: "opencode"}
	fallback := &stubRunner{name: "codex"}

	router := agents.NewRouter(agents.RouterConfig{
		Preferred: "opencode",
		Fallbacks: []string{"codex", "claude"},
	}, map[string]agents.Runner{
		"opencode": preferred,
		"codex":    fallback,
		"claude":   &stubRunner{name: "claude"},
	}, agents.NewCircuitBreaker(2, time.Minute))

	used, err := router.Run(context.Background())
	if err != nil {
		t.Fatalf("Run: %v", err)
	}
	if used != "opencode" {
		t.Fatalf("used %q, want opencode", used)
	}
	if preferred.callCount() != 1 {
		t.Fatalf("preferred calls = %d, want 1", preferred.callCount())
	}
	if fallback.callCount() != 0 {
		t.Fatalf("fallback called %d times, want 0", fallback.callCount())
	}
}

func TestRouterFallsBackWhenPreferredFails(t *testing.T) {
	preferred := &stubRunner{name: "opencode", err: errors.New("opencode down")}
	firstFallback := &stubRunner{name: "codex"}
	secondFallback := &stubRunner{name: "claude"}

	router := agents.NewRouter(agents.RouterConfig{
		Preferred: "opencode",
		Fallbacks: []string{"codex", "claude"},
	}, map[string]agents.Runner{
		"opencode": preferred,
		"codex":    firstFallback,
		"claude":   secondFallback,
	}, agents.NewCircuitBreaker(2, time.Minute))

	used, err := router.Run(context.Background())
	if err != nil {
		t.Fatalf("Run: %v", err)
	}
	if used != "codex" {
		t.Fatalf("used %q, want codex", used)
	}
	if preferred.callCount() != 1 {
		t.Fatalf("preferred calls = %d, want 1", preferred.callCount())
	}
	if firstFallback.callCount() != 1 {
		t.Fatalf("first fallback calls = %d, want 1", firstFallback.callCount())
	}
	if secondFallback.callCount() != 0 {
		t.Fatalf("second fallback called %d times, want 0", secondFallback.callCount())
	}
}

func TestRouterSkipsOpenBreakerAndUsesNextFallback(t *testing.T) {
	preferredBreaker := agents.NewCircuitBreaker(1, time.Hour)
	preferredBreaker.RecordFailure()

	preferred := &stubRunner{name: "opencode"}
	fallback := &stubRunner{name: "codex"}

	router := agents.NewRouter(agents.RouterConfig{
		Preferred: "opencode",
		Fallbacks: []string{"codex", "claude"},
	}, map[string]agents.Runner{
		"opencode": preferred,
		"codex":    fallback,
		"claude":   &stubRunner{name: "claude"},
	}, preferredBreaker)

	used, err := router.Run(context.Background())
	if err != nil {
		t.Fatalf("Run: %v", err)
	}
	if used != "codex" {
		t.Fatalf("used %q, want codex when preferred breaker open", used)
	}
	if preferred.callCount() != 0 {
		t.Fatalf("preferred should be skipped when breaker open, got %d calls", preferred.callCount())
	}
	if fallback.callCount() != 1 {
		t.Fatalf("fallback calls = %d, want 1", fallback.callCount())
	}
}

func TestRouterAutoBreakerStaysOpenForFallback(t *testing.T) {
	// Preferred uses an explicit breaker; fallback must NOT get cooldown=0
	// (which would immediately half-open and never skip).
	preferred := &stubRunner{name: "opencode", err: errors.New("preferred down")}
	fallback := &stubRunner{name: "codex", err: errors.New("codex down")}

	router := agents.NewRouter(agents.RouterConfig{
		Preferred: "opencode",
		Fallbacks: []string{"codex"},
	}, map[string]agents.Runner{
		"opencode": preferred,
		"codex":    fallback,
	}, agents.NewCircuitBreaker(3, time.Hour))

	// Trip the auto-created fallback breaker (inherits maxFailures=3).
	for i := 0; i < 3; i++ {
		_, err := router.Run(context.Background())
		if err == nil {
			t.Fatalf("run %d: expected failure", i+1)
		}
	}
	if fallback.callCount() != 3 {
		t.Fatalf("fallback calls before open = %d, want 3", fallback.callCount())
	}

	// Next run: preferred still closed (only 3 failures on preferred too — wait,
	// preferred also failed 3 times with threshold 3, so BOTH should be open).
	_, err := router.Run(context.Background())
	if err == nil {
		t.Fatal("expected failure when providers are open")
	}
	if preferred.callCount() != 3 {
		t.Fatalf("preferred should stay skipped while open; calls=%d want 3", preferred.callCount())
	}
	if fallback.callCount() != 3 {
		t.Fatalf("fallback auto-breaker must stay open (no cooldown=0 half-open); calls=%d want 3", fallback.callCount())
	}
	if !strings.Contains(err.Error(), "circuit open") {
		t.Fatalf("error = %v, want circuit open", err)
	}
}

func TestRouterCascadingFailuresThroughFullChain(t *testing.T) {
	a := &stubRunner{name: "opencode", err: errors.New("fail-a")}
	b := &stubRunner{name: "codex", err: errors.New("fail-b")}
	c := &stubRunner{name: "claude", err: errors.New("fail-c")}

	aBreaker := agents.NewCircuitBreaker(1, time.Hour)
	bBreaker := agents.NewCircuitBreaker(1, time.Hour)
	cBreaker := agents.NewCircuitBreaker(1, time.Hour)

	router := agents.NewRouter(agents.RouterConfig{
		Preferred: "opencode",
		Fallbacks: []string{"codex", "claude"},
	}, map[string]agents.Runner{
		"opencode": a,
		"codex":    b,
		"claude":   c,
	}, aBreaker)
	router.SetBreaker("codex", bBreaker)
	router.SetBreaker("claude", cBreaker)

	_, err := router.Run(context.Background())
	if err == nil {
		t.Fatal("expected error when full chain fails")
	}
	if !strings.Contains(err.Error(), "all providers failed") {
		t.Fatalf("error = %v, want all providers failed", err)
	}
	for _, part := range []string{"opencode", "codex", "claude"} {
		if !strings.Contains(err.Error(), part) {
			t.Fatalf("error %v missing provider %q", err, part)
		}
	}
	if a.callCount() != 1 || b.callCount() != 1 || c.callCount() != 1 {
		t.Fatalf("call counts a=%d b=%d c=%d, want 1 each", a.callCount(), b.callCount(), c.callCount())
	}
	if aBreaker.State() != agents.StateOpen {
		t.Fatalf("a breaker state = %q, want open", aBreaker.State())
	}
	if bBreaker.State() != agents.StateOpen {
		t.Fatalf("b breaker state = %q, want open", bBreaker.State())
	}
	if cBreaker.State() != agents.StateOpen {
		t.Fatalf("c breaker state = %q, want open", cBreaker.State())
	}

	// Second run: all breakers open → skip runners, still fail.
	_, err = router.Run(context.Background())
	if err == nil {
		t.Fatal("expected error when all breakers open")
	}
	if a.callCount() != 1 || b.callCount() != 1 || c.callCount() != 1 {
		t.Fatalf("open breakers must not invoke runners; counts a=%d b=%d c=%d", a.callCount(), b.callCount(), c.callCount())
	}
	if !strings.Contains(err.Error(), "circuit open") {
		t.Fatalf("error = %v, want circuit open entries", err)
	}
}

func TestRouterSuccessResetsBreaker(t *testing.T) {
	preferred := &stubRunner{name: "opencode", err: errors.New("transient")}
	breaker := agents.NewCircuitBreaker(3, time.Hour)

	router := agents.NewRouter(agents.RouterConfig{
		Preferred: "opencode",
		Fallbacks: []string{"codex"},
	}, map[string]agents.Runner{
		"opencode": preferred,
		"codex":    &stubRunner{name: "codex"},
	}, breaker)

	// Two failures: still closed (threshold 3), failures recorded.
	for i := 0; i < 2; i++ {
		used, err := router.Run(context.Background())
		if err != nil {
			t.Fatalf("run %d: %v", i+1, err)
		}
		if used != "codex" {
			t.Fatalf("run %d used %q, want codex", i+1, used)
		}
	}
	if breaker.State() != agents.StateClosed {
		t.Fatalf("state after 2 failures = %q, want closed", breaker.State())
	}

	preferred.err = nil
	used, err := router.Run(context.Background())
	if err != nil {
		t.Fatalf("success run: %v", err)
	}
	if used != "opencode" {
		t.Fatalf("used %q, want opencode after recovery", used)
	}
	if breaker.State() != agents.StateClosed {
		t.Fatalf("state after success = %q, want closed", breaker.State())
	}

	// Fail twice again — if success did not reset, third historical failure
	// would have opened the breaker already; reset means we still allow.
	preferred.err = errors.New("again")
	for i := 0; i < 2; i++ {
		if !breaker.Allow() {
			t.Fatalf("after success reset, failure %d should still allow", i+1)
		}
		_, _ = router.Run(context.Background())
	}
	if breaker.State() != agents.StateClosed {
		t.Fatalf("state after 2 post-reset failures = %q, want closed (threshold 3)", breaker.State())
	}

	// Third failure opens.
	_, _ = router.Run(context.Background())
	if breaker.State() != agents.StateOpen {
		t.Fatalf("state after 3 post-reset failures = %q, want open", breaker.State())
	}
}

func TestRouterSuccessClosesHalfOpenBreaker(t *testing.T) {
	preferred := &stubRunner{name: "opencode"}
	breaker := agents.NewCircuitBreaker(1, 15*time.Millisecond)
	breaker.RecordFailure()
	if breaker.Allow() {
		t.Fatal("expected open immediately")
	}

	router := agents.NewRouter(agents.RouterConfig{
		Preferred: "opencode",
		Fallbacks: []string{"codex"},
	}, map[string]agents.Runner{
		"opencode": preferred,
		"codex":    &stubRunner{name: "codex"},
	}, breaker)

	time.Sleep(20 * time.Millisecond)

	used, err := router.Run(context.Background())
	if err != nil {
		t.Fatalf("Run: %v", err)
	}
	if used != "opencode" {
		t.Fatalf("used %q, want opencode probe success", used)
	}
	if breaker.State() != agents.StateClosed {
		t.Fatalf("state = %q, want closed after half-open success", breaker.State())
	}
	if preferred.callCount() != 1 {
		t.Fatalf("preferred calls = %d, want 1", preferred.callCount())
	}
}

func TestRouterHalfOpenFailureFallsBackToNext(t *testing.T) {
	// Half-open probe failure must reopen the preferred breaker and continue
	// the fallback chain (unit half-open reopen alone does not cover routing).
	preferred := &stubRunner{name: "opencode", err: errors.New("probe failed")}
	fallback := &stubRunner{name: "codex"}
	breaker := agents.NewCircuitBreaker(1, 15*time.Millisecond)
	breaker.RecordFailure()
	if breaker.Allow() {
		t.Fatal("expected open immediately")
	}

	router := agents.NewRouter(agents.RouterConfig{
		Preferred: "opencode",
		Fallbacks: []string{"codex"},
	}, map[string]agents.Runner{
		"opencode": preferred,
		"codex":    fallback,
	}, breaker)

	time.Sleep(20 * time.Millisecond)

	used, err := router.Run(context.Background())
	if err != nil {
		t.Fatalf("Run: %v", err)
	}
	if used != "codex" {
		t.Fatalf("used %q, want codex after half-open probe failure", used)
	}
	if preferred.callCount() != 1 {
		t.Fatalf("preferred probe calls = %d, want 1", preferred.callCount())
	}
	if fallback.callCount() != 1 {
		t.Fatalf("fallback calls = %d, want 1", fallback.callCount())
	}
	if breaker.State() != agents.StateOpen {
		t.Fatalf("preferred breaker state = %q, want open after half-open failure", breaker.State())
	}

	// Immediate retry must skip preferred (still open) and use fallback again.
	used, err = router.Run(context.Background())
	if err != nil {
		t.Fatalf("second Run: %v", err)
	}
	if used != "codex" {
		t.Fatalf("second used %q, want codex with preferred still open", used)
	}
	if preferred.callCount() != 1 {
		t.Fatalf("preferred must stay skipped while open; calls = %d", preferred.callCount())
	}
	if fallback.callCount() != 2 {
		t.Fatalf("fallback calls = %d, want 2", fallback.callCount())
	}
}

func TestRouterContextCancelMidChain(t *testing.T) {
	preferred := &stubRunner{name: "opencode", blockUntilCancel: true}
	fallback := &stubRunner{name: "codex"}
	breaker := agents.NewCircuitBreaker(1, time.Minute)

	router := agents.NewRouter(agents.RouterConfig{
		Preferred: "opencode",
		Fallbacks: []string{"codex"},
	}, map[string]agents.Runner{
		"opencode": preferred,
		"codex":    fallback,
	}, breaker)

	ctx, cancel := context.WithCancel(context.Background())
	errCh := make(chan error, 1)
	var used string
	go func() {
		var runErr error
		used, runErr = router.Run(ctx)
		errCh <- runErr
	}()

	// Let preferred start blocking on ctx.
	deadline := time.Now().Add(time.Second)
	for preferred.callCount() == 0 && time.Now().Before(deadline) {
		time.Sleep(5 * time.Millisecond)
	}
	if preferred.callCount() == 0 {
		t.Fatal("preferred never started")
	}
	cancel()

	select {
	case err := <-errCh:
		if err == nil {
			t.Fatal("expected error after cancel")
		}
		// Preferred returns ctx.Err(); router must not continue the chain once
		// the context is already cancelled.
		if !strings.Contains(err.Error(), "canceled") && !errors.Is(err, context.Canceled) &&
			!strings.Contains(err.Error(), "all providers failed") {
			t.Fatalf("error = %v, want cancel-related failure", err)
		}
		if used != "" {
			t.Fatalf("used %q, want empty on cancel failure", used)
		}
		if preferred.callCount() != 1 {
			t.Fatalf("preferred calls = %d, want 1", preferred.callCount())
		}
		if fallback.callCount() != 0 {
			t.Fatalf("fallback calls = %d, want 0 (ctx already cancelled)", fallback.callCount())
		}
		if breaker.State() != agents.StateClosed {
			t.Fatalf("breaker state = %q, want closed (cancel must not record failure)", breaker.State())
		}
	case <-time.After(2 * time.Second):
		t.Fatal("Run did not return after cancel")
	}

	// Re-run with a live preferred: breaker should still allow.
	preferred.blockUntilCancel = false
	preferred.err = nil
	used, err := router.Run(context.Background())
	if err != nil {
		t.Fatalf("post-cancel Run: %v", err)
	}
	if used != "opencode" {
		t.Fatalf("used %q after cancel recovery, want opencode", used)
	}
}

func TestRouterDeadlineDoesNotTripBreaker(t *testing.T) {
	preferred := &stubRunner{name: "opencode", blockUntilCancel: true}
	fallback := &stubRunner{name: "codex"}
	breaker := agents.NewCircuitBreaker(1, time.Minute)

	router := agents.NewRouter(agents.RouterConfig{
		Preferred: "opencode",
		Fallbacks: []string{"codex"},
	}, map[string]agents.Runner{
		"opencode": preferred,
		"codex":    fallback,
	}, breaker)

	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Millisecond)
	defer cancel()

	used, err := router.Run(ctx)
	if err == nil {
		t.Fatal("expected deadline error")
	}
	if used != "" {
		t.Fatalf("used %q, want empty", used)
	}
	if fallback.callCount() != 0 {
		t.Fatalf("fallback calls = %d, want 0 after parent deadline", fallback.callCount())
	}
	if breaker.State() != agents.StateClosed {
		t.Fatalf("breaker state = %q, want closed (deadline must not trip)", breaker.State())
	}
}

func TestRouterContextDoneWithGenericErrorDoesNotTripBreaker(t *testing.T) {
	// Provider returns a non-cancel error after the parent ctx is already done;
	// that must not count as a provider fault.
	runner := &genericAfterCancelRunner{
		name:    "opencode",
		err:     errors.New("provider interrupted"),
		release: make(chan struct{}),
	}
	breaker := agents.NewCircuitBreaker(1, time.Minute)

	router := agents.NewRouter(agents.RouterConfig{
		Preferred: "opencode",
		Fallbacks: []string{"codex"},
	}, map[string]agents.Runner{
		"opencode": runner,
		"codex":    &stubRunner{name: "codex"},
	}, breaker)

	ctx, cancel := context.WithCancel(context.Background())
	errCh := make(chan error, 1)
	go func() {
		_, runErr := router.Run(ctx)
		errCh <- runErr
	}()

	deadline := time.Now().Add(time.Second)
	for runner.calls.Load() == 0 && time.Now().Before(deadline) {
		time.Sleep(5 * time.Millisecond)
	}
	if runner.calls.Load() == 0 {
		t.Fatal("preferred never started")
	}
	cancel()
	// Unblock runner so it returns the generic error under a cancelled ctx.
	close(runner.release)

	select {
	case err := <-errCh:
		if err == nil {
			t.Fatal("expected error after cancel")
		}
		if breaker.State() != agents.StateClosed {
			t.Fatalf("breaker state = %q, want closed (ctx-done generic err must not trip)", breaker.State())
		}
	case <-time.After(2 * time.Second):
		t.Fatal("Run did not return after cancel")
	}
}

// genericAfterCancelRunner waits until release is closed, then returns err
// (not ctx.Err()) so the router must treat parent ctx.Done as non-fault.
type genericAfterCancelRunner struct {
	name    string
	err     error
	calls   atomic.Int32
	release chan struct{}
}

func (r *genericAfterCancelRunner) Name() string { return r.name }

func (r *genericAfterCancelRunner) Run(ctx context.Context) error {
	r.calls.Add(1)
	select {
	case <-r.release:
	case <-ctx.Done():
		// Still wait for release so we can return the generic error after cancel.
		<-r.release
	}
	return r.err
}

func TestRouterNilDefaultBreakerUsesSafeCooldown(t *testing.T) {
	preferred := &stubRunner{name: "opencode", err: errors.New("down")}
	fallback := &stubRunner{name: "codex", err: errors.New("down")}

	router := agents.NewRouter(agents.RouterConfig{
		Preferred: "opencode",
		Fallbacks: []string{"codex"},
	}, map[string]agents.Runner{
		"opencode": preferred,
		"codex":    fallback,
	}, nil)

	// Trip both auto-created breakers (default maxFailures=3).
	for i := 0; i < 3; i++ {
		if _, err := router.Run(context.Background()); err == nil {
			t.Fatalf("run %d: expected failure", i+1)
		}
	}
	beforePreferred := preferred.callCount()
	beforeFallback := fallback.callCount()

	_, err := router.Run(context.Background())
	if err == nil {
		t.Fatal("expected failure with open breakers")
	}
	if preferred.callCount() != beforePreferred || fallback.callCount() != beforeFallback {
		t.Fatalf("open auto-breakers must reject; preferred=%d→%d fallback=%d→%d",
			beforePreferred, preferred.callCount(), beforeFallback, fallback.callCount())
	}
	if !strings.Contains(err.Error(), "circuit open") {
		t.Fatalf("error = %v, want circuit open", err)
	}
}

func TestRouterSkipsMissingRunnerCleanly(t *testing.T) {
	fallback := &stubRunner{name: "codex"}

	router := agents.NewRouter(agents.RouterConfig{
		Preferred: "opencode",
		Fallbacks: []string{"missing", "codex"},
	}, map[string]agents.Runner{
		// "opencode" intentionally absent
		"codex": fallback,
	}, agents.NewCircuitBreaker(2, time.Minute))

	used, err := router.Run(context.Background())
	if err != nil {
		t.Fatalf("Run: %v", err)
	}
	if used != "codex" {
		t.Fatalf("used %q, want codex after skipping missing runners", used)
	}
	if fallback.callCount() != 1 {
		t.Fatalf("fallback calls = %d, want 1", fallback.callCount())
	}
}

func TestRouterNoProvidersConfigured(t *testing.T) {
	router := agents.NewRouter(agents.RouterConfig{
		Preferred: "opencode",
		Fallbacks: []string{"codex"},
	}, map[string]agents.Runner{}, agents.NewCircuitBreaker(2, time.Minute))

	_, err := router.Run(context.Background())
	if err == nil {
		t.Fatal("expected error when no runners present")
	}
	if !strings.Contains(err.Error(), "no providers configured") {
		t.Fatalf("error = %v, want no providers configured", err)
	}
}

func TestRouterReturnsErrorWhenAllProvidersFail(t *testing.T) {
	router := agents.NewRouter(agents.RouterConfig{
		Preferred: "opencode",
		Fallbacks: []string{"codex"},
	}, map[string]agents.Runner{
		"opencode": &stubRunner{name: "opencode", err: errors.New("fail1")},
		"codex":    &stubRunner{name: "codex", err: errors.New("fail2")},
	}, agents.NewCircuitBreaker(5, time.Minute))

	_, err := router.Run(context.Background())
	if err == nil {
		t.Fatal("expected error when all providers fail")
	}
}

func TestRouterConcurrentSetBreakerAndRun(t *testing.T) {
	runners := map[string]agents.Runner{}
	for _, name := range []string{"a", "b", "c"} {
		runners[name] = &stubRunner{name: name}
	}

	router := agents.NewRouter(agents.RouterConfig{
		Preferred: "a",
		Fallbacks: []string{"b", "c"},
	}, runners, agents.NewCircuitBreaker(5, time.Minute))

	var wg sync.WaitGroup
	const workers = 32
	wg.Add(workers * 2)

	for i := 0; i < workers; i++ {
		go func(i int) {
			defer wg.Done()
			name := []string{"a", "b", "c"}[i%3]
			router.SetBreaker(name, agents.NewCircuitBreaker(5, time.Minute))
		}(i)

		go func() {
			defer wg.Done()
			_, err := router.Run(context.Background())
			if err != nil {
				t.Errorf("Run: %v", err)
			}
		}()
	}

	wg.Wait()
}
