package sync_test

import (
	"context"
	"strings"
	"testing"

	dsync "github.com/ayushdevani01/shipyard/src/service/daemon/sync"
)

func TestNewS3StoreRequiresBucketAndKeys(t *testing.T) {
	t.Parallel()

	_, err := dsync.NewS3Store(dsync.S3Config{Endpoint: "localhost:9000"})
	if err == nil {
		t.Fatal("expected error for empty bucket")
	}

	_, err = dsync.NewS3Store(dsync.S3Config{
		Endpoint: "localhost:9000",
		Bucket:   "shipyard-projects",
	})
	if err == nil {
		t.Fatal("expected error for missing keys")
	}
}

func TestS3StoreRejectsTraversalKeys(t *testing.T) {
	t.Parallel()

	store, err := dsync.NewS3Store(dsync.S3Config{
		Endpoint:  "localhost:9000",
		Bucket:    "shipyard-projects",
		AccessKey: "k",
		SecretKey: "s",
		UseSSL:    false,
	})
	if err != nil {
		t.Fatalf("NewS3Store: %v", err)
	}

	ctx := context.Background()
	for _, key := range []string{"", "../etc/passwd", "a/../b"} {
		if err := store.Put(ctx, key, []byte("x")); err == nil {
			t.Errorf("Put(%q): expected invalid-key error", key)
		}
		if _, err := store.Get(ctx, key); err == nil {
			t.Errorf("Get(%q): expected invalid-key error", key)
		}
		if err := store.Delete(ctx, key); err == nil {
			t.Errorf("Delete(%q): expected invalid-key error", key)
		}
	}
	if _, err := store.List(ctx, "../x"); err == nil || !strings.Contains(err.Error(), "invalid key") {
		t.Fatalf("List(..): err = %v, want invalid key", err)
	}
}

func TestS3StoreCancelledContext(t *testing.T) {
	t.Parallel()

	store, err := dsync.NewS3Store(dsync.S3Config{
		Endpoint:  "localhost:9000",
		Bucket:    "shipyard-projects",
		AccessKey: "k",
		SecretKey: "s",
	})
	if err != nil {
		t.Fatalf("NewS3Store: %v", err)
	}

	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if err := store.Put(ctx, "a.txt", []byte("x")); err == nil {
		t.Fatal("Put with cancelled ctx: expected error")
	}
}
