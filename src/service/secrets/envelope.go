package secrets

import (
	"context"
	"fmt"
)

// Envelope performs AES-256-GCM encryption with per-value DEKs wrapped by KMS.
type Envelope struct {
	kms KMS
}

// NewEnvelope returns an envelope encryptor backed by kms.
func NewEnvelope(kms KMS) *Envelope {
	return &Envelope{kms: kms}
}

// EncryptString encrypts plaintext and returns a persisted EncryptedBlob.
// Plaintext larger than MaxPlaintextBytes is rejected. Plaintext is not
// retained after the call returns.
func (e *Envelope) EncryptString(plaintext string) (EncryptedBlob, error) {
	if len(plaintext) > MaxPlaintextBytes {
		return "", fmt.Errorf("%w: got %d bytes", ErrPlaintextTooLarge, len(plaintext))
	}

	dek, err := randomDEK()
	if err != nil {
		return "", err
	}
	defer zeroBytes(dek)

	aesPayload, err := encryptAES(dek, []byte(plaintext))
	if err != nil {
		return "", err
	}

	wrappedDEK, err := e.kms.Wrap(context.Background(), dek)
	if err != nil {
		return "", fmt.Errorf("secrets: wrap dek: %w", err)
	}

	return encodeEnvelope(wrappedDEK, aesPayload), nil
}

// DecryptString unwraps the DEK and decrypts blob. Returned plaintext exists
// only in memory for the caller to use immediately.
func (e *Envelope) DecryptString(blob EncryptedBlob) (string, error) {
	wrappedDEK, aesPayload, err := decodeEnvelope(blob)
	if err != nil {
		return "", err
	}

	dek, err := e.kms.Unwrap(context.Background(), wrappedDEK)
	if err != nil {
		return "", err
	}
	defer zeroBytes(dek)

	plaintext, err := decryptAES(dek, aesPayload)
	if err != nil {
		return "", err
	}
	return string(plaintext), nil
}

func zeroBytes(b []byte) {
	for i := range b {
		b[i] = 0
	}
}
