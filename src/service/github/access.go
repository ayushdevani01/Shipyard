package githubapp

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/ayushdevani01/shipyard/src/repo"
	"github.com/ayushdevani01/shipyard/src/service/secrets"
)

type RepositoryApp struct {
	App                          *App
	ClientID, ClientSecret, Slug string
}

type Workspace interface {
	ImportRepository(context.Context, string, string, string, Repository, map[string][]byte) (*repo.Project, error)
	RepositorySnapshot(context.Context, string, string, string) (map[string][]byte, error)
}

type AccessConfig struct {
	Import, Publish                    RepositoryApp
	Store                              repo.Store
	Envelope                           *secrets.Envelope
	Workspace                          Workspace
	AppURL                             string
	HTTPClient                         *http.Client
	APIBaseURL, AuthorizeURL, TokenURL string
}

// Access keeps repository authorization separate from identity and from agents.
type Access struct {
	cfg     AccessConfig
	mu      sync.Mutex
	flows   map[string]oauthFlow
	tokenMu sync.Mutex
}

func NewAccess(cfg AccessConfig) *Access {
	if cfg.APIBaseURL == "" {
		cfg.APIBaseURL = defaultAPIBaseURL
	}
	if cfg.AuthorizeURL == "" {
		cfg.AuthorizeURL = "https://github.com/login/oauth/authorize"
	}
	if cfg.TokenURL == "" {
		cfg.TokenURL = "https://github.com/login/oauth/access_token"
	}
	if cfg.HTTPClient == nil {
		cfg.HTTPClient = &http.Client{Timeout: 30 * time.Second, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
	}
	cfg.AppURL = strings.TrimRight(cfg.AppURL, "/")
	return &Access{cfg: cfg, flows: make(map[string]oauthFlow)}
}

// LoadRepositoryApp reads credentials locally; values never leave the API host.
func LoadRepositoryApp(prefix string) (RepositoryApp, error) {
	clientID := os.Getenv(prefix + "_CLIENT_ID")
	if clientID == "" {
		return RepositoryApp{}, nil
	}
	id, err := strconv.ParseInt(os.Getenv(prefix+"_APP_ID"), 10, 64)
	if err != nil {
		return RepositoryApp{}, fmt.Errorf("%s_APP_ID is invalid", prefix)
	}
	key, err := os.ReadFile(os.Getenv(prefix + "_PRIVATE_KEY_FILE"))
	if err != nil {
		return RepositoryApp{}, fmt.Errorf("%s private key is unavailable", prefix)
	}
	secret, slug := os.Getenv(prefix+"_CLIENT_SECRET"), os.Getenv(prefix+"_SLUG")
	if secret == "" || slug == "" {
		return RepositoryApp{}, fmt.Errorf("%s client secret and slug are required", prefix)
	}
	app, err := New(Config{AppID: id, PrivateKeyPEM: key, HTTPClient: &http.Client{Timeout: 30 * time.Second}})
	return RepositoryApp{App: app, ClientID: clientID, ClientSecret: secret, Slug: slug}, err
}

func (s *Access) app(purpose string) (RepositoryApp, error) {
	var app RepositoryApp
	switch purpose {
	case "import":
		app = s.cfg.Import
	case "publish":
		app = s.cfg.Publish
	default:
		return app, fail(400, "Unknown GitHub purpose")
	}
	if app.App == nil || app.ClientID == "" || app.ClientSecret == "" || app.Slug == "" || s.cfg.Envelope == nil || s.cfg.Store == nil {
		return app, fail(503, "This GitHub App has not been configured. Run the GitHub setup helper.")
	}
	return app, nil
}

type accessError struct {
	status  int
	message string
}

func (e *accessError) Error() string        { return e.message }
func fail(status int, message string) error { return &accessError{status, message} }

func (s *Access) api(ctx context.Context, token, method, path string, body, out any) error {
	return s.request(ctx, s.cfg.APIBaseURL+path, token, method, body, out)
}

func (s *Access) request(ctx context.Context, target, token, method string, body, out any) error {
	var data []byte
	var err error
	if body != nil {
		data, err = json.Marshal(body)
		if err != nil {
			return err
		}
	}
	req, err := http.NewRequestWithContext(ctx, method, target, bytes.NewReader(data))
	if err != nil {
		return err
	}
	setGitHubHeaders(req)
	if token != "" {
		req.Header.Set("Authorization", "Bearer "+token)
	}
	if body != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	resp, err := s.cfg.HTTPClient.Do(req)
	if err != nil {
		return fail(502, "GitHub is unavailable. Try again.")
	}
	defer resp.Body.Close()
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		switch resp.StatusCode {
		case 401:
			return fail(401, "GitHub authorization expired or was revoked. Reconnect this App.")
		case 403, 404:
			return fail(403, "GitHub access is unavailable. Check the selected repositories and your repository permissions.")
		case 409, 422:
			return fail(409, "GitHub rejected the update. Refresh the repository before publishing; no force push was attempted.")
		default:
			return fail(502, "GitHub could not complete the request.")
		}
	}
	if out == nil {
		return nil
	}
	if json.NewDecoder(io.LimitReader(resp.Body, 6<<20)).Decode(out) != nil {
		return fail(502, "GitHub returned an invalid response.")
	}
	return nil
}

