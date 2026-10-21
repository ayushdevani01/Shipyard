package agents

import "testing"

func TestMapJSONLinePlainText(t *testing.T) {
	t.Parallel()

	got := mapJSONLine("npm install done")
	if got.Type != EventBuildLog || got.Text != "npm install done" {
		t.Fatalf("got %+v", got)
	}
}

func TestMapJSONLineEmpty(t *testing.T) {
	t.Parallel()

	got := mapJSONLine("   ")
	if got.Type != EventBuildLog || got.Text != "" {
		t.Fatalf("got %+v", got)
	}
}

func TestMapJSONLineCodexAgentMessageItem(t *testing.T) {
	t.Parallel()

	line := `{"type":"item.completed","item":{"id":"item_3","type":"agent_message","text":"Repo contains docs and sdk."}}`
	got := mapJSONLine(line)
	if got.Type != EventAgentThinking || got.Text != "Repo contains docs and sdk." {
		t.Fatalf("got %+v", got)
	}
}

func TestMapJSONLineCodexError(t *testing.T) {
	t.Parallel()

	line := `{"type":"error","message":"rate limited"}`
	got := mapJSONLine(line)
	if got.Type != EventError || got.Text != "rate limited" {
		t.Fatalf("got %+v", got)
	}
}

func TestMapJSONLineCodexTurnFailed(t *testing.T) {
	t.Parallel()

	line := `{"type":"turn.failed","error":{"message":"sandbox denied"}}`
	got := mapJSONLine(line)
	if got.Type != EventError || got.Text != "sandbox denied" {
		t.Fatalf("got %+v", got)
	}
}

func TestMapJSONLineCodexCommandExecution(t *testing.T) {
	t.Parallel()

	line := `{"type":"item.completed","item":{"type":"command_execution","command":"bash -lc ls","aggregated_output":"README.md\n"}}`
	got := mapJSONLine(line)
	if got.Type != EventBuildLog {
		t.Fatalf("type = %q, want build_log", got.Type)
	}
	if got.Text == "" || got.Text == line {
		t.Fatalf("expected extracted command output, got %q", got.Text)
	}
}

func TestMapJSONLineClaudeResult(t *testing.T) {
	t.Parallel()

	line := `{"type":"result","subtype":"success","is_error":false,"result":"Built the todo app."}`
	got := mapJSONLine(line)
	if got.Type != EventBuildLog || got.Text != "Built the todo app." {
		t.Fatalf("got %+v", got)
	}
}

func TestMapJSONLineClaudeIsError(t *testing.T) {
	t.Parallel()

	line := `{"type":"result","is_error":true,"result":"permission denied"}`
	got := mapJSONLine(line)
	if got.Type != EventError || got.Text != "permission denied" {
		t.Fatalf("got %+v", got)
	}
}

func TestMapJSONLineNestedContentArray(t *testing.T) {
	t.Parallel()

	line := `{"type":"message","message":{"content":[{"type":"text","text":"Thinking about layout"},{"type":"text","text":" next"}]}}`
	got := mapJSONLine(line)
	if got.Text != "Thinking about layout next" {
		t.Fatalf("text = %q", got.Text)
	}
	if got.Type != EventAgentThinking {
		t.Fatalf("type = %q, want agent_thinking", got.Type)
	}
}

func TestMapJSONLineOpenCodeFields(t *testing.T) {
	t.Parallel()

	cases := []struct {
		line string
		typ  EventType
		text string
	}{
		{`{"type":"message","message":"planning routes"}`, EventAgentThinking, "planning routes"},
		{`{"text":"compiled successfully"}`, EventBuildLog, "compiled successfully"},
		{`{"content":"wrote app/page.tsx"}`, EventBuildLog, "wrote app/page.tsx"},
		{`{"type":"agent_message","content":"done"}`, EventAgentThinking, "done"},
	}
	for _, tc := range cases {
		got := mapJSONLine(tc.line)
		if got.Type != tc.typ || got.Text != tc.text {
			t.Fatalf("mapJSONLine(%s) = %+v, want type=%s text=%q", tc.line, got, tc.typ, tc.text)
		}
	}
}

func TestMapJSONLineTopLevelErrorString(t *testing.T) {
	t.Parallel()

	got := mapJSONLine(`{"error":"boom"}`)
	if got.Type != EventError || got.Text != "boom" {
		t.Fatalf("got %+v", got)
	}
}
