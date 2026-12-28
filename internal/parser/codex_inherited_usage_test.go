package parser

import (
	"maps"
	"testing"

	"github.com/stretchr/testify/assert"

	"go.kenn.io/agentsview/internal/testjsonl"
)

// codexInheritedUsagePrefix opens a rollout whose session_meta carries the
// given fields, followed by a turn and a user prompt.
func codexInheritedUsagePrefix(t *testing.T, fields map[string]any) string {
	t.Helper()
	return testjsonl.JoinJSONL(
		testjsonl.CodexSessionMetaWithFieldsJSON(
			"inherited-usage", "/workspace/project", "codex_cli_rs", tsEarly, fields,
		),
		testjsonl.CodexTurnContextJSON("gpt-5.4", tsEarlyS1),
		testjsonl.CodexMsgJSON("user", "edited prompt", tsEarlyS1),
	)
}

func codexPaginatedFields(extra map[string]any) map[string]any {
	fields := map[string]any{
		"history_mode": "paginated",
		"history_base": map[string]any{
			"thread_id":             "base-rollout",
			"end_ordinal_exclusive": 40,
		},
	}
	maps.Copy(fields, extra)
	return fields
}

// Codex seeds a resumed or forked session's token info from the base's last
// token_count and re-emits it unchanged on rate-limit updates, so a paginated
// rollout (a revert page or a referenced fork) can open with the base's usage
// before its own first response. The base already counted that usage.
func TestCodexPaginatedRolloutSkipsInheritedTokenCount(t *testing.T) {
	// The inherited snapshot states the base's last call and a cumulative
	// total covering five calls.
	inherited := codexUsageCountLineWithCumulative(t, tsEarlyS1, 5, 140000, 130000, 206, 100, 140206)
	ownResponse := testjsonl.JoinJSONL(
		testjsonl.CodexMsgJSON("assistant", "page reply", tsEarlyS5),
		codexUsageRecordLine(t, tsLate, "response-own", 100, 40, 12, 5, 112),
		codexUsageCountLineWithCumulative(t, tsLate, 6, 100, 40, 12, 5, 112),
	)
	for _, tc := range []struct {
		name   string
		fields map[string]any
		prefix string
		tail   string
		want   int
		// fullOnly skips the resumed parse for tails the incremental parser
		// hands back to a full parse, such as usage with no assistant row.
		fullOnly bool
	}{
		{
			name:   "revert page counts only its own response",
			fields: codexPaginatedFields(nil),
			tail:   inherited + "\n" + ownResponse,
			want:   1,
		},
		{
			name:   "revert page without a response counts nothing",
			fields: codexPaginatedFields(nil),
			tail:   inherited + "\n" + inherited + "\n",
			want:   0,
		},
		{
			name: "referenced fork counts only its own response",
			fields: codexPaginatedFields(map[string]any{
				"forked_from_id":                "fork-source",
				"forked_from_ordinal_exclusive": 40,
			}),
			tail: inherited + "\n" + ownResponse,
			want: 1,
		},
		{
			// A tool result is input, so the snapshot after it is still the
			// base's usage.
			name:   "tool output before the snapshot is not a response",
			fields: codexPaginatedFields(nil),
			tail: testjsonl.CodexFunctionCallOutputJSON("call-1", "done", tsEarlyS1) + "\n" +
				inherited + "\n" + ownResponse,
			want:     1,
			fullOnly: true,
		},
		{
			// Without history_base nothing was seeded, so a token_count
			// before the first output is the rollout's own usage.
			name:     "unpaginated rollout keeps its first token_count",
			fields:   nil,
			tail:     inherited + "\n" + ownResponse,
			want:     2,
			fullOnly: true,
		},
		{
			// After the page's own response, a later token_count is new
			// usage even when no output item precedes it.
			name:   "later token_count after own response counts",
			fields: codexPaginatedFields(nil),
			tail: ownResponse +
				codexUsageCountLineWithCumulative(t, tsLate, 7, 100, 40, 12, 5, 112) + "\n",
			want:     2,
			fullOnly: true,
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			prefix := codexInheritedUsagePrefix(t, tc.fields)
			if !tc.fullOnly {
				assertCodexUsageCount(t, prefix, tc.tail, tc.want)
				return
			}
			_, messages := runCodexParserTest(t, "inherited-usage.jsonl", prefix+tc.tail, false)
			got := 0
			for _, message := range messages {
				if len(message.TokenUsage) > 0 {
					got++
				}
			}
			assert.Equal(t, tc.want, got)
		})
	}
}
