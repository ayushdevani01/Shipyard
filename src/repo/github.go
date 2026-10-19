package repo

import (
	"context"
	"errors"

	"go.mongodb.org/mongo-driver/bson"
	"go.mongodb.org/mongo-driver/mongo"
	"go.mongodb.org/mongo-driver/mongo/options"
)

func githubConnectionKey(owner, purpose string) (string, error) {
	if owner == "" || (purpose != "import" && purpose != "publish") {
		return "", errors.New("invalid GitHub connection owner or purpose")
	}
	return owner + ":" + purpose, nil
}

func (m *MemoryStore) GetGitHubConnection(_ context.Context, owner, purpose string) (string, error) {
	key, err := githubConnectionKey(owner, purpose)
	if err != nil {
		return "", err
	}
	m.mu.RLock()
	defer m.mu.RUnlock()
	v := m.github[key]
	if v == "" {
		return "", ErrNotFound
	}
	return v, nil
}

// ciphertext is an envelope-encrypted OAuth token bundle, never plaintext.
func (m *MemoryStore) SetGitHubConnection(_ context.Context, owner, purpose, ciphertext string) error {
	key, err := githubConnectionKey(owner, purpose)
	if err != nil {
		return err
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	if ciphertext == "" {
		delete(m.github, key)
	} else {
		m.github[key] = ciphertext
	}
	return nil
}

func (m *MongoStore) GetGitHubConnection(ctx context.Context, owner, purpose string) (string, error) {
	key, err := githubConnectionKey(owner, purpose)
	if err != nil {
		return "", err
	}
	var doc struct {
		Ciphertext string `bson:"ciphertext"`
	}
	err = m.db.Collection("github_connections").FindOne(ctx, bson.M{"_id": key}).Decode(&doc)
	if errors.Is(err, mongo.ErrNoDocuments) {
		return "", ErrNotFound
	}
	return doc.Ciphertext, err
}

func (m *MongoStore) SetGitHubConnection(ctx context.Context, owner, purpose, ciphertext string) error {
	key, err := githubConnectionKey(owner, purpose)
	if err != nil {
		return err
	}
	c := m.db.Collection("github_connections")
	if ciphertext == "" {
		_, err = c.DeleteOne(ctx, bson.M{"_id": key})
		return err
	}
	_, err = c.UpdateOne(ctx, bson.M{"_id": key}, bson.M{"$set": bson.M{"ciphertext": ciphertext}}, options.Update().SetUpsert(true))
	return err
}
