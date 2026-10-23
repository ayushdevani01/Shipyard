package deploy

import (
	"context"
	"fmt"
	"os/exec"
	"strings"
)

// DockerBuilder builds images using the local Docker CLI.
type DockerBuilder struct{}

// NewDockerBuilder returns an ImageBuilder that invokes docker build.
func NewDockerBuilder() *DockerBuilder {
	return &DockerBuilder{}
}

// Build ensures a Dockerfile exists and builds shipyard/{projectID}:latest.
func (b *DockerBuilder) Build(ctx context.Context, projectID, workDir string) (string, error) {
	if _, _, err := EnsureDockerfile(workDir); err != nil {
		return "", err
	}

	tag := imageTagFor(projectID)
	cmd := exec.CommandContext(ctx, "docker", "build", "-t", tag, workDir)
	out, err := cmd.CombinedOutput()
	if err != nil {
		return "", fmt.Errorf("deploy: docker build: %w: %s", err, strings.TrimSpace(string(out)))
	}
	return tag, nil
}

var _ ImageBuilder = (*DockerBuilder)(nil)
