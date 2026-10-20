package agents

// Registry returns agent providers keyed by name.
func Registry() map[string]Provider {
	return map[string]Provider{
		"opencode": openCodeProvider{},
		"codex":    codexProvider{},
		"claude":   claudeProvider{},
	}
}

// Get returns a provider by name.
func Get(name string) (Provider, bool) {
	p, ok := Registry()[name]
	return p, ok
}
