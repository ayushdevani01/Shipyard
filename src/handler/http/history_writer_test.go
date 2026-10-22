package httpapi

import (
	"testing"

	"github.com/ayushdevani01/shipyard/src/repo"
	"github.com/ayushdevani01/shipyard/src/service/stream"
)

type eventRecorder struct{ events []repo.SessionEvent }

func (r *eventRecorder) WriteJSON(value any) error {
	r.events = append(r.events, value.(repo.SessionEvent))
	return nil
}
func (r *eventRecorder) Close() error { return nil }

func TestHistoryWriterSerializesReplayAndRecoversHubGaps(t *testing.T) {
	stored := []repo.SessionEvent{{Seq: 1}, {Seq: 2}, {Seq: 3}}
	recorder := &eventRecorder{}
	h := &historyWriter{writer: recorder, load: func(after int64) ([]repo.SessionEvent, error) {
		var result []repo.SessionEvent
		for _, event := range stored {
			if event.Seq > after {
				result = append(result, event)
			}
		}
		return result, nil
	}}
	h.mu.Lock()
	done := make(chan error, 1)
	go func() { done <- h.WriteJSON(stream.Event{Seq: 3}) }()
	if err := h.replay(); err != nil {
		t.Fatal(err)
	}
	h.mu.Unlock()
	if err := <-done; err != nil {
		t.Fatal(err)
	}
	stored = append(stored, repo.SessionEvent{Seq: 4}, repo.SessionEvent{Seq: 5})
	if err := h.WriteJSON(stream.Event{Seq: 5}); err != nil {
		t.Fatal(err)
	}
	if len(recorder.events) != 5 {
		t.Fatalf("duplicate or missing events: %+v", recorder.events)
	}
	for i, event := range recorder.events {
		if event.Seq != int64(i+1) {
			t.Fatal("out-of-order cursor")
		}
	}
}
