package hooks_test

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"

	"github.com/Wei-Shaw/sub2api/internal/leyia/hooks"
	"github.com/stretchr/testify/require"
)

func newInbound() *http.Request {
	r := httptest.NewRequest("POST", "/v1/chat/completions", nil)
	hooks.ObserveBody(r, 54, nil)
	hooks.ObserveBody(r, 99, nil)
	return r
}
func dispatch(ctx context.Context, size int) *http.Request {
	r := httptest.NewRequest("POST", "http://mock/v1/responses", strings.NewReader(strings.Repeat("x", size))).WithContext(ctx)
	return hooks.MarkInference(r, true)
}
func TestLeyiaAttempts(t *testing.T) {
	for _, body := range []bool{false, true} {
		for _, attempts := range []bool{false, true} {
			stop, ok := hooks.RegisterWith(broken{}, hooks.Options{Body: body, Attempts: attempts})
			require.Equal(t, body || attempts, ok)
			ctx := newInbound().Context()
			req := dispatch(ctx, 30)
			hooks.Submitted(httptest.NewRequest("POST", "/v1/moderations", nil).WithContext(ctx))
			hooks.Submitted(hooks.MarkInference(httptest.NewRequest("POST", "/v1/messages/count_tokens", nil).WithContext(ctx), true))
			require.Zero(t, hooks.SnapshotFrom(ctx).Attempts)
			hooks.Submitted(req)
			frozen := hooks.Copy(ctx, context.Background())
			hooks.Submitted(dispatch(ctx, 47))
			s := hooks.SnapshotFrom(ctx)
			require.Equal(t, body, s.HasBody)
			if body {
				require.Equal(t, int64(54), s.BodyBytes)
			}
			if attempts {
				require.Equal(t, int64(2), s.Attempts)
				require.Equal(t, int64(1), hooks.SnapshotFrom(frozen).Attempts)
			} else {
				require.Zero(t, s.Attempts)
			}
			require.Empty(t, hooks.SnapshotFrom(hooks.Exclude(ctx)))
			hooks.Unsupported(req)
			require.Zero(t, hooks.SnapshotFrom(ctx).Attempts)
			require.Equal(t, body, hooks.SnapshotFrom(ctx).HasBody)
			if ok {
				stop()
			}
		}
	}
}
func TestLeyiaConcurrentSubmissions(t *testing.T) {
	stop, ok := hooks.RegisterWith(broken{}, hooks.Options{Attempts: true})
	require.True(t, ok)
	defer stop()
	a, b := newInbound().Context(), newInbound().Context()
	var wg sync.WaitGroup
	for i := range 64 {
		wg.Add(1)
		go func() {
			defer wg.Done()
			ctx := a
			if i%4 == 0 {
				ctx = b
			}
			hooks.Submitted(dispatch(ctx, 12))
			_ = hooks.Copy(ctx, context.Background())
		}()
	}
	wg.Wait()
	require.Equal(t, int64(48), hooks.SnapshotFrom(a).Attempts)
	require.Equal(t, int64(16), hooks.SnapshotFrom(b).Attempts)
}
func TestLeyiaFinalBody(t *testing.T) {
	for _, attempts := range []bool{true, false} {
		stop, ok := hooks.RegisterWith(broken{}, hooks.Options{UpstreamBytes: true, Attempts: attempts})
		require.True(t, ok)
		ctx := newInbound().Context()
		r := dispatch(ctx, 107)
		r.ContentLength = 22
		r.Header.Set("Content-Encoding", "gzip")
		hooks.Submitted(r)
		first := hooks.Copy(ctx, context.Background())
		hooks.Submitted(dispatch(ctx, 54))
		require.Equal(t, int64(107), hooks.SnapshotFrom(first).UpstreamBytes)
		s := hooks.SnapshotFrom(ctx)
		require.Equal(t, int64(54), s.UpstreamBytes)
		require.True(t, s.HasUpstream)
		require.False(t, s.HasBody)
		require.Equal(t, attempts, s.Attempts > 0)
		for _, n := range []int64{0, -1} {
			u := httptest.NewRequest("POST", "/v1/responses", strings.NewReader("bytes")).WithContext(ctx)
			u.ContentLength = n
			hooks.Submitted(hooks.MarkInference(u, true))
			require.False(t, hooks.SnapshotFrom(ctx).HasUpstream)
		}
		hooks.Submitted(dispatch(ctx, 67))
		hooks.Unsupported(r)
		require.Empty(t, hooks.SnapshotFrom(ctx))
		stop()
	}
}
