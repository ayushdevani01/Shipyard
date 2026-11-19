package daemonrpc

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"io"
	"io/fs"
	"os"
	"path"
	"path/filepath"
	"strings"
	"unicode/utf8"

	shipyardv1 "github.com/ayushdevani01/shipyard/gen/shipyard/v1"
	"github.com/google/uuid"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
)

const maxWorkspaceFileBytes = 1 << 20
const maxWorkspaceEntries = 3000

func workspacePathAllowed(name string) bool {
	if name == "" || name == "." || strings.ContainsAny(name, "\\:\x00") || strings.HasPrefix(name, "/") || path.Clean(name) != name {
		return false
	}
	for _, segment := range strings.Split(name, "/") {
		lower := strings.ToLower(segment)
		compact := strings.NewReplacer("-", "", "_", "", ".", "").Replace(lower)
		if lower == ".." || lower == "." || strings.HasPrefix(lower, ".env") || strings.HasPrefix(lower, ".shipyard-edit-") {
			return false
		}
		if strings.Contains(compact, "credentials") || strings.Contains(compact, "serviceaccount") || strings.Contains(compact, "privatekey") {
			return false
		}
		switch lower {
		case "node_modules", ".git", ".next", ".opencode", ".shipyard", ".ssh", ".aws", ".kube", ".npmrc", ".netrc", ".yarnrc", ".yarnrc.yml", ".pnp.cjs", "secrets", "secrets.env", "credentials", "credentials.json", "auth.json", "token.json", "tokens.json", ".ds_store":
			return false
		}
		if strings.HasPrefix(compact, "idrsa") || strings.HasPrefix(compact, "ided25519") || strings.HasPrefix(compact, "iddsa") || strings.HasPrefix(compact, "idecdsa") {
			return false
		}
		if strings.HasSuffix(lower, ".pem") || strings.HasSuffix(lower, ".key") || strings.HasSuffix(lower, ".p8") || strings.HasSuffix(lower, ".ppk") || strings.HasSuffix(lower, ".p12") || strings.HasSuffix(lower, ".pfx") || strings.HasSuffix(lower, ".jks") || strings.HasSuffix(lower, ".keystore") {
			return false
		}
	}
	return true
}

// Pin each regular directory before opening a file, rather than resolving a
// mutable multi-component path again during save or symlink checks.
func openWorkspaceParent(root *os.Root, name string) (*os.Root, string, error) {
	if !workspacePathAllowed(name) {
		return nil, "", status.Error(codes.PermissionDenied, "file is outside the editable project source")
	}
	parent, err := root.OpenRoot(".")
	if err != nil {
		return nil, "", status.Error(codes.PermissionDenied, "workspace unavailable")
	}
	segments := strings.Split(name, "/")
	for _, segment := range segments[:len(segments)-1] {
		info, err := parent.Lstat(segment)
		if err != nil || !info.IsDir() || info.Mode()&os.ModeSymlink != 0 {
			parent.Close()
			return nil, "", status.Error(codes.PermissionDenied, "source directory unavailable")
		}
		next, err := parent.OpenRoot(segment)
		if err != nil {
			parent.Close()
			return nil, "", status.Error(codes.PermissionDenied, "source directory unavailable")
		}
		opened, statErr := next.Stat(".")
		parent.Close()
		if statErr != nil || !os.SameFile(info, opened) {
			next.Close()
			return nil, "", status.Error(codes.Aborted, "source directory changed; retry the request")
		}
		parent = next
	}
	return parent, segments[len(segments)-1], nil
}

func (s *Server) workspaceFileRoot(req *shipyardv1.WorkspaceFilesRequest) (*os.Root, error) {
	projectID := req.GetProjectId()
	if projectID == "" || strings.ContainsAny(projectID, "/\\.:") {
		return nil, status.Error(codes.InvalidArgument, "invalid project")
	}
	base, err := os.OpenRoot(s.cfg.WorkDir)
	if err != nil {
		return nil, status.Error(codes.FailedPrecondition, "workspace unavailable")
	}
	if s.cfg.LocalWorkspaces {
		defer base.Close()
		expected, absErr := filepath.Abs(filepath.Join(s.cfg.WorkDir, projectID))
		requested, reqErr := filepath.Abs(req.GetWorkDir())
		if absErr != nil || reqErr != nil || expected != requested {
			return nil, status.Error(codes.PermissionDenied, "workspace does not match project")
		}
		info, statErr := base.Lstat(projectID)
		if statErr != nil || !info.IsDir() || info.Mode()&os.ModeSymlink != 0 {
			return nil, status.Error(codes.PermissionDenied, "invalid project workspace")
		}
		root, openErr := base.OpenRoot(projectID)
		if openErr != nil {
			return nil, status.Error(codes.PermissionDenied, "workspace unavailable")
		}
		return root, nil
	}
	if req.GetWorkDir() != "" {
		expected, _ := filepath.Abs(s.cfg.WorkDir)
		requested, err := filepath.Abs(req.GetWorkDir())
		if err != nil || expected != requested {
			base.Close()
			return nil, status.Error(codes.PermissionDenied, "workspace outside daemon root")
		}
	}
	return base, nil
}

