package githubapp_test

import (
	"context"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/ayushdevani01/shipyard/src/repo"
	"github.com/ayushdevani01/shipyard/src/service/auth"
	githubapp "github.com/ayushdevani01/shipyard/src/service/github"
	"github.com/ayushdevani01/shipyard/src/service/secrets"
)

type repositoryWorkspace struct {
	imported  map[string][]byte
	publishes atomic.Int32
}

func (w *repositoryWorkspace) ImportRepository(_ context.Context, owner, aud, name string, _ githubapp.Repository, files map[string][]byte) (*repo.Project, error) {
	if owner != "github:42" || aud != "shipyard" {
		return nil, repo.ErrNotFound
	}
	w.imported = files
	return &repo.Project{ID: "imported", Name: name}, nil
}
func (w *repositoryWorkspace) RepositorySnapshot(_ context.Context, owner, aud, id string) (map[string][]byte, error) {
	if owner != "github:42" || aud != "shipyard" || id != "owned" {
		return nil, repo.ErrNotFound
	}
	w.publishes.Add(1)
	return map[string][]byte{"app/page.tsx": []byte("export default function Page(){return 'hello'}")}, nil
}

type accessFixture struct {
	gitMu                  sync.Mutex
	deploymentTrees        []map[string]any
	grantLevels            []string
	revoked                atomic.Bool
	access                 *githubapp.Access
	t                      *testing.T
	handler                http.Handler
	cookie                 *http.Cookie
	store                  repo.Store
	workspace              *repositoryWorkspace
	tokens, grants, writes atomic.Int32
	challenge              string
}

