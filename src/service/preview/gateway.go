package preview

import (
	"context"
	"crypto/hmac"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"log"
	"net/http"
	"net/http/httputil"
	"net/url"
	"strings"
	"sync"
	"time"
)

type Target struct {
	URL     *url.URL
	Headers http.Header
}
type Resolve func(context.Context, string, string, string) (Target, error)
type claims struct {
	Owner, Aud, Project string
	Expires             int64
}
type ticket struct {
	claims  claims
	expires time.Time
	// used is set on redemption. The entry is kept briefly (see Issue) so a replay
	// can be told apart from an unknown or expired ticket in the logs. Tickets stay
	// single-use.
	used time.Time
}
type Gateway struct {
	BaseURL string
	resolve Resolve
	key     []byte
	mu      sync.Mutex
	tickets map[string]ticket
}

func New(baseURL string, resolve Resolve) (*Gateway, error) {
	u, err := url.Parse(baseURL)
	if err != nil || u.Host == "" || u.User != nil || u.RawQuery != "" || u.Fragment != "" || resolve == nil || (u.Scheme != "http" && u.Scheme != "https") || (u.Path != "" && u.Path != "/") {
		return nil, errors.New("preview: base URL must be a dedicated HTTP(S) origin")
	}
	key := make([]byte, 32)
	if _, err := rand.Read(key); err != nil {
		return nil, err
	}
	return &Gateway{BaseURL: strings.TrimRight(baseURL, "/"), resolve: resolve, key: key, tickets: make(map[string]ticket)}, nil
}

// ticketTombstone is how long a redeemed or expired ticket is remembered, only to
// log why a later attempt was refused.
const ticketTombstone = 10 * time.Minute

func (g *Gateway) Issue(owner, aud, project string) string {
	b := make([]byte, 32)
	_, _ = rand.Read(b)
	token := base64.RawURLEncoding.EncodeToString(b)
	g.mu.Lock()
	defer g.mu.Unlock()
	for key, t := range g.tickets {
		if time.Now().After(t.expires.Add(ticketTombstone)) {
			delete(g.tickets, key)
		}
	}
	g.tickets[token] = ticket{claims: claims{owner, aud, project, time.Now().Add(time.Hour).Unix()}, expires: time.Now().Add(time.Minute)}
	return g.BaseURL + "/p/" + url.PathEscape(project) + "/?ticket=" + token
}

func (g *Gateway) seal(c claims) string {
	b, _ := json.Marshal(c)
	raw := base64.RawURLEncoding.EncodeToString(b)
	h := hmac.New(sha256.New, g.key)
	_, _ = h.Write([]byte(raw))
	return raw + "." + base64.RawURLEncoding.EncodeToString(h.Sum(nil))
}
func (g *Gateway) unseal(token string) (claims, error) {
	var c claims
	raw, sig, ok := strings.Cut(token, ".")
	if !ok {
		return c, errors.New("invalid grant")
	}
	h := hmac.New(sha256.New, g.key)
	_, _ = h.Write([]byte(raw))
	expected := base64.RawURLEncoding.EncodeToString(h.Sum(nil))
	if !hmac.Equal([]byte(expected), []byte(sig)) {
		return c, errors.New("invalid grant")
	}
	b, err := base64.RawURLEncoding.DecodeString(raw)
	if err != nil {
		return c, err
	}
	err = json.Unmarshal(b, &c)
	if c.Expires <= time.Now().Unix() {
		return c, errors.New("expired grant")
	}
	return c, err
}

