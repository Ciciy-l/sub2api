package smartkey

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"log"
	"maps"
	"sync"
	"sync/atomic"
	"time"

	"github.com/lib/pq"
)

type Control struct {
	Enabled  bool  `json:"enabled"`
	Revision int64 `json:"revision"`
}
type owner struct{ user, key int64 }
type snapshot struct {
	Control
	updated time.Time
	keys    map[owner]Policy
}
type Engine struct {
	db      *sql.DB
	mu      sync.Mutex
	current atomic.Pointer[snapshot]
	stats   atomic.Pointer[metrics]
	events  chan Event
	state
}

var live atomic.Pointer[Engine]

func Current() *Engine { return live.Load() }

func Start(ctx context.Context, dsn string) func() {
	db, err := sql.Open("postgres", dsn+" connect_timeout=2")
	if err != nil {
		return Guard(nil)
	}
	db.SetMaxOpenConns(3)
	db.SetMaxIdleConns(2)
	e := &Engine{db: db, events: make(chan Event, 2048), state: state{breakers: make(map[bucket]breaker), pins: make(map[string]pin)}}
	if err = e.refresh(ctx); err != nil {
		log.Printf("leyia smart: initial load failed (%T)", err)
	}
	live.Store(e)
	lifetime, cancel := context.WithCancel(ctx)
	var wg sync.WaitGroup
	wg.Go(func() { e.run(lifetime) })
	wg.Go(func() { e.record(lifetime) })
	return func() { live.CompareAndSwap(e, nil); cancel(); wg.Wait(); _ = db.Close() }
}

func (e *Engine) run(ctx context.Context) {
	ticker := time.NewTicker(2 * time.Second)
	defer ticker.Stop()
	stats := time.NewTicker(15 * time.Second)
	defer stats.Stop()
	cleanup := time.NewTicker(time.Hour)
	defer cleanup.Stop()
	e.aggregate(ctx)
	for {
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
			_ = e.refresh(ctx)
		case <-stats.C:
			e.aggregate(ctx)
		case <-cleanup.C:
			c, stop := context.WithTimeout(ctx, 2*time.Second)
			_, _ = e.db.ExecContext(c, `DELETE FROM leyia.routing_logs WHERE id IN (SELECT id FROM leyia.routing_logs WHERE created_at<now()-interval '30 days' ORDER BY created_at LIMIT 50000);
 DELETE FROM leyia.smart_keys k WHERE NOT EXISTS (SELECT 1 FROM public.api_keys a WHERE a.id=k.key_id AND a.user_id=k.user_id AND a.deleted_at IS NULL)`)
			stop()
		}
	}
}

func (e *Engine) refresh(parent context.Context) error {
	e.mu.Lock()
	defer e.mu.Unlock()
	if err := e.loadPolicies(parent); err != nil {
		// A failed policy join must not take ordinary credentials down. Never
		// infer non-membership from a previous (possibly stale) snapshot.
		ctx, cancel := context.WithTimeout(context.Background(), time.Second)
		defer cancel()
		snap, guardErr := guardSnapshot(ctx, e.db)
		if guardErr != nil {
			snap = nil
		}
		e.current.Store(snap)
		return err
	}
	return nil
}

func (e *Engine) loadPolicies(parent context.Context) error {
	ctx, cancel := context.WithTimeout(parent, time.Second)
	defer cancel()
	s := &snapshot{keys: map[owner]Policy{}}
	err := e.db.QueryRowContext(ctx, `SELECT revision,(value->>'enabled')::boolean FROM leyia.settings WHERE name='smart_keys'`).Scan(&s.Revision, &s.Enabled)
	if err != nil && !errors.Is(err, sql.ErrNoRows) {
		return err
	}
	rows, err := e.db.QueryContext(ctx, `SELECT k.user_id,k.key_id,k.revision,k.policy,coalesce(array_agg(g.group_id ORDER BY g.group_id) FILTER (WHERE g.group_id IS NOT NULL),ARRAY[]::bigint[]) FROM leyia.smart_keys k LEFT JOIN leyia.smart_key_groups g USING(key_id) WHERE k.enabled GROUP BY k.key_id`)
	if err != nil {
		return err
	}
	defer func() { _ = rows.Close() }()
	for rows.Next() {
		var id owner
		var p Policy
		var data []byte
		var rev int64
		var groups pq.Int64Array
		if err = rows.Scan(&id.user, &id.key, &rev, &data, &groups); err != nil {
			return err
		}
		if err = json.Unmarshal(data, &p); err != nil {
			return err
		}
		p.Groups = groups
		p.Enabled = true
		p.Revision = rev
		// Retain the identity of invalid configurations so they cannot fall back to ordinary routing.
		if p.Validate() != nil {
			p.Groups = nil
		}
		s.keys[id] = p
	}
	if err = rows.Err(); err != nil {
		return err
	}
	s.updated = time.Now()
	e.current.Store(s)
	return nil
}

