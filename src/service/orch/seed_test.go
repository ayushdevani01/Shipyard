package orch_test

import (
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"testing"

	"github.com/ayushdevani01/shipyard/src/service/orch"
)

var packageJSONDepVersionRe = regexp.MustCompile(`"([^"]+)":\s*"([^"]+)"`)

// parsePackageJSONDepVersion returns the raw version string for a dependency key
// (strips leading ^/~/=/v). Empty if the key is absent.
func parsePackageJSONDepVersion(pkgJSON, name string) string {
	for _, m := range packageJSONDepVersionRe.FindAllStringSubmatch(pkgJSON, -1) {
		if len(m) < 3 || m[1] != name {
			continue
		}
		ver := strings.TrimSpace(m[2])
		ver = strings.TrimPrefix(ver, "^")
		ver = strings.TrimPrefix(ver, "~")
		ver = strings.TrimPrefix(ver, "=")
		ver = strings.TrimPrefix(ver, "v")
		return ver
	}
	return ""
}

func nextVersionAtLeast(ver string, major, minor, patch int) bool {
	parts := strings.Split(ver, ".")
	if len(parts) < 3 {
		return false
	}
	maj, err1 := strconv.Atoi(parts[0])
	min, err2 := strconv.Atoi(parts[1])
	patStr := parts[2]
	for i, r := range patStr {
		if r < '0' || r > '9' {
			patStr = patStr[:i]
			break
		}
	}
	pat, err3 := strconv.Atoi(patStr)
	if err1 != nil || err2 != nil || err3 != nil {
		return false
	}
	if maj != major {
		return maj > major
	}
	if min != minor {
		return min > minor
	}
	return pat >= patch
}

func writeTemplateFixture(t *testing.T, root, templateID string) {
	t.Helper()

	base := filepath.Join(root, templateID)
	dirs := []string{
		base,
		filepath.Join(base, "app"),
		filepath.Join(base, "node_modules", "pkg"),
		filepath.Join(base, ".git", "objects"),
		filepath.Join(base, ".next", "cache"),
	}
	for _, dir := range dirs {
		if err := os.MkdirAll(dir, 0o755); err != nil {
			t.Fatalf("MkdirAll(%q): %v", dir, err)
		}
	}
	files := map[string]string{
		filepath.Join(base, "README.md"):                       "# demo\n",
		filepath.Join(base, "app", "page.tsx"):                 "export default function Page() {}\n",
		filepath.Join(base, "node_modules", "pkg", "index.js"): "module.exports = {};\n",
		filepath.Join(base, ".git", "config"):                  "[core]\n",
		filepath.Join(base, ".next", "cache", "x"):             "cached\n",
	}
	for path, content := range files {
		if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
			t.Fatalf("WriteFile(%q): %v", path, err)
		}
	}
}

func TestSeedTemplateCopiesAndSkipsIgnoredDirs(t *testing.T) {
	t.Parallel()

	templatesRoot := t.TempDir()
	writeTemplateFixture(t, templatesRoot, "nextjs-postgres")

	dst := t.TempDir()
	err := orch.SeedTemplate(dst, "nextjs-postgres", orch.SeedTemplateOption{
		TemplatesDir: templatesRoot,
	})
	if err != nil {
		t.Fatalf("SeedTemplate: %v", err)
	}

	for _, rel := range []string{"README.md", "app/page.tsx"} {
		if _, err := os.Stat(filepath.Join(dst, filepath.FromSlash(rel))); err != nil {
			t.Errorf("expected copied file %q: %v", rel, err)
		}
	}
	for _, rel := range []string{
		"node_modules/pkg/index.js",
		".git/config",
		".next/cache/x",
	} {
		if _, err := os.Stat(filepath.Join(dst, filepath.FromSlash(rel))); err == nil {
			t.Errorf("expected skipped path %q to be absent", rel)
		}
	}
}

