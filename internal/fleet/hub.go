package fleet

import (
	"context"
	"log"
	"slices"
	"sync"
	"time"
)

// Hub timings. Fetches run over SSH, and the first one to a host may upload
// agentsview there, so a fetch gets far longer than a page waits for it.
const (
	// RefreshAfter is how old a host's last fetch attempt may be before a
	// view starts another.
	RefreshAfter = time.Minute
	// fetchTimeout bounds one fetch, including a first-time install.
	fetchTimeout = 5 * time.Minute
	// viewWait is how long a view waits for fetches it started or joined
	// before answering with what it has.
	viewWait = 20 * time.Second
)

// MachineState says where a machine's sessions in a View came from.
type MachineState string

const (
	// StateOK: the sessions are from the latest fetch, which succeeded.
	StateOK MachineState = "ok"
	// StatePending: no fetch has finished yet.
	StatePending MachineState = "pending"
	// StateError: the latest fetch failed; the sessions, if any, are from
	// the last fetch that succeeded.
	StateError MachineState = "error"
)

// Machine is one machine's part of the combined view.
type Machine struct {
	// Name is the hub's name for the machine: its fleet_hosts host, or the
	// hub's own machine name.
	Name  string       `json:"name"`
	Local bool         `json:"local"`
	State MachineState `json:"state"`
	// Error summarizes the latest failure without remote output.
	Error string `json:"error,omitempty"`
	// FetchedAt is when Sessions were collected.
	FetchedAt string    `json:"fetched_at,omitempty"`
	Truncated bool      `json:"truncated"`
	Sessions  []Session `json:"sessions"`
}

// View is the combined fleet view.
type View struct {
	GeneratedAt string    `json:"generated_at"`
	WindowHours int       `json:"window_hours"`
	Machines    []Machine `json:"machines"`
}

// FetchFunc collects one machine's snapshot.
type FetchFunc func(ctx context.Context) (Snapshot, error)

// Remote is a machine the hub fetches from.
type Remote struct {
	Name  string
	Fetch FetchFunc
	// Summarize turns a fetch error into text safe to show; nil shows a
	// generic message.
	Summarize func(error) string
}

// Hub combines this machine's snapshot with cached snapshots fetched from
// remote machines. It holds them in memory only.
type Hub struct {
	localName string
	local     FetchFunc
	hosts     []*host
	now       func() time.Time
}

type host struct {
	remote Remote

	mu          sync.Mutex
	attemptedAt time.Time
	inflight    chan struct{}
	snap        *Snapshot
	err         string
}

// NewHub returns a hub for the local machine and remotes.
func NewHub(localName string, local FetchFunc, remotes []Remote) *Hub {
	h := &Hub{localName: localName, local: local, now: time.Now}
	for _, r := range remotes {
		h.hosts = append(h.hosts, &host{remote: r})
	}
	return h
}

// View collects the local snapshot, refreshes remote snapshots older than
// RefreshAfter, and waits a short while for those fetches. A host whose
// fetch is still running answers with its last snapshot, or as pending.
func (h *Hub) View(ctx context.Context) (View, error) {
	now := h.now()
	var waits []chan struct{}
	for _, hs := range h.hosts {
		if done := hs.refresh(now); done != nil {
			waits = append(waits, done)
		}
	}

	local, err := h.local(ctx)
	if err != nil {
		return View{}, err
	}

	wait, cancel := context.WithTimeout(ctx, viewWait)
	defer cancel()
	for _, done := range waits {
		select {
		case <-done:
		case <-wait.Done():
		}
	}
	if err := ctx.Err(); err != nil {
		return View{}, err
	}

	view := View{
		GeneratedAt: now.UTC().Format(time.RFC3339),
		WindowHours: int(Window / time.Hour),
		Machines: []Machine{{
			Name:      h.localName,
			Local:     true,
			State:     StateOK,
			FetchedAt: local.GeneratedAt,
			Truncated: local.Truncated,
			Sessions:  local.Sessions,
		}},
	}
	for _, hs := range h.hosts {
		view.Machines = append(view.Machines, hs.machine())
	}
	return view, nil
}

// refresh starts a fetch when none is running and the last attempt is older
// than RefreshAfter. It returns the running fetch's done channel, if any.
func (hs *host) refresh(now time.Time) chan struct{} {
	hs.mu.Lock()
	defer hs.mu.Unlock()
	if hs.inflight != nil {
		return hs.inflight
	}
	if !hs.attemptedAt.IsZero() && now.Sub(hs.attemptedAt) < RefreshAfter {
		return nil
	}
	hs.attemptedAt = now
	done := make(chan struct{})
	hs.inflight = done
	go hs.fetch(done)
	return done
}

// fetch belongs to no single viewer: several page loads share it, and the
// viewer that started it may leave before a slow first install finishes. It
// therefore runs on its own context, bounded by fetchTimeout.
func (hs *host) fetch(done chan struct{}) {
	ctx, cancel := context.WithTimeout(context.Background(), fetchTimeout)
	defer cancel()
	snap, err := hs.remote.Fetch(ctx)

	hs.mu.Lock()
	defer hs.mu.Unlock()
	defer close(done)
	hs.inflight = nil
	if err != nil {
		log.Printf("fleet: fetching %s: %v", hs.remote.Name, err)
		hs.err = "could not fetch sessions from this machine"
		if hs.remote.Summarize != nil {
			hs.err = hs.remote.Summarize(err)
		}
		return
	}
	hs.err = ""
	hs.snap = &snap
}

func (hs *host) machine() Machine {
	hs.mu.Lock()
	defer hs.mu.Unlock()
	m := Machine{Name: hs.remote.Name, Sessions: []Session{}}
	switch {
	case hs.err != "":
		m.State = StateError
		m.Error = hs.err
	case hs.snap == nil:
		m.State = StatePending
	default:
		m.State = StateOK
	}
	if hs.snap != nil {
		m.FetchedAt = hs.snap.GeneratedAt
		m.Truncated = hs.snap.Truncated
		m.Sessions = slices.Clone(hs.snap.Sessions)
	}
	return m
}
