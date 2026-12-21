// Package attention lists recent agent sessions that need their user: an
// agent asked a question, a run stopped on an error, a turn finished, or a
// turn went quiet before it finished.
//
// Each item says how it was judged. A confirmed item rests on a record the
// agent wrote, such as Claude Code's API-error notice or Codex's
// task_complete event. An inferred item rests only on silence: transcripts
// don't record a pending permission prompt or a dead process, so an
// unfinished turn that has gone quiet could be waiting for approval, running
// a long tool, or stopped.
//
// The package only reads the archive. It keeps no state; a viewer's
// "reviewed" marks live in that viewer's browser.
package attention

import (
	"cmp"
	"context"
	"fmt"
	"math"
	"slices"
	"strings"
	"time"

	"github.com/tidwall/gjson"

	"go.kenn.io/agentsview/internal/db"
	"go.kenn.io/agentsview/internal/parser"
	"go.kenn.io/agentsview/internal/stringutil"
)

// Thresholds for the view. They are plain constants on purpose: the view
// should behave the same everywhere, and none of them is worth a setting yet.
const (
	// Window is how far back a session's last activity may be.
	Window = 48 * time.Hour
	// PendingAfter is how long an unanswered tool call must be quiet before
	// it may be waiting for approval rather than still running.
	PendingAfter = 2 * time.Minute
	// StalledAfter is how long an unfinished turn must be quiet before it
	// counts as stalled.
	StalledAfter = 30 * time.Minute

	// tailSize is how many of a session's newest messages are read to find
	// how its last turn ended.
	tailSize = 40
	// detailRunes bounds the question, error, or reply text shown per item.
	detailRunes = 240
)

// Kind is what a session needs from its user.
type Kind string

const (
	// KindQuestion: the agent asked the user a question in its last turn.
	KindQuestion Kind = "question"
	// KindError: the run stopped on an error notice.
	KindError Kind = "error"
	// KindPending: a tool call is unanswered and quiet; it may be waiting
	// for approval.
	KindPending Kind = "pending"
	// KindStalled: the turn has been quiet for a long time without
	// finishing.
	KindStalled Kind = "stalled"
	// KindFinished: the agent finished its turn and the user can reply.
	KindFinished Kind = "finished"
)

// kindOrder ranks kinds by urgency for sorting.
var kindOrder = map[Kind]int{
	KindQuestion: 0, KindError: 1, KindPending: 2, KindStalled: 3, KindFinished: 4,
}

// Evidence says whether a transcript record states the kind or silence
// suggests it.
type Evidence string

const (
	Confirmed Evidence = "confirmed"
	Inferred  Evidence = "inferred"
)

// Signals name the record or condition behind an item.
const (
	SignalAskUserQuestion  = "ask_user_question"  // Claude Code AskUserQuestion call with no answer
	SignalRequestUserInput = "request_user_input" // Codex request_user_input_async call in the last turn
	SignalAPIError         = "api_error"          // Claude Code isApiErrorMessage notice
	SignalTurnComplete     = "turn_complete"      // Claude end_turn, Codex task_complete, or a finished Antigravity reply
	SignalToolCallPending  = "tool_call_pending"  // a tool call or turn never finished
	SignalTruncated        = "truncated"          // the transcript ends mid-record
	SignalToolResultLast   = "tool_result_last"   // the last record is a tool result with no reply
)

// Tool names producers write when an agent asks its user something. Only
// names seen in real transcripts are listed; see the attention entries in
// docs/internal/session-format-sources.md.
const (
	claudeAskUserQuestion = "AskUserQuestion"
	codexRequestUserInput = "request_user_input_async"
)

// Item is one session that needs attention.
type Item struct {
	SessionID    string   `json:"session_id"`
	Agent        string   `json:"agent"`
	Project      string   `json:"project"`
	Machine      string   `json:"machine"`
	Title        string   `json:"title"`
	Cwd          string   `json:"cwd,omitempty"`
	GitBranch    string   `json:"git_branch,omitempty"`
	Kind         Kind     `json:"kind"`
	Evidence     Evidence `json:"evidence"`
	Signal       string   `json:"signal"`
	Detail       string   `json:"detail,omitempty"`
	LastActivity string   `json:"last_activity"`
	QuietMinutes int      `json:"quiet_minutes"`
}

// Report is the attention list at one instant.
type Report struct {
	GeneratedAt         string `json:"generated_at"`
	WindowHours         int    `json:"window_hours"`
	PendingAfterMinutes int    `json:"pending_after_minutes"`
	StalledAfterMinutes int    `json:"stalled_after_minutes"`
	// Truncated is true when more sessions were active in the window than
	// one page holds; the oldest of them were not checked.
	Truncated bool   `json:"truncated"`
	Items     []Item `json:"items"`
}

// Store is the part of db.Store the report reads.
type Store interface {
	ListSessions(ctx context.Context, f db.SessionFilter) (db.SessionPage, error)
	GetMessages(ctx context.Context, sessionID string, from, limit int, asc bool) ([]db.Message, error)
	GetChildSessions(ctx context.Context, parentID string) ([]db.Session, error)
}

