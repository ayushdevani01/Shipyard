package githubapp

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"sort"
	"strings"
)

// TreeEntry describes one path in a Git tree object.
type TreeEntry struct {
	Path string `json:"path"`
	Mode string `json:"mode"`
	Type string `json:"type"`
	SHA  string `json:"sha"`
}

// GitClient performs Git Database API operations using an installation token.
type GitClient struct {
	app          *App
	httpClient   *http.Client
	apiBaseURL   string
	installToken string
}

// GitClient authenticates for the given installation and returns a Git client.
func (a *App) GitClient(ctx context.Context, installationID int64) (*GitClient, error) {
	token, _, err := a.InstallationAccessToken(ctx, installationID)
	if err != nil {
		return nil, err
	}
	return &GitClient{
		app:          a,
		httpClient:   a.httpClient,
		apiBaseURL:   a.apiBaseURL,
		installToken: token,
	}, nil
}

// CreateBlob uploads content and returns the blob SHA.
func (c *GitClient) CreateBlob(ctx context.Context, owner, repo string, content []byte) (string, error) {
	body, err := json.Marshal(map[string]string{
		"content":  base64.StdEncoding.EncodeToString(content),
		"encoding": "base64",
	})
	if err != nil {
		return "", err
	}

	url := fmt.Sprintf("%s/repos/%s/%s/git/blobs", c.apiBaseURL, owner, repo)
	var resp struct {
		SHA string `json:"sha"`
	}
	if err := c.doJSON(ctx, http.MethodPost, url, body, &resp); err != nil {
		return "", err
	}
	if resp.SHA == "" {
		return "", fmt.Errorf("githubapp: empty blob sha")
	}
	return resp.SHA, nil
}

// CreateTree builds a tree from entries, optionally overlaying baseTree.
func (c *GitClient) CreateTree(ctx context.Context, owner, repo string, entries []TreeEntry, baseTree string) (string, error) {
	payload := map[string]any{"tree": entries}
	if baseTree != "" {
		payload["base_tree"] = baseTree
	}
	body, err := json.Marshal(payload)
	if err != nil {
		return "", err
	}

	url := fmt.Sprintf("%s/repos/%s/%s/git/trees", c.apiBaseURL, owner, repo)
	var resp struct {
		SHA string `json:"sha"`
	}
	if err := c.doJSON(ctx, http.MethodPost, url, body, &resp); err != nil {
		return "", err
	}
	if resp.SHA == "" {
		return "", fmt.Errorf("githubapp: empty tree sha")
	}
	return resp.SHA, nil
}

// CreateCommit creates a commit pointing at tree with the given parent.
func (c *GitClient) CreateCommit(ctx context.Context, owner, repo, message, treeSHA, parentSHA string) (string, error) {
	payload := map[string]any{
		"message": message,
		"tree":    treeSHA,
	}
	if parentSHA != "" {
		payload["parents"] = []string{parentSHA}
	}
	body, err := json.Marshal(payload)
	if err != nil {
		return "", err
	}

	url := fmt.Sprintf("%s/repos/%s/%s/git/commits", c.apiBaseURL, owner, repo)
	var resp struct {
		SHA string `json:"sha"`
	}
	if err := c.doJSON(ctx, http.MethodPost, url, body, &resp); err != nil {
		return "", err
	}
	if resp.SHA == "" {
		return "", fmt.Errorf("githubapp: empty commit sha")
	}
	return resp.SHA, nil
}

// UpdateRef moves a branch ref to the given commit SHA.
func (c *GitClient) UpdateRef(ctx context.Context, owner, repo, branch, commitSHA string) error {
	body, err := json.Marshal(map[string]string{"sha": commitSHA})
	if err != nil {
		return err
	}

	reqURL := fmt.Sprintf("%s/repos/%s/%s/git/refs/heads/%s", c.apiBaseURL, owner, repo, url.PathEscape(branch))
	return c.doJSON(ctx, http.MethodPatch, reqURL, body, nil)
}

// CreateRef creates a branch ref pointing at the given commit SHA.
func (c *GitClient) CreateRef(ctx context.Context, owner, repo, branch, commitSHA string) error {
	body, err := json.Marshal(map[string]string{
		"ref": "refs/heads/" + branch,
		"sha": commitSHA,
	})
	if err != nil {
		return err
	}

	url := fmt.Sprintf("%s/repos/%s/%s/git/refs", c.apiBaseURL, owner, repo)
	return c.doJSON(ctx, http.MethodPost, url, body, nil)
}

// PushSnapshot creates blobs, one tree, one commit, and updates or creates the branch ref.
// Empty repositories are bootstrapped via the Contents API (Git Database API returns 409
// until the repo has at least one commit), then multi-file trees use the Git Database API.
// It returns the new commit SHA on success.
func (c *GitClient) PushSnapshot(
	ctx context.Context,
	installationID int64,
	owner, repo, branch string,
	files map[string][]byte,
	message string,
) (string, error) {
	return c.pushSnapshot(ctx, installationID, owner, repo, branch, files, message, nil)
}