func (g *Gateway) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Referrer-Policy", "no-referrer")
	w.Header().Set("Cache-Control", "no-store")
	if strings.EqualFold(r.Header.Get("Upgrade"), "websocket") && r.Header.Get("Origin") != "" && r.Header.Get("Origin") != g.BaseURL {
		http.Error(w, "forbidden preview origin", http.StatusForbidden)
		return
	}
	parts := strings.SplitN(strings.TrimPrefix(r.URL.Path, "/"), "/", 3)
	if len(parts) < 2 || parts[0] != "p" || parts[1] == "" || strings.ContainsAny(parts[1], ".\\") {
		http.NotFound(w, r)
		return
	}
	project := parts[1]
	prefix := "/p/" + project
	name := "shipyard_preview"
	if raw := r.URL.Query().Get("ticket"); raw != "" {
		now := time.Now()
		g.mu.Lock()
		t, ok := g.tickets[raw]
		reason := ""
		switch {
		case !ok:
			reason = "unknown (never issued, already cleaned up, or the gateway restarted)"
		case !t.used.IsZero():
			reason = fmt.Sprintf("already used %s ago", now.Sub(t.used).Round(time.Millisecond))
		case now.After(t.expires):
			reason = fmt.Sprintf("expired %s ago", now.Sub(t.expires).Round(time.Second))
		case t.claims.Project != project:
			reason = "wrong project"
		default:
			t.used = now
			g.tickets[raw] = t
		}
		g.mu.Unlock()
		if reason != "" {
			// Never log the ticket itself.
			log.Printf("preview: ticket rejected project=%s reason=%s", project, reason)
			http.Error(w, "Preview link expired. Reload the preview from Shipyard.", 401)
			return
		}
		secure := strings.HasPrefix(g.BaseURL, "https:")
		sameSite := http.SameSiteLaxMode
		if secure {
			sameSite = http.SameSiteNoneMode
		}
		http.SetCookie(w, &http.Cookie{Name: name, Value: g.seal(t.claims), Path: prefix, MaxAge: 3600, HttpOnly: true, Secure: secure, SameSite: sameSite, Partitioned: secure})
		clean := *r.URL
		q := clean.Query()
		q.Del("ticket")
		clean.RawQuery = q.Encode()
		http.Redirect(w, r, clean.String(), http.StatusSeeOther)
		return
	}
	cookie, err := r.Cookie(name)
	if err != nil {
		http.Error(w, "Open this preview from Shipyard.", 401)
		return
	}
	c, err := g.unseal(cookie.Value)
	if err != nil || c.Project != project {
		http.Error(w, "Preview session expired. Reload it from Shipyard.", 401)
		return
	}
	target, err := g.resolve(r.Context(), c.Owner, c.Aud, project)
	if err != nil || target.URL == nil {
		http.Error(w, "Preview is starting or unavailable. Retry from Shipyard.", http.StatusBadGateway)
		return
	}
	proxy := &httputil.ReverseProxy{
		Rewrite: func(p *httputil.ProxyRequest) {
			p.SetURL(target.URL)
			p.SetXForwarded()
			p.Out.Header.Del("Authorization")
			p.Out.Header.Del("Cookie")
			for _, cookie := range p.In.Cookies() {
				if !strings.HasPrefix(cookie.Name, "shipyard_") {
					p.Out.AddCookie(cookie)
				}
			}
			for key, values := range target.Headers {
				p.Out.Header[key] = values
			}
		},
		ModifyResponse: func(response *http.Response) error {
			cookies := response.Cookies()
			response.Header.Del("Set-Cookie")
			for _, cookie := range cookies {
				if strings.HasPrefix(cookie.Name, "shipyard_") {
					continue
				}
				cookie.Domain = ""
				cookie.Path = prefix
				response.Header.Add("Set-Cookie", cookie.String())
			}
			response.Header.Set("Referrer-Policy", "no-referrer")
			response.Header.Set("Cache-Control", "no-store")
			return nil
		},
		ErrorHandler: func(w http.ResponseWriter, _ *http.Request, _ error) {
			http.Error(w, "Preview temporarily unavailable", http.StatusBadGateway)
		},
		FlushInterval: -1,
	}
	proxy.ServeHTTP(w, r)
}
