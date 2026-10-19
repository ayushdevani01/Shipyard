package secrets

import (
	"crypto/aes"
	"crypto/cipher"
	"crypto/rand"
	"encoding/base64"
	"encoding/binary"
	"errors"
	"fmt"
	"io"
	"os"
)

const (
	AESKeySize = 32
	nonceSize  = 12
	// MaxPlaintextBytes is the maximum plaintext size accepted by EncryptString.
	// Aligned with §9.22 runHookPayload ≤4096 for secrets injection path consistency.
	MaxPlaintextBytes = 4096
)

var (
	ErrEmptyKey          = errors.New("secrets: master key is empty")
	ErrInvalidKeySize    = errors.New("secrets: master key must be 32 bytes")
	ErrInvalidBlob       = errors.New("secrets: invalid encrypted blob")
	ErrDecrypt           = errors.New("secrets: decryption failed")
	ErrPlaintextTooLarge = errors.New("secrets: plaintext exceeds 4096 bytes")
)

// EncryptedBlob is a base64-encoded persisted envelope payload:
// wrapped DEK length (2 bytes, big-endian) || wrapped DEK || nonce || ciphertext.
type EncryptedBlob string

func encryptAES(key, plaintext []byte) ([]byte, error) {
	block, err := aes.NewCipher(key)
	if err != nil {
		return nil, fmt.Errorf("aes cipher: %w", err)
	}
	gcm, err := cipher.NewGCM(block)
	if err != nil {
		return nil, fmt.Errorf("aes gcm: %w", err)
	}

	nonce := make([]byte, gcm.NonceSize())
	if _, err := io.ReadFull(rand.Reader, nonce); err != nil {
		return nil, fmt.Errorf("nonce: %w", err)
	}

	ciphertext := gcm.Seal(nil, nonce, plaintext, nil)
	out := make([]byte, 0, len(nonce)+len(ciphertext))
	out = append(out, nonce...)
	out = append(out, ciphertext...)
	return out, nil
}

func decryptAES(key, blob []byte) ([]byte, error) {
	block, err := aes.NewCipher(key)
	if err != nil {
		return nil, fmt.Errorf("aes cipher: %w", err)
	}
	gcm, err := cipher.NewGCM(block)
	if err != nil {
		return nil, fmt.Errorf("aes gcm: %w", err)
	}
	if len(blob) < gcm.NonceSize() {
		return nil, ErrInvalidBlob
	}

	nonce := blob[:gcm.NonceSize()]
	ciphertext := blob[gcm.NonceSize():]
	plaintext, err := gcm.Open(nil, nonce, ciphertext, nil)
	if err != nil {
		return nil, fmt.Errorf("%w: %v", ErrDecrypt, err)
	}
	return plaintext, nil
}

// KeyFromBytes returns a 32-byte AES-256 key, zero-padding short inputs for tests.
func KeyFromBytes(raw []byte) ([]byte, error) {
	if len(raw) == 0 {
		return nil, ErrEmptyKey
	}
	key := make([]byte, AESKeySize)
	copy(key, raw)
	return key, nil
}

// KeyFromEnv loads SHIPYARD_AES_KEY (base64, 32 decoded bytes).
func KeyFromEnv() ([]byte, error) {
	raw := os.Getenv("SHIPYARD_AES_KEY")
	if raw == "" {
		return nil, ErrEmptyKey
	}
	decoded, err := base64.StdEncoding.DecodeString(raw)
	if err != nil {
		return nil, fmt.Errorf("secrets: decode SHIPYARD_AES_KEY: %w", err)
	}
	if len(decoded) != AESKeySize {
		return nil, ErrInvalidKeySize
	}
	return decoded, nil
}

func encodeEnvelope(wrappedDEK, aesPayload []byte) EncryptedBlob {
	buf := make([]byte, 2+len(wrappedDEK)+len(aesPayload))
	binary.BigEndian.PutUint16(buf[:2], uint16(len(wrappedDEK)))
	copy(buf[2:], wrappedDEK)
	copy(buf[2+len(wrappedDEK):], aesPayload)
	return EncryptedBlob(base64.StdEncoding.EncodeToString(buf))
}

func decodeEnvelope(blob EncryptedBlob) (wrappedDEK, aesPayload []byte, err error) {
	raw, err := base64.StdEncoding.DecodeString(string(blob))
	if err != nil {
		return nil, nil, fmt.Errorf("%w: %v", ErrInvalidBlob, err)
	}
	if len(raw) < 2 {
		return nil, nil, ErrInvalidBlob
	}

	wrappedLen := int(binary.BigEndian.Uint16(raw[:2]))
	if wrappedLen <= 0 || 2+wrappedLen > len(raw) {
		return nil, nil, ErrInvalidBlob
	}

	wrappedDEK = raw[2 : 2+wrappedLen]
	aesPayload = raw[2+wrappedLen:]
	if len(aesPayload) == 0 {
		return nil, nil, ErrInvalidBlob
	}
	return wrappedDEK, aesPayload, nil
}
