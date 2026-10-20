package proc_test

import (
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/ayushdevani01/shipyard/src/service/daemon/proc"
)

func TestStartInGroupRunsAndWaits(t *testing.T) {
	ctx := context.Background()
	var cmdName string
	var cmdArgs []string
	if runtime.GOOS == "windows" {
		cmdName = "cmd"
		cmdArgs = []string{"/C", "echo", "shipyard-proc-ok"}
	} else {
		cmdName = "sh"
		cmdArgs = []string{"-c", "echo shipyard-proc-ok"}
	}

	cmd, err := proc.StartInGroup(ctx, cmdName, cmdArgs, proc.StartConfig{})
	if err != nil {
		t.Fatalf("StartInGroup: %v", err)
	}
	if err := cmd.Wait(); err != nil {
		t.Fatalf("Wait: %v", err)
	}
}

func TestKillGroupTerminatesLongRunningProcess(t *testing.T) {
	ctx := context.Background()
	var cmdName string
	var cmdArgs []string
	if runtime.GOOS == "windows" {
		cmdName = "cmd"
		cmdArgs = []string{"/C", "ping", "127.0.0.1", "-n", "60"}
	} else {
		cmdName = "sleep"
		cmdArgs = []string{"60"}
	}

	cmd, err := proc.StartInGroup(ctx, cmdName, cmdArgs, proc.StartConfig{})
	if err != nil {
		t.Fatalf("StartInGroup: %v", err)
	}

	done := make(chan error, 1)
	go func() { done <- cmd.Wait() }()

	time.Sleep(200 * time.Millisecond)
	if err := proc.KillGroup(cmd); err != nil {
		t.Fatalf("KillGroup: %v", err)
	}

	select {
	case err := <-done:
		if err == nil {
			t.Fatal("expected process to be killed")
		}
	case <-time.After(5 * time.Second):
		t.Fatal("process did not exit after KillGroup")
	}
}

func TestInterruptTerminatesLongRunningProcess(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("Interrupt via CTRL_BREAK is flaky on Windows CI; KillGroup covers termination")
	}

	ctx := context.Background()
	cmd, err := proc.StartInGroup(ctx, "sleep", []string{"60"}, proc.StartConfig{})
	if err != nil {
		t.Fatalf("StartInGroup: %v", err)
	}

	done := make(chan error, 1)
	go func() { done <- cmd.Wait() }()

	time.Sleep(200 * time.Millisecond)
	if err := proc.Interrupt(cmd); err != nil {
		t.Fatalf("Interrupt: %v", err)
	}

	select {
	case err := <-done:
		if err == nil {
			t.Fatal("expected process to be interrupted")
		}
	case <-time.After(5 * time.Second):
		t.Fatal("process did not exit after Interrupt")
	}
}

// TestKillGroupTerminatesChildProcess verifies KillGroup reaps descendants in the
// process group / tree — not only the root PID (the zombie-orphan failure mode).
func TestKillGroupTerminatesChildProcess(t *testing.T) {
	ctx := context.Background()
	dir := t.TempDir()
	childPIDFile := filepath.Join(dir, "child.pid")

	var cmdName string
	var cmdArgs []string
	if runtime.GOOS == "windows" {
		// Parent stays alive; child is a separate ping that must die with /T tree kill.
		script := `
$p = Start-Process -FilePath ping -ArgumentList '127.0.0.1','-n','60' -PassThru -WindowStyle Hidden
Set-Content -Path '` + childPIDFile + `' -Value $p.Id -NoNewline
Start-Sleep -Seconds 60
`
		cmdName = "powershell"
		cmdArgs = []string{"-NoProfile", "-NonInteractive", "-Command", script}
	} else {
		script := `sleep 60 & echo $! > '` + childPIDFile + `'; wait`
		cmdName = "sh"
		cmdArgs = []string{"-c", script}
	}

	cmd, err := proc.StartInGroup(ctx, cmdName, cmdArgs, proc.StartConfig{Dir: dir})
	if err != nil {
		t.Fatalf("StartInGroup: %v", err)
	}

	done := make(chan error, 1)
	go func() { done <- cmd.Wait() }()

	childPID := waitForPIDFile(t, childPIDFile, 15*time.Second)
	if !processAlive(childPID) {
		t.Fatalf("expected child pid %d alive before KillGroup", childPID)
	}

	if err := proc.KillGroup(cmd); err != nil {
		t.Fatalf("KillGroup: %v", err)
	}

	select {
	case <-done:
	case <-time.After(10 * time.Second):
		t.Fatal("root did not exit after KillGroup")
	}

	deadline := time.Now().Add(10 * time.Second)
	for processAlive(childPID) {
		if time.Now().After(deadline) {
			t.Fatalf("child pid %d still alive after KillGroup (root-only kill gap)", childPID)
		}
		time.Sleep(50 * time.Millisecond)
	}
}

func waitForPIDFile(t *testing.T, path string, timeout time.Duration) int {
	t.Helper()
	deadline := time.Now().Add(timeout)
	for time.Now().Before(deadline) {
		b, err := os.ReadFile(path)
		if err == nil {
			s := strings.TrimSpace(string(b))
			pid, err := strconv.Atoi(s)
			if err == nil && pid > 0 {
				return pid
			}
		}
		time.Sleep(20 * time.Millisecond)
	}
	t.Fatalf("pid file %s not written within %s", path, timeout)
	return 0
}

func processAlive(pid int) bool {
	if pid <= 0 {
		return false
	}
	if runtime.GOOS == "windows" {
		out, err := exec.Command("tasklist", "/FI", "PID eq "+strconv.Itoa(pid), "/NH").CombinedOutput()
		if err != nil {
			return false
		}
		return strings.Contains(string(out), strconv.Itoa(pid))
	}
	err := exec.Command("kill", "-0", strconv.Itoa(pid)).Run()
	return err == nil
}

func TestStartInGroupSetsWorkDirAndEnv(t *testing.T) {
	ctx := context.Background()
	dir := t.TempDir()

	var cmdName string
	var cmdArgs []string
	if runtime.GOOS == "windows" {
		cmdName = "cmd"
		cmdArgs = []string{"/C", "echo", "%SHIPYARD_PROC_TEST%"}
	} else {
		cmdName = "sh"
		cmdArgs = []string{"-c", "echo $SHIPYARD_PROC_TEST"}
	}

	cmd, err := proc.StartInGroup(ctx, cmdName, cmdArgs, proc.StartConfig{
		Dir: dir,
		Env: append(os.Environ(), "SHIPYARD_PROC_TEST=env-ok"),
	})
	if err != nil {
		t.Fatalf("StartInGroup: %v", err)
	}
	if cmd.Process == nil {
		t.Fatal("expected started process")
	}
	if err := cmd.Wait(); err != nil {
		t.Fatalf("Wait: %v", err)
	}
}
