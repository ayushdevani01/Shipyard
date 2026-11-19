package repo

import (
	"context"
	"errors"
	"fmt"
	"time"

	"go.mongodb.org/mongo-driver/bson"
	"go.mongodb.org/mongo-driver/mongo"
	"go.mongodb.org/mongo-driver/mongo/options"
)

const (
	collProjects    = "projects"
	collSessions    = "sessions"
	collCheckpoints = "checkpoints"
	collUserSecrets = "user_secrets"
)

// Compile-time check that MongoStore implements Store.
var _ Store = (*MongoStore)(nil)

type MongoStore struct {
	client *mongo.Client
	db     *mongo.Database
}

// Database exposes the existing connection to additional durable control-plane services.
func (m *MongoStore) Database() *mongo.Database { return m.db }

func NewMongoStore(ctx context.Context, uri, dbName string) (*MongoStore, error) {
	client, err := mongo.Connect(ctx, options.Client().ApplyURI(uri))
	if err != nil {
		return nil, fmt.Errorf("mongo connect: %w", err)
	}
	if err := client.Ping(ctx, nil); err != nil {
		_ = client.Disconnect(ctx)
		return nil, fmt.Errorf("mongo ping: %w", err)
	}
	return &MongoStore{client: client, db: client.Database(dbName)}, nil
}

func (m *MongoStore) Close(ctx context.Context) error {
	if m.client == nil {
		return nil
	}
	return m.client.Disconnect(ctx)
}

func (m *MongoStore) EnsureIndexes(ctx context.Context) error {
	if _, err := m.db.Collection("session_events").Indexes().CreateOne(ctx, mongo.IndexModel{Keys: bson.D{{Key: "ownerSub", Value: 1}, {Key: "sessionId", Value: 1}, {Key: "seq", Value: 1}}, Options: options.Index().SetUnique(true)}); err != nil {
		return err
	}
	projectIdx := mongo.IndexModel{
		Keys:    bson.D{{Key: "ownerSub", Value: 1}, {Key: "slug", Value: 1}},
		Options: options.Index().SetUnique(true),
	}
	if _, err := m.db.Collection(collProjects).Indexes().CreateOne(ctx, projectIdx); err != nil {
		return fmt.Errorf("projects index: %w", err)
	}

	sessionIdx := mongo.IndexModel{
		Keys: bson.D{{Key: "ownerSub", Value: 1}, {Key: "projectId", Value: 1}},
	}
	if _, err := m.db.Collection(collSessions).Indexes().CreateOne(ctx, sessionIdx); err != nil {
		return fmt.Errorf("sessions index: %w", err)
	}

	checkpointIdx := mongo.IndexModel{
		Keys:    bson.D{{Key: "ownerSub", Value: 1}, {Key: "projectId", Value: 1}, {Key: "seq", Value: 1}},
		Options: options.Index().SetUnique(true).SetName("owner_project_seq_unique"),
	}
	if _, err := m.db.Collection(collCheckpoints).Indexes().CreateOne(ctx, checkpointIdx); err != nil {
		return fmt.Errorf("checkpoints index: %w", err)
	}

	// user_secrets is keyed by _id = ownerSub; ensure the collection exists.
	// No secondary indexes are required.
	if err := ensureCollection(ctx, m.db, collUserSecrets); err != nil {
		return fmt.Errorf("user_secrets collection: %w", err)
	}

	return nil
}

func ensureCollection(ctx context.Context, db *mongo.Database, name string) error {
	names, err := db.ListCollectionNames(ctx, bson.M{"name": name})
	if err != nil {
		return err
	}
	if len(names) > 0 {
		return nil
	}
	err = db.CreateCollection(ctx, name)
	if err == nil {
		return nil
	}
	// Race with another EnsureIndexes caller: treat "already exists" as success.
	var cmdErr mongo.CommandError
	if errors.As(err, &cmdErr) && (cmdErr.Code == 48 || cmdErr.Name == "NamespaceExists") {
		return nil
	}
	return err
}

