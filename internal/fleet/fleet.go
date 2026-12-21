// Package fleet reports what coding agents are doing across one person's
// machines while keeping every transcript on the machine that recorded it.
//
// Each machine summarizes its own archive into a Snapshot: one Session per
// recent top-level session, holding identifiers, status, times, counts and
// token totals only. A Snapshot carries no title, prompt, reply, tool output,
// working directory or other text from a transcript, so it can cross machines
// where the archive itself must not. The hub keeps the snapshots it fetches in
// memory and never writes them into any archive.
package fleet

import (
	"context"
	"fmt"
	"time"

	"go.kenn.io/agentsview/internal/attention"
	"go.kenn.io/agentsview/internal/db"
	"go.kenn.io/agentsview/internal/parser"
)

// Window is how far back a session's last activity may be. It matches the
// Needs Attention view, whose classification the snapshot reuses.
const Window = attention.Window

// Status thresholds match the session list's status dot
// (frontend/src/lib/stores/sessionStatus.svelte.ts), so a session reads the
// same in the fleet view as on its own machine.
const (
	freshAfter          = time.Minute
	recentlyActiveAfter = 10 * time.Minute
	staleAfter          = time.Hour
)

// Status is a session's activity judged from its recorded ending and how
// recently it wrote anything.
type Status string

const (
	// StatusWorking: activity within the last minute.
	StatusWorking Status = "working"
	// StatusWaiting: the agent finished its turn within ten minutes.
	StatusWaiting Status = "waiting"
	// StatusIdle: quiet for one to ten minutes.
	StatusIdle Status = "idle"
	// StatusStale: an unfinished turn quiet for ten minutes to an hour.
	StatusStale Status = "stale"
	// StatusUnclean: an unfinished turn quiet for over an hour.
	StatusUnclean Status = "unclean"
	// StatusQuiet: quiet for ten minutes or more with nothing unfinished.
	StatusQuiet Status = "quiet"
)

// Session is one session's metadata as it crosses machines. Every field is
// an identifier, an enumerated value, a time or a count; adding a field that
// holds transcript text breaks the payload test in fleet_test.go on purpose.
type Session struct {
	SessionID string `json:"session_id"`
	Agent     string `json:"agent"`
	Project   string `json:"project"`
	// Machine is the session's machine name in the reporting archive.
	Machine   string `json:"machine"`
	GitBranch string `json:"git_branch,omitempty"`
	Status    Status `json:"status"`
	// Attention is the Needs Attention kind, when the session has one.
	// Evidence and Signal say how it was judged; the quoted question,
	// error or reply that view shows stays on the machine.
	Attention         attention.Kind     `json:"attention,omitempty"`
	Evidence          attention.Evidence `json:"evidence,omitempty"`
	Signal            string             `json:"signal,omitempty"`
	Automated         bool               `json:"automated"`
	StartedAt         string             `json:"started_at,omitempty"`
	LastActivity      string             `json:"last_activity"`
	MessageCount      int                `json:"message_count"`
	UserMessageCount  int                `json:"user_message_count"`
	TotalOutputTokens int                `json:"total_output_tokens"`
	PeakContextTokens int                `json:"peak_context_tokens"`
	HasTokenData      bool               `json:"has_token_data"`
}

// Snapshot is one machine's fleet report at one instant.
type Snapshot struct {
	GeneratedAt string `json:"generated_at"`
	WindowHours int    `json:"window_hours"`
	// Truncated is true when more sessions were active in the window than
	// one page holds; the oldest of them are missing.
	Truncated bool      `json:"truncated"`
	Sessions  []Session `json:"sessions"`
}

// Collect summarizes the top-level sessions active within Window of now.
func Collect(ctx context.Context, store attention.Store, now time.Time) (Snapshot, error) {
	page, err := store.ListSessions(ctx, db.SessionFilter{
		ActiveSince: now.Add(-Window).UTC().Format(time.RFC3339),
		Limit:       db.MaxSessionLimit,
	})
	if err != nil {
		return Snapshot{}, fmt.Errorf("listing recent sessions: %w", err)
	}
	report, err := attention.Collect(ctx, store, now)
	if err != nil {
		return Snapshot{}, err
	}
	needs := make(map[string]attention.Item, len(report.Items))
	for _, item := range report.Items {
		needs[item.SessionID] = item
	}
	snap := Snapshot{
		GeneratedAt: now.UTC().Format(time.RFC3339),
		WindowHours: int(Window / time.Hour),
		Truncated:   page.NextCursor != "",
		Sessions:    make([]Session, 0, len(page.Sessions)),
	}
	for _, s := range page.Sessions {
		activity := attention.LastActivity(s)
		if item, ok := needs[s.ID]; ok {
			// Attention already folded in the freshest subagent's activity
			// for a parent blocked on one.
			if t, err := time.Parse(time.RFC3339, item.LastActivity); err == nil && t.After(activity) {
				activity = t
			}
		}
		out := Session{
			SessionID:         s.ID,
			Agent:             s.Agent,
			Project:           s.Project,
			Machine:           s.Machine,
			GitBranch:         s.GitBranch,
			Status:            StatusOf(s.TerminationStatus, activity, now),
			Automated:         s.IsAutomated || db.IsAutomatedSessionMetadata(s.SessionKind, s.Entrypoint),
			LastActivity:      activity.UTC().Format(time.RFC3339),
			MessageCount:      s.MessageCount,
			UserMessageCount:  s.UserMessageCount,
			TotalOutputTokens: s.TotalOutputTokens,
			PeakContextTokens: s.PeakContextTokens,
			HasTokenData:      s.HasTotalOutputTokens || s.HasPeakContextTokens,
		}
		if s.StartedAt != nil {
			out.StartedAt = *s.StartedAt
		}
		if item, ok := needs[s.ID]; ok {
			out.Attention = item.Kind
			out.Evidence = item.Evidence
			out.Signal = item.Signal
		}
		snap.Sessions = append(snap.Sessions, out)
	}
	return snap, nil
}

// StatusOf combines a session's recorded ending with how long it has been
// quiet, as the session list's status dot does.
func StatusOf(termination *string, lastActivity, now time.Time) Status {
	age := now.Sub(lastActivity)
	var term parser.TerminationStatus
	if termination != nil {
		term = parser.TerminationStatus(*termination)
	}
	flagged := term == parser.TerminationToolCallPending || term == parser.TerminationTruncated
	switch {
	case term == parser.TerminationAwaitingUser && age < recentlyActiveAfter:
		return StatusWaiting
	case age < freshAfter:
		return StatusWorking
	case age < recentlyActiveAfter:
		return StatusIdle
	case !flagged:
		return StatusQuiet
	case age < staleAfter:
		return StatusStale
	default:
		return StatusUnclean
	}
}
