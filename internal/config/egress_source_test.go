package config

import (
	"testing"

	"github.com/router-for-me/CLIProxyAPI/v8/internal/egress"
)

// A forward proxy is where net/http opens the socket, so every proxy-url a
// user can set in config must reach the policy like a base-url host does.
func TestEgressPolicyAdmitsConfiguredProxyURLHosts(t *testing.T) {
	cfg := &Config{}
	cfg.Egress = EgressConfig{Mode: EgressModeEnforce}.WithDefaults()
	cfg.OpenAICompatibility = []OpenAICompatibility{{Name: "or", BaseURL: "https://openrouter.ai/api/v1"}}
	cfg.ProxyURL = "socks5://global-proxy.example:1080"
	cfg.ClaudeKey = []ClaudeKey{{APIKey: "k", ProxyURL: "http://claude-proxy.example:3128"}}
	cfg.CodexKey = []CodexKey{{APIKey: "k", ProxyURL: "https://codex-proxy.example"}}
	cfg.GeminiKey = []GeminiKey{{APIKey: "k", ProxyURL: "socks5h://gemini-proxy.example:1080"}}
	cfg.VertexCompatAPIKey = []VertexCompatKey{{APIKey: "k", ProxyURL: "http://vertex-proxy.example"}}
	cfg.XAIKey = []XAIKey{{APIKey: "k", ProxyURL: "http://xai-proxy.example"}}
	cfg.InteractionsKey = []GeminiKey{{APIKey: "k", ProxyURL: "http://interactions-proxy.example"}}
	cfg.OpenAICompatibility[0].APIKeyEntries = []OpenAICompatibilityAPIKey{{APIKey: "k", ProxyURL: "http://compat-proxy.example"}}
	p := egress.NewPolicy(cfg, nil)
	for _, host := range []string{"openrouter.ai", "global-proxy.example", "claude-proxy.example", "codex-proxy.example", "gemini-proxy.example", "vertex-proxy.example", "xai-proxy.example", "interactions-proxy.example", "compat-proxy.example"} {
		if !p.Allowed(host) {
			t.Errorf("configured host %q should be admitted", host)
		}
	}
	if p.Allowed("other-proxy.example") {
		t.Error("an unconfigured proxy host must not be admitted")
	}
}

// A nil *Config reaches the gate as a non-nil interface; it must read as empty.
func TestEgressSourceNilConfigIsEmpty(t *testing.T) {
	var cfg *Config
	if got := egress.NewPolicy(cfg, nil).HostCount(); got != 3 {
		t.Fatalf("HostCount() for a nil config = %d, want 3 (loopback only)", got)
	}
}
