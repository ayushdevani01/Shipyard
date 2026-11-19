package orch

import (
	"context"
	"fmt"
)

func (o *Orchestrator) DeployProject(ctx context.Context, ownerSub, appAud, projectID string) (string, error) {
	if o.PublishingEnabled() {
		state, err := o.StartWebsite(ctx, ownerSub, appAud, projectID)
		return state.URL, err
	}
	if o.cfg.Deployer == nil {
		return "", fmt.Errorf("orch: deployer not configured")
	}
	p, err := o.GetProject(ctx, ownerSub, appAud, projectID)
	if err != nil {
		return "", err
	}
	workDir := o.projectWorkspace(p.ID)
	url, err := o.cfg.Deployer.Deploy(ctx, p.ID, workDir)
	if err != nil {
		return "", err
	}
	p.DeployURL = url
	if err := o.cfg.Store.UpdateProject(ctx, ownerSub, p); err != nil {
		return "", err
	}
	return url, nil
}

// DeployStatus is the deploy/preview URL state for a project.
type DeployStatus struct {
	Status     string `json:"status"` // "deployed" or "none"
	DeployURL  string `json:"deployUrl"`
	URL        string `json:"url"` // alias of DeployURL for clients
	PreviewURL string `json:"previewUrl,omitempty"`
}

// GetDeployStatus returns deploy/preview URLs for an owned project.
func (o *Orchestrator) GetDeployStatus(ctx context.Context, ownerSub, appAud, projectID string) (*DeployStatus, error) {
	p, err := o.GetProject(ctx, ownerSub, appAud, projectID)
	if err != nil {
		return nil, err
	}
	status := "none"
	if p.DeployURL != "" {
		status = "deployed"
	}
	return &DeployStatus{
		Status:     status,
		DeployURL:  p.DeployURL,
		URL:        p.DeployURL,
		PreviewURL: p.PreviewURL,
	}, nil
}

// UndeployProject stops the published deploy and clears DeployURL.
func (o *Orchestrator) UndeployProject(ctx context.Context, ownerSub, appAud, projectID string) error {
	if o.PublishingEnabled() {
		_, err := o.UnpublishWebsite(ctx, ownerSub, appAud, projectID)
		return err
	}
	if o.cfg.Deployer == nil {
		return fmt.Errorf("orch: deployer not configured")
	}
	p, err := o.GetProject(ctx, ownerSub, appAud, projectID)
	if err != nil {
		return err
	}
	if err := o.cfg.Deployer.Undeploy(ctx, p.ID); err != nil {
		return err
	}
	p.DeployURL = ""
	return o.cfg.Store.UpdateProject(ctx, ownerSub, p)
}
