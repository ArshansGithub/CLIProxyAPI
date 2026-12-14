package executor

import (
	"context"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"reflect"
	"regexp"
	"strings"
	"testing"

	"github.com/MoeForge/moego/json"
	"github.com/MoeForge/moego/ojson"
	"github.com/router-for-me/CLIProxyAPI/v8/internal/config"
	"github.com/router-for-me/CLIProxyAPI/v8/internal/runtime/executor/helps"
	cliproxyexecutor "github.com/router-for-me/CLIProxyAPI/v8/sdk/cliproxy/executor"
	sdktranslator "github.com/router-for-me/CLIProxyAPI/v8/sdk/translator"
)

// The fixtures are real Claude Code requests captured on 2026-12-14 through a
// loopback relay in front of the proxy (2.1.346 from the official npm package,
// 2.1.325 as installed), sanitized by the fork: credentials and transport
// headers dropped, device and session identifiers replaced with fixed synthetic
// values, the long system prompt, message texts and tool bodies replaced. Header
// order, betas, billing and identity blocks and metadata.user_id key order are
// as captured.
type claudeCodeCapture struct {
	Name    string      `json:"name"`
	Headers [][2]string `json:"headers"`
	Body    any         `json:"body"`
}

func loadClaudeCodeCapture(t *testing.T, file string) (http.Header, []byte) {
	t.Helper()
	raw, errRead := os.ReadFile(filepath.Join("testdata", "claude_code_2_1_346", file))
	if errRead != nil {
		t.Fatal(errRead)
	}
	var capture claudeCodeCapture
	if errUnmarshal := json.Unmarshal(raw, &capture); errUnmarshal != nil {
		t.Fatal(errUnmarshal)
	}
	headers := http.Header{}
	for _, pair := range capture.Headers {
		headers.Add(pair[0], pair[1])
	}
	body, errMarshal := json.Marshal(capture.Body)
	if errMarshal != nil {
		t.Fatal(errMarshal)
	}
	return headers, body
}

var claudeCode2346SignedBilling = regexp.MustCompile(` cch=[0-9a-f]{5};$`)

// The live configuration: the 2.1.325 baseline measured on 2026-11-16 and
// request cloaking disabled.
func claudeCode2325LiveConfig() *config.Config {
	cfg := &config.Config{DisableClaudeCloakMode: true}
	cfg.ClaudeHeaderDefaults = config.ClaudeHeaderDefaults{
		UserAgent:      "claude-cli/2.1.325 (external, cli)",
		PackageVersion: "0.128.0",
		RuntimeVersion: "v26.12.1",
		OS:             "MacOS",
		Arch:           "arm64",
	}
	return cfg
}

func claudeCodeCaptureIsNative(t *testing.T, cfg *config.Config, headers http.Header, body []byte) bool {
	t.Helper()
	detection := helps.DetectClaudeCodeRequest(headers, body, false, cfg)
	policy, _ := resolveClaudeWirePolicy(cfg, directClaudeOAuthAuth(), "", detection.Confirmed)
	return isEffectiveConfirmedClaudeCode(detection, policy)
}

// Claude Code 2.1.346 adds cc_entrypoint to metadata.user_id. Its title helper
// carries no claude-code beta, so it is recognized only by the helper identity
// checks, which were a closed key set and refused it: the helper then went out
// under the proxy's CLI fingerprint instead of as itself.
func TestClaudeCode2346HelperAndTurnsAreNative(t *testing.T) {
	cfg := claudeCode2325LiveConfig()
	for _, file := range []string{
		"title_helper_2_1_346.json",
		"interactive_main_2_1_346.json",
		"sdk_cli_main_2_1_346.json",
		"classifier_2_1_346.json",
		"classifier_fallback_2_1_346.json",
		"title_helper_2_1_325.json",
	} {
		t.Run(file, func(t *testing.T) {
			headers, body := loadClaudeCodeCapture(t, file)
			if !claudeCodeCaptureIsNative(t, cfg, headers, body) {
				t.Fatalf("%s is not treated as native Claude Code", file)
			}
		})
	}
}

// The helper key set stays closed: only cc_entrypoint is new, and only with an
// app-name value.
func TestClaudeCode2346HelperRejectsOtherUserIDKeys(t *testing.T) {
	cfg := claudeCode2325LiveConfig()
	headers, body := loadClaudeCodeCapture(t, "title_helper_2_1_346.json")
	userID := ojson.GetBytes(body, "metadata.user_id").String()
	for name, replaced := range map[string]string{
		"unknown key":           strings.Replace(userID, `"cc_entrypoint"`, `"cc_injected"`, 1),
		"entrypoint not a name": strings.Replace(userID, `"cc_entrypoint":"cli"`, `"cc_entrypoint":"cli; x=1"`, 1),
		"entrypoint not text":   strings.Replace(userID, `"cc_entrypoint":"cli"`, `"cc_entrypoint":1`, 1),
	} {
		t.Run(name, func(t *testing.T) {
			if replaced == userID {
				t.Fatalf("fixture did not change; user_id key order moved?")
			}
			doc := ojson.NewDoc(body)
			if errSet := doc.Set("metadata.user_id", replaced); errSet != nil {
				t.Fatal(errSet)
			}
			if claudeCodeCaptureIsNative(t, cfg, headers, doc.Bytes()) {
				t.Fatalf("helper with %s was treated as native Claude Code", name)
			}
		})
	}
}

