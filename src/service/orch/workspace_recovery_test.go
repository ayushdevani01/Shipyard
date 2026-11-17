package orch_test

import (
	"archive/zip"
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/ayushdevani01/shipyard/src/repo"
	"github.com/ayushdevani01/shipyard/src/service/orch"
	"github.com/ayushdevani01/shipyard/src/service/postgres"
)

func TestReactStartersSeedDistinctSourceWithoutDatabase(t *testing.T) {
	o := orch.New(orch.Config{WorkspaceRoot: t.TempDir(), Store: repo.NewMemoryStore(), Postgres: postgres.NewMemory()})
	for id, heading := range map[string]string{
		"react-vite": "React starter", "react-landing": "Dispatch board",
		"react-portfolio": "Studio Vale", "react-dashboard": "Dispatch overview",
	} {
		t.Run(id, func(t *testing.T) {
			p, err := o.CreateProject(t.Context(), "owner", "app", orch.CreateProjectInput{
				Name: id, Template: id, DesignPreset: "stripe-inspired",
			})
			if err != nil {
				t.Fatal(err)
			}
			if p.DatabaseURL != "" {
				t.Fatal("React starter should not allocate a database")
			}
			dir := o.ProjectWorkspace(p.ID)
			app, err := os.ReadFile(filepath.Join(dir, "src", "App.jsx"))
			if err != nil || !strings.Contains(string(app), heading) {
				t.Fatalf("starter component missing: %v", err)
			}
			for _, name := range []string{"package-lock.json", "DESIGN.md", ".opencode/skills/shipyard-ui/SKILL.md"} {
				if _, err := os.Stat(filepath.Join(dir, name)); err != nil {
					t.Fatalf("%s: %v", name, err)
				}
			}
			if _, err := os.Stat(filepath.Join(dir, "_starters")); !os.IsNotExist(err) {
				t.Fatal("unselected starters should not be copied")
			}
		})
	}
}

func TestWorkspaceZIPAndRestorePreserveExcludedFiles(t *testing.T) {
	o := orch.New(orch.Config{WorkspaceRoot: t.TempDir(), Store: repo.NewMemoryStore(), Postgres: postgres.NewMemory()})
	p, err := o.CreateProject(t.Context(), "owner", "app", orch.CreateProjectInput{Name: "ZIP Test", Template: "react-vite"})
	if err != nil {
		t.Fatal(err)
	}
	dir := o.ProjectWorkspace(p.ID)
	put := func(name, content string) {
		t.Helper()
		file := filepath.Join(dir, name)
		if err := os.MkdirAll(filepath.Dir(file), 0o775); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(file, []byte(content), 0o664); err != nil {
			t.Fatal(err)
		}
	}
	put(".env", "private-test-value")
	put("dist/output.js", "generated build")
	put("note.txt", "original")
	put("config", "original file")
	original, err := o.CaptureCheckpoint(t.Context(), "owner", "app", p.ID)
	if err != nil {
		t.Fatal(err)
	}
	put("note.txt", "changed")
	put("added.txt", "new")
	if err := os.Remove(filepath.Join(dir, "config")); err != nil {
		t.Fatal(err)
	}
	put("config/nested/setting.txt", "new tree")
	_, data, err := o.WorkspaceZIP(t.Context(), "owner", "app", p.ID)
	if err != nil {
		t.Fatal(err)
	}
	z, err := zip.NewReader(bytes.NewReader(data), int64(len(data)))
	if err != nil {
		t.Fatal(err)
	}
	names := map[string]bool{}
	for _, file := range z.File {
		names[file.Name] = true
	}
	if names[".env"] || names["dist/output.js"] || !names["package-lock.json"] || !names["note.txt"] {
		t.Fatalf("unexpected export entries: %v", names)
	}
	if _, _, err := o.WorkspaceZIP(t.Context(), "other-owner", "app", p.ID); err == nil {
		t.Fatal("different owner could export project")
	}
	undo, err := o.RestoreCheckpoint(t.Context(), "owner", "app", p.ID, original.ID)
	if err != nil {
		t.Fatal(err)
	}
	read := func(name, want string) {
		t.Helper()
		data, err := os.ReadFile(filepath.Join(dir, name))
		if err != nil || string(data) != want {
			t.Fatalf("%s = %q, %v; want %q", name, data, err, want)
		}
	}
	read("note.txt", "original")
	read("config", "original file")
	read(".env", "private-test-value")
	read("dist/output.js", "generated build")
	if _, err := os.Stat(filepath.Join(dir, "added.txt")); !os.IsNotExist(err) {
		t.Fatal("restore should remove source added after checkpoint")
	}
	if _, err := o.RestoreCheckpoint(t.Context(), "owner", "app", p.ID, undo.ID); err != nil {
		t.Fatal(err)
	}
	read("note.txt", "changed")
	read("added.txt", "new")
	read("config/nested/setting.txt", "new tree")
}