// PushSnapshotAtHead rejects remote edits made since the publish dialog loaded.
// A subsequent race is rejected by GitHub's non-force ref update.
func (c *GitClient) PushSnapshotAtHead(ctx context.Context, installationID int64, owner, repo, branch string, files map[string][]byte, message, expected string) (string, error) {
	return c.pushSnapshot(ctx, installationID, owner, repo, branch, files, message, &expected)
}

func (c *GitClient) pushSnapshot(ctx context.Context, installationID int64, owner, repo, branch string, files map[string][]byte, message string, expected *string) (string, error) {
	if installationID == 0 {
		return "", fmt.Errorf("githubapp: installationID is required")
	}
	if len(files) == 0 {
		return "", fmt.Errorf("githubapp: files map is empty")
	}
	if branch == "" {
		branch = "main"
	}

	parentCommit, parentTree, err := c.branchHead(ctx, owner, repo, branch)
	if expected != nil {
		if err == nil && parentCommit != *expected {
			return "", fail(409, "The GitHub branch changed. Reload the repository before publishing.")
		}
		if err != nil && *expected != "" {
			return "", err
		}
	}
	createRef := false
	if err != nil {
		switch {
		case errors.Is(err, ErrEmptyRepo):
			return c.pushEmptyRepo(ctx, owner, repo, branch, files, message)
		case errors.Is(err, ErrRefNotFound):
			parentCommit, parentTree, createRef, err = c.resolveMissingBranch(ctx, owner, repo, branch)
			if err != nil {
				if errors.Is(err, ErrEmptyRepo) || errors.Is(err, ErrRefNotFound) {
					return c.pushEmptyRepo(ctx, owner, repo, branch, files, message)
				}
				return "", err
			}
		default:
			return "", err
		}
	}

	commitSHA, err := c.commitFiles(ctx, owner, repo, files, message, parentCommit, parentTree)
	if err != nil {
		if errors.Is(err, ErrEmptyRepo) {
			return c.pushEmptyRepo(ctx, owner, repo, branch, files, message)
		}
		return "", err
	}

	if createRef {
		if err := c.CreateRef(ctx, owner, repo, branch, commitSHA); err != nil {
			if errors.Is(err, ErrEmptyRepo) {
				return c.pushEmptyRepo(ctx, owner, repo, branch, files, message)
			}
			return "", err
		}
		return commitSHA, nil
	}
	return commitSHA, c.UpdateRef(ctx, owner, repo, branch, commitSHA)
}

// CreateOrUpdateFile writes a single file via the Contents API and returns the commit SHA.
// This is required to initialize an empty repository before Git Database API calls work.
func (c *GitClient) CreateOrUpdateFile(ctx context.Context, owner, repo, branch, path string, content []byte, message string) (string, error) {
	if path == "" || strings.Contains(path, "..") {
		return "", fmt.Errorf("githubapp: invalid contents path %q", path)
	}
	body, err := json.Marshal(map[string]string{
		"message": message,
		"content": base64.StdEncoding.EncodeToString(content),
		"branch":  branch,
	})
	if err != nil {
		return "", err
	}

	reqURL := contentsAPIURL(c.apiBaseURL, owner, repo, path)
	var resp struct {
		Commit struct {
			SHA string `json:"sha"`
		} `json:"commit"`
	}
	if err := c.doJSON(ctx, http.MethodPut, reqURL, body, &resp); err != nil {
		return "", err
	}
	if resp.Commit.SHA == "" {
		return "", fmt.Errorf("githubapp: empty contents commit sha")
	}
	return resp.Commit.SHA, nil
}

func (c *GitClient) pushEmptyRepo(
	ctx context.Context,
	owner, repo, branch string,
	files map[string][]byte,
	message string,
) (string, error) {
	paths := sortedPaths(files)
	first := paths[0]
	commitSHA, err := c.CreateOrUpdateFile(ctx, owner, repo, branch, first, files[first], message)
	if err != nil {
		return "", fmt.Errorf("githubapp: bootstrap empty repo via contents: %w", err)
	}
	if len(paths) == 1 {
		return commitSHA, nil
	}

	// Repo now has a commit; apply the full tree atomically via Git Database API.
	parentCommit, parentTree, err := c.branchHead(ctx, owner, repo, branch)
	if err != nil {
		return "", err
	}
	commitSHA, err = c.commitFiles(ctx, owner, repo, files, message, parentCommit, parentTree)
	if err != nil {
		return "", err
	}
	return commitSHA, c.UpdateRef(ctx, owner, repo, branch, commitSHA)
}

