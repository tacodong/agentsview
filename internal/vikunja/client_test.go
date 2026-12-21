package vikunja

import (
	"net/http"
	"net/http/httptest"
	"sync"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// fakeVikunja serves task reads and records each request.
type fakeVikunja struct {
	mu       sync.Mutex
	requests []*http.Request
	status   int
	body     map[string]string
}

func (f *fakeVikunja) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	f.mu.Lock()
	f.requests = append(f.requests, r)
	status := f.status
	f.mu.Unlock()
	if status != 0 {
		w.WriteHeader(status)
		return
	}
	body, ok := f.body[r.URL.Path]
	if !ok {
		w.WriteHeader(http.StatusNotFound)
		return
	}
	_, _ = w.Write([]byte(body))
}

func (f *fakeVikunja) count() int {
	f.mu.Lock()
	defer f.mu.Unlock()
	return len(f.requests)
}

func TestClientReadsTasksWithToken(t *testing.T) {
	fake := &fakeVikunja{body: map[string]string{
		"/api/v1/tasks/3": `{"id":3,"title":"Ship the docs","done":true,"description":"long"}`,
		"/api/v1/tasks/4": `{"id":4,"title":"Fix the build","done":false}`,
		// A response naming another task is not trusted.
		"/api/v1/tasks/5": `{"id":6,"title":"Wrong task"}`,
	}}
	srv := httptest.NewServer(fake)
	t.Cleanup(srv.Close)

	c := NewClient(srv.URL, "read-token", srv.Client())
	got := c.Tasks(t.Context(), []int64{3, 4, 5, 9, 3})

	assert.Equal(t, map[int64]Task{
		3: {ID: 3, Title: "Ship the docs", Done: true},
		4: {ID: 4, Title: "Fix the build"},
	}, got)
	require.Equal(t, 4, fake.count(), "one read per distinct task")
	for _, r := range fake.requests {
		assert.Equal(t, http.MethodGet, r.Method)
		assert.Equal(t, "Bearer read-token", r.Header.Get("Authorization"))
	}
}

func TestClientCachesSuccessAndFailure(t *testing.T) {
	fake := &fakeVikunja{body: map[string]string{
		"/api/v1/tasks/3": `{"id":3,"title":"Ship the docs"}`,
	}}
	srv := httptest.NewServer(fake)
	t.Cleanup(srv.Close)
	now := time.Date(2026, 1, 2, 3, 4, 5, 0, time.UTC)
	c := NewClient(srv.URL, "read-token", srv.Client())
	c.now = func() time.Time { return now }

	c.Tasks(t.Context(), []int64{3, 7})
	require.Equal(t, 2, fake.count())

	// Within the failure window neither task is read again.
	now = now.Add(failTTL - time.Second)
	got := c.Tasks(t.Context(), []int64{3, 7})
	assert.Equal(t, map[int64]Task{3: {ID: 3, Title: "Ship the docs"}}, got)
	assert.Equal(t, 2, fake.count())

	// After it, only the failed task is retried.
	now = now.Add(2 * time.Second)
	c.Tasks(t.Context(), []int64{3, 7})
	assert.Equal(t, 3, fake.count())
	assert.Equal(t, "/api/v1/tasks/7", fake.requests[2].URL.Path)

	// After the cache window, the title is read again.
	now = now.Add(cacheTTL)
	c.Tasks(t.Context(), []int64{3})
	assert.Equal(t, 4, fake.count())
}

func TestClientLeavesOutUnauthorizedTasks(t *testing.T) {
	fake := &fakeVikunja{status: http.StatusUnauthorized}
	srv := httptest.NewServer(fake)
	t.Cleanup(srv.Close)

	got := NewClient(srv.URL, "expired", srv.Client()).Tasks(t.Context(), []int64{3})
	assert.Empty(t, got)
}
