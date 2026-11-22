package httpapi

import (
	"crypto/hmac"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/ayushdevani01/shipyard/src/repo"
	"github.com/ayushdevani01/shipyard/src/service/auth"
)

func TestProfileAvatarDefaultsAndPersistsByAccount(t *testing.T) {
	const origin = "https://shipyard.test"
	const secret = "test-session-key-for-avatar-choices"
	github, err := auth.NewGitHubAuth(auth.GitHubConfig{
		ClientID: "test", ClientSecret: "test", SessionSecret: secret,
		AppURL: origin, CallbackURL: origin + "/auth/github/callback",
	})
	if err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(t.TempDir(), "state.json")
	open := func() http.Handler {
		t.Helper()
		profiles, err := repo.NewFileStore(path)
		if err != nil {
			t.Fatal(err)
		}
		return NewServer(Config{Profiles: profiles, GitHubAuth: github})
	}
	api := open()
	call := func(method, owner, requestOrigin, body string, want int) profileResponse {
		t.Helper()
		req := httptest.NewRequest(method, origin+"/v1/settings/profile", strings.NewReader(body))
		if owner != "" {
			raw, _ := json.Marshal(map[string]any{
				"user": auth.User{Sub: owner, Aud: "shipyard"}, "expires": time.Now().Add(time.Minute).Unix(), "purpose": "session",
			})
			claims := base64.RawURLEncoding.EncodeToString(raw)
			mac := hmac.New(sha256.New, []byte(secret))
			mac.Write([]byte(claims))
			req.AddCookie(&http.Cookie{Name: "__Host-" + auth.SessionCookie, Value: claims + "." + base64.RawURLEncoding.EncodeToString(mac.Sum(nil))})
		}
		req.Header.Set("Origin", requestOrigin)
		res := httptest.NewRecorder()
		api.ServeHTTP(res, req)
		if res.Code != want {
			t.Fatalf("%s %s: got %d, want %d (%s)", method, owner, res.Code, want, res.Body.String())
		}
		var profile profileResponse
		if want == http.StatusOK {
			if err := json.Unmarshal(res.Body.Bytes(), &profile); err != nil {
				t.Fatal(err)
			}
		}
		return profile
	}

	call("GET", "", "", "", http.StatusUnauthorized)
	initial := call("GET", "github:1", "", "", http.StatusOK).Avatar
	if !validAvatar(initial) || !slices.Contains(defaultAvatarStyles, initial.Style) {
		t.Fatalf("unexpected default avatar %+v", initial)
	}
	if got := call("GET", "github:1", "", "", http.StatusOK).Avatar; got != initial {
		t.Fatal("default changed between requests")
	}
	other := call("GET", "github:2", "", "", http.StatusOK).Avatar
	if other == initial {
		t.Fatal("different accounts received the same seed")
	}
	call("PUT", "github:1", origin, `{"avatar":{"style":"custom","seed":"0123456789abcdef01234567"}}`, http.StatusBadRequest)
	const selection = `{"avatar":{"style":"critters","seed":"0123456789abcdef01234567"}}`
	call("PUT", "github:1", "https://other.test", selection, http.StatusForbidden)
	saved := call("PUT", "github:1", origin, selection, http.StatusOK).Avatar
	api = open()
	if actual := call("GET", "github:1", "", "", http.StatusOK).Avatar; actual != saved || actual.Style != "critters" {
		t.Fatalf("restart lost the avatar: %+v", actual)
	}
	if actual := call("GET", "github:2", "", "", http.StatusOK).Avatar; actual != other {
		t.Fatal("saving changed another account")
	}
}
