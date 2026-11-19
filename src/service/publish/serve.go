package publish

import (
	"crypto/sha256"
	"fmt"
	"net"
	"net/http"
	"os"
	"path"
	"strings"

	githubapp "github.com/ayushdevani01/shipyard/src/service/github"
)

// ServeHTTP has no authentication handlers and never forwards browser cookies.
func (s *Service) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("X-Content-Type-Options", "nosniff")
	w.Header().Set("Referrer-Policy", "strict-origin-when-cross-origin")
	w.Header().Set("Cache-Control", "no-cache")
	if r.Method != http.MethodGet && r.Method != http.MethodHead {
		w.Header().Set("Allow", "GET, HEAD")
		http.Error(w, "Method not allowed", http.StatusMethodNotAllowed)
		return
	}
	host := strings.ToLower(r.Host)
	if hostname, _, err := net.SplitHostPort(host); err == nil {
		host = hostname
	}
	suffix := "." + s.cfg.Domain
	if !strings.HasSuffix(host, suffix) {
		http.NotFound(w, r)
		return
	}
	slug := strings.TrimSuffix(host, suffix)
	if !validSlug(slug) {
		http.NotFound(w, r)
		return
	}
	s.mu.Lock()
	project := s.hosts[slug]
	id := s.states[project].ActiveID
	s.mu.Unlock()
	if id == "" {
		http.NotFound(w, r)
		return
	}
	root, err := os.OpenRoot(s.artifactPath(project, id))
	if err != nil {
		http.NotFound(w, r)
		return
	}
	defer root.Close()
	name := strings.TrimPrefix(r.URL.Path, "/")
	if name == "" {
		name = "index.html"
	}
	if strings.HasSuffix(name, "/") {
		name += "index.html"
	}
	if !githubapp.ProjectFileAllowed(name) {
		http.NotFound(w, r)
		return
	}
	file, err := root.Open(name)
	if os.IsNotExist(err) && (path.Ext(name) == "" || strings.Contains(r.Header.Get("Accept"), "text/html")) {
		name = "index.html"
		file, err = root.Open(name)
	}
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
	w.Header().Set("ETag", fmt.Sprintf(`"%s-%x"`, id, sha256.Sum256([]byte(name))))
	http.ServeContent(w, r, name, info.ModTime(), file)
}
