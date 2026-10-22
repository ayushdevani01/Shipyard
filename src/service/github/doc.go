// Package githubapp implements a GitHub App client (not an OAuth App).
//
// It signs RS256 JWTs for app authentication, exchanges installation access
// tokens, pushes snapshots via the Git Database API, and verifies webhook
// signatures.
package githubapp
