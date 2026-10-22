package githubapp

import (
	"context"
	"crypto/rsa"
	"crypto/x509"
	"encoding/json"
	"encoding/pem"
	"fmt"
	"io"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/lestrrat-go/jwx/v3/jwa"
	"github.com/lestrrat-go/jwx/v3/jwk"
	"github.com/lestrrat-go/jwx/v3/jwt"
)

const (
	defaultAPIBaseURL = "https://api.github.com"
	// userAgent is required by the GitHub REST API; requests without one are rejected.
	userAgent = "shipyard-githubapp"
	// jwtClockSkew backs IssuedAt up so minor clock drift does not reject the JWT.
	jwtClockSkew = 60 * time.Second
	// jwtTTL must stay ≤10m per GitHub App JWT rules.
	jwtTTL = 9 * time.Minute
)

// Config holds GitHub App credentials. This package implements GitHub Apps,
// not OAuth Apps — ClientID and ClientSecret must remain empty.
type Config struct {
	AppID         int64
	PrivateKeyPEM []byte
	APIBaseURL    string
	HTTPClient    *http.Client

	ClientID     string
	ClientSecret string
}

// App authenticates as a GitHub App using RS256 JWTs.
type App struct {
	appID      int64
	privateKey *rsa.PrivateKey
	apiBaseURL string
	httpClient *http.Client
}

// New validates GitHub App configuration and parses the RSA private key PEM.
func New(cfg Config) (*App, error) {
	if cfg.ClientID != "" || cfg.ClientSecret != "" {
		return nil, ErrOAuthConfig
	}
	if cfg.AppID == 0 {
		return nil, fmt.Errorf("githubapp: AppID is required")
	}
	if len(cfg.PrivateKeyPEM) == 0 {
		return nil, fmt.Errorf("githubapp: PrivateKeyPEM is required")
	}

	block, _ := pem.Decode(cfg.PrivateKeyPEM)
	if block == nil {
		return nil, fmt.Errorf("githubapp: invalid private key PEM")
	}

	key, err := x509.ParsePKCS8PrivateKey(block.Bytes)
	if err != nil {
		key, err = x509.ParsePKCS1PrivateKey(block.Bytes)
		if err != nil {
			return nil, fmt.Errorf("githubapp: parse private key: %w", err)
		}
	}

	priv, ok := key.(*rsa.PrivateKey)
	if !ok {
		return nil, fmt.Errorf("githubapp: private key must be RSA")
	}

	baseURL := cfg.APIBaseURL
	if baseURL == "" {
		baseURL = defaultAPIBaseURL
	}

	hc := cfg.HTTPClient
	if hc == nil {
		hc = http.DefaultClient
	}

	return &App{
		appID:      cfg.AppID,
		privateKey: priv,
		apiBaseURL: strings.TrimRight(baseURL, "/"),
		httpClient: hc,
	}, nil
}

// CreateJWT returns a short-lived RS256 JWT for GitHub App authentication.
// Claims follow GitHub App rules: iss=App ID, iat skewed back for clock drift,
// exp ≤10 minutes ahead, signed with RS256.
func (a *App) CreateJWT(now time.Time) (string, error) {
	if a.privateKey == nil {
		return "", fmt.Errorf("githubapp: invalid private key")
	}

	tok, err := jwt.NewBuilder().
		Issuer(strconv.FormatInt(a.appID, 10)).
		IssuedAt(now.Add(-jwtClockSkew)).
		Expiration(now.Add(jwtTTL)).
		Build()
	if err != nil {
		return "", fmt.Errorf("githubapp: build jwt: %w", err)
	}

	privJWK, err := jwk.Import(a.privateKey)
	if err != nil {
		return "", fmt.Errorf("githubapp: import private key: %w", err)
	}

	signed, err := jwt.Sign(tok, jwt.WithKey(jwa.RS256(), privJWK))
	if err != nil {
		return "", fmt.Errorf("githubapp: sign jwt: %w", err)
	}
	return string(signed), nil
}

// InstallationAccessToken exchanges a GitHub App JWT for an installation token
// via POST /app/installations/{id}/access_tokens (Authorization: Bearer JWT).
func (a *App) InstallationAccessToken(ctx context.Context, installationID int64) (string, time.Time, error) {
	if installationID <= 0 {
		return "", time.Time{}, fmt.Errorf("githubapp: installationID is required")
	}

	jwtToken, err := a.CreateJWT(time.Now())
	if err != nil {
		return "", time.Time{}, err
	}

	url := fmt.Sprintf("%s/app/installations/%d/access_tokens", a.apiBaseURL, installationID)
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, url, http.NoBody)
	if err != nil {
		return "", time.Time{}, fmt.Errorf("githubapp: create request: %w", err)
	}
	setGitHubHeaders(req)
	req.Header.Set("Authorization", "Bearer "+jwtToken)

	resp, err := a.httpClient.Do(req)
	if err != nil {
		return "", time.Time{}, fmt.Errorf("githubapp: installation token request: %w", err)
	}
	defer resp.Body.Close()

	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		body, _ := io.ReadAll(io.LimitReader(resp.Body, 4096))
		return "", time.Time{}, fmt.Errorf("githubapp: installation token HTTP %d: %s", resp.StatusCode, strings.TrimSpace(string(body)))
	}

	var payload struct {
		Token     string    `json:"token"`
		ExpiresAt time.Time `json:"expires_at"`
	}
	if err := json.NewDecoder(resp.Body).Decode(&payload); err != nil {
		return "", time.Time{}, fmt.Errorf("githubapp: decode installation token: %w", err)
	}
	if payload.Token == "" {
		return "", time.Time{}, fmt.Errorf("githubapp: empty installation token")
	}
	return payload.Token, payload.ExpiresAt, nil
}

func setGitHubHeaders(req *http.Request) {
	req.Header.Set("Accept", "application/vnd.github+json")
	req.Header.Set("X-GitHub-Api-Version", "2026-03-10")
	req.Header.Set("User-Agent", userAgent)
}