func (e *Engine) Control() (Control, error) {
	if e != nil && e.db != nil {
		if s := e.current.Load(); s != nil && time.Since(s.updated) < 15*time.Second {
			return s.Control, nil
		}
	}
	return Control{}, ErrUnavailable
}

// Lookup takes one snapshot for both membership and availability.
func (e *Engine) Lookup(user, key int64) (Policy, bool, bool) {
	if e == nil {
		return Policy{}, false, true
	}
	s := e.current.Load()
	if s == nil {
		return Policy{}, false, false
	}
	p, ok := s.keys[owner{user, key}]
	return p, ok, true
}

func (e *Engine) Active(user, key int64) (Policy, bool) {
	p, ok, _ := e.Lookup(user, key)
	return p, ok
}

func (e *Engine) SaveControl(ctx context.Context, in Control) (Control, error) {
	if e == nil || e.db == nil {
		return Control{}, ErrUnavailable
	}
	if in.Revision < 0 {
		return Control{}, ErrInvalid
	}
	var n int64
	err := e.db.QueryRowContext(ctx, `INSERT INTO leyia.settings(name,revision,value) SELECT 'smart_keys',1,jsonb_build_object('enabled',$1::boolean) WHERE $2::bigint=0 OR EXISTS(SELECT 1 FROM leyia.settings WHERE name='smart_keys' AND revision=$2) ON CONFLICT(name) DO UPDATE SET revision=leyia.settings.revision+1,value=excluded.value,updated_at=now() WHERE leyia.settings.revision=$2 RETURNING revision`, in.Enabled, in.Revision).Scan(&n)
	if errors.Is(err, sql.ErrNoRows) {
		return Control{}, ErrConflict
	}
	if err != nil {
		return Control{}, err
	}
	return Control{in.Enabled, n}, e.refresh(ctx)
}

func defaultPolicy(revision int64) Policy {
	minutes := defaultStickyMinutes
	return Policy{Revision: revision, Strategy: "cost", Sticky: true, StickyMinutes: &minutes, Weights: Weights{35, 40, 25}}
}

func (e *Engine) Read(ctx context.Context, user, key int64) (Policy, error) {
	if e == nil || e.db == nil {
		return Policy{}, ErrUnavailable
	}
	var rev int64
	var data []byte
	var enabled bool
	var g pq.Int64Array
	err := e.db.QueryRowContext(ctx, `SELECT revision,enabled,policy,ARRAY(SELECT group_id FROM leyia.smart_key_groups WHERE key_id=$1 ORDER BY group_id) FROM leyia.smart_keys WHERE key_id=$1 AND user_id=$2`, key, user).Scan(&rev, &enabled, &data, &g)
	if errors.Is(err, sql.ErrNoRows) {
		return defaultPolicy(0), nil
	}
	if err != nil {
		return Policy{}, err
	}
	var p Policy
	if err = json.Unmarshal(data, &p); err != nil {
		return p, err
	}
	minutes := p.stickyMinutes()
	p.StickyMinutes = &minutes
	p.Groups = g
	p.Enabled = enabled
	p.Revision = rev
	return p, p.Validate()
}

