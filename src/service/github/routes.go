package githubapp

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/url"
	"regexp"
	"strconv"
	"strings"
	"time"

	"github.com/ayushdevani01/shipyard/src/repo"
)

func (s *Access) Register(mux *http.ServeMux) {
	wrap := func(fn http.HandlerFunc) http.HandlerFunc {
		return func(w http.ResponseWriter, r *http.Request) { w.Header().Set("Cache-Control", "no-store"); fn(w, r) }
	}
	mux.HandleFunc("GET /v1/github/status", wrap(s.status))
	mux.HandleFunc("GET /v1/github/{purpose}/authorize", wrap(s.start))
	mux.HandleFunc("GET /v1/github/{purpose}/callback", wrap(s.callback))
	mux.HandleFunc("DELETE /v1/github/{purpose}/connection", wrap(s.disconnect))
	mux.HandleFunc("GET /v1/github/{purpose}/repositories", wrap(s.listRepositories))
	mux.HandleFunc("GET /v1/github/publish/head", wrap(s.head))
	mux.HandleFunc("POST /v1/github/import", wrap(s.importProject))
	mux.HandleFunc("POST /v1/projects/{id}/github/publish", wrap(s.publish))
}

func accessJSON(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(v)
}
func accessJSONError(w http.ResponseWriter, err error) {
	status, message := 500, "GitHub operation failed. Try again."
	var e *accessError
	if errors.As(err, &e) {
		status, message = e.status, e.message
	}
	if errors.Is(err, repo.ErrNotFound) {
		status, message = 404, "Project or GitHub connection not found."
	}
	if errors.Is(err, repo.ErrConflict) {
		status, message = 409, "The project is busy or its name is already in use. Wait for current work to finish or choose another project name."
	}
	accessJSON(w, status, map[string]string{"error": message})
}
func accessBody(w http.ResponseWriter, r *http.Request, v any) bool {
	dec := json.NewDecoder(http.MaxBytesReader(w, r.Body, 8192))
	dec.DisallowUnknownFields()
	if dec.Decode(v) != nil || dec.Decode(&struct{}{}) != io.EOF {
		accessJSONError(w, fail(400, "Invalid request body."))
		return false
	}
	return true
}

func (s *Access) status(w http.ResponseWriter, r *http.Request) {
	_, identityErr := githubIdentity(r)
	status := map[string]any{"signedIn": identityErr == nil}
	for _, purpose := range []string{"import", "publish"} {
		app, err := s.app(purpose)
		connected := false
		if identityErr == nil && err == nil {
			u, _ := githubIdentity(r)
			_, e := s.cfg.Store.GetGitHubConnection(r.Context(), u.Sub, purpose)
			connected = e == nil
		}
		installURL := ""
		if err == nil {
			installURL = "https://github.com/apps/" + url.PathEscape(app.Slug) + "/installations/new"
		}
		status[purpose] = map[string]any{"configured": err == nil, "connected": connected, "installUrl": installURL}
	}
	accessJSON(w, 200, status)
}
func (s *Access) disconnect(w http.ResponseWriter, r *http.Request) {
	u, err := githubIdentity(r)
	if err != nil {
		accessJSONError(w, err)
		return
	}
	purpose := r.PathValue("purpose")
	if _, err = s.app(purpose); err != nil {
		accessJSONError(w, err)
		return
	}
	s.tokenMu.Lock()
	err = s.cfg.Store.SetGitHubConnection(r.Context(), u.Sub, purpose, "")
	s.tokenMu.Unlock()
	if err != nil {
		accessJSONError(w, err)
		return
	}
	w.WriteHeader(204)
}
func (s *Access) listRepositories(w http.ResponseWriter, r *http.Request) {
	u, err := githubIdentity(r)
	if err != nil {
		accessJSONError(w, err)
		return
	}
	purpose := r.PathValue("purpose")
	token, err := s.token(r.Context(), u.Sub, purpose)
	if err != nil {
		accessJSONError(w, err)
		return
	}
	repos, err := s.repositories(r.Context(), token, purpose)
	if err != nil {
		accessJSONError(w, err)
		return
	}
	accessJSON(w, 200, map[string]any{"repositories": repos})
}
func (s *Access) head(w http.ResponseWriter, r *http.Request) {
	u, err := githubIdentity(r)
	if err != nil {
		accessJSONError(w, err)
		return
	}
	id, _ := strconv.ParseInt(r.URL.Query().Get("repositoryId"), 10, 64)
	repository, c, err := s.selectedRepository(r.Context(), u.Sub, "publish", id)
	if err != nil {
		accessJSONError(w, err)
		return
	}
	sha, _, err := c.branchHead(r.Context(), repository.Owner.Login, repository.Name, repository.DefaultBranch)
	if errors.Is(err, ErrEmptyRepo) || errors.Is(err, ErrRefNotFound) {
		sha = ""
		err = nil
	}
	if err != nil {
		accessJSONError(w, err)
		return
	}
	accessJSON(w, 200, map[string]string{"sha": sha, "branch": repository.DefaultBranch})
}
func (s *Access) importProject(w http.ResponseWriter, r *http.Request) {
	u, err := githubIdentity(r)
	if err != nil {
		accessJSONError(w, err)
		return
	}
	var in struct {
		RepositoryID int64  `json:"repositoryId"`
		Name         string `json:"name"`
	}
	if !accessBody(w, r, &in) {
		return
	}
	repository, c, err := s.selectedRepository(r.Context(), u.Sub, "import", in.RepositoryID)
	if err != nil {
		accessJSONError(w, err)
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), 3*time.Minute)
	defer cancel()
	files, err := s.download(ctx, repository, c)
	if err != nil {
		accessJSONError(w, err)
		return
	}
	if s.cfg.Workspace == nil {
		accessJSONError(w, fail(503, "Workspace import is unavailable."))
		return
	}
	if strings.TrimSpace(in.Name) == "" {
		in.Name = repository.Name
	}
	p, err := s.cfg.Workspace.ImportRepository(ctx, u.Sub, u.Aud, in.Name, repository, files)
	if err != nil {
		accessJSONError(w, err)
		return
	}
	accessJSON(w, 201, map[string]string{"id": p.ID, "name": p.Name})
}

