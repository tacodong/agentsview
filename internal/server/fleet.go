package server

import (
	"context"
	"log"
	"net/http"
	"strings"
	gosync "sync"
	"time"

	"github.com/danielgtaylor/huma/v2"

	"go.kenn.io/agentsview/internal/fleet"
	"go.kenn.io/agentsview/internal/remotesource"
	"go.kenn.io/agentsview/internal/remotesync"
)

// fleetState holds the fleet hub, built on first use from the config the
// daemon started with. fleet_hosts is file-only, so a change needs a restart.
type fleetState struct {
	once gosync.Once
	hub  *fleet.Hub
	err  error
}

// registerFleetRoute serves the fleet view. Like the attention route, it is
// hidden from the OpenAPI contract so this fork-only endpoint leaves the
// contract digest as upstream has it.
func (s *Server) registerFleetRoute() {
	s.handleHTTP(&huma.Operation{
		Method:  http.MethodGet,
		Path:    "/api/v1/fleet",
		Summary: "List recent sessions on this machine and the configured fleet hosts",
		Hidden:  true,
	}, s.handleFleet)
}

func (s *Server) fleetHub() (*fleet.Hub, error) {
	s.fleet.once.Do(func() {
		s.mu.RLock()
		cfg := s.cfg
		s.mu.RUnlock()
		if err := cfg.ValidateFleetHosts(); err != nil {
			s.fleet.err = err
			return
		}
		opts := remotesource.Options{Version: s.version.Version, DataDir: cfg.DataDir}
		remotes := make([]fleet.Remote, 0, len(cfg.FleetHosts))
		for _, h := range cfg.FleetHosts {
			remotes = append(remotes, fleet.Remote{
				Name: h.Host,
				// A new source per fetch probes the remote binary again, so
				// an upgrade or a removed binary on the remote is picked up.
				Fetch: func(ctx context.Context) (fleet.Snapshot, error) {
					src, err := remotesource.SSH(h.Host, h.SSHDestination(), opts)
					if err != nil {
						return fleet.Snapshot{}, err
					}
					return src.Fleet(ctx)
				},
				Summarize: fleetFailure,
			})
		}
		local := func(ctx context.Context) (fleet.Snapshot, error) {
			return fleet.Collect(ctx, s.db, time.Now())
		}
		name := cfg.LocalMachineName
		if name == "" {
			name = cfg.LocalSessionMachine()
		}
		s.fleet.hub = fleet.NewHub(name, local, remotes)
	})
	return s.fleet.hub, s.fleet.err
}

func (s *Server) handleFleet(w http.ResponseWriter, r *http.Request) {
	hub, err := s.fleetHub()
	if err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	view, err := hub.View(r.Context())
	if err != nil {
		if r.Context().Err() != nil {
			return
		}
		log.Printf("fleet: %v", err)
		writeError(w, http.StatusInternalServerError, "could not build the fleet view")
		return
	}
	writeJSON(w, http.StatusOK, view)
}

// fleetFailure is remote sync's safe failure summary without its "remote
// sync failed" lead, since a fleet fetch syncs nothing.
func fleetFailure(err error) string {
	summary := remotesync.FailureSummary(err)
	for _, lead := range []string{"SSH remote sync failed: ", "remote sync failed: "} {
		if rest, ok := strings.CutPrefix(summary, lead); ok {
			return rest
		}
	}
	return summary
}
