package orch

import (
	"archive/zip"
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path"
	"path/filepath"
	"sort"
	"strings"
	"time"

	"github.com/ayushdevani01/shipyard/src/repo"
	githubapp "github.com/ayushdevani01/shipyard/src/service/github"
	"github.com/google/uuid"
)

const checkpointLimit = 5

type Checkpoint struct {
	ID        string    `json:"id"`
	CreatedAt time.Time `json:"createdAt"`
}

type sourceFile struct {
	data []byte
	mode fs.FileMode
}

func archiveSourceAllowed(name string) bool {
	lower := strings.ToLower(name)
	// Shipyard's built-in skill is source configuration, unlike agent state.
	if lower == ".opencode" || lower == ".opencode/skills" ||
		lower == ".opencode/skills/shipyard-ui" || lower == ".opencode/skills/shipyard-ui/skill.md" {
		return true
	}
	if !githubapp.ProjectFileAllowed(name) {
		return false
	}
	for _, part := range strings.Split(lower, "/") {
		switch part {
		case "build", "out", ".vite", ".turbo", ".cache", ".venv", "__pycache__", "secrets", ".envrc":
			return false
		}
		compact := strings.NewReplacer("_", "", "-", "", ".", "").Replace(part)
		if strings.Contains(compact, "privatekey") || strings.Contains(compact, "serviceaccount") ||
			strings.Contains(compact, "credentials") || strings.HasPrefix(compact, "shipyardedit") {
			return false
		}
		for _, ext := range []string{".log", ".p8", ".ppk", ".jks", ".keystore"} {
			if strings.HasSuffix(part, ext) {
				return false
			}
		}
	}
	return true
}

func readSourceTree(ctx context.Context, root *os.Root) (map[string]sourceFile, error) {
	files := make(map[string]sourceFile)
	total := 0
	err := fs.WalkDir(root.FS(), ".", func(name string, entry fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if err := ctx.Err(); err != nil {
			return err
		}
		if name == "." {
			return nil
		}
		if !archiveSourceAllowed(name) || entry.Type()&os.ModeSymlink != 0 {
			if entry.IsDir() {
				return fs.SkipDir
			}
			return nil
		}
		if entry.IsDir() || !entry.Type().IsRegular() {
			return nil
		}
		expected, err := entry.Info()
		if err != nil {
			return err
		}
		if expected.Size() > githubapp.MaxRepositoryFileBytes || len(files) >= githubapp.MaxRepositoryFiles {
			return fmt.Errorf("%w: workspace exceeds snapshot file limits", ErrInvalidInput)
		}
		parent, leaf, err := sourceParent(root, name, false)
		if err != nil {
			return err
		}
		file, err := parent.Open(leaf)
		parent.Close()
		if err != nil {
			return err
		}
		actual, err := file.Stat()
		if err != nil || !actual.Mode().IsRegular() || !os.SameFile(expected, actual) {
			file.Close()
			return fmt.Errorf("%w: workspace files changed during capture", repo.ErrConflict)
		}
		data, err := io.ReadAll(io.LimitReader(file, githubapp.MaxRepositoryFileBytes+1))
		file.Close()
		if err != nil {
			return err
		}
		total += len(data)
		if len(data) > githubapp.MaxRepositoryFileBytes || total > githubapp.MaxRepositoryBytes {
			return fmt.Errorf("%w: workspace exceeds snapshot size limits", ErrInvalidInput)
		}
		files[name] = sourceFile{data, expected.Mode().Perm()}
		return nil
	})
	return files, err
}

func zipSource(files map[string]sourceFile) ([]byte, error) {
	var buf bytes.Buffer
	writer := zip.NewWriter(&buf)
	names := make([]string, 0, len(files))
	for name := range files {
		names = append(names, name)
	}
	sort.Strings(names)
	for _, name := range names {
		file := files[name]
		header := &zip.FileHeader{Name: name, Method: zip.Deflate}
		header.SetMode(file.mode)
		entry, err := writer.CreateHeader(header)
		if err != nil {
			return nil, err
		}
		if _, err := entry.Write(file.data); err != nil {
			return nil, err
		}
	}
	if err := writer.Close(); err != nil {
		return nil, err
	}
	return buf.Bytes(), nil
}