// A confirmed 2.1.346 turn reaches api.anthropic.com as the client sent it: the
// proxy adds only what the OAuth credential needs (oauth-2025-04-20 and the 1h
// cache beta), never upstream's first-party completion
// (claude_executor_native_passthrough.go). The live config's
// disable-claude-cloak-mode already keeps that completion off; this runs with
// the switch off, where only the fork's gate does.
func TestClaudeCode2346NativeTurnIsNotCompleted(t *testing.T) {
	cfg := claudeCode2325LiveConfig()
	cfg.DisableClaudeCloakMode = false
	headers, body := loadClaudeCodeCapture(t, "interactive_main_2_1_346.json")
	var seenHeaders http.Header
	var seenBody []byte
	transport := roundTripperFunc(func(req *http.Request) (*http.Response, error) {
		seenHeaders = req.Header.Clone()
		seenBody, _ = io.ReadAll(req.Body)
		return &http.Response{
			StatusCode: http.StatusOK,
			Header:     http.Header{"Content-Type": {"text/event-stream"}},
			Body:       io.NopCloser(strings.NewReader("event: message_stop\ndata: {\"type\":\"message_stop\"}\n\n")),
			Request:    req,
		}, nil
	})
	ctx := context.WithValue(context.Background(), "cliproxy.roundtripper", http.RoundTripper(transport))
	auth := directClaudeOAuthAuth()
	auth.ID = "oauth-2346-native"
	auth.Attributes["base_url"] = "https://api.anthropic.com"
	result, errStream := NewClaudeExecutor(cfg).ExecuteStream(ctx, auth, cliproxyexecutor.Request{
		Model: ojson.GetBytes(body, "model").String(), Payload: body,
	}, cliproxyexecutor.Options{SourceFormat: sdktranslator.FormatClaude, OriginalRequest: body, Headers: headers, Stream: true})
	if errStream != nil {
		t.Fatalf("ExecuteStream() error = %v", errStream)
	}
	for chunk := range result.Chunks {
		_ = chunk
	}
	gotBetas := strings.Split(helps.HeaderValueCaseInsensitive(seenHeaders, "Anthropic-Beta"), ",")
	sent := map[string]bool{}
	for _, beta := range strings.Split(headers.Get("anthropic-beta"), ",") {
		sent[beta] = true
	}
	for _, beta := range gotBetas {
		if !sent[beta] && beta != "oauth-2025-04-20" && beta != "extended-cache-ttl-2025-04-11" {
			t.Errorf("Anthropic-Beta gained %q, which the client did not send; got %v", beta, gotBetas)
		}
	}
	for beta := range sent {
		if !strings.Contains(","+strings.Join(gotBetas, ",")+",", ","+beta+",") {
			t.Errorf("Anthropic-Beta lost the client's %q; got %v", beta, gotBetas)
		}
	}
	for _, name := range []string{"X-Claude-Code-Request-Class", "X-Claude-Code-Prompt-Id", "X-Claude-Code-Sandy-Plover"} {
		if value := helps.HeaderValueCaseInsensitive(seenHeaders, name); value != "" {
			t.Errorf("%s = %q was synthesized for a native client", name, value)
		}
	}
	if ojson.GetBytes(seenBody, "diagnostics").Exists() {
		t.Errorf("diagnostics were injected into a native body: %s", ojson.GetBytes(seenBody, "diagnostics").Raw)
	}
	// The OAuth credential's CCH signature (cch=) is the one addition, as on the
	// v8.0.62 build; no turn fields are written into a native billing block.
	got, want := ojson.GetBytes(seenBody, "system.0.text").String(), ojson.GetBytes(body, "system.0.text").String()
	if !claudeCode2346SignedBilling.MatchString(got) || !strings.HasPrefix(got, want) || len(got) != len(want)+len(" cch=00000;") {
		t.Errorf("billing block = %q, want the client's %q plus only its cch signature", got, want)
	}
	// The OAuth credential binds its own device_id and account_uuid into
	// metadata.user_id, as on the v8.0.62 build; the client's session_id and
	// cc_entrypoint stay. Apart from that and the signature, the body is the
	// client's, field for field.
	sentUserID := ojson.GetBytes(seenBody, "metadata.user_id").String()
	clientUserID := ojson.GetBytes(body, "metadata.user_id").String()
	for _, key := range []string{"session_id", "cc_entrypoint"} {
		if got, want := ojson.Get(sentUserID, key).String(), ojson.Get(clientUserID, key).String(); got != want {
			t.Errorf("metadata.user_id %s = %q, want the client's %q", key, got, want)
		}
	}
	sentDoc, clientDoc := ojson.NewDoc(seenBody), ojson.NewDoc(body)
	_ = sentDoc.Set("system.0.text", want)
	_ = sentDoc.Delete("metadata.user_id")
	_ = clientDoc.Delete("metadata.user_id")
	var sentValue, clientValue any
	if errSent := json.Unmarshal(sentDoc.Bytes(), &sentValue); errSent != nil {
		t.Fatal(errSent)
	}
	if errClient := json.Unmarshal(clientDoc.Bytes(), &clientValue); errClient != nil {
		t.Fatal(errClient)
	}
	if !reflect.DeepEqual(sentValue, clientValue) {
		t.Errorf("native body was reshaped:\n sent: %s\nclient: %s", sentDoc.Bytes(), clientDoc.Bytes())
	}
}
