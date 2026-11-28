// Package previewtools installs development-only tooling for Vite workspaces.
package previewtools

import (
	"bytes"
	"embed"
	"encoding/json"
	"fmt"
	"os"
	"regexp"
	"strings"
)

//go:embed assets/*
var assets embed.FS

var viteCommand = regexp.MustCompile(`^(\s*vite)(\s|$)`)

// Ensure preserves the build script and original Vite configuration. It wraps
// only the dev command, so inspector code is never included in published builds.
func Ensure(root string) (bool, error) {
	dir, err := os.OpenRoot(root)
	if os.IsNotExist(err) {
		return false, nil
	}
	if err != nil {
		return false, err
	}
	defer dir.Close()
	info, err := dir.Lstat("package.json")
	if os.IsNotExist(err) {
		return false, nil
	}
	if err != nil {
		return false, err
	}
	if !info.Mode().IsRegular() {
		return false, fmt.Errorf("preview package must be a regular file")
	}
	packageMode := info.Mode().Perm()
	data, err := dir.ReadFile("package.json")
	if os.IsNotExist(err) {
		return false, nil
	}
	if err != nil {
		return false, err
	}
	var manifest map[string]json.RawMessage
	if json.Unmarshal(data, &manifest) != nil {
		return false, nil
	}
	var scripts map[string]string
	if json.Unmarshal(manifest["scripts"], &scripts) != nil {
		return false, nil
	}
	dev := scripts["dev"]
	wrapped := strings.Contains(dev, ".shipyard-preview/vite.config.mjs")
	if !wrapped && (!viteCommand.MatchString(dev) || strings.Contains(dev, "--config")) {
		return false, nil
	}
	changed := false
	if err := dir.Mkdir(".shipyard-preview", 0770); err != nil && !os.IsExist(err) {
		return false, err
	}
	info, err = dir.Lstat(".shipyard-preview")
	if err != nil || !info.IsDir() || info.Mode()&os.ModeSymlink != 0 {
		return false, fmt.Errorf("preview tools must be a regular directory")
	}
	toolDir, err := dir.OpenRoot(".shipyard-preview")
	if err != nil {
		return false, err
	}
	defer toolDir.Close()
	for _, name := range []string{"vite.config.mjs", "bridge.js"} {
		content, _ := assets.ReadFile("assets/" + name)
		if info, err := toolDir.Lstat(name); err == nil && !info.Mode().IsRegular() {
			return false, fmt.Errorf("preview tool must be a regular file")
		}
		old, _ := toolDir.ReadFile(name)
		if bytes.Equal(old, content) {
			continue
		}
		if err := toolDir.WriteFile(name, content, 0660); err != nil {
			return false, err
		}
		changed = true
	}
	if !wrapped {
		scripts["dev"] = viteCommand.ReplaceAllString(dev, "${1} --config .shipyard-preview/vite.config.mjs${2}")
		manifest["scripts"], _ = json.Marshal(scripts)
		content, err := json.MarshalIndent(manifest, "", "  ")
		if err != nil {
			return false, err
		}
		if err := dir.WriteFile("package.json", append(content, '\n'), packageMode); err != nil {
			return false, err
		}
		changed = true
	}
	return changed, nil
}
