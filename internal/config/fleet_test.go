package config

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestLoadFile_FleetHosts(t *testing.T) {
	f := newConfigFixture(t)
	f.WriteConfigText(t, `[[fleet_hosts]]
host = " laptop "

[[fleet_hosts]]
host = "linux-box"
destination = " user@linux-box.example.test "
`)

	cfg := f.LoadMinimal(t)

	assert.Equal(t, []FleetHost{
		{Host: "laptop"},
		{Host: "linux-box", Destination: "user@linux-box.example.test"},
	}, cfg.FleetHosts)
	assert.Equal(t, "laptop", cfg.FleetHosts[0].SSHDestination())
	assert.Equal(t, "user@linux-box.example.test", cfg.FleetHosts[1].SSHDestination())
	require.NoError(t, cfg.ValidateFleetHosts())
}

func TestValidateFleetHosts(t *testing.T) {
	cfg := Config{FleetHosts: []FleetHost{
		{Host: "laptop"},
		{Host: ""},
		{Host: "laptop", Destination: "user@laptop.example.test"},
		{Host: "linux-box", Destination: "-oProxyCommand=true"},
	}}

	err := cfg.ValidateFleetHosts()

	require.Error(t, err)
	assert.Equal(t, `fleet_hosts: entry 2: host is required; `+
		`entry 3: duplicate host "laptop" (already at entry 1); `+
		`entry 4 ("linux-box"): destination must not start with -`, err.Error())
}
