package agents

import (
	"bufio"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"os/exec"
	"strings"

	"github.com/ayushdevani01/shipyard/src/service/daemon/proc"
)

func mockAgentsEnabled() bool {
	return os.Getenv(EnvMockAgents) == "1"
}

func binaryAvailable(name string) bool {
	_, err := exec.LookPath(name)
	return err == nil
}

func shouldMock(_ string) bool {
	return mockAgentsEnabled()
}

func envSlice(base map[string]string) []string {
	env := os.Environ()
	for k, v := range base {
		env = append(env, k+"="+v)
	}
	return env
}

func runCommand(ctx context.Context, binary string, args []string, workDir string, env map[string]string, out chan<- Event) error {
	if binary == "claude" {
		// Merge + OAuth/API-key preference must be last so secrets.env cannot
		// re-add ANTHROPIC_API_KEY after InjectClaudeCredentials dropped it.
		env = PrepareClaudeRunEnv(workDir, env)
	} else {
		env = MergeRunEnv(workDir, env)
	}

	// Background: NewGroupCommand ignores ctx for process lifetime anyway;
	// cancel kills the whole process group via proc.KillGroup (not root PID).
	cmd := proc.NewGroupCommand(context.Background(), binary, args, proc.StartConfig{
		Dir: workDir,
		Env: envSlice(env),
	})

	stdout, err := cmd.StdoutPipe()
	if err != nil {
		return fmt.Errorf("stdout pipe: %w", err)
	}
	stderr, err := cmd.StderrPipe()
	if err != nil {
		return fmt.Errorf("stderr pipe: %w", err)
	}

	if err := cmd.Start(); err != nil {
		return fmt.Errorf("start: %w", err)
	}

	// killDone closes after Wait returns. The killer may observe killDone before
	// ctx.Done when both are ready (select race), so after Wait we re-assert
	// KillGroup whenever ctx is cancelled — taskkill/SIGKILL on an already-dead
	// process is harmless and covers orphaned process-group children.
	killDone := make(chan struct{})
	killerDone := make(chan struct{})
	go func() {
		defer close(killerDone)
		select {
		case <-ctx.Done():
			_ = proc.KillGroup(cmd)
		case <-killDone:
		}
	}()

	errCh := make(chan error, 2)
	go func() { errCh <- streamOutput(stdout, out) }()
	go func() { errCh <- streamOutput(stderr, out) }()

	waitErr := cmd.Wait()
	close(killDone)
	<-killerDone
	for i := 0; i < 2; i++ {
		if streamErr := <-errCh; streamErr != nil && waitErr == nil {
			waitErr = streamErr
		}
	}
	if ctx.Err() != nil {
		_ = proc.KillGroup(cmd)
		return ctx.Err()
	}
	return waitErr
}

func streamOutput(r io.Reader, out chan<- Event) error {
	sc := bufio.NewScanner(r)
	for sc.Scan() {
		line := sc.Text()
		ev := mapJSONLine(line)
		out <- ev
	}
	return sc.Err()
}

func mapJSONLine(line string) Event {
	line = strings.TrimSpace(line)
	if line == "" {
		return Event{Type: EventBuildLog, Text: line}
	}

	var payload map[string]any
	if err := json.Unmarshal([]byte(line), &payload); err != nil {
		return Event{Type: EventBuildLog, Text: line}
	}

	typ, _ := payload["type"].(string)

	if msg := extractErrorText(payload); msg != "" {
		if typ == "error" || typ == "turn.failed" || payload["error"] != nil {
			return Event{Type: EventError, Text: msg}
		}
	}
	if isError, ok := payload["is_error"].(bool); ok && isError {
		if msg := firstNonEmpty(
			asString(payload["result"]),
			asString(payload["message"]),
			asString(payload["text"]),
			extractErrorText(payload),
		); msg != "" {
			return Event{Type: EventError, Text: msg}
		}
	}

	if item, ok := payload["item"].(map[string]any); ok {
		if ev, ok := mapCodexItem(item); ok {
			return ev
		}
	}

	switch typ {
	case "error", "turn.failed":
		if msg := firstNonEmpty(asString(payload["message"]), asString(payload["text"]), extractErrorText(payload)); msg != "" {
			return Event{Type: EventError, Text: msg}
		}
	case "agent_message", "message", "assistant":
		if msg := extractMessageText(payload); msg != "" {
			return Event{Type: EventAgentThinking, Text: msg}
		}
	case "result":
		if msg := firstNonEmpty(asString(payload["result"]), extractMessageText(payload)); msg != "" {
			return Event{Type: EventBuildLog, Text: msg}
		}
	case "thinking", "reasoning":
		if msg := extractMessageText(payload); msg != "" {
			return Event{Type: EventAgentThinking, Text: msg}
		}
	}

	if msg, ok := payload["error"].(string); ok && msg != "" {
		return Event{Type: EventError, Text: msg}
	}
	if msg, ok := payload["message"].(string); ok && msg != "" {
		return Event{Type: EventAgentThinking, Text: msg}
	}
	if msg, ok := payload["text"].(string); ok && msg != "" {
		return Event{Type: EventBuildLog, Text: msg}
	}
	if msg, ok := payload["content"].(string); ok && msg != "" {
		return Event{Type: EventBuildLog, Text: msg}
	}
	if msg, ok := payload["result"].(string); ok && msg != "" {
		return Event{Type: EventBuildLog, Text: msg}
	}
	if msg := contentArrayText(payload["content"]); msg != "" {
		return Event{Type: EventBuildLog, Text: msg}
	}

	return Event{Type: EventBuildLog, Text: line}
}

