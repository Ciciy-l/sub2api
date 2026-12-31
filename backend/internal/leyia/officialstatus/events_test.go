package officialstatus

import (
	"encoding/json"
	"github.com/stretchr/testify/require"
	"strings"
	"testing"
)

func TestLinkedIncidents(t *testing.T) {
	var s summary
	require.NoError(t, json.Unmarshal([]byte(`{"components":[{"name":"Responses","status":"operational","id":"a"}],"incidents":[
 {"name":"Unlinked","status":"identified"},
 {"name":"Other","status":"investigating","components":[{"id":"chat"}]},
 {"name":"Recovered","status":"monitoring","resolved_at":"2026-02-01T00:00:00Z","components":[{"id":"a"}]},
 {"name":"Slowness","status":"identified","components":[{"id":"a"}],"incident_updates":[
 {"status":"identified","created_at":"2026-02-01T02:00:00Z","body":"<img>"},
 {"status":"investigating","display_at":"2026-02-01T01:00:00Z","body":"checking"},
 {"status":"identified","display_at":"invalid"}]},
 {"name":"Other notice","status":"monitoring","components":[{"id":"a"}]}
 ]}`), &s))
	v := s.parse([]string{"Responses"})
	require.Equal(t, "issue", v.State)
	require.Len(t, v.Events, 2)
	require.Equal(t, "Slowness", v.Title)
	require.Equal(t, "issue", v.Services[0].State)
	ev := v.Events[0]
	require.Empty(t, ev.Started)
	require.Equal(t, []string{"Responses"}, ev.Affected)
	require.Len(t, ev.Updates, 2)
	require.Equal(t, "checking", ev.Updates[0].Text)
	require.Empty(t, ev.Updates[1].Text)
	require.Empty(t, v.Events[1].Updates)
	s.Incidents = s.Incidents[:3]
	v = s.parse([]string{"Responses"})
	require.Equal(t, "ok", v.State)
	require.Empty(t, v.Events)
	s.Components[0].Status = "partial_outage"
	v = s.parse([]string{"Responses"})
	require.Equal(t, "issue", v.State)
	require.Empty(t, v.Events)
}
func TestGoogleNotices(t *testing.T) {
	p := catalog{[]product{{"Z0FZJAMvEB4j3NbCJs6B", "Vertex Gemini API"}}}
	x := incident{Description: "Delayed", Products: p.Products, Latest: cloudUpdate{Status: "SERVICE_DISRUPTION", When: "2026-04-03T12:13:00Z", Text: "Working"}}
	v := google(p, []incident{x})
	require.Len(t, v.Events, 1)
	require.Len(t, v.Events[0].Updates, 1)
	require.Equal(t, "Working", v.Events[0].Updates[0].Text)
	x.Latest.Status = "AVAILABLE"
	require.Empty(t, google(p, []incident{x}).Events)
	x.Latest.Status = "UNRECOGNIZED"
	require.Equal(t, "unknown", google(p, []incident{x}).State)
	x.Latest.Status = "SERVICE_OUTAGE"
	x.End = "2026-04-03T12:13:00Z"
	require.Equal(t, "quiet", google(p, []incident{x}).State)
}
func TestFlashProgressAndClosure(t *testing.T) {
	var f flash
	require.NoError(t, json.Unmarshal([]byte(`{"data":{"page":{"components":[{"name":"DeepSeek V4 Pro API Service","component_id":"p"},{"name":"Search API Service","component_id":"s"}]},"active_changes":[{"type":"incident","title":"Latency","status":"identified","start_at_seconds":1798529156,"affected_components":[{"component_id":"p"},{"component_id":"s"}],"updates":[{"status":"investigating","at_seconds":1798529156,"description":"investigating"},{"status":"identified","at_seconds":1798529256,"component_changes":[{"component_id":"s"}]}]}]}}`), &f))
	v := f.parse()
	require.Len(t, v.Events, 1)
	require.Len(t, v.Events[0].Updates, 2)
	require.Len(t, v.Events[0].Affected, 1)
	require.NotEmpty(t, v.Events[0].Started)
	require.Equal(t, seconds(1798529256), v.Events[0].Updated)
	f.Data.Changes[0].Close = 1798529356
	require.Equal(t, "quiet", f.parse().State)
	require.Empty(t, f.parse().Events)
	require.Empty(t, seconds(-1))
	require.Empty(t, title("<script>"))
	require.Len(t, title(strings.Repeat("x", 400)), 160)
}
func TestGrokScopeAndRegions(t *testing.T) {
	var d grokStatus
	require.NoError(t, json.Unmarshal([]byte(`{"updated_at":"2026-12-30T07:06:17Z","products":[{"id":"api","components":[{"id":"api-chat","status":"available"},{"id":"api-imagine","status":"available"},{"id":"api-voice","status":"available"},{"id":"api-tools-files-batches","status":"available"},{"id":"api-us","status":"available"},{"id":"api-console","status":"unavailable"}]}]}`), &d))
	v := d.parse()
	require.Len(t, v.Services, 4)
	require.Equal(t, "ok", v.State)
	d.Products[0].Components[4].Status = "degraded"
	v = d.parse()
	require.Len(t, v.Services, 5)
	require.Equal(t, "issue", v.State)
	require.Empty(t, v.Events)
}
