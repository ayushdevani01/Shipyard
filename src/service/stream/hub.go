package stream

import (
	"sync"
	"time"
)

const (
	// §9.22 / feature-matrix: emit ≤50 lines per 100ms coalesce window.
	defaultFlushInterval  = 100 * time.Millisecond // C8: flush cadence
	defaultMaxPerFlush    = 50                      // C6: per-window emit cap
	defaultMaxBufferBytes = 5 << 20                 // C7: 5MiB hard cap → output_truncated
	defaultRingCapacity   = 1024
)

// Hub multiplexes session-scoped event streams with backpressure.
type Hub struct {
	mu       sync.Mutex
	sessions map[string]*sessionStream

	flushInterval  time.Duration
	maxPerFlush    int
	maxBufferBytes int
	ringCapacity   int
	now            func() time.Time
}

type HubOption func(*Hub)

func WithFlushInterval(d time.Duration) HubOption {
	return func(h *Hub) { h.flushInterval = d }
}

func WithMaxPerFlush(n int) HubOption {
	return func(h *Hub) { h.maxPerFlush = n }
}

func WithMaxBufferBytes(n int) HubOption {
	return func(h *Hub) { h.maxBufferBytes = n }
}

func WithRingCapacity(n int) HubOption {
	return func(h *Hub) { h.ringCapacity = n }
}

func NewHub(opts ...HubOption) *Hub {
	h := &Hub{
		sessions:       make(map[string]*sessionStream),
		flushInterval:  defaultFlushInterval,
		maxPerFlush:    defaultMaxPerFlush,
		maxBufferBytes: defaultMaxBufferBytes,
		ringCapacity:   defaultRingCapacity,
		now:            time.Now,
	}
	for _, opt := range opts {
		opt(h)
	}
	// Non-positive interval would panic in time.NewTicker and stall coalescing.
	if h.flushInterval <= 0 {
		h.flushInterval = defaultFlushInterval
	}
	// Non-positive maxPerFlush would drain the whole pending buffer per tick
	// and violate ≤50 lines / 100ms backpressure.
	if h.maxPerFlush <= 0 {
		h.maxPerFlush = defaultMaxPerFlush
	}
	// Non-positive maxBufferBytes disables the 5MiB hard cap → output_truncated.
	if h.maxBufferBytes <= 0 {
		h.maxBufferBytes = defaultMaxBufferBytes
	}
	return h
}

func (h *Hub) Subscribe(sessionID string, w Writer) {
	h.mu.Lock()
	defer h.mu.Unlock()
	s := h.sessions[sessionID]
	if s == nil {
		s = newSessionStream(h.flushInterval, h.maxPerFlush, h.maxBufferBytes, h.ringCapacity, h.now)
		h.sessions[sessionID] = s
	}
	s.subscribe(w)
}

func (h *Hub) Unsubscribe(sessionID string, w Writer) {
	h.mu.Lock()
	defer h.mu.Unlock()
	s := h.sessions[sessionID]
	if s == nil {
		return
	}
	s.unsubscribe(w)
	if s.subscriberCount() == 0 {
		s.stop()
		delete(h.sessions, sessionID)
	}
}

func (h *Hub) Publish(sessionID string, evt Event) error {
	if evt.TS == 0 {
		evt.TS = h.now().UnixMilli()
	}

	h.mu.Lock()
	s := h.sessions[sessionID]
	if s == nil {
		s = newSessionStream(h.flushInterval, h.maxPerFlush, h.maxBufferBytes, h.ringCapacity, h.now)
		h.sessions[sessionID] = s
	}
	h.mu.Unlock()

	return s.publish(evt)
}

// Flush drains buffered events for a session immediately (tests / shutdown helpers).
func (h *Hub) Flush(sessionID string) {
	h.mu.Lock()
	s := h.sessions[sessionID]
	h.mu.Unlock()
	if s != nil {
		s.flush()
	}
}
