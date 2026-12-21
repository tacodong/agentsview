package config

import (
	"errors"
	"net/url"
	"strings"
)

// VikunjaConfig points AgentsView at a Vikunja instance so session task links
// open the task and show its title. AgentsView only reads from Vikunja.
type VikunjaConfig struct {
	// URL is the Vikunja base URL, such as https://vikunja.example.com.
	// Empty shows task links as plain IDs.
	URL string `json:"url,omitempty" toml:"url"`
	// Token is a Vikunja API token used to read task titles and status.
	// Give it read-only task permission. Empty shows IDs without titles. It
	// is never serialized, logged, or sent to the browser.
	Token string `json:"-" toml:"token"`
}

// BaseURL returns URL without a trailing slash.
func (c VikunjaConfig) BaseURL() string {
	return strings.TrimRight(strings.TrimSpace(c.URL), "/")
}

// Validate checks the URL and that a token travels only over HTTPS.
func (c VikunjaConfig) Validate() error {
	base := c.BaseURL()
	token := strings.TrimSpace(c.Token)
	if base == "" {
		if token != "" {
			return errors.New("[vikunja] token needs url")
		}
		return nil
	}
	u, err := url.Parse(base)
	if err != nil || u.Host == "" || (u.Scheme != "https" && u.Scheme != "http") {
		return errors.New("[vikunja] url must be an http or https URL")
	}
	if u.User != nil || u.RawQuery != "" || u.Fragment != "" {
		return errors.New("[vikunja] url must not carry credentials, a query, or a fragment")
	}
	if token != "" && u.Scheme != "https" {
		return errors.New("[vikunja] token needs an https url")
	}
	return nil
}
