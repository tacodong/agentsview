package parser

import (
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// A tool_result written between two blocks of one Claude response keeps the
// blocks in separate messages, each repeating the response's usage. The
// session total counts the response once, as the usage queries do, while a
// different request with the same message id still counts on its own.
func TestParseClaudeSessionCountsSplitResponseOutputOnce(t *testing.T) {
	const head = `"sessionId":"s","cwd":"/work","version":"2.1.316"`
	assistant := func(uuid, parent, requestID, messageID, block string, output string) string {
		return `{` + head + `,"type":"assistant","uuid":"` + uuid + `","parentUuid":"` + parent +
			`","timestamp":"2026-10-01T10:00:0` + uuid[1:] + `Z","requestId":"` + requestID +
			`","message":{"id":"` + messageID + `","role":"assistant","model":"claude-sonnet-4-5","content":[` +
			block + `],"usage":{"input_tokens":10,"output_tokens":` + output + `}}}`
	}
	toolUse := func(id string) string {
		return `{"type":"tool_use","id":"` + id + `","name":"Read","input":{"file_path":"/work/` + id + `"}}`
	}
	result := func(uuid, parent, toolUseID string) string {
		return `{` + head + `,"type":"user","uuid":"` + uuid + `","parentUuid":"` + parent +
			`","timestamp":"2026-10-01T10:00:0` + uuid[1:] + `.100Z","message":{"role":"user","content":[` +
			`{"type":"tool_result","tool_use_id":"` + toolUseID + `","content":"ok"}]}}`
	}
	lines := []string{
		`{` + head + `,"type":"user","uuid":"u0","parentUuid":null,"timestamp":"2026-10-01T10:00:00Z","message":{"role":"user","content":"Read two files"}}`,
		assistant("a1", "u0", "req_1", "msg_split", toolUse("toolu_a"), "329"),
		result("r2", "a1", "toolu_a"),
		assistant("a3", "r2", "req_1", "msg_split", toolUse("toolu_b"), "329"),
		result("r4", "a3", "toolu_b"),
		assistant("a5", "r4", "req_2", "msg_split", toolUse("toolu_c"), "40"),
		result("r6", "a5", "toolu_c"),
		assistant("a7", "r6", "req_3", "msg_final", `{"type":"text","text":"Done"}`, "513"),
	}
	sess, msgs := runClaudeParserTest(t, "", strings.Join(lines, "\n")+"\n")

	var split int
	for _, m := range msgs {
		if m.ClaudeMessageID == "msg_split" && m.ClaudeRequestID == "req_1" {
			split++
		}
	}
	require.Equal(t, 2, split, "the tool_result keeps the response in two messages")
	assert.True(t, sess.HasTotalOutputTokens)
	assert.Equal(t, 329+40+513, sess.TotalOutputTokens)
}
