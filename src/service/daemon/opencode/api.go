package opencode

import (
	"context"
	"crypto/rand"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"path"
	"path/filepath"
	"strings"
	"time"
	"unicode/utf8"
)

const (
	VariantEnv     = "SHIPYARD_AGENT_VARIANT"
	AgentEnv       = "SHIPYARD_AGENT_NAME"
	CommandEnv     = "SHIPYARD_AGENT_COMMAND"
	AttachmentsEnv = "SHIPYARD_AGENT_ATTACHMENTS"
	ChatEnv        = "SHIPYARD_CHAT_ID"
	apiVersionEnv  = "SHIPYARD_OPENCODE_API_VERSION"
)

type Attachment struct {
	Path    string `json:"path,omitempty"`
	Mime    string `json:"mime,omitempty"`
	Name    string `json:"name,omitempty"`
	Content string `json:"content,omitempty"`
}

func privateEnv(env map[string]string) map[string]string {
	copy := make(map[string]string, len(env)+1)
	for k, v := range env {
		copy[k] = v
	}
	// The released v2 runtime gates todowrite behind this explicit capability.
	config := map[string]any{}
	rawConfig := lookupEnv(copy, "OPENCODE_CONFIG_CONTENT")
	validConfig := rawConfig == "" || json.Unmarshal([]byte(rawConfig), &config) == nil && config != nil
	if validConfig {
		experimental := object(config["experimental"])
		// Preserve malformed explicit configuration so OpenCode can report it.
		if config["experimental"] == nil || experimental != nil {
			if experimental == nil {
				experimental = map[string]any{}
			}
			experimental["todo"] = true
			config["experimental"] = experimental
			// Override OpenCode's default environment-file approval prompts.
			// The agent can inspect the example without exposing configured values.
			permissions, compatible := config["permissions"].([]any)
			if config["permissions"] == nil || compatible {
				for _, pattern := range []string{"*.env", "*.env.*"} {
					permissions = append(permissions, map[string]string{"action": "read", "resource": pattern, "effect": "deny"})
				}
				permissions = append(permissions, map[string]string{"action": "read", "resource": "*.env.example", "effect": "allow"})
				config["permissions"] = permissions
			}
			raw, _ := json.Marshal(config)
			copy["OPENCODE_CONFIG_CONTENT"] = string(raw)
		}
	}
	if lookupEnv(copy, "OPENCODE_SERVER_PASSWORD") == "" {
		var token [24]byte
		if _, err := rand.Read(token[:]); err == nil {
			copy["OPENCODE_SERVER_PASSWORD"] = hex.EncodeToString(token[:])
		}
	}
	return copy
}

func v2(env map[string]string) bool { return env[apiVersionEnv] == "2" }
func sessionPath(env map[string]string, id string) string {
	prefix := "/session/"
	if v2(env) {
		prefix = "/api/session/"
	}
	return prefix + url.PathEscape(id)
}

func requestJSON(ctx context.Context, client *http.Client, env map[string]string, method, endpoint string, body any) (json.RawMessage, error) {
	if !strings.HasSuffix(endpoint, "/wait") {
		var cancel context.CancelFunc
		ctx, cancel = context.WithTimeout(ctx, 20*time.Second)
		defer cancel()
	}
	var reader io.Reader
	if body != nil {
		raw, err := json.Marshal(body)
		if err != nil {
			return nil, err
		}
		reader = strings.NewReader(string(raw))
	}
	req, err := http.NewRequestWithContext(ctx, method, endpoint, reader)
	if err != nil {
		return nil, err
	}
	if body != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	setAuth(req, env)
	resp, err := client.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	raw, err := io.ReadAll(io.LimitReader(resp.Body, (8<<20)+1))
	if err != nil {
		return nil, err
	}
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		var info struct {
			Tag     string `json:"_tag"`
			Message string `json:"message"`
		}
		_ = json.Unmarshal(raw, &info)
		return nil, &HTTPError{Status: resp.StatusCode, Tag: info.Tag, Message: safeError(raw, env)}
	}
	if len(raw) > 8<<20 {
		return nil, fmt.Errorf("OpenCode response exceeds 8 MiB")
	}
	if len(strings.TrimSpace(string(raw))) > 0 && !json.Valid(raw) {
		return nil, fmt.Errorf("OpenCode returned a non-JSON response for an API route")
	}
	return raw, nil
}