type projectDoc struct {
	ID                   string    `bson:"_id"`
	OwnerSub             string    `bson:"ownerSub"`
	AppAud               string    `bson:"appAud"`
	Name                 string    `bson:"name"`
	Slug                 string    `bson:"slug"`
	Template             string    `bson:"template"`
	MicroVMID            string    `bson:"microVmId"`
	PreviewURL           string    `bson:"previewUrl"`
	DaemonAddr           string    `bson:"daemonAddr"`
	DatabaseURL          string    `bson:"databaseUrl"`
	DeployURL            string    `bson:"deployUrl"`
	GitHubInstallationID int64     `bson:"githubInstallationId,omitempty"`
	GitHubOwner          string    `bson:"githubOwner,omitempty"`
	GitHubRepo           string    `bson:"githubRepo,omitempty"`
	GitHubBranch         string    `bson:"githubBranch,omitempty"`
	CreatedAt            time.Time `bson:"createdAt"`
}

type sessionDoc struct {
	ID        string    `bson:"_id"`
	ProjectID string    `bson:"projectId"`
	OwnerSub  string    `bson:"ownerSub"`
	Status    string    `bson:"status"`
	CreatedAt time.Time `bson:"createdAt"`
}

type checkpointDoc struct {
	ID          string    `bson:"_id"`
	ProjectID   string    `bson:"projectId"`
	OwnerSub    string    `bson:"ownerSub"`
	Seq         int64     `bson:"seq"`
	Summary     string    `bson:"summary"`
	SnapshotRef *string   `bson:"snapshotRef,omitempty"`
	CreatedAt   time.Time `bson:"createdAt"`
}

type userSecretsDoc struct {
	OwnerSub              string    `bson:"_id"`
	EncryptedOpenAIKey    string    `bson:"encryptedOpenAiKey"`
	EncryptedGeminiKey    string    `bson:"encryptedGeminiKey,omitempty"`
	EncryptedAnthropicKey string    `bson:"encryptedAnthropicKey"`
	EncryptedClaudeOAuth  string    `bson:"encryptedClaudeOAuth"`
	UpdatedAt             time.Time `bson:"updatedAt"`
}

func projectToDoc(p *Project) projectDoc {
	return projectDoc{
		ID: p.ID, OwnerSub: p.OwnerSub, AppAud: p.AppAud, Name: p.Name, Slug: p.Slug,
		Template: p.Template, MicroVMID: p.MicroVMID, PreviewURL: p.PreviewURL,
		DaemonAddr: p.DaemonAddr, DatabaseURL: p.DatabaseURL, DeployURL: p.DeployURL,
		GitHubInstallationID: p.GitHubInstallationID, GitHubOwner: p.GitHubOwner,
		GitHubRepo: p.GitHubRepo, GitHubBranch: p.GitHubBranch,
		CreatedAt: p.CreatedAt,
	}
}

func docToProject(d projectDoc) *Project {
	return &Project{
		ID: d.ID, OwnerSub: d.OwnerSub, AppAud: d.AppAud, Name: d.Name, Slug: d.Slug,
		Template: d.Template, MicroVMID: d.MicroVMID, PreviewURL: d.PreviewURL,
		DaemonAddr: d.DaemonAddr, DatabaseURL: d.DatabaseURL, DeployURL: d.DeployURL,
		GitHubInstallationID: d.GitHubInstallationID, GitHubOwner: d.GitHubOwner,
		GitHubRepo: d.GitHubRepo, GitHubBranch: d.GitHubBranch,
		CreatedAt: d.CreatedAt,
	}
}

func sessionToDoc(s *Session) sessionDoc {
	return sessionDoc{
		ID: s.ID, ProjectID: s.ProjectID, OwnerSub: s.OwnerSub,
		Status: s.Status, CreatedAt: s.CreatedAt,
	}
}

