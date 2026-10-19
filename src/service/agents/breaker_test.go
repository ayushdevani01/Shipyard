package agents_test

import (
	"testing"
	"time"

	"github.com/ayushdevani01/shipyard/src/service/agents"
)

func TestCircuitBreakerOpensAfterNFailures(t *testing.T) {
	cb := agents.NewCircuitBreaker(3, time.Minute)

	for i := 0; i < 3; i++ {
		if !cb.Allow() {
			t.Fatalf("failure %d: expected allow while closed", i+1)
		}
		cb.RecordFailure()
	}

	if cb.Allow() {
		t.Fatal("expected breaker open after max failures")
	}
	if cb.State() != agents.StateOpen {
		t.Fatalf("state = %q, want open", cb.State())
	}
}

func TestCircuitBreakerHalfOpenAfterCooldown(t *testing.T) {
	cb := agents.NewCircuitBreaker(1, 20*time.Millisecond)

	if !cb.Allow() {
		t.Fatal("expected initial allow")
	}
	cb.RecordFailure()
	if cb.Allow() {
		t.Fatal("expected open immediately after failure")
	}

	time.Sleep(25 * time.Millisecond)

	if !cb.Allow() {
		t.Fatal("expected half-open probe after cooldown")
	}
	if cb.State() != agents.StateHalfOpen {
		t.Fatalf("state = %q, want half-open", cb.State())
	}
}

func TestCircuitBreakerClosesOnSuccessFromHalfOpen(t *testing.T) {
	cb := agents.NewCircuitBreaker(1, 10*time.Millisecond)

	cb.RecordFailure()
	time.Sleep(15 * time.Millisecond)

	if !cb.Allow() {
		t.Fatal("expected half-open allow")
	}
	cb.RecordSuccess()

	if cb.State() != agents.StateClosed {
		t.Fatalf("state = %q, want closed", cb.State())
	}
	if !cb.Allow() {
		t.Fatal("expected allow after closing")
	}
}

func TestCircuitBreakerReopensOnHalfOpenFailure(t *testing.T) {
	cb := agents.NewCircuitBreaker(1, 10*time.Millisecond)

	cb.RecordFailure()
	time.Sleep(15 * time.Millisecond)

	if !cb.Allow() {
		t.Fatal("expected half-open allow")
	}
	cb.RecordFailure()

	if cb.Allow() {
		t.Fatal("expected open after half-open failure")
	}
	if cb.State() != agents.StateOpen {
		t.Fatalf("state = %q, want open", cb.State())
	}
}

func TestCircuitBreakerZeroCooldownStillRejectsWhileOpen(t *testing.T) {
	// cooldown=0 must not make open→half-open immediate (never rejecting).
	cb := agents.NewCircuitBreaker(1, 0)
	cb.RecordFailure()

	if cb.Allow() {
		t.Fatal("expected reject while open; cooldown=0 must use default cooldown")
	}
	if cb.State() != agents.StateOpen {
		t.Fatalf("state = %q, want open", cb.State())
	}
}

func TestCircuitBreakerNegativeCooldownUsesDefault(t *testing.T) {
	cb := agents.NewCircuitBreaker(1, -time.Second)
	cb.RecordFailure()
	if cb.Allow() {
		t.Fatal("expected reject while open; negative cooldown must use default")
	}
}
