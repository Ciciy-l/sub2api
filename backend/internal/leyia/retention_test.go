package leyia

import (
	"context"
	"database/sql"
	"os"
	"testing"
	"time"

	"github.com/Wei-Shaw/sub2api/internal/leyia/hooks"
	"github.com/stretchr/testify/require"
)

func TestRetentionPressure(t *testing.T) {
	if os.Getenv("LEYIA_DISPOSABLE_TEST") != "1" {
		t.Skip("private fixture only")
	}
	const dsn = "host=leyia-pilot-pg user=postgres dbname=leyia_review sslmode=disable"
	ctx := context.Background()
	db, err := sql.Open("postgres", dsn)
	require.NoError(t, err)
	defer func() { require.NoError(t, db.Close()) }()
	run := func(q string) { _, e := db.Exec(q); require.NoError(t, e) }
	count := func(q string) int64 { var n int64; require.NoError(t, db.QueryRow(q).Scan(&n)); return n }
	for _, key := range []string{"LEYIA_REQUEST_METRICS", "LEYIA_UPSTREAM_ATTEMPTS", "LEYIA_UPSTREAM_BYTES", "LEYIA_CLEANUP_ONLY"} {
		t.Setenv(key, "0")
	}
	t.Setenv("LEYIA_CLEANUP_ONLY", "1")
	absent := Start(dsn)
	time.Sleep(100 * time.Millisecond)
	absent()
	require.Zero(t, count("SELECT count(*) FROM pg_namespace WHERE nspname='leyia'"))
	run("CREATE TABLE public.usage_logs(id bigint PRIMARY KEY,user_id bigint NOT NULL)")
	require.NoError(t, migrate(ctx, db))
	s := newStore(db, 30)
	run("INSERT INTO public.usage_logs SELECT i,1 FROM generate_series(1,120000) i;INSERT INTO leyia.request_metrics(usage_log_id,user_id,request_body_bytes,created_at) SELECT id,user_id,12,now()-interval '31 days' FROM public.usage_logs WHERE id<=100000;ANALYZE leyia.request_metrics;ANALYZE public.usage_logs")
	s.measureLag(ctx, db)
	require.GreaterOrEqual(t, s.lag.Load(), int64(86000))
	require.Empty(t, s.Lookup(ctx, []Key{{ID: 1, User: 1}}))
	// Clean via the actual background loop while writing through the queue.
	stop := make(chan struct{})
	done := make(chan struct{})
	go func() { defer close(done); s.run(stop, flushInterval) }()
	defer func() { s.stopAccepting(); close(stop); <-done }()
	start := time.Now()
	finish := s.maintain(dsn)
	defer finish()
	for i := int64(100001); i <= 120000; i++ {
		s.TryRecord(Key{ID: i, User: 1}, hooks.Snapshot{HasBody: true, BodyBytes: i})
		if i%100 == 0 {
			time.Sleep(10 * time.Millisecond)
		}
	}
	require.Eventually(t, func() bool { return s.expired.Load() == 100000 && s.written.Load() == 20000 }, 20*time.Second, 50*time.Millisecond)
	finish()
	require.Zero(t, s.dropped.Load()+s.failed.Load()+s.cleanupErrors.Load())
	require.EqualValues(t, 20000, count("SELECT count(*) FROM leyia.request_metrics"))
	t.Logf("expired=%d written=%d dropped=%d elapsed=%v", s.expired.Load(), s.written.Load(), s.dropped.Load(), time.Since(start))
	// Simulate another process holding the transaction lock. No cursor advance.
	holder, err := db.Begin()
	require.NoError(t, err)
	defer func() { _ = holder.Rollback() }() // Also runs after commit or explicit rollback.
	_, err = holder.Exec("SELECT pg_advisory_xact_lock(721930225)")
	require.NoError(t, err)
	var c sweep
	more, err := s.step(ctx, db, &c)
	require.NoError(t, err)
	require.False(t, more)
	require.Zero(t, c)
	require.EqualValues(t, 1, s.contended.Load())
	require.NoError(t, holder.Rollback())
	step := func() { _, e := s.step(ctx, db, &c); require.NoError(t, e) }
	step()
	require.EqualValues(t, 120000, c.through)
	run("DELETE FROM public.usage_logs WHERE id=100001")
	for i := 0; i < 12 && c.through != 0; i++ {
		run("WITH u AS (INSERT INTO public.usage_logs SELECT i,1 FROM generate_series((SELECT max(id)+1 FROM public.usage_logs),(SELECT max(id)+3000 FROM public.usage_logs)) i RETURNING id) INSERT INTO leyia.request_metrics(usage_log_id,user_id,request_body_bytes) SELECT id,1,20 FROM u")
		step()
	}
	require.Zero(t, c.through)
	step()
	require.EqualValues(t, 1, s.orphans.Load())
	require.Zero(t, count("SELECT count(*) FROM leyia.request_metrics WHERE usage_log_id=100001"))
	run("UPDATE leyia.request_metrics SET created_at=now()-interval '31 days' WHERE usage_log_id=100002")
	t.Setenv("LEYIA_REQUEST_METRICS", "1")
	cleanup := Start(dsn)
	defer cleanup()
	require.False(t, hooks.Enabled())
	require.Eventually(t, func() bool { return count("SELECT count(*) FROM leyia.request_metrics WHERE usage_log_id=100002") == 0 }, 3*time.Second, 20*time.Millisecond)
	cleanup()
	tx, e := db.Begin()
	require.NoError(t, e)
	defer func() { _ = tx.Rollback() }() // Also runs after commit or explicit rollback.
	_, e = tx.Exec("LOCK TABLE leyia.request_metrics IN ACCESS EXCLUSIVE MODE")
	require.NoError(t, e)
	checkpoint := c
	_, err = s.step(ctx, db, &c)
	require.Error(t, err)
	require.Equal(t, checkpoint, c)
	require.EqualValues(t, 1, s.cleanupTimeouts.Load())
	closeWorker := s.maintain(dsn)
	time.Sleep(50 * time.Millisecond)
	start = time.Now()
	closeWorker()
	require.Less(t, time.Since(start), 1500*time.Millisecond)
}