func TestSeedTemplateWritesEnv(t *testing.T) {
	t.Parallel()

	templatesRoot := t.TempDir()
	writeTemplateFixture(t, templatesRoot, "nextjs-postgres")

	dst := t.TempDir()
	dsn := "postgres://user:pass@localhost:5432/demo"
	if err := orch.SeedTemplate(dst, "nextjs-postgres", orch.SeedTemplateOption{
		TemplatesDir: templatesRoot,
		DatabaseURL:  dsn,
	}); err != nil {
		t.Fatalf("SeedTemplate: %v", err)
	}

	data, err := os.ReadFile(filepath.Join(dst, ".env"))
	if err != nil {
		t.Fatalf("ReadFile(.env): %v", err)
	}
	got := string(data)
	absDst, err := filepath.Abs(dst)
	if err != nil {
		t.Fatalf("Abs(dst): %v", err)
	}
	wantRoot := filepath.ToSlash(absDst)
	want := "DATABASE_URL=" + dsn + "\nNEXT_PUBLIC_PROJECT_ROOT=" + wantRoot + "\n"
	if got != want {
		t.Fatalf(".env = %q, want %q", got, want)
	}
}

func TestSeedTemplateUnknownTemplate(t *testing.T) {
	t.Parallel()

	err := orch.SeedTemplate(t.TempDir(), "missing-template", orch.SeedTemplateOption{
		TemplatesDir: t.TempDir(),
	})
	if err == nil {
		t.Fatal("expected error for unknown template")
	}
	if !strings.Contains(err.Error(), "unknown template") {
		t.Fatalf("error = %v, want unknown template", err)
	}
}

func TestSeedTemplateEmptySource(t *testing.T) {
	t.Parallel()

	templatesRoot := t.TempDir()
	empty := filepath.Join(templatesRoot, "nextjs-postgres")
	if err := os.MkdirAll(empty, 0o755); err != nil {
		t.Fatalf("MkdirAll: %v", err)
	}
	// Only skip-dirs — must not count as a successful seed.
	for _, name := range []string{"node_modules", ".next", ".git"} {
		if err := os.MkdirAll(filepath.Join(empty, name, "x"), 0o755); err != nil {
			t.Fatalf("MkdirAll(%s): %v", name, err)
		}
		if err := os.WriteFile(filepath.Join(empty, name, "x", "f"), []byte("x"), 0o644); err != nil {
			t.Fatalf("WriteFile(%s): %v", name, err)
		}
	}

	err := orch.SeedTemplate(t.TempDir(), "nextjs-postgres", orch.SeedTemplateOption{
		TemplatesDir: templatesRoot,
		DatabaseURL:  "postgres://x",
	})
	if err == nil {
		t.Fatal("expected error for empty template seed")
	}
	if !strings.Contains(err.Error(), "empty") {
		t.Fatalf("error = %v, want empty template", err)
	}
	if !strings.Contains(err.Error(), orch.ErrInvalidInput.Error()) {
		t.Fatalf("error = %v, want wrap ErrInvalidInput", err)
	}
}

func TestSeedTemplateSkipsUnreadableNodeModules(t *testing.T) {
	t.Parallel()

	templatesRoot := t.TempDir()
	src := filepath.Join(templatesRoot, "nextjs-postgres")
	if err := os.MkdirAll(filepath.Join(src, "app"), 0o755); err != nil {
		t.Fatalf("MkdirAll: %v", err)
	}
	if err := os.WriteFile(filepath.Join(src, "app", "page.tsx"), []byte("export default function Page(){}\n"), 0o644); err != nil {
		t.Fatalf("WriteFile: %v", err)
	}

	// Broken junction named node_modules: WalkDir may surface walkErr /
	// "Incorrect function" on Windows unless skip-dirs are honored first.
	nm := filepath.Join(src, "node_modules")
	target := filepath.Join(t.TempDir(), "does-not-exist-target")
	out, err := exec.Command("cmd", "/c", "mklink", "/J", nm, target).CombinedOutput()
	if err != nil {
		t.Skipf("mklink /J unavailable: %v (%s)", err, out)
	}

	dst := t.TempDir()
	if err := orch.SeedTemplate(dst, "nextjs-postgres", orch.SeedTemplateOption{
		TemplatesDir: templatesRoot,
	}); err != nil {
		t.Fatalf("SeedTemplate: %v", err)
	}
	if _, err := os.Stat(filepath.Join(dst, "app", "page.tsx")); err != nil {
		t.Fatalf("expected seeded file: %v", err)
	}
	if _, err := os.Stat(filepath.Join(dst, "node_modules")); err == nil {
		t.Fatal("node_modules should not be seeded")
	}
}

