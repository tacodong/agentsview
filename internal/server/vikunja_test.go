package server

import (
	"encoding/json/v2"
	"net/http"
	"net/http/httptest"
	"sync"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"go.kenn.io/agentsview/internal/config"
	"go.kenn.io/agentsview/internal/db"
	"go.kenn.io/agentsview/internal/dbtest"
	"go.kenn.io/agentsview/internal/vikunja"
)

// seedVikunjaSessions stores three sessions: a Claude session that posted to
// task 7, a Codex session whose script updated task 7 and commented on task
// 9, and a session that only read task 7. Session "manual" links task 7 by
// label, and session "trashed" posted to task 7 but is in the trash.
func seedVikunjaSessions(t *testing.T) *db.DB {
	t.Helper()
	d := dbtest.OpenTestDB(t)
	seed := func(id, agent, started string, calls ...db.ToolCall) {
		dbtest.SeedSessionWithMessages(t, d, id, "demo-app", []db.Message{
			{SessionID: id, Ordinal: 0, Role: "user", Content: "Work on the task", Timestamp: started},
			{SessionID: id, Ordinal: 1, Role: "assistant", Content: "Done", Timestamp: started, HasToolUse: true, ToolCalls: calls},
		}, func(s *db.Session) {
			s.Agent = agent
			s.StartedAt = &started
			s.MessageCount = 2
			s.UserMessageCount = 1
		})
	}
	seed("claude-a", "claude", "2026-03-01T10:00:00Z", db.ToolCall{
		ToolName: "mcp__vikunja__task_comments_create", Category: "Other",
		ToolUseID: "t1", InputJSON: `{"task":7,"comment":"progress"}`,
	})
	seed("codex-b", "codex", "2026-03-02T10:00:00Z", db.ToolCall{
		ToolName: "exec", Category: "Bash", ToolUseID: "t2",
		InputJSON: `await tools.mcp__vikunja__tasks_update({id: 7, done: true}); await tools.mcp__vikunja__task_comments_create({task: 9, comment: "note"})`,
	})
	seed("reader-c", "claude", "2026-03-03T10:00:00Z", db.ToolCall{
		ToolName: "mcp__vikunja__tasks_read", Category: "Other",
		ToolUseID: "t3", InputJSON: `{"task":7}`,
	})
	seed("manual", "claude", "2026-03-04T10:00:00Z")
	_, err := d.UpdateSessionLabels(t.Context(), "manual", []string{"vikunja=7", "role=reviewer"}, nil)
	require.NoError(t, err)
	seed("trashed", "claude", "2026-03-05T10:00:00Z", db.ToolCall{
		ToolName: "mcp__vikunja__task_comments_create", Category: "Other",
		ToolUseID: "t4", InputJSON: `{"task":7,"comment":"old"}`,
	})
	require.NoError(t, d.SoftDeleteSession(t.Context(), "trashed"))
	return d
}

func newVikunjaServer(t *testing.T, d *db.DB, cfg config.VikunjaConfig, titles http.Handler) *Server {
	t.Helper()
	s := newRoutedTestServerWithStore(t, d)
	s.cfg.Vikunja = cfg
	if titles != nil {
		srv := httptest.NewTLSServer(titles)
		t.Cleanup(srv.Close)
		s.cfg.Vikunja.URL = srv.URL
		s.vikunjaHTTP = srv.Client()
	}
	return s
}

