package stream_test

import (
	"encoding/json"
	"errors"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/ayushdevani01/shipyard/src/service/stream"
)

type recordingWriter struct {
	mu     sync.Mutex
	events []stream.Event
	notify chan struct{}
}

func newRecordingWriter() *recordingWriter {
	return &recordingWriter{notify: make(chan struct{}, 64)}
}

func (w *recordingWriter) WriteJSON(v any) error {
	evt, ok := v.(stream.Event)
	if !ok {
		b, err := json.Marshal(v)
		if err != nil {
			return err
		}
		if err := json.Unmarshal(b, &evt); err != nil {
			return err
		}
	}
	w.mu.Lock()
	w.events = append(w.events, evt)
	w.mu.Unlock()
	select {
	case w.notify <- struct{}{}:
	default:
	}
	return nil
}

func (w *recordingWriter) Close() error { return nil }

func (w *recordingWriter) snapshot() []stream.Event {
	w.mu.Lock()
	defer w.mu.Unlock()
	out := make([]stream.Event, len(w.events))
	copy(out, w.events)
	return out
}

func (w *recordingWriter) waitFor(count int, timeout time.Duration) []stream.Event {
	deadline := time.Now().Add(timeout)
	for {
		events := w.snapshot()
		if len(events) >= count {
			return events
		}
		remaining := time.Until(deadline)
		if remaining <= 0 {
			return events
		}
		select {
		case <-w.notify:
		case <-time.After(remaining):
			return w.snapshot()
		}
	}
}

func TestPublishDeliveredToSubscriber(t *testing.T) {
	hub := stream.NewHub()
	w := newRecordingWriter()
	hub.Subscribe("sess-1", w)
	defer hub.Unsubscribe("sess-1", w)

	evt := stream.NewEvent(stream.EventBuildLog, map[string]string{"line": "hello"}, time.Now().UnixMilli())
	if err := hub.Publish("sess-1", evt); err != nil {
		t.Fatalf("Publish: %v", err)
	}

	got := w.waitFor(1, 500*time.Millisecond)
	if len(got) != 1 {
		t.Fatalf("got %d events, want 1", len(got))
	}
	if got[0].Type != stream.EventBuildLog {
		t.Fatalf("type = %q, want %q", got[0].Type, stream.EventBuildLog)
	}
}

func TestIdleFlushUnderFiftyOnInterval(t *testing.T) {
	// §9.22 coalesce: buffered lines must flush on the 100ms cadence even when <50.
	hub := stream.NewHub() // defaultFlushInterval=100ms, maxPerFlush=50
	w := newRecordingWriter()
	hub.Subscribe("sess-idle", w)
	defer hub.Unsubscribe("sess-idle", w)

	const n = 7
	ts := time.Now().UnixMilli()
	for i := 0; i < n; i++ {
		evt := stream.NewEvent(stream.EventAppStdout, map[string]int{"n": i}, ts)
		if err := hub.Publish("sess-idle", evt); err != nil {
			t.Fatalf("Publish %d: %v", i, err)
		}
	}

	early := w.waitFor(n, 20*time.Millisecond)
	if len(early) >= n {
		t.Fatalf("flushed %d events before coalesce window; want delay toward 100ms", len(early))
	}

	got := w.waitFor(n, 250*time.Millisecond)
	if len(got) != n {
		t.Fatalf("idle flush got %d events, want %d within ~100ms cadence", len(got), n)
	}
}

func TestNonPositiveFlushIntervalFallsBackToDefault(t *testing.T) {
	hub := stream.NewHub(stream.WithFlushInterval(0))
	w := newRecordingWriter()
	hub.Subscribe("sess-zero-interval", w)
	defer hub.Unsubscribe("sess-zero-interval", w)

	evt := stream.NewEvent(stream.EventBuildLog, map[string]string{"line": "ok"}, time.Now().UnixMilli())
	if err := hub.Publish("sess-zero-interval", evt); err != nil {
		t.Fatalf("Publish: %v", err)
	}

	got := w.waitFor(1, 250*time.Millisecond)
	if len(got) != 1 {
		t.Fatalf("got %d events after WithFlushInterval(0), want 1 (default 100ms ticker)", len(got))
	}
}

