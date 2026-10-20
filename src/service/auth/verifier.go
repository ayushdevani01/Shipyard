package auth

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/lestrrat-go/httprc/v3"
	"github.com/lestrrat-go/jwx/v3/jwa"
	"github.com/lestrrat-go/jwx/v3/jwk"
	"github.com/lestrrat-go/jwx/v3/jwt"
)

const (
	jwksCacheMinInterval = 15 * time.Minute
	// Cap periodic refresh so Cache-Control cannot stretch the interval indefinitely.
	// Matches jwx CachedSet docs (min 15m / max 7d); explicit Refresh still bypasses this for kid rotation.
	jwksCacheMaxInterval = 7 * 24 * time.Hour
	clockSkew            = 60 * time.Second
	devToken             = "dev"

	// jwks error substring from lestrrat-go/jwx jws key_provider (discussion #1433).
	// No typed ErrFailedToFindKey exists in jwx v3.1.x; keep this precise to avoid
	// refreshing on signature failures that merely mention "key".
	jwksMissingKeyIDMsg = "failed to find key with key ID"
)

// Verifier validates JWTs against a cached JWKS or dev bypass rules.
type Verifier struct {
	cfg      Config
	jwksURL  string
	cache    *jwk.Cache
	keySet   jwk.CachedSet
	cacheCtx context.Context
	cancel   context.CancelFunc
}

// NewVerifier constructs a JWT verifier. In dev mode JWKS setup is skipped.
func NewVerifier(ctx context.Context, cfg Config) (*Verifier, error) {
	v := &Verifier{cfg: cfg}

	if cfg.DevMode() {
		return v, nil
	}

	// Fail closed: CustomJWKSURL alone must not skip aud/iss checks.
	if strings.TrimSpace(cfg.AuthAPIURL) == "" {
		return nil, errors.New("auth: AUTH_API_URL is required outside dev mode")
	}
	if strings.TrimSpace(cfg.AuthAppID) == "" {
		return nil, errors.New("auth: AUTH_APP_ID is required outside dev mode")
	}

	jwksURL := cfg.JWKSURL()
	if jwksURL == "" {
		return nil, errors.New("auth: JWKS URL is required outside dev mode")
	}

	cacheCtx, cancel := context.WithCancel(ctx)
	cache, err := jwk.NewCache(cacheCtx, httprc.NewClient())
	if err != nil {
		cancel()
		return nil, fmt.Errorf("auth: create JWKS cache: %w", err)
	}

	if err := cache.Register(
		cacheCtx,
		jwksURL,
		jwk.WithMinInterval(jwksCacheMinInterval),
		jwk.WithMaxInterval(jwksCacheMaxInterval),
	); err != nil {
		cancel()
		return nil, fmt.Errorf("auth: register JWKS URL: %w", err)
	}

	if _, err := cache.Refresh(cacheCtx, jwksURL); err != nil {
		cancel()
		return nil, fmt.Errorf("auth: fetch initial JWKS: %w", err)
	}

	keySet, err := cache.CachedSet(jwksURL)
	if err != nil {
		cancel()
		return nil, fmt.Errorf("auth: cached JWKS set: %w", err)
	}

	v.jwksURL = jwksURL
	v.cache = cache
	v.keySet = keySet
	v.cacheCtx = cacheCtx
	v.cancel = cancel
	return v, nil
}

// Close stops background JWKS refresh goroutines and is safe to call multiple times.
func (v *Verifier) Close() error {
	if v == nil {
		return nil
	}

	cache := v.cache
	cancel := v.cancel
	v.cache = nil
	v.cancel = nil

	var err error
	if cache != nil {
		err = cache.Shutdown(context.Background())
	}
	if cancel != nil {
		cancel()
	}
	return err
}

// DevMode reports whether dev bypass is active.
func (v *Verifier) DevMode() bool {
	return v.cfg.DevMode()
}

// Verify validates rawToken and returns the authenticated user.
func (v *Verifier) Verify(ctx context.Context, rawToken string) (User, error) {
	rawToken = strings.TrimSpace(rawToken)
	if v.cfg.DevMode() {
		if rawToken == "" || rawToken == devToken {
			return DevUser, nil
		}
	}

	if rawToken == "" {
		return User{}, errors.New("auth: missing token")
	}
	if v.keySet == nil {
		return User{}, errors.New("auth: verifier not configured")
	}

	user, err := v.parseToken(rawToken)
	if err == nil {
		return user, nil
	}

	if v.cache != nil && shouldRefreshJWKS(err) {
		refreshCtx := ctx
		if refreshCtx == nil {
			refreshCtx = v.cacheCtx
		}
		if _, refreshErr := v.cache.Refresh(refreshCtx, v.jwksURL); refreshErr == nil {
			user, retryErr := v.parseToken(rawToken)
			if retryErr == nil {
				return user, nil
			}
			// Prefer the post-refresh error (e.g. bad sig after key found).
			return User{}, retryErr
		}
	}

	return User{}, err
}

