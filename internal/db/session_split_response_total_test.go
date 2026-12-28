package db

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// A ranged incremental replacement re-parses a Claude response from its
// open run onward. Rows before the run can already hold the same response,
// and the replaced rows can repeat it after a tool_result; the session total
// must still count the response once, at its largest output.
func TestReplaceSessionIncrementalCountsSplitResponseOnce(t *testing.T) {
	assistant := func(ordinal int, messageID string, output int) Message {
		return Message{
			SessionID: "split", Ordinal: ordinal, Role: "assistant",
			Content: "Synthetic", Model: "claude-sonnet-4-6",
			TokenUsage:      []byte(`{"input_tokens":1,"output_tokens":1}`),
			OutputTokens:    output,
			HasOutputTokens: true,
			ClaudeMessageID: messageID, ClaudeRequestID: "req_" + messageID,
		}
	}
	result := func(ordinal int) Message {
		return Message{
			SessionID: "split", Ordinal: ordinal, Role: "user",
			Content: "Synthetic", SourceSubtype: "tool_result",
		}
	}
	for _, tc := range []struct {
		name         string
		storedTail   int
		replacedTail int
	}{
		// The re-parsed run repeats the response after a tool_result.
		{name: "repeated after tool result", storedTail: 460, replacedTail: 460},
		// The earlier rows hold a larger snapshot than the replaced run.
		{name: "earlier snapshot larger", storedTail: 100, replacedTail: 120},
	} {
		t.Run(tc.name, func(t *testing.T) {
			d := testDB(t)
			ctx := t.Context()
			require.NoError(t, d.UpsertSession(ctx, Session{
				ID: "split", Project: "sample", Machine: "local", Agent: "claude",
				MessageCount: 4, TotalOutputTokens: 460, HasTotalOutputTokens: true,
			}))
			require.NoError(t, d.InsertMessages(ctx, []Message{
				{SessionID: "split", Ordinal: 0, Role: "user", Content: "Synthetic prompt"},
				assistant(1, "msg_split", 460),
				result(2),
				assistant(3, "msg_split", tc.storedTail),
			}))

			_, err := d.WriteSessionIncremental(ctx, "split", []Message{
				assistant(3, "msg_split", tc.replacedTail),
				result(4),
				assistant(5, "msg_split", tc.replacedTail),
				assistant(6, "msg_final", 5),
			}, IncrementalSessionUpdate{
				ReplaceFromOrdinal: new(3), MsgCount: 7, NextOrdinal: 7,
			})
			require.NoError(t, err)

			session, err := d.GetSession(ctx, "split")
			require.NoError(t, err)
			require.NotNil(t, session)
			assert.Equal(t, 465, session.TotalOutputTokens)
			assert.Equal(t, 7, session.MessageCount)
		})
	}
}
