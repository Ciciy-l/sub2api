package officialstatus

import (
	"context"
	"encoding/json"
	"github.com/stretchr/testify/require"
	"testing"
	"time"
)

func TestGrokCoverage(t *testing.T) {
	var d grokStatus
	require.NoError(t, json.Unmarshal([]byte(`{"updated_at":"2026-12-26T11:44:36Z","products":[{"id":"grok","status":"outage"},{"id":"api","components":[{"id":"api-console","status":"unavailable"},{"id":"api-chat","status":"available"},{"id":"api-voice","status":"available"},{"id":"api-imagine","status":"available"},{"id":"api-tools-files-batches","status":"available"}]}]}`), &d))
	require.Equal(t, "ok", d.parse().State)
	d.Products[1].Components[1].Status = "degraded"
	require.Equal(t, "issue", d.parse().State)
	d.Products[1].Components = d.Products[1].Components[2:]
	require.Equal(t, "unknown", d.parse().State)
	require.Equal(t, "unknown", grokStatus{}.parse().State)
}
func TestLegacyGoogleAndGrok(t *testing.T) {
	v, err := Decode([]byte(`{"enabled":true,"openai":false,"claude":false,"google":false,"deepseek":false,"interval":60}`), false)
	require.NoError(t, err)
	require.True(t, v.Grok)
	require.False(t, v.Google)
	s := &Service{ctx: t.Context(), fetch: func(context.Context, string, int64) (Entry, error) { return Entry{}, ErrUnavailable }}
	s.apply(v, true)
	require.Len(t, s.slots, 1)
	require.Contains(t, s.slots, "grok")
	v.Grok = false
	v.Google = true
	s.apply(v, true)
	require.Len(t, s.slots, 1)
	require.Contains(t, s.slots, "google")
	require.NotContains(t, s.slots, "gemini")
	v.Grok = true
	s.apply(v, true)
	s.slots["grok"].entry = Entry{State: "ok", Checked: 1, Expires: 2}
	r, err := s.snapshot(time.Now())
	require.NoError(t, err)
	require.Equal(t, "stale", r[1].State)
}