func TestSeedTemplateRealNextJSPostgres(t *testing.T) {
	root, err := orch.ModuleRoot()
	if err != nil {
		t.Fatalf("ModuleRoot: %v", err)
	}
	templatesDir := filepath.Join(root, "templates")
	src := filepath.Join(templatesDir, "nextjs-postgres")
	if info, err := os.Stat(src); err != nil || !info.IsDir() {
		t.Skip("repo template not available at", src)
	}

	dst := t.TempDir()
	if err := orch.SeedTemplate(dst, "nextjs-postgres", orch.SeedTemplateOption{
		TemplatesDir: templatesDir,
	}); err != nil {
		t.Fatalf("SeedTemplate: %v", err)
	}

	for _, rel := range []string{
		"package.json",
		"next.config.js",
		"app/page.tsx",
		"app/layout.tsx",
		"lib/db.ts",
		"components/element-click-bridge.tsx",
		"AGENTS.md",
		"CLAUDE.md",
		".opencode/skills/shipyard-ui/SKILL.md",
	} {
		if _, err := os.Stat(filepath.Join(dst, filepath.FromSlash(rel))); err != nil {
			t.Errorf("expected %q: %v", rel, err)
		}
	}

	pkg, err := os.ReadFile(filepath.Join(dst, "package.json"))
	if err != nil {
		t.Fatalf("package.json: %v", err)
	}
	pkgStr := string(pkg)
	// §9.22: Next ≥16.2.11 (prefer 16.2.12).
	nextVer := parsePackageJSONDepVersion(pkgStr, "next")
	if nextVer == "" {
		t.Fatalf("package.json missing next dependency: %s", pkgStr)
	}
	if !nextVersionAtLeast(nextVer, 16, 2, 11) {
		t.Fatalf("package.json next=%q below §9.22 floor 16.2.11", nextVer)
	}
	if !strings.Contains(pkgStr, `"@locator/webpack-loader"`) {
		t.Fatalf("package.json missing @locator/webpack-loader")
	}

	cfg, err := os.ReadFile(filepath.Join(dst, "next.config.js"))
	if err != nil {
		t.Fatalf("next.config.js: %v", err)
	}
	if !strings.Contains(string(cfg), "@locator/webpack-loader") {
		t.Fatal("next.config.js missing locator loader")
	}
	if !strings.Contains(string(cfg), "turbopack") {
		t.Fatal("next.config.js missing turbopack.rules for locator")
	}
}

func TestResolveTemplatesDirFallsBackToModuleRoot(t *testing.T) {
	root, err := orch.ModuleRoot()
	if err != nil {
		t.Fatalf("ModuleRoot: %v", err)
	}
	templatesAtRoot := filepath.Join(root, "templates")
	if info, err := os.Stat(templatesAtRoot); err != nil || !info.IsDir() {
		t.Skip("repo templates/ not available")
	}

	// From a module subdirectory where relative ./templates does not exist,
	// ResolveTemplatesDir should climb to go.mod and use <root>/templates.
	subdir := filepath.Join(root, "src", "service", "orch")
	if info, err := os.Stat(subdir); err != nil || !info.IsDir() {
		t.Skip("orch package dir not available")
	}
	if _, err := os.Stat(filepath.Join(subdir, "templates")); err == nil {
		t.Skip("subdir unexpectedly has templates/; cannot test fallback")
	}

	cwd, err := os.Getwd()
	if err != nil {
		t.Fatalf("Getwd: %v", err)
	}
	if err := os.Chdir(subdir); err != nil {
		t.Fatalf("Chdir: %v", err)
	}
	t.Cleanup(func() { _ = os.Chdir(cwd) })

	got := orch.ResolveTemplatesDir("templates")
	if filepath.Clean(got) != filepath.Clean(templatesAtRoot) {
		t.Fatalf("ResolveTemplatesDir = %q, want %q (module-root fallback)", got, templatesAtRoot)
	}
}
