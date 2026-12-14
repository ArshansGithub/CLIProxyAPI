package egress

import (
	"net"
	"strings"
)

const (
	// ModeEnforce refuses connections to hosts outside the policy.
	ModeEnforce = "enforce"
	// ModeAudit logs would-be refusals and lets the connection proceed.
	ModeAudit = "audit"
)

// Settings are the two egress values that decide what the gate refuses at all.
// SetConfig pins them to the values the process started with.
type Settings struct {
	Mode       string
	ExtraAllow []string
}

// ConfigSource is what a policy is built from. *config.Config implements it in
// internal/config/egress_source.go. The gate takes an interface rather than the
// config type so that this package imports nothing else from the module: config
// reaches sdk/proxyutil (through registry and misc), and proxyutil carries the
// gate, so an import of config here would be a cycle.
type ConfigSource interface {
	// EgressSettings returns egress.mode and egress.extra-allow as configured.
	EgressSettings() Settings
	// EgressConfiguredURLs returns every base-url and proxy-url a user can set
	// in config; their hostnames are admitted like the built-in provider hosts.
	EgressConfiguredURLs() []string
}

// WithDefaults fills the mode and normalizes ExtraAllow to lowercase hostnames.
func (s Settings) WithDefaults() Settings {
	out := s
	if strings.TrimSpace(out.Mode) == "" {
		out.Mode = ModeEnforce
	}
	out.Mode = strings.ToLower(strings.TrimSpace(out.Mode))
	normalized := make([]string, 0, len(s.ExtraAllow))
	for _, raw := range s.ExtraAllow {
		if host := NormalizeHost(raw); host != "" {
			normalized = append(normalized, host)
		}
	}
	out.ExtraAllow = normalized
	return out
}

// NormalizeHost lowercases, trims, and strips a port. Returns "" for empty input.
func NormalizeHost(raw string) string {
	host := strings.ToLower(strings.TrimSpace(raw))
	if host == "" {
		return ""
	}
	if h, _, err := net.SplitHostPort(host); err == nil {
		host = h
	}
	if strings.HasPrefix(host, "[") && strings.HasSuffix(host, "]") {
		host = host[1 : len(host)-1]
	}
	// An IP literal has more than one spelling (0:0:0:0:0:0:0:1 is ::1); compare
	// the canonical one so loopback and listed addresses match however written.
	if ip := net.ParseIP(host); ip != nil {
		return ip.String()
	}
	return strings.TrimSuffix(host, ".")
}
