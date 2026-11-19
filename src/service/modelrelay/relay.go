package modelrelay

import (
	"bytes"
	"context"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"regexp"
	"strings"
	"sync"
	"time"
)

type provider struct {
	base, header string
}

var providers = map[string]provider{
	"openai":    {"https://api.openai.com/v1", "Authorization"},
	"anthropic": {"https://api.anthropic.com/v1", "X-Api-Key"},
	"google":    {"https://generativelanguage.googleapis.com/v1beta", "X-Goog-Api-Key"},
}

func Supported(id string) bool {
	_, ok := providers[id]
	return ok
}

var modelID = regexp.MustCompile(`^[a-zA-Z0-9][a-zA-Z0-9_.-]{0,159}$`)

func ValidModel(id string) bool { return modelID.MatchString(id) }

const MaxTurn = 20 * time.Minute

type grant struct {
	owner, provider, model string
	expires                time.Time
	remaining              int
}

// Relay keeps upstream keys on the control plane. Agents receive only an
// expiring capability for the provider and model selected for the current turn.
type Relay struct {
	mu     sync.Mutex
	grants map[string]grant
	key    func(context.Context, string, string) (string, error)
	client *http.Client
}

func New(key func(context.Context, string, string) (string, error)) *Relay {
	return &Relay{
		key:    key,
		grants: make(map[string]grant),
		client: &http.Client{Timeout: 3 * time.Minute, CheckRedirect: func(*http.Request, []*http.Request) error {
			return http.ErrUseLastResponse
		}},
	}
}

func (r *Relay) Issue(owner, providerID, model string) (string, func(), error) {
	if owner == "" || !Supported(providerID) || !ValidModel(model) {
		return "", nil, errors.New("invalid model connection")
	}
	var random [32]byte
	if _, err := rand.Read(random[:]); err != nil {
		return "", nil, err
	}
	token := hex.EncodeToString(random[:])
	r.mu.Lock()
	r.grants[token] = grant{owner, providerID, model, time.Now().Add(MaxTurn), 100}
	r.mu.Unlock()
	return token, func() {
		r.mu.Lock()
		delete(r.grants, token)
		r.mu.Unlock()
	}, nil
}

func (r *Relay) Validate(ctx context.Context, providerID, key string) error {
	p, ok := providers[providerID]
	if !ok {
		return errors.New("unknown model provider")
	}
	ctx, cancel := context.WithTimeout(ctx, 8*time.Second)
	defer cancel()
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, p.base+"/models", nil)
	if err != nil {
		return err
	}
	p.authenticate(req, key, "")
	res, err := r.client.Do(req)
	if err != nil {
		return fmt.Errorf("could not reach %s to validate the key", providerID)
	}
	defer res.Body.Close()
	switch res.StatusCode {
	case http.StatusOK:
		return nil
	case http.StatusUnauthorized, http.StatusForbidden:
		return fmt.Errorf("%s rejected the API key", providerID)
	default:
		return fmt.Errorf("%s could not validate the key (HTTP %d)", providerID, res.StatusCode)
	}
}

func (p provider) authenticate(req *http.Request, key, version string) {
	if p.header == "Authorization" {
		key = "Bearer " + key
	}
	req.Header.Set(p.header, key)
	if p.header == "X-Api-Key" {
		if version == "" {
			version = "2023-06-01"
		}
		req.Header.Set("Anthropic-Version", version)
	}
}