// Collect builds the report from sessions active within Window of now.
// Subagent sessions are left out: their parent carries their state.
func Collect(ctx context.Context, store Store, now time.Time) (Report, error) {
	report := Report{
		GeneratedAt:         now.UTC().Format(time.RFC3339),
		WindowHours:         int(Window / time.Hour),
		PendingAfterMinutes: int(PendingAfter / time.Minute),
		StalledAfterMinutes: int(StalledAfter / time.Minute),
		Items:               []Item{},
	}
	page, err := store.ListSessions(ctx, db.SessionFilter{
		ActiveSince: now.Add(-Window).UTC().Format(time.RFC3339),
		Limit:       db.MaxSessionLimit,
	})
	if err != nil {
		return Report{}, fmt.Errorf("listing recent sessions: %w", err)
	}
	report.Truncated = page.NextCursor != ""
	for _, s := range page.Sessions {
		if !needsTail(s) {
			continue
		}
		tail, err := store.GetMessages(ctx, s.ID, math.MaxInt32, tailSize, false)
		if err != nil {
			return Report{}, fmt.Errorf("reading the end of session %s: %w", s.ID, err)
		}
		slices.Reverse(tail)
		activity := LastActivity(s)
		if midTurn(s, tail) && now.Sub(activity) >= PendingAfter {
			// A parent blocked on a subagent writes nothing while the
			// subagent works, so the freshest child counts as its activity.
			children, err := store.GetChildSessions(ctx, s.ID)
			if err != nil {
				return Report{}, fmt.Errorf("reading subagents of session %s: %w", s.ID, err)
			}
			for _, c := range children {
				if t := LastActivity(c); t.After(activity) {
					activity = t
				}
			}
		}
		if item, ok := Classify(s, tail, activity, now); ok {
			report.Items = append(report.Items, item)
		}
	}
	slices.SortStableFunc(report.Items, func(a, b Item) int {
		if c := cmp.Compare(kindOrder[a.Kind], kindOrder[b.Kind]); c != 0 {
			return c
		}
		return cmp.Compare(b.LastActivity, a.LastActivity)
	})
	return report, nil
}

// needsTail reports whether a session's stored termination status leaves
// anything to check. A clean ending (such as a model's max_tokens stop) and
// a provider that records no status have nothing to report.
func needsTail(s db.Session) bool {
	if s.TerminationStatus == nil {
		return false
	}
	switch parser.TerminationStatus(*s.TerminationStatus) {
	case parser.TerminationAwaitingUser, parser.TerminationToolCallPending,
		parser.TerminationTruncated, "":
		return true
	}
	return false
}

// Classify judges one session from its stored status and its newest
// messages in transcript order. activity is the session's last activity,
// including its subagents' when the caller looked them up. It returns false
// when the session needs nothing: it is working, clean, or has nobody to
// reply.
func Classify(s db.Session, tail []db.Message, activity, now time.Time) (Item, bool) {
	turn := lastTurn(tail)
	status := parser.TerminationStatus("")
	if s.TerminationStatus != nil {
		status = parser.TerminationStatus(*s.TerminationStatus)
	}
	item := Item{
		SessionID:    s.ID,
		Agent:        s.Agent,
		Project:      s.Project,
		Machine:      s.Machine,
		Title:        title(s),
		Cwd:          s.Cwd,
		GitBranch:    s.GitBranch,
		LastActivity: activity.UTC().Format(time.RFC3339),
		QuietMinutes: max(0, int(now.Sub(activity)/time.Minute)),
	}
	set := func(kind Kind, evidence Evidence, signal, detail string) (Item, bool) {
		item.Kind, item.Evidence, item.Signal = kind, evidence, signal
		item.Detail = stringutil.TruncateRunes(strings.TrimSpace(detail), detailRunes, "…")
		return item, true
	}

	newest := newestConversational(turn)
	if newest != nil && newest.Role == string(parser.RoleAssistant) &&
		newest.SourceSubtype == parser.SourceSubtypeAPIError {
		return set(KindError, Confirmed, SignalAPIError, newest.Content)
	}
	switch status {
	case parser.TerminationToolCallPending:
		if call, ok := unansweredQuestion(turn); ok {
			return set(KindQuestion, Confirmed, SignalAskUserQuestion,
				gjson.Get(call.InputJSON, "questions.0.question").Str)
		}
	case parser.TerminationAwaitingUser:
		if call, ok := findCall(turn, codexRequestUserInput); ok {
			return set(KindQuestion, Confirmed, SignalRequestUserInput,
				gjson.Get(call.InputJSON, "questions.0.title").Str)
		}
		if !replyable(s) {
			return Item{}, false
		}
		reply := ""
		if newest != nil && newest.Role == string(parser.RoleAssistant) {
			reply = newest.Content
		}
		return set(KindFinished, Confirmed, SignalTurnComplete, reply)
	}

	if !midTurn(s, tail) {
		return Item{}, false
	}
	quiet := now.Sub(activity)
	switch {
	case quiet < PendingAfter:
		return Item{}, false
	case quiet >= StalledAfter:
		return set(KindStalled, Inferred, midTurnSignal(status), pendingToolNames(turn))
	case status == parser.TerminationToolCallPending:
		return set(KindPending, Inferred, SignalToolCallPending, pendingToolNames(turn))
	}
	return Item{}, false
}