func regularWorkspacePath(root *os.Root, name string) error {
	if !workspacePathAllowed(name) {
		return status.Error(codes.PermissionDenied, "file is outside the editable project source")
	}
	segments := strings.Split(name, "/")
	for index := range segments {
		info, err := root.Lstat(strings.Join(segments[:index+1], "/"))
		if err != nil {
			if errors.Is(err, fs.ErrNotExist) {
				return status.Error(codes.NotFound, "file not found")
			}
			return status.Error(codes.PermissionDenied, "file unavailable")
		}
		if info.Mode()&os.ModeSymlink != 0 || (index == len(segments)-1 && !info.Mode().IsRegular()) {
			return status.Error(codes.PermissionDenied, "only regular source files can be edited")
		}
	}
	return nil
}

func workspaceRevision(data []byte) string {
	sum := sha256.Sum256(data)
	return hex.EncodeToString(sum[:])
}

func readWorkspaceFile(root *os.Root, name string) ([]byte, fs.FileMode, error) {
	if err := regularWorkspacePath(root, name); err != nil {
		return nil, 0, err
	}
	expected, err := root.Lstat(name)
	if err != nil || !expected.Mode().IsRegular() {
		return nil, 0, status.Error(codes.PermissionDenied, "source file unavailable")
	}
	file, err := root.Open(name)
	if err != nil {
		return nil, 0, status.Error(codes.PermissionDenied, "file unavailable")
	}
	defer file.Close()
	info, err := file.Stat()
	if err != nil || !info.Mode().IsRegular() || !os.SameFile(expected, info) {
		return nil, 0, status.Error(codes.PermissionDenied, "only regular source files can be edited")
	}
	data, err := io.ReadAll(io.LimitReader(file, maxWorkspaceFileBytes+1))
	if err != nil {
		return nil, 0, status.Error(codes.Internal, "unable to read file")
	}
	if len(data) > maxWorkspaceFileBytes || !utf8.Valid(data) || strings.ContainsRune(string(data), '\x00') {
		return nil, 0, status.Error(codes.InvalidArgument, "editor supports UTF-8 text files up to 1 MiB")
	}
	return data, info.Mode().Perm(), nil
}

