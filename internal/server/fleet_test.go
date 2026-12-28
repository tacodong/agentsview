package server

import (
	"encoding/json/v2"
	"errors"
	"net/http"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"go.kenn.io/agentsview/internal/db"
	"go.kenn.io/agentsview/internal/dbtest"
	"go.kenn.io/agentsview/internal/fleet"
	"go.kenn.io/agentsview/internal/sshremote"
)

// The Fleet page reads this route. It stays out of the OpenAPI contract, so
// it must still be served, with this machine first.
func TestFleetRoute(t *testing.T) {
	d := dbtest.OpenTestDB(t)
	ended := time.Now().Add(-5 * time.Minute).UTC().Format(time.RFC3339)
	dbtest.SeedSessionWithMessages(t, d, "codex:recent", "demo-app", []db.Message{
		{SessionID: "codex:recent", Ordinal: 0, Role: "user", Content: "Bump the version", Timestamp: ended},
	}, func(s *db.Session) {
		s.Agent = "codex"
		s.EndedAt = &ended
	})

	s := newRoutedTestServerWithStore(t, d)
	w := serveGet(t, s, "/api/v1/fleet")
	assertRecorderStatus(t, w, http.StatusOK)

	var view fleet.View
	require.NoError(t, json.Unmarshal(w.Body.Bytes(), &view))
	require.Len(t, view.Machines, 1)
	assert.True(t, view.Machines[0].Local)
	assert.Equal(t, fleet.StateOK, view.Machines[0].State)
	require.Len(t, view.Machines[0].Sessions, 1)
	assert.Equal(t, "codex:recent", view.Machines[0].Sessions[0].SessionID)
	assert.NotContains(t, w.Body.String(), "Bump the version")
}

// A fleet fetch reports remote sync's safe summary without calling itself a
// sync, and never the raw remote output.
func TestFleetFailure(t *testing.T) {
	assert.Equal(t, "host is unreachable", fleetFailure(&sshremote.CommandError{Offline: true}))
	assert.Equal(t, "remote sync failed", fleetFailure(errors.New("raw remote detail")))
}