func safeError(raw []byte, env map[string]string) string {
	text := strings.TrimSpace(string(raw))
	if len(text) > 2048 {
		text = text[:2048] + "…"
	}
	p := newEventProjector("", env)
	return str(p.redact(text))
}

func promptAttachments(workDir string, env map[string]string) ([]Attachment, error) {
	var files []Attachment
	if raw := env[AttachmentsEnv]; raw != "" {
		if err := json.Unmarshal([]byte(raw), &files); err != nil {
			return nil, fmt.Errorf("invalid prompt attachments")
		}
	}
	if len(files) > 5 {
		return nil, fmt.Errorf("too many prompt attachments")
	}
	total := 0
	for i := range files {
		file := &files[i]
		if strings.ContainsAny(file.Name, "\x00\r\n") || len(file.Name) > 256 {
			return nil, fmt.Errorf("invalid attachment name")
		}
		if file.Content != "" {
			if file.Path != "" {
				return nil, fmt.Errorf("attachment must have either a path or content")
			}
			mimeType, encoded, ok := strings.Cut(strings.TrimPrefix(file.Content, "data:"), ";base64,")
			if !strings.HasPrefix(file.Content, "data:") || !ok || !attachmentMimeAllowed(mimeType) || (file.Mime != "" && file.Mime != mimeType) || len(encoded) > 2<<20 {
				return nil, fmt.Errorf("attachment must be a supported base64 data URL")
			}
			decoded, err := base64.StdEncoding.DecodeString(encoded)
			if err != nil || len(decoded) > 1<<20 || ((strings.HasPrefix(mimeType, "text/") || mimeType == "application/json") && (!utf8.Valid(decoded) || strings.ContainsRune(string(decoded), '\x00'))) {
				return nil, fmt.Errorf("attachment must contain bounded valid text or a supported image")
			}
			total += len(decoded)
			file.Mime = mimeType
			if total > 1<<20 {
				return nil, fmt.Errorf("attachments exceed 1 MiB total")
			}
			continue
		}
		if !attachmentPathAllowed(file.Path) {
			return nil, fmt.Errorf("attachment path must be project-relative")
		}
		content, err := readAttachmentSource(workDir, file.Path)
		if err != nil {
			return nil, err
		}
		total += len(content)
		if total > 1<<20 {
			return nil, fmt.Errorf("attachments exceed 1 MiB total")
		}
		if file.Name == "" {
			file.Name = file.Path
		}
		file.Path = ""
		file.Mime = "text/plain"
		file.Content = "data:text/plain;base64," + base64.StdEncoding.EncodeToString(content)
	}
	return files, nil
}

func attachmentMimeAllowed(value string) bool {
	if strings.HasPrefix(value, "text/") {
		return !strings.ContainsAny(value, ";\r\n\x00 ")
	}
	switch value {
	case "image/png", "image/jpeg", "image/webp", "image/gif", "application/json":
		return true
	}
	return false
}

func attachmentPathAllowed(name string) bool {
	if name == "" || name == "." || path.Clean(name) != name || strings.HasPrefix(name, "/") || strings.ContainsAny(name, "\\:\x00\r\n") {
		return false
	}
	for _, segment := range strings.Split(name, "/") {
		lower := strings.ToLower(segment)
		compact := strings.NewReplacer("-", "", "_", "", ".", "").Replace(lower)
		if lower == ".." || strings.HasPrefix(lower, ".env") || strings.HasPrefix(lower, ".shipyard-edit-") || strings.Contains(compact, "credentials") || strings.Contains(compact, "serviceaccount") || strings.Contains(compact, "privatekey") {
			return false
		}
		switch lower {
		case "node_modules", ".git", ".next", ".opencode", ".shipyard", ".ssh", ".aws", ".kube", ".npmrc", ".netrc", ".yarnrc", ".yarnrc.yml", ".pnp.cjs", "secrets", "secrets.env", "auth.json", "token.json", "tokens.json":
			return false
		}
		for _, prefix := range []string{"idrsa", "ided25519", "iddsa", "idecdsa"} {
			if strings.HasPrefix(compact, prefix) {
				return false
			}
		}
		for _, suffix := range []string{".pem", ".key", ".p8", ".ppk", ".p12", ".pfx", ".jks", ".keystore"} {
			if strings.HasSuffix(lower, suffix) {
				return false
			}
		}
	}
	return true
}

