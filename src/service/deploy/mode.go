package deploy

import (
	"fmt"
	"os"
	"strings"
)

// Mode selects which deploy backends ComponentsFromEnv wires up.
type Mode string

const (
	ModeFake   Mode = "fake"
	ModeDocker Mode = "docker"
)

// ParseMode parses s into a Mode. Empty or unset is treated as fake.
func ParseMode(s string) (Mode, error) {
	switch strings.ToLower(strings.TrimSpace(s)) {
	case "", string(ModeFake):
		return ModeFake, nil
	case string(ModeDocker):
		return ModeDocker, nil
	default:
		return "", fmt.Errorf("deploy: unknown mode %q (want fake or docker)", s)
	}
}

// ComponentsFromEnv returns ImageBuilder, Runner, and Router for SHIPYARD_DEPLOY_MODE.
// Defaults to fake. Docker mode uses Caddy with SHIPYARD_CADDY_ADMIN_URL and SHIPYARD_BASE_DOMAIN.
func ComponentsFromEnv() (builder ImageBuilder, runner Runner, router Router, mode Mode, err error) {
	mode, err = ParseMode(os.Getenv("SHIPYARD_DEPLOY_MODE"))
	if err != nil {
		return nil, nil, nil, "", err
	}

	switch mode {
	case ModeFake:
		return NewFakeBuilder(), NewFakeRunner(), NewFakeRouter(), ModeFake, nil
	case ModeDocker:
		adminURL := os.Getenv("SHIPYARD_CADDY_ADMIN_URL")
		if adminURL == "" {
			adminURL = "http://127.0.0.1:2019"
		}
		baseDomain := os.Getenv("SHIPYARD_BASE_DOMAIN")
		if baseDomain == "" {
			baseDomain = "shipyard.local"
		}
		caddy := NewCaddyRouter(adminURL, baseDomain)
		if host := os.Getenv("SHIPYARD_CADDY_UPSTREAM_HOST"); host != "" {
			caddy = caddy.WithUpstreamHost(host)
		}
		var builder ImageBuilder = NewDockerBuilder()
		if ecr, ok := NewECRBuilderFromEnv(); ok {
			builder = ecr
		}
		return builder, NewDockerRunner(), caddy, ModeDocker, nil
	default:
		return nil, nil, nil, "", fmt.Errorf("deploy: unhandled mode %q", mode)
	}
}
