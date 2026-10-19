package repo

import (
	"context"
	"errors"

	"github.com/google/uuid"
	"go.mongodb.org/mongo-driver/bson"
	"go.mongodb.org/mongo-driver/mongo"
	"go.mongodb.org/mongo-driver/mongo/options"
)

func eventLimit(limit int) int {
	if limit <= 0 || limit > 500 {
		return 500
	}
	return limit
}

func (m *MemoryStore) AppendSessionEvent(_ context.Context, owner string, event *SessionEvent) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	session, ok := m.sessions[event.SessionID]
	if !ok || session.OwnerSub != owner {
		return ErrNotFound
	}
	if m.events == nil {
		m.events = make(map[string][]SessionEvent)
	}
	event.ID = uuid.NewString()
	event.OwnerSub = owner
	event.Seq = int64(len(m.events[event.SessionID]) + 1)
	copy := *event
	copy.Payload = append([]byte(nil), event.Payload...)
	m.events[event.SessionID] = append(m.events[event.SessionID], copy)
	return nil
}

func (m *MemoryStore) ListSessionEvents(_ context.Context, owner, id string, after int64, limit int) ([]SessionEvent, error) {
	m.mu.RLock()
	defer m.mu.RUnlock()
	s, ok := m.sessions[id]
	if !ok || s.OwnerSub != owner {
		return nil, ErrNotFound
	}
	result := make([]SessionEvent, 0)
	for _, e := range m.events[id] {
		if e.Seq > after {
			e.Payload = append([]byte(nil), e.Payload...)
			result = append(result, e)
			if len(result) >= eventLimit(limit) {
				break
			}
		}
	}
	return result, nil
}

func (m *MongoStore) AppendSessionEvent(ctx context.Context, owner string, event *SessionEvent) error {
	if _, err := m.GetSession(ctx, owner, event.SessionID); err != nil {
		return err
	}
	var counter struct {
		Seq int64 `bson:"seq"`
	}
	err := m.db.Collection("session_event_counters").FindOneAndUpdate(ctx, bson.M{"_id": event.SessionID, "ownerSub": owner}, bson.M{"$inc": bson.M{"seq": 1}}, options.FindOneAndUpdate().SetUpsert(true).SetReturnDocument(options.After)).Decode(&counter)
	if err != nil {
		return err
	}
	event.ID = uuid.NewString()
	event.OwnerSub = owner
	event.Seq = counter.Seq
	_, err = m.db.Collection("session_events").InsertOne(ctx, event)
	return mapMongoErr(err)
}

func (m *MongoStore) ListSessionEvents(ctx context.Context, owner, id string, after int64, limit int) ([]SessionEvent, error) {
	if _, err := m.GetSession(ctx, owner, id); err != nil {
		return nil, err
	}
	cur, err := m.db.Collection("session_events").Find(ctx, bson.M{"ownerSub": owner, "sessionId": id, "seq": bson.M{"$gt": after}}, options.Find().SetSort(bson.D{{Key: "seq", Value: 1}}).SetLimit(int64(eventLimit(limit))))
	if err != nil {
		return nil, err
	}
	defer cur.Close(ctx)
	out := make([]SessionEvent, 0)
	if err = cur.All(ctx, &out); err != nil && !errors.Is(err, mongo.ErrNoDocuments) {
		return nil, err
	}
	return out, nil
}
