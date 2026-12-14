// Package egress decides which outbound hosts the proxy may connect to.
//
// The policy is the union of built-in provider hosts (providers.go), the
// hostname of every configured base URL, loopback, and egress.extra-allow.
// Enforcement points live in transport.go.
package egress

import (
	"errors"
	"fmt"
	"net/url"
	"strings"
	"sync/atomic"

	log "github.com/sirupsen/logrus"
)

// ErrNotPermitted is wrapped by every refusal.
var ErrNotPermitted = errors.New("egress: host not permitted")

// Policy is an immutable host set plus a mode.
type Policy struct {
	hosts         map[string]struct{}
	mode          string
	auditRefusals atomic.Int64
}

// NewPolicy builds a policy from cfg and the built-in provider host list,
// taking the egress settings from cfg. SetConfig instead calls
// NewPolicyWithEgress so a reload cannot widen mode or extra-allow.
func NewPolicy(cfg ConfigSource, builtin []string) *Policy {
	var eg Settings
	if cfg != nil {
		eg = cfg.EgressSettings()
	}
	return NewPolicyWithEgress(cfg, builtin, eg)
}

// NewPolicyWithEgress builds a policy from cfg and builtin, but takes the mode
// and the extra-allow list from eg rather than from cfg.
//
// Base-URL and proxy hosts still come from cfg: adding a provider at runtime is
// ordinary use. Mode and extra-allow are different — they decide what the gate
// refuses at all — so the caller supplies them and SetConfig pins them to the
// values the process started with.
func NewPolicyWithEgress(cfg ConfigSource, builtin []string, eg Settings) *Policy {
	eg = eg.WithDefaults()
	p := &Policy{hosts: map[string]struct{}{}, mode: eg.Mode}
	add := func(raw string) {
		if h := NormalizeHost(raw); h != "" {
			p.hosts[h] = struct{}{}
		}
	}
	for _, h := range []string{"127.0.0.1", "::1", "localhost"} {
		add(h)
	}
	for _, h := range builtin {
		add(h)
	}
	for _, h := range eg.ExtraAllow {
		add(h)
	}
	if cfg != nil {
		for _, u := range cfg.EgressConfiguredURLs() {
			if parsed, err := url.Parse(strings.TrimSpace(u)); err == nil {
				add(parsed.Hostname())
			}
		}
	}
	return p
}

// Mode returns "enforce" or "audit".
func (p *Policy) Mode() string { return p.mode }

// HostCount returns how many distinct hosts the policy admits: loopback, the
// built-in provider hosts, every configured base URL's hostname, and
// egress.extra-allow, after normalization and de-duplication.
func (p *Policy) HostCount() int { return len(p.hosts) }

// Allowed reports whether host (with or without port, any case) is in the set.
func (p *Policy) Allowed(host string) bool {
	_, ok := p.hosts[NormalizeHost(host)]
	return ok
}

// Check returns nil when host is allowed. In enforce mode a refusal is an
// error wrapping ErrNotPermitted; in audit mode it is logged and counted.
func (p *Policy) Check(host, site string) error {
	if p.Allowed(host) {
		return nil
	}
	if p.mode == ModeAudit {
		p.auditRefusals.Add(1)
		log.Warnf("egress audit: host %q would be refused (site=%s)", NormalizeHost(host), site)
		return nil
	}
	err := fmt.Errorf("egress: host %q not permitted (site=%s, mode=%s)", NormalizeHost(host), site, p.mode)
	log.Errorf("%v", err)
	return &refusal{msg: err.Error()}
}

type refusal struct{ msg string }

func (r *refusal) Error() string        { return r.msg }
func (r *refusal) Is(target error) bool { return target == ErrNotPermitted }

// AuditRefusals returns how many audit-mode refusals this policy has logged.
func (p *Policy) AuditRefusals() int64 { return p.auditRefusals.Load() }
