package opencode

import (
	"context"
	"os/exec"
)

// SetServeStarterForTest replaces serveStarter for tests and returns the previous value.
func SetServeStarterForTest(fn func(context.Context, string, string, map[string]string) (*exec.Cmd, error)) func(context.Context, string, string, map[string]string) (*exec.Cmd, error) {
	prev := serveStarter
	serveStarter = fn
	return prev
}

// ServeStarterForTest returns the current serveStarter (for defer restore).
func ServeStarterForTest() func(context.Context, string, string, map[string]string) (*exec.Cmd, error) {
	return serveStarter
}

// SetKillGroupForTest replaces killGroup for tests and returns the previous value.
func SetKillGroupForTest(fn func(*exec.Cmd) error) func(*exec.Cmd) error {
	prev := killGroup
	killGroup = fn
	return prev
}

// MapSSEEventForTest exposes mapSSEEvent for unit tests.
func MapSSEEventForTest(data, sessionID string) (string, string) {
	return mapSSEEvent(data, sessionID)
}

// ModelFieldForTest exposes modelField for unit tests.
func ModelFieldForTest(model string) map[string]string {
	return modelField(model)
}

// ServeArgsForTest exposes serveArgs for unit tests.
func ServeArgsForTest(port string) []string {
	return serveArgs(port)
}
