package hooks

import (
	"context"
	"strings"
)

// Only gateway POSTs with one logical request per usage. Exclude preflight,
// file management, batch/async workers, live sessions and unrelated API paths.
func usageEndpoint(path string) bool {
	switch path {
	case "/v1/messages", "/antigravity/v1/messages", "/v1/systemone", "/v1beta/interactions", "/v1beta/cachedContents",
		"/backend-api/codex/responses", "/backend-api/codex/responses/compact", "/backend-api/codex/alpha/search":
		return true
	}
	for _, prefix := range []string{"/v1beta/models/", "/antigravity/v1beta/models/"} {
		if rest, ok := strings.CutPrefix(path, prefix); ok {
			model, action, ok := strings.Cut(rest, ":")
			if !ok || model == "" {
				return false
			}
			switch action {
			case "generateContent", "streamGenerateContent", "embedContent", "batchEmbedContents", "predict":
				return true
			}
			return false
		}
	}
	switch strings.TrimPrefix(path, "/v1") {
	case "/chat/completions", "/responses", "/responses/compact", "/embeddings", "/images/generations", "/images/edits",
		"/videos", "/videos/generations", "/videos/edits", "/videos/extensions", "/alpha/search", "/web_search", "/x_search", "/tts", "/stt", "/custom-voices":
		return true
	}
	return false
}

// WithTurnBody freezes the turn payload at the existing per-turn handoff.
// A missing frame must never inherit the previous turn's value.
func WithTurnBody(ctx context.Context, size int) context.Context {
	if !BodyEnabled() || size <= 0 {
		return Exclude(ctx)
	}
	return WithSnapshot(ctx, Snapshot{BodyBytes: int64(size), HasBody: true})
}
