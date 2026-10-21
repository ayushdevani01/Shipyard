package sync

import (
	"path"
	"strings"
)

var ignorePrefixes = []string{
	"node_modules/",
	".next/",
	".cache/",
	".shipyard-mirror/", // LocalFS default mirror under workDir — never re-sync
	".shipyard/",        // runtime env / secrets.env — not project source
}

var alwaysIncludePrefixes = []string{
	".git/",
	".claude/",
	".opencode/",
	".codex/",
}

// agentHomeSegments are path components that mark an agent home directory.
// auth.json under any of these must never sync (§9.5 / §9.22).
var agentHomeSegments = map[string]struct{}{
	".claude":   {},
	".opencode": {},
	".codex":    {},
}

func isCredentialFile(rel string) bool {
	clean := path.Clean(strings.ReplaceAll(rel, "\\", "/"))
	base := path.Base(clean)

	// **/.credentials.json at any depth (includes **/.claude/.credentials.json).
	if base == ".credentials.json" {
		return true
	}

	if base != "auth.json" {
		return false
	}

	dir := path.Dir(clean)

	// Any auth.json under agent homes (.claude / .opencode / .codex).
	if hasAgentHomeSegment(dir) {
		return true
	}

	// OpenCode XDG auth: **/.local/share/opencode/auth.json
	// (segment "opencode" is not ".opencode", so agent-home check does not cover it).
	if clean == ".local/share/opencode/auth.json" ||
		strings.HasSuffix(clean, "/.local/share/opencode/auth.json") {
		return true
	}

	return false
}

func hasAgentHomeSegment(dir string) bool {
	if dir == "." || dir == "" {
		return false
	}
	for _, seg := range strings.Split(dir, "/") {
		if _, ok := agentHomeSegments[seg]; ok {
			return true
		}
	}
	return false
}

func hasPrefix(rel, prefix string) bool {
	if rel == strings.TrimSuffix(prefix, "/") {
		return true
	}
	return strings.HasPrefix(rel, prefix)
}

// ShouldSync reports whether rel (workdir-relative, slash-separated) belongs in sync.
func ShouldSync(rel string) bool {
	rel = path.Clean(strings.ReplaceAll(rel, "\\", "/"))
	if rel == "." || rel == ".." || strings.HasPrefix(rel, "../") {
		return false
	}
	if isCredentialFile(rel) {
		return false
	}

	for _, p := range alwaysIncludePrefixes {
		if hasPrefix(rel, p) {
			return true
		}
	}

	for _, p := range ignorePrefixes {
		if hasPrefix(rel, p) || strings.Contains("/"+rel+"/", "/"+strings.TrimSuffix(p, "/")+"/") {
			return false
		}
	}

	return true
}
