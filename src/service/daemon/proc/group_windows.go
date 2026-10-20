//go:build windows

package proc

import (
	"fmt"
	"os/exec"
	"strconv"
	"syscall"
)

func applyProcessGroup(cmd *exec.Cmd) {
	cmd.SysProcAttr = &syscall.SysProcAttr{
		CreationFlags: syscall.CREATE_NEW_PROCESS_GROUP,
	}
}

// KillGroup terminates the process tree rooted at cmd.
func KillGroup(cmd *exec.Cmd) error {
	if cmd == nil || cmd.Process == nil {
		return fmt.Errorf("kill group: process not started")
	}
	kill := exec.Command("taskkill", "/F", "/T", "/PID", strconv.Itoa(cmd.Process.Pid))
	if err := kill.Run(); err != nil {
		return fmt.Errorf("kill group: %w", err)
	}
	return nil
}

// Interrupt sends CTRL_BREAK to the process group.
func Interrupt(cmd *exec.Cmd) error {
	if cmd == nil || cmd.Process == nil {
		return fmt.Errorf("interrupt: process not started")
	}
	dll := syscall.NewLazyDLL("kernel32.dll")
	proc := dll.NewProc("GenerateConsoleCtrlEvent")
	r0, _, err := proc.Call(syscall.CTRL_BREAK_EVENT, uintptr(cmd.Process.Pid))
	if r0 == 0 {
		return fmt.Errorf("interrupt: %w", err)
	}
	return nil
}
