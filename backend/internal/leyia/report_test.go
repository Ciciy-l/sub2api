package leyia

import (
	"net/http"
	"os"
	"os/exec"
	"sync"
	"testing"

	"github.com/Wei-Shaw/sub2api/internal/leyia/hooks"
	"github.com/Wei-Shaw/sub2api/internal/pkg/logger"
	"github.com/stretchr/testify/require"
)

type metricEvents struct {
	mu      sync.Mutex
	entries []*logger.LogEvent
}

func (e *metricEvents) WriteLogEvent(v *logger.LogEvent) {
	e.mu.Lock()
	defer e.mu.Unlock()
	e.entries = append(e.entries, v)
}

// Run through the actual standard-log bridge and the configured Zap sink, without
// changing process-global logging for other tests in this package.
func TestMetricReporting(t *testing.T) {
	if os.Getenv("LEYIA_TEST_REPORT_CHILD") != "yes" {
		// The executable is this test binary and the argument is a fixed test selector.
		cmd := exec.Command(os.Args[0], "-test.run=^TestMetricReporting$") //nolint:gosec // safe self-invocation with constant args
		cmd.Env = append(os.Environ(), "LEYIA_TEST_REPORT_CHILD=yes")
		out, err := cmd.CombinedOutput()
		require.NoError(t, err, string(out))
		return
	}
	require.NoError(t, logger.Init(logger.InitOptions{Level: "info", Format: "json"}))
	events := &metricEvents{}
	logger.SetSink(events)
	s := newStore(nil, 1)
	s.report()
	require.Len(t, events.entries, 1)
	require.Equal(t, "info", events.entries[0].Level)
	require.Equal(t, uint64(0), events.entries[0].Fields["read_errors"])
	s.writeErrors.Add(4)
	s.readErrors.Add(2)
	s.timeouts.Add(1)
	s.cleanupTimeouts.Add(2)
	s.cleanupErrors.Add(3)
	s.dropped.Add(7)
	s.full.Add(5)
	s.shutdownDrop.Add(2)
	s.refused.Add(1)
	s.report()
	s.report()
	require.Len(t, events.entries, 3)
	require.Equal(t, "warn", events.entries[1].Level)
	require.Equal(t, "info", events.entries[2].Level)
	for key, n := range map[string]uint64{"write_unconfirmed": 4, "read_errors": 2, "io_timeouts": 1, "cleanup_timeouts": 2, "cleanup_errors": 3, "dropped": 7, "queue_full": 5, "shutdown_drop": 2, "refused": 1} {
		require.Equal(t, n, events.entries[1].Fields[key+"_delta"], key)
		require.Equal(t, n, events.entries[2].Fields[key], key)
	}
	s.readErrors.Add(1)
	s.report()
	require.Equal(t, "warn", events.entries[3].Level)
	require.Equal(t, uint64(1), events.entries[3].Fields["read_errors_delta"])
	require.NotContains(t, events.entries[3].Fields, "dropped_delta")
	unregister, ok := hooks.RegisterWith(s, hooks.Options{Attempts: true})
	require.True(t, ok)
	defer unregister()
	req, err := http.NewRequest(http.MethodPost, "http://example.invalid/v1/responses", nil)
	require.NoError(t, err)
	hooks.ObserveBody(req, 10, nil)
	hooks.Invalidate(req.Context())
	s.report()
	require.Equal(t, "info", events.entries[4].Level)
	require.Equal(t, uint64(1), events.entries[4].Fields["incomplete"])
	s.full.Add(1)
	s.dropped.Add(1)
	var wg sync.WaitGroup
	for i := 0; i < 16; i++ {
		wg.Add(1)
		go func() { defer wg.Done(); s.accepted.Add(1); s.report() }()
	}
	wg.Wait()
	s.report()
	var warnings int
	for _, v := range events.entries[4:] {
		if v.Level == "warn" {
			warnings++
		}
	}
	require.Equal(t, 1, warnings)
	require.Equal(t, uint64(16), events.entries[len(events.entries)-1].Fields["accepted"])
}