var repositoryName = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9_.-]{0,99}$`)

func (s *Access) publish(w http.ResponseWriter, r *http.Request) {
	u, err := githubIdentity(r)
	if err != nil {
		accessJSONError(w, err)
		return
	}
	var in struct {
		RepositoryID int64   `json:"repositoryId"`
		ExpectedHead *string `json:"expectedHead"`
		NewName      string  `json:"newName"`
		Message      string  `json:"message"`
	}
	if !accessBody(w, r, &in) {
		return
	}
	if in.Message == "" {
		in.Message = "Update from Shipyard"
	}
	if len(in.Message) > 500 {
		accessJSONError(w, fail(400, "Commit message must be at most 500 characters."))
		return
	}
	if s.cfg.Workspace == nil {
		accessJSONError(w, fail(503, "Workspace export is unavailable."))
		return
	}
	// Ownership and bounded file collection happen before any external mutation.
	files, err := s.cfg.Workspace.RepositorySnapshot(r.Context(), u.Sub, u.Aud, r.PathValue("id"))
	if err != nil {
		accessJSONError(w, err)
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), 3*time.Minute)
	defer cancel()
	createdURL := ""
	if in.NewName != "" {
		if in.RepositoryID != 0 || !repositoryName.MatchString(in.NewName) || in.NewName == "." || in.NewName == ".." {
			accessJSONError(w, fail(400, "Choose a valid new repository name."))
			return
		}
		token, e := s.token(ctx, u.Sub, "publish")
		if e != nil {
			accessJSONError(w, e)
			return
		}
		installs, e := s.installations(ctx, token, "publish")
		if e != nil {
			accessJSONError(w, e)
			return
		}
		// Initial creation supports the signed-in personal account; organization creation is deferred.
		var profile struct {
			Login string `json:"login"`
		}
		if e = s.api(ctx, token, http.MethodGet, "/user", nil, &profile); e != nil {
			accessJSONError(w, e)
			return
		}
		found := false
		for _, i := range installs {
			if i.Account.Login == profile.Login && i.Account.Type == "User" && i.Permissions["repository_creation"] == "write" {
				found = true
			}
		}
		if !found {
			accessJSONError(w, fail(403, "Install the Publish App on your personal account with selected repositories before creating a repository."))
			return
		}
		var created Repository
		if e = s.api(ctx, token, http.MethodPost, "/user/repos", map[string]any{"name": in.NewName, "private": true, "auto_init": true}, &created); e != nil {
			accessJSONError(w, e)
			return
		}
		in.RepositoryID = created.ID
		createdURL = "https://github.com/" + created.FullName
	}
	repository, c, err := s.selectedRepository(ctx, u.Sub, "publish", in.RepositoryID)
	if err != nil {
		if createdURL != "" {
			accessJSON(w, 409, map[string]string{"error": "Repository created, but files were not published. Add it to the Publish App's selected repositories, then publish to that existing repository.", "url": createdURL})
			return
		}
		accessJSONError(w, err)
		return
	}
	if createdURL != "" {
		head, _, e := c.branchHead(ctx, repository.Owner.Login, repository.Name, repository.DefaultBranch)
		if e != nil {
			accessJSONError(w, e)
			return
		}
		in.ExpectedHead = &head
	}
	if in.ExpectedHead == nil {
		accessJSONError(w, fail(400, "Refresh and confirm the target branch before publishing."))
		return
	}
	sha, err := c.PushSnapshotAtHead(ctx, repository.InstallationID, repository.Owner.Login, repository.Name, repository.DefaultBranch, files, in.Message, *in.ExpectedHead)
	if err != nil {
		var ae *accessError
		if !errors.As(err, &ae) {
			err = fail(409, "GitHub rejected the publish. Refresh the target branch and try again. No force push was attempted.")
		}
		accessJSONError(w, err)
		return
	}
	accessJSON(w, 200, map[string]string{"sha": sha, "url": "https://github.com/" + repository.FullName, "branch": repository.DefaultBranch})
}
