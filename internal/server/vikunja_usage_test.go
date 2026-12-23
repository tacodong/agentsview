package server

import (
	"encoding/json/jsontext"
	"encoding/json/v2"
	"net/http"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"go.kenn.io/agentsview/internal/config"
	"go.kenn.io/agentsview/internal/db"
	"go.kenn.io/agentsview/internal/dbtest"
)

func TestVikunjaUsageRoute(t *testing.T) {
	d := dbtest.OpenTestDB(t)
	seed := func(id, day, parent, relationship, usage string, calls ...db.ToolCall) {
		at := day + "T10:00:00Z"
		dbtest.SeedSessionWithMessages(t, d, id, "demo-app", []db.Message{
			{SessionID: id, Ordinal: 0, Role: "user", Content: "Work", Timestamp: at},
			{
				SessionID: id, Ordinal: 1, Role: "assistant", Content: "Done", Timestamp: at,
				Model: "claude-sonnet-4-20250514", TokenUsage: jsontext.Value(usage),
				HasToolUse: len(calls) > 0, ToolCalls: calls,
			},
		}, func(s *db.Session) {
			s.Agent = "claude"
			s.StartedAt = &at
			s.EndedAt = &at
			s.MessageCount = 2
			s.UserMessageCount = 2
			if parent != "" {
				s.ParentSessionID = &parent
				s.RelationshipType = relationship
			}
		})
	}
	comment := func(useID, input string) db.ToolCall {
		return db.ToolCall{
			ToolName: "mcp__vikunja__task_comments_create", Category: "Other",
			ToolUseID: useID, InputJSON: input,
		}
	}
	const usage = `{"input_tokens":100,"output_tokens":10,"cache_creation_input_tokens":100,"cache_read_input_tokens":800}`
	// Session "lead" worked on tasks 7 and 9, and its subagent on 7 too.
	seed("lead", "2026-03-01", "", "", usage,
		comment("t1", `{"task":7,"comment":"a"}`), comment("t2", `{"task":9,"comment":"b"}`))
	seed("helper", "2026-03-01", "lead", "subagent",
		`{"input_tokens":1000,"output_tokens":5,"cache_read_input_tokens":0,"cache_creation_input_tokens":0}`,
		comment("t3", `{"task":7,"comment":"c"}`))
	// A fork of a subagent is still delegated work; a person's fork is not.
	seed("helper-fork", "2026-03-01", "helper", "fork", usage)
	seed("own-fork", "2026-03-01", "lead", "fork", usage)
	seed("unlinked", "2026-03-01", "", "", usage)
	seed("later", "2026-03-09", "", "", usage, comment("t4", `{"task":7,"comment":"d"}`))

	s := newVikunjaServer(t, d, config.VikunjaConfig{URL: "https://tasks.example.test"}, nil)
	get := func(query string) vikunjaUsageResponse {
		w := serveGet(t, s, "/api/v1/vikunja/usage?timezone=UTC&"+query)
		assertRecorderStatus(t, w, http.StatusOK)
		var got vikunjaUsageResponse
		require.NoError(t, json.Unmarshal(w.Body.Bytes(), &got))
		for i := range got.Tasks {
			assert.Positive(t, got.Tasks[i].Cost.Microdollars)
			got.Tasks[i].Cost.Microdollars = 0
		}
		return got
	}

	got := get("from=2026-03-01&to=2026-03-02")
	assert.Equal(t, 5, got.Sessions)
	assert.Equal(t, 3, got.LinkedSessions)
	row := func(id int64, url string) vikunjaTaskUsage {
		return vikunjaTaskUsage{
			vikunjaTask: vikunjaTask{TaskID: id, URL: url}, Sessions: 3,
			InputTokens: 1200, OutputTokens: 25, CacheCreationTokens: 200, CacheReadTokens: 1600,
		}
	}
	assert.Equal(t, []vikunjaTaskUsage{
		row(7, "https://tasks.example.test/tasks/7"),
		row(9, "https://tasks.example.test/tasks/9"),
	}, got.Tasks)

	later := get("from=2026-03-09&to=2026-03-09")
	require.Len(t, later.Tasks, 1)
	assert.Equal(t, int64(7), later.Tasks[0].TaskID)
	assert.Equal(t, 1, later.Tasks[0].Sessions)

	assert.Empty(t, get("from=2026-03-01&to=2026-03-02&project=other").Tasks)
	assertRecorderStatus(t, serveGet(t, s, "/api/v1/vikunja/usage?from=yesterday"), http.StatusBadRequest)
}