func docToSession(d sessionDoc) *Session {
	return &Session{
		ID: d.ID, ProjectID: d.ProjectID, OwnerSub: d.OwnerSub,
		Status: d.Status, CreatedAt: d.CreatedAt,
	}
}

func checkpointToDoc(c *Checkpoint) checkpointDoc {
	return checkpointDoc{
		ID: c.ID, ProjectID: c.ProjectID, OwnerSub: c.OwnerSub,
		Seq: c.Seq, Summary: c.Summary, SnapshotRef: c.SnapshotRef, CreatedAt: c.CreatedAt,
	}
}

func docToCheckpoint(d checkpointDoc) *Checkpoint {
	out := &Checkpoint{
		ID: d.ID, ProjectID: d.ProjectID, OwnerSub: d.OwnerSub,
		Seq: d.Seq, Summary: d.Summary, CreatedAt: d.CreatedAt,
	}
	if d.SnapshotRef != nil {
		ref := *d.SnapshotRef
		out.SnapshotRef = &ref
	}
	return out
}

func secretsToDoc(s *UserSecrets) userSecretsDoc {
	return userSecretsDoc{
		OwnerSub: s.OwnerSub, EncryptedOpenAIKey: s.EncryptedOpenAIKey,
		EncryptedGeminiKey:    s.EncryptedGeminiKey,
		EncryptedAnthropicKey: s.EncryptedAnthropicKey, EncryptedClaudeOAuth: s.EncryptedClaudeOAuth,
		UpdatedAt: s.UpdatedAt,
	}
}

func docToSecrets(d userSecretsDoc) *UserSecrets {
	return &UserSecrets{
		OwnerSub: d.OwnerSub, EncryptedOpenAIKey: d.EncryptedOpenAIKey,
		EncryptedGeminiKey:    d.EncryptedGeminiKey,
		EncryptedAnthropicKey: d.EncryptedAnthropicKey, EncryptedClaudeOAuth: d.EncryptedClaudeOAuth,
		UpdatedAt: d.UpdatedAt,
	}
}

func ownerFilter(ownerSub string) bson.M {
	return bson.M{"ownerSub": ownerSub}
}

func mapMongoErr(err error) error {
	if err == nil {
		return nil
	}
	if errors.Is(err, mongo.ErrNoDocuments) {
		return ErrNotFound
	}
	if mongo.IsDuplicateKeyError(err) {
		return ErrConflict
	}
	return err
}

func (m *MongoStore) CreateProject(ctx context.Context, ownerSub string, p *Project) error {
	p.OwnerSub = ownerSub
	_, err := m.db.Collection(collProjects).InsertOne(ctx, projectToDoc(p))
	return mapMongoErr(err)
}

func (m *MongoStore) GetProject(ctx context.Context, ownerSub, id string) (*Project, error) {
	var doc projectDoc
	err := m.db.Collection(collProjects).FindOne(ctx, bson.M{"_id": id, "ownerSub": ownerSub}).Decode(&doc)
	if err != nil {
		return nil, mapMongoErr(err)
	}
	return docToProject(doc), nil
}

func (m *MongoStore) GetProjectBySlug(ctx context.Context, ownerSub, slug string) (*Project, error) {
	var doc projectDoc
	err := m.db.Collection(collProjects).FindOne(ctx, bson.M{"ownerSub": ownerSub, "slug": slug}).Decode(&doc)
	if err != nil {
		return nil, mapMongoErr(err)
	}
	return docToProject(doc), nil
}

func (m *MongoStore) ListProjects(ctx context.Context, ownerSub string) ([]Project, error) {
	cur, err := m.db.Collection(collProjects).Find(ctx, ownerFilter(ownerSub),
		options.Find().SetSort(bson.D{{Key: "createdAt", Value: 1}, {Key: "_id", Value: 1}}))
	if err != nil {
		return nil, err
	}
	defer cur.Close(ctx)

	var out []Project
	for cur.Next(ctx) {
		var doc projectDoc
		if err := cur.Decode(&doc); err != nil {
			return nil, err
		}
		out = append(out, *docToProject(doc))
	}
	return out, cur.Err()
}

