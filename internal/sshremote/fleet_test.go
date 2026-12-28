package sshremote

import (
	"bytes"
	"database/sql"
	"encoding/json/v2"
	"errors"
	"path/filepath"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"go.kenn.io/agentsview/internal/db"
	"go.kenn.io/agentsview/internal/dbtest"
	"go.kenn.io/agentsview/internal/fleet"
	"go.kenn.io/agentsview/internal/remotesync"
)

// The fleet operation answers with the machine's metadata-only snapshot,
// read from its archive without writing to it.
func TestServeFleet(t *testing.T) {
	cfg, _ := serveTestConfig(t)
	cfg.DBPath = filepath.Join(t.TempDir(), "sessions.db")
	d := dbtest.OpenTestDBAt(t, cfg.DBPath)
	ended := time.Now().Add(-5 * time.Minute).UTC().Format(time.RFC3339)
	dbtest.SeedSessionWithMessages(t, d, "codex:recent", "demo-app", []db.Message{
		{SessionID: "codex:recent", Ordinal: 0, Role: "user", Content: "synthetic prompt", Timestamp: ended},
	}, func(s *db.Session) {
		s.Agent = "codex"
		s.EndedAt = &ended
		s.FirstMessage = new("synthetic prompt")
	})
	var out bytes.Buffer

	err := Serve(t.Context(), OpFleet, cfg,
		encodeServeRequest(t, serveRequest{ProtocolVersion: remotesync.ProtocolVersion}), &out)

	require.NoError(t, err)
	body := decodeServeResponse(t, &out)
	assert.NotContains(t, string(body), "synthetic prompt")
	var snap fleet.Snapshot
	require.NoError(t, json.Unmarshal(body, &snap))
	require.Len(t, snap.Sessions, 1)
	assert.Equal(t, "codex:recent", snap.Sessions[0].SessionID)
	assert.Equal(t, fleet.StatusIdle, snap.Sessions[0].Status)
}

// A machine without an archive reports no sessions and creates none.
func TestServeFleetWithoutADatabase(t *testing.T) {
	cfg, _ := serveTestConfig(t)
	cfg.DBPath = filepath.Join(t.TempDir(), "sessions.db")
	var out bytes.Buffer

	err := Serve(t.Context(), OpFleet, cfg,
		encodeServeRequest(t, serveRequest{ProtocolVersion: remotesync.ProtocolVersion}), &out)

	require.NoError(t, err)
	var snap fleet.Snapshot
	require.NoError(t, json.Unmarshal(decodeServeResponse(t, &out), &snap))
	assert.Empty(t, snap.Sessions)
	assert.NoFileExists(t, cfg.DBPath)
}

// A collector that sends a newer agentsview than the one writing this
// archive gets a clear upgrade message instead of a schema detail.
func TestServeFleetOlderArchive(t *testing.T) {
	cfg, _ := serveTestConfig(t)
	cfg.DBPath = filepath.Join(t.TempDir(), "sessions.db")
	require.NoError(t, dbtest.OpenTestDBAt(t, cfg.DBPath).Close())
	// Simulate an archive written before a sessions column existed.
	conn, err := sql.Open("sqlite3", cfg.DBPath)
	require.NoError(t, err)
	t.Cleanup(func() { _ = conn.Close() })
	_, err = conn.ExecContext(t.Context(), `ALTER TABLE sessions DROP COLUMN grok_legacy_turns`)
	require.NoError(t, err)
	require.NoError(t, conn.Close())
	var out bytes.Buffer

	err = Serve(t.Context(), OpFleet, cfg,
		encodeServeRequest(t, serveRequest{ProtocolVersion: remotesync.ProtocolVersion}), &out)

	serveErr, ok := errors.AsType[*ServeError](err)
	require.True(t, ok, "error %v is not a ServeError", err)
	assert.Equal(t, CodeUnsupported, serveErr.Code)
	assert.Contains(t, serveErr.Message, "upgrade it here")
}
