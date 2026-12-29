// Package leyia stores optional measurements outside the billing transaction.
package leyia

import (
	"context"
	"crypto/sha256"
	"database/sql"
	_ "embed"
	"fmt"
	"log"
	"os"
	"sync"
	"sync/atomic"
	"time"

	"github.com/Wei-Shaw/sub2api/internal/leyia/hooks"
	"github.com/Wei-Shaw/sub2api/internal/leyia/officialstatus"
	"github.com/Wei-Shaw/sub2api/internal/leyia/smartkey"
	"github.com/Wei-Shaw/sub2api/internal/pkg/logger"
	"github.com/lib/pq"
	"go.uber.org/zap"
)

//go:embed 001.sql
var migration string

//go:embed 002.sql
var addAttempts string

//go:embed 003.sql
var addUpstream string

//go:embed 004.sql
var addSettings string

//go:embed 005.sql
var addSmartKeys string

//go:embed 006.sql
var addSmartReceipts string

func migrate(ctx context.Context, db *sql.DB) error {
	tx, err := db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback() }() // Also runs after commit or explicit rollback.
	if _, err = tx.ExecContext(ctx, "SELECT pg_advisory_xact_lock(721930224); CREATE SCHEMA IF NOT EXISTS leyia; CREATE TABLE IF NOT EXISTS leyia.migrations(version integer PRIMARY KEY, checksum text NOT NULL, applied_at timestamptz DEFAULT now())"); err != nil {
		return err
	}
	for i, script := range []string{migration, addAttempts, addUpstream, addSettings, addSmartKeys, addSmartReceipts} {
		version := i + 1
		sum := fmt.Sprintf("%x", sha256.Sum256([]byte(script)))
		var got string
		err = tx.QueryRowContext(ctx, "SELECT checksum FROM leyia.migrations WHERE version=$1", version).Scan(&got)
		switch err {
		case sql.ErrNoRows:
			if _, err = tx.ExecContext(ctx, script); err != nil {
				return err
			}
			if _, err = tx.ExecContext(ctx, "INSERT INTO leyia.migrations(version,checksum) VALUES($1,$2)", version, sum); err != nil {
				return err
			}
		case nil:
			if got != sum {
				return fmt.Errorf("leyia migration checksum mismatch at %d", version)
			}
		default:
			return err
		}
	}
	return tx.Commit()
}

type Key = hooks.Key
type sample struct {
	Key
	size, attempts, upstream int64
}

const (
	queueCapacity      = 4096
	batchSize          = 256
	flushInterval      = 25 * time.Millisecond
	shutdownDrainLimit = time.Second
)

type store struct {
	// Serializes periodic and shutdown reports only. Producers never take this lock.
	reportMu   sync.Mutex
	lastAlerts map[string]uint64
	managed    bool
	policy     atomic.Pointer[Settings]
	changed    chan struct{}
	counters
	wake                            chan struct{}
	admission                       sync.RWMutex // A writer only takes this lock when stopping.
	stopping                        bool
	db                              *sql.DB
	queue                           chan sample
	days                            int
	dropped, failed, reads, written atomic.Uint64
}

func newStore(db *sql.DB, days int) *store {
	return &store{db: db, changed: make(chan struct{}, 1), days: days, queue: make(chan sample, queueCapacity), wake: make(chan struct{}, 1)}
}

// Absent enables the release defaults. Explicit 0 or invalid values fail closed.
func collect(name string) bool {
	value, present := os.LookupEnv(name)
	return !present || value == "1"
}

func Start(dsn string) func() {
	noop := func() {}
	defaults := environment()
	db, err := sql.Open("postgres", dsn+" connect_timeout=2")
	if err != nil {
		return smartkey.Guard(nil)
	}
	db.SetMaxOpenConns(2)
	db.SetMaxIdleConns(2)
	ctx, cancel := context.WithTimeout(context.Background(), 4*time.Second)
	defer cancel()
	if defaults.CleanupOnly {
		var exists bool
		err = db.QueryRowContext(ctx, "SELECT to_regclass('leyia.settings') IS NOT NULL").Scan(&exists)
		if err != nil || !exists {
			stopGuard := smartkey.Guard(db)
			_ = db.Close()
			if err == nil && defaults.Days >= 1 && defaults.Days <= 3650 {
				clean := (&store{days: defaults.Days}).maintain(dsn)
				return func() { clean(); stopGuard() }
			}
			return stopGuard
		}
	} else if err = migrate(ctx, db); err != nil {
		stopGuard := smartkey.Guard(db)
		_ = db.Close()
		log.Printf("leyia: migration unavailable (%T); disabled", err)
		return stopGuard
	}
	s := newStore(db, defaults.Days)
	s.managed = true
	m := &controller{store: s, fallback: defaults}
	if !live.CompareAndSwap(nil, m) {
		_ = db.Close()
		return noop
	}
	if _, err = m.refresh(ctx); err != nil {
		log.Print("leyia: settings unavailable, collection paused")
	}
	lifetime, end := context.WithCancel(context.Background())
	go m.poll(lifetime)
	stopOfficial, stopSmart := noop, noop
	if !defaults.CleanupOnly {
		stopOfficial = officialstatus.Start(lifetime, db)
		stopSmart = smartkey.Start(lifetime, dsn)
	} else {
		stopSmart = smartkey.Guard(db)
	}
	stopCleaner := s.maintain(dsn)
	stop := make(chan struct{})
	done := make(chan struct{})
	go func() { defer close(done); s.run(stop, flushInterval) }()
	return sync.OnceFunc(func() {
		stopSmart()
		stopOfficial()
		end()
		live.CompareAndSwap(m, nil)
		m.mu.Lock()
		m.closed = true
		if m.stop != nil {
			m.stop()
		}
		m.mu.Unlock()
		s.stopAccepting()
		close(stop)
		stopCleaner()
		<-done
		s.report()
		_ = db.Close()
	})
}

