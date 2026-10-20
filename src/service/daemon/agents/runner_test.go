package agents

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
)

func TestRunCommandKillsProcessGroupOnCancel(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	out := make(chan Event, 8)

	dir := t.TempDir()
	pidFile := filepath.Join(dir, "pid.txt")

	binary, args := longSleepCommand(t, pidFile)

	errCh := make(chan error, 1)
	go func() {
		errCh <- runCommand(ctx, binary, args, dir, nil, out)
	}()

	pid := waitForPIDFile(t, pidFile, 30*time.Second)
	if !processAlive(pid) {
		t.Fatalf("expected pid %d to be alive before cancel", pid)
	}

	cancel()

	select {
	case err := <-errCh:
		if err != context.Canceled {
			t.Fatalf("err = %v, want context.Canceled", err)
		}
	case <-time.After(15 * time.Second):
		t.Fatal("runCommand did not return after context cancel")
	}

	deadline := time.Now().Add(10 * time.Second)
	for processAlive(pid) {
		if time.Now().After(deadline) {
			t.Fatalf("pid %d still alive after cancel+KillGroup", pid)
		}
		time.Sleep(50 * time.Millisecond)
	}
}

func longSleepCommand(t *testing.T, pidFile string) (binary string, args []string) {
	t.Helper()
	switch runtime.GOOS {
	case "windows":
		// Prefer a real sleep process over re-execing the test binary (slow/flaky under load).
		script := "Set-Content -Path '" + pidFile + "' -Value $PID -NoNewline; Start-Sleep -Seconds 60"
		return "powershell", []string{"-NoProfile", "-NonInteractive", "-Command", script}
	default:
		script := "echo $$ > '" + pidFile + "'; sleep 60"
		return "sh", []string{"-c", script}
	}
}

func TestMapOpenCodeEvent(t *testing.T) {
	tests := []struct {
		inType string
		inText string
		want   Event
	}{
		{"thinking", "plan", Event{Type: EventAgentThinking, Text: "plan"}},
		{"error", "boom", Event{Type: EventError, Text: "boom"}},
		{"log", "line", Event{Type: EventBuildLog, Text: "line"}},
	}
	for _, tc := range tests {
		got := mapOpenCodeEvent(tc.inType, tc.inText)
		if got != tc.want {
			t.Fatalf("mapOpenCodeEvent(%q, %q) = %+v, want %+v", tc.inType, tc.inText, got, tc.want)
		}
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
