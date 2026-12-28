// Package vikunja links archived sessions to the Vikunja tasks they worked
// on, and reads task titles for display. It only reads: AgentsView never
// creates or edits Vikunja tasks or comments.
//
// A session links to a task in two ways. An agent link comes from the
// session's own transcript: a Vikunja MCP call that changed the task, such
// as posting a comment or updating it. Reads and searches are left out,
// because a session often reads tasks it does not work on. A manual link is
// a "vikunja=<id>" session label, which a person sets and a resync never
// touches.
package vikunja

import (
	"cmp"
	"regexp"
	"slices"
	"strconv"
	"strings"

	"github.com/tidwall/gjson"

	"go.kenn.io/agentsview/internal/db"
)

// Source says where a link came from.
type Source string

const (
	// SourceAgent links come from a Vikunja MCP call in the transcript.
	SourceAgent Source = "agent"
	// SourceManual links come from a "vikunja=<id>" session label.
	SourceManual Source = "manual"
)

// LabelPrefix starts a manual link label.
const LabelPrefix = "vikunja="

// mcpPrefix names tools of the MCP server registered as "vikunja".
const mcpPrefix = "mcp__vikunja__"

// writeTools are the Vikunja MCP tools that change one task. Each names
// that task in its "task" argument; tasks_update also accepts "id".
var writeTools = []string{
	"task_comments_create",
	"task_comments_update",
	"task_comments_delete",
	"tasks_update",
	"task_assignees_create",
	"task_assignees_delete",
}

// ToolNames lists the stored tool names of direct Vikunja write calls, as
// Claude Code records them.
func ToolNames() []string {
	names := make([]string, len(writeTools))
	for i, tool := range writeTools {
		names[i] = mcpPrefix + tool
	}
	return names
}

// ScriptTool and ScriptMarker select Codex code-mode calls: Codex runs MCP
// tools from an "exec" script, so the archive stores the script text, for
// example `await tools.mcp__vikunja__task_comments_create({task: 7, ...})`.
const (
	ScriptTool   = "exec"
	ScriptMarker = mcpPrefix
)

// scriptCallRE finds a Vikunja write call in a script that passes an object
// literal, and captures the tool.
var scriptCallRE = regexp.MustCompile(
	`mcp__vikunja__(` + strings.Join(writeTools, "|") + `)\(\s*\{`,
)

// TasksInToolCall returns the tasks a stored tool call changed: one for a
// direct MCP call, any number for a script.
func TasksInToolCall(toolName, input string) []int64 {
	if tool, ok := strings.CutPrefix(toolName, mcpPrefix); ok {
		if !slices.Contains(writeTools, tool) {
			return nil
		}
		if id, ok := argTask(tool, func(key string) string {
			return gjson.Get(input, key).String()
		}); ok {
			return []int64{id}
		}
		return nil
	}
	if toolName != ScriptTool {
		return nil
	}
	var ids []int64
	for _, m := range scriptCallRE.FindAllStringSubmatchIndex(input, -1) {
		tool := input[m[2]:m[3]]
		args := scriptLiteralArgs(input[m[1]-1:])
		if id, ok := argTask(tool, func(key string) string { return args[key] }); ok {
			ids = append(ids, id)
		}
	}
	return ids
}

// scriptLiteralArgs reads the top-level properties of the object literal at
// the start of s whose values are integer literals, or strings holding one.
// It skips string contents, so text such as a comment body that reads
// "task: 9" is never taken for an argument, and leaves variables and
// expressions unresolved.
func scriptLiteralArgs(s string) map[string]string {
	const (
		wantKey = iota
		wantColon
		wantValue
		skipValue
	)
	args := map[string]string{}
	state, depth, key := wantKey, 0, ""
	token := func(tok string) {
		switch state {
		case wantKey:
			key, state = tok, wantColon
		case wantValue:
			if _, err := strconv.ParseInt(tok, 10, 64); err == nil {
				if _, seen := args[key]; !seen {
					args[key] = tok
				}
			}
			state = skipValue
		default:
			state = skipValue
		}
	}
	for i := 0; i < len(s); {
		c := s[i]
		switch {
		case c == '"' || c == '\'' || c == '`':
			end := stringEnd(s, i)
			if depth == 1 {
				token(s[i+1 : max(end-1, i+1)])
			}
			i = end
			continue
		case c == '{' || c == '[' || c == '(':
			if depth == 1 && state == wantValue {
				state = skipValue
			}
			depth++
		case c == '}' || c == ']' || c == ')':
			depth--
			if depth <= 0 {
				return args
			}
		case depth != 1:
		case c == ':':
			if state == wantColon {
				state = wantValue
			} else {
				state = skipValue
			}
		case c == ',':
			state = wantKey
		case isWordByte(c):
			j := i
			for j < len(s) && isWordByte(s[j]) {
				j++
			}
			token(s[i:j])
			i = j
			continue
		case c == ' ' || c == '\t' || c == '\n' || c == '\r':
		default:
			state = skipValue
		}
		i++
	}
	return args
}