// shouldRefreshJWKS reports whether err indicates an unknown kid in the cached
// JWKS (stale set after key rotation). Prefer errors.Is when jwx exposes a typed
// sentinel; until then match the stable jws key_provider message only.
func shouldRefreshJWKS(err error) bool {
	if err == nil {
		return false
	}
	// Case-insensitive: our wrapper and upstream wording should still match.
	return strings.Contains(strings.ToLower(err.Error()), strings.ToLower(jwksMissingKeyIDMsg))
}

func (v *Verifier) parseToken(rawToken string) (User, error) {
	expectedIss := strings.TrimRight(strings.TrimSpace(v.cfg.AuthAPIURL), "/")

	// Build an RS256-only key set before parse. jwt.WithKeySet (jwx/v3) verifies
	// using the JWK's alg field and does NOT trust the JWT/JWS header alg
	// (algorithm-confusion defense). We never pass jws.WithInferAlgorithmFromKey:
	// that option would brute-force RSA algs (RS256/384/512 + PS*) for keys
	// missing alg, which violates our RS256-only policy.
	keySet := rs256KeySet(v.keySet)
	if keySet.Len() == 0 {
		return User{}, errors.New("auth: no RS256 keys in JWKS")
	}

	opts := []jwt.ParseOption{
		jwt.WithKeySet(keySet),
		jwt.WithValidate(true),
		jwt.WithAcceptableSkew(clockSkew),
		// AuthService access tokens always carry exp; reject non-expiring JWTs.
		jwt.WithRequiredClaim(jwt.ExpirationKey),
	}
	if expectedIss != "" {
		opts = append(opts, jwt.WithIssuer(expectedIss))
	}
	if v.cfg.AuthAppID != "" {
		opts = append(opts, jwt.WithAudience(v.cfg.AuthAppID))
	}

	tok, err := jwt.Parse([]byte(rawToken), opts...)
	if err != nil {
		return User{}, fmt.Errorf("auth: invalid token: %w", err)
	}

	sub, ok := tok.Subject()
	if !ok || sub == "" {
		return User{}, errors.New("auth: missing sub claim")
	}

	audiences, ok := tok.Audience()
	if !ok || len(audiences) == 0 {
		return User{}, errors.New("auth: missing aud claim")
	}

	// Prefer configured AUTH_APP_ID when present (multi-aud tokens); fall back to first aud.
	aud := audiences[0]
	if want := v.cfg.AuthAppID; want != "" {
		for _, a := range audiences {
			if a == want {
				aud = want
				break
			}
		}
	}

	user := User{
		Sub: sub,
		Aud: aud,
	}

	var email string
	if err := tok.Get("email", &email); err == nil {
		user.Email = email
	}

	return user, nil
}

// rs256KeySet returns only JWKS entries that explicitly declare alg=RS256.
//
// Strict policy: keys without alg (even if kty=RSA) are REJECTED. Accepting
// alg-less RSA keys would require jws.WithInferAlgorithmFromKey(true), which
// also tries non-RS256 RSA algorithms and widens algorithm-confusion risk.
// AuthService-style JWKS (and Cognito) publish alg=RS256 on signing keys, so
// the strict filter matches the expected IdP.
//
// Verification never treats the token header alg as authoritative; jwx
// jwt.WithKeySet matches kid+alg against the JWK (see library docs).
func rs256KeySet(set jwk.Set) jwk.Set {
	filtered := jwk.NewSet()
	if set == nil {
		return filtered
	}
	want := jwa.RS256().String()
	for i := range set.Len() {
		key, ok := set.Key(i)
		if !ok {
			continue
		}
		alg, ok := key.Algorithm()
		// Reject missing alg and any non-RS256 alg (string compare: KeyAlgorithm is an interface).
		if !ok || alg == nil || alg.String() != want {
			continue
		}
		_ = filtered.AddKey(key)
	}
	return filtered
}
