package repo

import (
	"context"
	"encoding/json"
	"errors"
	"testing"
)

func TestSessionEventsOwnershipOrderPaginationAndCopies(t *testing.T) {
	ctx := context.Background()
	store := NewMemoryStore()
	if err := store.CreateSession(ctx, "owner", &Session{ID: "s1", OwnerSub: "owner", ProjectID: "p1"}); err != nil {
		t.Fatal(err)
	}
	for i := 0; i < 505; i++ {
		event := SessionEvent{SessionID: "s1", Type: "user_message", Payload: json.RawMessage(`{"text":"original"}`)}
		if err := store.AppendSessionEvent(ctx, "owner", &event); err != nil {
			t.Fatal(err)
		}
		if event.Seq != int64(i+1) || event.ID == "" {
			t.Fatal("missing sequence/id")
		}
		event.Payload[0] = 'x'
	}
	first, err := store.ListSessionEvents(ctx, "owner", "s1", 0, 500)
	if err != nil || len(first) != 500 {
		t.Fatalf("page size %d %v", len(first), err)
	}
	if string(first[0].Payload) != `{"text":"original"}` {
		t.Fatal("stored payload aliased")
	}
	first[0].Payload[0] = 'x'
	again, _ := store.ListSessionEvents(ctx, "owner", "s1", 0, 1)
	if again[0].Payload[0] != '{' {
		t.Fatal("read mutated stored event")
	}
	last, _ := store.ListSessionEvents(ctx, "owner", "s1", 500, 500)
	if len(last) != 5 || last[0].Seq != 501 {
		t.Fatal("cursor mismatch")
	}
	if _, err = store.ListSessionEvents(ctx, "intruder", "s1", 0, 500); !errors.Is(err, ErrNotFound) {
		t.Fatal("cross-owner read accepted")
	}
	if err = store.AppendSessionEvent(ctx, "intruder", &SessionEvent{SessionID: "s1"}); !errors.Is(err, ErrNotFound) {
		t.Fatal("cross-owner write accepted")
	}
}
