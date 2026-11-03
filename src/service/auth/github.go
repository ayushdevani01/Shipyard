package auth

import (
	"crypto/hmac"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/url"
	"os"
	"strconv"
	"strings"
	"time"
)

const SessionCookie = "shipyard_session"

type GitHubConfig struct {
	ClientID, ClientSecret, SessionSecret, AppURL, CallbackURL string
	AuthorizeURL, TokenURL, UserURL                            string
	Client                                                     *http.Client
	DevAuth                                                    bool
	LocalDemo                                                  bool
}

func GitHubConfigFromEnv() GitHubConfig {
	appURL := strings.TrimRight(os.Getenv("SHIPYARD_APP_URL"), "/")
	if appURL == "" {
		appURL = "http://127.0.0.1:3100"
	}
	callback := os.Getenv("GITHUB_OAUTH_CALLBACK_URL")
	if callback == "" {
		callback = appURL + "/auth/github/callback"
	}
	return GitHubConfig{ClientID: os.Getenv("GITHUB_OAUTH_CLIENT_ID"), ClientSecret: os.Getenv("GITHUB_OAUTH_CLIENT_SECRET"), SessionSecret: os.Getenv("SHIPYARD_SESSION_SECRET"), AppURL: appURL, CallbackURL: callback, DevAuth: os.Getenv("SHIPYARD_DEV_AUTH") == "1", LocalDemo: os.Getenv("SHIPYARD_LOCAL_DEMO") == "1"}
}

type GitHubAuth struct{ cfg GitHubConfig }
type sessionClaims struct {
	User    User   `json:"user"`
	Expires int64  `json:"expires"`
	Purpose string `json:"purpose"`
}

func NewGitHubAuth(cfg GitHubConfig) (*GitHubAuth, error) {
	if cfg.AppURL == "" {
		cfg.AppURL = "http://127.0.0.1:3100"
	}
	for _, raw := range []string{cfg.AppURL, cfg.CallbackURL} {
		if raw == "" {
			continue
		}
		u, err := url.Parse(raw)
		if err != nil || u.Host == "" || (u.Scheme != "https" && u.Scheme != "http") {
			return nil, errors.New("auth: invalid public URL")
		}
	}
	if cfg.ClientID != "" && (cfg.ClientSecret == "" || len(cfg.SessionSecret) < 32 || cfg.CallbackURL == "") {
		return nil, errors.New("auth: GitHub OAuth requires client secret, callback URL, and a session secret of at least 32 characters")
	}
	if cfg.LocalDemo {
		app, _ := url.Parse(cfg.AppURL)
		if !cfg.DevAuth || !IsLoopbackHost(app.Host) {
			return nil, errors.New("auth: local demo requires explicit dev auth and a loopback app URL")
		}
	}
	if cfg.AuthorizeURL == "" {
		cfg.AuthorizeURL = "https://github.com/login/oauth/authorize"
	}
	if cfg.TokenURL == "" {
		cfg.TokenURL = "https://github.com/login/oauth/access_token"
	}
	if cfg.UserURL == "" {
		cfg.UserURL = "https://api.github.com/user"
	}
	if cfg.Client == nil {
		cfg.Client = &http.Client{Timeout: 15 * time.Second}
	}
	return &GitHubAuth{cfg: cfg}, nil
}

