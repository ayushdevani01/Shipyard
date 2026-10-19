package agents

import (
	"context"
	"errors"
	"fmt"
	"sync"
	"time"
)

// Runner executes a single provider attempt.
type Runner interface {
	Name() string
	Run(ctx context.Context) error
}

// RouterConfig lists preferred provider and ordered fallbacks.
type RouterConfig struct {
	Preferred string
	Fallbacks []string
}

// Router tries providers in order, respecting per-provider circuit breakers.
type Router struct {
	cfg         RouterConfig
	runners     map[string]Runner
	breakers    map[string]*CircuitBreaker
	maxFailures int
	cooldown    time.Duration
	mu          sync.Mutex
}

// NewRouter wires runners with a shared breaker factory pattern (one breaker per name).
func NewRouter(cfg RouterConfig, runners map[string]Runner, defaultBreaker *CircuitBreaker) *Router {
	maxFailures := defaultMaxFailures
	cooldown := defaultCooldown
	breakers := map[string]*CircuitBreaker{}
	if defaultBreaker != nil {
		maxFailures = defaultBreaker.maxFailures
		cooldown = defaultBreaker.cooldown
		breakers[cfg.Preferred] = defaultBreaker
	}
	if maxFailures < 1 {
		maxFailures = defaultMaxFailures
	}
	// Mirror NewCircuitBreaker: cooldown <= 0 must not stick auto-breakers in
	// a never-rejecting open→half-open loop.
	if cooldown <= 0 {
		cooldown = defaultCooldown
	}
	return &Router{
		cfg:         cfg,
		runners:     runners,
		breakers:    breakers,
		maxFailures: maxFailures,
		cooldown:    cooldown,
	}
}

// SetBreaker assigns a breaker for a provider name.
func (r *Router) SetBreaker(name string, cb *CircuitBreaker) {
	r.mu.Lock()
	defer r.mu.Unlock()
	if r.breakers == nil {
		r.breakers = map[string]*CircuitBreaker{}
	}
	r.breakers[name] = cb
}

func (r *Router) breakerFor(name string) *CircuitBreaker {
	r.mu.Lock()
	defer r.mu.Unlock()
	if cb, ok := r.breakers[name]; ok {
		return cb
	}
	maxFailures := r.maxFailures
	if maxFailures < 1 {
		maxFailures = defaultMaxFailures
	}
	cooldown := r.cooldown
	if cooldown <= 0 {
		cooldown = defaultCooldown
	}
	cb := NewCircuitBreaker(maxFailures, cooldown)
	r.breakers[name] = cb
	return cb
}

func isContextAbort(ctx context.Context, err error) bool {
	if ctx.Err() != nil {
		return true
	}
	return errors.Is(err, context.Canceled) || errors.Is(err, context.DeadlineExceeded)
}

// Run executes the first available provider in the chain.
func (r *Router) Run(ctx context.Context) (string, error) {
	order := append([]string{r.cfg.Preferred}, r.cfg.Fallbacks...)

	var errs []error
	for _, name := range order {
		if err := ctx.Err(); err != nil {
			if len(errs) == 0 {
				return "", err
			}
			return "", fmt.Errorf("all providers failed: %v", append(errs, err))
		}

		runner, ok := r.runners[name]
		if !ok {
			continue
		}

		cb := r.breakerFor(name)
		if !cb.Allow() {
			errs = append(errs, fmt.Errorf("%s: circuit open", name))
			continue
		}

		err := runner.Run(ctx)
		if err != nil {
			// Context cancellation/deadline is not a provider fault — never trip
			// the breaker. If the parent ctx is done, stop the chain; otherwise
			// (runner returned a cancel/deadline with a live parent) try next.
			if isContextAbort(ctx, err) {
				errs = append(errs, fmt.Errorf("%s: %w", name, err))
				if ctx.Err() != nil {
					return "", fmt.Errorf("all providers failed: %v", errs)
				}
				continue
			}
			cb.RecordFailure()
			errs = append(errs, fmt.Errorf("%s: %w", name, err))
			continue
		}

		cb.RecordSuccess()
		return name, nil
	}

	if len(errs) == 0 {
		return "", fmt.Errorf("no providers configured")
	}
	return "", fmt.Errorf("all providers failed: %v", errs)
}