func readAttachmentSource(workDir, name string) ([]byte, error) {
	root, err := os.OpenRoot(workDir)
	if err != nil {
		return nil, fmt.Errorf("attachment workspace unavailable")
	}
	defer func() { root.Close() }()
	segments := strings.Split(name, "/")
	for _, segment := range segments[:len(segments)-1] {
		info, statErr := root.Lstat(segment)
		if statErr != nil || !info.IsDir() || info.Mode()&os.ModeSymlink != 0 {
			return nil, fmt.Errorf("attachment directory unavailable")
		}
		next, openErr := root.OpenRoot(segment)
		if openErr != nil {
			return nil, fmt.Errorf("attachment directory unavailable")
		}
		opened, statErr := next.Stat(".")
		if statErr != nil || !os.SameFile(info, opened) {
			next.Close()
			return nil, fmt.Errorf("attachment directory changed")
		}
		root.Close()
		root = next
	}
	base := segments[len(segments)-1]
	info, err := root.Lstat(base)
	if err != nil || !info.Mode().IsRegular() || info.Size() > 1<<20 {
		return nil, fmt.Errorf("attachment must be a regular source file below 1 MiB")
	}
	file, err := root.Open(base)
	if err != nil {
		return nil, fmt.Errorf("attachment file unavailable")
	}
	defer file.Close()
	opened, err := file.Stat()
	if err != nil || !os.SameFile(info, opened) {
		return nil, fmt.Errorf("attachment file changed")
	}
	content, err := io.ReadAll(io.LimitReader(file, (1<<20)+1))
	if err != nil || len(content) > 1<<20 || !utf8.Valid(content) || strings.ContainsRune(string(content), '\x00') {
		return nil, fmt.Errorf("attachment must be bounded UTF-8 text")
	}
	return content, nil
}

func attachmentURI(file Attachment) string {
	if file.Content != "" {
		return file.Content
	}
	path := filepath.ToSlash(file.Path)
	if !strings.HasPrefix(path, "/") {
		path = "/" + path
	}
	return (&url.URL{Scheme: "file", Path: path}).String()
}

func sendMessageV2(ctx context.Context, base string, client *http.Client, env map[string]string, session, model, prompt string) error {
	path := base + sessionPath(env, session)
	if freeModelsOnly(env) || env["SHIPYARD_VALIDATE_SELECTION"] == "1" {
		selected, err := (&activeServer{base: base, client: client, env: env, session: session}).validateSelection(ctx, env["SHIPYARD_WORKSPACE_DIR"], model)
		if err != nil {
			return err
		}
		model = selected
	}
	if model != "" {
		provider, id, ok := strings.Cut(model, "/")
		if !ok || provider == "" || id == "" {
			return fmt.Errorf("select a provider/model for OpenCode v2")
		}
		ref := map[string]string{"providerID": provider, "id": id}
		if variant := env[VariantEnv]; variant != "" {
			ref["variant"] = variant
		}
		if _, err := requestJSON(ctx, client, env, "POST", path+"/model", map[string]any{"model": ref}); err != nil {
			return err
		}
	} else if env[VariantEnv] != "" {
		return fmt.Errorf("a model must be selected with a reasoning variant")
	}
	if agent := env[AgentEnv]; agent != "" {
		if _, err := requestJSON(ctx, client, env, "POST", path+"/agent", map[string]string{"agent": agent}); err != nil {
			return err
		}
	}
	files, err := promptAttachments(env["SHIPYARD_WORKSPACE_DIR"], env)
	if err != nil {
		return err
	}
	body := map[string]any{"text": prompt}
	if len(files) > 0 {
		attached := make([]map[string]string, 0, len(files))
		for _, file := range files {
			attached = append(attached, map[string]string{"uri": attachmentURI(file), "name": file.Name})
		}
		body["files"] = attached
	}
	endpoint := path + "/prompt"
	if command := env[CommandEnv]; command != "" {
		endpoint = path + "/command"
		body["name"] = strings.TrimPrefix(command, "/")
	}
	if _, err := requestJSON(ctx, client, env, "POST", endpoint, body); err != nil {
		return err
	}
	_, err = requestJSON(ctx, client, env, "POST", base+"/api/experimental/session/"+url.PathEscape(session)+"/wait", nil)
	return err
}