func unzipCheckpoint(data []byte) (map[string]sourceFile, error) {
	reader, err := zip.NewReader(bytes.NewReader(data), int64(len(data)))
	if err != nil {
		return nil, err
	}
	files := make(map[string]sourceFile)
	total := 0
	for _, entry := range reader.File {
		if !archiveSourceAllowed(entry.Name) || !entry.Mode().IsRegular() || len(files) >= githubapp.MaxRepositoryFiles {
			return nil, fmt.Errorf("invalid checkpoint file")
		}
		if _, exists := files[entry.Name]; exists {
			return nil, fmt.Errorf("duplicate checkpoint file")
		}
		file, err := entry.Open()
		if err != nil {
			return nil, err
		}
		body, err := io.ReadAll(io.LimitReader(file, githubapp.MaxRepositoryFileBytes+1))
		file.Close()
		if err != nil {
			return nil, err
		}
		total += len(body)
		if len(body) > githubapp.MaxRepositoryFileBytes || total > githubapp.MaxRepositoryBytes {
			return nil, fmt.Errorf("checkpoint exceeds file limits")
		}
		files[entry.Name] = sourceFile{body, entry.Mode().Perm()}
	}
	return files, nil
}

func (o *Orchestrator) openSourceRoot(p *repo.Project) (*os.Root, error) {
	if isRemoteMicroVMEndpoint(p.DaemonAddr) {
		return nil, fmt.Errorf("%w: this backend does not share its workspace with Shipyard", ErrInvalidInput)
	}
	base, err := os.OpenRoot(o.cfg.WorkspaceRoot)
	if err != nil {
		return nil, err
	}
	defer base.Close()
	info, err := base.Lstat(p.ID)
	if err != nil {
		return nil, err
	}
	if !info.IsDir() || info.Mode()&os.ModeSymlink != 0 {
		return nil, fmt.Errorf("%w: invalid project workspace", ErrInvalidInput)
	}
	root, err := base.OpenRoot(p.ID)
	if err != nil {
		return nil, err
	}
	opened, err := root.Stat(".")
	if err != nil || !os.SameFile(info, opened) {
		root.Close()
		return nil, fmt.Errorf("%w: project workspace changed", repo.ErrConflict)
	}
	return root, nil
}

func (o *Orchestrator) acquireSource(p *repo.Project) (*os.Root, func(), error) {
	if _, busy := o.runs.LoadOrStore(p.ID, "workspace-recovery"); busy {
		return nil, nil, fmt.Errorf("%w: wait for the project operation to finish", repo.ErrConflict)
	}
	root, err := o.openSourceRoot(p)
	if err != nil {
		o.runs.Delete(p.ID)
		return nil, nil, err
	}
	return root, func() { root.Close(); o.runs.Delete(p.ID) }, nil
}

func (o *Orchestrator) WorkspaceZIP(ctx context.Context, owner, aud, project string) (string, []byte, error) {
	p, err := o.GetProject(ctx, owner, aud, project)
	if err != nil {
		return "", nil, err
	}
	root, release, err := o.acquireSource(p)
	if err != nil {
		return "", nil, err
	}
	defer release()
	files, err := readSourceTree(ctx, root)
	if err != nil {
		return "", nil, err
	}
	data, err := zipSource(files)
	return p.Slug, data, err
}

func (o *Orchestrator) checkpointDir(id string) string {
	return filepath.Join(o.cfg.WorkspaceRoot, ".shipyard-checkpoints", id)
}

