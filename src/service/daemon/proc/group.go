package proc

import (
	"context"
	"fmt"
	"os"
	"os/exec"
	"strings"
)

// NewGroupCommand builds a command configured for its own process group (not started).
//
// ctx is accepted for call-site consistency with StartInGroup but is intentionally
// not wired to exec.CommandContext: context cancel would Kill only the root PID and
// orphan process-group children. Cancel via KillGroup / Interrupt instead.
func NewGroupCommand(ctx context.Context, name string, args []string, cfg StartConfig) *exec.Cmd {
	_ = ctx
	cmd := exec.Command(name, args...)
	applyProcessGroup(cmd)
	if cfg.Dir != "" {
		cmd.Dir = cfg.Dir
	}
	env := cfg.Env
	if env == nil {
		env = os.Environ()
	}
	cmd.Env = SandboxEnvironment(env)
	return cmd
}

// SandboxEnvironment keeps control-plane credentials out of agent, install,
// and preview children, including when a launcher has inherited those values.
func SandboxEnvironment(env []string) []string {
	out := make([]string, 0, len(env))
	for _, entry := range env {
		key, _, _ := strings.Cut(entry, "=")
		key = strings.ToUpper(key)
		if strings.HasPrefix(key, "GITHUB_") || strings.HasPrefix(key, "GH_") || key == "SHIPYARD_AES_KEY" || key == "SHIPYARD_SESSION_SECRET" {
			continue
		}
		out = append(out, entry)
	}
	return out
}

// StartInGroup starts a process in its own process group.
func StartInGroup(ctx context.Context, name string, args []string, cfg StartConfig) (*exec.Cmd, error) {
	cmd := NewGroupCommand(ctx, name, args, cfg)
	if err := cmd.Start(); err != nil {
		return nil, fmt.Errorf("start %q: %w", name, err)
	}
	return cmd, nil
}