func (g *GitHubAuth) Configured() bool { return g.cfg.ClientID != "" && len(g.cfg.SessionSecret) >= 32 }
func (g *GitHubAuth) AppOrigin() string {
	u, _ := url.Parse(g.cfg.AppURL)
	return u.Scheme + "://" + u.Host
}
func (g *GitHubAuth) secure() bool { return strings.HasPrefix(g.cfg.AppURL, "https://") }
// cookieName adds the __Host- prefix over HTTPS. Browsers reject that prefix on
// any cookie with a Domain attribute, so a sibling subdomain (a deployed project
// under the same registrable domain) cannot plant or overwrite our cookies.
func (g *GitHubAuth) cookieName(name string) string {
	if g.secure() {
		return "__Host-" + name
	}
	return name
}
func (g *GitHubAuth) cookie(name, value string, age int) *http.Cookie {
	return &http.Cookie{Name: g.cookieName(name), Value: value, Path: "/", MaxAge: age, HttpOnly: true, Secure: g.secure(), SameSite: http.SameSiteLaxMode}
}
func nonce() string {
	b := make([]byte, 32)
	if _, err := rand.Read(b); err != nil {
		panic(err)
	}
	return base64.RawURLEncoding.EncodeToString(b)
}
func (g *GitHubAuth) sign(raw string) string {
	h := hmac.New(sha256.New, []byte(g.cfg.SessionSecret))
	_, _ = h.Write([]byte(raw))
	return base64.RawURLEncoding.EncodeToString(h.Sum(nil))
}
func (g *GitHubAuth) seal(v any) string {
	b, _ := json.Marshal(v)
	raw := base64.RawURLEncoding.EncodeToString(b)
	return raw + "." + g.sign(raw)
}
func (g *GitHubAuth) unseal(token string, v any) error {
	raw, sig, ok := strings.Cut(token, ".")
	if !ok || !hmac.Equal([]byte(sig), []byte(g.sign(raw))) {
		return errors.New("auth: invalid signature")
	}
	b, err := base64.RawURLEncoding.DecodeString(raw)
	if err != nil {
		return err
	}
	return json.Unmarshal(b, v)
}

func (g *GitHubAuth) Login(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Cache-Control", "no-store")
	if !g.Configured() {
		http.Error(w, "GitHub sign-in is not configured on this server", http.StatusServiceUnavailable)
		return
	}
	state, verifier := nonce(), nonce()
	flow := struct {
		State, Verifier string
		Expires         int64
	}{state, verifier, time.Now().Add(10 * time.Minute).Unix()}
	http.SetCookie(w, g.cookie("shipyard_oauth", g.seal(flow), 600))
	challenge := sha256.Sum256([]byte(verifier))
	params := url.Values{"client_id": {g.cfg.ClientID}, "redirect_uri": {g.cfg.CallbackURL}, "state": {state}, "code_challenge": {base64.RawURLEncoding.EncodeToString(challenge[:])}, "code_challenge_method": {"S256"}}
	http.Redirect(w, r, g.cfg.AuthorizeURL+"?"+params.Encode(), http.StatusFound)
}

func (g *GitHubAuth) Callback(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Cache-Control", "no-store")
	w.Header().Set("Referrer-Policy", "no-referrer")
	http.SetCookie(w, g.cookie("shipyard_oauth", "", -1))
	fail := func() {
		http.Redirect(w, r, g.cfg.AppURL+"/?auth_error="+url.QueryEscape("GitHub sign-in failed. Please try again."), http.StatusSeeOther)
	}
	if !g.Configured() {
		fail()
		return
	}
	flowCookie, err := r.Cookie(g.cookieName("shipyard_oauth"))
	var flow struct {
		State, Verifier string
		Expires         int64
	}
	if err != nil || g.unseal(flowCookie.Value, &flow) != nil || flow.Expires < time.Now().Unix() || flow.State == "" || !hmac.Equal([]byte(flow.State), []byte(r.URL.Query().Get("state"))) || r.URL.Query().Get("code") == "" {
		fail()
		return
	}
	values := url.Values{"client_id": {g.cfg.ClientID}, "client_secret": {g.cfg.ClientSecret}, "redirect_uri": {g.cfg.CallbackURL}, "code": {r.URL.Query().Get("code")}, "code_verifier": {flow.Verifier}}
	req, err := http.NewRequestWithContext(r.Context(), http.MethodPost, g.cfg.TokenURL, strings.NewReader(values.Encode()))
	if err != nil {
		fail()
		return
	}
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	req.Header.Set("Accept", "application/json")
	resp, err := g.cfg.Client.Do(req)
	if err != nil {
		fail()
		return
	}
	var result struct {
		AccessToken string `json:"access_token"`
	}
	err = json.NewDecoder(io.LimitReader(resp.Body, 1<<20)).Decode(&result)
	_ = resp.Body.Close()
	if err != nil || resp.StatusCode != http.StatusOK || result.AccessToken == "" {
		fail()
		return
	}
	req, err = http.NewRequestWithContext(r.Context(), http.MethodGet, g.cfg.UserURL, nil)
	if err != nil {
		fail()
		return
	}
	req.Header.Set("Authorization", "Bearer "+result.AccessToken)
	req.Header.Set("Accept", "application/vnd.github+json")
	req.Header.Set("User-Agent", "Shipyard")
	resp, err = g.cfg.Client.Do(req)
	if err != nil {
		fail()
		return
	}
	var profile struct {
		ID     int64  `json:"id"`
		Login  string `json:"login"`
		Avatar string `json:"avatar_url"`
	}
	err = json.NewDecoder(io.LimitReader(resp.Body, 1<<20)).Decode(&profile)
	_ = resp.Body.Close()
	if err != nil || resp.StatusCode != http.StatusOK || profile.ID <= 0 || profile.Login == "" {
		fail()
		return
	}
	user := User{Sub: "github:" + strconv.FormatInt(profile.ID, 10), Aud: "shipyard", Login: profile.Login, AvatarURL: profile.Avatar}
	http.SetCookie(w, g.cookie(SessionCookie, g.seal(sessionClaims{User: user, Expires: time.Now().Add(7 * 24 * time.Hour).Unix(), Purpose: "session"}), 7*24*60*60))
	http.Redirect(w, r, g.cfg.AppURL+"/dashboard", http.StatusSeeOther)
}

