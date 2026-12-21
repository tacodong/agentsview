package parser

import (
	"strings"

	"github.com/tidwall/gjson"
)

// CodexContext contains only counters. Byte counts are evidence for estimates,
// never billable tokens. Window is the effective window reported by Codex.
type CodexContext struct {
	Window        int64 `json:"window,omitempty,omitzero"`
	Messages      int64 `json:"messages,omitempty,omitzero"`
	Calls         int64 `json:"calls,omitempty,omitzero"`
	Results       int64 `json:"results,omitempty,omitzero"`
	Instructions  int64 `json:"instructions,omitempty,omitzero"`
	Project       int64 `json:"project,omitempty,omitzero"`
	Skills        int64 `json:"skills,omitempty,omitzero"`
	Memory        int64 `json:"memory,omitempty,omitzero"`
	Agents        int64 `json:"agents,omitempty,omitzero"`
	MCP           int64 `json:"mcp,omitempty,omitzero"`
	Tools         int64 `json:"tools,omitempty,omitzero"`
	Deferred      int64 `json:"deferred,omitempty,omitzero"`
	Summary       int64 `json:"summary,omitempty,omitzero"`
	MissingInput  bool  `json:"missing_input,omitempty,omitzero"`
	MissingCache  bool  `json:"missing_cache,omitempty,omitzero"`
	MissingOutput bool  `json:"missing_output,omitempty,omitzero"`
}

// Keep the response out of its own input. A usage record can precede
// the response items or follow them. Only a deduplicated request advances
// the snapshot. The fixed-size state also survives incremental sync.
type codexContextState struct {
	Base    int64
	Current CodexContext
	Pending CodexContext
}

func (s *codexContextState) snapshot(raw string) CodexContext {
	c := s.Current
	s.Current.Messages += s.Pending.Messages
	s.Current.Calls += s.Pending.Calls
	s.Pending = CodexContext{}
	usage := gjson.Parse(raw)
	c.MissingInput = usage.Get("input_tokens").Type != gjson.Number
	c.MissingCache = usage.Get("cached_input_tokens").Type != gjson.Number
	c.MissingOutput = usage.Get("output_tokens").Type != gjson.Number
	return c
}

func (s *codexContextState) compact(p gjson.Result) {
	// Keep the session base prompt, discard the old transcript. Replacement
	// items are the only direct evidence of the retained history.
	*s = codexContextState{Current: CodexContext{Window: s.Current.Window, Instructions: s.Base}, Base: s.Base}
	history := p.Get("replacement_history")
	if !history.IsArray() || history.Get("#").Int() == 0 {
		s.Current.Summary = int64(len(p.Get("message").Str))
		return
	}
	history.ForEach(func(_, item gjson.Result) bool {
		s.item(item)
		return true
	})
	s.Current.Messages += s.Pending.Messages
	s.Current.Calls += s.Pending.Calls
	s.Pending = CodexContext{}
}

func (s *codexContextState) item(p gjson.Result) {
	c := &s.Current
	switch p.Get("type").Str {
	case "message":
		role := p.Get("role").Str
		p.Get("content").ForEach(func(_, block gjson.Result) bool {
			text := block.Get("text").Str
			n := int64(len(text))
			switch {
			case role == "assistant":
				s.Pending.Messages += n
			case role == "user" && strings.HasPrefix(text, "# AGENTS.md instructions"):
				c.Project += n
			case role == "user" && strings.HasPrefix(text, "<skill>"):
				c.Skills += n
			case role == "developer" || role == "system":
				switch {
				case strings.HasPrefix(text, "<skills_instructions>"):
					c.Skills += n
				case strings.HasPrefix(text, "## Memory\n"), strings.HasPrefix(text, "<hindsight_memory>"):
					c.Memory += n
				case strings.HasPrefix(text, "<multi_agent_role>"):
					c.Agents += n
				case strings.HasPrefix(text, "<tools>\nDeferred tool namespaces:"):
					c.Deferred += n
				default:
					c.Instructions += n
				}
			default:
				c.Messages += n
			}
			return true
		})
	case "additional_tools":
		p.Get("tools").ForEach(func(_, tool gjson.Result) bool {
			n := int64(len(tool.Raw))
			if strings.HasPrefix(tool.Get("name").Str, "mcp__") {
				c.MCP += n
			} else {
				c.Tools += n
			}
			return true
		})
	case "function_call", "custom_tool_call":
		s.Pending.Calls += int64(len(p.Get("name").Str) + len(p.Get("arguments").Str) + len(p.Get("input").Str))
	case "function_call_output", "custom_tool_call_output":
		output := p.Get("output")
		if output.Type == gjson.String {
			c.Results += int64(len(output.Str))
		} else {
			output.ForEach(func(_, part gjson.Result) bool { c.Results += int64(len(part.Get("text").Str)); return true })
		}
	}
}
