// Command shipyard-publish-probe exercises the real Fargate publishing pipeline
// with a disposable, in-memory project. It does not access user projects or the
// production publication journal. Run on the control plane with its agent env.
package main

import (
	"context"
	"fmt"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/ayushdevani01/shipyard/src/repo"
	"github.com/ayushdevani01/shipyard/src/service/microvm"
	"github.com/ayushdevani01/shipyard/src/service/orch"
)

func main() {
	if err := run(); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}

func run() error {
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Minute)
	defer cancel()
	compute, err := microvm.NewFargateFromEnv(ctx)
	if err != nil {
		return err
	}
	workspace := os.Getenv("SHIPYARD_WORKSPACE_ROOT")
	if workspace == "" {
		return fmt.Errorf("SHIPYARD_WORKSPACE_ROOT is required")
	}
	root, err := os.MkdirTemp("", "shipyard-publish-probe-")
	if err != nil {
		return err
	}
	defer os.RemoveAll(root)
	o := orch.New(orch.Config{Store: repo.NewMemoryStore(), MicroVM: compute, WorkspaceRoot: workspace, TemplatesDir: os.Getenv("SHIPYARD_TEMPLATES_DIR")})
	if err := o.EnableStaticPublishing(ctx, root, "shipyard.test"); err != nil {
		return err
	}
	defer o.ClosePublishing()
	const owner, aud = "publication-smoke-test", "publication-smoke-test"
	p, err := o.CreateProject(ctx, owner, aud, orch.CreateProjectInput{Name: "Publishing smoke", Slug: "publish-smoke", Template: "react-vite"})
	if err != nil {
		return err
	}
	defer os.RemoveAll(filepath.Join(workspace, p.ID))
	build := func(want string) (orch.WebsiteStatus, error) {
		state, err := o.StartWebsite(ctx, owner, aud, p.ID)
		if err != nil {
			return state, err
		}
		id := state.Versions[0].ID
		fmt.Printf("build %s started\n", id)
		ticker := time.NewTicker(2 * time.Second)
		defer ticker.Stop()
		for {
			state, err = o.WebsiteStatus(ctx, owner, aud, p.ID)
			if err != nil {
				return state, err
			}
			v := state.Versions[0]
			if v.Status == "ready" || v.Status == "failed" {
				fmt.Printf("build %s: %s\n%s\n", id, v.Status, v.Log)
				if v.Status != want {
					return state, fmt.Errorf("expected %s, got %s: %s", want, v.Status, v.Error)
				}
				return state, nil
			}
			select {
			case <-ctx.Done():
				return state, ctx.Err()
			case <-ticker.C:
			}
		}
	}
	check := func(code int, marker string) error {
		w := httptest.NewRecorder()
		o.WebsiteHandler().ServeHTTP(w, httptest.NewRequest("GET", "https://publish-smoke.shipyard.test/", nil))
		if w.Code != code || (marker != "" && !strings.Contains(w.Body.String(), marker)) {
			return fmt.Errorf("static response mismatch: code=%d", w.Code)
		}
		return nil
	}
	first, err := build("ready")
	if err != nil {
		return err
	}
	if err := check(200, "React starter"); err != nil {
		return err
	}
	index := filepath.Join(workspace, p.ID, "index.html")
	data, err := os.ReadFile(index)
	if err != nil {
		return err
	}
	if err := os.WriteFile(index, []byte(strings.ReplaceAll(string(data), "React starter", "Updated publication")), 0664); err != nil {
		return err
	}
	second, err := build("ready")
	if err != nil {
		return err
	}
	if second.ActiveID == first.ActiveID {
		return fmt.Errorf("update did not produce a new version")
	}
	if err := check(200, "Updated publication"); err != nil {
		return err
	}
	if err := os.WriteFile(filepath.Join(workspace, p.ID, "src", "main.jsx"), []byte("intentionally invalid javascript !!!"), 0664); err != nil {
		return err
	}
	failed, err := build("failed")
	if err != nil {
		return err
	}
	if failed.ActiveID != second.ActiveID {
		return fmt.Errorf("failed build changed the live version")
	}
	if err := check(200, "Updated publication"); err != nil {
		return err
	}
	if _, err := o.ActivateWebsite(ctx, owner, aud, p.ID, first.ActiveID); err != nil {
		return err
	}
	if err := check(200, "React starter"); err != nil {
		return err
	}
	if _, err := o.UnpublishWebsite(ctx, owner, aud, p.ID); err != nil {
		return err
	}
	if err := check(404, ""); err != nil {
		return err
	}
	if _, err := o.ActivateWebsite(ctx, owner, aud, p.ID, second.ActiveID); err != nil {
		return err
	}
	if err := check(200, "Updated publication"); err != nil {
		return err
	}
	if _, err := o.TerminateProject(ctx, owner, aud, p.ID); err != nil {
		return err
	}
	if err := check(200, "Updated publication"); err != nil {
		return err
	}
	fmt.Println("PASS: isolated Vite builds, update, failed-build preservation, rollback, unpublish, republish, and workspace-independent serving")
	return nil
}
