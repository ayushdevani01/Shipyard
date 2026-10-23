package deploy

import (
	"context"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"time"
)

const containerNamePrefix = "shipyard-"

// errHealthWaiting indicates the container health check has not finished yet
// (status is "starting" or empty). waitHealthy should keep polling.
var errHealthWaiting = errors.New("deploy: health check still waiting")

// DockerRunner runs containers with published ports and on-failure restart policy
// (spec LaunchPad: Docker on-failure health/restart).
type DockerRunner struct {
	// AppPort is the container listen port published to the host (default 3000).
	AppPort int
	// HealthPath is the HTTP path probed inside the container (default "/").
	HealthPath string
}

// NewDockerRunner returns a Runner backed by the Docker CLI.
func NewDockerRunner() *DockerRunner {
	return &DockerRunner{}
}

func (r *DockerRunner) appPort() int {
	if r != nil && r.AppPort > 0 {
		return r.AppPort
	}
	if v := strings.TrimSpace(os.Getenv("SHIPYARD_DEPLOY_APP_PORT")); v != "" {
		if n, err := strconv.Atoi(v); err == nil && n > 0 {
			return n
		}
	}
	return 3000
}

func (r *DockerRunner) healthPath() string {
	if r != nil && r.HealthPath != "" {
		return r.HealthPath
	}
	if v := strings.TrimSpace(os.Getenv("SHIPYARD_DEPLOY_HEALTH_PATH")); v != "" {
		if !strings.HasPrefix(v, "/") {
			v = "/" + v
		}
		return v
	}
	return "/"
}

// resolveEnvFile returns an optional docker --env-file path.
// Order: SHIPYARD_DEPLOY_ENV_FILE, else {SHIPYARD_WORKSPACE_ROOT}/{projectID}/.env if present.
func resolveEnvFile(projectID string) string {
	if v := strings.TrimSpace(os.Getenv("SHIPYARD_DEPLOY_ENV_FILE")); v != "" {
		return v
	}
	root := strings.TrimSpace(os.Getenv("SHIPYARD_WORKSPACE_ROOT"))
	if root == "" {
		root = "workspace"
	}
	p := filepath.Join(root, projectID, ".env")
	st, err := os.Stat(p)
	if err != nil || st.IsDir() {
		return ""
	}
	return p
}

// dockerRunArgs builds the `docker run` argument list (excluding the docker binary).
// Restart policy is always on-failure (spec LaunchPad).
func (r *DockerRunner) dockerRunArgs(projectID, imageTag string) []string {
	name := containerNamePrefix + projectID
	port := r.appPort()
	path := r.healthPath()
	args := []string{
		"run", "-d",
		"--name", name,
		"--restart", "on-failure",
		"-p", fmt.Sprintf("0:%d", port),
		"--health-cmd", fmt.Sprintf("wget -qO- http://127.0.0.1:%d%s || exit 1", port, path),
		"--health-interval", "2s",
		"--health-timeout", "3s",
		"--health-retries", "10",
	}
	if ef := resolveEnvFile(projectID); ef != "" {
		args = append(args, "--env-file", ef)
	}
	return append(args, imageTag)
}

// Run starts a container and waits for its health check to pass.
//
// Health probe uses wget against http://127.0.0.1:{AppPort}{HealthPath}. node:22-alpine
// does not ship wget by default — the image Dockerfile MUST install wget (e.g.
// `RUN apk add --no-cache wget`) so the healthcheck can succeed.
//
// When {workspace}/{projectID}/.env exists (or SHIPYARD_DEPLOY_ENV_FILE is set),
// docker run gets `--env-file` so runtime secrets/config are injected without baking
// them into the image.
func (r *DockerRunner) Run(ctx context.Context, projectID, imageTag string) (int, error) {
	name := containerNamePrefix + projectID
	port := r.appPort()

	_ = exec.CommandContext(ctx, "docker", "rm", "-f", name).Run()

	args := r.dockerRunArgs(projectID, imageTag)
	run := exec.CommandContext(ctx, "docker", args...)
	out, err := run.CombinedOutput()
	if err != nil {
		return 0, fmt.Errorf("deploy: docker run: %w: %s", err, strings.TrimSpace(string(out)))
	}

	hostPort, err := publishedPortFor(ctx, name, port)
	if err != nil {
		_ = exec.CommandContext(ctx, "docker", "rm", "-f", name).Run()
		return 0, err
	}

	if err := waitHealthy(ctx, name); err != nil {
		_ = exec.CommandContext(ctx, "docker", "rm", "-f", name).Run()
		return 0, err
	}

	return hostPort, nil
}

