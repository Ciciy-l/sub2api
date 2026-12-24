// Package hooks is the typed boundary between request handling and optional
// Leyia instrumentation. No SQL drivers, application services or Gin dependency.
package hooks

import (
	"context"
	"log"
	"net/http"
	"sync/atomic"
)

// Key identifies one committed row and its owner. Never derive it from a client ID.
type Key struct{ ID, User int64 }

// Snapshot travels by value. Never add a request, body, key or mutable map here.
type Snapshot struct {
	BodyBytes     int64
	HasBody       bool
	Attempts      int64 // zero means unavailable
	UpstreamBytes int64
	HasUpstream   bool
}

// Present is the single eligibility check shared by all host write paths.
func (s Snapshot) Present() bool {
	return (s.HasBody && s.BodyBytes >= 0) || s.Attempts > 0 || (s.HasUpstream && s.UpstreamBytes >= 0)
}

type AdminFields struct {
	UpstreamRequestBodyBytes *int64 `json:"upstream_request_body_bytes,omitempty"`
	UpstreamAttempts         *int64 `json:"upstream_attempts,omitempty"`
}

// Internal lookup results serialize only owner-visible fields.
type Fields struct {
	Admin            AdminFields `json:"-"`
	RequestBodyBytes *int64      `json:"request_body_bytes,omitempty"`
}

// Adapter is installed once at startup. TryRecord must be nonblocking. Lookup
// receives only already-authorized keys and must respect the context deadline.
type Adapter interface {
	TryRecord(Key, Snapshot)
	Lookup(context.Context, []Key) map[Key]Fields
}

type binding struct {
	adapter Adapter
	options Options
}

var active atomic.Pointer[binding]

// Register never replaces an active adapter. Stop the provider only after
// draining the server. Calling the returned unregister more than once is safe.
func Register(a Adapter) (unregister func(), ok bool) {
	return RegisterWith(a, Options{Body: true})
}
func RegisterWith(a Adapter, options Options) (unregister func(), ok bool) {
	b := &binding{a, options}
	if !options.Enabled() || a == nil || !active.CompareAndSwap(nil, b) {
		return nil, false
	}
	return func() { active.CompareAndSwap(b, nil) }, true
}

func Enabled() bool { return active.Load() != nil }

type contextKey struct{}

func SnapshotFrom(ctx context.Context) Snapshot {
	if ctx == nil {
		return Snapshot{}
	}
	switch v := ctx.Value(contextKey{}).(type) {
	case Snapshot:
		return v
	case *collector:
		return v.snapshot()
	}
	return Snapshot{}
}

// ObserveBody takes the original decoded length before the buffer is released.
func ObserveBody(req *http.Request, size int, readErr error) {
	b := active.Load()
	if b == nil || readErr != nil || size < 0 || req == nil || req.URL == nil || req.Method != http.MethodPost {
		return
	}
	if !usageEndpoint(req.URL.Path) {
		return
	}
	ctx := req.Context()
	if current(ctx) != nil || SnapshotFrom(ctx).HasBody {
		return
	}
	var s Snapshot
	if b.options.Body {
		s.BodyBytes, s.HasBody = int64(size), true
	}
	if b.options.Attempts || b.options.UpstreamBytes {
		ctx = context.WithValue(ctx, contextKey{}, &collector{values: s, options: b.options})
	} else {
		ctx = WithSnapshot(ctx, s)
	}
	*req = *req.WithContext(ctx)
}

func WithSnapshot(ctx context.Context, s Snapshot) context.Context {
	if !s.Present() {
		return ctx
	}
	return context.WithValue(ctx, contextKey{}, s)
}

// Copy retains only measured values across async/fallback boundaries.
func Copy(src, dst context.Context) context.Context {
	if !Enabled() {
		return dst
	}
	return WithSnapshot(dst, SnapshotFrom(src))
}

func Exclude(ctx context.Context) context.Context {
	if ctx == nil || ctx.Value(contextKey{}) == nil {
		return ctx
	}
	return context.WithValue(ctx, contextKey{}, Snapshot{})
}

// Isolate an extension failure from the application. Never catch primary SQL errors.
func protect() {
	if recover() != nil {
		log.Print("leyia: optional usage adapter panicked; sample omitted")
	}
}

func Inserted(key Key, s Snapshot) {
	b := active.Load()
	if b == nil || key.ID <= 0 || key.User <= 0 || !s.Present() {
		return
	}
	defer protect()
	if !b.options.Body {
		s.HasBody = false
		s.BodyBytes = 0
	}
	if !b.options.Attempts {
		s.Attempts = 0
	}
	if !b.options.UpstreamBytes {
		s.HasUpstream = false
		s.UpstreamBytes = 0
	}
	if s.Present() {
		b.adapter.TryRecord(key, s)
	}
}

func Lookup(ctx context.Context, keys []Key) map[Key]Fields {
	b := active.Load()
	if b == nil || len(keys) == 0 {
		return nil
	}
	defer protect()
	out := b.adapter.Lookup(ctx, keys)
	for k, f := range out {
		if !b.options.Body {
			f.RequestBodyBytes = nil
		}
		if !b.options.Attempts {
			f.Admin.UpstreamAttempts = nil
		}
		if !b.options.UpstreamBytes {
			f.Admin.UpstreamRequestBodyBytes = nil
		}
		out[k] = f
	}
	return out
}

// These count observations, never inferred lost or committed business rows.
var unknown, incomplete atomic.Uint64

func Unconfirmed(n int) {
	if n > 0 {
		unknown.Add(uint64(n))
	}
}
func UnknownCount() uint64    { return unknown.Load() }
func IncompleteCount() uint64 { return incomplete.Load() }
