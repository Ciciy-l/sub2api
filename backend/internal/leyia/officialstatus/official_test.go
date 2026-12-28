package officialstatus

import (
	"context"
	"encoding/json"
	"github.com/stretchr/testify/require"
	"sync"
	"sync/atomic"
	"testing"
	"time"
)

func TestSources(t *testing.T) {
	var d summary
	require.NoError(t, json.Unmarshal([]byte(`{"components":[{"id":"1","name":"Responses","status":"operational"},{"name":"Web","id":"2","status":"major_outage"}],"incidents":[{"status":"identified","components":[{"id":"2"}]}]}`), &d))
	require.Equal(t, "ok", d.parse([]string{"Responses"}).State)
	require.Equal(t, "unknown", d.parse([]string{"Images"}).State)
	d.Components[0].Status = "degraded_performance"
	require.Equal(t, "Responses", d.parse([]string{"Responses"}).Title)
	d.Components[0].Name = "Claude API (api.anthropic.com)"
	d.Components[0].Status = "operational"
	d.Incidents[0].Components[0].ID = "1"
	d.Incidents[0].Name = "<img>"
	v := d.parse([]string{d.Components[0].Name})
	require.Equal(t, "issue", v.State)
	require.Empty(t, v.Title)
	p := catalog{[]product{{"Z0FZJAMvEB4j3NbCJs6B", "Vertex Gemini API"}}}
	list := []incident{{Products: []product{{"other", "Gemini"}}}, {End: "2026-01-01T00:00:00Z", Products: p.Products}}
	require.Equal(t, "quiet", google(p, list).State)
	list[1].End = ""
	require.Equal(t, "issue", google(p, list).State)
	require.Equal(t, "unknown", google(catalog{}, list).State)
	for changes, want := range map[string]string{`[]`: "quiet", `[{}]`: "unknown", `[{"status":"resolved","component_ids":["a"]}]`: "quiet", `[{"status":"identified","component_ids":["web"]}]`: "quiet", `[{"status":"identified","component_ids":["a"]}]`: "issue"} {
		var f flash
		require.NoError(t, json.Unmarshal([]byte(`{"data":{"page":{"components":[{"component_id":"a","name":"API Service"},{"component_id":"web","name":"Chat"}]},"active_changes":`+changes+`}}`), &f))
		require.Equal(t, want, f.parse().State)
	}
}
func TestRefresh(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	release := make(chan struct{})
	started := make(chan struct{})
	var n atomic.Int32
	s := &Service{ctx: ctx, fetch: func(ctx context.Context, k string, _ int64) (Entry, error) {
		if k == "claude" {
			return Entry{}, ErrUnavailable
		}
		if n.Add(1) == 1 {
			close(started)
			<-release
			return Entry{State: "issue"}, nil
		}
		return Entry{State: "ok"}, nil
	}}
	cfg := Settings{Config: Config{Enabled: true, OpenAI: true, Claude: true, Interval: 120}}
	s.apply(cfg, true)
	var wg sync.WaitGroup
	for range 100 {
		wg.Go(func() { _, _ = s.snapshot(time.Now()) })
	}
	wg.Wait()
	<-started
	require.Equal(t, int32(1), n.Load())
	require.Eventually(t, func() bool { r, _ := s.snapshot(time.Now()); return r[1].State == "failed" }, time.Second, time.Millisecond)
	cfg.Enabled = false
	s.apply(cfg, true)
	rows, _ := s.snapshot(time.Now())
	require.Empty(t, rows)
	cfg.Enabled = true
	s.apply(cfg, true)
	close(release)
	require.Eventually(t, func() bool { r, _ := s.snapshot(time.Now()); return r[0].State == "ok" }, time.Second, time.Millisecond)
	require.Equal(t, int32(2), n.Load())
	rows, _ = s.snapshot(time.Now().Add(121 * time.Second))
	require.Equal(t, "stale", rows[0].State)
	s.apply(Settings{}, false)
	_, err := s.snapshot(time.Now())
	require.Error(t, err)
}
func TestInvalid(t *testing.T) {
	for _, s := range []string{`{}`, `{"enabled":true,"interval":60}`, `{"enabled":true,"openai":null,"claude":true,"google":true,"deepseek":true,"interval":60}`} {
		_, err := Decode([]byte(s), false)
		require.Error(t, err)
	}
}
