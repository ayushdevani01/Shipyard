package githubapp

import (
	"crypto/hmac"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/hex"
	"strings"
)

// VerifySignature validates the X-Hub-Signature-256 header for a GitHub webhook.
func VerifySignature(secret, payload []byte, signatureHeader string) error {
	if len(secret) == 0 {
		return ErrInvalidSignature
	}
	if signatureHeader == "" {
		return ErrInvalidSignature
	}
	if !strings.HasPrefix(signatureHeader, "sha256=") {
		return ErrInvalidSignature
	}

	gotHex := strings.TrimPrefix(signatureHeader, "sha256=")
	got, err := hex.DecodeString(gotHex)
	if err != nil {
		return ErrInvalidSignature
	}

	mac := hmac.New(sha256.New, secret)
	mac.Write(payload)
	want := mac.Sum(nil)

	if subtle.ConstantTimeCompare(got, want) != 1 {
		return ErrInvalidSignature
	}
	return nil
}
