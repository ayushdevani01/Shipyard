package daemonrpc_test

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"

	shipyardv1 "github.com/ayushdevani01/shipyard/gen/shipyard/v1"
	daemonrpc "github.com/ayushdevani01/shipyard/src/handler/grpc"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
)

func TestWorkspaceFilesReadWriteAndRevisionConflict(t *testing.T) {
	root := t.TempDir()
	project := filepath.Join(root, "project-a")
	if err := os.Mkdir(project, 0700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(project, "page.tsx"), []byte("original"), 0600); err != nil {
		t.Fatal(err)
	}
	server := daemonrpc.NewServer(daemonrpc.Config{WorkDir: root, LocalWorkspaces: true})
	req := &shipyardv1.WorkspaceFilesRequest{ProjectId: "project-a", WorkDir: project, Action: "read", Path: "page.tsx"}
	read, err := server.WorkspaceFiles(context.Background(), req)
	if err != nil || read.GetContent() != "original" || len(read.GetRevision()) != 64 {
		t.Fatalf("read: %v %v", read, err)
	}
	req.Action, req.Content, req.Revision = "write", "human edit", read.Revision
	written, err := server.WorkspaceFiles(context.Background(), req)
	if err != nil || written.GetContent() != "human edit" || written.GetRevision() == read.Revision {
		t.Fatalf("write: %v %v", written, err)
	}
	if data, _ := os.ReadFile(filepath.Join(project, "page.tsx")); string(data) != "human edit" {
		t.Fatal("write did not reach project file")
	}
	if _, err := server.WorkspaceFiles(context.Background(), req); status.Code(err) != codes.Aborted {
		t.Fatalf("stale write accepted: %v", err)
	}
	req.Revision = written.Revision
	if err := os.WriteFile(filepath.Join(project, "page.tsx"), []byte("agent edit"), 0600); err != nil {
		t.Fatal(err)
	}
	if _, err := server.WorkspaceFiles(context.Background(), req); status.Code(err) != codes.Aborted {
		t.Fatalf("agent overwrite accepted: %v", err)
	}
	if data, _ := os.ReadFile(filepath.Join(project, "page.tsx")); string(data) != "agent edit" {
		t.Fatal("conflict destroyed agent edit")
	}
}

func TestWorkspaceFilesBoundaryAndHiddenFiles(t *testing.T) {
	root := t.TempDir()
	project := filepath.Join(root, "project-a")
	for name, data := range map[string]string{"src/page.tsx": "safe", ".env": "secret", ".shipyard/secrets.env": "secret", ".opencode/auth.json": "secret", "node_modules/pkg/index.js": "dep", ".git/config": "private", "secret.pem": "key", "other.json": "{}"} {
		filename := filepath.Join(project, filepath.FromSlash(name))
		if err := os.MkdirAll(filepath.Dir(filename), 0700); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filename, []byte(data), 0600); err != nil {
			t.Fatal(err)
		}
	}
	server := daemonrpc.NewServer(daemonrpc.Config{WorkDir: root, LocalWorkspaces: true})
	req := &shipyardv1.WorkspaceFilesRequest{ProjectId: "project-a", WorkDir: project, Action: "list"}
	listed, err := server.WorkspaceFiles(context.Background(), req)
	if err != nil {
		t.Fatal(err)
	}
	for _, entry := range listed.Entries {
		if entry.Path != "src" && entry.Path != "src/page.tsx" && entry.Path != "other.json" {
			t.Fatalf("hidden file listed: %q", entry.Path)
		}
	}
	for _, name := range []string{"../other.json", "src/../../outside", ".env", ".shipyard/secrets.env", ".opencode/auth.json", "node_modules/pkg/index.js", ".git/config", "secret.pem", "C:/Windows/win.ini", "src\\page.tsx", "/etc/passwd", "other.json:stream", "./other.json", "credentials-prod.json", "aws_credentials.backup", "service-account-prod.json", "firebase-service_account.json", "private-key.json", "id_rsa", "id_ed25519", "client.p8", "client.jks", ".netrc", "token.json"} {
		req.Action, req.Path = "read", name
		if _, err := server.WorkspaceFiles(context.Background(), req); status.Code(err) != codes.PermissionDenied {
			t.Fatalf("path %q accepted: %v", name, err)
		}
	}
	req.Path, req.WorkDir = "other.json", filepath.Join(root, "project-b")
	if _, err := server.WorkspaceFiles(context.Background(), req); status.Code(err) != codes.PermissionDenied {
		t.Fatalf("different project directory accepted: %v", err)
	}
}

func TestWorkspaceFilesRejectsSymlinksAndBinary(t *testing.T) {
	root := t.TempDir()
	server := daemonrpc.NewServer(daemonrpc.Config{WorkDir: root})
	if err := os.WriteFile(filepath.Join(root, "binary.bin"), []byte{0, 1, 2}, 0600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(root, "large.txt"), []byte(strings.Repeat("a", (1<<20)+1)), 0600); err != nil {
		t.Fatal(err)
	}
	for _, name := range []string{"binary.bin", "large.txt"} {
		_, err := server.WorkspaceFiles(context.Background(), &shipyardv1.WorkspaceFilesRequest{ProjectId: "p1", Action: "read", Path: name})
		if status.Code(err) != codes.InvalidArgument {
			t.Fatalf("unsupported file %s: %v", name, err)
		}
	}
	outside := filepath.Join(t.TempDir(), "outside.txt")
	if err := os.WriteFile(outside, []byte("outside"), 0600); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(outside, filepath.Join(root, "link.txt")); err != nil {
		t.Skipf("symlink unavailable: %v", err)
	}
	_, err := server.WorkspaceFiles(context.Background(), &shipyardv1.WorkspaceFilesRequest{ProjectId: "p1", Action: "read", Path: "link.txt"})
	if status.Code(err) != codes.PermissionDenied {
		t.Fatalf("symlink accepted: %v", err)
	}
}
