package fleet

import (
	"encoding/json/v2"
	"maps"
	"reflect"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"go.kenn.io/agentsview/internal/attention"
	"go.kenn.io/agentsview/internal/db"
	"go.kenn.io/agentsview/internal/dbtest"
)

var testNow = time.Date(2026, 3, 2, 12, 0, 0, 0, time.UTC)

func ago(minutes int) string {
	return testNow.Add(-time.Duration(minutes) * time.Minute).Format(time.RFC3339)
}

// The payload that crosses machines is exactly these fields. Each is an
// identifier, an enumerated value, a time or a count. A new field must be
// added here on purpose, after checking that it carries no transcript text.
func TestSessionPayloadFieldSet(t *testing.T) {
	allowed := []string{
		"agent", "attention", "automated", "evidence", "git_branch",
		"has_token_data", "last_activity", "machine", "message_count",
		"peak_context_tokens", "project", "session_id", "signal",
		"started_at", "status", "total_output_tokens", "user_message_count",
	}
	var keys []string
	typ := reflect.TypeFor[Session]()
	for field := range typ.Fields() {
		name, _, _ := strings.Cut(field.Tag.Get("json"), ",")
		require.NotEmpty(t, name, "field %s needs an explicit JSON name", field.Name)
		keys = append(keys, name)
	}
	slices.Sort(keys)
	assert.Equal(t, allowed, keys)

	snapKeys := slices.Sorted(maps.Keys(jsonObject(t, Snapshot{})))
	assert.Equal(t, []string{"generated_at", "sessions", "truncated", "window_hours"}, snapKeys)
}

// A snapshot built from a real archive carries none of the transcript: no
// prompt, reply, question, tool input or output, title or working directory.
func TestCollectSendsNoTranscriptText(t *testing.T) {
	d := dbtest.OpenTestDB(t)
	const (
		promptText   = "synthetic-prompt-text-7f3a"
		questionText = "synthetic-question-text-91c2"
		toolInput    = "synthetic-tool-input-4d8e"
		toolOutput   = "synthetic-tool-output-b6a0"
		nameText     = "synthetic-session-name-2e5f"
		cwdText      = "/synthetic/workspace/cwd-path-8a1b"
	)
	ended := ago(5)
	msgs := []db.Message{
		{Ordinal: 0, Role: "user", Content: promptText, Timestamp: ended},
		{Ordinal: 1, Role: "assistant", Content: "Checking.", Timestamp: ended, HasToolUse: true,
			ToolCalls: []db.ToolCall{{
				ToolName: "Bash", Category: "Bash", ToolUseID: "toolu_1",
				InputJSON: `{"command":"` + toolInput + `"}`,
			}}},
		{Ordinal: 2, Role: "user", Content: toolOutput, Timestamp: ended},
		{Ordinal: 3, Role: "assistant", Content: "", Timestamp: ended, HasToolUse: true,
			ToolCalls: []db.ToolCall{{
				ToolName: "AskUserQuestion", Category: "Other", ToolUseID: "toolu_2",
				InputJSON: `{"questions":[{"question":"` + questionText + `"}]}`,
			}}},
	}
	for i := range msgs {
		msgs[i].SessionID = "claude-session"
		for j := range msgs[i].ToolCalls {
			msgs[i].ToolCalls[j].SessionID = "claude-session"
		}
	}
	dbtest.SeedSessionWithMessages(t, d, "claude-session", "demo-app", msgs, func(s *db.Session) {
		s.Agent = "claude"
		s.Machine = "devbox"
		s.GitBranch = "feature/demo"
		s.Cwd = cwdText
		s.StartedAt = new(ago(30))
		s.EndedAt = new(ended)
		s.TerminationStatus = new("tool_call_pending")
		s.FirstMessage = new(promptText)
		s.DisplayName = new(nameText)
		s.MessageCount = len(msgs)
		s.UserMessageCount = 2
		s.TotalOutputTokens = 1200
		s.HasTotalOutputTokens = true
		s.PeakContextTokens = 45000
		s.HasPeakContextTokens = true
	})

	snap, err := Collect(t.Context(), d, testNow)
	require.NoError(t, err)
	require.Len(t, snap.Sessions, 1)

	got := snap.Sessions[0]
	assert.Equal(t, Session{
		SessionID:         "claude-session",
		Agent:             "claude",
		Project:           "demo-app",
		Machine:           "devbox",
		GitBranch:         "feature/demo",
		Status:            StatusIdle,
		Attention:         attention.KindQuestion,
		Evidence:          attention.Confirmed,
		Signal:            attention.SignalAskUserQuestion,
		StartedAt:         ago(30),
		LastActivity:      ended,
		MessageCount:      4,
		UserMessageCount:  2,
		TotalOutputTokens: 1200,
		PeakContextTokens: 45000,
		HasTokenData:      true,
	}, got)

	payload, err := json.Marshal(snap)
	require.NoError(t, err)
	for _, secret := range []string{promptText, questionText, toolInput, toolOutput, nameText, cwdText} {
		assert.NotContains(t, string(payload), secret)
	}
}