type oauthTokens struct {
	Access           string    `json:"access_token"`
	Refresh          string    `json:"refresh_token"`
	ExpiresIn        int64     `json:"expires_in"`
	RefreshExpiresIn int64     `json:"refresh_token_expires_in"`
	ExpiresAt        time.Time `json:"expires_at"`
	RefreshExpiresAt time.Time `json:"refresh_expires_at"`
}

func (s *Access) saveTokens(ctx context.Context, owner, purpose string, t oauthTokens) error {
	raw, err := json.Marshal(t)
	if err != nil {
		return err
	}
	blob, err := s.cfg.Envelope.EncryptString(string(raw))
	if err != nil {
		return err
	}
	return s.cfg.Store.SetGitHubConnection(ctx, owner, purpose, string(blob))
}

func (s *Access) token(ctx context.Context, owner, purpose string) (string, error) {
	app, err := s.app(purpose)
	if err != nil {
		return "", err
	}
	// Refresh tokens rotate; serialize refresh and disconnect within this API process.
	s.tokenMu.Lock()
	defer s.tokenMu.Unlock()
	stored, err := s.cfg.Store.GetGitHubConnection(ctx, owner, purpose)
	if errors.Is(err, repo.ErrNotFound) {
		return "", fail(401, "Connect the GitHub "+purpose+" App first.")
	}
	if err != nil {
		return "", err
	}
	raw, err := s.cfg.Envelope.DecryptString(secrets.EncryptedBlob(stored))
	if err != nil {
		return "", err
	}
	var t oauthTokens
	if json.Unmarshal([]byte(raw), &t) != nil || t.Access == "" {
		return "", fail(401, "Reconnect the GitHub App.")
	}
	if time.Now().Add(time.Minute).Before(t.ExpiresAt) {
		return t.Access, nil
	}
	if t.Refresh == "" || !time.Now().Before(t.RefreshExpiresAt) {
		return "", fail(401, "GitHub authorization expired. Reconnect this App.")
	}
	var next oauthTokens
	err = s.request(ctx, s.cfg.TokenURL, "", http.MethodPost, map[string]string{"client_id": app.ClientID, "client_secret": app.ClientSecret, "grant_type": "refresh_token", "refresh_token": t.Refresh}, &next)
	if err != nil {
		return "", err
	}
	if !next.setExpiry() {
		return "", fail(401, "GitHub authorization expired. Reconnect this App.")
	}
	if err = s.saveTokens(ctx, owner, purpose, next); err != nil {
		return "", err
	}
	return next.Access, nil
}

func (t *oauthTokens) setExpiry() bool {
	if t.Access == "" || t.ExpiresIn <= 0 {
		return false
	}
	t.ExpiresAt = time.Now().Add(time.Duration(t.ExpiresIn) * time.Second)
	if t.Refresh != "" && t.RefreshExpiresIn > 0 {
		t.RefreshExpiresAt = time.Now().Add(time.Duration(t.RefreshExpiresIn) * time.Second)
	}
	return true
}