func newAccessFixture(t *testing.T, mode string) *accessFixture {
	t.Helper()
	f := &accessFixture{t: t, store: repo.NewMemoryStore(), workspace: &repositoryWorkspace{}}
	provider := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		switch r.URL.Path {
		case "/identity-token":
			fmt.Fprint(w, `{"access_token":"identity-token"}`)
		case "/token":
			f.tokens.Add(1)
			var in map[string]string
			_ = json.NewDecoder(r.Body).Decode(&in)
			if in["grant_type"] == "refresh_token" {
				if mode != "refresh" || in["refresh_token"] != "old-refresh" {
					t.Error("unexpected refresh")
				}
				fmt.Fprint(w, `{"access_token":"import-refreshed-secret-token","expires_in":28800,"refresh_token":"new-refresh","refresh_token_expires_in":15000000}`)
				return
			}
			sum := sha256.Sum256([]byte(in["code_verifier"]))
			if base64.RawURLEncoding.EncodeToString(sum[:]) != f.challenge {
				t.Error("PKCE mismatch")
			}
			fmt.Fprintf(w, `{"access_token":%q,"expires_in":28800,"refresh_token":"rotating-refresh-secret","refresh_token_expires_in":15000000}`, in["client_id"]+"-secret-token")
		case "/user":
			id := 42
			if mode == "wrong-user" && r.Header.Get("Authorization") != "Bearer identity-token" {
				id = 99
			}
			fmt.Fprintf(w, `{"id":%d,"login":"octocat"}`, id)
		case "/user/installations":
			if mode == "revoked" || f.revoked.Load() {
				w.WriteHeader(401)
				return
			}
			id, level := 11, "read"
			if strings.Contains(r.Header.Get("Authorization"), "publish") {
				id, level = 22, "write"
			}
			selection := "selected"
			if mode == "all" {
				selection = "all"
			}
			if mode == "unknown-selection" {
				selection = "unknown"
			}
			if mode == "wrong-app" {
				id = 999
			}
			extra := ""
			if mode == "create" {
				extra = `,"repository_creation":"write"`
			}
			fmt.Fprintf(w, `{"installations":[{"id":55,"app_id":%d,"repository_selection":%q,"account":{"login":"octocat","type":"User"},"permissions":{"contents":%q,"metadata":"read"%s}}]}`, id, selection, level, extra)
		case "/user/repos":
			var in struct {
				Private bool   `json:"private"`
				Name    string `json:"name"`
			}
			_ = json.NewDecoder(r.Body).Decode(&in)
			if !in.Private || in.Name != "new-app" {
				t.Error("new repository was not private and explicitly named")
			}
			fmt.Fprint(w, `{"id":7,"name":"demo","full_name":"octocat/demo"}`)
		case "/user/installations/55/repositories":
			fmt.Fprintf(w, `{"repositories":[{"id":7,"name":"demo","private":%t,"full_name":"octocat/demo","owner":{"login":"octocat"},"default_branch":"main","permissions":{"pull":true,"push":true}}]}`, mode != "public")
		case "/app/installations/55/access_tokens":
			f.grants.Add(1)
			var in struct {
				RepositoryIDs []int64           `json:"repository_ids"`
				Permissions   map[string]string `json:"permissions"`
			}
			_ = json.NewDecoder(r.Body).Decode(&in)
			f.gitMu.Lock()
			f.grantLevels = append(f.grantLevels, in.Permissions["contents"])
			f.gitMu.Unlock()
			if len(in.RepositoryIDs) != 1 || in.RepositoryIDs[0] != 7 || len(in.Permissions) != 2 || in.Permissions["metadata"] != "read" {
				t.Errorf("unscoped installation grant: %+v", in)
			}
			fmt.Fprintf(w, `{"token":"one-repo-only","repositories":[{"id":7}],"permissions":{"contents":%q,"metadata":"read"}}`, in.Permissions["contents"])
		case "/repos/octocat/demo/git/trees/main":
			fmt.Fprint(w, `{"tree":[{"path":"package.json","type":"blob","mode":"100644","sha":"package","size":60},{"path":".env","type":"blob","mode":"100644","sha":"secret","size":10},{"path":"app/page.tsx","type":"blob","mode":"100644","sha":"page","size":30}]}`)
		case "/repos/octocat/demo/git/blobs/package":
			fmt.Fprintf(w, `{"encoding":"base64","content":%q}`, base64.StdEncoding.EncodeToString([]byte(`{"dependencies":{"next":"16"},"scripts":{"dev":"next dev"}}`)))
		case "/repos/octocat/demo/git/blobs/page":
			fmt.Fprintf(w, `{"encoding":"base64","content":%q}`, base64.StdEncoding.EncodeToString([]byte("export default function Page(){}")))
		case "/repos/octocat/demo/git/ref/heads/main":
			fmt.Fprint(w, `{"object":{"sha":"remote-head"}}`)
		case "/repos/octocat/demo/git/commits/remote-head":
			fmt.Fprint(w, `{"tree":{"sha":"base-tree"}}`)
		case "/repos/octocat/demo/git/blobs", "/repos/octocat/demo/git/trees", "/repos/octocat/demo/git/commits":
			if r.URL.Path == "/repos/octocat/demo/git/trees" {
				var tree map[string]any
				_ = json.NewDecoder(r.Body).Decode(&tree)
				f.gitMu.Lock()
				f.deploymentTrees = append(f.deploymentTrees, tree)
				f.gitMu.Unlock()
			}
			f.writes.Add(1)
			fmt.Fprint(w, `{"sha":"new-sha"}`)
		case "/repos/octocat/demo/git/refs/heads/main":
			f.writes.Add(1)
			var body map[string]any
			_ = json.NewDecoder(r.Body).Decode(&body)
			if body["force"] == true {
				t.Error("force push attempted")
			}
			fmt.Fprint(w, `{}`)
		default:
			t.Errorf("unexpected provider request: %s %s", r.Method, r.URL.Path)
			w.WriteHeader(500)
		}
	}))
	t.Cleanup(provider.Close)
	key := testPrivateKeyPEM(t)
	importApp, _ := githubapp.New(githubapp.Config{AppID: 11, PrivateKeyPEM: key})
	publishApp, _ := githubapp.New(githubapp.Config{AppID: 22, PrivateKeyPEM: key})
	kms, _ := secrets.NewLocalKMS([]byte(strings.Repeat("k", 32)))
	s := githubapp.NewAccess(githubapp.AccessConfig{Import: githubapp.RepositoryApp{App: importApp, ClientID: "import", ClientSecret: "secret", Slug: "import"}, Publish: githubapp.RepositoryApp{App: publishApp, ClientID: "publish", ClientSecret: "secret", Slug: "publish"}, Store: f.store, Envelope: secrets.NewEnvelope(kms), Workspace: f.workspace, AppURL: "https://shipyard.test", APIBaseURL: provider.URL, TokenURL: provider.URL + "/token"})
	f.access = s
	g, _ := auth.NewGitHubAuth(auth.GitHubConfig{ClientID: "identity", ClientSecret: "secret", SessionSecret: strings.Repeat("s", 32), AppURL: "https://shipyard.test", CallbackURL: "https://shipyard.test/auth/github/callback", TokenURL: provider.URL + "/identity-token", UserURL: provider.URL + "/user"})
	login := httptest.NewRecorder()
	g.Login(login, httptest.NewRequest("GET", "/auth/github", nil))
	target, _ := url.Parse(login.Header().Get("Location"))
	if target.Query().Get("scope") != "" {
		t.Fatal("identity requested scopes")
	}
	callback := httptest.NewRequest("GET", "/auth/github/callback?state="+target.Query().Get("state")+"&code=identity", nil)
	callback.AddCookie(login.Result().Cookies()[0])
	result := httptest.NewRecorder()
	g.Callback(result, callback)
	for _, cookie := range result.Result().Cookies() {
		if cookie.Name == "__Host-"+auth.SessionCookie { // HTTPS app URL: host-only cookie name
			f.cookie = cookie
		}
	}
	if f.cookie == nil {
		t.Fatal("identity sign-in failed")
	}
	mux := http.NewServeMux()
	s.Register(mux)
	f.handler = g.Middleware(mux)
	return f
}
func (f *accessFixture) request(method, target, body string, extra ...*http.Cookie) *httptest.ResponseRecorder {
	r := httptest.NewRequest(method, target, strings.NewReader(body))
	r.AddCookie(f.cookie)
	r.Header.Set("Origin", "https://shipyard.test")
	for _, cookie := range extra {
		r.AddCookie(cookie)
	}
	w := httptest.NewRecorder()
	f.handler.ServeHTTP(w, r)
	return w
}
func (f *accessFixture) connect(purpose string) *httptest.ResponseRecorder {
	start := f.request("GET", "/v1/github/"+purpose+"/authorize?return=/dashboard", "")
	target, _ := url.Parse(start.Header().Get("Location"))
	f.challenge = target.Query().Get("code_challenge")
	if f.challenge == "" || target.Query().Get("scope") != "offline_access" {
		f.t.Fatal("repository OAuth lacks PKCE or minimal offline access")
	}
	cookie := start.Result().Cookies()[0]
	bad := f.request("GET", "/v1/github/"+purpose+"/callback?state=wrong&code=code", "", cookie)
	if bad.Code != 400 || f.tokens.Load() != 0 {
		f.t.Fatal("invalid state exchanged a token")
	}
	return f.request("GET", "/v1/github/"+purpose+"/callback?state="+target.Query().Get("state")+"&code=code", "", cookie)
}

