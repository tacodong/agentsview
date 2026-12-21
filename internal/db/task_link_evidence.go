package db

import (
	"context"
	"fmt"
	"strings"
)

// TaskLinkEvidence is one archived row that may name an external task: a
// tool call (ToolName and Input set) or a session label (Label set).
// internal/vikunja decides which tasks a row names.
type TaskLinkEvidence struct {
	SessionID string
	ToolName  string
	Input     string
	Label     string
}

// TaskLinkEvidenceQuery selects evidence rows.
type TaskLinkEvidenceQuery struct {
	// SessionIDs limits rows to these sessions. Nil reads the whole archive,
	// skipping sessions in the trash; empty non-nil matches nothing.
	SessionIDs []string
	// ToolNames selects tool calls by exact name.
	ToolNames []string
	// ScriptTool and ScriptMarker select script tool calls whose input
	// contains the marker.
	ScriptTool   string
	ScriptMarker string
	// LabelPrefix selects session labels that start with it.
	LabelPrefix string
}

// TaskLinkEvidence reads the rows q selects. It reads stored transcript
// data and labels only and writes nothing.
func (db *DB) TaskLinkEvidence(
	ctx context.Context, q TaskLinkEvidenceQuery,
) ([]TaskLinkEvidence, error) {
	if q.SessionIDs != nil && len(q.SessionIDs) == 0 {
		return nil, nil
	}
	var callConds []string
	var args []any
	if len(q.ToolNames) > 0 {
		callConds = append(callConds, "tc.tool_name IN ("+placeholderList(len(q.ToolNames))+")")
		for _, name := range q.ToolNames {
			args = append(args, name)
		}
	}
	if q.ScriptTool != "" && q.ScriptMarker != "" {
		callConds = append(callConds,
			"(tc.tool_name = ? AND instr(tc.input_json, ?) > 0)")
		args = append(args, q.ScriptTool, q.ScriptMarker)
	}
	scope := func(col string) (string, []any) {
		if q.SessionIDs == nil {
			return " AND EXISTS (SELECT 1 FROM sessions s WHERE s.id = " + col +
				" AND s.deleted_at IS NULL)", nil
		}
		ids := make([]any, len(q.SessionIDs))
		for i, id := range q.SessionIDs {
			ids[i] = id
		}
		return " AND " + col + " IN (" + placeholderList(len(ids)) + ")", ids
	}
	var parts []string
	if len(callConds) > 0 {
		where, scopeArgs := scope("tc.session_id")
		parts = append(parts, `SELECT tc.session_id, tc.tool_name,
			COALESCE(tc.input_json, ''), ''
			FROM tool_calls tc
			WHERE (`+strings.Join(callConds, " OR ")+`)`+where)
		args = append(args, scopeArgs...)
	}
	if q.LabelPrefix != "" {
		where, scopeArgs := scope("sl.session_id")
		parts = append(parts, `SELECT sl.session_id, '', '', sl.label
			FROM session_labels sl
			WHERE substr(sl.label, 1, ?) = ?`+where)
		args = append(args, len(q.LabelPrefix), q.LabelPrefix)
		args = append(args, scopeArgs...)
	}
	if len(parts) == 0 {
		return nil, nil
	}
	rows, err := db.getReader().QueryContext(ctx, strings.Join(parts, " UNION ALL "), args...)
	if err != nil {
		return nil, fmt.Errorf("reading task link evidence: %w", err)
	}
	defer rows.Close()
	var out []TaskLinkEvidence
	for rows.Next() {
		var e TaskLinkEvidence
		if err := rows.Scan(&e.SessionID, &e.ToolName, &e.Input, &e.Label); err != nil {
			return nil, fmt.Errorf("scanning task link evidence: %w", err)
		}
		out = append(out, e)
	}
	return out, rows.Err()
}
