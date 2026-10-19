package secrets_test

import (
	"context"
	"encoding/base64"
	"errors"
	"fmt"
	"os"
	"strings"
	"testing"

	"github.com/ayushdevani01/shipyard/src/service/secrets"
)

func testMasterKey(t *testing.T) []byte {
	t.Helper()
	key, err := secrets.KeyFromBytes([]byte("test-key-padded-to-32-bytes!!"))
	if err != nil {
		t.Fatalf("KeyFromBytes: %v", err)
	}
	return key
}

func TestEncryptDecryptRoundTrip(t *testing.T) {
	kms, err := secrets.NewLocalKMS(testMasterKey(t))
	if err != nil {
		t.Fatalf("NewLocalKMS: %v", err)
	}
	env := secrets.NewEnvelope(kms)

	plaintext := "sk-proj-super-secret-api-key"
	blob, err := env.EncryptString(plaintext)
	if err != nil {
		t.Fatalf("EncryptString: %v", err)
	}
	if blob == "" {
		t.Fatal("expected non-empty EncryptedBlob")
	}
	if strings.Contains(string(blob), plaintext) {
		t.Fatal("blob must not contain plaintext")
	}

	got, err := env.DecryptString(blob)
	if err != nil {
		t.Fatalf("DecryptString: %v", err)
	}
	if got != plaintext {
		t.Fatalf("got %q, want %q", got, plaintext)
	}
}

func TestEncryptRejectsOversizedPlaintext(t *testing.T) {
	kms, err := secrets.NewLocalKMS(testMasterKey(t))
	if err != nil {
		t.Fatalf("NewLocalKMS: %v", err)
	}
	env := secrets.NewEnvelope(kms)

	atLimit := strings.Repeat("a", secrets.MaxPlaintextBytes)
	if _, err := env.EncryptString(atLimit); err != nil {
		t.Fatalf("EncryptString at MaxPlaintextBytes: %v", err)
	}

	tooLarge := strings.Repeat("a", secrets.MaxPlaintextBytes+1)
	_, err = env.EncryptString(tooLarge)
	if !errors.Is(err, secrets.ErrPlaintextTooLarge) {
		t.Fatalf("EncryptString oversized: got %v, want ErrPlaintextTooLarge", err)
	}
}

func TestTamperDetection(t *testing.T) {
	kms, err := secrets.NewLocalKMS(testMasterKey(t))
	if err != nil {
		t.Fatalf("NewLocalKMS: %v", err)
	}
	env := secrets.NewEnvelope(kms)

	blob, err := env.EncryptString("sensitive-value")
	if err != nil {
		t.Fatalf("EncryptString: %v", err)
	}

	raw, err := base64.StdEncoding.DecodeString(string(blob))
	if err != nil {
		t.Fatalf("decode blob: %v", err)
	}
	if len(raw) == 0 {
		t.Fatal("decoded blob is empty")
	}
	raw[len(raw)-1] ^= 0xff

	tampered := secrets.EncryptedBlob(base64.StdEncoding.EncodeToString(raw))
	if _, err := env.DecryptString(tampered); err == nil {
		t.Fatal("expected tamper detection error, got nil")
	}
}

func TestEmptyKeyHandling(t *testing.T) {
	if _, err := secrets.NewLocalKMS(nil); !errors.Is(err, secrets.ErrEmptyKey) {
		t.Fatalf("nil master key: got %v, want ErrEmptyKey", err)
	}
	if _, err := secrets.NewLocalKMS([]byte{}); !errors.Is(err, secrets.ErrEmptyKey) {
		t.Fatalf("empty master key: got %v, want ErrEmptyKey", err)
	}
	if _, err := secrets.NewLocalKMS([]byte("too-short")); !errors.Is(err, secrets.ErrInvalidKeySize) {
		t.Fatalf("short master key: got %v, want ErrInvalidKeySize", err)
	}
	if _, err := secrets.NewLocalKMS(make([]byte, secrets.AESKeySize+1)); !errors.Is(err, secrets.ErrInvalidKeySize) {
		t.Fatalf("long master key: got %v, want ErrInvalidKeySize", err)
	}
	if _, err := secrets.KeyFromEnv(); !errors.Is(err, secrets.ErrEmptyKey) {
		t.Fatalf("unset SHIPYARD_AES_KEY: got %v, want ErrEmptyKey", err)
	}

	t.Setenv("SHIPYARD_AES_KEY", "")
	if _, err := secrets.KeyFromEnv(); !errors.Is(err, secrets.ErrEmptyKey) {
		t.Fatalf("empty SHIPYARD_AES_KEY: got %v, want ErrEmptyKey", err)
	}

	t.Setenv("SHIPYARD_AES_KEY", base64.StdEncoding.EncodeToString([]byte("short")))
	if _, err := secrets.KeyFromEnv(); !errors.Is(err, secrets.ErrInvalidKeySize) {
		t.Fatalf("short SHIPYARD_AES_KEY: got %v, want ErrInvalidKeySize", err)
	}

	t.Setenv("SHIPYARD_AES_KEY", base64.StdEncoding.EncodeToString(testMasterKey(t)))
	key, err := secrets.KeyFromEnv()
	if err != nil {
		t.Fatalf("KeyFromEnv valid key: %v", err)
	}
	if len(key) != secrets.AESKeySize {
		t.Fatalf("key len = %d, want %d", len(key), secrets.AESKeySize)
	}
}

