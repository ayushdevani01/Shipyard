package orch_test

import (
	"os"
	"path/filepath"
	"slices"
	"testing"

	"github.com/ayushdevani01/shipyard/src/service/orch"
)

func TestImportedTemplatesListAndSeed(t *testing.T) {
	dir := t.TempDir()
	for path, content := range map[string]string{
		"react-lume-studio/dist/index.html":                     "local build output",
		"cento/roast/cento.json":                                `{"name":"Roast","sector":"Coffee roastery","category":"Food & Drink"}`,
		"cento/roast/package.json":                              `{"name":"roast"}`,
		"cento/roast/LICENSE":                                   "MIT",
		"cento/roast/src/assets/SOURCES.md":                     "Credits",
		"cento/previews/react-cento-roast.webp":                 "image",
		"react-lume-studio/package.json":                        `{"name":"lume"}`,
		"nextjs-postgres/.opencode/skills/shipyard-ui/SKILL.md": "design skill",
	} {
		name := filepath.Join(dir, filepath.FromSlash(path))
		if err := os.MkdirAll(filepath.Dir(name), 0755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(name, []byte(content), 0644); err != nil {
			t.Fatal(err)
		}
	}
	o := orch.New(orch.Config{TemplatesDir: dir})
	listed := o.ListTemplates()
	i := slices.IndexFunc(listed, func(template orch.Template) bool { return template.ID == "react-cento-roast" })
	if i == -1 || listed[i].Category != "Food & Drink" || !listed[i].HasPreview {
		t.Fatalf("missing or invalid imported template: %+v", listed)
	}
	if name, ok := o.TemplatePreviewPath("react-cento-roast"); !ok || name != filepath.Join(dir, "cento", "previews", "react-cento-roast.webp") {
		t.Fatalf("preview path = %q, %v", name, ok)
	}
	for id, want := range map[string]string{"react-cento-roast": `{"name":"roast"}`, "react-lume-studio": `{"name":"lume"}`} {
		workspace := t.TempDir()
		if err := orch.SeedTemplate(workspace, id, orch.SeedTemplateOption{TemplatesDir: dir}); err != nil {
			t.Fatal(err)
		}
		if data, err := os.ReadFile(filepath.Join(workspace, "package.json")); err != nil || string(data) != want {
			t.Fatalf("%s workspace package.json = %q, %v", id, data, err)
		}
		if _, err := os.Stat(filepath.Join(workspace, ".opencode", "skills", "shipyard-ui", "SKILL.md")); err != nil {
			t.Fatal(err)
		}
		if _, err := os.Stat(filepath.Join(workspace, "dist")); !os.IsNotExist(err) {
			t.Fatalf("%s copied build output: %v", id, err)
		}
	}
	if err := orch.SeedTemplate(t.TempDir(), "react-cento-../roast", orch.SeedTemplateOption{TemplatesDir: dir}); err == nil {
		t.Fatal("accepted an invalid Cento template ID")
	}
}
