package db

import (
	"context"
	"fmt"
)

// UsageBySession returns every filtered session's usage, unranked and
// without the row limit GetTopSessionsByCost applies, for callers that sum
// sessions into groups of their own.
func (db *DB) UsageBySession(
	ctx context.Context, filter UsageFilter,
) ([]TopSessionEntry, error) {
	snapshot, facts, _, err := db.queryUsageRollups(
		ctx, filter, usageQueryKindToken, false, 0)
	if err != nil {
		return nil, err
	}
	return foldUsageTopSessions(snapshot.Sessions, facts.Groups, filter)
}

// SessionParent is a session's parent and how the two are related.
type SessionParent struct {
	ParentID     string
	Relationship string
}

// DelegatedSessionParents maps each subagent and fork session to its parent,
// skipping sessions in the trash.
func (db *DB) DelegatedSessionParents(
	ctx context.Context,
) (map[string]SessionParent, error) {
	rows, err := db.getReader().QueryContext(ctx, `
		SELECT id, parent_session_id, relationship_type
		FROM sessions
		WHERE relationship_type IN ('subagent', 'fork')
			AND COALESCE(parent_session_id, '') != ''
			AND deleted_at IS NULL`)
	if err != nil {
		return nil, fmt.Errorf("reading session parents: %w", err)
	}
	defer rows.Close()
	out := make(map[string]SessionParent)
	for rows.Next() {
		var id string
		var parent SessionParent
		if err := rows.Scan(&id, &parent.ParentID, &parent.Relationship); err != nil {
			return nil, fmt.Errorf("scanning session parent: %w", err)
		}
		out[id] = parent
	}
	return out, rows.Err()
}
