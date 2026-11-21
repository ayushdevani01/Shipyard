package orch_test

import (
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/ayushdevani01/shipyard/src/service/orch"
)

func TestLiveStarterPreview(t *testing.T) {
	const app = "https://app.example.test"
	const origin = "https://preview.example.test"
	dir := t.TempDir()
	for _, rel := range []string{"live/react-vite/index.html", "live/react-vite/assets/entry.js", "live/unlisted/index.html", "live/react-vite/.secret"} {
		file := filepath.Join(dir, filepath.FromSlash(rel))
		if err := os.MkdirAll(filepath.Dir(file), 0755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(file, []byte(rel), 0644); err != nil {
			t.Fatal(err)
		}
	}
	o := orch.New(orch.Config{TemplatesDir: dir})
	for _, item := range o.LiveTemplateCatalog(origin) {
		want := ""
		if item.ID == "react-vite" {
			want = origin + "/starters/react-vite/"
		}
		if item.LivePreviewURL != want {
			t.Fatalf("%s preview URL: got %q, want %q", item.ID, item.LivePreviewURL, want)
		}
	}
	mux := http.NewServeMux()
	mux.HandleFunc("GET /starters/{id}/{asset...}", func(w http.ResponseWriter, r *http.Request) {
		o.ServeStarterPreview(w, r, app)
	})
	for route, status := range map[string]int{
		"react-vite/": 200, "react-vite/assets/entry.js": 200, "react-vite/.secret": 404,
		"react-vite/%2e%2e/unlisted/index.html": 404, "unlisted/": 404, "react-dashboard/": 404,
	} {
		res := httptest.NewRecorder()
		mux.ServeHTTP(res, httptest.NewRequest(http.MethodGet, "/starters/"+route, nil))
		if res.Code != status {
			t.Errorf("%s: got %d, want %d", route, res.Code, status)
		}
		if status == 200 && (!strings.Contains(res.Header().Get("Content-Security-Policy"), "frame-ancestors "+app) || res.Header().Get("Access-Control-Allow-Origin") != "*") {
			t.Errorf("%s: missing demo sandbox or resource headers", route)
		}
	}
}
