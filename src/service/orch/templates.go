package orch

import (
	"fmt"
	"os"
	"path/filepath"
)

// Template describes a starter stack users can pick when creating a project.
type Template struct {
	ID          string   `json:"id"`
	Name        string   `json:"name"`
	Description string   `json:"description"`
	Stack       []string `json:"stack,omitempty"`
	database    bool
	source      string
	starter     string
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

func templateByID(id string) (Template, bool) {
	for _, tpl := range DefaultTemplates() {
		if tpl.ID == id {
			return tpl, true
		}
	}
	return Template{}, false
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
