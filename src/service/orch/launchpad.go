package orch

import (
	"context"
	"errors"
	"fmt"
	"net/http"

	"github.com/ayushdevani01/shipyard/src/repo"
	githubapp "github.com/ayushdevani01/shipyard/src/service/github"
	"github.com/ayushdevani01/shipyard/src/service/launchpad"
	"github.com/ayushdevani01/shipyard/src/service/publish"
)

func (o *Orchestrator) EnableLaunchPad(ctx context.Context, cfg launchpad.Config) error {
	cfg.OnSite = func(ctx context.Context, owner, project, url string) error {
		if store, ok := o.cfg.Store.(interface {
			SetProjectDeployURL(context.Context, string, string, string) error
		}); ok {
			return store.SetProjectDeployURL(ctx, owner, project, url)
		}
		return fmt.Errorf("publication URL persistence is unavailable")
	}
	cfg.Authorize = func(ctx context.Context, owner, aud, project string) error {
		p, err := o.cfg.Store.GetProject(ctx, owner, project)
		if err != nil {
			return err
		}
		return matchAppAud(p, aud)
	}
	cfg.Snapshot = func(ctx context.Context, owner, aud, project string) (map[string]githubapp.DeploymentSourceFile, error) {
		p, err := o.cfg.Store.GetProject(ctx, owner, project)
		if err != nil {
			return nil, err
		}
		if err = matchAppAud(p, aud); err != nil {
			return nil, err
		}
		root, release, err := o.acquireSource(p)
		if err != nil {
			return nil, err
		}
		defer release()
		files, err := readSourceTree(ctx, root)
		if err != nil {
			return nil, err
		}
		out := make(map[string]githubapp.DeploymentSourceFile)
		for name, file := range files {
			if !githubapp.DeploymentFileAllowed(name) {
				continue
			}
			mode := "100644"
			if file.mode&0111 != 0 {
				mode = "100755"
			}
			out[name] = githubapp.DeploymentSourceFile{Data: file.data, Mode: mode}
		}
		return out, nil
	}
	service, err := launchpad.New(ctx, cfg)
	if err == nil {
		o.launchpad = service
	}
	return err
}
func (o *Orchestrator) CloseLaunchPad() {
	if o.launchpad != nil {
		o.launchpad.Close()
	}
}
func (o *Orchestrator) ServeLaunchPadCheckout(w http.ResponseWriter, r *http.Request) {
	if o.launchpad == nil {
		http.Error(w, "LaunchPad integration unavailable", 503)
		return
	}
	o.launchpad.Checkout(w, r)
}
func (o *Orchestrator) LaunchPadProject(ctx context.Context, owner, aud, id string) bool {
	p, err := o.cfg.Store.GetProject(ctx, owner, id)
	return err == nil && matchAppAud(p, aud) == nil && p.Template == "nextjs-postgres" && o.launchpad != nil
}
func (o *Orchestrator) launchpadStatus(ctx context.Context, owner, id string) (WebsiteStatus, error) {
	status, err := o.launchpad.Status(ctx, owner, id)
	if err != nil {
		return WebsiteStatus{}, err
	}
	if status.Reason != "LaunchPad status is temporarily unavailable." {
		url := ""
		if status.ActiveID != "" {
			url = status.URL
		}
		if store, ok := o.cfg.Store.(interface {
			SetProjectDeployURL(context.Context, string, string, string) error
		}); ok {
			if err := store.SetProjectDeployURL(ctx, owner, id, url); err != nil {
				return WebsiteStatus{}, err
			}
		}
	}
	result := WebsiteStatus{Available: status.Available, Supported: status.Supported, Reason: status.Reason, Provider: "launchpad", RepositoryID: status.RepositoryID, Branch: status.Branch, Operation: status.Operation}
	result.Status = publish.Status{URL: status.URL, ActiveID: status.ActiveID, Versions: []publish.Version{}}
	for _, version := range status.Versions {
		result.Versions = append(result.Versions, publish.Version{ID: version.ID, Status: version.Status, CreatedAt: version.CreatedAt, Error: version.Error, Log: version.Log})
	}
	return result, nil
}
func (o *Orchestrator) StartLaunchPad(ctx context.Context, owner, aud, id, operation string, repository int64, retry string) (WebsiteStatus, error) {
	if !o.LaunchPadProject(ctx, owner, aud, id) {
		return WebsiteStatus{}, fmt.Errorf("%w: Next.js publishing is unavailable", ErrInvalidInput)
	}
	if _, err := o.launchpad.Start(ctx, owner, aud, id, operation, repository, retry); err != nil {
		if errors.Is(err, launchpad.ErrConflict) {
			return WebsiteStatus{}, fmt.Errorf("%w: %s", repo.ErrConflict, err)
		}
		if errors.Is(err, launchpad.ErrInvalid) || githubapp.PermanentDeploymentError(err) {
			return WebsiteStatus{}, fmt.Errorf("%w: %s", ErrInvalidInput, err)
		}
		return WebsiteStatus{}, err
	}
	return o.launchpadStatus(ctx, owner, id)
}
