package daemonrpc

import (
	"context"
	"encoding/json"
	"fmt"
	"net"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"sync"
	"time"

	shipyardv1 "github.com/ayushdevani01/shipyard/gen/shipyard/v1"
	"github.com/ayushdevani01/shipyard/src/service/daemon/proc"
)

type workspaceApp struct {
	cmd  *exec.Cmd
	port int
	done chan struct{}
	mu   sync.Mutex
}

func (s *Server) Workspace(ctx context.Context, req *shipyardv1.WorkspaceRequest) (*shipyardv1.WorkspaceReply, error) {
	if req.GetProjectId() == "" || strings.ContainsAny(req.GetProjectId(), "/\\.") {
		return nil, fmt.Errorf("invalid project")
	}
	root, err := filepath.Abs(s.cfg.WorkDir)
	if err != nil {
		return nil, err
	}
	root, err = filepath.EvalSymlinks(root)
	if err != nil {
		return nil, err
	}
	dir := req.GetWorkDir()
	if dir == "" {
		dir = root
	}
	dir, err = filepath.Abs(dir)
	if err != nil {
		return nil, err
	}
	rel, err := filepath.Rel(root, dir)
	if err != nil || rel == ".." || strings.HasPrefix(rel, ".."+string(filepath.Separator)) {
		return nil, fmt.Errorf("workspace outside daemon root")
	}
	resolved, err := filepath.EvalSymlinks(dir)
	if err != nil {
		return nil, err
	}
	rel, err = filepath.Rel(root, resolved)
	if err != nil || rel == ".." || strings.HasPrefix(rel, ".."+string(filepath.Separator)) {
		return nil, fmt.Errorf("workspace symlink outside daemon root")
	}
	if req.GetBasePath() != "/p/"+req.GetProjectId() {
		return nil, fmt.Errorf("invalid preview path")
	}
	value, _ := s.workspaces.LoadOrStore(req.GetProjectId(), &workspaceApp{})
	app := value.(*workspaceApp)
	app.mu.Lock()
	defer app.mu.Unlock()
	if app.cmd != nil {
		select {
		case <-app.done:
			app.cmd = nil
		default:
			return &shipyardv1.WorkspaceReply{Port: int32(app.port), Ready: true}, nil
		}
	}
	manifest, err := os.ReadFile(filepath.Join(dir, "package.json"))
	if err != nil {
		return nil, fmt.Errorf("workspace has no package.json")
	}
	var dependencies struct {
		Dependencies    map[string]string
		DevDependencies map[string]string
	}
	if err := json.Unmarshal(manifest, &dependencies); err != nil {
		return nil, fmt.Errorf("invalid workspace package.json")
	}
	framework, hostFlag := "next", "--hostname"
	if dependencies.Dependencies["vite"] != "" || dependencies.DevDependencies["vite"] != "" {
		framework, hostFlag = "vite", "--host"
	}
	// Under .opencode, not .shipyard: .shipyard belongs to the control plane and holds
	// secrets.env, so the agent user must not be able to write there.
	logDir := filepath.Join(dir, ".opencode", "shipyard-logs")
	if err := os.MkdirAll(logDir, 0700); err != nil {
		return nil, err
	}
	logFile, err := os.OpenFile(filepath.Join(logDir, "preview.log"), os.O_CREATE|os.O_WRONLY|os.O_APPEND, 0600)
	if err != nil {
		return nil, err
	}
	npm := "npm"
	if runtime.GOOS == "windows" {
		npm = "npm.cmd"
	}
	if _, err := os.Stat(filepath.Join(dir, "node_modules", framework)); os.IsNotExist(err) {
		installArgs := "install"
		if _, err := os.Stat(filepath.Join(dir, "package-lock.json")); err == nil {
			installArgs = "ci"
		}
		install := exec.CommandContext(ctx, npm, installArgs, "--no-audit", "--no-fund")
		install.Dir = dir
		install.Env = previewEnvironment()
		install.Stdout = logFile
		install.Stderr = logFile
		if err := install.Run(); err != nil {
			_ = logFile.Close()
			return nil, fmt.Errorf("dependency installation failed; see workspace preview.log: %w", err)
		}
	}
	port := 3000
	if s.cfg.LocalWorkspaces {
		listener, err := net.Listen("tcp", "127.0.0.1:0")
		if err != nil {
			_ = logFile.Close()
			return nil, err
		}
		port = listener.Addr().(*net.TCPAddr).Port
		_ = listener.Close()
	}
	hostname := "0.0.0.0"
	if s.cfg.LocalWorkspaces {
		hostname = "127.0.0.1"
	}
	if s.cfg.PreviewHost != "" {
		hostname = s.cfg.PreviewHost
	}
	cmd := proc.NewGroupCommand(context.Background(), npm, []string{"run", "dev", "--", hostFlag, hostname, "--port", strconv.Itoa(port)}, proc.StartConfig{Dir: dir, Env: append(previewEnvironment(), "SHIPYARD_PREVIEW_BASE_PATH="+req.GetBasePath())})
	cmd.Stdout = logFile
	cmd.Stderr = logFile
	if err := cmd.Start(); err != nil {
		_ = logFile.Close()
		return nil, err
	}
	app.cmd = cmd
	app.port = port
	app.done = make(chan struct{})
	go func() { _ = cmd.Wait(); _ = logFile.Close(); close(app.done) }()
	client := &http.Client{Timeout: 2 * time.Second}
	deadline := time.NewTimer(90 * time.Second)
	defer deadline.Stop()
	tick := time.NewTicker(250 * time.Millisecond)
	defer tick.Stop()
	for {
		select {
		case <-ctx.Done():
			_ = proc.KillGroup(cmd)
			return nil, ctx.Err()
		case <-deadline.C:
			_ = proc.KillGroup(cmd)
			return nil, fmt.Errorf("preview startup timed out; see workspace preview.log")
		case <-app.done:
			return nil, fmt.Errorf("preview process exited; see workspace preview.log")
		case <-tick.C:
			response, err := client.Get(fmt.Sprintf("http://127.0.0.1:%d%s/", port, req.GetBasePath()))
			if err == nil {
				_ = response.Body.Close()
				if response.StatusCode < 600 {
					return &shipyardv1.WorkspaceReply{Port: int32(port), Ready: true}, nil
				}
			}
		}
	}
}

// Preview code receives its project .env, never the control-plane OAuth/AWS keys.
func previewEnvironment() []string {
	allowed := map[string]bool{}
	for _, key := range []string{"PATH", "PATHEXT", "SYSTEMROOT", "WINDIR", "COMSPEC", "TEMP", "TMP", "HOME", "USERPROFILE", "APPDATA", "LOCALAPPDATA", "LANG", "LC_ALL", "HTTP_PROXY", "HTTPS_PROXY", "NO_PROXY", "NODE_EXTRA_CA_CERTS", "SHIPYARD_PREVIEW_ALLOWED_ORIGINS"} {
		allowed[key] = true
	}
	env := []string{"NODE_ENV=development", "NEXT_TELEMETRY_DISABLED=1"}
	for _, entry := range os.Environ() {
		key, _, _ := strings.Cut(entry, "=")
		if allowed[strings.ToUpper(key)] {
			env = append(env, entry)
		}
	}
	return env
}

func (s *Server) stopWorkspaces() {
	s.workspaces.Range(func(_, value any) bool {
		app := value.(*workspaceApp)
		app.mu.Lock()
		if app.cmd != nil {
			_ = proc.KillGroup(app.cmd)
		}
		app.mu.Unlock()
		return true
	})
}
