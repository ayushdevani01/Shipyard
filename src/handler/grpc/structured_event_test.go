package daemonrpc

import (
	"testing"

	"github.com/ayushdevani01/shipyard/src/service/daemon/agents"
)

func TestStructuredAgentEventForwardingAndByteBudget(t *testing.T) {
	raw := `{"schema":"shipyard.opencode.v1","event":{"type":"todo.updated","properties":{"todos":[]}}}`
	msg := agentEventMsg(agents.Event{Type: agents.EventAgentEvent, Text: raw})
	if msg.GetStructuredEvent() == nil || msg.GetStructuredEvent().GetText() != raw {
		t.Fatal("rich event flattened or dropped")
	}
	if serverMsgTextLen(msg) != len(raw) {
		t.Fatal("rich output bypasses session byte budget")
	}
}