func (o *Orchestrator) listCheckpoints(id string) ([]Checkpoint, error) {
	entries, err := os.ReadDir(o.checkpointDir(id))
	items := []Checkpoint{}
	if errors.Is(err, os.ErrNotExist) {
		return items, nil
	}
	if err != nil {
		return nil, err
	}
	for _, entry := range entries {
		name, ok := strings.CutSuffix(entry.Name(), ".zip")
		if _, parseErr := uuid.Parse(name); !ok || parseErr != nil || !entry.Type().IsRegular() {
			continue
		}
		info, err := entry.Info()
		if err == nil {
			items = append(items, Checkpoint{ID: name, CreatedAt: info.ModTime().UTC()})
		}
	}
	sort.Slice(items, func(i, j int) bool { return items[i].CreatedAt.After(items[j].CreatedAt) })
	return items, nil
}

func (o *Orchestrator) Checkpoints(ctx context.Context, owner, aud, project string) ([]Checkpoint, error) {
	if _, err := o.GetProject(ctx, owner, aud, project); err != nil {
		return nil, err
	}
	return o.listCheckpoints(project)
}

func (o *Orchestrator) saveCheckpoint(id string, files map[string]sourceFile) (Checkpoint, error) {
	dir := o.checkpointDir(id)
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return Checkpoint{}, err
	}
	data, err := zipSource(files)
	if err != nil {
		return Checkpoint{}, err
	}
	file, err := os.CreateTemp(dir, "pending-*.tmp")
	if err != nil {
		return Checkpoint{}, err
	}
	defer os.Remove(file.Name())
	_, writeErr := file.Write(data)
	if err := errors.Join(writeErr, file.Close()); err != nil {
		return Checkpoint{}, err
	}
	point := Checkpoint{ID: uuid.NewString(), CreatedAt: time.Now().UTC()}
	if err := os.Rename(file.Name(), filepath.Join(dir, point.ID+".zip")); err != nil {
		return Checkpoint{}, err
	}
	items, err := o.listCheckpoints(id)
	if err != nil {
		return Checkpoint{}, err
	}
	for i := checkpointLimit; i < len(items); i++ {
		if err := os.Remove(filepath.Join(dir, items[i].ID+".zip")); err != nil {
			return Checkpoint{}, err
		}
	}
	return point, nil
}

func (o *Orchestrator) CaptureCheckpoint(ctx context.Context, owner, aud, project string) (Checkpoint, error) {
	p, err := o.GetProject(ctx, owner, aud, project)
	if err != nil {
		return Checkpoint{}, err
	}
	root, release, err := o.acquireSource(p)
	if err != nil {
		return Checkpoint{}, err
	}
	defer release()
	files, err := readSourceTree(ctx, root)
	if err != nil {
		return Checkpoint{}, err
	}
	return o.saveCheckpoint(project, files)
}

func (o *Orchestrator) checkpointBeforePrompt(ctx context.Context, p *repo.Project) error {
	if isRemoteMicroVMEndpoint(p.DaemonAddr) {
		return nil
	}
	root, err := o.openSourceRoot(p)
	if errors.Is(err, os.ErrNotExist) {
		// Some injected daemons manage their own source without a local checkout.
		return nil
	}
	if err != nil {
		return err
	}
	defer root.Close()
	files, err := readSourceTree(ctx, root)
	if err != nil {
		return err
	}
	_, err = o.saveCheckpoint(p.ID, files)
	return err
}

func (o *Orchestrator) RestoreCheckpoint(ctx context.Context, owner, aud, project, checkpoint string) (Checkpoint, error) {
	p, err := o.GetProject(ctx, owner, aud, project)
	if err != nil {
		return Checkpoint{}, err
	}
	id, err := uuid.Parse(checkpoint)
	if err != nil || id.String() != checkpoint {
		return Checkpoint{}, repo.ErrNotFound
	}
	root, release, err := o.acquireSource(p)
	if err != nil {
		return Checkpoint{}, err
	}
	defer release()
	data, err := os.ReadFile(filepath.Join(o.checkpointDir(p.ID), checkpoint+".zip"))
	if errors.Is(err, os.ErrNotExist) {
		return Checkpoint{}, repo.ErrNotFound
	}
	if err != nil {
		return Checkpoint{}, err
	}
	target, err := unzipCheckpoint(data)
	if err != nil {
		return Checkpoint{}, err
	}
	before, err := readSourceTree(ctx, root)
	if err != nil {
		return Checkpoint{}, err
	}
	undo, err := o.saveCheckpoint(p.ID, before)
	if err != nil {
		return Checkpoint{}, err
	}
	if err := restoreSource(root, before, target); err != nil {
		current, rollback := readSourceTree(context.WithoutCancel(ctx), root)
		if rollback == nil {
			rollback = restoreSource(root, current, before)
		}
		return Checkpoint{}, errors.Join(fmt.Errorf("workspace restore failed: %w", err), rollback)
	}
	return undo, nil
}

