package opencode

import (
	"encoding/json"
	"fmt"
	"strings"
	"testing"
)

func TestNativeV1EventsPreserveStructuredParts(t *testing.T) {
	tests := []struct{ name, raw, kind string }{
		{"delta", `{"type":"message.part.delta","properties":{"sessionID":"s1","messageID":"m1","partID":"p1","field":"text","delta":"Hello"}}`, "message.part.delta"},
		{"thinking", `{"type":"message.part.updated","properties":{"part":{"id":"p1","sessionID":"s1","messageID":"m1","type":"reasoning","text":"Public reasoning summary"}}}`, "message.part.updated"},
		{"tool pending", `{"type":"message.part.updated","properties":{"part":{"id":"tool1","sessionID":"s1","messageID":"m1","type":"tool","tool":"edit","callID":"call1","state":{"status":"pending","input":{"filePath":"app/page.tsx"}}}}}`, "message.part.updated"},
		{"tool running", `{"type":"message.part.updated","properties":{"part":{"id":"tool1","sessionID":"s1","messageID":"m1","type":"tool","tool":"edit","state":{"status":"running","input":{"filePath":"app/page.tsx"}}}}}`, "message.part.updated"},
		{"tool diff", `{"type":"message.part.updated","properties":{"part":{"id":"tool1","sessionID":"s1","messageID":"m1","type":"tool","tool":"edit","state":{"status":"completed","output":"Done","metadata":{"diff":"-old\n+new","filediff":{"file":"app/page.tsx","before":"old","after":"new","additions":1,"deletions":1}}}}}}`, "message.part.updated"},
		{"tool failed", `{"type":"message.part.updated","properties":{"part":{"id":"tool1","sessionID":"s1","messageID":"m1","type":"tool","tool":"bash","state":{"status":"error","error":"exit 1"}}}}`, "message.part.updated"},
		{"todo", `{"type":"todo.updated","properties":{"sessionID":"s1","todos":[{"id":"t1","content":"Inspect","status":"in_progress","priority":"high"}]}}`, "todo.updated"},
		{"diff", `{"type":"session.diff","properties":{"sessionID":"s1","diff":[{"file":"app/page.tsx","before":"old","after":"new","additions":1,"deletions":1}]}}`, "session.diff"},
		{"usage", `{"type":"message.updated","properties":{"info":{"id":"m1","sessionID":"s1","role":"assistant","cost":0.01,"tokens":{"input":10,"output":2,"reasoning":1,"cache":{"read":0,"write":0}}}}}`, "message.updated"},
		{"error", `{"type":"session.error","properties":{"sessionID":"s1","error":{"name":"APIError","data":{"message":"try again"}}}}`, "session.error"},
		{"unknown", `{"type":"session.future.event","properties":{"sessionID":"s1","future":{"nested":[1,true,"kept"]}}}`, "session.future.event"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			p := newEventProjector("s1", nil)
			out := p.project([]byte(tt.raw))
			if len(out) != 1 || out[0].Schema != EventSchema || out[0].Event.Type != tt.kind || out[0].SessionID != "s1" {
				t.Fatalf("wrong projection %#v", out)
			}
			var original map[string]any
			json.Unmarshal([]byte(tt.raw), &original)
			got, _ := json.Marshal(out[0].Event.Properties)
			want, _ := json.Marshal(original["properties"])
			if string(got) != string(want) {
				t.Fatalf("data lost\ngot %s\nwant %s", got, want)
			}
		})
	}
}

func TestNativeSessionIsolationAndSecretRedaction(t *testing.T) {
	p := newEventProjector("own", map[string]string{"OPENCODE_SERVER_PASSWORD": "private-server-password", "OPENAI_API_KEY": "private-model-api-key"})
	for _, raw := range []string{
		`not-json`, `{"type":"server.connected"}`,
		`{"type":"message.updated","properties":{"info":{"sessionID":"other"}}}`,
		`{"type":"message.part.updated","properties":{"part":{"sessionID":"other","text":"private other project"}}}`,
		`{"type":"session.text.delta","data":{"sessionID":"other","delta":"private other project"}}`,
	} {
		if out := p.project([]byte(raw)); len(out) != 0 {
			t.Fatalf("leaked foreign or unscoped event: %#v", out)
		}
	}
	out := p.project([]byte(`{"type":"message.part.updated","properties":{"part":{"sessionID":"own","text":"private-server-password private-model-api-key","native":{"encrypted":"hidden"},"metadata":{"authorization":"Bearer secret","password":"x","ordinary":"visible"}}}}`))
	raw, _ := json.Marshal(out)
	for _, secret := range []string{"private-server-password", "private-model-api-key", "Bearer secret", "encrypted", "\"password\""} {
		if strings.Contains(string(raw), secret) {
			t.Fatalf("secret remained: %s", raw)
		}
	}
	if !strings.Contains(string(raw), "visible") {
		t.Fatal("unrelated metadata lost")
	}
}

