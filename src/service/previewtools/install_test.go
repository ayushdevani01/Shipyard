package previewtools

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestEnsurePreservesBuildAndWrapsDevIdempotently(t *testing.T) {
	root := t.TempDir()
	manifest := []byte(`{"name":"example","scripts":{"dev":"vite --host 0.0.0.0","build":"tsc -b && vite build"},"dependencies":{"react":"19"}}`)
	if err := os.WriteFile(filepath.Join(root, "package.json"), manifest, 0600); err != nil {
		t.Fatal(err)
	}
	if changed, err := Ensure(root); err != nil || !changed {
		t.Fatalf("install = %v, %v", changed, err)
	}
	data, _ := os.ReadFile(filepath.Join(root, "package.json"))
	var result struct {
		Scripts      map[string]string
		Dependencies map[string]string
	}
	if err := json.Unmarshal(data, &result); err != nil {
		t.Fatal(err)
	}
	if result.Scripts["build"] != "tsc -b && vite build" || result.Dependencies["react"] != "19" || !strings.HasSuffix(result.Scripts["dev"], "--host 0.0.0.0") || !strings.Contains(result.Scripts["dev"], "--config .shipyard-preview/vite.config.mjs") {
		t.Fatalf("changed unrelated settings: %s", data)
	}
	for _, name := range []string{"vite.config.mjs", "bridge.js"} {
		if info, err := os.Stat(filepath.Join(root, ".shipyard-preview", name)); err != nil || info.Size() == 0 {
			t.Fatalf("missing %s: %v", name, err)
		}
	}
	if changed, err := Ensure(root); err != nil || changed {
		t.Fatalf("repeat install = %v, %v", changed, err)
	}
}

func TestEnsureLeavesNextAndExplicitConfigsAlone(t *testing.T) {
	for _, dev := range []string{"next dev", "vite --config custom.config.ts"} {
		root := t.TempDir()
		data, _ := json.Marshal(map[string]any{"scripts": map[string]string{"dev": dev}})
		_ = os.WriteFile(filepath.Join(root, "package.json"), data, 0600)
		if changed, err := Ensure(root); err != nil || changed {
			t.Fatalf("%s: %v, %v", dev, changed, err)
		}
	}
}

func TestEnsureRejectsEscapingToolSymlink(t *testing.T) {
	root, outside := t.TempDir(), t.TempDir()
	_ = os.WriteFile(filepath.Join(root, "package.json"), []byte(`{"scripts":{"dev":"vite"}}`), 0600)
	if err := os.Symlink(outside, filepath.Join(root, ".shipyard-preview")); err != nil {
		t.Skip(err)
	}
	if _, err := Ensure(root); err == nil {
		t.Fatal("accepted a symlink to outside the project")
	}
	entries, _ := os.ReadDir(outside)
	if len(entries) != 0 {
		t.Fatal("wrote outside the project")
	}
}
