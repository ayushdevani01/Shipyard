package githubapp

import "errors"

var (
	// ErrOAuthConfig is returned when OAuth App credentials are supplied instead
	// of GitHub App ID + private key PEM.
	ErrOAuthConfig = errors.New("githubapp: OAuth App credentials are not supported; use GitHub App ID and private key PEM")

	// ErrInvalidSignature is returned when a webhook signature does not match.
	ErrInvalidSignature = errors.New("githubapp: invalid webhook signature")

	// ErrInvalidPayload is returned when a webhook payload cannot be decoded.
	ErrInvalidPayload = errors.New("githubapp: invalid webhook payload")

	// ErrRefNotFound is returned when a branch ref does not exist (HTTP 404).
	ErrRefNotFound = errors.New("githubapp: branch ref not found")

	// ErrEmptyRepo is returned when the repository has no commits yet (HTTP 409).
	ErrEmptyRepo = errors.New("githubapp: empty repository")
)
