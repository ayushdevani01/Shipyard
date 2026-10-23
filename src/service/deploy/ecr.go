package deploy

import (
	"context"
	"fmt"
	"os"
	"os/exec"
	"strings"
)

// ECRBuilder builds a local Docker image and retags it for Amazon ECR.
// It does not call the network during construction. Push happens only when
// Build runs and SHIPYARD_ECR_PUSH=1 (explicit); otherwise it returns the ECR
// tag after a local `docker tag` so the runner can still use a local image.
//
// When DoPush is true, Authorize (GetAuthorizationToken + docker login) runs
// before `docker push`. Push is never implied by setting SHIPYARD_ECR_REPOSITORY alone.
type ECRBuilder struct {
	// Repository is the ECR repo URI prefix, e.g. 123.dkr.ecr.us-east-1.amazonaws.com/shipyard
	Repository string
	// DoPush when true runs authorize + `docker push` (remote). Default from SHIPYARD_ECR_PUSH.
	DoPush bool
	// Auth performs GetAuthorizationToken + docker login before push. Required when DoPush.
	Auth ECRAuthorizer
}

// NewECRBuilderFromEnv returns an ECR-aware builder when SHIPYARD_ECR_REPOSITORY is set.
// Push stays off unless SHIPYARD_ECR_PUSH is 1/true. Auth is wired from AWS env creds
// when push is enabled (GetAuthorizationToken path); missing creds surface at Build.
func NewECRBuilderFromEnv() (*ECRBuilder, bool) {
	repo := strings.TrimSpace(os.Getenv("SHIPYARD_ECR_REPOSITORY"))
	if repo == "" {
		return nil, false
	}
	push := strings.EqualFold(strings.TrimSpace(os.Getenv("SHIPYARD_ECR_PUSH")), "1") ||
		strings.EqualFold(strings.TrimSpace(os.Getenv("SHIPYARD_ECR_PUSH")), "true")
	b := &ECRBuilder{Repository: strings.TrimRight(repo, "/"), DoPush: push}
	if push {
		if auth, ok := NewECRAuthorizerFromEnv(); ok {
			b.Auth = auth
		}
	}
	return b, true
}

// Build builds locally, tags for ECR, and optionally authorizes + pushes.
func (b *ECRBuilder) Build(ctx context.Context, projectID, workDir string) (string, error) {
	if b == nil || strings.TrimSpace(b.Repository) == "" {
		return "", fmt.Errorf("deploy: ECR repository is not configured")
	}
	if b.DoPush && b.Auth == nil {
		return "", fmt.Errorf("deploy: ECR push requires auth (set AWS credentials for GetAuthorizationToken)")
	}
	local, err := NewDockerBuilder().Build(ctx, projectID, workDir)
	if err != nil {
		return "", err
	}
	ecrTag := fmt.Sprintf("%s/%s:latest", b.Repository, sanitizeECRName(projectID))
	tag := exec.CommandContext(ctx, "docker", "tag", local, ecrTag)
	if out, err := tag.CombinedOutput(); err != nil {
		return "", fmt.Errorf("deploy: docker tag: %w: %s", err, strings.TrimSpace(string(out)))
	}
	if b.DoPush {
		host := registryHostFromTag(ecrTag)
		if err := b.Auth.Authorize(ctx, host); err != nil {
			return "", fmt.Errorf("deploy: ecr authorize: %w", err)
		}
		push := exec.CommandContext(ctx, "docker", "push", ecrTag)
		if out, err := push.CombinedOutput(); err != nil {
			return "", fmt.Errorf("deploy: docker push: %w: %s", err, strings.TrimSpace(string(out)))
		}
	}
	return ecrTag, nil
}

func sanitizeECRName(id string) string {
	id = strings.ToLower(strings.TrimSpace(id))
	var b strings.Builder
	for _, r := range id {
		if (r >= 'a' && r <= 'z') || (r >= '0' && r <= '9') || r == '-' || r == '_' || r == '.' {
			b.WriteRune(r)
		} else {
			b.WriteByte('-')
		}
	}
	out := b.String()
	if out == "" {
		return "app"
	}
	return out
}

var _ ImageBuilder = (*ECRBuilder)(nil)
