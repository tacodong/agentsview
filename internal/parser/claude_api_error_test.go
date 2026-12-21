package parser

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// Claude Code writes isApiErrorMessage on the notice it records in place of a
// model reply when a request fails. The flag, not the model name or the text,
// tells that notice apart from its other "<synthetic>" replies, such as
// "No response requested.", so only flagged records carry the api_error
// subtype. Full and incremental parses build messages separately; both keep it.
func TestClaudeAPIErrorSubtype(t *testing.T) {
	const prompt = `{"type":"user","uuid":"u1","timestamp":"2024-01-01T10:00:00Z","message":{"role":"user","content":"Summarize the open issues"}}`
	const apiError = `{"type":"assistant","uuid":"a1","parentUuid":"u1","timestamp":"2024-01-01T10:00:02Z","isApiErrorMessage":true,"error":"rate_limit","message":{"id":"msg_a1","role":"assistant","model":"<synthetic>","stop_reason":"stop_sequence","content":[{"type":"text","text":"Usage limit reached for this window."}]}}`
	const noResponse = `{"type":"assistant","uuid":"a1","parentUuid":"u1","timestamp":"2024-01-01T10:00:02Z","message":{"id":"msg_a1","role":"assistant","model":"<synthetic>","stop_reason":"stop_sequence","content":[{"type":"text","text":"No response requested."}]}}`

	for _, tc := range []struct {
		name  string
		reply string
		want  string
	}{
		{"flagged error notice", apiError, SourceSubtypeAPIError},
		{"unflagged synthetic reply", noResponse, ""},
	} {
		t.Run(tc.name+"/full", func(t *testing.T) {
			root := t.TempDir()
			path := filepath.Join(root, "project", "apierr.jsonl")
			writeSourceFile(t, path, prompt+"\n"+tc.reply+"\n")
			provider, ok := NewProvider(AgentClaude, ProviderConfig{Roots: []string{root}, Machine: "local"})
			require.True(t, ok)
			source, found, err := provider.FindSource(t.Context(), FindSourceRequest{RawSessionID: "apierr"})
			require.NoError(t, err)
			require.True(t, found)
			full, err := provider.Parse(t.Context(), ParseRequest{Source: source, Machine: "local"})
			require.NoError(t, err)
			require.Len(t, full.Results, 1)
			msgs := full.Results[0].Result.Messages
			require.Len(t, msgs, 2)
			assert.Equal(t, RoleAssistant, msgs[1].Role)
			assert.Equal(t, tc.want, msgs[1].SourceSubtype)
			assert.Empty(t, msgs[0].SourceSubtype, "the prompt is not an error")
		})

		t.Run(tc.name+"/incremental", func(t *testing.T) {
			root := t.TempDir()
			path := filepath.Join(root, "project", "apierr.jsonl")
			initial := prompt + "\n"
			writeSourceFile(t, path, initial)
			provider, ok := NewProvider(AgentClaude, ProviderConfig{Roots: []string{root}, Machine: "local"})
			require.True(t, ok)
			source, found, err := provider.FindSource(t.Context(), FindSourceRequest{RawSessionID: "apierr"})
			require.NoError(t, err)
			require.True(t, found)

			f, err := os.OpenFile(path, os.O_APPEND|os.O_WRONLY, 0o644)
			require.NoError(t, err)
			_, err = f.WriteString(tc.reply + "\n")
			require.NoError(t, err)
			require.NoError(t, f.Close())
			info, err := os.Stat(path)
			require.NoError(t, err)

			outcome, status, err := provider.ParseIncremental(t.Context(), IncrementalRequest{
				Source: source, Fingerprint: SourceFingerprint{Key: path, Size: info.Size()},
				SessionID: "apierr", Offset: int64(len(initial)), StartOrdinal: 1,
				LastEntryUUID: "u1", StoredUserMessageCount: 1,
			})
			require.NoError(t, err)
			require.Equal(t, IncrementalApplied, status)
			require.Len(t, outcome.Messages, 1)
			assert.Equal(t, tc.want, outcome.Messages[0].SourceSubtype)
		})
	}
}