func (e *Engine) Save(ctx context.Context, user, key int64, p Policy) error {
	if err := p.Validate(); err != nil {
		return err
	}
	ctrl, err := e.Control()
	if err != nil || p.Enabled && !ctrl.Enabled {
		return ErrUnavailable
	}
	tx, err := e.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback() }()
	var primary int64
	err = tx.QueryRowContext(ctx, `SELECT coalesce(group_id,0) FROM public.api_keys WHERE id=$1 AND user_id=$2 AND deleted_at IS NULL FOR SHARE`, key, user).Scan(&primary)
	if err != nil || p.Enabled && primary != p.Primary {
		return ErrConflict
	}
	if !p.Enabled {
		p = defaultPolicy(p.Revision)
	}
	groups := p.Groups
	p.Groups = nil
	raw, err := json.Marshal(p)
	if err != nil {
		return err
	}
	var revision int64
	err = tx.QueryRowContext(ctx, `INSERT INTO leyia.smart_keys(key_id,user_id,enabled,revision,policy) SELECT $1,$2,$3,1,$4::jsonb WHERE $5::bigint=0 OR EXISTS (SELECT 1 FROM leyia.smart_keys WHERE key_id=$1 AND revision=$5) ON CONFLICT(key_id) DO UPDATE SET revision=leyia.smart_keys.revision+1,enabled=excluded.enabled,policy=excluded.policy WHERE leyia.smart_keys.revision=$5 AND leyia.smart_keys.user_id=$2 RETURNING revision`, key, user, p.Enabled, string(raw), p.Revision).Scan(&revision)
	if errors.Is(err, sql.ErrNoRows) {
		return ErrConflict
	}
	if err != nil {
		return err
	}
	if _, err = tx.ExecContext(ctx, `DELETE FROM leyia.smart_key_groups WHERE key_id=$1`, key); err != nil {
		return err
	}
	if len(groups) > 0 {
		if _, err = tx.ExecContext(ctx, `INSERT INTO leyia.smart_key_groups(key_id,group_id) SELECT $1,unnest($2::bigint[])`, key, pq.Array(groups)); err != nil {
			return err
		}
	}
	if err = tx.Commit(); err != nil {
		return err
	}
	return e.refresh(ctx)
}

// Serialize with snapshot refresh to keep a committed credential visible even
// when the HTTP client disconnects immediately after COMMIT.
func (e *Engine) Create(ctx context.Context, user int64, p Policy, write func() (int64, error)) error {
	e.mu.Lock()
	defer e.mu.Unlock()
	if ctx.Err() != nil {
		return ctx.Err()
	}
	old := e.current.Load()
	if old == nil || !old.Enabled {
		return ErrUnavailable
	}
	id, err := write()
	if err != nil {
		return err
	}
	next := *old
	next.keys = maps.Clone(old.keys)
	p.Revision = 1
	next.keys[owner{user, id}] = p
	e.current.Store(&next)
	return nil
}

// Guard runs only when migrations failed or the host was started for cleanup.
// Keep known smart credentials blocked even when routing cannot be started.
// Unknown membership is unsafe. A confirmed old installation has no smart keys.
func Guard(db *sql.DB) func() {
	e := &Engine{}
	if db != nil {
		ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
		defer cancel()
		if snap, err := guardSnapshot(ctx, db); err == nil {
			e.current.Store(snap)
		} else {
			log.Printf("leyia smart: cannot verify membership (%T), refusing inference", err)
		}
	}
	if !live.CompareAndSwap(nil, e) {
		return func() {}
	}
	return func() { live.CompareAndSwap(e, nil) }
}
func guardSnapshot(ctx context.Context, db *sql.DB) (*snapshot, error) {
	var exists bool
	if err := db.QueryRowContext(ctx, `SELECT to_regclass('leyia.smart_keys') IS NOT NULL`).Scan(&exists); err != nil {
		return nil, err
	}
	snap := &snapshot{keys: map[owner]Policy{}}
	if !exists {
		// Missing after migration 005 is not proof of an empty enrollment list.
		var ledger bool
		if err := db.QueryRowContext(ctx, "SELECT to_regclass('leyia.migrations') IS NOT NULL").Scan(&ledger); err != nil {
			return nil, err
		}
		if ledger {
			var installed bool
			if err := db.QueryRowContext(ctx, "SELECT EXISTS(SELECT 1 FROM leyia.migrations WHERE version=5)").Scan(&installed); err != nil {
				return nil, err
			}
			if installed {
				return nil, ErrUnavailable
			}
		}
		return snap, nil
	}
	rows, err := db.QueryContext(ctx, `SELECT user_id,key_id FROM leyia.smart_keys WHERE enabled`)
	if err != nil {
		return nil, err
	}
	defer func() { _ = rows.Close() }()
	for rows.Next() {
		var id owner
		if err = rows.Scan(&id.user, &id.key); err != nil {
			return nil, err
		}
		snap.keys[id] = Policy{Enabled: true}
	}
	return snap, rows.Err()
}