func restoreSource(root *os.Root, previous, desired map[string]sourceFile) error {
	// Remove only files from the prior safe source snapshot. Ignored paths and
	// untracked folders are kept, even when they prevent restoring a file.
	for name := range previous {
		if _, keep := desired[name]; keep {
			continue
		}
		if err := removeSource(root, name); err != nil {
			return err
		}
	}
	for name := range previous {
		if _, keep := desired[name]; keep {
			continue
		}
		for dir := path.Dir(name); dir != "."; dir = path.Dir(dir) {
			parent, leaf, err := sourceParent(root, dir, false)
			if err != nil {
				break
			}
			info, err := parent.Lstat(leaf)
			if err == nil && info.IsDir() {
				err = parent.Remove(leaf)
			}
			parent.Close()
			if err != nil {
				break // keep folders with files outside the source snapshot
			}
		}
	}
	for name, file := range desired {
		if err := replaceSource(root, name, file); err != nil {
			return err
		}
	}
	return nil
}

func sourceParent(root *os.Root, name string, create bool) (*os.Root, string, error) {
	parent, err := root.OpenRoot(".")
	if err != nil {
		return nil, "", err
	}
	parts := strings.Split(name, "/")
	for _, segment := range parts[:len(parts)-1] {
		info, err := parent.Lstat(segment)
		if create && errors.Is(err, os.ErrNotExist) {
			if err = parent.Mkdir(segment, workspaceDirMode); err == nil {
				info, err = parent.Lstat(segment)
			}
		}
		if err != nil || !info.IsDir() || info.Mode()&os.ModeSymlink != 0 {
			parent.Close()
			if err == nil {
				err = fmt.Errorf("source directory changed: %s", segment)
			}
			return nil, "", err
		}
		next, err := parent.OpenRoot(segment)
		parent.Close()
		if err != nil {
			return nil, "", err
		}
		opened, err := next.Stat(".")
		if err != nil || !os.SameFile(info, opened) {
			next.Close()
			return nil, "", fmt.Errorf("source directory changed: %s", segment)
		}
		parent = next
	}
	return parent, parts[len(parts)-1], nil
}

func removeSource(root *os.Root, name string) error {
	parent, leaf, err := sourceParent(root, name, false)
	if errors.Is(err, os.ErrNotExist) {
		return nil
	}
	if err != nil {
		return err
	}
	defer parent.Close()
	if info, err := parent.Lstat(leaf); err == nil && info.Mode().IsRegular() {
		return parent.Remove(leaf)
	}
	return nil
}

func replaceSource(root *os.Root, name string, file sourceFile) error {
	parent, leaf, err := sourceParent(root, name, true)
	if err != nil {
		return err
	}
	defer parent.Close()
	if info, err := parent.Lstat(leaf); err == nil && info.IsDir() {
		if err := parent.Remove(leaf); err != nil {
			return err // preserve any remaining data or excluded files
		}
	}
	temp := ".shipyard-edit-" + uuid.NewString()
	destination, err := parent.OpenFile(temp, os.O_WRONLY|os.O_CREATE|os.O_EXCL, file.mode)
	if err != nil {
		return err
	}
	defer parent.Remove(temp)
	_, writeErr := destination.Write(file.data)
	if err := errors.Join(writeErr, destination.Close()); err != nil {
		return err
	}
	return parent.Rename(temp, leaf)
}
