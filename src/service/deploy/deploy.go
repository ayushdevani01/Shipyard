package deploy

import (
	"context"
	"fmt"
)

// Config holds deploy service settings.
type Config struct {
	BaseDomain string
}

// Service orchestrates build, run, and route registration.
type Service struct {
	cfg     Config
	builder ImageBuilder
	runner  Runner
	router  Router
}

// NewService returns a Deployer backed by the given components.
func NewService(cfg Config, builder ImageBuilder, runner Runner, router Router) *Service {
	if cfg.BaseDomain == "" {
		cfg.BaseDomain = "shipyard.local"
	}
	return &Service{
		cfg:     cfg,
		builder: builder,
		runner:  runner,
		router:  router,
	}
}

// Deploy builds an image, runs the container, and registers a Caddy route.
func (s *Service) Deploy(ctx context.Context, projectID, workDir string) (string, error) {
	imageTag, err := s.builder.Build(ctx, projectID, workDir)
	if err != nil {
		return "", fmt.Errorf("deploy: build: %w", err)
	}

	hostPort, err := s.runner.Run(ctx, projectID, imageTag)
	if err != nil {
		return "", fmt.Errorf("deploy: run: %w", err)
	}

	if err := s.router.SetRoute(ctx, projectID, hostPort); err != nil {
		// Roll back the running container so a failed edge route does not
		// leave an orphaned publish (same cleanup DockerRunner uses on health failure).
		_ = s.runner.Stop(ctx, projectID)
		return "", fmt.Errorf("deploy: route: %w", err)
	}

	return fmt.Sprintf("http://%s.%s", projectID, s.cfg.BaseDomain), nil
}

// Undeploy stops the container and removes its Caddy route.
func (s *Service) Undeploy(ctx context.Context, projectID string) error {
	if err := s.runner.Stop(ctx, projectID); err != nil {
		return fmt.Errorf("deploy: stop: %w", err)
	}
	if err := s.router.DeleteRoute(ctx, projectID); err != nil {
		return fmt.Errorf("deploy: delete route: %w", err)
	}
	return nil
}

var _ Deployer = (*Service)(nil)