func TestNewLocalKMSFromEnv(t *testing.T) {
	t.Setenv("SHIPYARD_AES_KEY", "")
	if _, err := secrets.NewLocalKMSFromEnv(); !errors.Is(err, secrets.ErrEmptyKey) {
		t.Fatalf("empty env: got %v, want ErrEmptyKey", err)
	}

	t.Setenv("SHIPYARD_AES_KEY", base64.StdEncoding.EncodeToString(testMasterKey(t)))
	kms, err := secrets.NewLocalKMSFromEnv()
	if err != nil {
		t.Fatalf("NewLocalKMSFromEnv: %v", err)
	}

	dek := make([]byte, secrets.AESKeySize)
	for i := range dek {
		dek[i] = byte(i)
	}
	wrapped, err := kms.Wrap(context.Background(), dek)
	if err != nil {
		t.Fatalf("Wrap: %v", err)
	}
	got, err := kms.Unwrap(context.Background(), wrapped)
	if err != nil {
		t.Fatalf("Unwrap: %v", err)
	}
	if string(got) != string(dek) {
		t.Fatalf("unwrap mismatch: got %v, want %v", got, dek)
	}
}

func TestLocalKMSWrapUnwrapDEKSize(t *testing.T) {
	kms, err := secrets.NewLocalKMS(testMasterKey(t))
	if err != nil {
		t.Fatalf("NewLocalKMS: %v", err)
	}

	if _, err := kms.Wrap(context.Background(), nil); !errors.Is(err, secrets.ErrInvalidBlob) {
		t.Fatalf("Wrap nil: got %v, want ErrInvalidBlob", err)
	}
	if _, err := kms.Wrap(context.Background(), []byte("short-dek")); !errors.Is(err, secrets.ErrInvalidBlob) {
		t.Fatalf("Wrap short: got %v, want ErrInvalidBlob", err)
	}

	dek := make([]byte, secrets.AESKeySize)
	wrapped, err := kms.Wrap(context.Background(), dek)
	if err != nil {
		t.Fatalf("Wrap: %v", err)
	}
	got, err := kms.Unwrap(context.Background(), wrapped)
	if err != nil {
		t.Fatalf("Unwrap: %v", err)
	}
	if len(got) != secrets.AESKeySize {
		t.Fatalf("unwrapped DEK len = %d, want %d", len(got), secrets.AESKeySize)
	}
}

func TestKeyFromBytesPadsShortInput(t *testing.T) {
	key, err := secrets.KeyFromBytes([]byte("short"))
	if err != nil {
		t.Fatalf("KeyFromBytes: %v", err)
	}
	if len(key) != secrets.AESKeySize {
		t.Fatalf("key len = %d, want %d", len(key), secrets.AESKeySize)
	}

	kms, err := secrets.NewLocalKMS(key)
	if err != nil {
		t.Fatalf("NewLocalKMS: %v", err)
	}
	env := secrets.NewEnvelope(kms)
	blob, err := env.EncryptString("padded-key-works")
	if err != nil {
		t.Fatalf("EncryptString: %v", err)
	}
	got, err := env.DecryptString(blob)
	if err != nil {
		t.Fatalf("DecryptString: %v", err)
	}
	if got != "padded-key-works" {
		t.Fatalf("got %q, want padded-key-works", got)
	}
}

func TestAwsKMSNotConfigured(t *testing.T) {
	kms := secrets.NewAwsKMS()

	_, err := kms.Wrap(context.Background(), []byte("dek-bytes"))
	if !errors.Is(err, secrets.ErrAWSKMSNotConfigured) {
		t.Fatalf("Wrap: got %v, want ErrAWSKMSNotConfigured", err)
	}

	_, err = kms.Unwrap(context.Background(), []byte("wrapped"))
	if !errors.Is(err, secrets.ErrAWSKMSNotConfigured) {
		t.Fatalf("Unwrap: got %v, want ErrAWSKMSNotConfigured", err)
	}
}

type fakeAWSKMSAPI struct {
	keyID string
	store map[string][]byte
}

func (f *fakeAWSKMSAPI) Encrypt(_ context.Context, keyID string, plaintext []byte) ([]byte, error) {
	if keyID != f.keyID {
		return nil, fmt.Errorf("wrong key")
	}
	out := append([]byte("kms:"), plaintext...)
	f.store[string(out)] = append([]byte(nil), plaintext...)
	return out, nil
}

func (f *fakeAWSKMSAPI) Decrypt(_ context.Context, ciphertext []byte) ([]byte, error) {
	pt, ok := f.store[string(ciphertext)]
	if !ok {
		return nil, fmt.Errorf("unknown ciphertext")
	}
	return append([]byte(nil), pt...), nil
}

func TestAwsKMSWithAPIRoundTrip(t *testing.T) {
	api := &fakeAWSKMSAPI{keyID: "alias/shipyard", store: map[string][]byte{}}
	kms, err := secrets.NewAwsKMSWithAPI("alias/shipyard", api)
	if err != nil {
		t.Fatalf("NewAwsKMSWithAPI: %v", err)
	}
	if !kms.Configured() {
		t.Fatal("Configured() = false")
	}
	dek := make([]byte, secrets.AESKeySize)
	for i := range dek {
		dek[i] = byte(i)
	}
	wrapped, err := kms.Wrap(context.Background(), dek)
	if err != nil {
		t.Fatalf("Wrap: %v", err)
	}
	got, err := kms.Unwrap(context.Background(), wrapped)
	if err != nil {
		t.Fatalf("Unwrap: %v", err)
	}
	if string(got) != string(dek) {
		t.Fatalf("round-trip mismatch")
	}
}

func TestMain(m *testing.M) {
	os.Unsetenv("SHIPYARD_AES_KEY")
	os.Exit(m.Run())
}
