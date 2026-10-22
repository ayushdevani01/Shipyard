package githubapp

import (
	"fmt"
	"os"
	"strings"
)

// LoadPrivateKeyPEMFromEnv reads the GitHub App private key from process env.
// Prefer GITHUB_APP_PRIVATE_KEY_PEM (inline PEM) or GITHUB_APP_PRIVATE_KEY_PATH
// (file on the API host). A filesystem path may also be placed in
// GITHUB_APP_PRIVATE_KEY_PEM when the value is not itself PEM text.
// Returns (nil, nil) when neither variable is set.
func LoadPrivateKeyPEMFromEnv() ([]byte, error) {
	if pem := strings.TrimSpace(os.Getenv("GITHUB_APP_PRIVATE_KEY_PEM")); pem != "" {
		if strings.Contains(pem, "BEGIN") && strings.Contains(pem, "PRIVATE KEY") {
			return []byte(pem), nil
		}
		b, err := os.ReadFile(pem)
		if err != nil {
			return nil, fmt.Errorf("GITHUB_APP_PRIVATE_KEY_PEM path %q: %w", pem, err)
		}
		return b, nil
	}
	if path := strings.TrimSpace(os.Getenv("GITHUB_APP_PRIVATE_KEY_PATH")); path != "" {
		b, err := os.ReadFile(path)
		if err != nil {
			return nil, fmt.Errorf("GITHUB_APP_PRIVATE_KEY_PATH %q: %w", path, err)
		}
		return b, nil
	}
	return nil, nil
}
