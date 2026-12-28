package config

import (
	"encoding/json"
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestVikunjaConfigValidate(t *testing.T) {
	tests := []struct {
		name    string
		cfg     VikunjaConfig
		wantErr string
	}{
		{"unset", VikunjaConfig{}, ""},
		{"url only", VikunjaConfig{URL: "http://tasks.example.test/"}, ""},
		{"https with token", VikunjaConfig{URL: "https://tasks.example.test", Token: "t"}, ""},
		{"token without url", VikunjaConfig{Token: "t"}, "[vikunja] token needs url"},
		{"token over http", VikunjaConfig{URL: "http://tasks.example.test", Token: "t"}, "[vikunja] token needs an https url"},
		{"not a url", VikunjaConfig{URL: "tasks.example.test"}, "[vikunja] url must be an http or https URL"},
		{"credentials in url", VikunjaConfig{URL: "https://user:pw@tasks.example.test"}, "[vikunja] url must not carry credentials, a query, or a fragment"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			err := tt.cfg.Validate()
			if tt.wantErr == "" {
				assert.NoError(t, err)
				return
			}
			assert.EqualError(t, err, tt.wantErr)
		})
	}
	assert.Equal(t, "http://tasks.example.test", VikunjaConfig{URL: " http://tasks.example.test/ "}.BaseURL())
}

func TestVikunjaConfigLoadsFromFileWithoutSerializingToken(t *testing.T) {
	dir := canonicalTempDir(t)
	t.Setenv("AGENTSVIEW_DATA_DIR", dir)
	require.NoError(t, os.WriteFile(filepath.Join(dir, configFileName),
		[]byte("[vikunja]\nurl = \"https://tasks.example.test/\"\ntoken = \" secret-token \"\n"), 0o600))
	cfg, err := loadConfigFromFlags(t)
	require.NoError(t, err)

	assert.Equal(t, "https://tasks.example.test", cfg.Vikunja.BaseURL())
	assert.Equal(t, "secret-token", cfg.Vikunja.Token)
	data, err := json.Marshal(cfg)
	require.NoError(t, err)
	assert.NotContains(t, string(data), "secret-token")
	assert.Contains(t, string(data), `"vikunja":{"url":"https://tasks.example.test/"}`)
}
