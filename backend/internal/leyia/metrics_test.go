package leyia

import (
	"context"
	"crypto/sha256"
	"database/sql"
	"fmt"
	"os"
	"sync"
	"testing"
	"time"

	"github.com/DATA-DOG/go-sqlmock"
	"github.com/Wei-Shaw/sub2api/internal/leyia/hooks"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestSnapshotQueue(t *testing.T) {
	s := &store{queue: make(chan sample, 1)}
	stop, ok := hooks.Register(s)
	require.True(t, ok)
	defer stop()
	v := hooks.Snapshot{HasBody: true}
	hooks.Inserted(Key{ID: 1, User: 2}, v)
	v.BodyBytes = 3
	hooks.Inserted(Key{ID: 2, User: 2}, v)
	require.Equal(t, uint64(1), s.dropped.Load())
	require.EqualValues(t, 1, s.full.Load())
	s.TryRecord(Key{}, v)
	require.EqualValues(t, 1, s.refused.Load())
	require.Zero(t, (<-s.queue).size)
}

// Only a new disposable database on the private test network, never an app DSN.
func TestMetricsPostgres(t *testing.T) {
	if os.Getenv("LEYIA_DISPOSABLE_TEST") != "1" {
		t.Skip("requires isolated PostgreSQL")
	}
	db, err := sql.Open("postgres", "host=leyia-pilot-pg user=postgres dbname=leyia_test sslmode=disable")
	require.NoError(t, err)
	defer func() { require.NoError(t, db.Close()) }()
	ctx := context.Background()
	exec := func(q string) { _, err := db.Exec(q); require.NoError(t, err) }
	exec("CREATE TABLE public.usage_logs(id bigserial primary key,user_id bigint,request_id text,api_key_id bigint,unique(request_id,api_key_id))")
	// Upgrade from the immutable first revision with a real zero-byte row.
	exec("CREATE SCHEMA leyia; CREATE TABLE leyia.migrations(version integer PRIMARY KEY,checksum text NOT NULL);" + migration)
	_, err = db.Exec("INSERT INTO leyia.migrations VALUES(1,$1)", fmt.Sprintf("%x", sha256.Sum256([]byte(migration))))
	require.NoError(t, err)
	exec("INSERT INTO leyia.request_metrics(usage_log_id,user_id,request_body_bytes) VALUES(88,2,0)")
	// A bad later checksum must roll back both the nullable change and the
	// earlier migration ledger insert. Never repair history in the application.
	exec("INSERT INTO leyia.migrations(version,checksum) VALUES(3,'bad')")
	require.ErrorContains(t, migrate(ctx, db), "checksum mismatch at 3")
	t.Setenv("LEYIA_REQUEST_METRICS", "1")
	stopDisabled := Start("host=leyia-pilot-pg user=postgres dbname=leyia_test sslmode=disable")
	require.False(t, hooks.Enabled())
	stopDisabled()
	var unchanged bool
	require.NoError(t, db.QueryRow("SELECT NOT EXISTS (SELECT 1 FROM leyia.migrations WHERE version=2) AND NOT EXISTS (SELECT 1 FROM information_schema.columns WHERE table_schema='leyia' AND table_name='request_metrics' AND column_name='upstream_attempts') AND EXISTS (SELECT 1 FROM information_schema.columns WHERE table_schema='leyia' AND table_name='request_metrics' AND column_name='request_body_bytes' AND is_nullable='NO')").Scan(&unchanged))
	require.True(t, unchanged)
	exec("DELETE FROM leyia.migrations WHERE version=3")
	for range 2 {
		require.NoError(t, migrate(ctx, db))
	}
	s := &store{db: db, days: 1, queue: make(chan sample, 10)}
	s.TryRecord(Key{ID: 91, User: 2}, hooks.Snapshot{HasUpstream: true, UpstreamBytes: 0})
	s.TryRecord(Key{ID: 89, User: 2}, hooks.Snapshot{Attempts: 3})
	s.TryRecord(Key{ID: 90, User: 2}, hooks.Snapshot{HasBody: true, BodyBytes: 7, Attempts: 2})
	s.flush(ctx)
	check := s.Lookup(ctx, []Key{{ID: 88, User: 2}, {ID: 89, User: 2}, {ID: 90, User: 2}, {ID: 91, User: 2}})
	require.Len(t, check, 4)
	require.Nil(t, check[Key{ID: 91, User: 2}].Admin.UpstreamAttempts)
	require.Nil(t, check[Key{ID: 91, User: 2}].RequestBodyBytes)
	require.Zero(t, *check[Key{ID: 91, User: 2}].Admin.UpstreamRequestBodyBytes)
	require.Zero(t, *check[Key{ID: 88, User: 2}].RequestBodyBytes)
	require.Nil(t, check[Key{ID: 88, User: 2}].Admin.UpstreamAttempts)
	require.Nil(t, check[Key{ID: 89, User: 2}].RequestBodyBytes)
	require.Equal(t, int64(3), *check[Key{ID: 89, User: 2}].Admin.UpstreamAttempts)
	require.Equal(t, int64(2), *check[Key{ID: 90, User: 2}].Admin.UpstreamAttempts)
	require.Equal(t, int64(7), *check[Key{ID: 90, User: 2}].RequestBodyBytes)
	s.reads.Store(0)
	exec("DELETE FROM leyia.request_metrics WHERE usage_log_id>=88")
	stop, ok := hooks.Register(s)
	require.True(t, ok)
	defer stop()
	zero, large := int64(0), int64(1<<20)
	record := func(id, user int64, n *int64) {
		hooks.Inserted(Key{ID: id, User: user}, hooks.Snapshot{BodyBytes: *n, HasBody: true})
	}
	exec("INSERT INTO public.usage_logs(user_id,request_id,api_key_id) VALUES(2,'same',4),(1,'same',3)")
	record(1, 2, &large)
	record(2, 1, &zero)
	require.Len(t, s.queue, 2)
	s.flush(ctx)
	record(2, 1, &large)
	s.flush(ctx)
	keys := []Key{{ID: 1, User: 2}, {ID: 2, User: 1}, {ID: 1, User: 1}, {ID: 3, User: 1}}
	out := hooks.Lookup(ctx, keys)
	require.Len(t, out, 2)
	require.Equal(t, large, *out[keys[0]].RequestBodyBytes)
	require.Zero(t, *out[keys[1]].RequestBodyBytes)
	require.Equal(t, uint64(1), s.reads.Load())
	tx, err := db.Begin()
	require.NoError(t, err)
	defer func() { _ = tx.Rollback() }() // Also runs after commit or explicit rollback.
	_, err = tx.Exec("LOCK TABLE leyia.request_metrics IN ACCESS EXCLUSIVE MODE")
	require.NoError(t, err)
	start := time.Now()
	require.Empty(t, hooks.Lookup(ctx, keys))
	record(3, 1, &large)
	s.flush(ctx)
	require.EqualValues(t, 2, s.timeouts.Load())
	require.EqualValues(t, 1, s.writeErrors.Load())
	require.EqualValues(t, 1, s.readErrors.Load())
	require.Less(t, time.Since(start), 2*time.Second)
	require.NoError(t, tx.Rollback())
	exec("UPDATE leyia.request_metrics SET created_at=now()-interval '2 days' WHERE usage_log_id=1;DELETE FROM public.usage_logs WHERE id=2")
	_, cleanErr := s.step(ctx, db, &sweep{})
	require.NoError(t, cleanErr)
	var count int
	require.NoError(t, db.QueryRow("select count(*) from leyia.request_metrics").Scan(&count))
	require.Zero(t, count)
	// Start shutdown with 15 full batches and a partial tail already waiting.
	pending := newStore(db, 1)
	for i := range queueCapacity - 1 {
		pending.TryRecord(Key{ID: int64(100 + i), User: 2}, hooks.Snapshot{HasBody: true, BodyBytes: int64(i)})
	}
	pending.stopAccepting()
	stopWorker := make(chan struct{})
	close(stopWorker)
	pending.run(stopWorker, time.Hour)
	require.NoError(t, db.QueryRow("SELECT count(*) FROM leyia.request_metrics").Scan(&count))
	require.Equal(t, queueCapacity-1, count)
	require.Zero(t, pending.dropped.Load()+pending.failed.Load())
	// A blocked INSERT may consume the drain deadline but never the main pool.
	blocked := newStore(db, 1)
	for i := range batchSize + 5 {
		blocked.TryRecord(Key{ID: int64(10000 + i), User: 3}, hooks.Snapshot{HasBody: true})
	}
	blocked.stopAccepting()
	hold, err := db.Begin()
	require.NoError(t, err)
	defer func() { _ = hold.Rollback() }() // Also runs after commit or explicit rollback.
	_, err = hold.Exec("LOCK TABLE leyia.request_metrics IN ACCESS EXCLUSIVE MODE")
	require.NoError(t, err)
	limited, cancel := context.WithTimeout(ctx, 60*time.Millisecond)
	blocked.drain(limited)
	cancel()
	require.NoError(t, hold.Rollback())
	require.Equal(t, uint64(batchSize), blocked.failed.Load())
	require.Equal(t, uint64(5), blocked.dropped.Load())
	require.Empty(t, blocked.queue)
	exec("DROP TABLE leyia.request_metrics")
	require.Empty(t, hooks.Lookup(ctx, keys))
	record(1, 2, &zero)
	s.flush(ctx)
	require.Equal(t, uint64(4), s.failed.Load())
}

func TestQueueCoalescedWakeAndTail(t *testing.T) {
	db, mock, err := sqlmock.New()
	require.NoError(t, err)
	defer func() { mock.ExpectClose(); require.NoError(t, db.Close()) }()
	s := newStore(db, 30)
	for _, n := range []int64{batchSize, batchSize, batchSize, 17} {
		mock.ExpectExec("INSERT INTO leyia.request_metrics").WillReturnResult(sqlmock.NewResult(0, n))
	}
	const total = 3*batchSize + 17
	for i := 1; i <= total; i++ {
		s.TryRecord(Key{ID: int64(i), User: 7}, hooks.Snapshot{HasBody: true, BodyBytes: 37})
	}
	require.Len(t, s.wake, 1)
	stop, done := make(chan struct{}), make(chan struct{})
	go func() { defer close(done); s.run(stop, time.Hour) }()
	// With the timer effectively disabled, one notification must empty all full batches.
	ok := assert.Eventually(t, func() bool { return s.written.Load() == 3*batchSize }, 2*time.Second, time.Millisecond)
	s.stopAccepting()
	close(stop)
	<-done
	require.True(t, ok)
	require.Equal(t, uint64(total), s.written.Load())
	require.Empty(t, s.queue)
	require.Zero(t, s.failed.Load())
	require.Zero(t, s.dropped.Load())
	require.NoError(t, mock.ExpectationsWereMet())
}

func TestQueueSparseTick(t *testing.T) {
	db, m, err := sqlmock.New()
	require.NoError(t, err)
	defer func() { m.ExpectClose(); require.NoError(t, db.Close()) }()
	s := newStore(db, 30)
	m.ExpectExec("INSERT INTO leyia.request_metrics").WillReturnResult(sqlmock.NewResult(0, 1))
	s.TryRecord(Key{ID: 42, User: 7}, hooks.Snapshot{HasBody: true})
	require.Empty(t, s.wake)
	stop, done := make(chan struct{}), make(chan struct{})
	go func() { defer close(done); s.run(stop, flushInterval) }()
	defer func() { s.stopAccepting(); close(stop); <-done }()
	require.Eventually(t, func() bool { return s.written.Load() == 1 }, 2*time.Second, time.Millisecond)
	require.NoError(t, m.ExpectationsWereMet())
}

func TestQueueStopMultipleBatchesAndExpiredDeadline(t *testing.T) {
	for _, expired := range []bool{false, true} {
		db, m, err := sqlmock.New()
		require.NoError(t, err)
		s := newStore(db, 30)
		const total = queueCapacity - 1
		for i := range total {
			s.TryRecord(Key{ID: int64(i + 1), User: 7}, hooks.Snapshot{HasBody: true})
		}
		s.stopAccepting()
		ctx, cancel := context.WithTimeout(context.Background(), shutdownDrainLimit)
		if expired {
			cancel()
		} else {
			for left := total; left > 0; left -= batchSize {
				m.ExpectExec("INSERT INTO leyia.request_metrics").WillReturnResult(sqlmock.NewResult(0, int64(min(left, batchSize))))
			}
		}
		s.drain(ctx)
		cancel()
		require.Empty(t, s.queue)
		require.NoError(t, m.ExpectationsWereMet())
		require.Zero(t, s.failed.Load())
		require.Equal(t, uint64(total), s.written.Load()+s.dropped.Load())
		if expired {
			require.Equal(t, uint64(total), s.dropped.Load())
		} else {
			require.Zero(t, s.dropped.Load())
		}
		_ = db.Close()
	}
}

func TestQueueConcurrentAdmissionShutdown(t *testing.T) {
	s := newStore(nil, 30)
	var wg sync.WaitGroup
	gate := make(chan struct{})
	const senders = 12
	for i := range senders {
		wg.Add(1)
		go func() {
			defer wg.Done()
			<-gate
			for j := range 1000 {
				s.TryRecord(Key{ID: int64(i*1000 + j + 1), User: 5}, hooks.Snapshot{HasBody: true})
			}
		}()
	}
	close(gate)
	s.stopAccepting()
	wg.Wait()
	n := len(s.queue)
	s.TryRecord(Key{ID: 12345, User: 5}, hooks.Snapshot{HasBody: true})
	require.Len(t, s.queue, n)
	require.Equal(t, uint64(senders*1000+1), uint64(n)+s.dropped.Load())
}