// Stop removes the deployed container for projectID.
func (r *DockerRunner) Stop(ctx context.Context, projectID string) error {
	name := containerNamePrefix + projectID
	cmd := exec.CommandContext(ctx, "docker", "rm", "-f", name)
	out, err := cmd.CombinedOutput()
	if err != nil {
		return fmt.Errorf("deploy: docker rm: %w: %s", err, strings.TrimSpace(string(out)))
	}
	return nil
}

func publishedPort(ctx context.Context, containerName string) (int, error) {
	return publishedPortFor(ctx, containerName, 3000)
}

func publishedPortFor(ctx context.Context, containerName string, containerPort int) (int, error) {
	if containerPort <= 0 {
		containerPort = 3000
	}
	cmd := exec.CommandContext(ctx, "docker", "port", containerName, fmt.Sprintf("%d/tcp", containerPort))
	out, err := cmd.CombinedOutput()
	if err != nil {
		return 0, fmt.Errorf("deploy: docker port: %w: %s", err, strings.TrimSpace(string(out)))
	}
	return parsePublishedPort(string(out))
}

// parsePublishedPort extracts the host port from `docker port` output such as
// "0.0.0.0:49152" or "[::]:1234".
func parsePublishedPort(output string) (int, error) {
	line := strings.TrimSpace(output)
	if line == "" {
		return 0, fmt.Errorf("deploy: docker port: empty mapping")
	}
	// Take the first line only (docker may emit IPv4 and IPv6 mappings).
	if i := strings.IndexByte(line, '\n'); i >= 0 {
		line = strings.TrimSpace(line[:i])
	}
	idx := strings.LastIndex(line, ":")
	if idx < 0 || idx == len(line)-1 {
		return 0, fmt.Errorf("deploy: parse host port %q: missing port", line)
	}
	portStr := line[idx+1:]
	port, err := strconv.Atoi(portStr)
	if err != nil {
		return 0, fmt.Errorf("deploy: parse host port %q: %w", portStr, err)
	}
	if port <= 0 || port > 65535 {
		return 0, fmt.Errorf("deploy: parse host port %q: out of range", portStr)
	}
	return port, nil
}

func waitHealthy(ctx context.Context, containerName string) error {
	for {
		cmd := exec.CommandContext(ctx, "docker", "inspect", "--format", "{{.State.Health.Status}}", containerName)
		out, err := cmd.CombinedOutput()
		if err != nil {
			return fmt.Errorf("deploy: health inspect: %w: %s", err, strings.TrimSpace(string(out)))
		}
		status := strings.TrimSpace(string(out))
		switch err := interpretHealthStatus(status); {
		case err == nil:
			return nil
		case errors.Is(err, errHealthWaiting):
			// keep polling
		default:
			return fmt.Errorf("deploy: container %s: %w", containerName, err)
		}

		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-time.After(500 * time.Millisecond):
		}
	}
}

// interpretHealthStatus maps docker inspect Health.Status to an error.
// nil means healthy; errHealthWaiting means still starting / empty; any other
// error means unhealthy or unrecognized.
func interpretHealthStatus(status string) error {
	switch strings.TrimSpace(status) {
	case "healthy":
		return nil
	case "starting", "":
		return errHealthWaiting
	case "unhealthy":
		return fmt.Errorf("unhealthy")
	default:
		return fmt.Errorf("unexpected health status %q", status)
	}
}

var _ Runner = (*DockerRunner)(nil)