func (m *MongoStore) ListGitHubConnectedProjects(ctx context.Context) ([]Project, error) {
	filter := bson.M{
		"githubInstallationId": bson.M{"$gt": 0},
		"githubOwner":          bson.M{"$gt": ""},
		"githubRepo":           bson.M{"$gt": ""},
	}
	cur, err := m.db.Collection(collProjects).Find(ctx, filter,
		options.Find().SetSort(bson.D{{Key: "createdAt", Value: 1}, {Key: "_id", Value: 1}}))
	if err != nil {
		return nil, err
	}
	defer cur.Close(ctx)

	var out []Project
	for cur.Next(ctx) {
		var doc projectDoc
		if err := cur.Decode(&doc); err != nil {
			return nil, err
		}
		out = append(out, *docToProject(doc))
	}
	return out, cur.Err()
}

func (m *MongoStore) UpdateProject(ctx context.Context, ownerSub string, p *Project) error {
	p.OwnerSub = ownerSub
	res, err := m.db.Collection(collProjects).ReplaceOne(ctx,
		bson.M{"_id": p.ID, "ownerSub": ownerSub}, projectToDoc(p))
	if err != nil {
		return mapMongoErr(err)
	}
	if res.MatchedCount == 0 {
		return ErrNotFound
	}
	return nil
}

func (m *MongoStore) DeleteProject(ctx context.Context, ownerSub, id string) error {
	res, err := m.db.Collection(collProjects).DeleteOne(ctx, bson.M{"_id": id, "ownerSub": ownerSub})
	if err != nil {
		return err
	}
	if res.DeletedCount == 0 {
		return ErrNotFound
	}
	return nil
}

func (m *MongoStore) CreateSession(ctx context.Context, ownerSub string, s *Session) error {
	s.OwnerSub = ownerSub
	_, err := m.db.Collection(collSessions).InsertOne(ctx, sessionToDoc(s))
	return mapMongoErr(err)
}

func (m *MongoStore) GetSession(ctx context.Context, ownerSub, id string) (*Session, error) {
	var doc sessionDoc
	err := m.db.Collection(collSessions).FindOne(ctx, bson.M{"_id": id, "ownerSub": ownerSub}).Decode(&doc)
	if err != nil {
		return nil, mapMongoErr(err)
	}
	return docToSession(doc), nil
}

func (m *MongoStore) ListSessionsByProject(ctx context.Context, ownerSub, projectID string) ([]Session, error) {
	filter := bson.M{"ownerSub": ownerSub, "projectId": projectID}
	cur, err := m.db.Collection(collSessions).Find(ctx, filter,
		options.Find().SetSort(bson.D{{Key: "createdAt", Value: 1}, {Key: "_id", Value: 1}}))
	if err != nil {
		return nil, err
	}
	defer cur.Close(ctx)

	var out []Session
	for cur.Next(ctx) {
		var doc sessionDoc
		if err := cur.Decode(&doc); err != nil {
			return nil, err
		}
		out = append(out, *docToSession(doc))
	}
	return out, cur.Err()
}

func (m *MongoStore) UpdateSession(ctx context.Context, ownerSub string, s *Session) error {
	s.OwnerSub = ownerSub
	res, err := m.db.Collection(collSessions).ReplaceOne(ctx,
		bson.M{"_id": s.ID, "ownerSub": ownerSub}, sessionToDoc(s))
	if err != nil {
		return mapMongoErr(err)
	}
	if res.MatchedCount == 0 {
		return ErrNotFound
	}
	return nil
}