func TestRepositoryOAuthAndImportBoundary(t *testing.T) {
	f := newAccessFixture(t, "")
	result := f.connect("import")
	if result.Code != 303 {
		t.Fatal(result.Body.String())
	}
	cipher, err := f.store.GetGitHubConnection(t.Context(), "github:42", "import")
	if err != nil || strings.Contains(cipher, "secret-token") || strings.Contains(cipher, "refresh-secret") {
		t.Fatal("OAuth credentials were not encrypted")
	}
	if _, err = f.store.GetGitHubConnection(t.Context(), "github:42", "publish"); err == nil {
		t.Fatal("import authorized publishing")
	}
	if _, err = f.store.GetGitHubConnection(t.Context(), "github:99", "import"); err == nil {
		t.Fatal("connection crossed user ownership")
	}
	result = f.request("POST", "/v1/github/import", `{"repositoryId":999}`)
	if result.Code != 403 || f.grants.Load() != 0 {
		t.Fatal("unselected repository received an installation token")
	}
	result = f.request("POST", "/v1/github/import", `{"repositoryId":7}`)
	if result.Code != 201 || len(f.workspace.imported) != 2 || f.workspace.imported[".env"] != nil {
		t.Fatalf("import: %d %s", result.Code, result.Body.String())
	}
	status := f.request("GET", "/v1/github/status", "")
	if strings.Contains(status.Body.String(), "secret-token") {
		t.Fatal("token exposed to browser")
	}
	result = f.request("DELETE", "/v1/github/import/connection", "")
	if result.Code != 204 {
		t.Fatal(result.Code)
	}
	result = f.request("POST", "/v1/github/import", `{"repositoryId":7}`)
	if result.Code != 401 {
		t.Fatal("disconnected authorization remained usable")
	}
}

func TestRepositoryAccessFailsClosed(t *testing.T) {
	for _, mode := range []string{"wrong-app", "revoked", "wrong-user", "unknown-selection"} {
		t.Run(mode, func(t *testing.T) {
			f := newAccessFixture(t, mode)
			f.connect("import")
			result := f.request("POST", "/v1/github/import", `{"repositoryId":7}`)
			if result.Code < 400 || f.grants.Load() != 0 {
				t.Fatalf("%s was accepted: %d", mode, result.Code)
			}
		})
	}
}

