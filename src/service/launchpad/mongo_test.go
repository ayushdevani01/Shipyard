package launchpad

import (
	"errors"
	"os"
	"sync"
	"testing"
	"time"

	"github.com/google/uuid"
	"go.mongodb.org/mongo-driver/bson"
	"go.mongodb.org/mongo-driver/mongo"
	"go.mongodb.org/mongo-driver/mongo/options"
)

func TestMongoPublicationClaimsRestartAndCallbackRaces(t *testing.T) {
	uri := os.Getenv("SHIPYARD_TEST_LAUNCHPAD_MONGO")
	if uri == "" {
		t.Skip("set SHIPYARD_TEST_LAUNCHPAD_MONGO to a disposable Mongo server")
	}
	client, err := mongo.Connect(t.Context(), options.Client().ApplyURI(uri))
	if err != nil {
		t.Fatal(err)
	}
	defer client.Disconnect(t.Context())
	db := client.Database("shipyard_publish_test_" + uuid.NewString())
	defer db.Drop(t.Context())
	store, err := NewMongoStore(t.Context(), db)
	if err != nil {
		t.Fatal(err)
	}
	job := Job{ID: uuid.NewString(), Project: uuid.NewString(), Owner: "fixture", Active: true, Created: time.Now(), LeaseUntil: time.Now().Add(-time.Minute)}
	var wg sync.WaitGroup
	results := make(chan error, 16)
	for range 16 {
		wg.Add(1)
		go func() { defer wg.Done(); copy := job; results <- store.Insert(t.Context(), &copy) }()
	}
	wg.Wait()
	close(results)
	success := 0
	for err := range results {
		if err == nil {
			success++
		} else if !errors.Is(err, ErrConflict) {
			t.Fatal(err)
		}
	}
	if success != 1 {
		t.Fatalf("created %d duplicate operations", success)
	}
	first, err := store.Acquire(t.Context(), "first-lease")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := store.Acquire(t.Context(), "competing-worker"); !errors.Is(err, ErrNotFound) {
		t.Fatal("live lease stolen")
	}
	if _, err := store.jobs.UpdateOne(t.Context(), bson.M{"_id": job.ID}, bson.M{"$set": bson.M{"leaseUntil": time.Now().Add(-time.Minute)}}); err != nil {
		t.Fatal(err)
	}
	restarted, err := NewMongoStore(t.Context(), db)
	if err != nil {
		t.Fatal(err)
	}
	second, err := restarted.Acquire(t.Context(), "second-lease")
	if err != nil {
		t.Fatal(err)
	}
	first.Phase = "ready"
	if err := store.Save(t.Context(), first); !errors.Is(err, ErrConflict) {
		t.Fatal("old worker overwrote restarted operation")
	}
	if err := store.Bind(t.Context(), job.ID, "aaaaaaaaaaaaaaaaaaaaaaaa"); err != nil {
		t.Fatal(err)
	}
	if err := store.Bind(t.Context(), job.ID, "bbbbbbbbbbbbbbbbbbbbbbbb"); !errors.Is(err, ErrConflict) {
		t.Fatal("callback rebound deployment")
	}
	second.Phase = "handoff_ready"
	if err := store.Save(t.Context(), second); err != nil {
		t.Fatal(err)
	}
	current, _ := store.Get(t.Context(), job.ID)
	if current.DeploymentID != "aaaaaaaaaaaaaaaaaaaaaaaa" {
		t.Fatal("worker erased early callback binding")
	}
	if err := store.Nonce(t.Context(), "nonce"); err != nil {
		t.Fatal(err)
	}
	if err := restarted.Nonce(t.Context(), "nonce"); !errors.Is(err, ErrConflict) {
		t.Fatal("restart permitted a replay")
	}
}