// Collect leaves out subagents and sessions older than the window.
func TestCollectScope(t *testing.T) {
	d := dbtest.OpenTestDB(t)
	seed := func(id string, endedMinutesAgo int, opts ...func(*db.Session)) {
		t.Helper()
		opts = append(opts, func(s *db.Session) {
			s.Agent = "codex"
			s.StartedAt = new(ago(endedMinutesAgo + 5))
			s.EndedAt = new(ago(endedMinutesAgo))
		})
		dbtest.SeedSessionWithMessages(t, d, id, "demo-app", []db.Message{
			{SessionID: id, Ordinal: 0, Role: "user", Content: "Run it", Timestamp: ago(endedMinutesAgo)},
		}, opts...)
	}
	seed("recent", 30)
	seed("old", 3*24*60)
	seed("child", 1, func(s *db.Session) {
		s.ParentSessionID = new("recent")
		s.RelationshipType = "subagent"
	})

	snap, err := Collect(t.Context(), d, testNow)
	require.NoError(t, err)
	var ids []string
	for _, s := range snap.Sessions {
		ids = append(ids, s.SessionID)
	}
	assert.Equal(t, []string{"recent"}, ids)
	assert.Equal(t, 48, snap.WindowHours)
	assert.Equal(t, "2026-03-02T12:00:00Z", snap.GeneratedAt)
}

func TestStatusOf(t *testing.T) {
	tests := []struct {
		name        string
		termination string
		quiet       time.Duration
		want        Status
	}{
		{"fresh", "", 30 * time.Second, StatusWorking},
		{"fresh pending tool", "tool_call_pending", 30 * time.Second, StatusWorking},
		{"turn finished recently", "awaiting_user", 5 * time.Minute, StatusWaiting},
		{"turn finished just now", "awaiting_user", 10 * time.Second, StatusWaiting},
		{"idle", "", 5 * time.Minute, StatusIdle},
		{"turn finished long ago", "awaiting_user", 2 * time.Hour, StatusQuiet},
		{"clean and quiet", "clean", 30 * time.Minute, StatusQuiet},
		{"unfinished and quiet", "tool_call_pending", 30 * time.Minute, StatusStale},
		{"truncated and quiet", "truncated", 30 * time.Minute, StatusStale},
		{"unfinished for hours", "tool_call_pending", 3 * time.Hour, StatusUnclean},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			var term *string
			if tt.termination != "" {
				term = new(tt.termination)
			}
			assert.Equal(t, tt.want, StatusOf(term, testNow.Add(-tt.quiet), testNow))
		})
	}
}

func jsonObject(t *testing.T, v any) map[string]any {
	t.Helper()
	data, err := json.Marshal(v)
	require.NoError(t, err)
	var out map[string]any
	require.NoError(t, json.Unmarshal(data, &out))
	return out
}
