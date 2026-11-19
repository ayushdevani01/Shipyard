package httpapi

import (
	"net/http/httptest"
	"testing"

	"github.com/ayushdevani01/shipyard/src/service/auth"
	"github.com/ayushdevani01/shipyard/src/service/orch"
)

func TestWebsiteRoutesEnforceProjectOwnershipAndStackSupport(t *testing.T) {
	h, o := testServerWithOrch(t, "")
	if err := o.EnableStaticPublishing(t.Context(), t.TempDir(), "shipyard.test"); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(o.ClosePublishing)
	owned, err := o.CreateProject(t.Context(), auth.DevUser.Sub, auth.DevUser.Aud, orch.CreateProjectInput{Name: "Owned", Template: "nextjs-postgres"})
	if err != nil {
		t.Fatal(err)
	}
	other, err := o.CreateProject(t.Context(), "another-owner", auth.DevUser.Aud, orch.CreateProjectInput{Name: "Other", Template: "react-vite"})
	if err != nil {
		t.Fatal(err)
	}
	for _, check := range []struct {
		method, path string
		code         int
	}{
		{"GET", "/v1/projects/" + owned.ID + "/website", 200},
		{"POST", "/v1/projects/" + owned.ID + "/website", 400},
		{"GET", "/v1/projects/" + other.ID + "/website", 404},
		{"POST", "/v1/projects/" + other.ID + "/website", 404},
		{"DELETE", "/v1/projects/" + other.ID + "/website", 404},
		{"POST", "/v1/projects/" + other.ID + "/website/test-version/activate", 404},
	} {
		r := httptest.NewRequest(check.method, check.path, nil)
		r.Header.Set("Authorization", "Bearer dev")
		w := httptest.NewRecorder()
		h.ServeHTTP(w, r)
		if w.Code != check.code {
			t.Fatalf("%s %s: %d %s", check.method, check.path, w.Code, w.Body.String())
		}
	}
}
