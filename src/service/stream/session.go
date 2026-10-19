package stream

import (
	"sync"
	"time"
)

type sessionStream struct {
	mu      sync.Mutex
	flushMu sync.Mutex // serialize flushes so ticker+Flush cannot exceed maxPerFlush

	writers      map[Writer]struct{}
	pending      []Event
	pendingBytes int

	dropping       bool
	truncatedQueued bool

	flushInterval  time.Duration
	maxPerFlush    int
	maxBufferBytes int
	ringCapacity   int
	now            func() time.Time

	stopCh chan struct{}
	done   chan struct{}
}

func newSessionStream(flushInterval time.Duration, maxPerFlush, maxBufferBytes, ringCapacity int, now func() time.Time) *sessionStream {
	if flushInterval <= 0 {
		flushInterval = defaultFlushInterval
	}
	if maxPerFlush <= 0 {
		maxPerFlush = defaultMaxPerFlush
	}
	s := &sessionStream{
		writers:        make(map[Writer]struct{}),
		flushInterval:  flushInterval,
		maxPerFlush:    maxPerFlush,
		maxBufferBytes: maxBufferBytes,
		ringCapacity:   ringCapacity,
		now:            now,
		stopCh:         make(chan struct{}),
		done:           make(chan struct{}),
	}
	go s.run()
	return s
}

func (s *sessionStream) subscribe(w Writer) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.writers[w] = struct{}{}
}

func (s *sessionStream) unsubscribe(w Writer) {
	s.mu.Lock()
	defer s.mu.Unlock()
	delete(s.writers, w)
}

func (s *sessionStream) subscriberCount() int {
	s.mu.Lock()
	defer s.mu.Unlock()
	return len(s.writers)
}

func (s *sessionStream) stop() {
	select {
	case <-s.stopCh:
	default:
		close(s.stopCh)
	}
	<-s.done
}

func (s *sessionStream) publish(evt Event) error {
	s.mu.Lock()
	defer s.mu.Unlock()

	if s.dropping {
		return nil
	}

	size := evt.encodedSize()
	if s.pendingBytes+size > s.maxBufferBytes {
		s.enterDropModeLocked()
		return nil
	}

	s.enqueueLocked(evt)

	for len(s.pending) > s.ringCapacity {
		s.dropOldestLocked()
	}
	return nil
}

func (s *sessionStream) enterDropModeLocked() {
	if s.dropping {
		return
	}
	s.dropping = true
	if !s.truncatedQueued {
		// Prepend so the next flush window delivers output_truncated promptly
		// (matches AgentEvent.text / WS formatStreamPayload consumers).
		trunc := NewEvent(EventOutputTruncated, map[string]string{
			"text": "buffer_cap_exceeded",
		}, s.now().UnixMilli())
		s.pending = append([]Event{trunc}, s.pending...)
		s.pendingBytes += trunc.encodedSize()
		s.truncatedQueued = true
	}
}

func (s *sessionStream) enqueueLocked(evt Event) {
	s.pending = append(s.pending, evt)
	s.pendingBytes += evt.encodedSize()
}

func (s *sessionStream) dropOldestLocked() {
	if len(s.pending) == 0 {
		return
	}
	// Truncate is prepended on cap exceed; never silently discard it for ring pressure.
	idx := 0
	if s.pending[0].Type == EventOutputTruncated {
		if len(s.pending) == 1 {
			return
		}
		idx = 1
	}
	removed := s.pending[idx]
	s.pending = append(s.pending[:idx], s.pending[idx+1:]...)
	s.pendingBytes -= removed.encodedSize()
	if s.pendingBytes < 0 {
		s.pendingBytes = 0
	}
}

func (s *sessionStream) run() {
	defer close(s.done)
	ticker := time.NewTicker(s.flushInterval)
	defer ticker.Stop()

	for {
		select {
		case <-s.stopCh:
			s.flush()
			return
		case <-ticker.C:
			s.flush()
		}
	}
}

func (s *sessionStream) flush() {
	// One flush at a time: overlapping ticker + Hub.Flush must not emit
	// 2× maxPerFlush into the same ~100ms window.
	s.flushMu.Lock()
	defer s.flushMu.Unlock()

	s.mu.Lock()
	if len(s.pending) == 0 {
		if s.dropping {
			s.dropping = false
			s.truncatedQueued = false
		}
		s.mu.Unlock()
		return
	}

	// Cap emit to ≤ maxPerFlush (default 50) per coalesce window.
	limit := s.maxPerFlush
	if limit <= 0 {
		limit = defaultMaxPerFlush
	}
	if limit > len(s.pending) {
		limit = len(s.pending)
	}
	batch := make([]Event, limit)
	copy(batch, s.pending[:limit])
	s.pending = s.pending[limit:]
	s.pendingBytes = 0
	for _, evt := range s.pending {
		s.pendingBytes += evt.encodedSize()
	}

	writers := s.copyWritersLocked()
	s.mu.Unlock()

	var failed []Writer
	for _, w := range writers {
		for _, evt := range batch {
			if err := w.WriteJSON(evt); err != nil {
				failed = append(failed, w)
				break
			}
		}
	}

	s.mu.Lock()
	for _, w := range failed {
		delete(s.writers, w)
	}
	if len(s.pending) == 0 && s.dropping {
		s.dropping = false
		s.truncatedQueued = false
	}
	s.mu.Unlock()

	for _, w := range failed {
		_ = w.Close()
	}
}

func (s *sessionStream) copyWritersLocked() []Writer {
	out := make([]Writer, 0, len(s.writers))
	for w := range s.writers {
		out = append(out, w)
	}
	return out
}
