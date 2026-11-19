package repo

import (
	"context"
	"go.mongodb.org/mongo-driver/bson"
)

// Update only publication metadata so status reconciliation cannot overwrite a
// concurrent workspace start, preview update, or GitHub connection change.
func (m *MemoryStore) SetProjectDeployURL(_ context.Context, owner, id, url string) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	project, ok := m.projects[id]
	if !ok || project.OwnerSub != owner {
		return ErrNotFound
	}
	project.DeployURL = url
	m.projects[id] = project
	return nil
}
func (s *FileStore) SetProjectDeployURL(ctx context.Context, owner, id, url string) error {
	return s.mutate(func() error { return s.MemoryStore.SetProjectDeployURL(ctx, owner, id, url) })
}
func (m *MongoStore) SetProjectDeployURL(ctx context.Context, owner, id, url string) error {
	result, err := m.db.Collection(collProjects).UpdateOne(ctx, bson.M{"_id": id, "ownerSub": owner}, bson.M{"$set": bson.M{"deployUrl": url}})
	if err == nil && result.MatchedCount != 1 {
		return ErrNotFound
	}
	return err
}
