package repo

import (
	"context"

	"go.mongodb.org/mongo-driver/bson"
	"go.mongodb.org/mongo-driver/mongo/options"
)

type AvatarPreference struct {
	Style string `json:"style" bson:"style"`
	Seed  string `json:"seed" bson:"seed"`
}

type ProfileStore interface {
	GetAvatar(context.Context, string) (AvatarPreference, error)
	SetAvatar(context.Context, string, AvatarPreference) error
}

func (m *MemoryStore) GetAvatar(_ context.Context, owner string) (AvatarPreference, error) {
	m.mu.RLock()
	defer m.mu.RUnlock()
	avatar, ok := m.avatars[owner]
	if !ok {
		return AvatarPreference{}, ErrNotFound
	}
	return avatar, nil
}

func (m *MemoryStore) SetAvatar(_ context.Context, owner string, avatar AvatarPreference) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.avatars[owner] = avatar
	return nil
}

func (m *MongoStore) GetAvatar(ctx context.Context, owner string) (AvatarPreference, error) {
	var doc struct {
		Avatar AvatarPreference `bson:"avatar"`
	}
	err := m.db.Collection("user_profiles").FindOne(ctx, bson.M{"_id": owner}).Decode(&doc)
	return doc.Avatar, mapMongoErr(err)
}

func (m *MongoStore) SetAvatar(ctx context.Context, owner string, avatar AvatarPreference) error {
	_, err := m.db.Collection("user_profiles").UpdateOne(ctx, bson.M{"_id": owner},
		bson.M{"$set": bson.M{"avatar": avatar}}, options.Update().SetUpsert(true))
	return mapMongoErr(err)
}

func (s *FileStore) SetAvatar(ctx context.Context, owner string, avatar AvatarPreference) error {
	return s.mutate(func() error { return s.MemoryStore.SetAvatar(ctx, owner, avatar) })
}
