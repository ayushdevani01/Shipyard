package hooks

import (
	"net/url"
	"strings"
)

// ParseListenAddr converts a bind address or advertised hooks URL into a host:port
// suitable for net/http Server.Addr. Schemes (http/https) and URL paths are stripped;
// bare host:port values pass through unchanged.
func ParseListenAddr(raw string) string {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return ""
	}

	if strings.Contains(raw, "://") {
		u, err := url.Parse(raw)
		if err == nil && u.Host != "" {
			return u.Host
		}
	}

	raw = strings.TrimPrefix(raw, "http://")
	raw = strings.TrimPrefix(raw, "https://")
	if i := strings.Index(raw, "/"); i >= 0 {
		raw = raw[:i]
	}
	return raw
}

// ResolveListenAddr picks the daemon hooks HTTP bind address. listen is
// SHIPYARD_HOOKS_LISTEN (bind-only); advertised is SHIPYARD_HOOKS_ADDR (base URL
// for control-plane callers). When listen is empty, advertised is parsed as a
// fallback so a single ADDR env can configure local dev.
func ResolveListenAddr(listen, advertised, defaultListen string) string {
	if v := ParseListenAddr(listen); v != "" {
		return v
	}
	if v := ParseListenAddr(advertised); v != "" {
		return v
	}
	return defaultListen
}
