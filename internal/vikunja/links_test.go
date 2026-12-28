package vikunja_test

import (
	"testing"

	"github.com/stretchr/testify/assert"

	"go.kenn.io/agentsview/internal/db"
	"go.kenn.io/agentsview/internal/vikunja"
)

func TestTasksInToolCall(t *testing.T) {
	tests := []struct {
		name  string
		tool  string
		input string
		want  []int64
	}{
		{"comment create", "mcp__vikunja__task_comments_create", `{"task":42,"comment":"done"}`, []int64{42}},
		{"task as string", "mcp__vikunja__task_comments_create", `{"task":"42","comment":"done"}`, []int64{42}},
		{"task update by id", "mcp__vikunja__tasks_update", `{"id":"17","done":true}`, []int64{17}},
		{"task update by task", "mcp__vikunja__tasks_update", `{"task":17,"done":true}`, []int64{17}},
		// For a comment tool, id is the comment, not the task.
		{"comment update id is the comment", "mcp__vikunja__task_comments_update", `{"id":900,"comment":"x"}`, nil},
		{"comment update", "mcp__vikunja__task_comments_update", `{"task":5,"id":900,"comment":"x"}`, []int64{5}},
		{"assignee", "mcp__vikunja__task_assignees_create", `{"task":8,"user_id":2}`, []int64{8}},
		{"read is not a link", "mcp__vikunja__tasks_read", `{"task":42}`, nil},
		{"create is not a link", "mcp__vikunja__tasks_create", `{"project":3,"title":"x"}`, nil},
		{"another server", "mcp__tracker__task_comments_create", `{"task":42}`, nil},
		{"zero id", "mcp__vikunja__task_comments_create", `{"task":0}`, nil},
		{
			"codex script",
			"exec",
			`text((await tools.mcp__vikunja__task_comments_create({task:23,format:"markdown",comment:"ok"})))`,
			[]int64{23},
		},
		{
			"codex script, task after comment, quoted keys",
			"exec",
			`await tools.mcp__vikunja__task_comments_create({"comment":"a, task: 99", "task": 31})`,
			[]int64{31},
		},
		{
			"codex script, two calls",
			"exec",
			`await tools.mcp__vikunja__tasks_update({id: 4, done: true}); await tools.mcp__vikunja__task_comments_create({ task: 6, comment: c })`,
			[]int64{4, 6},
		},
		{
			"codex script, braces and quotes in the comment",
			"exec",
			"await tools.mcp__vikunja__task_comments_create({comment: `see {task: 7} and \\` quote ${x}`, meta: {task: 8}, task: '35'})",
			[]int64{35},
		},
		{"codex script, variable task", "exec", `await tools.mcp__vikunja__task_comments_create({task: id, comment: c})`, nil},
		{"codex script, read", "exec", `await tools.mcp__vikunja__tasks_read({task: 12})`, nil},
		{
			"codex script, tool name in a filter",
			"exec",
			`ALL_TOOLS.filter(t=>/vikunja__(tasks_read|task_comments_create)/.test(t.name))`,
			nil,
		},
		{"other tool", "Bash", `{"command":"echo mcp__vikunja__task_comments_create({task: 3})"}`, nil},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			assert.Equal(t, tt.want, vikunja.TasksInToolCall(tt.tool, tt.input))
		})
	}
}

func TestParseManualLabel(t *testing.T) {
	tests := []struct {
		label string
		id    int64
		ok    bool
	}{
		{"vikunja=12", 12, true},
		{"vikunja=0", 0, false},
		{"vikunja=abc", 0, false},
		{"vikunja=", 0, false},
		{"role=reviewer", 0, false},
		{"vikunja12", 0, false},
	}
	for _, tt := range tests {
		id, ok := vikunja.ParseManualLabel(tt.label)
		assert.Equal(t, tt.id, id, tt.label)
		assert.Equal(t, tt.ok, ok, tt.label)
	}
}

func TestLinks(t *testing.T) {
	comment := func(session string, task string) db.TaskLinkEvidence {
		return db.TaskLinkEvidence{
			SessionID: session, ToolName: "mcp__vikunja__task_comments_create",
			Input: `{"task":` + task + `,"comment":"progress"}`,
		}
	}
	rows := []db.TaskLinkEvidence{
		comment("a", "5"),
		comment("a", "9"),
		comment("a", "9"),
		{SessionID: "a", Label: "vikunja=9"},
		{SessionID: "a", Label: "vikunja=2"},
		{SessionID: "a", Label: "role=reviewer"},
		{SessionID: "b", ToolName: "mcp__vikunja__tasks_read", Input: `{"task":5}`},
		{SessionID: "c", Label: "vikunja=5"},
	}
	got := vikunja.Links(rows)

	// The task with the most write calls comes first; a manual-only link
	// follows the agent links. A task linked both ways lists both sources.
	type link struct {
		id      int64
		sources []vikunja.Source
	}
	flatten := func(ls []vikunja.Link) []link {
		var out []link
		for _, l := range ls {
			out = append(out, link{l.TaskID, l.Sources})
		}
		return out
	}
	assert.Equal(t, []link{
		{9, []vikunja.Source{vikunja.SourceAgent, vikunja.SourceManual}},
		{5, []vikunja.Source{vikunja.SourceAgent}},
		{2, []vikunja.Source{vikunja.SourceManual}},
	}, flatten(got["a"]))
	assert.NotContains(t, got, "b", "a read call does not link")
	assert.Equal(t, []link{{5, []vikunja.Source{vikunja.SourceManual}}}, flatten(got["c"]))
}
