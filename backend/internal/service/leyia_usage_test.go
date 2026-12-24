//go:build unit

package service

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/Wei-Shaw/sub2api/internal/leyia/hooks"
	"github.com/Wei-Shaw/sub2api/internal/pkg/tlsfingerprint"
	"github.com/stretchr/testify/require"
)

type leyiaFallbackRepo struct {
	UsageLogRepository
	before, after hooks.Snapshot
}

func (r *leyiaFallbackRepo) CreateBestEffort(ctx context.Context, _ *UsageLog) error {
	r.before = hooks.SnapshotFrom(ctx)
	return errors.New("test fallback")
}
func (r *leyiaFallbackRepo) Create(ctx context.Context, _ *UsageLog) (bool, error) {
	r.after = hooks.SnapshotFrom(ctx)
	return true, nil
}
func (*leyiaFallbackRepo) TryRecord(hooks.Key, hooks.Snapshot)                            {}
func (*leyiaFallbackRepo) Lookup(context.Context, []hooks.Key) map[hooks.Key]hooks.Fields { return nil }
func TestLeyiaUsageForwarding(t *testing.T) {
	r := &leyiaFallbackRepo{}
	stop, ok := hooks.Register(r)
	require.True(t, ok)
	defer stop()
	initial := hooks.Snapshot{BodyBytes: 25, HasBody: true}
	ctx := hooks.WithSnapshot(context.Background(), initial)
	writeUsageLogBestEffort(ctx, r, &UsageLog{RequestID: "local:1"}, "test")
	require.Equal(t, initial, r.before)
	require.Equal(t, initial, r.after)
	writeUsageLogBestEffort(ctx, r, &UsageLog{RequestID: "web_search:1"}, "test")
	require.Zero(t, r.before)
	require.Zero(t, r.after)
}

// Stand in for the final repository boundary, including a local rejection.
type leyiaCaptureTransport struct {
	t           *testing.T
	direct, tls int
	profile     *tlsfingerprint.Profile
}

func (u *leyiaCaptureTransport) Do(req *http.Request, proxy string, id int64, limit int) (*http.Response, error) {
	u.direct++
	require.Equal(u.t, "local", proxy)
	require.Equal(u.t, int64(41), id)
	require.Equal(u.t, 7, limit)
	hooks.Submitted(req)
	return &http.Response{StatusCode: 200}, nil
}
func (u *leyiaCaptureTransport) DoWithTLS(req *http.Request, proxy string, id int64, limit int, profile *tlsfingerprint.Profile) (*http.Response, error) {
	u.tls++
	require.Same(u.t, u.profile, profile)
	require.Equal(u.t, "local", proxy)
	require.Equal(u.t, int64(42), id)
	require.Equal(u.t, 6, limit)
	if u.tls == 1 {
		return nil, errors.New("rejected locally")
	}
	hooks.Submitted(req)
	return &http.Response{StatusCode: 503}, nil
}
func TestLeyiaMixedTransport(t *testing.T) {
	require.Nil(t, leyiaAnthropicUpstream(nil))
	require.Nil(t, leyiaGeminiUpstream(nil))
	transport := &leyiaCaptureTransport{t: t, profile: &tlsfingerprint.Profile{}}
	a, g := leyiaAnthropicUpstream(transport), leyiaGeminiUpstream(transport)
	stop, ok := hooks.RegisterWith(&leyiaFallbackRepo{}, hooks.Options{Body: true, Attempts: true, UpstreamBytes: true})
	require.True(t, ok)
	defer stop()
	r := httptest.NewRequest("POST", "/v1/responses", nil)
	hooks.ObserveBody(r, 91, nil)
	ctx := r.Context()
	first := httptest.NewRequest("POST", "/v1/messages", strings.NewReader("transformed")).WithContext(ctx)
	last := httptest.NewRequest("POST", "/v1beta/models/m:generateContent", strings.NewReader("final")).WithContext(ctx)
	_, err := a.DoWithTLS(first, "local", 42, 6, transport.profile)
	require.Error(t, err)
	require.Zero(t, hooks.SnapshotFrom(ctx).Attempts)
	resp, err := a.DoWithTLS(first, "local", 42, 6, transport.profile)
	require.NoError(t, err)
	require.Equal(t, 503, resp.StatusCode)
	resp, err = g.Do(last, "local", 41, 7)
	require.NoError(t, err)
	require.Equal(t, 200, resp.StatusCode)
	require.Equal(t, 2, transport.tls)
	require.Equal(t, 1, transport.direct)
	frozen := hooks.Copy(ctx, context.Background())
	repo := &leyiaFallbackRepo{}
	writeUsageLogBestEffort(frozen, repo, &UsageLog{RequestID: "client:trial"}, "test")
	want := hooks.Snapshot{BodyBytes: 91, HasBody: true, Attempts: 2, UpstreamBytes: 5, HasUpstream: true}
	require.Equal(t, want, repo.before)
	require.Equal(t, want, repo.after)
}
