package orch

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"strings"
	"time"

	shipyardv1 "github.com/ayushdevani01/shipyard/gen/shipyard/v1"
	"github.com/ayushdevani01/shipyard/src/repo"
	"github.com/ayushdevani01/shipyard/src/service/launchpad"
	"github.com/ayushdevani01/shipyard/src/service/microvm"
	"github.com/ayushdevani01/shipyard/src/service/publish"
)

type WebsiteStatus struct {
	publish.Status
	Available    bool           `json:"available"`
	Supported    bool           `json:"supported"`
	Reason       string         `json:"reason,omitempty"`
	Provider     string         `json:"provider,omitempty"`
	RepositoryID int64          `json:"repositoryId,omitempty"`
	Branch       string         `json:"branch,omitempty"`
	Operation    *launchpad.Job `json:"operation,omitempty"`
	CanRollback  bool           `json:"canRollback"`
	CanUnpublish bool           `json:"canUnpublish"`
}

func (o *Orchestrator) EnableStaticPublishing(ctx context.Context, root, domain string) error {
	service, err := publish.New(ctx, publish.Config{
		Root: root, WorkspaceRoot: o.cfg.WorkspaceRoot, Domain: domain,
		Build: o.buildWebsite, Cleanup: o.cleanupWebsiteBuild,
	})
	if err != nil {
		return err
	}
	o.publisher = service
	return nil
}

func (o *Orchestrator) ClosePublishing() {
	if o.publisher != nil {
		o.publisher.Close()
	}
}
func (o *Orchestrator) WebsiteHandler() http.Handler { return o.publisher }
func (o *Orchestrator) PublishingEnabled() bool      { return o.publisher != nil }

func (o *Orchestrator) websiteURL(p *repo.Project) {
	if o.publisher == nil || !o.publisher.HasProject(p.ID) {
		return
	}
	state := o.publisher.Status(p.ID, p.Slug)
	p.DeployURL = ""
	if state.ActiveID != "" {
		p.DeployURL = state.URL
	}
}

func (o *Orchestrator) WebsiteStatus(ctx context.Context, owner, aud, id string) (WebsiteStatus, error) {
	p, err := o.GetProject(ctx, owner, aud, id)
	if err != nil {
		return WebsiteStatus{}, err
	}
	if p.Template == "nextjs-postgres" && o.launchpad != nil {
		return o.launchpadStatus(ctx, owner, id)
	}
	result := WebsiteStatus{Available: o.publisher != nil, Supported: strings.HasPrefix(p.Template, "react-")}
	result.Provider = "static"
	result.CanRollback = true
	result.CanUnpublish = true
	result.Versions = []publish.Version{}
	if o.publisher != nil {
		result.Status = o.publisher.Status(p.ID, p.Slug)
	}
	if !result.Supported {
		result.Reason = "Website publishing currently supports React + Vite projects. Server-backed deployments are coming later."
	}
	if !result.Available {
		result.Reason = "Static website publishing is not enabled on this server."
	}
	return result, nil
}

func (o *Orchestrator) StartWebsite(ctx context.Context, owner, aud, id string) (WebsiteStatus, error) {
	status, err := o.WebsiteStatus(ctx, owner, aud, id)
	if err != nil {
		return status, err
	}
	if !status.Available || !status.Supported {
		return status, fmt.Errorf("%w: %s", ErrInvalidInput, status.Reason)
	}
	p, err := o.GetProject(ctx, owner, aud, id)
	if err != nil {
		return status, err
	}
	root, release, err := o.acquireSource(p)
	if err != nil {
		return status, err
	}
	source, err := readSourceTree(ctx, root)
	release()
	if err != nil {
		return status, err
	}
	var manifest struct {
		DevDependencies, Dependencies map[string]string
		Scripts                       map[string]string
	}
	if json.Unmarshal(source["package.json"].data, &manifest) != nil || manifest.Scripts["build"] == "" || (manifest.DevDependencies["vite"] == "" && manifest.Dependencies["vite"] == "") {
		return status, fmt.Errorf("%w: a Vite package.json with a build script is required", ErrInvalidInput)
	}
	files := make(map[string]publish.SourceFile, len(source))
	for name, file := range source {
		files[name] = publish.SourceFile{Data: file.data, Mode: file.mode}
	}
	_, err = o.publisher.Start(p.ID, p.Slug, files)
	if err != nil {
		return status, websiteError(err)
	}
	return o.WebsiteStatus(ctx, owner, aud, id)
}