// midTurn reports whether the session's last turn never finished. The
// parser's own verdict comes first; when an incremental parse left it
// unknown (""), a transcript ending on a tool call or tool result is
// unfinished.
func midTurn(s db.Session, tail []db.Message) bool {
	if s.TerminationStatus == nil {
		return false
	}
	switch parser.TerminationStatus(*s.TerminationStatus) {
	case parser.TerminationToolCallPending, parser.TerminationTruncated:
		return true
	case "":
		newest := newestConversational(lastTurn(tail))
		if newest == nil {
			return false
		}
		return isToolOutput(*newest) ||
			(newest.Role == string(parser.RoleAssistant) && len(newest.ToolCalls) > 0)
	}
	return false
}

func midTurnSignal(status parser.TerminationStatus) string {
	switch status {
	case parser.TerminationToolCallPending:
		return SignalToolCallPending
	case parser.TerminationTruncated:
		return SignalTruncated
	}
	return SignalToolResultLast
}

// lastTurn returns the messages after the last prompt a person typed, or the
// whole tail when the prompt is older than the tail.
func lastTurn(tail []db.Message) []db.Message {
	for i, m := range slices.Backward(tail) {
		if isPrompt(m) {
			return tail[i+1:]
		}
	}
	return tail
}

func isPrompt(m db.Message) bool {
	return m.Role == string(parser.RoleUser) && !m.IsSystem && !isToolOutput(m)
}

func isToolOutput(m db.Message) bool {
	return m.Role == "tool" || m.SourceSubtype == parser.SourceSubtypeToolResult
}

func newestConversational(msgs []db.Message) *db.Message {
	for i, m := range slices.Backward(msgs) {
		if !m.IsSystem {
			return &msgs[i]
		}
	}
	return nil
}

// unansweredQuestion finds an AskUserQuestion call on the newest assistant
// message that has no recorded answer.
func unansweredQuestion(turn []db.Message) (db.ToolCall, bool) {
	for _, m := range slices.Backward(turn) {
		if m.IsSystem || m.Role != string(parser.RoleAssistant) {
			continue
		}
		for _, c := range m.ToolCalls {
			if c.ToolName == claudeAskUserQuestion && !answered(c) {
				return c, true
			}
		}
		return db.ToolCall{}, false
	}
	return db.ToolCall{}, false
}

func answered(c db.ToolCall) bool {
	return c.ResultContentLength > 0 || len(c.ResultEvents) > 0
}

func findCall(turn []db.Message, name string) (db.ToolCall, bool) {
	for _, m := range slices.Backward(turn) {
		for _, c := range m.ToolCalls {
			if c.ToolName == name {
				return c, true
			}
		}
	}
	return db.ToolCall{}, false
}

// pendingToolNames lists the unanswered calls on the newest assistant
// message, such as "Bash" or "exec, wait".
func pendingToolNames(turn []db.Message) string {
	for _, m := range slices.Backward(turn) {
		if m.IsSystem || m.Role != string(parser.RoleAssistant) || len(m.ToolCalls) == 0 {
			continue
		}
		var names []string
		for _, c := range m.ToolCalls {
			if !answered(c) && !slices.Contains(names, c.ToolName) {
				names = append(names, c.ToolName)
			}
		}
		return strings.Join(names, ", ")
	}
	return ""
}

// replyable reports whether a person can answer the session. Subagents,
// spawned workers, and automated or non-interactive runs finish with nobody
// to reply, the same rule the MCP session overview applies.
func replyable(s db.Session) bool {
	return s.RelationshipType != string(parser.RelSubagent) &&
		!s.SpawnLinked() &&
		!s.IsAutomated &&
		!db.IsAutomatedSessionMetadata(s.SessionKind, s.Entrypoint) &&
		s.SessionKind != parser.SessionKindNonInteractive
}

// LastActivity is when a session last recorded anything: its end time, or its
// start or creation time when it has none.
func LastActivity(s db.Session) time.Time {
	for _, ts := range []*string{s.EndedAt, s.StartedAt, &s.CreatedAt} {
		if ts == nil || *ts == "" {
			continue
		}
		if t, err := time.Parse(time.RFC3339Nano, *ts); err == nil {
			return t
		}
	}
	return time.Time{}
}

func title(s db.Session) string {
	for _, v := range []*string{s.DisplayName, s.SessionName, s.FirstMessage} {
		if v != nil && strings.TrimSpace(*v) != "" {
			return stringutil.TruncateRunes(strings.TrimSpace(*v), 120, "…")
		}
	}
	return ""
}