func mapCodexItem(item map[string]any) (Event, bool) {
	itemType, _ := item["type"].(string)
	switch itemType {
	case "agent_message", "reasoning":
		if msg := firstNonEmpty(asString(item["text"]), asString(item["message"]), contentArrayText(item["content"])); msg != "" {
			return Event{Type: EventAgentThinking, Text: msg}, true
		}
	case "error":
		if msg := firstNonEmpty(asString(item["text"]), asString(item["message"]), extractErrorText(item)); msg != "" {
			return Event{Type: EventError, Text: msg}, true
		}
	case "command_execution":
		cmd := asString(item["command"])
		out := firstNonEmpty(asString(item["aggregated_output"]), asString(item["output"]), asString(item["text"]))
		switch {
		case cmd != "" && out != "":
			return Event{Type: EventBuildLog, Text: cmd + "\n" + out}, true
		case out != "":
			return Event{Type: EventBuildLog, Text: out}, true
		case cmd != "":
			return Event{Type: EventBuildLog, Text: cmd}, true
		}
	case "file_change", "mcp_tool_call", "web_search", "todo_list":
		if msg := firstNonEmpty(asString(item["text"]), asString(item["message"]), asString(item["path"]), asString(item["command"])); msg != "" {
			return Event{Type: EventBuildLog, Text: msg}, true
		}
	}
	if msg := firstNonEmpty(asString(item["text"]), asString(item["message"]), contentArrayText(item["content"])); msg != "" {
		return Event{Type: EventBuildLog, Text: msg}, true
	}
	return Event{}, false
}

func extractMessageText(payload map[string]any) string {
	if msg := firstNonEmpty(
		asString(payload["message"]),
		asString(payload["text"]),
		asString(payload["content"]),
		asString(payload["result"]),
		contentArrayText(payload["content"]),
	); msg != "" {
		return msg
	}
	if nested, ok := payload["message"].(map[string]any); ok {
		return firstNonEmpty(
			asString(nested["text"]),
			asString(nested["content"]),
			contentArrayText(nested["content"]),
		)
	}
	return ""
}

func extractErrorText(payload map[string]any) string {
	switch errVal := payload["error"].(type) {
	case string:
		return errVal
	case map[string]any:
		return firstNonEmpty(asString(errVal["message"]), asString(errVal["text"]), asString(errVal["error"]))
	}
	return ""
}

func contentArrayText(v any) string {
	arr, ok := v.([]any)
	if !ok {
		return ""
	}
	var b strings.Builder
	for _, item := range arr {
		switch part := item.(type) {
		case string:
			b.WriteString(part)
		case map[string]any:
			if t := firstNonEmpty(asString(part["text"]), asString(part["content"])); t != "" {
				b.WriteString(t)
			}
		}
	}
	return b.String()
}

func asString(v any) string {
	s, _ := v.(string)
	return s
}

func firstNonEmpty(vals ...string) string {
	for _, v := range vals {
		if strings.TrimSpace(v) != "" {
			return v
		}
	}
	return ""
}
