package launchpad

import (
	"context"
	"errors"
	"time"

	"go.mongodb.org/mongo-driver/bson"
	"go.mongodb.org/mongo-driver/mongo"
	"go.mongodb.org/mongo-driver/mongo/options"
)

var ErrConflict = errors.New("another website publication is active or the operation inputs changed")
var ErrNotFound = errors.New("publication not found")
var ErrInvalid = errors.New("invalid publication")

type Job struct {
	ID           string    `bson:"_id" json:"operationId"`
	Project      string    `bson:"project" json:"projectId"`
	Owner        string    `bson:"owner" json:"-"`
	Aud          string    `bson:"aud" json:"-"`
	RepositoryID int64     `bson:"repositoryId" json:"repositoryId"`
	RetryRelease string    `bson:"retryRelease" json:"-"`
	GitURL       string    `bson:"gitUrl" json:"gitUrl"`
	Branch       string    `bson:"branch" json:"branch"`
	ExpectedHead string    `bson:"expectedHead" json:"-"`
	Candidate    string    `bson:"candidate" json:"commitSha"`
	RefConfirmed bool      `bson:"refConfirmed" json:"-"`
	LiveID       string    `bson:"liveId" json:"-"`
	LiveURL      string    `bson:"liveUrl" json:"-"`
	Snapshot     string    `bson:"snapshot" json:"-"`
	Digest       string    `bson:"digest" json:"-"`
	Phase        string    `bson:"phase" json:"phase"`
	DeploymentID string    `bson:"deploymentId,omitempty" json:"deploymentId,omitempty"`
	Active       bool      `bson:"active" json:"-"`
	Error        string    `bson:"error" json:"error,omitempty"`
	Created      time.Time `bson:"created" json:"createdAt"`
	Lease        string    `bson:"lease" json:"-"`
	LeaseUntil   time.Time `bson:"leaseUntil" json:"-"`
}
type Store interface {
	Insert(context.Context, *Job) error
	Get(context.Context, string) (*Job, error)
	History(context.Context, string) ([]Job, error)
	Acquire(context.Context, string) (*Job, error)
	Save(context.Context, *Job) error
	Renew(context.Context, string, string) error
	Bind(context.Context, string, string) error
	Nonce(context.Context, string) error
}
type MongoStore struct{ jobs, nonces *mongo.Collection }

func NewMongoStore(ctx context.Context, db *mongo.Database) (*MongoStore, error) {
	s := &MongoStore{db.Collection("launchpad_publish_jobs"), db.Collection("launchpad_nonces")}
	_, err := s.jobs.Indexes().CreateMany(ctx, []mongo.IndexModel{
		{Keys: bson.D{{Key: "project", Value: 1}}, Options: options.Index().SetUnique(true).SetPartialFilterExpression(bson.M{"active": true}).SetName("one_active_publication")},
		{Keys: bson.D{{Key: "project", Value: 1}, {Key: "created", Value: -1}}},
	})
	if err != nil {
		return nil, err
	}
	_, err = s.nonces.Indexes().CreateOne(ctx, mongo.IndexModel{Keys: bson.D{{Key: "expires", Value: 1}}, Options: options.Index().SetExpireAfterSeconds(0)})
	return s, err
}
func mongoError(err error) error {
	if mongo.IsDuplicateKeyError(err) {
		return ErrConflict
	}
	if errors.Is(err, mongo.ErrNoDocuments) {
		return ErrNotFound
	}
	return err
}
func (s *MongoStore) Insert(ctx context.Context, j *Job) error {
	_, err := s.jobs.InsertOne(ctx, j)
	return mongoError(err)
}
func (s *MongoStore) Get(ctx context.Context, id string) (*Job, error) {
	var j Job
	err := s.jobs.FindOne(ctx, bson.M{"_id": id}).Decode(&j)
	return &j, mongoError(err)
}
func (s *MongoStore) History(ctx context.Context, project string) ([]Job, error) {
	cursor, err := s.jobs.Find(ctx, bson.M{"project": project}, options.Find().SetSort(bson.D{{Key: "created", Value: -1}}))
	if err != nil {
		return nil, err
	}
	defer cursor.Close(ctx)
	var jobs []Job
	err = cursor.All(ctx, &jobs)
	return jobs, err
}
func (s *MongoStore) Acquire(ctx context.Context, lease string) (*Job, error) {
	var j Job
	err := s.jobs.FindOneAndUpdate(ctx, bson.M{"active": true, "leaseUntil": bson.M{"$lt": time.Now()}}, bson.M{"$set": bson.M{"lease": lease, "leaseUntil": time.Now().Add(2 * time.Minute)}}, options.FindOneAndUpdate().SetSort(bson.D{{Key: "created", Value: 1}}).SetReturnDocument(options.After)).Decode(&j)
	return &j, mongoError(err)
}
func (s *MongoStore) Save(ctx context.Context, j *Job) error {
	// Callback binding is a separate atomic write and must not be overwritten by
	// a worker saving the response of an earlier HTTP submission.
	update := bson.M{"phase": j.Phase, "candidate": j.Candidate, "refConfirmed": j.RefConfirmed, "liveId": j.LiveID, "liveUrl": j.LiveURL, "digest": j.Digest, "snapshot": j.Snapshot, "active": j.Active, "error": j.Error, "leaseUntil": j.LeaseUntil}
	result, err := s.jobs.UpdateOne(ctx, bson.M{"_id": j.ID, "lease": j.Lease}, bson.M{"$set": update})
	if err == nil && result.MatchedCount != 1 {
		return ErrConflict
	}
	return err
}
func (s *MongoStore) Renew(ctx context.Context, id, lease string) error {
	r, err := s.jobs.UpdateOne(ctx, bson.M{"_id": id, "lease": lease, "active": true}, bson.M{"$set": bson.M{"leaseUntil": time.Now().Add(2 * time.Minute)}})
	if err == nil && r.MatchedCount != 1 {
		return ErrConflict
	}
	return err
}
func (s *MongoStore) Bind(ctx context.Context, id, deployment string) error {
	r, err := s.jobs.UpdateOne(ctx, bson.M{"_id": id, "$or": bson.A{bson.M{"deploymentId": bson.M{"$exists": false}}, bson.M{"deploymentId": deployment}}}, bson.M{"$set": bson.M{"deploymentId": deployment}})
	if err == nil && r.MatchedCount != 1 {
		return ErrConflict
	}
	return err
}
func (s *MongoStore) Nonce(ctx context.Context, nonce string) error {
	_, err := s.nonces.InsertOne(ctx, bson.M{"_id": nonce, "expires": time.Now().Add(5 * time.Minute)})
	return mongoError(err)
}
