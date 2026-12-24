package leyia

import (
	"context"
	"database/sql"
	"log"
	"sync"
	"sync/atomic"
	"time"
)

// One cursor per worker. New rows cannot move the target of the current pass.
type sweep struct{ after, through int64 }

const chunk = 2000
const deleteSQL = `WITH expired AS MATERIALIZED (
 SELECT usage_log_id FROM leyia.request_metrics
 WHERE created_at < now()-$1::int*interval '1 day'
 ORDER BY created_at LIMIT $4 FOR UPDATE SKIP LOCKED
), batch AS MATERIALIZED (
 SELECT usage_log_id,user_id FROM leyia.request_metrics
 WHERE usage_log_id>$2 AND usage_log_id<=$3 ORDER BY usage_log_id LIMIT $4
), victims AS (
 SELECT usage_log_id,true AS aged FROM expired UNION ALL
 SELECT b.usage_log_id,false FROM batch b WHERE NOT EXISTS
 (SELECT FROM public.usage_logs u WHERE u.id=b.usage_log_id AND u.user_id=b.user_id)
 AND NOT EXISTS (SELECT FROM expired e WHERE e.usage_log_id=b.usage_log_id)
), removed AS (
 DELETE FROM leyia.request_metrics m USING victims v
 WHERE m.usage_log_id=v.usage_log_id RETURNING v.aged
)
SELECT coalesce((SELECT max(usage_log_id) FROM batch),0),
 count(*) FILTER (WHERE aged),count(*) FILTER (WHERE NOT aged) FROM removed`

// Serialize only cleanup transactions; never take locks on the main write path.
func (s *store) step(parent context.Context, db *sql.DB, c *sweep) (bool, error) {
	ctx, cancel := context.WithTimeout(parent, 500*time.Millisecond)
	defer cancel()
	defer func() {
		if ctx.Err() == context.DeadlineExceeded {
			s.cleanupTimeouts.Add(1)
		}
	}()
	tx, err := db.BeginTx(ctx, nil)
	if err != nil {
		return false, err
	}
	defer func() { _ = tx.Rollback() }() // Also runs after commit or explicit rollback.
	var locked bool
	if err = tx.QueryRowContext(ctx, "SELECT pg_try_advisory_xact_lock(721930225)").Scan(&locked); err != nil {
		return false, err
	}
	if !locked {
		s.contended.Add(1)
		return false, nil
	}
	if s.managed {
		v := s.policy.Load()
		if v == nil || (!v.CleanupOnly && !v.options().Enabled()) {
			return false, nil
		}
		var revision int64
		if err = tx.QueryRowContext(ctx, "SELECT coalesce((SELECT revision FROM leyia.settings WHERE name='usage'),0)").Scan(&revision); err != nil {
			return false, err
		}
		if revision != v.Revision {
			return false, nil
		}
	}
	upper := c.through
	if upper == 0 {
		if err = tx.QueryRowContext(ctx, "SELECT coalesce(max(usage_log_id),0) FROM leyia.request_metrics").Scan(&upper); err != nil {
			return false, err
		}
	}
	var next, aged, orphans int64
	if err = tx.QueryRowContext(ctx, deleteSQL, s.retention(), c.after, upper, chunk).Scan(&next, &aged, &orphans); err != nil {
		return false, err
	}
	if err = tx.Commit(); err != nil {
		return false, err
	}
	s.expired.Add(uint64(aged))
	s.orphans.Add(uint64(orphans))
	s.lastClean.Store(time.Now().Unix())
	*c = sweep{next, upper}
	if next == 0 || next >= upper {
		*c = sweep{}
		s.passes.Add(1)
	}
	return c.through != 0 || aged == chunk, nil
}

// Do not create an extension or run migrations when collection is off.
func (s *store) maintain(dsn string) func() {
	s.lag.Store(-1)
	db, err := sql.Open("postgres", dsn+" connect_timeout=2")
	if err != nil {
		log.Print("leyia cleanup unavailable")
		return func() {}
	}
	db.SetMaxOpenConns(1)
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan struct{})
	go func() {
		defer close(done)
		defer func() {
			if err := db.Close(); err != nil {
				log.Print("leyia: closing cleanup pool failed")
			}
		}()
		if s.queue == nil {
			// A cleanup-only process must never bootstrap an extension.
			probe, stop := context.WithTimeout(ctx, 2*time.Second)
			var exists bool
			err := db.QueryRowContext(probe, "SELECT to_regclass('leyia.request_metrics') IS NOT NULL").Scan(&exists)
			stop()
			if err == nil && !exists {
				log.Print("leyia cleanup: no extension table; idle until restart")
				return
			}
		}
		var c sweep
		timer := time.NewTimer(0)
		defer timer.Stop()
		for {
			select {
			case <-ctx.Done():
				return
			case <-timer.C:
			case <-s.changed:
			}
			if s.managed {
				v := s.policy.Load()
				if v == nil || (!v.CleanupOnly && !v.options().Enabled()) {
					timer.Reset(30 * time.Second)
					continue
				}
			}
			// Limit burst time even under sustained backlog. Preserve partial cursor.
			more := true
			deadline := time.Now().Add(2 * time.Second)
			for i := 0; i < 32 && more && time.Now().Before(deadline); i++ {
				if ctx.Err() != nil {
					return
				}
				var e error
				more, e = s.step(ctx, db, &c)
				if e != nil {
					if ctx.Err() != nil {
						return
					}
					s.cleanupErrors.Add(1)
					more = false
					break
				}
			}
			if ctx.Err() != nil {
				return
			}
			s.measureLag(ctx, db)
			s.report()
			if more {
				timer.Reset(time.Second)
			} else {
				timer.Reset(30 * time.Second)
			}
		}
	}()
	return sync.OnceFunc(func() {
		cancel()
		select {
		case <-done:
		case <-time.After(time.Second):
			log.Print("leyia cleanup shutdown timeout")
		}
	})
}
func (s *store) measureLag(parent context.Context, db *sql.DB) {
	ctx, cancel := context.WithTimeout(parent, 500*time.Millisecond)
	defer cancel()
	var lag int64
	if err := db.QueryRowContext(ctx, `SELECT greatest(0,extract(epoch FROM now()-min(created_at)-$1::int*interval '1 day'))::bigint FROM leyia.request_metrics`, s.retention()).Scan(&lag); err != nil {
		s.lag.Store(-1)
		if ctx.Err() == context.DeadlineExceeded {
			s.cleanupTimeouts.Add(1)
		}
		s.cleanupErrors.Add(1)
		return
	}
	s.lag.Store(lag)
}

type counters struct {
	full, shutdownDrop, cleanupTimeouts, contended                                                            atomic.Uint64
	expired, orphans, passes, cleanupErrors, writeErrors, readErrors, timeouts, refused, duplicates, accepted atomic.Uint64
	lag, lastClean                                                                                            atomic.Int64
}
