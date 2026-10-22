package githubapp

import (
	"bytes"
	"context"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"net/http"
	"net/url"
	"path"
	"strings"
	"time"
)

const MaxRepositoryFiles = 2000
const MaxRepositoryBytes = 25 << 20
const MaxRepositoryFileBytes = 2 << 20

type Installation struct {
	ID        int64  `json:"id"`
	AppID     int64  `json:"app_id"`
	Selection string `json:"repository_selection"`
	Account   struct {
		Login string `json:"login"`
		Type  string `json:"type"`
	} `json:"account"`
	Permissions map[string]string `json:"permissions"`
}
type Repository struct {
	ID            int64  `json:"id"`
	Name          string `json:"name"`
	FullName      string `json:"full_name"`
	DefaultBranch string `json:"default_branch"`
	Private       bool   `json:"private"`
	Owner         struct {
		Login string `json:"login"`
	} `json:"owner"`
	Permissions struct {
		Pull bool `json:"pull"`
		Push bool `json:"push"`
	} `json:"permissions"`
	InstallationID int64 `json:"installationId"`
}

func (s *Access) installations(ctx context.Context, token, purpose string) ([]Installation, error) {
	app, err := s.app(purpose)
	if err != nil {
		return nil, err
	}
	var result []Installation
	for page := 1; page <= 20; page++ {
		var payload struct {
			Installations []Installation `json:"installations"`
		}
		if err = s.api(ctx, token, http.MethodGet, fmt.Sprintf("/user/installations?per_page=100&page=%d", page), nil, &payload); err != nil {
			return nil, err
		}
		for _, i := range payload.Installations {
			if i.AppID != app.App.appID {
				continue
			}
			// Reject a broader or misconfigured installation, even if the UI hides it.
			if i.Selection != "selected" {
				return nil, fail(403, "Choose Only select repositories in this GitHub App's installation settings.")
			}
			want := "read"
			if purpose == "publish" {
				want = "write"
			}
			if i.Permissions["contents"] != want {
				return nil, fail(403, "The GitHub App has unexpected repository permissions. Check its registration.")
			}
			for permission, level := range i.Permissions {
				if permission == "contents" || (permission == "metadata" && level == "read") || (purpose == "publish" && permission == "repository_creation" && level == "write") {
					continue
				}
				return nil, fail(403, "The GitHub App has unexpected permissions. Use the minimal Shipyard App registration.")
			}
			result = append(result, i)
		}
		if len(payload.Installations) < 100 {
			return result, nil
		}
	}
	return nil, fail(413, "Too many GitHub installations to list safely.")
}

func (s *Access) repositories(ctx context.Context, token, purpose string) ([]Repository, error) {
	installs, err := s.installations(ctx, token, purpose)
	if err != nil {
		return nil, err
	}
	result := make([]Repository, 0)
	for _, i := range installs {
		for page := 1; page <= 20; page++ {
			var payload struct {
				Repositories []Repository `json:"repositories"`
			}
			if err = s.api(ctx, token, http.MethodGet, fmt.Sprintf("/user/installations/%d/repositories?per_page=100&page=%d", i.ID, page), nil, &payload); err != nil {
				return nil, err
			}
			for _, r := range payload.Repositories {
				if purpose == "publish" && !r.Permissions.Push {
					continue
				}
				r.InstallationID = i.ID
				result = append(result, r)
			}
			if len(payload.Repositories) < 100 {
				break
			}
			if page == 20 {
				return nil, fail(413, "Too many selected repositories to list safely.")
			}
		}
	}
	return result, nil
}

func (s *Access) selectedRepository(ctx context.Context, owner, purpose string, id int64) (Repository, *GitClient, error) {
	if id <= 0 {
		return Repository{}, nil, fail(400, "Choose a repository first.")
	}
	token, err := s.token(ctx, owner, purpose)
	if err != nil {
		return Repository{}, nil, err
	}
	repos, err := s.repositories(ctx, token, purpose)
	if err != nil {
		return Repository{}, nil, err
	}
	for _, r := range repos {
		if r.ID != id {
			continue
		}
		app, _ := s.app(purpose)
		level := "read"
		if purpose == "publish" {
			level = "write"
		}
		jwt, err := app.App.CreateJWT(time.Now())
		if err != nil {
			return r, nil, err
		}
		var grant struct {
			Token        string            `json:"token"`
			Repositories []Repository      `json:"repositories"`
			Permissions  map[string]string `json:"permissions"`
		}
		err = s.api(ctx, jwt, http.MethodPost, fmt.Sprintf("/app/installations/%d/access_tokens", r.InstallationID), map[string]any{"repository_ids": []int64{r.ID}, "permissions": map[string]string{"contents": level, "metadata": "read"}}, &grant)
		if err != nil {
			return r, nil, err
		}
		if grant.Token == "" || len(grant.Repositories) != 1 || grant.Repositories[0].ID != r.ID || grant.Permissions["contents"] != level {
			return r, nil, fail(502, "GitHub did not return a token scoped to the selected repository.")
		}
		return r, &GitClient{app: app.App, httpClient: s.cfg.HTTPClient, apiBaseURL: s.cfg.APIBaseURL, installToken: grant.Token}, nil
	}
	return Repository{}, nil, fail(403, "This repository is not selected for this GitHub App or your account cannot access it.")
}