func TestSpecThrottleConstants(t *testing.T) {
	if stream.SpecMaxPerFlush != 50 {
		t.Fatalf("SpecMaxPerFlush = %d, want 50", stream.SpecMaxPerFlush)
	}
	if stream.SpecFlushInterval != 100*time.Millisecond {
		t.Fatalf("SpecFlushInterval = %v, want 100ms", stream.SpecFlushInterval)
	}
	if stream.SpecMaxBufferBytes != 5<<20 {
		t.Fatalf("SpecMaxBufferBytes = %d, want 5MiB", stream.SpecMaxBufferBytes)
	}
}

func TestThrottleMaxFiftyPerWindow(t *testing.T) {
	hub := stream.NewHub(
		stream.WithFlushInterval(100*time.Millisecond),
		stream.WithMaxPerFlush(50),
	)
	w := newRecordingWriter()
	hub.Subscribe("sess-throttle", w)
	defer hub.Unsubscribe("sess-throttle", w)

	const total = 150
	ts := time.Now().UnixMilli()
	for i := 0; i < total; i++ {
		evt := stream.NewEvent(stream.EventAppStdout, map[string]int{"n": i}, ts)
		if err := hub.Publish("sess-throttle", evt); err != nil {
			t.Fatalf("Publish %d: %v", i, err)
		}
	}

	afterFirstWindow := w.waitFor(50, 250*time.Millisecond)
	if len(afterFirstWindow) > 50 {
		t.Fatalf("after first 100ms window got %d events, want <= 50", len(afterFirstWindow))
	}

	afterSecondWindow := w.waitFor(100, 350*time.Millisecond)
	if len(afterSecondWindow) > 100 {
		t.Fatalf("after two windows got %d events, want <= 100", len(afterSecondWindow))
	}

	final := w.waitFor(total, 2*time.Second)
	if len(final) != total {
		t.Fatalf("final count = %d, want %d", len(final), total)
	}
}

func TestDefaultHubThrottlesFiftyPerWindow(t *testing.T) {
	hub := stream.NewHub() // defaults: 50 / 100ms
	w := newRecordingWriter()
	hub.Subscribe("sess-defaults", w)
	defer hub.Unsubscribe("sess-defaults", w)

	const total = 120
	ts := time.Now().UnixMilli()
	for i := 0; i < total; i++ {
		_ = hub.Publish("sess-defaults", stream.NewEvent(stream.EventAppStdout, map[string]int{"n": i}, ts))
	}

	afterFirst := w.waitFor(50, 250*time.Millisecond)
	if len(afterFirst) > 50 {
		t.Fatalf("default hub first window got %d, want <= 50", len(afterFirst))
	}
}

func TestNonPositiveMaxPerFlushFallsBackToFifty(t *testing.T) {
	hub := stream.NewHub(
		stream.WithFlushInterval(100*time.Millisecond),
		stream.WithMaxPerFlush(0), // must not drain-all
	)
	w := newRecordingWriter()
	hub.Subscribe("sess-zero-cap", w)
	defer hub.Unsubscribe("sess-zero-cap", w)

	const total = 120
	ts := time.Now().UnixMilli()
	for i := 0; i < total; i++ {
		_ = hub.Publish("sess-zero-cap", stream.NewEvent(stream.EventAppStdout, map[string]int{"n": i}, ts))
	}

	afterFirst := w.waitFor(50, 250*time.Millisecond)
	if len(afterFirst) > 50 {
		t.Fatalf("WithMaxPerFlush(0) first window got %d, want <= 50 (default)", len(afterFirst))
	}
}

