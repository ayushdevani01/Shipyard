package stream

import "encoding/json"

const (
	EventAgentThinking   = "agent_thinking"
	EventAgentMessage    = "agent_message"
	EventAgentEvent      = "agent_event"
	EventBuildLog        = "build_log"
	EventAppStdout       = "app_stdout"
	EventSessionState    = "session_state"
	EventError           = "error"
	EventOutputTruncated = "output_truncated"
)

// Event is the JSON envelope sent over the session WebSocket.
type Event struct {
	ID      string          `json:"id,omitempty"`
	Seq     int64           `json:"seq,omitempty"`
	Type    string          `json:"type"`
	Payload json.RawMessage `json:"payload"`
	TS      int64           `json:"ts"`
}

func payloadBytes(v any) json.RawMessage {
	b, err := json.Marshal(v)
	if err != nil {
		return json.RawMessage(`null`)
	}
	return b
}

func NewEvent(eventType string, payload any, ts int64) Event {
	return Event{
		Type:    eventType,
		Payload: payloadBytes(payload),
		TS:      ts,
	}
}

func (e Event) encodedSize() int {
	b, err := json.Marshal(e)
	if err != nil {
		return len(e.Type) + len(e.Payload) + 32
	}
	return len(b)
}