// ProjectFileAllowed is shared by import and export. Credentials, agent state,
// dependency/build output, and workflow automation never cross this boundary.
func ProjectFileAllowed(name string) bool {
	if name == "" || strings.ContainsAny(name, "\\\x00:") || strings.HasPrefix(name, "/") || path.Clean(name) != name {
		return false
	}
	for _, part := range strings.Split(strings.ToLower(name), "/") {
		switch part {
		case ".ssh", ".aws", ".kube", "secrets.env", "credentials", "credentials.json", "auth.json", "token.json", "tokens.json", ".yarnrc", ".yarnrc.yml":
			return false
		}
		if part == ".." || part == "." || part == ".git" || part == "node_modules" || part == ".next" || part == ".shipyard" || part == ".opencode" || part == ".claude" || part == ".codex" || part == "dist" || part == "coverage" || part == ".npmrc" || part == ".credentials.json" || part == ".netrc" {
			return false
		}
		if strings.HasPrefix(part, ".env") && part != ".env.example" {
			return false
		}
		for _, ext := range []string{".pem", ".key", ".p12", ".pfx"} {
			if strings.HasSuffix(part, ext) {
				return false
			}
		}
		if part == "id_rsa" || part == "id_ed25519" || strings.Contains(part, "\n") || strings.Contains(part, "\r") {
			return false
		}
	}
	return !strings.HasPrefix(strings.ToLower(name), ".github/workflows/")
}

func (s *Access) download(ctx context.Context, r Repository, c *GitClient) (map[string][]byte, error) {
	base := "/repos/" + url.PathEscape(r.Owner.Login) + "/" + url.PathEscape(r.Name)
	if r.DefaultBranch == "" {
		return nil, fail(400, "This repository has no default branch.")
	}
	var tree struct {
		Truncated bool `json:"truncated"`
		Tree      []struct {
			Path string `json:"path"`
			Type string `json:"type"`
			Mode string `json:"mode"`
			SHA  string `json:"sha"`
			Size int64  `json:"size"`
		} `json:"tree"`
	}
	if err := s.api(ctx, c.installToken, http.MethodGet, base+"/git/trees/"+url.PathEscape(r.DefaultBranch)+"?recursive=1", nil, &tree); err != nil {
		return nil, err
	}
	if tree.Truncated {
		return nil, fail(413, "This repository is too large to import completely.")
	}
	files := make(map[string][]byte)
	total := 0
	for _, entry := range tree.Tree {
		if entry.Type == "tree" || !ProjectFileAllowed(entry.Path) {
			continue
		}
		if entry.Type != "blob" || (entry.Mode != "100644" && entry.Mode != "100755") {
			return nil, fail(400, "Symlinks and submodules are not supported for import yet.")
		}
		if len(files) >= MaxRepositoryFiles || entry.Size > MaxRepositoryFileBytes || entry.Size < 0 {
			return nil, fail(413, "Import supports up to 2,000 files, 2 MB per file, and 25 MB total.")
		}
		var blob struct {
			Content  string `json:"content"`
			Encoding string `json:"encoding"`
		}
		if err := s.api(ctx, c.installToken, http.MethodGet, base+"/git/blobs/"+url.PathEscape(entry.SHA), nil, &blob); err != nil {
			return nil, err
		}
		if blob.Encoding != "base64" {
			return nil, fail(502, "GitHub returned an unsupported file encoding.")
		}
		content, err := base64.StdEncoding.DecodeString(strings.ReplaceAll(blob.Content, "\n", ""))
		if err != nil || len(content) > MaxRepositoryFileBytes {
			return nil, fail(413, "A repository file exceeds the import limit.")
		}
		total += len(content)
		if total > MaxRepositoryBytes {
			return nil, fail(413, "The repository exceeds the 25 MB import limit.")
		}
		if bytes.HasPrefix(content, []byte("version https://git-lfs.github.com/spec/")) {
			return nil, fail(400, "Git LFS files are not supported yet.")
		}
		files[entry.Path] = content
	}
	var pkg struct {
		Dependencies    map[string]string `json:"dependencies"`
		DevDependencies map[string]string `json:"devDependencies"`
		Scripts         map[string]string `json:"scripts"`
	}
	if json.Unmarshal(files["package.json"], &pkg) != nil || (pkg.Dependencies["next"] == "" && pkg.DevDependencies["next"] == "") || pkg.Scripts["dev"] == "" {
		return nil, fail(400, "Import a Next.js app with a package.json and a dev script. Monorepos are not supported yet.")
	}
	return files, nil
}
