package parser

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"github.com/tidwall/gjson"
)

func TestCodexContextEvidence(t *testing.T) {
	content := codexUsageFixture(t,
		`{"type":"event_msg","payload":{"type":"task_started","model_context_window":64000}}`,
		`{"type":"response_item","payload":{"type":"additional_tools","tools":[{"name":"mcp__demo"},{"name":"shell"}]}}`,
		`{"type":"response_item","payload":{"type":"message","role":"developer","content":[{"text":"rule"},{"text":"<skills_instructions>"},{"text":"## Memory\nabc"},{"text":"<multi_agent_role>"},{"text":"<tools>\nDeferred tool namespaces: demo"}]}}`,
		`{"type":"response_item","payload":{"type":"message","role":"user","content":[{"text":"# AGENTS.md instructions"},{"text":"test"}]}}`,
		`{"type":"response_item","payload":{"type":"custom_tool_call","name":"demo","input":"abcd","call_id":"c"}}`,
		codexUsageRecordLine(t, tsLate, "a", 100, 30, 10, 0, 110),
		`{"type":"response_item","payload":{"type":"custom_tool_call_output","call_id":"c","output":[{"type":"input_text","text":"result"}]}}`,
		codexUsageCountLine(t, tsLate, 100, 30, 10, 0, 110),
		`{"type":"response_item","payload":{"type":"message","role":"assistant","content":[{"type":"output_text","text":"private response"}]}}`,
		codexUsageRecordLine(t, tsLate, "b", 200, 40, 20, 0, 220),
		`{"type":"compacted","payload":{"message":"short","replacement_history":[]}}`,
		codexUsageRecordLine(t, tsLate, "c", 50, 10, 5, 0, 55))
	_, messages := runCodexParserTest(t, "context.jsonl", content, false)
	var samples []gjson.Result
	for _, m := range messages {
		if len(m.TokenUsage) > 0 {
			assert.NotContains(t, string(m.TokenUsage), "private response")
			samples = append(samples, gjson.GetBytes(m.TokenUsage, "codex_context"))
		}
	}
	require.Len(t, samples, 3)
	assert.Equal(t, int64(64000), samples[0].Get("window").Int())
	for _, k := range []string{"tools", "mcp", "project", "skills", "memory", "agents", "deferred", "instructions"} {
		assert.Positive(t, samples[0].Get(k).Int(), k)
	}
	assert.Equal(t, int64(4), samples[0].Get("messages").Int())
	assert.False(t, samples[0].Get("calls").Exists())
	assert.Equal(t, int64(8), samples[1].Get("calls").Int())
	assert.Equal(t, int64(6), samples[1].Get("results").Int())
	assert.Equal(t, int64(4), samples[1].Get("messages").Int())
	assert.JSONEq(t, `{"window":272000,"summary":5}`, samples[2].Raw)
}

func TestCodexContextCursor(t *testing.T) {
	s := codexCursorState{}
	s.contextEvidence.item(gjson.Parse(`{"type":"function_call","name":"test","arguments":"{}"}`))
	data, err := s.MarshalBinary()
	require.NoError(t, err)
	var restored codexCursorState
	require.NoError(t, restored.UnmarshalBinary(data))
	assert.Equal(t, s.contextEvidence, restored.contextEvidence)
	c := restored.contextEvidence.snapshot(`{"output_tokens":10}`)
	assert.True(t, c.MissingCache)
	assert.True(t, c.MissingInput)
	assert.False(t, c.MissingOutput)
}
