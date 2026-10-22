package orch

import "testing"

func TestProviderChainDedupesPreferred(t *testing.T) {
	t.Parallel()

	preferred, fallbacks := providerChain("opencode")
	if preferred != "opencode" {
		t.Fatalf("preferred = %q, want opencode", preferred)
	}
	if len(fallbacks) != 2 {
		t.Fatalf("fallbacks = %v, want 2 entries", fallbacks)
	}
	if fallbacks[0] != "claude" || fallbacks[1] != "codex" {
		t.Fatalf("fallbacks = %v, want [claude codex]", fallbacks)
	}
}

func TestProviderChainDefaultsToOpenCode(t *testing.T) {
	t.Parallel()

	preferred, fallbacks := providerChain("")
	if preferred != "opencode" {
		t.Fatalf("preferred = %q, want opencode", preferred)
	}
	if len(fallbacks) != 2 {
		t.Fatalf("fallbacks = %v, want 2", fallbacks)
	}
}

func TestProviderChainKeepsPreferredFirst(t *testing.T) {
	t.Parallel()

	preferred, fallbacks := providerChain("claude")
	if preferred != "claude" {
		t.Fatalf("preferred = %q, want claude", preferred)
	}
	if fallbacks[0] != "opencode" {
		t.Fatalf("fallbacks[0] = %q, want opencode", fallbacks[0])
	}
}

func TestProviderChainUnknownPreferredGetsFullFallbackList(t *testing.T) {
	t.Parallel()

	preferred, fallbacks := providerChain("gemini")
	if preferred != "gemini" {
		t.Fatalf("preferred = %q, want gemini", preferred)
	}
	if len(fallbacks) != 3 {
		t.Fatalf("fallbacks = %v, want full default list (3)", fallbacks)
	}
	want := []string{"opencode", "claude", "codex"}
	for i, name := range want {
		if fallbacks[i] != name {
			t.Fatalf("fallbacks = %v, want %v", fallbacks, want)
		}
	}
}
