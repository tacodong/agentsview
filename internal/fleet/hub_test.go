package fleet

import (
	"context"
	"errors"
	"sync/atomic"
	"testing"
	"testing/synctest"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func snapshotOf(ids ...string) Snapshot {
	snap := Snapshot{GeneratedAt: "2026-03-02T12:00:00Z", WindowHours: 48, Sessions: []Session{}}
	for _, id := range ids {
		snap.Sessions = append(snap.Sessions, Session{SessionID: id, Agent: "codex", Status: StatusQuiet})
	}
	return snap
}

func localOf(ids ...string) FetchFunc {
	return func(context.Context) (Snapshot, error) { return snapshotOf(ids...), nil }
}

func sessionIDs(m Machine) []string {
	ids := []string{}
	for _, s := range m.Sessions {
		ids = append(ids, s.SessionID)
	}
	return ids
}

// The view lists this machine first, then each host. A host fetch is reused
// until RefreshAfter passes, and a failed fetch keeps the last good sessions
// with the failure beside them.
func TestHubViewCachesAndKeepsLastGoodSnapshot(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		var calls atomic.Int32
		fail := atomic.Bool{}
		remote := Remote{
			Name: "laptop",
			Fetch: func(context.Context) (Snapshot, error) {
				calls.Add(1)
				if fail.Load() {
					return Snapshot{}, errors.New("ssh: raw remote detail")
				}
				return snapshotOf("remote-1"), nil
			},
			Summarize: func(error) string { return "host is unreachable" },
		}
		hub := NewHub("desk", localOf("local-1"), []Remote{remote})

		view, err := hub.View(t.Context())
		require.NoError(t, err)
		require.Len(t, view.Machines, 2)
		assert.Equal(t, Machine{
			Name: "desk", Local: true, State: StateOK, FetchedAt: "2026-03-02T12:00:00Z",
			Sessions: snapshotOf("local-1").Sessions,
		}, view.Machines[0])
		assert.Equal(t, "laptop", view.Machines[1].Name)
		assert.Equal(t, StateOK, view.Machines[1].State)
		assert.Equal(t, []string{"remote-1"}, sessionIDs(view.Machines[1]))

		_, err = hub.View(t.Context())
		require.NoError(t, err)
		assert.Equal(t, int32(1), calls.Load(), "a fresh fetch is reused")

		fail.Store(true)
		time.Sleep(RefreshAfter)
		view, err = hub.View(t.Context())
		require.NoError(t, err)
		assert.Equal(t, int32(2), calls.Load())
		assert.Equal(t, StateError, view.Machines[1].State)
		assert.Equal(t, "host is unreachable", view.Machines[1].Error)
		assert.Equal(t, []string{"remote-1"}, sessionIDs(view.Machines[1]), "last good sessions stay")
	})
}

// A slow fetch does not hold the page: the view answers as pending after a
// short wait, and a later view shows the result once the fetch finishes.
func TestHubViewAnswersBeforeASlowFetchFinishes(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		release := make(chan struct{})
		var calls atomic.Int32
		remote := Remote{Name: "linux-box", Fetch: func(ctx context.Context) (Snapshot, error) {
			calls.Add(1)
			select {
			case <-release:
				return snapshotOf("remote-1"), nil
			case <-ctx.Done():
				return Snapshot{}, ctx.Err()
			}
		}}
		hub := NewHub("desk", localOf(), []Remote{remote})

		view, err := hub.View(t.Context())
		require.NoError(t, err)
		assert.Equal(t, StatePending, view.Machines[1].State)
		assert.Empty(t, view.Machines[1].Sessions)

		// A second viewer joins the running fetch rather than starting one.
		_, err = hub.View(t.Context())
		require.NoError(t, err)
		assert.Equal(t, int32(1), calls.Load())

		close(release)
		synctest.Wait()
		view, err = hub.View(t.Context())
		require.NoError(t, err)
		assert.Equal(t, StateOK, view.Machines[1].State)
		assert.Equal(t, []string{"remote-1"}, sessionIDs(view.Machines[1]))
	})
}

// A fetch that never answers ends at fetchTimeout and reports an error.
func TestHubFetchTimesOut(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		remote := Remote{Name: "linux-box", Fetch: func(ctx context.Context) (Snapshot, error) {
			<-ctx.Done()
			return Snapshot{}, ctx.Err()
		}}
		hub := NewHub("desk", localOf(), []Remote{remote})

		_, err := hub.View(t.Context())
		require.NoError(t, err)
		time.Sleep(fetchTimeout)
		synctest.Wait()
		view, err := hub.View(t.Context())
		require.NoError(t, err)
		assert.Equal(t, StateError, view.Machines[1].State)
		assert.Equal(t, "could not fetch sessions from this machine", view.Machines[1].Error)
		// Let the fetch this view started time out before the bubble ends.
		time.Sleep(fetchTimeout)
		synctest.Wait()
	})
}
