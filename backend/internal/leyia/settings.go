package leyia

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"log"
	"os"
	"strconv"
	"sync"
	"sync/atomic"
	"time"

	"github.com/Wei-Shaw/sub2api/internal/leyia/hooks"
)

// A single revision owns exactly one module. Never fall back to public.settings.
type Config struct {
	Body     bool `json:"body"`
	Attempts bool `json:"attempts"`
	Upstream bool `json:"upstream"`
	Days     int  `json:"days"`
}
type Settings struct {
	Config
	Revision    int64 `json:"revision"`
	CleanupOnly bool  `json:"cleanup_only"`
}

func (v Settings) options() hooks.Options {
	if v.CleanupOnly {
		return hooks.Options{}
	}
	return hooks.Options{Body: v.Body, Attempts: v.Attempts, UpstreamBytes: v.Upstream}
}
func environment() Settings {
	days := 30
	if raw := os.Getenv("LEYIA_METRICS_DAYS"); raw != "" {
		days, _ = strconv.Atoi(raw)
	}
	return Settings{Config: Config{Body: collect("LEYIA_REQUEST_METRICS"), Attempts: collect("LEYIA_UPSTREAM_ATTEMPTS"), Upstream: collect("LEYIA_UPSTREAM_BYTES"), Days: days}, CleanupOnly: os.Getenv("LEYIA_CLEANUP_ONLY") == "1"}
}

var ErrConflict = errors.New("settings changed")
var ErrReadOnly = errors.New("cleanup only")
var ErrInvalid = errors.New("invalid retention")
var errUnavailable = errors.New("settings unavailable")
var live atomic.Pointer[controller]

type controller struct {
	mu       sync.Mutex
	store    *store
	fallback Settings
	stop     func()
	closed   bool
}

func (s *store) retention() int {
	if v := s.policy.Load(); v != nil {
		return v.Days
	}
	return s.days
}

// Called under the controller mutex. Swap only after the database commit.
func (m *controller) apply(v Settings) {
	s := m.store
	if last := s.policy.Load(); last != nil && *last == v {
		return
	}
	if m.stop != nil {
		m.stop()
		m.stop = nil
	}
	s.policy.Store(&v)
	if opt := v.options(); opt.Enabled() {
		m.stop, _ = hooks.RegisterWith(s, opt)
	}
	select {
	case s.changed <- struct{}{}:
	default:
	}
}
func (m *controller) refresh(ctx context.Context) (Settings, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.closed {
		return Settings{}, errUnavailable
	}
	v := m.fallback
	var raw []byte
	err := m.store.db.QueryRowContext(ctx, "SELECT revision,value FROM leyia.settings WHERE name='usage'").Scan(&v.Revision, &raw)
	if err == nil {
		// Do not merge partial or damaged payloads with permissive defaults.
		var fields map[string]any
		if json.Unmarshal(raw, &fields) != nil || len(fields) != 4 || json.Unmarshal(raw, &v.Config) != nil {
			return Settings{}, errUnavailable
		}
		for _, key := range []string{"body", "attempts", "upstream", "days"} {
			if fields[key] == nil {
				return Settings{}, errUnavailable
			}
		}
	} else if !errors.Is(err, sql.ErrNoRows) {
		return Settings{}, err
	}
	if v.Days < 1 || v.Days > 3650 {
		return Settings{}, ErrInvalid
	}
	m.apply(v)
	return v, nil
}
func ReadSettings(ctx context.Context) (Settings, error) {
	m := live.Load()
	if m == nil {
		return Settings{}, errUnavailable
	}
	return m.refresh(ctx)
}
func SaveSettings(ctx context.Context, revision int64, next Config) (Settings, error) {
	m := live.Load()
	if m == nil {
		return Settings{}, errUnavailable
	}
	if next.Days < 1 || next.Days > 3650 || revision < 0 {
		return Settings{}, ErrInvalid
	}
	if m.fallback.CleanupOnly {
		return Settings{}, ErrReadOnly
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.closed {
		return Settings{}, errUnavailable
	}
	tx, err := m.store.db.BeginTx(ctx, nil)
	if err != nil {
		return Settings{}, err
	}
	defer func() { _ = tx.Rollback() }() // Also runs after commit or explicit rollback.
	// Serialize with cleanup, including the first insertion (no row to lock yet).
	if _, err = tx.ExecContext(ctx, "SELECT pg_advisory_xact_lock(721930225)"); err != nil {
		return Settings{}, err
	}
	raw, err := json.Marshal(next)
	if err != nil {
		return Settings{}, err
	}
	v := Settings{Config: next}
	if revision == 0 {
		err = tx.QueryRowContext(ctx, "INSERT INTO leyia.settings(name,revision,value) VALUES('usage',1,$1) ON CONFLICT DO NOTHING RETURNING revision", string(raw)).Scan(&v.Revision)
	} else {
		err = tx.QueryRowContext(ctx, "UPDATE leyia.settings SET revision=revision+1,value=$1,updated_at=now() WHERE name='usage' AND revision=$2 RETURNING revision", string(raw), revision).Scan(&v.Revision)
	}
	if errors.Is(err, sql.ErrNoRows) {
		return Settings{}, ErrConflict
	}
	if err != nil {
		return Settings{}, err
	}
	if err = tx.Commit(); err != nil {
		return Settings{}, err
	}
	m.apply(v)
	return v, nil
}
func (m *controller) poll(ctx context.Context) {
	ticker := time.NewTicker(2 * time.Second)
	defer ticker.Stop()
	failed := false
	for {
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
			op, cancel := context.WithTimeout(ctx, time.Second)
			_, err := m.refresh(op)
			cancel()
			if err != nil && !failed && ctx.Err() == nil {
				log.Print("leyia: settings refresh unavailable; retaining last confirmed configuration")
			}
			failed = err != nil
		}
	}
}
