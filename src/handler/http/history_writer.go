package httpapi

import (
	"sync"

	"github.com/ayushdevani01/shipyard/src/repo"
	"github.com/ayushdevani01/shipyard/src/service/stream"
)

// Live persisted events wake a cursor-based DB drain. This prevents a live
// frame overtaking replay, and recovers events skipped by the bounded hub.
type historyWriter struct {
	mu     sync.Mutex
	writer stream.Writer
	cursor int64
	load   func(int64) ([]repo.SessionEvent, error)
}

func (h *historyWriter) replay() error {
	for {
		events, err := h.load(h.cursor)
		if err != nil {
			return err
		}
		for _, event := range events {
			if err = h.writer.WriteJSON(event); err != nil {
				return err
			}
			h.cursor = event.Seq
		}
		if len(events) < 500 {
			return nil
		}
	}
}

func (h *historyWriter) WriteJSON(value any) error {
	h.mu.Lock()
	defer h.mu.Unlock()
	if err := h.replay(); err != nil {
		return err
	}
	if event, ok := value.(stream.Event); ok && event.Seq > 0 {
		return nil
	}
	return h.writer.WriteJSON(value)
}
func (h *historyWriter) Close() error { return h.writer.Close() }
