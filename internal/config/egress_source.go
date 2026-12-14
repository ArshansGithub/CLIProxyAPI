package config

import "github.com/router-for-me/CLIProxyAPI/v8/internal/egress"

// EgressSettings returns egress.mode and egress.extra-allow for the gate.
// A nil config has neither.
func (c *Config) EgressSettings() egress.Settings {
	if c == nil {
		return egress.Settings{}
	}
	return egress.Settings{Mode: c.Egress.Mode, ExtraAllow: c.Egress.ExtraAllow}
}

// EgressConfiguredURLs returns every base-url and proxy-url a user can set in
// config. A forward proxy is where the socket actually goes, so its host is
// admitted like a base-url host. Per-credential proxy_url values in auth files
// are not config and need egress.extra-allow. Extend these lists when upstream
// adds a provider block with a base URL or a proxy URL.
func (c *Config) EgressConfiguredURLs() []string {
	if c == nil {
		return nil
	}
	var out []string
	for _, e := range c.OpenAICompatibility {
		out = append(out, e.BaseURL)
	}
	for _, e := range c.CodexKey {
		out = append(out, e.BaseURL)
	}
	for _, e := range c.ClaudeKey {
		out = append(out, e.BaseURL)
	}
	for _, e := range c.GeminiKey {
		out = append(out, e.BaseURL)
	}
	for _, e := range c.InteractionsKey {
		out = append(out, e.BaseURL)
	}
	for _, e := range c.VertexCompatAPIKey {
		out = append(out, e.BaseURL)
	}
	for _, e := range c.XAIKey {
		out = append(out, e.BaseURL)
	}
	for _, e := range c.MetaKey {
		out = append(out, e.BaseURL)
	}
	out = append(out, c.ProxyURL)
	for _, e := range c.ClaudeKey {
		out = append(out, e.ProxyURL)
	}
	for _, e := range c.CodexKey {
		out = append(out, e.ProxyURL)
	}
	for _, e := range c.GeminiKey {
		out = append(out, e.ProxyURL)
	}
	for _, e := range c.VertexCompatAPIKey {
		out = append(out, e.ProxyURL)
	}
	for _, e := range c.XAIKey {
		out = append(out, e.ProxyURL)
	}
	for _, e := range c.InteractionsKey {
		out = append(out, e.ProxyURL)
	}
	for _, e := range c.MetaKey {
		out = append(out, e.ProxyURL)
	}
	for _, e := range c.OpenAICompatibility {
		for _, k := range e.APIKeyEntries {
			out = append(out, k.ProxyURL)
		}
	}
	return out
}
