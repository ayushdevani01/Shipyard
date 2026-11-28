package orch

import (
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"strings"

	"github.com/ayushdevani01/shipyard/src/service/previewtools"
)

const DefaultTemplatesDir = "templates"

var skipSeedDirNames = map[string]struct{}{
	".git":         {},
	"node_modules": {},
	".next":        {},
	"dist":         {},
	".shipyard":    {},
	"_starters":    {},
}

// SeedTemplateOption configures template seeding into a workspace directory.
type SeedTemplateOption struct {
	// TemplatesDir is the root directory containing template subfolders.
	// When empty, DefaultTemplatesDir is used.
	TemplatesDir string
	// DatabaseURL, when non-empty, writes dstDir/.env with DATABASE_URL and
	// NEXT_PUBLIC_PROJECT_ROOT (absolute workspace path for Locator picker).
	DatabaseURL  string
	DesignPreset string
}

// SeedTemplate copies templates/{templateID} into dstDir, skipping node_modules,
// build output, and .git when present in the source tree.
// An empty template source (no files after skip rules) is an error.
func SeedTemplate(dstDir, templateID string, opt SeedTemplateOption) error {
	templatesDir := ResolveTemplatesDir(opt.TemplatesDir)
	template, ok := templateByID(templatesDir, templateID)
	if !ok {
		return fmt.Errorf("%w: unknown template %q", ErrInvalidInput, templateID)
	}

	source := template.source
	if source == "" {
		source = templateID
	}
	srcDir := filepath.Join(templatesDir, source)
	info, err := os.Stat(srcDir)
	if err != nil {
		return fmt.Errorf("orch: template source %q: %w", srcDir, err)
	}
	if !info.IsDir() {
		return fmt.Errorf("orch: template source %q is not a directory", srcDir)
	}

	if err := os.MkdirAll(dstDir, workspaceDirMode); err != nil {
		return fmt.Errorf("orch: mkdir workspace %q: %w", dstDir, err)
	}
	n, err := copyTemplateTree(srcDir, dstDir)
	if err != nil {
		return fmt.Errorf("orch: seed template %q: %w", templateID, err)
	}
	if n == 0 {
		return fmt.Errorf("%w: template %q is empty (no files to seed)", ErrInvalidInput, templateID)
	}
	if template.starter != "" {
		if err := copyTemplateFile(filepath.Join(srcDir, "_starters", template.starter+".jsx"), filepath.Join(dstDir, "src", "App.jsx"), workspaceFileMode); err != nil {
			return fmt.Errorf("orch: seed starter: %w", err)
		}
	}
	if template.source != "" {
		skill := filepath.Join(".opencode", "skills", "shipyard-ui", "SKILL.md")
		if err := copyTemplateFile(filepath.Join(templatesDir, "nextjs-postgres", skill), filepath.Join(dstDir, skill), workspaceFileMode); err != nil {
			return fmt.Errorf("orch: seed design skill: %w", err)
		}
	}
	if _, err := previewtools.Ensure(dstDir); err != nil {
		return fmt.Errorf("orch: seed preview tools: %w", err)
	}
	if opt.DesignPreset != "" {
		preset, ok := designPresets[opt.DesignPreset]
		if !ok {
			return fmt.Errorf("%w: unknown design preset", ErrInvalidInput)
		}
		if err := os.WriteFile(filepath.Join(dstDir, "DESIGN.md"), []byte(preset), workspaceFileMode); err != nil {
			return fmt.Errorf("orch: seed design preset: %w", err)
		}
	}
	if opt.DatabaseURL != "" {
		if err := writeProjectEnv(dstDir, opt.DatabaseURL); err != nil {
			return fmt.Errorf("orch: write .env: %w", err)
		}
	}
	return nil
}

func pathHasSkippedSeedDir(rel string) bool {
	for _, part := range strings.Split(filepath.ToSlash(rel), "/") {
		if _, skip := skipSeedDirNames[part]; skip {
			return true
		}
	}
	return false
}

func copyTemplateTree(srcRoot, dstRoot string) (int, error) {
	copied := 0
	err := filepath.WalkDir(srcRoot, func(path string, d fs.DirEntry, walkErr error) error {
		// Skip ignored names before handling walkErr / IsDir. On Windows,
		// node_modules often contains directory junctions; ReadDir can fail with
		// "Incorrect function" unless we SkipDir (or ignore) those entries first.
		name := ""
		if d != nil {
			name = d.Name()
		} else {
			name = filepath.Base(path)
		}
		if _, skip := skipSeedDirNames[name]; skip {
			if walkErr != nil || d == nil || d.IsDir() {
				return filepath.SkipDir
			}
			return nil
		}
		rel, relErr := filepath.Rel(srcRoot, path)
		if relErr == nil && pathHasSkippedSeedDir(rel) {
			// Defensive: never copy under a skipped ancestor (also swallows walkErr).
			return filepath.SkipDir
		}
		if walkErr != nil {
			return walkErr
		}
		if relErr != nil {
			return relErr
		}
		if rel == "." {
			return nil
		}
		if d.IsDir() {
			return os.MkdirAll(filepath.Join(dstRoot, rel), workspaceDirMode)
		}

		srcInfo, err := d.Info()
		if err != nil {
			return err
		}
		if err := copyTemplateFile(path, filepath.Join(dstRoot, rel), srcInfo.Mode()|0o060); err != nil {
			return err
		}
		copied++
		return nil
	})
	return copied, err
}

func copyTemplateFile(src, dst string, mode fs.FileMode) error {
	in, err := os.Open(src)
	if err != nil {
		return err
	}
	defer in.Close()

	if err := os.MkdirAll(filepath.Dir(dst), workspaceDirMode); err != nil {
		return err
	}

	out, err := os.OpenFile(dst, os.O_CREATE|os.O_WRONLY|os.O_TRUNC, mode.Perm())
	if err != nil {
		return err
	}
	defer out.Close()

	_, err = io.Copy(out, in)
	return err
}

func writeProjectEnv(dir, databaseURL string) error {
	absDir, err := filepath.Abs(dir)
	if err != nil {
		return err
	}
	// Forward slashes so NEXT_PUBLIC_* is stable across Windows/Linux MicroVMs.
	root := filepath.ToSlash(absDir)
	content := fmt.Sprintf("DATABASE_URL=%s\nNEXT_PUBLIC_PROJECT_ROOT=%s\n", databaseURL, root)
	path := filepath.Join(dir, ".env")
	return os.WriteFile(path, []byte(content), workspaceFileMode)
}
