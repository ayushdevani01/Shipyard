package publish

import (
	"context"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"log/slog"
	"os"
	"path/filepath"
	"time"

	githubapp "github.com/ayushdevani01/shipyard/src/service/github"
)

type SourceFile struct {
	Data []byte
	Mode fs.FileMode
}

func (s *Service) build(project, id string, files map[string]SourceFile) {
	ctx, cancel := context.WithTimeout(s.ctx, 15*time.Minute)
	defer cancel()
	work := filepath.Join(s.cfg.WorkspaceRoot, id)
	appendLog := func(text string) error {
		return s.update(project, id, func(_ *journal, version *Version) {
			version.Status = "building"
			version.Log += text
			const maxLog = 256 << 10
			if len(version.Log) > maxLog {
				version.Log = "[Earlier output truncated]\n" + version.Log[len(version.Log)-maxLog:]
			}
		})
	}
	setCompute := func(compute string) error {
		return s.update(project, id, func(state *journal, _ *Version) {
			if compute == "" {
				delete(state.Compute, id)
			} else {
				state.Compute[id] = compute
			}
		})
	}
	result := func() error {
		if err := os.Mkdir(work, 0775); err != nil {
			return fmt.Errorf("prepare build workspace: %w", err)
		}
		for name, source := range files {
			if !githubapp.ProjectFileAllowed(name) {
				continue
			}
			if err := ctx.Err(); err != nil {
				return err
			}
			target := filepath.Join(work, filepath.FromSlash(name))
			if err := os.MkdirAll(filepath.Dir(target), 0775); err != nil {
				return err
			}
			if err := os.WriteFile(target, source.Data, source.Mode.Perm()&0775); err != nil {
				return err
			}
		}
		if err := appendLog("Starting a fresh build task.\n"); err != nil {
			return err
		}
		if err := s.cfg.Build(ctx, id, work, appendLog, setCompute); err != nil {
			return err
		}
		if err := appendLog("Validating and saving the static output.\n"); err != nil {
			return err
		}
		return s.captureArtifact(ctx, project, id, work)
	}()
	s.mu.Lock()
	compute := s.states[project].Compute[id]
	s.mu.Unlock()
	if compute == "" {
		_ = os.RemoveAll(work)
	}
	if err := s.update(project, id, func(state *journal, version *Version) {
		now := time.Now().UTC()
		version.FinishedAt = &now
		if result != nil {
			version.Status, version.Error = "failed", result.Error()
			version.Log += "\nBuild failed: " + result.Error() + "\n"
			return
		}
		version.Status = "ready"
		version.Log += "Published successfully over HTTPS.\n"
		state.ActiveID = id
	}); err != nil {
		slog.Error("persist publication result", "project", project, "version", id, "error", err)
	}
}

func (s *Service) artifactPath(project, id string) string {
	return filepath.Join(s.cfg.Root, project, "versions", id)
}

func (s *Service) captureArtifact(ctx context.Context, project, id, work string) error {
	workspace, err := os.OpenRoot(work)
	if err != nil {
		return err
	}
	defer workspace.Close()
	expected, err := workspace.Lstat("dist")
	if err != nil || !expected.IsDir() || expected.Mode()&os.ModeSymlink != 0 {
		return fmt.Errorf("build must produce a regular dist directory with index.html")
	}
	root, err := workspace.OpenRoot("dist")
	if err != nil {
		return err
	}
	defer root.Close()
	actual, err := root.Stat(".")
	if err != nil || !os.SameFile(expected, actual) {
		return fmt.Errorf("build output directory changed")
	}
	parent := filepath.Dir(s.artifactPath(project, id))
	if err := os.MkdirAll(parent, 0700); err != nil {
		return err
	}
	stage, err := os.MkdirTemp(parent, ".artifact-")
	if err != nil {
		return err
	}
	defer os.RemoveAll(stage)
	var total int64
	count := 0
	err = fs.WalkDir(root.FS(), ".", func(name string, entry fs.DirEntry, walkErr error) error {
		if walkErr != nil {
			return walkErr
		}
		if err := ctx.Err(); err != nil {
			return err
		}
		if name == "." {
			return nil
		}
		if entry.Type()&os.ModeSymlink != 0 || !githubapp.ProjectFileAllowed(name) {
			return fmt.Errorf("build output contains an unsupported or private path: %s", name)
		}
		if entry.IsDir() {
			return nil
		}
		info, err := entry.Info()
		if err != nil || !info.Mode().IsRegular() {
			return fmt.Errorf("build output must contain regular files")
		}
		count++
		total += info.Size()
		if info.Size() > 50<<20 || total > 250<<20 || count > 10000 {
			return fmt.Errorf("static output exceeds 250 MiB total, 50 MiB per file, or 10,000 files")
		}
		input, err := root.Open(name)
		if err != nil {
			return err
		}
		defer input.Close()
		opened, err := input.Stat()
		if err != nil || !os.SameFile(info, opened) {
			return fmt.Errorf("build output changed during capture")
		}
		target := filepath.Join(stage, filepath.FromSlash(name))
		if err := os.MkdirAll(filepath.Dir(target), 0700); err != nil {
			return err
		}
		output, err := os.OpenFile(target, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0600)
		if err != nil {
			return err
		}
		written, copyErr := io.Copy(output, io.LimitReader(input, info.Size()+1))
		closeErr := output.Close()
		if written != info.Size() {
			return fmt.Errorf("build output changed size during capture")
		}
		return errors.Join(copyErr, closeErr)
	})
	if err != nil {
		return err
	}
	index, err := os.Stat(filepath.Join(stage, "index.html"))
	if err != nil || !index.Mode().IsRegular() || index.Size() == 0 {
		return fmt.Errorf("build did not produce a nonempty dist/index.html")
	}
	return os.Rename(stage, s.artifactPath(project, id))
}
