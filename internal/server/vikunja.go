package server

import (
	"cmp"
	"context"
	"log"
	"net/http"
	"slices"
	"strconv"
	"strings"
	gosync "sync"

	"github.com/danielgtaylor/huma/v2"

	"go.kenn.io/agentsview/internal/db"
	"go.kenn.io/agentsview/internal/vikunja"
)

// Vikunja task links. The routes only read: the archive for links and,
// when a token is configured, Vikunja for titles. Manual links are session
// labels written through the existing labels route. The routes are hidden
// from the OpenAPI contract so these fork-only endpoints leave the contract
// digest, and the API version records that track it, as upstream has them.

const (
	// maxLinkSessions bounds the sessions one links request may name.
	maxLinkSessions = 200
	// maxTaskSessions bounds the sessions listed for one task.
	maxTaskSessions = 200
)

// vikunjaState holds the title client for the configured Vikunja, rebuilt
// when the URL or token changes so its cache never mixes instances.
type vikunjaState struct {
	mu     gosync.Mutex
	base   string
	token  string
	client *vikunja.Client
}

// vikunjaClient returns the base URL, and a title client when a token is
// configured.
func (s *Server) vikunjaClient() (string, *vikunja.Client) {
	if s.cfg.Vikunja.Validate() != nil {
		return "", nil
	}
	base := s.cfg.Vikunja.BaseURL()
	token := strings.TrimSpace(s.cfg.Vikunja.Token)
	st := &s.vikunja
	st.mu.Lock()
	defer st.mu.Unlock()
	if st.base != base || st.token != token {
		st.base, st.token, st.client = base, token, nil
		if base != "" && token != "" {
			st.client = vikunja.NewClient(base, token, s.vikunjaHTTP)
		}
	}
	return base, st.client
}

func (s *Server) registerVikunjaRoutes() {
	s.handleHTTP(&huma.Operation{
		Method:  http.MethodGet,
		Path:    "/api/v1/vikunja/links",
		Summary: "List the Vikunja tasks sessions are linked to",
		Hidden:  true,
	}, s.handleVikunjaLinks)
	s.handleHTTP(&huma.Operation{
		Method:  http.MethodGet,
		Path:    "/api/v1/vikunja/tasks/{id}/sessions",
		Summary: "List the sessions linked to a Vikunja task",
		Hidden:  true,
	}, s.handleVikunjaTaskSessions)
	s.registerVikunjaUsageRoute()
}

// vikunjaTask is a linked task as the UI shows it. Title and Done are set
// only when Vikunja returned the task.
type vikunjaTask struct {
	TaskID  int64            `json:"task_id"`
	Sources []vikunja.Source `json:"sources,omitempty"`
	URL     string           `json:"url,omitempty"`
	Title   string           `json:"title,omitempty"`
	Done    *bool            `json:"done,omitempty"`
}

type vikunjaLinksResponse struct {
	// BaseURL is the configured Vikunja, or empty.
	BaseURL string `json:"base_url"`
	// Titles reports whether titles are read from Vikunja.
	Titles   bool                     `json:"titles"`
	Sessions map[string][]vikunjaTask `json:"sessions"`
}

type vikunjaTaskSession struct {
	ID        string           `json:"id"`
	Title     string           `json:"title"`
	Agent     string           `json:"agent"`
	Project   string           `json:"project"`
	StartedAt string           `json:"started_at,omitempty"`
	EndedAt   string           `json:"ended_at,omitempty"`
	Sources   []vikunja.Source `json:"sources"`
}

type vikunjaTaskSessionsResponse struct {
	BaseURL   string               `json:"base_url"`
	Task      vikunjaTask          `json:"task"`
	Sessions  []vikunjaTaskSession `json:"sessions"`
	Truncated bool                 `json:"truncated"`
}

func (s *Server) handleVikunjaLinks(w http.ResponseWriter, r *http.Request) {
	ids := r.URL.Query()["session"]
	if len(ids) > maxLinkSessions {
		writeError(w, http.StatusBadRequest,
			"at most "+strconv.Itoa(maxLinkSessions)+" sessions per request")
		return
	}
	base, client := s.vikunjaClient()
	resp := vikunjaLinksResponse{BaseURL: base, Titles: client != nil, Sessions: map[string][]vikunjaTask{}}
	local, ok := s.db.(*db.DB)
	if !ok || len(ids) == 0 {
		// Links come from the local archive's tool calls; a remote
		// mirror serves none.
		writeJSON(w, http.StatusOK, resp)
		return
	}
	links, err := s.vikunjaLinks(r.Context(), local, ids)
	if err != nil {
		s.vikunjaFailed(w, r, err)
		return
	}
	var taskIDs []int64
	for _, list := range links {
		for _, link := range list {
			taskIDs = append(taskIDs, link.TaskID)
		}
	}
	tasks := s.vikunjaTitles(r.Context(), client, taskIDs)
	for sessionID, list := range links {
		out := make([]vikunjaTask, len(list))
		for i, link := range list {
			out[i] = describeTask(base, link.TaskID, link.Sources, tasks)
		}
		resp.Sessions[sessionID] = out
	}
	writeJSON(w, http.StatusOK, resp)
}