func TestNonPositiveMaxBufferBytesFallsBackToFiveMiB(t *testing.T) {
	hub := stream.NewHub(
		stream.WithFlushInterval(time.Hour),
		stream.WithMaxPerFlush(50),
		stream.WithMaxBufferBytes(0), // must not disable hard cap
		stream.WithRingCapacity(10_000),
	)
	w := newRecordingWriter()
	hub.Subscribe("sess-zero-bytes", w)
	defer hub.Unsubscribe("sess-zero-bytes", w)

	chunk := make([]byte, 512*1024)
	for i := range chunk {
		chunk[i] = 'z'
	}
	ts := time.Now().UnixMilli()
	for i := 0; i < 16; i++ {
		_ = hub.Publish("sess-zero-bytes", stream.NewEvent(stream.EventBuildLog, map[string]string{"blob": string(chunk)}, ts))
	}
	hub.Flush("sess-zero-bytes")
	got := w.snapshot()
	if len(got) == 0 || got[0].Type != stream.EventOutputTruncated {
		t.Fatalf("WithMaxBufferBytes(0) expected output_truncated at default 5MiB, got %#v", got)
	}
}

func TestSlowWriterPendingStaysRingBounded(t *testing.T) {
	const ring = 8
	hub := stream.NewHub(
		stream.WithFlushInterval(20*time.Millisecond),
		stream.WithMaxPerFlush(2),
		stream.WithRingCapacity(ring),
		stream.WithMaxBufferBytes(10*1024*1024),
	)

	gate := make(chan struct{})
	slow := &blockingWriter{gate: gate, notify: make(chan struct{}, 64)}
	hub.Subscribe("sess-slow", slow)
	defer hub.Unsubscribe("sess-slow", slow)

	ts := time.Now().UnixMilli()
	for i := 0; i < 200; i++ {
		_ = hub.Publish("sess-slow", stream.NewEvent(stream.EventAppStdout, map[string]int{"n": i}, ts))
	}

	// Allow the first flush to start (and block on WriteJSON), then keep publishing.
	time.Sleep(40 * time.Millisecond)
	for i := 0; i < 50; i++ {
		_ = hub.Publish("sess-slow", stream.NewEvent(stream.EventAppStdout, map[string]int{"n": 1000 + i}, ts))
		if n := hub.PendingLen("sess-slow"); n > ring {
			t.Fatalf("pending len %d exceeded ring capacity %d while writer blocked", n, ring)
		}
	}

	close(gate) // unblock slow writer
	// Failed/slow path may drop the writer after write errors; either way pending stays bounded.
	deadline := time.Now().Add(2 * time.Second)
	for time.Now().Before(deadline) {
		if hub.PendingLen("sess-slow") <= ring {
			break
		}
		time.Sleep(10 * time.Millisecond)
	}
	if n := hub.PendingLen("sess-slow"); n > ring {
		t.Fatalf("pending len %d still above ring %d after unblock", n, ring)
	}
}

func TestFailedWriterDropped(t *testing.T) {
	hub := stream.NewHub(
		stream.WithFlushInterval(time.Hour),
		stream.WithMaxPerFlush(50),
	)
	failing := &failWriter{}
	hub.Subscribe("sess-fail", failing)
	_ = hub.Publish("sess-fail", stream.NewEvent(stream.EventError, map[string]string{"msg": "x"}, time.Now().UnixMilli()))
	hub.Flush("sess-fail")

	if got := hub.SubscriberCount("sess-fail"); got != 0 {
		t.Fatalf("subscriber count = %d after WriteJSON error, want 0 (dropped)", got)
	}
}

type blockingWriter struct {
	gate   chan struct{}
	notify chan struct{}
	mu     sync.Mutex
	n      int
}

func (w *blockingWriter) WriteJSON(v any) error {
	<-w.gate
	w.mu.Lock()
	w.n++
	w.mu.Unlock()
	select {
	case w.notify <- struct{}{}:
	default:
	}
	return nil
}

func (w *blockingWriter) Close() error { return nil }

type failWriter struct{}

func (w *failWriter) WriteJSON(v any) error {
	return errWriteFailed
}

func (w *failWriter) Close() error { return nil }

var errWriteFailed = errors.New("write failed")

