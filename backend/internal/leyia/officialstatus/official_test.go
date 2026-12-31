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
		require.NoError(t, json.Unmarshal([]byte(`{"data":{"page":{"components":[{"component_id":"a","name":"DeepSeek V4 Pro API Service"},{"component_id":"web","name":"Chat"}]},"active_changes":`+changes+`}}`), &f))
		require.Equal(t, want, f.parse().State)
	}
}
func TestDeepSeekAffectedComponents(t *testing.T) {
	const targetA = "target-v4-pro"
	const targetB = "target-v41-flash"
	const search = "search-api"
	const fetch = "fetch-api"
	page := `{"data":{"page":{"components":[` +
		`{"component_id":"` + targetA + `","name":"DeepSeek V4 Pro API Service"},` +
		`{"component_id":"` + targetB + `","name":"DeepSeek V4.1 Flash API Service"},` +
		`{"component_id":"` + search + `","name":"Search API Service"},` +
		`{"component_id":"` + fetch + `","name":"Fetch API Service"}]},"active_changes":`
	cases := []struct {
		name, changes, state, title string
	}{
		{"affected_components", `[{"status":"identified","title":"DeepSeek API degraded","affected_components":[{"component_id":"` + targetA + `"},{"component_id":"` + search + `"}]}]`, "issue", "DeepSeek API degraded"},
		{"legacy_component_ids", `[{"status":"identified","title":"legacy","component_ids":["` + targetB + `"]}]`, "issue", "legacy"},
		{"legacy_components", `[{"status":"identified","title":"legacy components","components":[{"component_id":"` + targetA + `"}]}]`, "issue", "legacy components"},
		{"only_search_and_fetch", `[{"status":"identified","title":"search only","affected_components":[{"component_id":"` + search + `"},{"component_id":"` + fetch + `"}]}]`, "quiet", ""},
		{"resolved", `[{"status":"resolved","title":"done","affected_components":[{"component_id":"` + targetA + `"}]}]`, "quiet", ""},
		{"unknown_component", `[{"status":"identified","title":"unknown","affected_components":[{"component_id":"missing"}]}]`, "unknown", ""},
		{"empty", `[]`, "quiet", ""},
		{"missing_changes", `null`, "unknown", ""},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			var d flash
			require.NoError(t, json.Unmarshal([]byte(page+tc.changes+`}}`), &d))
			got := d.parse()
			require.Equal(t, tc.state, got.State)
			require.Equal(t, tc.title, got.Title)
		})
	}
}

func TestDeepSeekAffectedComponentsSample(t *testing.T) {
	const sample = `{"data":{"page":{"components":[{"component_id":"01KY4MVS8BM3F9JSYWACGQVG7A","name":"DeepSeek V4 Pro API服务(API Service)"},{"component_id":"01KY4MVS8BSBSVW6053QJ37RJE","name":"DeepSeek V4.1 Flash API服务(API Service)"},{"component_id":"01M5CB9TP3WGM9TV3DM31CFXAR","name":"搜索API服务(Search API Service)"},{"component_id":"01M5CB9TP3H6168N3WJ5AG5S4F","name":"抓取API服务(Fetch API Service)"}]},"active_changes":[{"title":"DeepSeek 网页/API 性能下降（DeepSeek Web/API Degraded Performance）","status":"identified","affected_components":[{"component_id":"01KY4MVS8BM3F9JSYWACGQVG7A"},{"component_id":"01KY4MVS8BSBSVW6053QJ37RJE"}]}]}}`
	var d flash
	require.NoError(t, json.Unmarshal([]byte(sample), &d))
	got := d.parse()
	require.Equal(t, "issue", got.State)
	require.Equal(t, "DeepSeek 网页/API 性能下降（DeepSeek Web/API Degraded Performance）", got.Title)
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
