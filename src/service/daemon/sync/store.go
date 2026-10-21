package sync

import "context"

// ObjectStore persists project files keyed by workdir-relative paths.
type ObjectStore interface {
	Put(ctx context.Context, key string, data []byte) error
	Get(ctx context.Context, key string) ([]byte, error)
	List(ctx context.Context, prefix string) ([]string, error)
	Delete(ctx context.Context, key string) error
}

var (
	_ ObjectStore = (*LocalFS)(nil)
	_ ObjectStore = (*S3Store)(nil)
)
