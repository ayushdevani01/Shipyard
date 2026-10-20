package agents

import "context"

// EventType identifies streamed agent output categories.
type EventType string

const (
	EventAgentThinking EventType = "agent_thinking"
	EventAgentMessage  EventType = "agent_message"
	EventAgentEvent    EventType = "agent_event"
	EventBuildLog      EventType = "build_log"
	EventError         EventType = "error"
)

// Event is a single streamed line from an agent run.
type Event struct {
	Type EventType
	Text string
}

// Provider runs an agent CLI and streams structured events.
type Provider interface {
	Run(ctx context.Context, workDir, model, prompt string, env map[string]string, out chan<- Event) error
}
