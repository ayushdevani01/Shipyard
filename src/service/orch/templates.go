package orch

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"strings"
)

// Template describes a starter stack users can pick when creating a project.
type Template struct {
	ID             string   `json:"id"`
	Name           string   `json:"name"`
	Description    string   `json:"description"`
	Stack          []string `json:"stack,omitempty"`
	Category       string   `json:"category,omitempty"`
	HasPreview     bool     `json:"hasPreview,omitempty"`
	LivePreviewURL string   `json:"livePreviewUrl,omitempty"`
	database       bool
	source         string
	starter        string
}

// DefaultTemplates returns the built-in template catalog.
func DefaultTemplates() []Template {
	return []Template{
		{
			ID:          "nextjs-postgres",
			Name:        "Next.js + Postgres",
			Description: "Next.js app with Drizzle ORM and dedicated Postgres database",
			Stack:       []string{"Next.js", "Postgres", "Drizzle"},
			database:    true,
		},
		{ID: "react-vite", Name: "Blank React", Description: "A minimal canvas for a React app.", Stack: []string{"React", "Vite"}, source: "react-vite", starter: "blank"},
		{ID: "react-landing", Name: "SaaS landing page", Description: "A product-led homepage with an interactive demo.", Stack: []string{"React", "Vite"}, source: "react-vite", starter: "landing"},
		{ID: "react-portfolio", Name: "Portfolio", Description: "An editorial index for case studies and contact.", Stack: []string{"React", "Vite"}, source: "react-vite", starter: "portfolio"},
		{ID: "react-dashboard", Name: "Dashboard", Description: "A filterable operations dashboard with sample data.", Stack: []string{"React", "Vite"}, source: "react-vite", starter: "dashboard"},
	}
}

func templateByID(dir, id string) (Template, bool) {
	for _, tpl := range DefaultTemplates() {
		if tpl.ID == id {
			return tpl, true
		}
	}
	if slug, ok := strings.CutPrefix(id, "react-cento-"); ok && importedStarterSlug.MatchString(slug) {
		return centoStarter(dir, slug)
	}
	if isAnimatedStarter(id) {
		return animatedStarter(dir, id)
	}
	if id == "react-lume-studio" {
		return lumeStarter(dir)
	}
	if id == "react-clothing" {
		return clothingStarter(dir)
	}
	return Template{}, false
}

var importedStarterSlug = regexp.MustCompile(`^[a-z0-9]+(?:-[a-z0-9]+)*$`)

func isAnimatedStarter(id string) bool {
	return (strings.HasPrefix(id, "react-animated-") || strings.HasPrefix(id, "web-animated-")) && importedStarterSlug.MatchString(id)
}

func importedTemplates(dir string) []Template {
	var templates []Template
	if tpl, ok := lumeStarter(dir); ok {
		templates = append(templates, tpl)
	}
	if tpl, ok := clothingStarter(dir); ok {
		templates = append(templates, tpl)
	}
	animated, _ := os.ReadDir(filepath.Join(dir, "animated"))
	for _, entry := range animated {
		id := entry.Name()
		if entry.IsDir() && isAnimatedStarter(id) {
			if tpl, ok := animatedStarter(dir, id); ok {
				templates = append(templates, tpl)
			}
		}
	}
	entries, _ := os.ReadDir(filepath.Join(dir, "cento"))
	for _, entry := range entries {
		if entry.IsDir() && importedStarterSlug.MatchString(entry.Name()) {
			if tpl, ok := centoStarter(dir, entry.Name()); ok {
				templates = append(templates, tpl)
			}
		}
	}
	return templates
}

func animatedStarter(dir, id string) (Template, bool) {
	source := filepath.Join("animated", id)
	data, err := os.ReadFile(filepath.Join(dir, source, "starter.json"))
	var meta struct {
		Name, Category, Description string
		Stack                       []string
	}
	if err != nil || json.Unmarshal(data, &meta) != nil || meta.Name == "" || !templateFile(dir, source, "package.json") {
		return Template{}, false
	}
	return Template{
		ID: id, Name: meta.Name, Description: meta.Description, Category: meta.Category, Stack: meta.Stack,
		HasPreview: templateFile(dir, filepath.Join("animated", "previews"), id+".webp"), source: source,
	}, true
}

func centoStarter(dir, slug string) (Template, bool) {
	source := filepath.Join("cento", slug)
	data, err := os.ReadFile(filepath.Join(dir, source, "cento.json"))
	var meta struct{ Name, Category, Sector, Description string }
	if err != nil || json.Unmarshal(data, &meta) != nil || meta.Name == "" || !templateFile(dir, source, "package.json") {
		return Template{}, false
	}
	return Template{
		ID: "react-cento-" + slug, Name: meta.Name + " · " + meta.Sector, Description: meta.Description,
		Stack: []string{"React", "Vite", "TypeScript"}, Category: meta.Category,
		HasPreview: templateFile(dir, filepath.Join("cento", "previews"), "react-cento-"+slug+".webp"), source: source,
	}, true
}

func lumeStarter(dir string) (Template, bool) {
	const id = "react-lume-studio"
	return Template{
		ID: id, Name: "Lume Studio", Description: "A creative studio site with a cinematic hero, animated case studies, and a contact form.",
		Stack: []string{"React", "Vite", "Motion"}, Category: "Creative", source: id,
		HasPreview: templateFile(dir, "previews", id+".webp"),
	}, templateFile(dir, id, "package.json")
}

func clothingStarter(dir string) (Template, bool) {
	const id = "react-clothing"
	return Template{
		ID: id, Name: "Aster & Thread · Clothing", Description: "An editorial clothing storefront with shop filters, product pages, a lookbook, wishlist, and a demo shopping bag.",
		Stack: []string{"React", "Vite", "TypeScript"}, Category: "E-commerce", source: id,
		HasPreview: templateFile(dir, "previews", id+".webp"),
	}, templateFile(dir, id, "package.json")
}

func templateFile(dir, folder, name string) bool {
	info, err := os.Stat(filepath.Join(dir, folder, name))
	return err == nil && info.Mode().IsRegular()
}

// ResolveTemplatesDir returns dir when set, else SHIPYARD_TEMPLATES_DIR, else "templates".
// Relative paths that are not present from the process cwd are resolved against
// ModuleRoot so seeding works when the API is started outside the repo root.
func ResolveTemplatesDir(dir string) string {
	if dir == "" {
		if v := os.Getenv("SHIPYARD_TEMPLATES_DIR"); v != "" {
			dir = v
		} else {
			dir = DefaultTemplatesDir
		}
	}
	if filepath.IsAbs(dir) {
		return dir
	}
	if info, err := os.Stat(dir); err == nil && info.IsDir() {
		if abs, err := filepath.Abs(dir); err == nil {
			return abs
		}
		return dir
	}
	if root, err := ModuleRoot(); err == nil {
		candidate := filepath.Join(root, dir)
		if info, err := os.Stat(candidate); err == nil && info.IsDir() {
			return candidate
		}
	}
	return dir
}

// ModuleRoot walks up from the working directory to find the directory containing go.mod.
func ModuleRoot() (string, error) {
	dir, err := os.Getwd()
	if err != nil {
		return "", err
	}
	for {
		if _, err := os.Stat(filepath.Join(dir, "go.mod")); err == nil {
			return dir, nil
		}
		parent := filepath.Dir(dir)
		if parent == dir {
			return "", fmt.Errorf("orch: go.mod not found")
		}
		dir = parent
	}
}