func (r *Relay) Serve(w http.ResponseWriter, req *http.Request, providerID, path string) {
	w.Header().Set("Cache-Control", "no-store")
	p, ok := providers[providerID]
	if !ok || req.Method != http.MethodPost {
		http.NotFound(w, req)
		return
	}
	token := req.Header.Get(p.header)
	if p.header == "Authorization" {
		token, _ = strings.CutPrefix(token, "Bearer ")
	} else if token == "" {
		token, _ = strings.CutPrefix(req.Header.Get("Authorization"), "Bearer ")
	}
	if token == "" && providerID == "google" {
		token = req.URL.Query().Get("key")
	}
	r.mu.Lock()
	g, ok := r.grants[token]
	if ok && g.provider == providerID && time.Now().Before(g.expires) && g.remaining > 0 {
		g.remaining--
		r.grants[token] = g
	} else {
		ok = false
	}
	r.mu.Unlock()
	if !ok {
		http.Error(w, "Model connection expired or unavailable", http.StatusUnauthorized)
		return
	}
	body, err := io.ReadAll(http.MaxBytesReader(w, req.Body, 16<<20))
	if err != nil {
		http.Error(w, "Model request exceeds the size limit", http.StatusRequestEntityTooLarge)
		return
	}
	body, ok = scopedRequest(g, path, body)
	if !ok {
		http.Error(w, "Model request does not match the selected provider and model", http.StatusForbidden)
		return
	}
	key, err := r.key(req.Context(), g.owner, g.provider)
	if err != nil || key == "" {
		http.Error(w, "Model provider is disconnected", http.StatusUnauthorized)
		return
	}
	target := p.base + "/" + path
	if providerID == "google" && strings.HasSuffix(path, ":streamGenerateContent") {
		target += "?alt=sse"
	}
	ctx, cancel := context.WithDeadline(req.Context(), g.expires)
	defer cancel()
	upstream, err := http.NewRequestWithContext(ctx, http.MethodPost, target, bytes.NewReader(body))
	if err != nil {
		http.Error(w, "Invalid model request", http.StatusBadRequest)
		return
	}
	upstream.Header.Set("Content-Type", "application/json")
	p.authenticate(upstream, key, req.Header.Get("Anthropic-Version"))
	if providerID == "anthropic" {
		if beta := req.Header.Get("Anthropic-Beta"); beta != "" {
			upstream.Header.Set("Anthropic-Beta", beta)
		}
	}
	res, err := r.client.Do(upstream)
	if err != nil {
		http.Error(w, "Model provider unavailable", http.StatusBadGateway)
		return
	}
	defer res.Body.Close()
	if res.StatusCode < 200 || res.StatusCode >= 300 {
		code := res.StatusCode
		if code < 400 || code > 599 {
			code = http.StatusBadGateway
		}
		http.Error(w, fmt.Sprintf("Model provider returned HTTP %d", code), code)
		return
	}
	w.Header().Set("Content-Type", res.Header.Get("Content-Type"))
	w.Header().Set("X-Accel-Buffering", "no")
	w.WriteHeader(res.StatusCode)
	controller := http.NewResponseController(w)
	_ = controller.Flush()
	buf := make([]byte, 32<<10)
	for {
		n, err := res.Body.Read(buf)
		if n > 0 {
			if _, writeErr := w.Write(buf[:n]); writeErr != nil {
				return
			}
			_ = controller.Flush()
		}
		if err != nil {
			return
		}
	}
}

func scopedRequest(g grant, path string, body []byte) ([]byte, bool) {
	if g.provider == "google" {
		return body, path == "models/"+g.model+":generateContent" || path == "models/"+g.model+":streamGenerateContent"
	}
	switch g.provider {
	case "openai":
		if path != "responses" && path != "chat/completions" {
			return nil, false
		}
	case "anthropic":
		if path != "messages" && path != "messages/count_tokens" {
			return nil, false
		}
	default:
		return nil, false
	}
	var input map[string]json.RawMessage
	if json.Unmarshal(body, &input) != nil {
		return nil, false
	}
	var model string
	if json.Unmarshal(input["model"], &model) != nil || model != g.model {
		return nil, false
	}
	// Send a single unambiguous model field even if the client repeated it.
	delete(input, "model")
	for field := range input {
		if strings.EqualFold(field, "model") {
			return nil, false
		}
	}
	input["model"], _ = json.Marshal(model)
	normalized, err := json.Marshal(input)
	return normalized, err == nil
}
