package orch

import (
	"context"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"

	"github.com/ayushdevani01/shipyard/src/repo"
	githubapp "github.com/ayushdevani01/shipyard/src/service/github"
)

func (o *Orchestrator) ImportRepository(ctx context.Context, owner, aud, name string, source githubapp.Repository, files map[string][]byte) (*repo.Project, error) {
	p, err := o.createProject(ctx, owner, aud, CreateProjectInput{Name: name, Template: "nextjs-postgres"}, func(dir, dsn string) error {
		for path, content := range files {
			if err := ctx.Err(); err != nil {
				return err
			}
			if !githubapp.ProjectFileAllowed(path) {
				return fmt.Errorf("%w: unsupported repository path", ErrInvalidInput)
			}
			dest := filepath.Join(dir, filepath.FromSlash(path))
			if err := os.MkdirAll(filepath.Dir(dest), workspaceDirMode); err != nil {
				return err
			}
			if err := os.WriteFile(dest, content, workspaceFileMode); err != nil {
				return err
			}
		}
		return writeProjectEnv(dir, dsn)
	})
	if err != nil {
		return nil, err
	}
	// Import is a source link only. It never authorizes a future write.
	p.GitHubOwner = source.Owner.Login
	p.GitHubRepo = source.Name
	p.GitHubBranch = source.DefaultBranch
	if err = o.cfg.Store.UpdateProject(ctx, owner, p); err != nil {
		return nil, err
	}
	return p, nil
}

func (o *Orchestrator) RepositorySnapshot(ctx context.Context, owner, aud, id string) (map[string][]byte, error) {
	if _, err := o.GetProject(ctx, owner, aud, id); err != nil {
		return nil, err
	}
	if _, busy := o.runs.LoadOrStore(id, "github-snapshot"); busy {
		return nil, fmt.Errorf("%w: wait for the current project operation to finish", repo.ErrConflict)
	}
	defer o.runs.Delete(id)
	root := o.projectWorkspace(id)
	files := make(map[string][]byte)
	total := 0
	err := filepath.WalkDir(root, func(path string, d fs.DirEntry, walkErr error) error {
		if walkErr != nil {
			return walkErr
		}
		if err := ctx.Err(); err != nil {
			return err
		}
		rel, err := filepath.Rel(root, path)
		if err != nil {
			return err
		}
		if rel == "." {
			return nil
		}
		if !githubapp.ProjectFileAllowed(filepath.ToSlash(rel)) || d.Type()&os.ModeSymlink != 0 {
			if d.IsDir() {
				return filepath.SkipDir
			}
			return nil
		}
		if d.IsDir() {
			return nil
		}
		info, err := d.Info()
		if err != nil {
			return err
		}
		if !info.Mode().IsRegular() {
			return nil
		}
		if info.Size() > githubapp.MaxRepositoryFileBytes || len(files) >= githubapp.MaxRepositoryFiles {
			return fmt.Errorf("repository exceeds export file limits")
		}
		f, err := os.Open(path)
		if err != nil {
			return err
		}
		content, readErr := io.ReadAll(io.LimitReader(f, githubapp.MaxRepositoryFileBytes+1))
		_ = f.Close()
		if readErr != nil {
			return readErr
		}
		total += len(content)
		if len(content) > githubapp.MaxRepositoryFileBytes || total > githubapp.MaxRepositoryBytes {
			return fmt.Errorf("repository exceeds 25 MB export limit")
		}
		files[filepath.ToSlash(rel)] = content
		return nil
	})
	return files, err
}
