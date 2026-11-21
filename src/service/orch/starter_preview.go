package orch

import (
	"io/fs"
	"net/http"
	"os"
	"path"
	"path/filepath"
	"slices"
	"strings"
)

// LiveTemplateCatalog advertises only starter demos with a built entry point.
func (o *Orchestrator) LiveTemplateCatalog(origin string) []Template {
	templates := o.ListTemplates()
	if origin != "" {
		for i := range templates {
			id := templates[i].ID
			if importedStarterSlug.MatchString(id) && templateFile(o.cfg.TemplatesDir, filepath.Join("live", id), "index.html") {
				templates[i].LivePreviewURL = origin + "/starters/" + id + "/"
			}
		}
	}
	return templates
}

// ServeStarterPreview serves prebuilt demos from the separate preview origin.
func (o *Orchestrator) ServeStarterPreview(w http.ResponseWriter, r *http.Request, appOrigin string) {
	id, asset := r.PathValue("id"), r.PathValue("asset")
	if !importedStarterSlug.MatchString(id) {
		http.NotFound(w, r)
		return
	}
	if !slices.ContainsFunc(o.cfg.Templates, func(template Template) bool { return template.ID == id }) {
		http.NotFound(w, r)
		return
	}
	if asset == "" || strings.HasSuffix(asset, "/") {
		asset += "index.html"
	}
	if !fs.ValidPath(asset) || strings.Contains(asset, "\\") || strings.HasPrefix(asset, ".") || strings.Contains(asset, "/.") {
		http.NotFound(w, r)
		return
	}
	root, err := os.OpenRoot(filepath.Join(o.cfg.TemplatesDir, "live", id))
	if err != nil {
		http.NotFound(w, r)
		return
	}
	defer root.Close()
	file, err := root.Open(filepath.FromSlash(asset))
	if err != nil {
		http.NotFound(w, r)
		return
	}
	defer file.Close()
	info, err := file.Stat()
	if err != nil || !info.Mode().IsRegular() {
		http.NotFound(w, r)
		return
	}
	w.Header().Set("Access-Control-Allow-Origin", "*")
	w.Header().Set("Cache-Control", "public, max-age=60")
	w.Header().Set("X-Content-Type-Options", "nosniff")
	w.Header().Set("Referrer-Policy", "no-referrer")
	w.Header().Set("Content-Security-Policy", "sandbox allow-scripts allow-forms; frame-ancestors "+appOrigin+"; form-action 'none'; connect-src 'none'; object-src 'none'; base-uri 'none'")
	http.ServeContent(w, r, path.Base(asset), info.ModTime(), file)
}