func (g *GitHubAuth) Authenticate(r *http.Request) (User, error) {
	if g.cfg.LocalDemo {
		if g.localDemoRequest(r) {
			return DevUser, nil
		}
		return User{}, errors.New("auth: local demo only accepts direct loopback requests")
	}
	if g.cfg.DevAuth && tokenFromRequest(r) == "dev" {
		return DevUser, nil
	}
	if !g.Configured() {
		return User{}, errors.New("auth: GitHub not configured")
	}
	cookie, err := r.Cookie(g.cookieName(SessionCookie))
	if err != nil {
		return User{}, err
	}
	var claims sessionClaims
	if g.unseal(cookie.Value, &claims) != nil || claims.Purpose != "session" || claims.Expires <= time.Now().Unix() || !strings.HasPrefix(claims.User.Sub, "github:") || claims.User.Aud != "shipyard" {
		return User{}, errors.New("auth: invalid session")
	}
	return claims.User, nil
}

func (g *GitHubAuth) Middleware(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/health" || r.URL.Path == "/v1/github/webhook" || r.URL.Path == "/auth/github" || r.URL.Path == "/auth/github/callback" || r.URL.Path == "/auth/status" {
			next.ServeHTTP(w, r)
			return
		}
		user, err := g.Authenticate(r)
		if err != nil {
			http.Error(w, "unauthorized", http.StatusUnauthorized)
			return
		}
		if r.Method != "GET" && r.Method != "HEAD" && r.Method != "OPTIONS" {
			origin := r.Header.Get("Origin")
			if origin != g.AppOrigin() && !(g.cfg.DevAuth && tokenFromRequest(r) == "dev" && origin == "") {
				http.Error(w, "forbidden origin", http.StatusForbidden)
				return
			}
		}
		next.ServeHTTP(w, r.WithContext(withUser(r.Context(), user)))
	})
}

func (g *GitHubAuth) Register(mux *http.ServeMux) {
	mux.HandleFunc("GET /auth/github", g.Login)
	mux.HandleFunc("GET /auth/github/callback", g.Callback)
	mux.HandleFunc("GET /auth/status", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		w.Header().Set("Cache-Control", "no-store")
		_ = json.NewEncoder(w).Encode(map[string]bool{"githubConfigured": g.Configured()})
	})
	mux.HandleFunc("GET /auth/me", func(w http.ResponseWriter, r *http.Request) {
		user, _ := UserFromContext(r.Context())
		w.Header().Set("Content-Type", "application/json")
		w.Header().Set("Cache-Control", "no-store")
		_ = json.NewEncoder(w).Encode(user)
	})
	mux.HandleFunc("POST /auth/logout", func(w http.ResponseWriter, r *http.Request) {
		http.SetCookie(w, g.cookie(SessionCookie, "", -1))
		w.WriteHeader(http.StatusNoContent)
	})
}