func (o *Orchestrator) ActivateWebsite(ctx context.Context, owner, aud, id, version string) (WebsiteStatus, error) {
	if _, err := o.GetProject(ctx, owner, aud, id); err != nil {
		return WebsiteStatus{}, err
	}
	if o.LaunchPadProject(ctx, owner, aud, id) {
		return WebsiteStatus{}, fmt.Errorf("%w: LaunchPad rollback is not enabled for the pilot", ErrInvalidInput)
	}
	if o.publisher == nil {
		return WebsiteStatus{}, ErrNotRunning
	}
	if _, err := o.publisher.Activate(id, version); err != nil {
		return WebsiteStatus{}, websiteError(err)
	}
	return o.WebsiteStatus(ctx, owner, aud, id)
}

func (o *Orchestrator) UnpublishWebsite(ctx context.Context, owner, aud, id string) (WebsiteStatus, error) {
	if _, err := o.GetProject(ctx, owner, aud, id); err != nil {
		return WebsiteStatus{}, err
	}
	if o.LaunchPadProject(ctx, owner, aud, id) {
		return WebsiteStatus{}, fmt.Errorf("%w: LaunchPad unpublish is not enabled for the pilot", ErrInvalidInput)
	}
	if o.publisher == nil {
		return WebsiteStatus{}, ErrNotRunning
	}
	if err := o.publisher.Unpublish(id); err != nil {
		return WebsiteStatus{}, websiteError(err)
	}
	return o.WebsiteStatus(ctx, owner, aud, id)
}

func websiteError(err error) error {
	switch {
	case errors.Is(err, publish.ErrConflict):
		return fmt.Errorf("%w: %s", repo.ErrConflict, err)
	case errors.Is(err, publish.ErrInvalid):
		return fmt.Errorf("%w: %s", ErrInvalidInput, err)
	case errors.Is(err, publish.ErrNotFound):
		return repo.ErrNotFound
	default:
		return err
	}
}

func (o *Orchestrator) cleanupWebsiteBuild(ctx context.Context, handle string) error {
	id, accessPoint, valid := strings.Cut(handle, "|")
	if !valid || id == "" || accessPoint == "" {
		return fmt.Errorf("invalid build compute handle")
	}
	runner, ok := o.cfg.MicroVM.(microvm.BuildRunner)
	if !ok {
		return fmt.Errorf("isolated static builds require the Fargate backend")
	}
	return runner.StopBuild(ctx, id, accessPoint)
}

func (o *Orchestrator) buildWebsite(ctx context.Context, id, dir string, log func(string) error, setCompute func(string) error) (result error) {
	runner, ok := o.cfg.MicroVM.(microvm.BuildRunner)
	if !ok {
		return fmt.Errorf("isolated static builds require the Fargate backend")
	}
	vm, err := runner.RunBuild(ctx, id)
	if err != nil {
		return err
	}
	handle := vm.ID + "|" + vm.AccessPointID
	defer func() {
		cleanup, cancel := context.WithTimeout(context.WithoutCancel(ctx), 90*time.Second)
		defer cancel()
		stopErr := o.cleanupWebsiteBuild(cleanup, handle)
		if stopErr == nil {
			stopErr = setCompute("")
		}
		result = errors.Join(result, stopErr)
	}()
	if err := setCompute(handle); err != nil {
		return err
	}
	if err := log("Build task is ready. Installing dependencies and building the website.\n"); err != nil {
		return err
	}
	conn, err := o.cfg.DialDaemon(ctx, vm.Endpoint, "")
	if err != nil {
		return err
	}
	defer conn.Close()
	files, ok := conn.(interface {
		WorkspaceFiles(context.Context, *shipyardv1.WorkspaceFilesRequest) (*shipyardv1.WorkspaceFilesReply, error)
	})
	if !ok {
		return fmt.Errorf("build daemon does not support static builds")
	}
	action, previous := "publish-build", ""
	ticker := time.NewTicker(time.Second)
	defer ticker.Stop()
	for {
		reply, err := files.WorkspaceFiles(ctx, &shipyardv1.WorkspaceFilesRequest{ProjectId: id, WorkDir: dir, Action: action})
		if err != nil {
			return err
		}
		var status struct{ Status, Log, Error string }
		if err := json.Unmarshal([]byte(reply.Content), &status); err != nil {
			return err
		}
		if status.Log != previous {
			delta := status.Log
			if strings.HasPrefix(status.Log, previous) {
				delta = strings.TrimPrefix(status.Log, previous)
			}
			if err := log(delta); err != nil {
				return err
			}
			previous = status.Log
		}
		switch status.Status {
		case "done":
			return nil
		case "failed":
			return fmt.Errorf("static build failed: %s", status.Error)
		case "building":
		default:
			return fmt.Errorf("unexpected build task status")
		}
		action = "publish-status"
		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-ticker.C:
		}
	}
}
