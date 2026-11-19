package daemonrpc

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"sync"
	"time"

	shipyardv1 "github.com/ayushdevani01/shipyard/gen/shipyard/v1"
	"github.com/ayushdevani01/shipyard/src/service/daemon/proc"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
)

type staticBuildJob struct {
	mu     sync.Mutex
	status string
	log    string
	err    string
}

func (job *staticBuildJob) Write(data []byte) (int, error) {
	job.mu.Lock()
	defer job.mu.Unlock()
	job.log += string(data)
	if len(job.log) > 256<<10 {
		job.log = job.log[len(job.log)-(256<<10):]
	}
	return len(data), nil
}

func (s *Server) staticBuild(ctx context.Context, project, dir, action string) (*shipyardv1.WorkspaceFilesReply, error) {
	value, exists := s.staticBuilds.Load(project)
	if !exists && action == "publish-build" {
		job := &staticBuildJob{status: "building"}
		value, exists = s.staticBuilds.LoadOrStore(project, job)
		if !exists {
			go job.run(dir)
		}
	}
	if value == nil {
		return nil, status.Error(codes.NotFound, "no static build has been started")
	}
	job := value.(*staticBuildJob)
	job.mu.Lock()
	defer job.mu.Unlock()
	raw, err := json.Marshal(map[string]string{"status": job.status, "log": job.log, "error": job.err})
	if err != nil {
		return nil, err
	}
	return &shipyardv1.WorkspaceFilesReply{Content: string(raw)}, nil
}

func (job *staticBuildJob) run(dir string) {
	ctx, cancel := context.WithTimeout(context.Background(), 12*time.Minute)
	defer cancel()
	npm := "npm"
	if runtime.GOOS == "windows" {
		npm = "npm.cmd"
	}
	env := append(previewEnvironment()[1:], "NO_COLOR=1", "CI=true")
	install := "install"
	if _, err := os.Stat(filepath.Join(dir, "package-lock.json")); err == nil {
		install = "ci"
	}
	commands := [][]string{{install, "--no-audit", "--no-fund"}, {"run", "build", "--", "--base=/", "--outDir=dist", "--emptyOutDir"}}
	var buildErr error
	for _, args := range commands {
		_, _ = fmt.Fprintf(job, "\n$ npm %v\n", args)
		command := proc.NewGroupCommand(ctx, npm, args, proc.StartConfig{Dir: dir, Env: env})
		command.Stdout, command.Stderr = job, job
		if err := command.Start(); err != nil {
			buildErr = err
			break
		}
		done := make(chan error, 1)
		go func() { done <- command.Wait() }()
		select {
		case buildErr = <-done:
		case <-ctx.Done():
			_ = proc.KillGroup(command)
			<-done
			buildErr = ctx.Err()
		}
		if buildErr != nil {
			break
		}
	}
	job.mu.Lock()
	defer job.mu.Unlock()
	job.status = "done"
	if buildErr != nil {
		job.status, job.err = "failed", buildErr.Error()
	}
}