func TestTruncateOnFiveMegabyteCap(t *testing.T) {
	const capBytes = 5 << 20 // 5MiB
	hub := stream.NewHub(
		stream.WithFlushInterval(time.Hour), // prevent mid-publish drain races
		stream.WithMaxPerFlush(50),
		stream.WithMaxBufferBytes(capBytes),
		stream.WithRingCapacity(10_000),
	)
	w := newRecordingWriter()
	hub.Subscribe("sess-cap", w)
	defer hub.Unsubscribe("sess-cap", w)

	chunk := make([]byte, 512*1024)
	for i := range chunk {
		chunk[i] = 'x'
	}
	ts := time.Now().UnixMilli()

	for i := 0; i < 16; i++ {
		evt := stream.NewEvent(stream.EventBuildLog, map[string]string{"blob": string(chunk)}, ts)
		_ = hub.Publish("sess-cap", evt)
	}

	// First flush must surface prepended output_truncated with AgentEvent.text payload.
	hub.Flush("sess-cap")
	first := w.snapshot()
	if len(first) == 0 || first[0].Type != stream.EventOutputTruncated {
		t.Fatalf("expected output_truncated first after 5MiB cap exceed, got %#v", first)
	}
	if first[0].Type != "output_truncated" {
		t.Fatalf("type string = %q, want output_truncated", first[0].Type)
	}
	var truncPayload map[string]string
	if err := json.Unmarshal(first[0].Payload, &truncPayload); err != nil {
		t.Fatalf("truncate payload: %v", err)
	}
	if truncPayload["text"] != "buffer_cap_exceeded" {
		t.Fatalf("truncate text = %q, want buffer_cap_exceeded", truncPayload["text"])
	}

	// Drain remaining pending without waiting on the hour ticker.
	for i := 0; i < 32; i++ {
		hub.Flush("sess-cap")
	}

	truncCount := 0
	for _, evt := range w.snapshot() {
		if evt.Type == stream.EventOutputTruncated {
			truncCount++
		}
	}
	if truncCount != 1 {
		t.Fatalf("expected exactly one output_truncated on first overflow, got %d (total %d)", truncCount, len(w.snapshot()))
	}

	// Refill past cap (no flush) so drop mode engages; small events must be ignored.
	for i := 0; i < 16; i++ {
		evt := stream.NewEvent(stream.EventBuildLog, map[string]string{"blob": string(chunk)}, ts)
		_ = hub.Publish("sess-cap", evt)
	}
	for i := 0; i < 5; i++ {
		evt := stream.NewEvent(stream.EventAppStdout, map[string]string{"ignored": "yes"}, ts)
		_ = hub.Publish("sess-cap", evt)
	}
	for i := 0; i < 32; i++ {
		hub.Flush("sess-cap")
	}
	truncAfterDrop := 0
	for _, evt := range w.snapshot() {
		if evt.Type == stream.EventAppStdout {
			t.Fatal("expected app_stdout publishes to be dropped while over buffer cap")
		}
		if evt.Type == stream.EventOutputTruncated {
			truncAfterDrop++
		}
	}
	if truncAfterDrop != 2 {
		// first overflow + second overflow after drain recovered; not mid-drop duplicates
		t.Fatalf("expected 2 output_truncated across two overflow cycles, got %d", truncAfterDrop)
	}
}

func TestTruncateOnlyOnceWhileDropping(t *testing.T) {
	const capBytes = 1024
	hub := stream.NewHub(
		stream.WithFlushInterval(time.Hour),
		stream.WithMaxPerFlush(50),
		stream.WithMaxBufferBytes(capBytes),
		stream.WithRingCapacity(100),
	)
	w := newRecordingWriter()
	hub.Subscribe("sess-once", w)
	defer hub.Unsubscribe("sess-once", w)

	ts := time.Now().UnixMilli()
	big := strings.Repeat("x", 800)
	_ = hub.Publish("sess-once", stream.NewEvent(stream.EventBuildLog, map[string]string{"blob": big}, ts))
	// Second publish exceeds cap → enter drop mode + enqueue single truncate.
	_ = hub.Publish("sess-once", stream.NewEvent(stream.EventBuildLog, map[string]string{"blob": big}, ts))
	for i := 0; i < 10; i++ {
		_ = hub.Publish("sess-once", stream.NewEvent(stream.EventAppStdout, map[string]string{"n": "drop"}, ts))
	}

	hub.Flush("sess-once")
	hub.Flush("sess-once")

	got := w.snapshot()
	if len(got) == 0 || got[0].Type != stream.EventOutputTruncated {
		t.Fatalf("expected prepended output_truncated first, got %#v", got)
	}
	trunc := 0
	for _, evt := range got {
		if evt.Type == stream.EventOutputTruncated {
			trunc++
		}
		if evt.Type == stream.EventAppStdout {
			t.Fatal("app_stdout must be dropped while in drop mode")
		}
	}
	if trunc != 1 {
		t.Fatalf("expected exactly 1 output_truncated while dropping, got %d (events=%d)", trunc, len(got))
	}
}

