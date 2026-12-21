package sessionmaterialize

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"go.kenn.io/agentsview/internal/config"
	"go.kenn.io/agentsview/internal/db"
	"go.kenn.io/agentsview/internal/parser"
)

func TestCodexCompactionLimit(t *testing.T) {
	home := t.TempDir()
	t.Setenv("CODEX_HOME", home)
	root := filepath.Join(home, "sessions")
	cfg := config.Config{InstallationID: "demo", AgentDirs: map[parser.AgentType][]string{parser.AgentCodex: {root}}}
	path := filepath.Join(root, "rollout-11111111-1111-4111-8111-111111111111.jsonl")
	session := &db.Session{ID: "codex:demo", Agent: "codex", Machine: "demo", FilePath: &path}
	read := func() int64 { return CodexCompactionLimit(t.Context(), cfg, session) }
	settings := filepath.Join(home, "config.toml")
	assert.Zero(t, read())
	for _, tc := range []struct {
		raw  string
		want int64
	}{
		{"model_auto_compact_token_limit=12000", 12000},
		{"model_auto_compact_token_limit=-1", 0},
		{"model_context_window=128000", 0},
		{"model_auto_compact_token_limit='bad'", 0},
		{"profile='small'\nmodel_auto_compact_token_limit=30000\n[profiles.small]\nmodel_auto_compact_token_limit=9000", 9000},
	} {
		require.NoError(t, os.WriteFile(settings, []byte(tc.raw), 0600))
		assert.Equal(t, tc.want, read())
	}
	session.Machine = "other"
	assert.Zero(t, read())
	session.Machine = "demo"
	session.ID = "remote~codex:demo"
	assert.Zero(t, read())
	session.ID = "codex:demo"
	path = filepath.Join(t.TempDir(), filepath.Base(path))
	assert.Zero(t, read())
}