// A callback that already loaded the registration may still be running. Seal
// admission before draining. Never close the producer channel under a sender.
func (s *store) stopAccepting() {
	s.admission.Lock()
	s.stopping = true
	s.admission.Unlock()
}

// One outstanding signal suffices. The consumer rechecks after every batch.
func (s *store) notifyFull() {
	if len(s.queue) >= batchSize {
		select {
		case s.wake <- struct{}{}:
		default:
		}
	}
}

func (s *store) TryRecord(k Key, observation hooks.Snapshot) {
	if k.ID <= 0 || k.User <= 0 || !observation.Present() {
		s.refused.Add(1)
		return
	}
	if !s.admission.TryRLock() {
		s.shutdownDrop.Add(1)
		s.dropped.Add(1)
		return
	}
	defer s.admission.RUnlock()
	if s.stopping {
		s.shutdownDrop.Add(1)
		s.dropped.Add(1)
		return
	}
	size := int64(-1)
	if observation.HasBody && observation.BodyBytes >= 0 {
		size = observation.BodyBytes
	}
	upstream := int64(-1)
	if observation.HasUpstream && observation.UpstreamBytes >= 0 {
		upstream = observation.UpstreamBytes
	}
	select {
	case s.queue <- sample{upstream: upstream, Key: k, size: size, attempts: max(0, observation.Attempts)}:
		s.accepted.Add(1)
		s.notifyFull()
	default:
		s.full.Add(1)
		s.dropped.Add(1)
	}
}

// Only the worker consumes queue items; an idle tick never allocates arrays.
func (s *store) flush(parent context.Context) {
	n := min(batchSize, len(s.queue))
	if n == 0 {
		return
	}
	ids, users, sizes := make([]int64, n), make([]int64, n), make([]int64, n)
	attempts, upstreams := make([]int64, n), make([]int64, n)
	for i := range n {
		m := <-s.queue
		attempts[i] = m.attempts
		upstreams[i] = m.upstream
		ids[i], users[i], sizes[i] = m.ID, m.User, m.size
	}
	ctx, cancel := context.WithTimeout(parent, 250*time.Millisecond)
	defer cancel()
	res, err := s.db.ExecContext(ctx, "INSERT INTO leyia.request_metrics(usage_log_id,user_id,request_body_bytes,upstream_attempts,upstream_request_body_bytes) SELECT id,uid,NULLIF(n,-1),NULLIF(a,0),NULLIF(b,-1) FROM unnest($1::bigint[],$2::bigint[],$3::bigint[],$4::bigint[],$5::bigint[]) AS batch(id,uid,n,a,b) ON CONFLICT DO NOTHING", pq.Array(ids), pq.Array(users), pq.Array(sizes), pq.Array(attempts), pq.Array(upstreams))
	if err != nil {
		s.failed.Add(uint64(len(ids)))
		s.writeErrors.Add(uint64(len(ids)))
		if ctx.Err() == context.DeadlineExceeded {
			s.timeouts.Add(1)
		}
		return
	}
	count, err := res.RowsAffected()
	if err != nil {
		s.writeErrors.Add(uint64(n))
		return
	}
	s.duplicates.Add(uint64(n) - uint64(count))
	s.written.Add(uint64(count))
}

// A single deadline covers all remaining batches, including the partial tail.
func (s *store) drain(ctx context.Context) {
	for len(s.queue) > 0 && ctx.Err() == nil {
		s.flush(ctx)
	}
	for len(s.queue) > 0 {
		<-s.queue
		s.shutdownDrop.Add(1)
		s.dropped.Add(1)
	}
}

