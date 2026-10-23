package orch

import (
	"encoding/json"
	"testing"

	shipyardv1 "github.com/ayushdevani01/shipyard/gen/shipyard/v1"
)

func TestStructuredNativeEventIsNotDoubleEncoded(t *testing.T) {
	raw := `{"schema":"shipyard.opencode.v1","provider":"opencode","sessionID":"s1","event":{"type":"message.part.delta","properties":{"messageID":"m1","partID":"p1","field":"text","delta":"Hello"}}}`
	event, ok := serverMsgToEvent(&shipyardv1.ServerMsg{Payload: &shipyardv1.ServerMsg_StructuredEvent{StructuredEvent: &shipyardv1.AgentEvent{Text: raw, TsUnixMs: 123}}})
	if !ok || event.Type != "agent_event" || event.TS != 123 {
		t.Fatalf("native event dropped: %#v", event)
	}
	var payload map[string]any
	if json.Unmarshal(event.Payload, &payload) != nil || payload["schema"] != "shipyard.opencode.v1" {
		t.Fatalf("double encoded event %s", event.Payload)
	}
	if _, ok := serverMsgToEvent(&shipyardv1.ServerMsg{Payload: &shipyardv1.ServerMsg_StructuredEvent{StructuredEvent: &shipyardv1.AgentEvent{Text: "not json"}}}); ok {
		t.Fatal("invalid native JSON forwarded")
	}
}
