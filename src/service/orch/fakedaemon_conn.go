package orch

import (
	"context"
	"sync"

	"github.com/ayushdevani01/shipyard/src/service/stream"
)

// FakeDaemonConn is a test double for DaemonConn with configurable provider failures.
type FakeDaemonConn struct {
	mu            sync.Mutex
	FailProviders map[string]error
	Attempts      []string
	AbortReasons  []string
	// If BlockUntilAbort is set, SendPrompt waits until Abort is called (or ctx done).
	BlockUntilAbort bool
	abortCh         chan struct{}
}

func (f *FakeDaemonConn) Health(context.Context) error { return nil }

func (f *FakeDaemonConn) Close() error { return nil }

func (f *FakeDaemonConn) SendPrompt(ctx context.Context, req PromptInput, publish func(stream.Event)) error {
	f.mu.Lock()
	f.Attempts = append(f.Attempts, req.Provider)
	err := f.FailProviders[req.Provider]
	block := f.BlockUntilAbort
	if block && f.abortCh == nil {
		f.abortCh = make(chan struct{})
	}
	abortCh := f.abortCh
	f.mu.Unlock()
	if err != nil {
		return err
	}
	if block {
		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-abortCh:
			if publish != nil {
				publish(stream.NewEvent(stream.EventSessionState, map[string]string{
					"state": "done",
				}, 0))
			}
			return ctx.Err()
		}
	}
	if publish != nil {
		publish(stream.NewEvent(stream.EventBuildLog, map[string]string{
			"text": "ok",
		}, 0))
		publish(stream.NewEvent(stream.EventSessionState, map[string]string{
			"state": "done",
		}, 0))
	}
	return nil
}

func (f *FakeDaemonConn) Abort(_ context.Context, reason string) error {
	f.mu.Lock()
	f.AbortReasons = append(f.AbortReasons, reason)
	if f.abortCh == nil {
		f.abortCh = make(chan struct{})
	}
	ch := f.abortCh
	f.mu.Unlock()
	select {
	case <-ch:
	default:
		close(ch)
	}
	return nil
}

func (f *FakeDaemonConn) AttemptedProviders() []string {
	f.mu.Lock()
	defer f.mu.Unlock()
	return append([]string(nil), f.Attempts...)
}

func (f *FakeDaemonConn) AbortedReasons() []string {
	f.mu.Lock()
	defer f.mu.Unlock()
	return append([]string(nil), f.AbortReasons...)
}

// SetDaemonConn replaces the daemon connection for a project (tests only).
func (o *Orchestrator) SetDaemonConn(projectID string, conn DaemonConn) {
	o.daemonMu.Lock()
	defer o.daemonMu.Unlock()
	if old, ok := o.daemons[projectID]; ok {
		_ = old.Close()
	}
	o.daemons[projectID] = conn
}
