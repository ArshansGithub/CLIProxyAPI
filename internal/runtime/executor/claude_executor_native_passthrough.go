package executor

// claudeCompleteConfirmedPassthrough decides whether a confirmed native Claude
// Code request sent to api.anthropic.com is completed toward the first-party wire
// shape: upstream (704d76b3b, v8.1.x) then merges first-party betas the client
// did not send (prompt-caching-scope, tool-provenance, mid-conversation-system-
// clear-at, thinking-binding-controls, cache-diagnosis), synthesizes
// X-Claude-Code-Request-Class, X-Claude-Code-Prompt-Id and
// X-Claude-Code-Sandy-Plover, rewrites the billing block's turn fields and
// injects diagnostics into the body.
//
// The fork passes a confirmed client through as itself (2fe3d07c4: never
// reshape a confirmed native client's cache ttl or betas), so it is off. A
// cloaked or translated caller is unaffected: those paths never read it.
const claudeCompleteConfirmedPassthrough = false