// stringEnd returns the index just past the string literal that opens at
// s[i], or len(s) when it is not closed.
func stringEnd(s string, i int) int {
	quote := s[i]
	for j := i + 1; j < len(s); j++ {
		switch s[j] {
		case '\\':
			j++
		case quote:
			return j + 1
		}
	}
	return len(s)
}

func isWordByte(c byte) bool {
	return c == '_' || c == '$' || c >= '0' && c <= '9' ||
		c >= 'a' && c <= 'z' || c >= 'A' && c <= 'Z'
}

// argTask reads the task a write tool names. Only tasks_update takes the
// task as "id"; for comment tools "id" is the comment.
func argTask(tool string, arg func(key string) string) (int64, bool) {
	if id, ok := parseTaskID(arg("task")); ok {
		return id, true
	}
	if tool == "tasks_update" {
		return parseTaskID(arg("id"))
	}
	return 0, false
}

// ManualLabel is the session label that links a session to a task by hand.
func ManualLabel(taskID int64) string {
	return LabelPrefix + strconv.FormatInt(taskID, 10)
}

// ParseManualLabel reads a manual link label.
func ParseManualLabel(label string) (int64, bool) {
	rest, ok := strings.CutPrefix(label, LabelPrefix)
	if !ok {
		return 0, false
	}
	return parseTaskID(rest)
}

func parseTaskID(s string) (int64, bool) {
	id, err := strconv.ParseInt(strings.TrimSpace(s), 10, 64)
	if err != nil || id <= 0 {
		return 0, false
	}
	return id, true
}

// Link is one task a session is linked to.
type Link struct {
	TaskID int64 `json:"task_id"`
	// Sources lists every way the session links to the task, agent first.
	Sources []Source `json:"sources"`
	// writes counts the agent's write calls, to put the main task first.
	writes int
}

// Links groups evidence rows into each session's task links. A session's
// links are ordered by how many write calls named the task, most first, and
// then by task ID; manual-only links come after agent links.
func Links(rows []db.TaskLinkEvidence) map[string][]Link {
	bySession := map[string]map[int64]*Link{}
	add := func(sessionID string, id int64, src Source) {
		links := bySession[sessionID]
		if links == nil {
			links = map[int64]*Link{}
			bySession[sessionID] = links
		}
		link := links[id]
		if link == nil {
			link = &Link{TaskID: id}
			links[id] = link
		}
		if !slices.Contains(link.Sources, src) {
			link.Sources = append(link.Sources, src)
		}
		if src == SourceAgent {
			link.writes++
		}
	}
	for _, row := range rows {
		if row.Label != "" {
			if id, ok := ParseManualLabel(row.Label); ok {
				add(row.SessionID, id, SourceManual)
			}
			continue
		}
		for _, id := range TasksInToolCall(row.ToolName, row.Input) {
			add(row.SessionID, id, SourceAgent)
		}
	}
	out := make(map[string][]Link, len(bySession))
	for sessionID, links := range bySession {
		list := make([]Link, 0, len(links))
		for _, link := range links {
			slices.SortFunc(link.Sources, func(a, b Source) int {
				return cmp.Compare(sourceRank(a), sourceRank(b))
			})
			list = append(list, *link)
		}
		slices.SortFunc(list, func(a, b Link) int {
			return cmp.Or(cmp.Compare(b.writes, a.writes), cmp.Compare(a.TaskID, b.TaskID))
		})
		out[sessionID] = list
	}
	return out
}

func sourceRank(s Source) int {
	if s == SourceAgent {
		return 0
	}
	return 1
}

// EvidenceQuery is the archive query that finds every row Links reads.
func EvidenceQuery(sessionIDs []string) db.TaskLinkEvidenceQuery {
	return db.TaskLinkEvidenceQuery{
		SessionIDs:   sessionIDs,
		ToolNames:    ToolNames(),
		ScriptTool:   ScriptTool,
		ScriptMarker: ScriptMarker,
		LabelPrefix:  LabelPrefix,
	}
}
