package githubapp

import (
	"crypto/hmac"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"

	"github.com/ayushdevani01/shipyard/src/service/auth"
)

type oauthFlow struct {
	Owner, Purpose, Verifier, Return string
	Expires                          time.Time
}

func randomState() string {
	var b [32]byte
	if _, err := rand.Read(b[:]); err != nil {
		panic(err)
	}
	return base64.RawURLEncoding.EncodeToString(b[:])
}
func (s *Access) callbackURL(purpose string) string {
	return s.cfg.AppURL + "/api/v1/github/" + purpose + "/callback"
}
func (s *Access) flowCookie(purpose, value string, age int) *http.Cookie {
	return &http.Cookie{Name: "shipyard_github_" + purpose, Value: value, MaxAge: age, Path: "/", HttpOnly: true, SameSite: http.SameSiteLaxMode, Secure: strings.HasPrefix(s.cfg.AppURL, "https://")}
}
func githubIdentity(r *http.Request) (auth.User, error) {
	u, ok := auth.UserFromContext(r.Context())
	id, err := strconv.ParseInt(strings.TrimPrefix(u.Sub, "github:"), 10, 64)
	if !ok || !strings.HasPrefix(u.Sub, "github:") || err != nil || id <= 0 || u.Aud != "shipyard" {
		return u, fail(403, "Sign in with GitHub to connect repositories. Local playground projects remain separate.")
	}
	return u, nil
}

func (s *Access) start(w http.ResponseWriter, r *http.Request) {
	u, err := githubIdentity(r)
	if err != nil {
		accessJSONError(w, err)
		return
	}
	purpose := r.PathValue("purpose")
	app, err := s.app(purpose)
	if err != nil {
		accessJSONError(w, err)
		return
	}
	back := r.URL.Query().Get("return")
	if back != "/dashboard" && !validProjectReturn(back) {
		back = "/dashboard"
	}
	state, verifier := randomState(), randomState()
	s.mu.Lock()
	for key, flow := range s.flows {
		if time.Now().After(flow.Expires) {
			delete(s.flows, key)
		}
	}
	if len(s.flows) >= 1024 {
		s.mu.Unlock()
		accessJSONError(w, fail(429, "Too many pending authorizations. Try again shortly."))
		return
	}
	s.flows[state] = oauthFlow{Owner: u.Sub, Purpose: purpose, Verifier: verifier, Return: back, Expires: time.Now().Add(10 * time.Minute)}
	s.mu.Unlock()
	http.SetCookie(w, s.flowCookie(purpose, state, 600))
	challenge := sha256.Sum256([]byte(verifier))
	q := url.Values{"client_id": {app.ClientID}, "redirect_uri": {s.callbackURL(purpose)}, "state": {state}, "scope": {"offline_access"}, "code_challenge": {base64.RawURLEncoding.EncodeToString(challenge[:])}, "code_challenge_method": {"S256"}}
	http.Redirect(w, r, s.cfg.AuthorizeURL+"?"+q.Encode(), http.StatusFound)
}

func validProjectReturn(path string) bool {
	if !strings.HasPrefix(path, "/projects/") {
		return false
	}
	part := strings.TrimPrefix(path, "/projects/")
	if len(part) > 64 || part == "" {
		return false
	}
	for _, c := range part {
		if c != '-' && (c < 'a' || c > 'z') && (c < '0' || c > '9') {
			return false
		}
	}
	return true
}

func (s *Access) callback(w http.ResponseWriter, r *http.Request) {
	u, err := githubIdentity(r)
	if err != nil {
		accessJSONError(w, err)
		return
	}
	purpose := r.PathValue("purpose")
	app, err := s.app(purpose)
	if err != nil {
		accessJSONError(w, err)
		return
	}
	w.Header().Set("Referrer-Policy", "no-referrer")
	state := r.URL.Query().Get("state")
	cookie, cookieErr := r.Cookie("shipyard_github_" + purpose)
	s.mu.Lock()
	flow, ok := s.flows[state]
	valid := ok && cookieErr == nil && hmac.Equal([]byte(cookie.Value), []byte(state)) && flow.Owner == u.Sub && flow.Purpose == purpose && time.Now().Before(flow.Expires)
	if valid {
		delete(s.flows, state)
	}
	s.mu.Unlock()
	http.SetCookie(w, s.flowCookie(purpose, "", -1))
	if !valid {
		accessJSONError(w, fail(400, "Invalid or expired GitHub authorization. Start again."))
		return
	}
	back := s.cfg.AppURL + flow.Return
	failed := func() {
		http.Redirect(w, r, back+"?github_error="+url.QueryEscape("GitHub authorization failed. Try again with the same GitHub account."), http.StatusSeeOther)
	}
	code := r.URL.Query().Get("code")
	if code == "" {
		failed()
		return
	}
	var tokens oauthTokens
	err = s.request(r.Context(), s.cfg.TokenURL, "", http.MethodPost, map[string]string{"client_id": app.ClientID, "client_secret": app.ClientSecret, "redirect_uri": s.callbackURL(purpose), "code": code, "code_verifier": flow.Verifier}, &tokens)
	if err != nil || !tokens.setExpiry() {
		failed()
		return
	}
	var profile struct {
		ID int64 `json:"id"`
	}
	if s.api(r.Context(), tokens.Access, http.MethodGet, "/user", nil, &profile) != nil || u.Sub != "github:"+strconv.FormatInt(profile.ID, 10) {
		failed()
		return
	}
	s.tokenMu.Lock()
	err = s.saveTokens(r.Context(), u.Sub, purpose, tokens)
	s.tokenMu.Unlock()
	if err != nil {
		failed()
		return
	}
	http.Redirect(w, r, back+"?github_connected="+purpose, http.StatusSeeOther)
}
