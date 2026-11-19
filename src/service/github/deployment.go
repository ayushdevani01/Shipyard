package githubapp

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"sort"
	"strings"
	"time"
)

type DeploymentSourceFile struct {
	Data []byte
	Mode string
}

func DeploymentFileAllowed(name string) bool {
	if !ProjectFileAllowed(name) {
		return false
	}
	for _, part := range strings.Split(strings.ToLower(name), "/") {
		if strings.HasPrefix(part, ".env") {
			return false
		}
	}
	return true
}

func PermanentDeploymentError(err error) bool {
	var access *accessError
	return errors.As(err, &access) && (access.status >= 400 && access.status < 500 && access.status != 429) || errors.Is(err, ErrEmptyRepo) || errors.Is(err, ErrRefNotFound)
}

// Deployment authorization is deliberately narrower than ordinary source push:
// only an initialized private repository on a selected-repositories installation.
func (s *Access) deploymentRepository(ctx context.Context, owner string, id int64, level string) (Repository, *GitClient, error) {
	token, err := s.token(ctx, owner, "publish")
	if err != nil {
		return Repository{}, nil, err
	}
	installs, err := s.installations(ctx, token, "publish")
	if err != nil {
		return Repository{}, nil, err
	}
	repos, err := s.repositories(ctx, token, "publish")
	if err != nil {
		return Repository{}, nil, err
	}
	for _, r := range repos {
		if r.ID != id {
			continue
		}
		selected := false
		for _, i := range installs {
			if i.ID == r.InstallationID && i.Selection == "selected" {
				selected = true
			}
		}
		if !selected || !r.Private {
			return r, nil, fail(403, "Website publishing requires a private repository and Only select repositories in the Publish App installation.")
		}
		app, err := s.app("publish")
		if err != nil {
			return r, nil, err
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
		err = s.api(ctx, jwt, http.MethodPost, fmt.Sprintf("/app/installations/%d/access_tokens", r.InstallationID), map[string]any{"repository_ids": []int64{id}, "permissions": map[string]string{"contents": level, "metadata": "read"}}, &grant)
		if err != nil {
			return r, nil, err
		}
		if grant.Token == "" || len(grant.Repositories) != 1 || grant.Repositories[0].ID != id || grant.Permissions["contents"] != level || grant.Permissions["metadata"] != "read" {
			return r, nil, fail(502, "GitHub returned an unexpected repository grant.")
		}
		for permission, value := range grant.Permissions {
			if (permission != "contents" && permission != "metadata") && value != "" {
				return r, nil, fail(502, "GitHub returned unexpected token permissions.")
			}
		}
		return r, &GitClient{app: app.App, httpClient: s.cfg.HTTPClient, apiBaseURL: s.cfg.APIBaseURL, installToken: grant.Token}, nil
	}
	return Repository{}, nil, fail(403, "Connect the Publish App and select this private repository first.")
}

func (s *Access) DeploymentRepository(ctx context.Context, owner string, id int64) (Repository, error) {
	r, _, err := s.deploymentRepository(ctx, owner, id, "read")
	return r, err
}

func (s *Access) DeploymentCommit(ctx context.Context, owner string, id int64, branch, expected string, files map[string]DeploymentSourceFile) (string, error) {
	r, c, err := s.deploymentRepository(ctx, owner, id, "write")
	if err != nil {
		return "", err
	}
	head, _, err := c.branchHead(ctx, r.Owner.Login, r.Name, branch)
	if expected == "" {
		if err == nil {
			return "", fail(409, "The deployment branch already exists. Use a different repository for this project.")
		}
		if !errors.Is(err, ErrRefNotFound) {
			return "", err
		}
		head, _, err = c.branchHead(ctx, r.Owner.Login, r.Name, r.DefaultBranch)
	} else if err == nil && head != expected {
		return "", fail(409, "The deployment branch changed outside Shipyard. Resolve the conflict before publishing.")
	}
	if err != nil {
		return "", err
	}
	names := make([]string, 0, len(files))
	for name := range files {
		if DeploymentFileAllowed(name) {
			names = append(names, name)
		}
	}
	sort.Strings(names)
	entries := make([]TreeEntry, 0, len(names))
	for _, name := range names {
		file := files[name]
		sha, err := c.CreateBlob(ctx, r.Owner.Login, r.Name, file.Data)
		if err != nil {
			return "", err
		}
		mode := "100644"
		if file.Mode == "100755" {
			mode = file.Mode
		}
		entries = append(entries, TreeEntry{Path: name, Mode: mode, Type: "blob", SHA: sha})
	}
	if len(entries) == 0 {
		return "", fail(400, "No publishable source files")
	}
	tree, err := c.CreateTree(ctx, r.Owner.Login, r.Name, entries, "")
	if err != nil {
		return "", err
	}
	return c.CreateCommit(ctx, r.Owner.Login, r.Name, "Shipyard website snapshot", tree, head)
}

func (s *Access) ConfirmDeploymentCommit(ctx context.Context, owner string, id int64, branch, expected, candidate string) error {
	r, c, err := s.deploymentRepository(ctx, owner, id, "write")
	if err != nil {
		return err
	}
	head, _, err := c.branchHead(ctx, r.Owner.Login, r.Name, branch)
	if err == nil && head == candidate {
		return nil
	}
	if expected == "" {
		if !errors.Is(err, ErrRefNotFound) {
			return fail(409, "The deployment branch already exists or is unavailable.")
		}
		err = c.CreateRef(ctx, r.Owner.Login, r.Name, branch, candidate)
	} else {
		if err != nil {
			return err
		}
		if head != expected {
			return fail(409, "The deployment branch changed outside Shipyard.")
		}
		err = c.UpdateRef(ctx, r.Owner.Login, r.Name, branch, candidate)
	}
	if err != nil {
		head, _, check := c.branchHead(ctx, r.Owner.Login, r.Name, branch)
		if check == nil && head == candidate {
			return nil
		}
	}
	return err
}

func (s *Access) DeploymentReadToken(ctx context.Context, owner string, id int64, branch, sha string) (string, error) {
	r, c, err := s.deploymentRepository(ctx, owner, id, "read")
	if err != nil {
		return "", err
	}
	head, _, err := c.branchHead(ctx, r.Owner.Login, r.Name, branch)
	if err != nil {
		return "", err
	}
	if head != sha {
		var comparison struct {
			Status string `json:"status"`
		}
		if err := s.api(ctx, c.installToken, http.MethodGet, "/repos/"+r.Owner.Login+"/"+r.Name+"/compare/"+sha+"..."+head, nil, &comparison); err != nil {
			return "", err
		}
		if !strings.EqualFold(comparison.Status, "ahead") && comparison.Status != "identical" {
			return "", fail(403, "The accepted commit is no longer reachable from the deployment branch.")
		}
	}
	return c.installToken, nil
}