func TestTruncateRecoversAfterDrain(t *testing.T) {
	const capBytes = 1024
	hub := stream.NewHub(
		stream.WithFlushInterval(time.Hour),
		stream.WithMaxPerFlush(50),
		stream.WithMaxBufferBytes(capBytes),
		stream.WithRingCapacity(100),
	)
	w := newRecordingWriter()
	hub.Subscribe("sess-recover", w)
	defer hub.Unsubscribe("sess-recover", w)

	ts := time.Now().UnixMilli()
	big := strings.Repeat("y", 800)
	_ = hub.Publish("sess-recover", stream.NewEvent(stream.EventBuildLog, map[string]string{"blob": big}, ts))
	_ = hub.Publish("sess-recover", stream.NewEvent(stream.EventBuildLog, map[string]string{"blob": big}, ts))

	for i := 0; i < 8; i++ {
		hub.Flush("sess-recover")
	}

	marker := stream.NewEvent(stream.EventAppStdout, map[string]string{"phase": "after-recover"}, ts)
	if err := hub.Publish("sess-recover", marker); err != nil {
		t.Fatalf("Publish after recover: %v", err)
	}
	hub.Flush("sess-recover")

	saw := false
	for _, evt := range w.snapshot() {
		if evt.Type == stream.EventAppStdout && strings.Contains(string(evt.Payload), "after-recover") {
			saw = true
		}
	}
	if !saw {
		t.Fatal("expected app_stdout after buffer drain clears drop mode")
	}
}

func TestRingCapacityDropsOldest(t *testing.T) {
	hub := stream.NewHub(
		stream.WithFlushInterval(time.Hour),
		stream.WithMaxPerFlush(100),
		stream.WithMaxBufferBytes(10*1024*1024),
		stream.WithRingCapacity(3),
	)
	w := newRecordingWriter()
	hub.Subscribe("sess-ring", w)
	defer hub.Unsubscribe("sess-ring", w)

	ts := time.Now().UnixMilli()
	for i := 0; i < 5; i++ {
		evt := stream.NewEvent(stream.EventBuildLog, map[string]int{"n": i}, ts)
		if err := hub.Publish("sess-ring", evt); err != nil {
			t.Fatalf("Publish %d: %v", i, err)
		}
	}
	hub.Flush("sess-ring")

	got := w.snapshot()
	if len(got) != 3 {
		t.Fatalf("got %d events, want 3 (ring capacity)", len(got))
	}
	var nums []int
	for _, evt := range got {
		var payload map[string]int
		if err := json.Unmarshal(evt.Payload, &payload); err != nil {
			t.Fatalf("payload: %v", err)
		}
		nums = append(nums, payload["n"])
	}
	if nums[0] != 2 || nums[1] != 3 || nums[2] != 4 {
		t.Fatalf("ring retained %v, want [2 3 4] (oldest dropped)", nums)
	}
}

func TestUnsubscribeStopsDelivery(t *testing.T) {
	hub := stream.NewHub()
	w := newRecordingWriter()
	hub.Subscribe("sess-off", w)
	hub.Unsubscribe("sess-off", w)

	evt := stream.NewEvent(stream.EventError, map[string]string{"msg": "boom"}, time.Now().UnixMilli())
	_ = hub.Publish("sess-off", evt)

	time.Sleep(150 * time.Millisecond)
	if got := w.snapshot(); len(got) != 0 {
		t.Fatalf("got %d events after unsubscribe, want 0", len(got))
	}
}

func TestWSWriterAdapter(t *testing.T) {
	var _ stream.Writer = stream.NewWSWriter(nil)
}
