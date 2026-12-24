package hooks

import (
	"context"
	"net/http"
	"strings"
	"sync"
)

// Options are immutable for one server lifetime. The original flag selects
// only the original field. No cross-enabling on startup or lookup.
type Options struct{ Body, Attempts, UpstreamBytes bool }

func (o Options) Enabled() bool { return o.Body || o.Attempts || o.UpstreamBytes }
func BodyEnabled() bool         { b := active.Load(); return b != nil && b.options.Body }

// A mutable collector lives exclusively on the request. Copy and Inserted
// only receive a value snapshot. No request, credential or payload is retained.
type collector struct {
	mu      sync.Mutex
	values  Snapshot
	options Options
	invalid bool
}

func (c *collector) snapshot() Snapshot {
	c.mu.Lock()
	defer c.mu.Unlock()
	s := c.values
	if c.invalid {
		s.Attempts = 0
		s.UpstreamBytes, s.HasUpstream = 0, false
	}
	return s
}
func current(ctx context.Context) *collector {
	c, _ := ctx.Value(contextKey{}).(*collector)
	return c
}

// An explicit service-level mark distinguishes inference from token probes,
// refreshes, audit traffic and other HTTP requests carrying the same context.
type submissionKey struct{}
type submission struct{ size int64 }

func MarkInference(req *http.Request, direct bool) *http.Request {
	if !direct {
		return req
	}
	return markSubmission(req, openAIInference)
}

func MarkAnthropic(req *http.Request) *http.Request { return markSubmission(req, anthropicInference) }
func MarkGemini(req *http.Request) *http.Request    { return markSubmission(req, geminiInference) }

func openAIInference(path string) bool {
	for _, suffix := range []string{"/responses", "/responses/compact", "/chat/completions", "/messages", "/embeddings", "/images/generations", "/images/edits"} {
		if strings.HasSuffix(path, suffix) {
			return true
		}
	}
	return false
}

func anthropicInference(path string) bool {
	if strings.HasSuffix(path, "/messages") {
		return true
	}
	if strings.Contains(path, "/publishers/anthropic/models/") {
		return strings.HasSuffix(path, ":rawPredict") || strings.HasSuffix(path, ":streamRawPredict")
	}
	return strings.Contains(path, "/model/") && (strings.HasSuffix(path, "/invoke") || strings.HasSuffix(path, "/invoke-with-response-stream"))
}

func geminiInference(path string) bool {
	if strings.HasSuffix(path, "/interactions") {
		return true
	}
	if !strings.Contains(path, "/models/") && !strings.Contains(path, "/v1internal:") {
		return false
	}
	return strings.HasSuffix(path, ":generateContent") || strings.HasSuffix(path, ":streamGenerateContent")
}

func markSubmission(req *http.Request, accepts func(string) bool) *http.Request {
	if req == nil || !Enabled() || current(req.Context()) == nil {
		return req
	}
	if req.URL == nil || req.Method != http.MethodPost || !accepts(strings.TrimSuffix(req.URL.Path, "/")) {
		return req
	}
	// Freeze metadata before optional transport compression, without reading the body.
	size := req.ContentLength
	if req.Header.Get("Content-Encoding") != "" || size == 0 && req.Body != nil && req.Body != http.NoBody {
		size = -1
	}
	return req.WithContext(context.WithValue(req.Context(), submissionKey{}, submission{size}))
}

// Count once at the final HTTP client handoff, after local validation.
func Submitted(req *http.Request) {
	if !Enabled() || req == nil {
		return
	}
	ctx := req.Context()
	meta, ok := ctx.Value(submissionKey{}).(submission)
	if !ok {
		// A known but unmarked main handoff breaks the whole upstream sequence.
		Unsupported(req)
		return
	}
	if c := current(ctx); c != nil {
		c.mu.Lock()
		if c.options.Attempts {
			c.values.Attempts++
		}
		if c.options.UpstreamBytes {
			// Only the last main submission counts. Never retain an earlier length on an unknown retry.
			c.values.HasUpstream = meta.size >= 0
			c.values.UpstreamBytes = max(0, meta.size)
		}
		c.mu.Unlock()
	}
}

// A mixed attempt sequence with an unobservable dispatch is unknown.
func Unsupported(req *http.Request) {
	if !Enabled() || req == nil || req.Method != http.MethodPost || req.URL == nil || current(req.Context()) == nil {
		return
	}
	path := strings.TrimSuffix(req.URL.Path, "/")
	if !openAIInference(path) && !anthropicInference(path) && !geminiInference(path) {
		return
	}
	Invalidate(req.Context())
}

// Invalidate marks a non-HTTP main submission without retaining transport data.
func Invalidate(ctx context.Context) {
	if !Enabled() || ctx == nil {
		return
	}
	if c := current(ctx); c != nil {
		c.mu.Lock()
		if !c.invalid {
			incomplete.Add(1)
		}
		c.invalid = true
		c.mu.Unlock()
	}
}