func (s *Server) WorkspaceFiles(ctx context.Context, req *shipyardv1.WorkspaceFilesRequest) (*shipyardv1.WorkspaceFilesReply, error) {
	if err := ctx.Err(); err != nil {
		return nil, status.FromContextError(err).Err()
	}
	root, err := s.workspaceFileRoot(req)
	if err != nil {
		return nil, err
	}
	defer root.Close()
	switch req.GetAction() {
	case "publish-build", "publish-status":
		return s.staticBuild(ctx, req.GetProjectId(), root.Name(), req.GetAction())
	case "stop-preview":
		return &shipyardv1.WorkspaceFilesReply{}, s.stopProjectPreview(ctx, req.GetProjectId())
	case "build", "test":
		return s.runWorkspaceScript(ctx, root.Name(), req.GetAction())
	}
	if req.GetAction() == "list" {
		out := &shipyardv1.WorkspaceFilesReply{Entries: []*shipyardv1.WorkspaceFileEntry{}}
		err := fs.WalkDir(root.FS(), ".", func(name string, entry fs.DirEntry, walkErr error) error {
			if ctx.Err() != nil {
				return ctx.Err()
			}
			if walkErr != nil {
				return walkErr
			}
			if name == "." {
				return nil
			}
			if !workspacePathAllowed(name) || entry.Type()&os.ModeSymlink != 0 {
				if entry.IsDir() {
					return fs.SkipDir
				}
				return nil
			}
			if len(out.Entries) >= maxWorkspaceEntries {
				out.Truncated = true
				return fs.SkipAll
			}
			info, err := entry.Info()
			if err != nil {
				return nil
			}
			kind := "file"
			if info.IsDir() {
				kind = "directory"
			} else if !info.Mode().IsRegular() {
				return nil
			}
			out.Entries = append(out.Entries, &shipyardv1.WorkspaceFileEntry{Path: name, Kind: kind, Size: info.Size()})
			return nil
		})
		if err != nil {
			return nil, status.Error(codes.Internal, "unable to list workspace")
		}
		return out, nil
	}
	s.fileMu.Lock()
	defer s.fileMu.Unlock()
	if req.GetAction() == "create" {
		if !workspacePathAllowed(req.GetPath()) {
			return nil, status.Error(codes.PermissionDenied, "file is outside the editable project source")
		}
		if err := root.MkdirAll(path.Dir(req.GetPath()), 0o775); err != nil {
			return nil, status.Error(codes.InvalidArgument, "unable to create source directory")
		}
	}
	parent, leaf, err := openWorkspaceParent(root, req.GetPath())
	if err != nil {
		return nil, err
	}
	defer parent.Close()
	if req.GetAction() == "create" {
		file, err := parent.OpenFile(leaf, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o664)
		if errors.Is(err, os.ErrExist) {
			return nil, status.Error(codes.AlreadyExists, "a file with that name already exists")
		}
		if err != nil || file.Close() != nil {
			return nil, status.Error(codes.Internal, "unable to create file")
		}
		return &shipyardv1.WorkspaceFilesReply{Path: req.GetPath(), Revision: workspaceRevision(nil)}, nil
	}
	data, mode, err := readWorkspaceFile(parent, leaf)
	if err != nil {
		return nil, err
	}
	switch req.GetAction() {
	case "rename", "delete":
		if req.GetRevision() == "" || workspaceRevision(data) != req.GetRevision() {
			return nil, status.Error(codes.Aborted, "file changed since it was opened; reload first")
		}
		if req.GetAction() == "delete" {
			if err := parent.Remove(leaf); err != nil {
				return nil, status.Error(codes.Internal, "unable to delete file")
			}
			return &shipyardv1.WorkspaceFilesReply{}, nil
		}
		name := req.GetContent()
		if name == leaf || path.Base(name) != name || !workspacePathAllowed(name) {
			return nil, status.Error(codes.InvalidArgument, "enter a new file name in the same folder")
		}
		if err := parent.Link(leaf, name); errors.Is(err, os.ErrExist) {
			return nil, status.Error(codes.AlreadyExists, "a file with that name already exists")
		} else if err != nil {
			return nil, status.Error(codes.Internal, "unable to rename file")
		}
		if err := parent.Remove(leaf); err != nil {
			_ = parent.Remove(name)
			return nil, status.Error(codes.Internal, "unable to complete rename")
		}
		return &shipyardv1.WorkspaceFilesReply{Path: path.Join(path.Dir(req.GetPath()), name), Content: string(data), Revision: workspaceRevision(data)}, nil
	case "read", "write":
	default:
		return nil, status.Error(codes.InvalidArgument, "unknown workspace action")
	}
	if req.GetAction() == "write" {
		if req.GetRevision() == "" || workspaceRevision(data) != req.GetRevision() {
			return nil, status.Error(codes.Aborted, "file changed since it was opened; reload before saving")
		}
		if len(req.GetContent()) > maxWorkspaceFileBytes || !utf8.ValidString(req.GetContent()) || strings.ContainsRune(req.GetContent(), '\x00') {
			return nil, status.Error(codes.InvalidArgument, "editor supports UTF-8 text files up to 1 MiB")
		}
		tempName := ".shipyard-edit-" + uuid.NewString()
		temp, err := parent.OpenFile(tempName, os.O_WRONLY|os.O_CREATE|os.O_EXCL, mode)
		if err != nil {
			return nil, status.Error(codes.Internal, "unable to save file")
		}
		defer parent.Remove(tempName)
		_, writeErr := io.WriteString(temp, req.GetContent())
		closeErr := temp.Close()
		if writeErr != nil || closeErr != nil {
			return nil, status.Error(codes.Internal, "unable to save file")
		}
		latest, _, err := readWorkspaceFile(parent, leaf)
		if err != nil || workspaceRevision(latest) != req.GetRevision() {
			return nil, status.Error(codes.Aborted, "file changed while saving; reload before saving")
		}
		if err := parent.Rename(tempName, leaf); err != nil {
			return nil, status.Error(codes.Internal, "unable to replace file")
		}
		data = []byte(req.GetContent())
	}
	return &shipyardv1.WorkspaceFilesReply{Path: req.GetPath(), Content: string(data), Revision: workspaceRevision(data)}, nil
}