func (c *GitClient) resolveMissingBranch(ctx context.Context, owner, repo, branch string) (parentCommit, parentTree string, createRef bool, err error) {
	defaultBranch, err := c.repoDefaultBranch(ctx, owner, repo)
	if err != nil {
		return "", "", false, err
	}
	if defaultBranch == "" || defaultBranch == branch {
		// Target is the default branch but the ref is missing → empty (or still initializing).
		return "", "", false, ErrEmptyRepo
	}
	parentCommit, parentTree, err = c.branchHead(ctx, owner, repo, defaultBranch)
	if err != nil {
		return "", "", false, err
	}
	return parentCommit, parentTree, true, nil
}

func (c *GitClient) commitFiles(
	ctx context.Context,
	owner, repo string,
	files map[string][]byte,
	message, parentCommit, parentTree string,
) (string, error) {
	paths := sortedPaths(files)
	entries := make([]TreeEntry, 0, len(paths))
	for _, path := range paths {
		blobSHA, err := c.CreateBlob(ctx, owner, repo, files[path])
		if err != nil {
			return "", fmt.Errorf("githubapp: create blob %q: %w", path, err)
		}
		entries = append(entries, TreeEntry{
			Path: path,
			Mode: "100644",
			Type: "blob",
			SHA:  blobSHA,
		})
	}

	treeSHA, err := c.CreateTree(ctx, owner, repo, entries, parentTree)
	if err != nil {
		return "", err
	}
	return c.CreateCommit(ctx, owner, repo, message, treeSHA, parentCommit)
}

func (c *GitClient) repoDefaultBranch(ctx context.Context, owner, repo string) (string, error) {
	reqURL := fmt.Sprintf("%s/repos/%s/%s", c.apiBaseURL, owner, repo)
	var resp struct {
		DefaultBranch string `json:"default_branch"`
	}
	if err := c.doJSON(ctx, http.MethodGet, reqURL, nil, &resp); err != nil {
		return "", err
	}
	return strings.TrimSpace(resp.DefaultBranch), nil
}

func (c *GitClient) branchHead(ctx context.Context, owner, repo, branch string) (commitSHA, treeSHA string, err error) {
	refURL := fmt.Sprintf("%s/repos/%s/%s/git/ref/heads/%s", c.apiBaseURL, owner, repo, url.PathEscape(branch))
	var refResp struct {
		Object struct {
			SHA string `json:"sha"`
		} `json:"object"`
	}
	if err := c.doJSON(ctx, http.MethodGet, refURL, nil, &refResp); err != nil {
		return "", "", err
	}
	commitSHA = refResp.Object.SHA
	if commitSHA == "" {
		return "", "", fmt.Errorf("githubapp: empty ref sha for branch %q", branch)
	}

	commitURL := fmt.Sprintf("%s/repos/%s/%s/git/commits/%s", c.apiBaseURL, owner, repo, commitSHA)
	var commitResp struct {
		Tree struct {
			SHA string `json:"sha"`
		} `json:"tree"`
	}
	if err := c.doJSON(ctx, http.MethodGet, commitURL, nil, &commitResp); err != nil {
		return "", "", err
	}
	return commitSHA, commitResp.Tree.SHA, nil
}

func sortedPaths(files map[string][]byte) []string {
	paths := make([]string, 0, len(files))
	for path := range files {
		paths = append(paths, path)
	}
	sort.Strings(paths)
	return paths
}

func contentsAPIURL(apiBase, owner, repo, path string) string {
	segments := strings.Split(path, "/")
	for i, seg := range segments {
		segments[i] = url.PathEscape(seg)
	}
	return fmt.Sprintf("%s/repos/%s/%s/contents/%s", apiBase, owner, repo, strings.Join(segments, "/"))
}

func (c *GitClient) doJSON(ctx context.Context, method, url string, body []byte, out any) error {
	var reader io.Reader
	if body != nil {
		reader = strings.NewReader(string(body))
	}

	req, err := http.NewRequestWithContext(ctx, method, url, reader)
	if err != nil {
		return fmt.Errorf("githubapp: create request: %w", err)
	}
	setGitHubHeaders(req)
	req.Header.Set("Authorization", "Bearer "+c.installToken)
	if body != nil {
		req.Header.Set("Content-Type", "application/json")
	}

	resp, err := c.httpClient.Do(req)
	if err != nil {
		return fmt.Errorf("githubapp: %s %s: %w", method, url, err)
	}
	defer resp.Body.Close()

	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		respBody, _ := io.ReadAll(io.LimitReader(resp.Body, 4096))
		msg := fmt.Errorf("githubapp: %s %s HTTP %d: %s", method, url, resp.StatusCode, strings.TrimSpace(string(respBody)))
		switch resp.StatusCode {
		case http.StatusNotFound:
			return fmt.Errorf("%w: %s", ErrRefNotFound, msg)
		case http.StatusConflict:
			return fmt.Errorf("%w: %s", ErrEmptyRepo, msg)
		default:
			return msg
		}
	}

	if out == nil {
		return nil
	}
	if err := json.NewDecoder(resp.Body).Decode(out); err != nil {
		return fmt.Errorf("githubapp: decode response: %w", err)
	}
	return nil
}
