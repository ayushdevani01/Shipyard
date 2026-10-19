package stream

// PendingLen reports buffered events for a session (tests).
func (h *Hub) PendingLen(sessionID string) int {
	h.mu.Lock()
	s := h.sessions[sessionID]
	h.mu.Unlock()
	if s == nil {
		return 0
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	return len(s.pending)
}

// SubscriberCount reports live writers for a session (tests).
func (h *Hub) SubscriberCount(sessionID string) int {
	h.mu.Lock()
	s := h.sessions[sessionID]
	h.mu.Unlock()
	if s == nil {
		return 0
	}
	return s.subscriberCount()
}

// SpecMaxPerFlush / SpecFlushInterval / SpecMaxBufferBytes expose §7 / §9.22
// backpressure knobs for tests.
const (
	SpecMaxPerFlush    = defaultMaxPerFlush
	SpecFlushInterval  = defaultFlushInterval
	SpecMaxBufferBytes = defaultMaxBufferBytes
)
