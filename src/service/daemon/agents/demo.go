package agents

import (
	"encoding/json"
	"time"

	"github.com/ayushdevani01/shipyard/src/service/daemon/opencode"
	"github.com/google/uuid"
)

func demoOpenCodeSteps(model, prompt string) []Event {
	session := "demo-" + uuid.NewString()
	message := "msg-" + uuid.NewString()
	now := time.Now().UnixMilli()
	var events []Event
	add := func(kind string, props map[string]any) {
		raw, _ := json.Marshal(opencode.NativeEnvelope{Schema: opencode.EventSchema, Provider: "opencode", SessionID: session, Demo: true, Event: opencode.CanonicalEvent{Type: kind, Properties: props}})
		events = append(events, Event{Type: EventAgentEvent, Text: string(raw)})
	}
	part := func(id, kind string, fields map[string]any) {
		value := map[string]any{"id": id, "sessionID": session, "messageID": message, "type": kind}
		for key, valueField := range fields {
			value[key] = valueField
		}
		add("message.part.updated", map[string]any{"part": value})
	}
	add("message.updated", map[string]any{"info": map[string]any{"id": message, "sessionID": session, "role": "assistant", "modelID": model, "providerID": "demo", "time": map[string]any{"created": now}}})
	add("todo.updated", map[string]any{"sessionID": session, "todos": []map[string]any{{"id": "inspect", "content": "Inspect the starter (simulated)", "status": "in_progress", "priority": "high"}, {"id": "edit", "content": "Show a sample change (no files changed)", "status": "pending", "priority": "medium"}, {"id": "verify", "content": "Show sample verification output", "status": "pending", "priority": "medium"}}})
	part("reasoning", "reasoning", map[string]any{"text": "Demo activity summary: inspect the starter, propose an interface change, and check the result. This is simulated UI data, not a live agent's private reasoning.", "time": map[string]any{"start": now, "end": now + 100}})
	part("read", "tool", map[string]any{"tool": "read", "callID": "demo-read", "state": map[string]any{"status": "running", "input": map[string]any{"filePath": "app/page.tsx"}, "title": "Read app/page.tsx (demo)", "time": map[string]any{"start": now}}})
	part("read", "tool", map[string]any{"tool": "read", "callID": "demo-read", "state": map[string]any{"status": "completed", "input": map[string]any{"filePath": "app/page.tsx"}, "title": "Read app/page.tsx (demo)", "output": "// Example only — the real workspace was not read by a model.\nexport default function Page() {\n  return <main>Welcome to Shipyard</main>\n}", "time": map[string]any{"start": now, "end": now + 200}}})
	before := "export default function Page() {\n  return <main>Welcome to Shipyard</main>\n}\n"
	after := "export default function Page() {\n  return <main className=\"mx-auto max-w-5xl\">Build something great</main>\n}\n"
	part("edit", "tool", map[string]any{"tool": "edit", "callID": "demo-edit", "state": map[string]any{"status": "completed", "input": map[string]any{"filePath": "app/page.tsx", "oldString": "Welcome to Shipyard", "newString": "Build something great"}, "title": "Example edit — no file changed", "output": "Simulated edit for testing the diff component. No changes were written.", "metadata": map[string]any{"diff": "--- a/app/page.tsx\n+++ b/app/page.tsx\n@@ -1,3 +1,3 @@\n export default function Page() {\n-  return <main>Welcome to Shipyard</main>\n+  return <main className=\"mx-auto max-w-5xl\">Build something great</main>\n }", "filediff": map[string]any{"file": "app/page.tsx", "before": before, "after": after, "additions": 1, "deletions": 1}}, "time": map[string]any{"start": now + 200, "end": now + 400}}})
	part("bash", "tool", map[string]any{"tool": "bash", "callID": "demo-bash", "state": map[string]any{"status": "completed", "input": map[string]any{"command": "npm run build", "description": "Sample verification (not executed)"}, "title": "Simulated build output", "output": "> next build\n✓ Sample compilation successful\nDemo output only — no build command was executed.", "metadata": map[string]any{"exit": 0}, "time": map[string]any{"start": now + 400, "end": now + 600}}})
	add("todo.updated", map[string]any{"sessionID": session, "todos": []map[string]any{{"id": "inspect", "content": "Inspect the starter (simulated)", "status": "completed", "priority": "high"}, {"id": "edit", "content": "Show a sample change (no files changed)", "status": "completed", "priority": "medium"}, {"id": "verify", "content": "Show sample verification output", "status": "completed", "priority": "medium"}}})
	part("answer", "text", map[string]any{"text": ""})
	text := "Demo reply: I received **“" + promptSnippet(prompt) + "”**.\n\nThis turn demonstrates OpenCode-style tasks, tool calls, a code diff, and streaming output in the new interface.\n\n- The preview is a real Next.js application.\n- These agent events are **simulated**.\n- No files were changed, no build ran, and no model credits were spent.\n\nYou can open and edit real project files in the editor, attach context, or select an element from the preview."
	add("message.part.delta", map[string]any{"sessionID": session, "messageID": message, "partID": "answer", "field": "text", "delta": text, "partType": "text"})
	part("answer", "text", map[string]any{"text": text, "time": map[string]any{"end": now + 700}})
	add("message.updated", map[string]any{"info": map[string]any{"id": message, "sessionID": session, "role": "assistant", "modelID": model, "providerID": "demo", "finish": "stop", "tokens": map[string]any{"input": 1200, "output": 420, "reasoning": 120, "cache": map[string]any{"read": 0, "write": 0}}, "cost": 0, "demo": true, "time": map[string]any{"created": now, "completed": now + 700}}})
	return events
}
