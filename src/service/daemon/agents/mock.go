package agents

import (
	"context"
	"fmt"
	"os"
	"strings"
	"time"
)

// emitMockEvents streams a provider-shaped sequence that mirrors what mapJSONLine
// (and OpenCode's thinking/log mapping) would produce from real CLI NDJSON.
// model is surfaced in thinking text when non-empty so Prompt.model is not dropped in mock mode.
func emitMockEvents(ctx context.Context, provider, model, prompt string, out chan<- Event) error {
	steps := mockSteps(provider, model, prompt)
	if provider == "opencode" && os.Getenv("SHIPYARD_LOCAL_DEMO") == "1" {
		steps = demoOpenCodeSteps(model, prompt)
	}
	delay := mockStepDelay(provider)

	for _, step := range steps {
		select {
		case <-ctx.Done():
			return ctx.Err()
		case out <- step:
		}
		if delay <= 0 {
			continue
		}
		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-time.After(delay):
		}
	}
	if os.Getenv("SHIPYARD_LOCAL_DEMO") == "1" && provider != "opencode" {
		select {
		case <-ctx.Done():
			return ctx.Err()
		case out <- Event{Type: EventAgentMessage, Text: "Demo reply: I received \"" + promptSnippet(prompt) + "\".\n\nYou can test messages, project history, activity logs, and selecting preview elements here. This reply is simulated: the preview is a real Next.js app, but this turn does not edit files or spend model credits."}:
		}
	}
	return nil
}

func mockStepDelay(provider string) time.Duration {
	switch provider {
	case "claude":
		return 8 * time.Millisecond
	case "codex":
		return 5 * time.Millisecond
	case "opencode":
		return 6 * time.Millisecond
	default:
		return 5 * time.Millisecond
	}
}

func mockModelPrefix(model string) string {
	model = strings.TrimSpace(model)
	if model == "" {
		return ""
	}
	return fmt.Sprintf("model=%s ", model)
}

func mockSteps(provider, model, prompt string) []Event {
	snip := promptSnippet(prompt)
	mp := mockModelPrefix(model)
	switch provider {
	case "claude":
		// Claude --output-format json: message → thinking; text/content → build_log.
		return []Event{
			{Type: EventAgentThinking, Text: fmt.Sprintf("I'll plan the changes for: %s%s", mp, snip)},
			{Type: EventBuildLog, Text: `{"type":"tool_use","name":"Read","input":{"file_path":"package.json"}}`},
			{Type: EventBuildLog, Text: `{"type":"tool_use","name":"Edit","input":{"file_path":"app/page.tsx"}}`},
			{Type: EventBuildLog, Text: fmt.Sprintf(`{"type":"result","content":"Finished mock Claude run for: %s"}`, snip)},
		}
	case "codex":
		// Codex exec --json NDJSON: agent message → thinking; item/text lines → build_log.
		return []Event{
			{Type: EventAgentThinking, Text: fmt.Sprintf("Analyzing request: %s%s", mp, snip)},
			{Type: EventBuildLog, Text: `{"type":"item.started","item":{"type":"command_execution","command":"ls -la"}}`},
			{Type: EventBuildLog, Text: `{"type":"item.completed","item":{"type":"command_execution","exit_code":0}}`},
			{Type: EventBuildLog, Text: fmt.Sprintf(`{"type":"item.completed","item":{"type":"agent_message","text":"Done: %s"}}`, snip)},
		}
	case "opencode":
		// OpenCode serve/run maps thinking → agent_thinking; other events → build_log.
		return []Event{
			{Type: EventAgentThinking, Text: fmt.Sprintf("thinking: %splan steps for %s", mp, snip)},
			{Type: EventBuildLog, Text: `{"type":"tool","name":"write","path":"app/page.tsx"}`},
			{Type: EventBuildLog, Text: `{"type":"tool","name":"bash","command":"npm run build"}`},
			{Type: EventBuildLog, Text: fmt.Sprintf(`{"type":"complete","text":"OpenCode mock finished: %s"}`, snip)},
		}
	default:
		return []Event{
			{Type: EventAgentThinking, Text: fmt.Sprintf("[%s mock] %splanning: %s", provider, mp, snip)},
			{Type: EventBuildLog, Text: fmt.Sprintf("[%s mock] running tools...", provider)},
			{Type: EventBuildLog, Text: fmt.Sprintf("[%s mock] done", provider)},
		}
	}
}

func promptSnippet(prompt string) string {
	prompt = strings.TrimSpace(prompt)
	if prompt == "" {
		return "(empty prompt)"
	}
	const max = 80
	if len(prompt) <= max {
		return prompt
	}
	return prompt[:max] + "…"
}