func (s *Server) handleVikunjaTaskSessions(w http.ResponseWriter, r *http.Request) {
	taskID, err := strconv.ParseInt(r.PathValue("id"), 10, 64)
	if err != nil || taskID <= 0 {
		writeError(w, http.StatusBadRequest, "invalid task id")
		return
	}
	local, ok := s.db.(*db.DB)
	if !ok {
		writeError(w, http.StatusNotImplemented, "not available in remote mode")
		return
	}
	base, client := s.vikunjaClient()
	links, err := s.vikunjaLinks(r.Context(), local, nil)
	if err != nil {
		s.vikunjaFailed(w, r, err)
		return
	}
	sources := map[string][]vikunja.Source{}
	for sessionID, list := range links {
		for _, link := range list {
			if link.TaskID == taskID {
				sources[sessionID] = link.Sources
			}
		}
	}
	resp := vikunjaTaskSessionsResponse{
		BaseURL:  base,
		Task:     describeTask(base, taskID, nil, s.vikunjaTitles(r.Context(), client, []int64{taskID})),
		Sessions: []vikunjaTaskSession{},
	}
	if len(sources) > 0 {
		ids := make([]string, 0, len(sources))
		for id := range sources {
			ids = append(ids, id)
		}
		page, err := local.ListSessions(r.Context(), db.SessionFilter{
			IDs:             ids,
			IncludeChildren: true,
			Flat:            true,
			AutomatedScope:  "all",
			IncludeEmpty:    true,
			Limit:           maxTaskSessions,
		})
		if err != nil {
			s.vikunjaFailed(w, r, err)
			return
		}
		for _, sess := range page.Sessions {
			resp.Sessions = append(resp.Sessions, vikunjaTaskSession{
				ID:        sess.ID,
				Title:     sessionTitle(sess),
				Agent:     sess.Agent,
				Project:   sess.Project,
				StartedAt: deref(sess.StartedAt),
				EndedAt:   deref(sess.EndedAt),
				Sources:   sources[sess.ID],
			})
		}
		slices.SortStableFunc(resp.Sessions, func(a, b vikunjaTaskSession) int {
			return cmp.Or(cmp.Compare(b.StartedAt, a.StartedAt), cmp.Compare(a.ID, b.ID))
		})
		resp.Truncated = len(ids) > maxTaskSessions
	}
	writeJSON(w, http.StatusOK, resp)
}

func (s *Server) vikunjaLinks(
	ctx context.Context, local *db.DB, sessionIDs []string,
) (map[string][]vikunja.Link, error) {
	rows, err := local.TaskLinkEvidence(ctx, vikunja.EvidenceQuery(sessionIDs))
	if err != nil {
		return nil, err
	}
	return vikunja.Links(rows), nil
}

func (s *Server) vikunjaTitles(
	ctx context.Context, client *vikunja.Client, ids []int64,
) map[int64]vikunja.Task {
	if client == nil || len(ids) == 0 {
		return nil
	}
	return client.Tasks(ctx, ids)
}

func (s *Server) vikunjaFailed(w http.ResponseWriter, r *http.Request, err error) {
	if r.Context().Err() != nil {
		return
	}
	log.Printf("vikunja links: %v", err)
	writeError(w, http.StatusInternalServerError, "could not read task links")
}

func describeTask(
	base string, id int64, sources []vikunja.Source, tasks map[int64]vikunja.Task,
) vikunjaTask {
	out := vikunjaTask{TaskID: id, Sources: sources}
	if base != "" {
		out.URL = base + "/tasks/" + strconv.FormatInt(id, 10)
	}
	if task, ok := tasks[id]; ok {
		out.Title = task.Title
		done := task.Done
		out.Done = &done
	}
	return out
}

func sessionTitle(sess db.Session) string {
	if sess.DisplayName != nil && strings.TrimSpace(*sess.DisplayName) != "" {
		return *sess.DisplayName
	}
	if sess.FirstMessage != nil {
		return *sess.FirstMessage
	}
	return ""
}

func deref(p *string) string {
	if p == nil {
		return ""
	}
	return *p
}
