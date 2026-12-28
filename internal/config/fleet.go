package config

import (
	"fmt"
	"strings"
)

// FleetHost is a machine whose session metadata the fleet view fetches over
// SSH. Only metadata crosses: the remote summarizes its own archive and keeps
// every transcript.
type FleetHost struct {
	// Host is the machine's name in the fleet view.
	Host string `toml:"host"`
	// Destination is the argument passed to ssh. Empty means Host.
	Destination string `toml:"destination,omitempty"`
}

// SSHDestination returns the argument passed to ssh for this entry.
func (h FleetHost) SSHDestination() string {
	if h.Destination != "" {
		return h.Destination
	}
	return h.Host
}

// ValidateFleetHosts checks the configured fleet_hosts entries and returns
// one error naming every offending entry, or nil.
func (c Config) ValidateFleetHosts() error {
	var problems []string
	seen := make(map[string]int, len(c.FleetHosts))
	for i, h := range c.FleetHosts {
		entry := i + 1
		if h.Host == "" {
			problems = append(problems, fmt.Sprintf("entry %d: host is required", entry))
			continue
		}
		if first, ok := seen[h.Host]; ok {
			problems = append(problems, fmt.Sprintf(
				"entry %d: duplicate host %q (already at entry %d)", entry, h.Host, first))
		} else {
			seen[h.Host] = entry
		}
		if strings.HasPrefix(h.SSHDestination(), "-") {
			problems = append(problems, fmt.Sprintf(
				"entry %d (%q): destination must not start with -", entry, h.Host))
		}
	}
	if len(problems) > 0 {
		return fmt.Errorf("fleet_hosts: %s", strings.Join(problems, "; "))
	}
	return nil
}
