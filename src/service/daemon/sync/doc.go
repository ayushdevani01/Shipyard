// Package sync watches a workspace directory and debounces uploads to an ObjectStore.
//
// Debounce: 500ms idle window + 5s ceiling since first dirty (§9.5).
// Uploads: parallel Put/Delete of the dirty set (bounded concurrency).
// Suspend/terminate: Daemon.Flush via hooks lifecycle callback.
//
// Supported backends (selected by StoreFromEnv when SHIPYARD_SYNC=1):
//   - LocalFS: default when MINIO_ENDPOINT is unset (SHIPYARD_SYNC_MIRROR)
//   - S3Store: MinIO/S3 via minio-go when MINIO_ENDPOINT (+ keys) are set
//
// Credential files (**.credentials.json, agent auth.json) are never synced.
// Transient dirs (node_modules, .next, .cache, .shipyard-mirror, .shipyard) are ignored.
// Always included: .git, .claude, .opencode, .codex (minus credentials).
package sync