func TestV2DeltaAndTerminalSnapshotShareIdentity(t *testing.T) {
	p := newEventProjector("s1", nil)
	seq := 0
	project := func(kind, data string) []NativeEnvelope {
		seq++
		return p.project([]byte(fmt.Sprintf(`{"id":"e%d","created":100,"type":"%s","data":{"sessionID":"s1","assistantMessageID":"m1","ordinal":0,%s}}`, seq, kind, data)))
	}
	project("session.text.started", `"text":""`)
	first := project("session.text.delta", `"delta":"Hello "`)
	second := project("session.text.delta", `"delta":"world"`)
	ended := project("session.text.ended", `"text":"Hello world"`)
	if first[0].Event.Type != "message.part.delta" || first[0].Event.Properties["partID"] != "m1:text:0" || second[0].Event.Properties["messageID"] != "m1" {
		t.Fatalf("invalid deltas %#v %#v", first, second)
	}
	part := object(ended[0].Event.Properties["part"])
	if part["id"] != "m1:text:0" || part["text"] != "Hello world" || ended[0].Event.OriginalType != "session.text.ended" || ended[0].Event.ID != "e4" {
		t.Fatalf("invalid terminal snapshot %#v", ended)
	}
	reasoning := project("session.reasoning.ended", `"text":"Public summary"`)
	if object(reasoning[0].Event.Properties["part"])["type"] != "reasoning" {
		t.Fatal("reasoning not mapped")
	}
	usage := project("session.step.ended", `"finish":"stop","tokens":{"input":123,"output":12},"cost":0.1`)
	if object(usage[0].Event.Properties["info"])["tokens"] == nil {
		t.Fatal("usage lost")
	}
}

func TestV2ToolLifecycleAndQuestion(t *testing.T) {
	p := newEventProjector("s1", nil)
	project := func(kind, extra string) []NativeEnvelope {
		return p.project([]byte(`{"created":100,"type":"` + kind + `","data":{"sessionID":"s1","assistantMessageID":"m1","id":"call1",` + extra + `}}`))
	}
	project("session.tool.input.started", `"name":"edit"`)
	running := project("session.tool.called", `"input":{"filePath":"app/page.tsx"}`)
	part := object(running[0].Event.Properties["part"])
	if part["id"] != "tool:call1" || part["tool"] != "edit" || object(part["state"])["status"] != "running" {
		t.Fatalf("invalid tool %#v", part)
	}
	completed := project("session.tool.success", `"content":[{"type":"text","text":"Done"}],"metadata":{"diff":"-old\n+new"}`)
	state := object(object(completed[0].Event.Properties["part"])["state"])
	if state["status"] != "completed" || state["output"] != "Done" || object(state["metadata"])["diff"] != "-old\n+new" {
		t.Fatalf("tool data lost %#v", state)
	}
	failed := project("session.tool.failed", `"error":{"type":"ExecutionError","message":"exit 1"}`)
	if object(object(failed[0].Event.Properties["part"])["state"])["status"] != "error" {
		t.Fatal("failure lost")
	}
	question := p.project([]byte(`{"type":"form.created","data":{"form":{"id":"f1","sessionID":"s1","metadata":{"kind":"question"},"fields":[{"key":"q0","type":"string","title":"Theme","description":"Which theme?","options":[{"label":"Dark","value":"dark"}]}]}}}`))
	if len(question) != 1 || question[0].Event.Type != "question.asked" || question[0].Event.Properties["channel"] != "form" {
		t.Fatalf("question not mapped %#v", question)
	}
}
