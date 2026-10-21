package opencode

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"sync"
	"time"
)

// runTurnV2 keeps transport mechanics out of the UI projection. Completion is
// reconciled through REST rather than a fixed delay that can lose the SSE tail.
func (s *activeServer) runTurnV2(ctx context.Context, dir, model, prompt string, emit EmitFunc) error {
	runCtx, cancel := context.WithCancel(ctx)
	defer cancel()
	var emitMu sync.Mutex
	forward := func(kind, text string) error { emitMu.Lock(); defer emitMu.Unlock(); return emit(kind, text) }
	ready := make(chan error, 1)
	done := make(chan struct{})
	terminal := make(chan error, 1)
	projector := newEventProjector(s.session, s.env)
	watch := func(kind, text string) error {
		var envelope NativeEnvelope
		if json.Unmarshal([]byte(text), &envelope) == nil {
			switch envelope.Event.OriginalType {
			case "session.execution.succeeded", "session.execution.failed", "session.execution.interrupted":
				var failure error
				if envelope.Event.OriginalType == "session.execution.failed" {
					failure = fmt.Errorf("OpenCode execution failed: %s", str(object(envelope.Event.Properties["error"])["message"]))
				}
				select {
				case terminal <- failure:
				default:
				}
			}
		}
		return forward(kind, text)
	}
	go func() {
		defer close(done)
		first := true
		for runCtx.Err() == nil {
			var announce chan<- error
			if first {
				announce = ready
			}
			_ = streamEventsProjected(runCtx, s.base, s.client, s.env, s.session, watch, announce, projector)
			first = false
			select {
			case <-runCtx.Done():
				return
			case <-time.After(time.Second):
			}
		}
	}()
	select {
	case err := <-ready:
		if err != nil {
			return err
		}
	case <-ctx.Done():
		return ctx.Err()
	}
	requestDone := make(chan error, 1)
	go func() { requestDone <- sendMessageV2(runCtx, s.base, s.client, s.env, s.session, model, prompt) }()
	var err error
	select {
	case err = <-terminal:
	case err = <-requestDone:
		var upstream *HTTPError
		if errors.As(err, &upstream) && upstream.Status == http.StatusNotFound {
			// Only an absent experimental wait route permits event completion.
			if upstream.Tag == "" {
				select {
				case err = <-terminal:
				case <-ctx.Done():
					err = ctx.Err()
				}
			}
		}
	case <-ctx.Done():
		err = ctx.Err()
	}
	if ctx.Err() != nil {
		_ = abortSession(context.Background(), s.base, s.client, s.env, s.session)
	}
	cancel()
	<-done
	if ctx.Err() != nil {
		return ctx.Err()
	}
	// POST /wait acknowledges idle; REST snapshots include all committed endings
	// even when the live connection was lost or its last frames were delayed.
	snapshot, syncErr := s.snapshot(ctx)
	if syncErr != nil {
		if err != nil {
			return err
		}
		return fmt.Errorf("reconcile native transcript: %w", syncErr)
	}
	if syncErr = emitEnvelopes(forward, []NativeEnvelope{snapshot}); syncErr != nil {
		return syncErr
	}
	return err
}