func (s *store) run(stop <-chan struct{}, interval time.Duration) {
	tick := time.NewTicker(interval)
	defer tick.Stop()

	defer func() {
		ctx, cancel := context.WithTimeout(context.Background(), shutdownDrainLimit)
		defer cancel()
		s.drain(ctx)
	}()

	for {
		// A busy writer must not starve shutdown while more work is ready.
		select {
		case <-stop:
			return
		default:
		}
		select {
		case <-stop:
			return
		case <-s.wake:
			if len(s.queue) < batchSize {
				continue
			}
		case <-tick.C:
		}
		s.flush(context.Background())
		s.notifyFull()
	}
}

func (s *store) report() {
	s.reportMu.Lock()
	defer s.reportMu.Unlock()

	// Keep cumulative measurements intact. An incomplete observation or unknown
	// primary receipt alone does not establish a lost sample or a billing failure.
	fields := []zap.Field{
		zap.Int("queue", len(s.queue)), zap.Uint64("accepted", s.accepted.Load()),
		zap.Uint64("written", s.written.Load()), zap.Uint64("conflict", s.duplicates.Load()),
		zap.Uint64("reads", s.reads.Load()), zap.Uint64("expired", s.expired.Load()),
		zap.Uint64("orphans", s.orphans.Load()), zap.Uint64("passes", s.passes.Load()),
		zap.Uint64("cleanup_busy", s.contended.Load()), zap.Int64("last_cleanup_unix", s.lastClean.Load()),
		zap.Int64("expiry_lag_s", s.lag.Load()), zap.Uint64("primary_unknown", hooks.UnknownCount()),
		zap.Uint64("incomplete", hooks.IncompleteCount()),
	}
	if s.lastAlerts == nil {
		s.lastAlerts = make(map[string]uint64)
	}
	level := logger.LevelInfo
	for _, counter := range []struct {
		name  string
		total uint64
	}{
		{"refused", s.refused.Load()}, {"dropped", s.dropped.Load()},
		{"queue_full", s.full.Load()}, {"shutdown_drop", s.shutdownDrop.Load()},
		{"write_unconfirmed", s.writeErrors.Load()}, {"read_errors", s.readErrors.Load()},
		{"io_timeouts", s.timeouts.Load()}, {"cleanup_errors", s.cleanupErrors.Load()},
		{"cleanup_timeouts", s.cleanupTimeouts.Load()},
	} {
		fields = append(fields, zap.Uint64(counter.name, counter.total))
		if prev := s.lastAlerts[counter.name]; counter.total > prev {
			level = logger.LevelWarn
			fields = append(fields, zap.Uint64(counter.name+"_delta", counter.total-prev))
		}
		s.lastAlerts[counter.name] = counter.total
	}
	logger.L().Named("leyia.metrics").Log(level, "leyia metrics", fields...)
}

// Lookup accepts only IDs already authorized by the caller. Match the owner again.
func (s *store) Lookup(parent context.Context, keys []Key) map[Key]hooks.Fields {
	if s == nil || len(keys) == 0 {
		return nil
	}
	ids := make([]int64, len(keys))
	users := make([]int64, len(keys))
	for i, k := range keys {
		ids[i] = k.ID
		users[i] = k.User
	}
	ctx, cancel := context.WithTimeout(parent, 100*time.Millisecond)
	defer cancel()
	s.reads.Add(1)
	rows, err := s.db.QueryContext(ctx, "SELECT m.usage_log_id,m.user_id,m.request_body_bytes,m.upstream_attempts,m.upstream_request_body_bytes FROM leyia.request_metrics m JOIN unnest($1::bigint[],$2::bigint[]) k(id,owner_id) ON m.usage_log_id=k.id AND m.user_id=k.owner_id WHERE m.created_at>=now()-$3::int*interval '1 day'", pq.Array(ids), pq.Array(users), s.retention())
	if err != nil {
		s.failed.Add(1)
		s.readErrors.Add(1)
		if ctx.Err() == context.DeadlineExceeded {
			s.timeouts.Add(1)
		}
		return nil
	}
	defer func() { _ = rows.Close() }() // Iteration errors are checked via rows.Err().
	out := make(map[Key]hooks.Fields)
	for rows.Next() {
		var k Key
		var n, a, up *int64
		if rows.Scan(&k.ID, &k.User, &n, &a, &up) != nil {
			s.failed.Add(1)
			s.readErrors.Add(1)
			if ctx.Err() == context.DeadlineExceeded {
				s.timeouts.Add(1)
			}
			return nil
		}
		out[k] = hooks.Fields{RequestBodyBytes: n, Admin: hooks.AdminFields{UpstreamAttempts: a, UpstreamRequestBodyBytes: up}}
	}
	if rows.Err() != nil {
		s.failed.Add(1)
		s.readErrors.Add(1)
		if ctx.Err() == context.DeadlineExceeded {
			s.timeouts.Add(1)
		}
		return nil
	}
	return out
}
