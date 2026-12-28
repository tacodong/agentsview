package attention

import (
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"go.kenn.io/agentsview/internal/db"
	"go.kenn.io/agentsview/internal/dbtest"
)

// Collect reads recent sessions from the archive, leaves out subagents and
// sessions older than the window, counts a working subagent as its parent's
// activity, and lists the most urgent kinds first.
func TestCollect(t *testing.T) {
	d := dbtest.OpenTestDB(t)
	ts := func(minutes int) string { return ago(minutes).Format(time.RFC3339) }
	seed := func(id, status string, endedMinutesAgo int, msgs []db.Message, opts ...func(*db.Session)) {
		t.Helper()
		for i := range msgs {
			msgs[i].SessionID = id
			msgs[i].Ordinal = i
			msgs[i].Timestamp = ts(endedMinutesAgo)
			for j := range msgs[i].ToolCalls {
				msgs[i].ToolCalls[j].SessionID = id
			}
		}
		opts = append(opts, func(s *db.Session) {
			s.Agent = "claude"
			s.StartedAt = new(ts(endedMinutesAgo + 5))
			s.EndedAt = new(ts(endedMinutesAgo))
			s.TerminationStatus = new(status)
			s.MessageCount = len(msgs)
			s.UserMessageCount = 1
			s.FirstMessage = new(msgs[0].Content)
		})
		dbtest.SeedSessionWithMessages(t, d, id, "demo-app", msgs, opts...)
	}
	apiError := reply("Request failed: the API is unreachable.")
	apiError.SourceSubtype = "api_error"

	seed("finished", "awaiting_user", 10, []db.Message{prompt("Fix the test"), reply("Fixed.")})
	seed("errored", "awaiting_user", 20, []db.Message{prompt("Summarize issues"), apiError})
	seed("stalled", "tool_call_pending", 45, []db.Message{prompt("Run the build"), reply("", call("Bash", `{}`, 0))})
	seed("old-finished", "awaiting_user", 3*24*60, []db.Message{prompt("Rename the module"), reply("Renamed.")})
	// The parent waits on a Task call while its subagent keeps writing.
	seed("parent", "tool_call_pending", 45, []db.Message{prompt("Audit the repo"), reply("", call("Task", `{}`, 0))})
	seed("worker", "tool_call_pending", 1, []db.Message{prompt("Audit package a"), reply("", call("Read", `{}`, 0))},
		func(s *db.Session) {
			s.ParentSessionID = new("parent")
			s.RelationshipType = "subagent"
		})
	// A stalled subagent shows through its parent, never on its own.
	seed("stalled-worker", "tool_call_pending", 60, []db.Message{prompt("Audit package b"), reply("", call("Grep", `{}`, 0))},
		func(s *db.Session) {
			s.ParentSessionID = new("finished")
			s.RelationshipType = "subagent"
		})

	report, err := Collect(t.Context(), d, testNow)
	require.NoError(t, err)

	var got []string
	for _, item := range report.Items {
		got = append(got, item.SessionID+"="+string(item.Kind))
	}
	assert.Equal(t, []string{"errored=error", "stalled=stalled", "finished=finished"}, got)
	assert.False(t, report.Truncated)
	assert.Equal(t, 48, report.WindowHours)
	assert.Equal(t, "2026-03-02T12:00:00Z", report.GeneratedAt)
	require.Len(t, report.Items, 3)
	assert.Equal(t, 45, report.Items[1].QuietMinutes)
	assert.Equal(t, "Run the build", report.Items[1].Title)
}