func TestVikunjaLinksRoute(t *testing.T) {
	d := seedVikunjaSessions(t)
	var authMu sync.Mutex
	var auth []string
	titles := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		authMu.Lock()
		auth = append(auth, r.Header.Get("Authorization"))
		authMu.Unlock()
		switch r.URL.Path {
		case "/api/v1/tasks/7":
			_, _ = w.Write([]byte(`{"id":7,"title":"Release notes","done":false}`))
		default:
			w.WriteHeader(http.StatusNotFound)
		}
	})
	s := newVikunjaServer(t, d, config.VikunjaConfig{Token: "read-token"}, titles)
	base := s.cfg.Vikunja.URL

	w := serveGet(t, s, "/api/v1/vikunja/links?session=claude-a&session=codex-b&session=reader-c&session=manual")
	assertRecorderStatus(t, w, http.StatusOK)
	var got vikunjaLinksResponse
	require.NoError(t, json.Unmarshal(w.Body.Bytes(), &got))

	notDone := false
	assert.Equal(t, base, got.BaseURL)
	assert.True(t, got.Titles)
	assert.Equal(t, map[string][]vikunjaTask{
		"claude-a": {{TaskID: 7, Sources: []vikunja.Source{"agent"}, URL: base + "/tasks/7", Title: "Release notes", Done: &notDone}},
		"codex-b": {
			{TaskID: 7, Sources: []vikunja.Source{"agent"}, URL: base + "/tasks/7", Title: "Release notes", Done: &notDone},
			// Vikunja has no task 9 for this token: the link stays, untitled.
			{TaskID: 9, Sources: []vikunja.Source{"agent"}, URL: base + "/tasks/9"},
		},
		"manual": {{TaskID: 7, Sources: []vikunja.Source{"manual"}, URL: base + "/tasks/7", Title: "Release notes", Done: &notDone}},
	}, got.Sessions)
	assert.ElementsMatch(t, []string{"Bearer read-token", "Bearer read-token"}, auth)
	assert.NotContains(t, w.Body.String(), "read-token")
}

func TestVikunjaLinksRouteWithoutToken(t *testing.T) {
	d := seedVikunjaSessions(t)
	s := newVikunjaServer(t, d, config.VikunjaConfig{URL: "https://tasks.example.test/"}, nil)

	w := serveGet(t, s, "/api/v1/vikunja/links?session=claude-a")
	assertRecorderStatus(t, w, http.StatusOK)
	var got vikunjaLinksResponse
	require.NoError(t, json.Unmarshal(w.Body.Bytes(), &got))
	assert.Equal(t, vikunjaLinksResponse{
		BaseURL: "https://tasks.example.test",
		Sessions: map[string][]vikunjaTask{
			"claude-a": {{TaskID: 7, Sources: []vikunja.Source{"agent"}, URL: "https://tasks.example.test/tasks/7"}},
		},
	}, got)
}

func TestVikunjaLinksRouteBoundsSessions(t *testing.T) {
	s := newVikunjaServer(t, dbtest.OpenTestDB(t), config.VikunjaConfig{}, nil)
	path := "/api/v1/vikunja/links?session=x"
	for range maxLinkSessions {
		path += "&session=x"
	}
	assertRecorderStatus(t, serveGet(t, s, path), http.StatusBadRequest)
}

func TestVikunjaTaskSessionsRoute(t *testing.T) {
	d := seedVikunjaSessions(t)
	s := newVikunjaServer(t, d, config.VikunjaConfig{URL: "https://tasks.example.test"}, nil)

	w := serveGet(t, s, "/api/v1/vikunja/tasks/7/sessions")
	assertRecorderStatus(t, w, http.StatusOK)
	var got vikunjaTaskSessionsResponse
	require.NoError(t, json.Unmarshal(w.Body.Bytes(), &got))

	assert.Equal(t, vikunjaTask{TaskID: 7, URL: "https://tasks.example.test/tasks/7"}, got.Task)
	type row struct {
		id      string
		agent   string
		sources []vikunja.Source
	}
	var rows []row
	for _, sess := range got.Sessions {
		rows = append(rows, row{sess.ID, sess.Agent, sess.Sources})
	}
	// Newest first; the reader and the trashed session are left out.
	assert.Equal(t, []row{
		{"manual", "claude", []vikunja.Source{"manual"}},
		{"codex-b", "codex", []vikunja.Source{"agent"}},
		{"claude-a", "claude", []vikunja.Source{"agent"}},
	}, rows)
	assert.False(t, got.Truncated)

	assertRecorderStatus(t, serveGet(t, s, "/api/v1/vikunja/tasks/0/sessions"), http.StatusBadRequest)
	assertRecorderStatus(t, serveGet(t, s, "/api/v1/vikunja/tasks/abc/sessions"), http.StatusBadRequest)
}
