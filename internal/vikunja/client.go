package vikunja

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"log"
	"net/http"
	"slices"
	"strconv"
	"sync"
	"time"
)

// Task is the part of a Vikunja task AgentsView shows.
type Task struct {
	ID    int64  `json:"id"`
	Title string `json:"title"`
	Done  bool   `json:"done"`
}

const (
	// cacheTTL is how long a fetched title is reused.
	cacheTTL = 5 * time.Minute
	// failTTL is how long a failed fetch waits before it is retried, so an
	// unreachable Vikunja is not asked again on every page view.
	failTTL = time.Minute
	// requestTimeout bounds one task read.
	requestTimeout = 5 * time.Second
	// maxConcurrent bounds parallel task reads.
	maxConcurrent = 4
	// maxBody bounds a task response; a task with a long description is
	// still far below it.
	maxBody = 4 << 20
)

type cached struct {
	task    Task
	ok      bool
	expires time.Time
}

// Client reads task titles from Vikunja's API with a token. It sends only
// GET requests. The token goes in the Authorization header and is never
// logged.
type Client struct {
	base  string
	token string
	http  *http.Client
	now   func() time.Time

	mu      sync.Mutex
	cache   map[int64]cached
	lastLog time.Time
}

// NewClient returns a client for the Vikunja at base, which has no
// trailing slash. A nil hc uses a client with a request timeout.
func NewClient(base, token string, hc *http.Client) *Client {
	if hc == nil {
		hc = &http.Client{Timeout: requestTimeout}
	}
	return &Client{base: base, token: token, http: hc, now: time.Now, cache: map[int64]cached{}}
}

// Tasks returns the tasks it could read, keyed by ID. A task that could
// not be read is left out; the caller shows its ID alone.
func (c *Client) Tasks(ctx context.Context, ids []int64) map[int64]Task {
	out := make(map[int64]Task, len(ids))
	var todo []int64
	now := c.now()
	c.mu.Lock()
	for _, id := range ids {
		if _, seen := out[id]; seen {
			continue
		}
		if e, ok := c.cache[id]; ok && now.Before(e.expires) {
			if e.ok {
				out[id] = e.task
			}
			continue
		}
		if !slices.Contains(todo, id) {
			todo = append(todo, id)
		}
	}
	c.mu.Unlock()

	var wg sync.WaitGroup
	var outMu sync.Mutex
	sem := make(chan struct{}, maxConcurrent)
	for _, id := range todo {
		wg.Go(func() {
			select {
			case sem <- struct{}{}:
			case <-ctx.Done():
				return
			}
			defer func() { <-sem }()
			task, err := c.fetch(ctx, id)
			if ctx.Err() != nil {
				return
			}
			c.store(id, task, err)
			if err == nil {
				outMu.Lock()
				out[id] = task
				outMu.Unlock()
			}
		})
	}
	wg.Wait()
	return out
}

func (c *Client) store(id int64, task Task, err error) {
	now := c.now()
	c.mu.Lock()
	defer c.mu.Unlock()
	if err != nil {
		c.cache[id] = cached{expires: now.Add(failTTL)}
		// One line per failure window is enough to diagnose a bad token or
		// an unreachable server without filling the log.
		if now.Sub(c.lastLog) >= failTTL {
			c.lastLog = now
			log.Printf("vikunja: reading task titles: %v", err)
		}
		return
	}
	c.cache[id] = cached{task: task, ok: true, expires: now.Add(cacheTTL)}
}

func (c *Client) fetch(ctx context.Context, id int64) (Task, error) {
	ctx, cancel := context.WithTimeout(ctx, requestTimeout)
	defer cancel()
	req, err := http.NewRequestWithContext(ctx, http.MethodGet,
		c.base+"/api/v1/tasks/"+strconv.FormatInt(id, 10), nil)
	if err != nil {
		return Task{}, fmt.Errorf("task %d: building request: %w", id, err)
	}
	req.Header.Set("Authorization", "Bearer "+c.token)
	req.Header.Set("Accept", "application/json")
	resp, err := c.http.Do(req)
	if err != nil {
		// The transport error names the URL, which carries no secret.
		return Task{}, fmt.Errorf("task %d: %w", id, err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return Task{}, fmt.Errorf("task %d: HTTP %d", id, resp.StatusCode)
	}
	var task Task
	if err := json.NewDecoder(io.LimitReader(resp.Body, maxBody)).Decode(&task); err != nil {
		return Task{}, fmt.Errorf("task %d: decoding response: %w", id, err)
	}
	if task.ID != id {
		return Task{}, fmt.Errorf("task %d: response names task %d", id, task.ID)
	}
	return task, nil
}