func (m *MongoStore) nextCheckpointSeq(ctx context.Context, ownerSub, projectID string) (int64, error) {
	opts := options.FindOne().SetSort(bson.D{{Key: "seq", Value: -1}}).SetProjection(bson.M{"seq": 1})
	var doc struct {
		Seq int64 `bson:"seq"`
	}
	err := m.db.Collection(collCheckpoints).FindOne(ctx,
		bson.M{"ownerSub": ownerSub, "projectId": projectID}, opts).Decode(&doc)
	if err != nil {
		if errors.Is(err, mongo.ErrNoDocuments) {
			return 1, nil
		}
		return 0, err
	}
	return doc.Seq + 1, nil
}

func (m *MongoStore) CreateCheckpoint(ctx context.Context, ownerSub string, c *Checkpoint) error {
	c.OwnerSub = ownerSub
	if c.Seq > 0 {
		_, err := m.db.Collection(collCheckpoints).InsertOne(ctx, checkpointToDoc(c))
		return mapMongoErr(err)
	}
	// Auto-assign monotonic Seq; retry on unique-index races (parity with MemoryStore).
	for attempt := 0; attempt < 8; attempt++ {
		seq, err := m.nextCheckpointSeq(ctx, ownerSub, c.ProjectID)
		if err != nil {
			return err
		}
		c.Seq = seq
		_, err = m.db.Collection(collCheckpoints).InsertOne(ctx, checkpointToDoc(c))
		if err == nil {
			return nil
		}
		if !mongo.IsDuplicateKeyError(err) {
			return mapMongoErr(err)
		}
		// Duplicate _id is permanent (Memory ErrConflict); seq races retry.
		n, cerr := m.db.Collection(collCheckpoints).CountDocuments(ctx, bson.M{"_id": c.ID})
		if cerr != nil {
			return cerr
		}
		if n > 0 {
			return ErrConflict
		}
	}
	return ErrConflict
}

func (m *MongoStore) GetCheckpoint(ctx context.Context, ownerSub, id string) (*Checkpoint, error) {
	var doc checkpointDoc
	err := m.db.Collection(collCheckpoints).FindOne(ctx, bson.M{"_id": id, "ownerSub": ownerSub}).Decode(&doc)
	if err != nil {
		return nil, mapMongoErr(err)
	}
	return docToCheckpoint(doc), nil
}

func (m *MongoStore) ListCheckpointsByProject(ctx context.Context, ownerSub, projectID string) ([]Checkpoint, error) {
	filter := bson.M{"ownerSub": ownerSub, "projectId": projectID}
	cur, err := m.db.Collection(collCheckpoints).Find(ctx, filter,
		options.Find().SetSort(bson.D{{Key: "seq", Value: 1}, {Key: "_id", Value: 1}}))
	if err != nil {
		return nil, err
	}
	defer cur.Close(ctx)

	var out []Checkpoint
	for cur.Next(ctx) {
		var doc checkpointDoc
		if err := cur.Decode(&doc); err != nil {
			return nil, err
		}
		out = append(out, *docToCheckpoint(doc))
	}
	return out, cur.Err()
}

func (m *MongoStore) GetUserSecrets(ctx context.Context, ownerSub string) (*UserSecrets, error) {
	var doc userSecretsDoc
	err := m.db.Collection(collUserSecrets).FindOne(ctx, bson.M{"_id": ownerSub}).Decode(&doc)
	if err != nil {
		return nil, mapMongoErr(err)
	}
	return docToSecrets(doc), nil
}

func (m *MongoStore) UpsertUserSecrets(ctx context.Context, ownerSub string, s *UserSecrets) error {
	if s == nil {
		return errors.New("nil user secrets")
	}
	s.OwnerSub = ownerSub
	_, err := m.db.Collection(collUserSecrets).ReplaceOne(ctx,
		bson.M{"_id": ownerSub}, secretsToDoc(s), options.Replace().SetUpsert(true))
	return mapMongoErr(err)
}
