package attention

import (
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"go.kenn.io/agentsview/internal/db"
)

var testNow = time.Date(2026, 3, 2, 12, 0, 0, 0, time.UTC)

func ago(minutes int) time.Time { return testNow.Add(-time.Duration(minutes) * time.Minute) }

func session(agent string, status *string, opts ...func(*db.Session)) db.Session {
	s := db.Session{
		ID: agent + ":s1", Agent: agent, Project: "demo-app", Machine: "laptop",
		FirstMessage: new("Fix the flaky login test"), TerminationStatus: status,
	}
	for _, o := range opts {
		o(&s)
	}
	return s
}

func prompt(text string) db.Message { return db.Message{Role: "user", Content: text} }

func reply(text string, calls ...db.ToolCall) db.Message {
	return db.Message{Role: "assistant", Content: text, HasToolUse: len(calls) > 0, ToolCalls: calls}
}

func call(name, input string, resultLen int) db.ToolCall {
	return db.ToolCall{ToolName: name, InputJSON: input, ResultContentLength: resultLen}
}

func TestClassify(t *testing.T) {
	const askInput = `{"questions":[{"question":"Which database should the staging stack use?","header":"Database","options":[{"label":"SQLite"},{"label":"PostgreSQL"}]}]}`
	const codexAskInput = `{"questions":[{"title":"Deploy to staging now or wait for review?","options":["Deploy now","Wait"]}]}`
	apiError := reply("Usage limit reached for this window.")
	apiError.SourceSubtype = "api_error"
	hookNote := db.Message{Role: "user", Content: "Stop hook ran", IsSystem: true, SourceSubtype: "stop_hook_summary"}
	automated := func(s *db.Session) { s.IsAutomated = true }
	subagent := func(s *db.Session) { s.RelationshipType = "subagent" }

	type want struct {
		kind     Kind
		evidence Evidence
		signal   string
		detail   string
	}
	for _, tc := range []struct {
		name  string
		s     db.Session
		tail  []db.Message
		quiet int
		want  *want
	}{
		{
			name:  "API error notice ends the run",
			s:     session("claude", new("awaiting_user")),
			tail:  []db.Message{prompt("Summarize the open issues"), apiError, hookNote},
			quiet: 3,
			want:  &want{KindError, Confirmed, SignalAPIError, "Usage limit reached for this window."},
		},
		{
			name:  "a prompt after an API error clears it",
			s:     session("claude", new("")),
			tail:  []db.Message{apiError, prompt("try again")},
			quiet: 45,
		},
		{
			name:  "unanswered AskUserQuestion is a question even when long quiet",
			s:     session("claude", new("tool_call_pending")),
			tail:  []db.Message{prompt("Set up staging"), reply("Before I start:", call("AskUserQuestion", askInput, 0))},
			quiet: 90,
			want:  &want{KindQuestion, Confirmed, SignalAskUserQuestion, "Which database should the staging stack use?"},
		},
		{
			name: "answered AskUserQuestion with a later pending Bash call may await approval",
			s:    session("claude", new("tool_call_pending")),
			tail: []db.Message{
				prompt("Set up staging"),
				reply("Before I start:", call("AskUserQuestion", askInput, 12)),
				reply("Creating the database.", call("Bash", `{"command":"make db"}`, 0)),
			},
			quiet: 5,
			want:  &want{KindPending, Inferred, SignalToolCallPending, "Bash"},
		},
		{
			name: "Codex request_user_input_async in the last turn",
			s:    session("codex", new("awaiting_user")),
			tail: []db.Message{
				prompt("Ship the release"),
				reply("", call("request_user_input_async", codexAskInput, 17)),
				reply("I asked which way to go."),
			},
			quiet: 600,
			want:  &want{KindQuestion, Confirmed, SignalRequestUserInput, "Deploy to staging now or wait for review?"},
		},
		{
			name: "a question from an earlier turn was answered by the later prompt",
			s:    session("codex", new("awaiting_user")),
			tail: []db.Message{
				reply("", call("request_user_input_async", codexAskInput, 17)),
				prompt("Deploy now"),
				reply("Deployed to staging."),
			},
			quiet: 10,
			want:  &want{KindFinished, Confirmed, SignalTurnComplete, "Deployed to staging."},
		},
		{
			name:  "finished turn in an interactive session",
			s:     session("claude", new("awaiting_user")),
			tail:  []db.Message{prompt("Fix the test"), reply("The test passes now."), hookNote},
			quiet: 0,
			want:  &want{KindFinished, Confirmed, SignalTurnComplete, "The test passes now."},
		},
		{
			name:  "finished automated run has nobody to reply",
			s:     session("codex", new("awaiting_user"), automated),
			tail:  []db.Message{prompt("nightly review"), reply("No findings.")},
			quiet: 5,
		},
		{
			name:  "finished subagent has nobody to reply",
			s:     session("claude", new("awaiting_user"), subagent),
			tail:  []db.Message{prompt("search the repo"), reply("Found 3 files.")},
			quiet: 5,
		},
		{
			name:  "pending tool call just under the approval threshold is still working",
			s:     session("claude", new("tool_call_pending")),
			tail:  []db.Message{prompt("Run the tests"), reply("", call("Bash", `{}`, 0))},
			quiet: 1,
		},
		{
			name:  "pending tool call at the approval threshold",
			s:     session("claude", new("tool_call_pending")),
			tail:  []db.Message{prompt("Run the tests"), reply("", call("Bash", `{}`, 0), call("Read", `{}`, 40))},
			quiet: 2,
			want:  &want{KindPending, Inferred, SignalToolCallPending, "Bash"},
		},
		{
			name:  "pending tool call at the stall threshold",
			s:     session("claude", new("tool_call_pending")),
			tail:  []db.Message{prompt("Run the tests"), reply("", call("Bash", `{}`, 0))},
			quiet: 30,
			want:  &want{KindStalled, Inferred, SignalToolCallPending, "Bash"},
		},
		{
			name:  "automated run stalls too",
			s:     session("codex", new("tool_call_pending"), automated),
			tail:  []db.Message{prompt("nightly review"), reply("Thinking.")},
			quiet: 120,
			want:  &want{KindStalled, Inferred, SignalToolCallPending, ""},
		},
		{
			name:  "truncated transcript is not an approval prompt",
			s:     session("claude", new("truncated")),
			tail:  []db.Message{prompt("Run the tests"), reply("Running")},
			quiet: 10,
		},
		{
			name:  "truncated transcript stalls",
			s:     session("claude", new("truncated")),
			tail:  []db.Message{prompt("Run the tests"), reply("Running")},
			quiet: 45,
			want:  &want{KindStalled, Inferred, SignalTruncated, ""},
		},
		{
			name:  "unknown status ending on answered tool calls stalls",
			s:     session("claude", new("")),
			tail:  []db.Message{prompt("Run the tests"), reply("", call("Bash", `{}`, 80))},
			quiet: 45,
			want:  &want{KindStalled, Inferred, SignalToolResultLast, ""},
		},
		{
			name:  "unknown status ending on a plain reply says nothing",
			s:     session("claude", new("")),
			tail:  []db.Message{prompt("Run the tests"), reply("Done.")},
			quiet: 45,
		},
		{
			name:  "clean ending needs nothing",
			s:     session("claude", new("clean")),
			tail:  []db.Message{prompt("Write a haiku"), reply("Autumn moonlight")},
			quiet: 45,
		},
		{
			name:  "a provider without a status is never judged",
			s:     session("gemini", nil),
			tail:  []db.Message{prompt("Run the tests"), reply("", call("shell", `{}`, 0))},
			quiet: 45,
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			item, ok := Classify(tc.s, tc.tail, ago(tc.quiet), testNow)
			if tc.want == nil {
				assert.False(t, ok, "unexpected item %+v", item)
				return
			}
			require.True(t, ok)
			assert.Equal(t, tc.want.kind, item.Kind)
			assert.Equal(t, tc.want.evidence, item.Evidence)
			assert.Equal(t, tc.want.signal, item.Signal)
			assert.Equal(t, tc.want.detail, item.Detail)
			assert.Equal(t, tc.quiet, item.QuietMinutes)
			assert.Equal(t, tc.s.ID, item.SessionID)
			assert.Equal(t, "Fix the flaky login test", item.Title)
		})
	}
}

// Long question, error, and reply text is cut to a fixed number of
// characters, so a multi-byte character is never split.
func TestClassifyTruncatesDetail(t *testing.T) {
	long := ""
	for range 300 {
		long += "é"
	}
	item, ok := Classify(session("claude", new("awaiting_user")),
		[]db.Message{prompt("Explain"), reply(long)}, ago(1), testNow)
	require.True(t, ok)
	assert.Equal(t, 241, len([]rune(item.Detail)))
	assert.Equal(t, "é…", string([]rune(item.Detail)[239:]))
}
