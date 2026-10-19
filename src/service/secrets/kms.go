package secrets

import (
	"context"
	"crypto/rand"
	"fmt"
)

// KMS wraps and unwraps data encryption keys (DEKs).
// LocalKMS is for MVP/dev; production should use AWS KMS with the same interface.
type KMS interface {
	Wrap(ctx context.Context, dek []byte) ([]byte, error)
	Unwrap(ctx context.Context, wrapped []byte) ([]byte, error)
}

// LocalKMS encrypts DEKs with a static master key (SHIPYARD_AES_KEY).
type LocalKMS struct {
	masterKey []byte
}

// NewLocalKMS creates a LocalKMS. masterKey must be exactly AESKeySize (32) bytes.
func NewLocalKMS(masterKey []byte) (*LocalKMS, error) {
	if len(masterKey) == 0 {
		return nil, ErrEmptyKey
	}
	if len(masterKey) != AESKeySize {
		return nil, ErrInvalidKeySize
	}
	key := make([]byte, AESKeySize)
	copy(key, masterKey)
	return &LocalKMS{masterKey: key}, nil
}

func (k *LocalKMS) Wrap(_ context.Context, dek []byte) ([]byte, error) {
	if len(dek) != AESKeySize {
		return nil, ErrInvalidBlob
	}
	return encryptAES(k.masterKey, dek)
}

func (k *LocalKMS) Unwrap(_ context.Context, wrapped []byte) ([]byte, error) {
	dek, err := decryptAES(k.masterKey, wrapped)
	if err != nil {
		return nil, err
	}
	if len(dek) != AESKeySize {
		return nil, ErrInvalidBlob
	}
	return dek, nil
}

// NewLocalKMSFromEnv builds LocalKMS from SHIPYARD_AES_KEY.
func NewLocalKMSFromEnv() (*LocalKMS, error) {
	key, err := KeyFromEnv()
	if err != nil {
		return nil, err
	}
	return NewLocalKMS(key)
}

func randomDEK() ([]byte, error) {
	dek := make([]byte, AESKeySize)
	if _, err := rand.Read(dek); err != nil {
		return nil, fmt.Errorf("secrets: generate dek: %w", err)
	}
	return dek, nil
}
