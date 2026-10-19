package secrets

import (
	"context"
	"errors"
	"fmt"
	"strings"
)

// ErrAWSKMSNotConfigured is returned when AwsKMS has no encryptor wired.
var ErrAWSKMSNotConfigured = errors.New("secrets: AWS KMS is not configured")

// AWSKMSAPI is the minimal KMS surface AwsKMS needs (Encrypt/Decrypt).
// Production can wrap AWS SDK v2 kms.Client; tests inject fakes. No remote calls
// happen unless a real API implementation is supplied by the host process.
type AWSKMSAPI interface {
	Encrypt(ctx context.Context, keyID string, plaintext []byte) ([]byte, error)
	Decrypt(ctx context.Context, ciphertext []byte) ([]byte, error)
}

// AwsKMS wraps DEKs with AWS KMS when an API + key id are configured.
type AwsKMS struct {
	keyID string
	api   AWSKMSAPI
}

// NewAwsKMS returns an unconfigured stub (Wrap/Unwrap → ErrAWSKMSNotConfigured).
func NewAwsKMS() *AwsKMS {
	return &AwsKMS{}
}

// NewAwsKMSWithAPI returns a configured AwsKMS. keyID and api are required.
func NewAwsKMSWithAPI(keyID string, api AWSKMSAPI) (*AwsKMS, error) {
	keyID = strings.TrimSpace(keyID)
	if keyID == "" {
		return nil, fmt.Errorf("%w: key id is required", ErrAWSKMSNotConfigured)
	}
	if api == nil {
		return nil, fmt.Errorf("%w: KMS API is required", ErrAWSKMSNotConfigured)
	}
	return &AwsKMS{keyID: keyID, api: api}, nil
}

// NewAwsKMSFromEnv returns a real AwsKMS when SHIPYARD_AWS_KMS_KEY_ID and AWS
// credentials (or a RegisterDefaultAWSKMSAPI injection) are available.
// Otherwise returns an unconfigured stub safe for local FakeMicroVM runs.
func NewAwsKMSFromEnv() *AwsKMS {
	return configureAwsKMSFromEnv()
}

var defaultAWSKMSAPI AWSKMSAPI

// RegisterDefaultAWSKMSAPI sets the process-wide KMS API used by NewAwsKMSFromEnv.
// Intended for main() wiring of a real SDK client. Passing nil clears it.
func RegisterDefaultAWSKMSAPI(api AWSKMSAPI) {
	defaultAWSKMSAPI = api
}

var _ KMS = (*AwsKMS)(nil)

func (k *AwsKMS) Wrap(ctx context.Context, dek []byte) ([]byte, error) {
	if k == nil || k.api == nil || k.keyID == "" {
		return nil, ErrAWSKMSNotConfigured
	}
	if len(dek) != AESKeySize {
		return nil, ErrInvalidBlob
	}
	out, err := k.api.Encrypt(ctx, k.keyID, dek)
	if err != nil {
		return nil, fmt.Errorf("secrets: aws kms encrypt: %w", err)
	}
	return out, nil
}

func (k *AwsKMS) Unwrap(ctx context.Context, wrapped []byte) ([]byte, error) {
	if k == nil || k.api == nil || k.keyID == "" {
		return nil, ErrAWSKMSNotConfigured
	}
	dek, err := k.api.Decrypt(ctx, wrapped)
	if err != nil {
		return nil, fmt.Errorf("secrets: aws kms decrypt: %w", err)
	}
	if len(dek) != AESKeySize {
		return nil, ErrInvalidBlob
	}
	return dek, nil
}

// Configured reports whether Wrap/Unwrap can succeed without ErrAWSKMSNotConfigured.
func (k *AwsKMS) Configured() bool {
	return k != nil && k.api != nil && k.keyID != ""
}
