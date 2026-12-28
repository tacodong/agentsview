package server

import (
	"encoding/json/v2"
	"net/http"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"go.kenn.io/agentsview/internal/attention"
	"go.kenn.io/agentsview/internal/db"
	"go.kenn.io/agentsview/internal/dbtest"
)

// The Needs Attention view reads its list from this route. It stays out of
// the OpenAPI contract, so it must still be served.
func TestAttentionRoute(t *testing.T) {
	d := dbtest.OpenTestDB(t)
	ended := time.Now().Add(-10 * time.Minute).UTC().Format(time.RFC3339)
	dbtest.SeedSessionWithMessages(t, d, "codex:waiting", "demo-app", []db.Message{
		{SessionID: "codex:waiting", Ordinal: 0, Role: "user", Content: "Bump the version", Timestamp: ended},
		{SessionID: "codex:waiting", Ordinal: 1, Role: "assistant", Content: "Bumped to 1.2.0.", Timestamp: ended},
	}, func(s *db.Session) {
		s.Agent = "codex"
		s.EndedAt = &ended
		s.TerminationStatus = new("awaiting_user")
		s.MessageCount = 2
		s.UserMessageCount = 1
	})

	s := newRoutedTestServerWithStore(t, d)
	w := serveGet(t, s, "/api/v1/attention")
	assertRecorderStatus(t, w, http.StatusOK)

	var report attention.Report
	require.NoError(t, json.Unmarshal(w.Body.Bytes(), &report))
	require.Len(t, report.Items, 1)
	assert.Equal(t, "codex:waiting", report.Items[0].SessionID)
	assert.Equal(t, attention.KindFinished, report.Items[0].Kind)
	assert.Equal(t, attention.Confirmed, report.Items[0].Evidence)
	assert.Equal(t, "Bumped to 1.2.0.", report.Items[0].Detail)
}
