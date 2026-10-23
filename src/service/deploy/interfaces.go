package deploy

import "context"

// Deployer publishes a project workspace and returns its public URL.
type Deployer interface {
	Deploy(ctx context.Context, projectID, workDir string) (url string, err error)
	Undeploy(ctx context.Context, projectID string) error
}

// ImageBuilder builds a Docker image from a project workspace directory.
type ImageBuilder interface {
	Build(ctx context.Context, projectID, workDir string) (imageTag string, err error)
}

// Runner starts and stops deployed containers.
type Runner interface {
	Run(ctx context.Context, projectID, imageTag string) (hostPort int, err error)
	Stop(ctx context.Context, projectID string) error
}

// Router registers and removes reverse-proxy routes at the edge.
type Router interface {
	SetRoute(ctx context.Context, projectID string, hostPort int) error
	DeleteRoute(ctx context.Context, projectID string) error
}
