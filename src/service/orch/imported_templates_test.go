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
		"animated/web-animated-isometria/starter.json":          `{"name":"Isometria","category":"Creative","stack":["HTML","Vite"]}`,
		"animated/web-animated-isometria/package.json":          `{"name":"isometria"}`,
		"animated/react-animated-vela/starter.json":             `{"name":"Vela Spatial","category":"Technology","stack":["React","Vite"]}`,
		"animated/react-animated-vela/package.json":             `{"name":"vela"}`,
		"animated/previews/web-animated-isometria.webp":         "image",
		"live/web-animated-isometria/index.html":                "live demo",
		"react-lume-studio/package.json":                        `{"name":"lume"}`,
		"react-clothing/package.json":                           `{"name":"clothing"}`,
		"react-clothing/AGENTS.md":                              "Clothing project instructions",
		"react-clothing/dist/index.html":                        "local build output",
		"previews/react-clothing.webp":                          "image",
		"live/react-clothing/index.html":                        "clothing demo",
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
	const animatedID = "web-animated-isometria"
	const previewOrigin = "https://preview.example"
	withLive := o.LiveTemplateCatalog(previewOrigin)
	clothingIndex := slices.IndexFunc(withLive, func(template orch.Template) bool { return template.ID == "react-clothing" })
	if clothingIndex == -1 || withLive[clothingIndex].Category != "E-commerce" || !withLive[clothingIndex].HasPreview || withLive[clothingIndex].LivePreviewURL != previewOrigin+"/starters/react-clothing/" {
		t.Fatalf("missing clothing starter: %+v", withLive)
	}
	if name, ok := o.TemplatePreviewPath("react-clothing"); !ok || name != filepath.Join(dir, "previews", "react-clothing.webp") {
		t.Fatalf("clothing preview path = %q, %v", name, ok)
	}
	animatedIndex := slices.IndexFunc(withLive, func(template orch.Template) bool { return template.ID == animatedID })
	if animatedIndex == -1 || withLive[animatedIndex].LivePreviewURL != previewOrigin+"/starters/"+animatedID+"/" || !slices.Equal(withLive[animatedIndex].Stack, []string{"HTML", "Vite"}) {
		t.Fatalf("missing animated live starter: %+v", withLive)
	}
	if name, ok := o.TemplatePreviewPath(animatedID); !ok || name != filepath.Join(dir, "animated", "previews", animatedID+".webp") {
		t.Fatalf("animated preview path = %q, %v", name, ok)
	}
	for id, want := range map[string]string{
		"react-cento-roast": `{"name":"roast"}`, "react-lume-studio": `{"name":"lume"}`,
		animatedID: `{"name":"isometria"}`, "react-animated-vela": `{"name":"vela"}`,
		"react-clothing": `{"name":"clothing"}`,
	} {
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
		if id == "react-clothing" {
			if data, err := os.ReadFile(filepath.Join(workspace, "AGENTS.md")); err != nil || string(data) != "Clothing project instructions" {
				t.Fatalf("missing clothing instructions: %q, %v", data, err)
			}
		}
	}
	if err := orch.SeedTemplate(t.TempDir(), "react-cento-../roast", orch.SeedTemplateOption{TemplatesDir: dir}); err == nil {
		t.Fatal("accepted an invalid Cento template ID")
	}
}
