package sync

import (
	"fmt"
	"net/url"
	"os"
	"path/filepath"
	"strings"
)

const (
	defaultMinioBucket = "shipyard-projects"
)

// StoreKind identifies the resolved sync backend.
type StoreKind string

const (
	StoreLocal StoreKind = "local"
	StoreS3    StoreKind = "s3"
)

// StoreBackend is env-resolved sync storage config without network I/O.
type StoreBackend struct {
	Kind      StoreKind
	MirrorDir string   // populated when Kind == StoreLocal
	S3        S3Config // populated when Kind == StoreS3
}

// DefaultMirrorDir returns SHIPYARD_SYNC_MIRROR or workDir/.shipyard-mirror.
func DefaultMirrorDir(workDir string) string {
	if v := strings.TrimSpace(os.Getenv("SHIPYARD_SYNC_MIRROR")); v != "" {
		return v
	}
	return filepath.Join(workDir, ".shipyard-mirror")
}

// S3ConfigFromEnv parses MinIO/S3 settings from the environment.
// When MINIO_ENDPOINT is unset, returns (zero, false, nil) — LocalFS mode.
// When MINIO_ENDPOINT is set, credentials are required (fail-fast on partial config).
func S3ConfigFromEnv() (S3Config, bool, error) {
	endpointRaw := strings.TrimSpace(os.Getenv("MINIO_ENDPOINT"))
	if endpointRaw == "" {
		return S3Config{}, false, nil
	}

	endpoint, err := normalizeEndpoint(endpointRaw)
	if err != nil {
		return S3Config{}, false, fmt.Errorf("sync: MINIO_ENDPOINT: %w", err)
	}

	accessKey := firstNonEmpty(os.Getenv("MINIO_ACCESS_KEY"), os.Getenv("MINIO_ROOT_USER"))
	secretKey := firstNonEmpty(os.Getenv("MINIO_SECRET_KEY"), os.Getenv("MINIO_ROOT_PASSWORD"))
	if accessKey == "" || secretKey == "" {
		return S3Config{}, false, fmt.Errorf("sync: MINIO_ACCESS_KEY and MINIO_SECRET_KEY (or MINIO_ROOT_*) are required when MINIO_ENDPOINT is set")
	}

	bucket := strings.TrimSpace(os.Getenv("MINIO_BUCKET"))
	if bucket == "" {
		bucket = defaultMinioBucket
	}

	// Infer SSL default from scheme when present; MINIO_USE_SSL still overrides.
	sslDefault := false
	lower := strings.ToLower(endpointRaw)
	switch {
	case strings.HasPrefix(lower, "https://"):
		sslDefault = true
	case strings.HasPrefix(lower, "http://"):
		sslDefault = false
	}
	useSSL, err := envBoolDefault("MINIO_USE_SSL", sslDefault)
	if err != nil {
		return S3Config{}, false, fmt.Errorf("sync: MINIO_USE_SSL: %w", err)
	}

	prefix := firstNonEmpty(os.Getenv("SHIPYARD_SYNC_PREFIX"), os.Getenv("MINIO_PREFIX"))
	prefix = strings.Trim(prefix, "/")

	return S3Config{
		Endpoint:  endpoint,
		Bucket:    bucket,
		Prefix:    prefix,
		AccessKey: accessKey,
		SecretKey: secretKey,
		UseSSL:    useSSL,
		Region:    strings.TrimSpace(os.Getenv("MINIO_REGION")),
	}, true, nil
}

// ResolveStoreBackend picks LocalFS vs MinIO/S3 from env without connecting.
func ResolveStoreBackend(workDir string) (StoreBackend, error) {
	cfg, useS3, err := S3ConfigFromEnv()
	if err != nil {
		return StoreBackend{}, err
	}
	if useS3 {
		return StoreBackend{Kind: StoreS3, S3: cfg}, nil
	}
	return StoreBackend{
		Kind:      StoreLocal,
		MirrorDir: DefaultMirrorDir(workDir),
	}, nil
}

// NewStoreFromBackend constructs an ObjectStore from a resolved backend.
func NewStoreFromBackend(b StoreBackend) (ObjectStore, error) {
	switch b.Kind {
	case StoreLocal:
		return NewLocalFS(b.MirrorDir), nil
	case StoreS3:
		return NewS3Store(b.S3)
	default:
		return nil, fmt.Errorf("sync: unknown store kind %q", b.Kind)
	}
}

// StoreLocationLabel returns a log-friendly location string.
func StoreLocationLabel(b StoreBackend) string {
	switch b.Kind {
	case StoreLocal:
		return b.MirrorDir
	case StoreS3:
		scheme := "s3"
		if b.S3.Prefix != "" {
			return fmt.Sprintf("%s://%s/%s (endpoint=%s)", scheme, b.S3.Bucket, b.S3.Prefix, b.S3.Endpoint)
		}
		return fmt.Sprintf("%s://%s (endpoint=%s)", scheme, b.S3.Bucket, b.S3.Endpoint)
	default:
		return ""
	}
}

// StoreFromEnv is the daemon entrypoint: ObjectStore + location label.
func StoreFromEnv(workDir string) (ObjectStore, string, error) {
	backend, err := ResolveStoreBackend(workDir)
	if err != nil {
		return nil, "", err
	}
	store, err := NewStoreFromBackend(backend)
	if err != nil {
		return nil, "", err
	}
	return store, StoreLocationLabel(backend), nil
}

func normalizeEndpoint(raw string) (string, error) {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return "", fmt.Errorf("empty endpoint")
	}
	if strings.Contains(raw, "://") {
		u, err := url.Parse(raw)
		if err != nil {
			return "", fmt.Errorf("parse URL: %w", err)
		}
		if u.Host == "" {
			return "", fmt.Errorf("missing host in %q", raw)
		}
		return u.Host, nil
	}
	if i := strings.IndexByte(raw, '/'); i >= 0 {
		raw = raw[:i]
	}
	if raw == "" {
		return "", fmt.Errorf("empty endpoint after normalization")
	}
	return raw, nil
}

func envBoolDefault(key string, defaultVal bool) (bool, error) {
	raw := strings.TrimSpace(os.Getenv(key))
	if raw == "" {
		return defaultVal, nil
	}
	switch strings.ToLower(raw) {
	case "1", "true", "t", "yes", "y", "on":
		return true, nil
	case "0", "false", "f", "no", "n", "off":
		return false, nil
	default:
		return false, fmt.Errorf("invalid boolean %q", raw)
	}
}

func firstNonEmpty(vals ...string) string {
	for _, v := range vals {
		if strings.TrimSpace(v) != "" {
			return strings.TrimSpace(v)
		}
	}
	return ""
}
