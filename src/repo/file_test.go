package repo

import (
	"context"
	"encoding/json"
	"path/filepath"
	"testing"
)

func TestFileStoreRestoresProjectAndHistoryWithOwnerIsolation(t *testing.T) {
	path := filepath.Join(t.TempDir(), "state.json")
	s, err := NewFileStore(path)
	if err != nil {
		t.Fatal(err)
	}
	c := context.Background()
	if err := s.CreateProject(c, "owner", &Project{ID: "project", Slug: "project"}); err != nil {
		t.Fatal(err)
	}
	if err := s.CreateSession(c, "owner", &Session{ID: "session", ProjectID: "project"}); err != nil {
		t.Fatal(err)
	}
	for i := 0; i < 3; i++ {
		if err := s.AppendSessionEvent(c, "owner", &SessionEvent{SessionID: "session", Type: "user_message", Payload: json.RawMessage(`{"text":"hello"}`)}); err != nil {
			t.Fatal(err)
		}
	}
	restored, err := NewFileStore(path)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := restored.GetProject(c, "other", "project"); err != ErrNotFound {
		t.Fatal("foreign owner can read project")
	}
	events, err := restored.ListSessionEvents(c, "owner", "session", 0, 500)
	if err != nil || len(events) != 3 || events[2].OwnerSub != "owner" {
		t.Fatalf("history not restored: %v %v", events, err)
	}
	next := &SessionEvent{SessionID: "session", Type: "user_message", Payload: json.RawMessage(`{}`)}
	if err := restored.AppendSessionEvent(c, "owner", next); err != nil || next.Seq != 4 {
		t.Fatalf("sequence after restart: %d %v", next.Seq, err)
	}
}
