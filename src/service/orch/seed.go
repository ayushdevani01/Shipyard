package orch

import (
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
)

const DefaultTemplatesDir = "templates"

var skipSeedDirNames = map[string]struct{}{
	".git":         {},
	"node_modules": {},
	".next":        {},
	".shipyard":    {},
}

// SeedTemplateOption configures template seeding into a workspace directory.
type SeedTemplateOption struct {
	// TemplatesDir is the root directory containing template subfolders.
	// When empty, DefaultTemplatesDir is used.
	TemplatesDir string
	// DatabaseURL, when non-empty, writes dstDir/.env with DATABASE_URL and
	// NEXT_PUBLIC_PROJECT_ROOT (absolute workspace path for Locator picker).
	DatabaseURL string
}

// SeedTemplate copies templates/{templateID} into dstDir, skipping node_modules,
// .next, and .git when present in the source tree.
// An empty template source (no files after skip rules) is an error.
func SeedTemplate(dstDir, templateID string, opt SeedTemplateOption) error {
	if _, ok := templateByID(templateID); !ok {
		return fmt.Errorf("%w: unknown template %q", ErrInvalidInput, templateID)
	}

	templatesDir := ResolveTemplatesDir(opt.TemplatesDir)

	srcDir := filepath.Join(templatesDir, templateID)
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