func TestAllRepositoryInstallationKeepsImportScoped(t *testing.T) {
	f := newAccessFixture(t, "all")
	f.connect("import")
	listed := f.request("GET", "/v1/github/import/repositories", "")
	if listed.Code != 200 || !strings.Contains(listed.Body.String(), `"id":7`) {
		t.Fatalf("all-repository installation could not list repositories: %d %s", listed.Code, listed.Body.String())
	}
	denied := f.request("POST", "/v1/github/import", `{"repositoryId":999}`)
	if denied.Code != 403 || f.grants.Load() != 0 {
		t.Fatal("inaccessible repository received a token")
	}
	imported := f.request("POST", "/v1/github/import", `{"repositoryId":7}`)
	if imported.Code != 201 || f.grants.Load() != 1 {
		t.Fatalf("authorized repository import failed: %d %s", imported.Code, imported.Body.String())
	}
}

func TestPublishChecksOwnershipAndRemoteHead(t *testing.T) {
	f := newAccessFixture(t, "")
	f.connect("publish")
	result := f.request("POST", "/v1/projects/other/github/publish", `{"repositoryId":7,"expectedHead":"remote-head"}`)
	if result.Code != 404 || f.grants.Load() != 0 {
		t.Fatal("unowned project accessed GitHub")
	}
	result = f.request("POST", "/v1/projects/owned/github/publish", `{"repositoryId":7,"expectedHead":"stale-head"}`)
	if result.Code != 409 || f.writes.Load() != 0 {
		t.Fatal("stale publish wrote remote objects")
	}
	result = f.request("POST", "/v1/projects/owned/github/publish", `{"repositoryId":7,"expectedHead":"remote-head"}`)
	if result.Code != 200 || f.writes.Load() != 4 {
		t.Fatalf("publish: %d %s", result.Code, result.Body.String())
	}
}

func TestProjectFileFilter(t *testing.T) {
	for _, name := range []string{"../escape", "/root/file", "C:/secret", "app/../../secret", ".env", "x/.env.local", ".git/config", ".opencode/auth.json", "private.pem", "id_rsa", ".npmrc", "node_modules/a", ".github/workflows/deploy.yml", ".aws/credentials", ".ssh/config", ".kube/config", "secrets.env", "credentials.json", "auth.json"} {
		if githubapp.ProjectFileAllowed(name) {
			t.Errorf("allowed %q", name)
		}
	}
	for _, name := range []string{".env.example", "app/page.tsx", "public/logo.png", "package-lock.json"} {
		if !githubapp.ProjectFileAllowed(name) {
			t.Errorf("blocked %q", name)
		}
	}
}

func TestExpiredRepositoryTokenRotatesAndPersists(t *testing.T) {
	f := newAccessFixture(t, "refresh")
	kms, _ := secrets.NewLocalKMS([]byte(strings.Repeat("k", 32)))
	envelope := secrets.NewEnvelope(kms)
	raw, _ := json.Marshal(map[string]any{"access_token": "expired-token", "refresh_token": "old-refresh", "expires_at": time.Now().Add(-time.Minute), "refresh_expires_at": time.Now().Add(time.Hour)})
	blob, _ := envelope.EncryptString(string(raw))
	_ = f.store.SetGitHubConnection(t.Context(), "github:42", "import", string(blob))
	for range 2 {
		result := f.request("GET", "/v1/github/import/repositories", "")
		if result.Code != 200 {
			t.Fatalf("refresh: %d %s", result.Code, result.Body.String())
		}
	}
	if f.tokens.Load() != 1 {
		t.Fatal("token was not reused after refresh")
	}
	stored, _ := f.store.GetGitHubConnection(t.Context(), "github:42", "import")
	decoded, _ := envelope.DecryptString(secrets.EncryptedBlob(stored))
	if !strings.Contains(decoded, "new-refresh") || strings.Contains(decoded, "old-refresh") {
		t.Fatal("rotated refresh token not persisted")
	}
}

func TestNewRepositoryCreationIsExplicitAndPrivate(t *testing.T) {
	f := newAccessFixture(t, "create")
	f.connect("publish")
	result := f.request("POST", "/v1/projects/owned/github/publish", `{"newName":"new-app"}`)
	if result.Code != 200 {
		t.Fatalf("create and publish: %d %s", result.Code, result.Body.String())
	}
}
