package server

import (
	"cmp"
	"context"
	"net/http"
	"slices"

	"github.com/danielgtaylor/huma/v2"

	"go.kenn.io/agentsview/internal/db"
	"go.kenn.io/agentsview/internal/money"
	"go.kenn.io/agentsview/internal/vikunja"
)

// registerVikunjaUsageRoute adds the per-task usage route. It is hidden from
// the OpenAPI contract like the other Vikunja routes.
func (s *Server) registerVikunjaUsageRoute() {
	huma.Register(s.api, huma.Operation{
		OperationID: "get-vikunja-usage",
		Method:      http.MethodGet,
		Path:        "/api/v1/vikunja/usage",
		Summary:     "Sum usage by linked Vikunja task",
		Hidden:      true,
	}, s.humaVikunjaUsage)
}

// vikunjaTaskUsage is the usage of every session that worked on one task.
type vikunjaTaskUsage struct {
	vikunjaTask
	Sessions            int         `json:"sessions"`
	InputTokens         int         `json:"input_tokens"`
	OutputTokens        int         `json:"output_tokens"`
	CacheCreationTokens int         `json:"cache_creation_tokens"`
	CacheReadTokens     int         `json:"cache_read_tokens"`
	Cost                money.Money `json:"cost"`
}

type vikunjaUsageResponse struct {
	// Tasks lists linked tasks, most prompt tokens first. A session linked
	// to several tasks counts in full under each, so rows can add up to more
	// than the range's total.
	Tasks []vikunjaTaskUsage `json:"tasks"`
	// Sessions counts the sessions with usage in range, LinkedSessions those
	// that count under at least one task.
	Sessions       int `json:"sessions"`
	LinkedSessions int `json:"linked_sessions"`
}

func (s *Server) humaVikunjaUsage(
	ctx context.Context, in *UsageFilterInput,
) (*jsonOutput[vikunjaUsageResponse], error) {
	local, ok := s.db.(*db.DB)
	if !ok {
		return nil, huma.Error501NotImplemented("not available in remote mode")
	}
	f, err := s.usageFilterFromInput(ctx, *in)
	if err != nil {
		return nil, err
	}
	f.Breakdowns = false
	f.BranchBreakdowns = false
	resp, err := s.vikunjaUsage(ctx, local, f)
	if err != nil {
		if handled := handleHumaContextError(err); handled != nil {
			return nil, handled
		}
		return nil, internalError("vikunja usage error", err)
	}
	return &jsonOutput[vikunjaUsageResponse]{Body: *resp}, nil
}

func (s *Server) vikunjaUsage(
	ctx context.Context, local *db.DB, f db.UsageFilter,
) (*vikunjaUsageResponse, error) {
	entries, err := local.UsageBySession(ctx, f)
	if err != nil {
		return nil, err
	}
	links, err := s.vikunjaLinks(ctx, local, nil)
	if err != nil {
		return nil, err
	}
	parents, err := local.DelegatedSessionParents(ctx)
	if err != nil {
		return nil, err
	}
	resp := &vikunjaUsageResponse{Tasks: []vikunjaTaskUsage{}, Sessions: len(entries)}
	byTask := make(map[int64]*vikunjaTaskUsage)
	for _, entry := range entries {
		taskIDs := sessionTaskIDs(entry.SessionID, links, parents)
		if len(taskIDs) > 0 {
			resp.LinkedSessions++
		}
		for id := range taskIDs {
			row := byTask[id]
			if row == nil {
				row = &vikunjaTaskUsage{}
				byTask[id] = row
			}
			row.Sessions++
			row.InputTokens += entry.InputTokens
			row.OutputTokens += entry.OutputTokens
			row.CacheCreationTokens += entry.CacheCreationTokens
			row.CacheReadTokens += entry.CacheReadTokens
			if row.Cost, err = money.Add(row.Cost, entry.Cost); err != nil {
				return nil, err
			}
		}
	}
	ids := make([]int64, 0, len(byTask))
	for id := range byTask {
		ids = append(ids, id)
	}
	base, client := s.vikunjaClient()
	titles := s.vikunjaTitles(ctx, client, ids)
	for id, row := range byTask {
		row.vikunjaTask = describeTask(base, id, nil, titles)
		resp.Tasks = append(resp.Tasks, *row)
	}
	slices.SortFunc(resp.Tasks, func(a, b vikunjaTaskUsage) int {
		return cmp.Or(
			cmp.Compare(b.promptTokens(), a.promptTokens()),
			cmp.Compare(a.TaskID, b.TaskID))
	})
	return resp, nil
}

func (u vikunjaTaskUsage) promptTokens() int {
	return u.InputTokens + u.CacheCreationTokens + u.CacheReadTokens
}

// sessionTaskIDs returns the tasks a session's usage counts under: its own
// links and those of the sessions it worked for. As in the session usage
// rollup, a subagent works for its parent, and a fork does only when its
// parent is itself delegated.
func sessionTaskIDs(
	sessionID string,
	links map[string][]vikunja.Link,
	parents map[string]db.SessionParent,
) map[int64]struct{} {
	out := make(map[int64]struct{})
	// Forks climbed since the last subagent. Their parents' links apply only
	// if the climb reaches another subagent.
	var pending []vikunja.Link
	seen := make(map[string]struct{})
	add := func(list []vikunja.Link) {
		for _, link := range list {
			out[link.TaskID] = struct{}{}
		}
	}
	add(links[sessionID])
	for id := sessionID; ; {
		if _, ok := seen[id]; ok {
			return out
		}
		seen[id] = struct{}{}
		parent, ok := parents[id]
		if !ok {
			return out
		}
		id = parent.ParentID
		if parent.Relationship == "subagent" {
			add(pending)
			pending = nil
			add(links[id])
		} else {
			pending = append(pending, links[id]...)
		}
	}
}
