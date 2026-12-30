// Package officialstatus keeps public notices separate from traffic measurements.
package officialstatus

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"sync"
	"sync/atomic"
	"time"
)

type Config struct {
	Enabled  bool `json:"enabled"`
	OpenAI   bool `json:"openai"`
	Claude   bool `json:"claude"`
	Google   bool `json:"google"`
	Grok     bool `json:"grok"`
	DeepSeek bool `json:"deepseek"`
	Interval int  `json:"interval"`
}
type Settings struct {
	Config
	legacy   bool
	Revision int64 `json:"revision"`
}

var ErrConflict = errors.New("revision conflict")
var ErrUnavailable = errors.New("official status unavailable")

func Decode(raw []byte, withRevision bool) (Settings, error) {
	var fields map[string]any
	var v Settings
	if json.Unmarshal(raw, &fields) != nil || json.Unmarshal(raw, &v) != nil {
		return v, ErrUnavailable
	}
	keys := []string{"enabled", "openai", "claude", "google", "deepseek", "interval"}
	if _, ok := fields["grok"]; ok {
		keys = append(keys, "grok")
	} else {
		v.Grok = true
		v.legacy = true
	}
	if withRevision {
		keys = append(keys, "revision")
	}
	for _, k := range keys {
		if fields[k] == nil {
			return v, ErrUnavailable
		}
	}
	if len(fields) != len(keys) || v.Revision < 0 || (v.Interval != 60 && v.Interval != 120 && v.Interval != 300) {
		return v, ErrUnavailable
	}
	return v, nil
}

type Entry struct {
	Services []ServiceState `json:"services,omitempty"`
	Events   []Event        `json:"events,omitempty"`
	Provider string         `json:"provider"`
	State    string         `json:"state"`
	Title    string         `json:"title,omitempty"`
	Updated  string         `json:"updated,omitempty"`
	Checked  int64          `json:"checked,omitempty"`
	Expires  int64          `json:"expires,omitempty"`
}
type slot struct {
	entry  Entry
	next   time.Time
	cancel context.CancelFunc
}
type Service struct {
	ctx      context.Context
	db       *sql.DB
	configMu sync.Mutex
	mu       sync.Mutex
	settings Settings
	ready    bool
	slots    map[string]*slot
	fetch    func(context.Context, string, int64) (Entry, error)
}

var current atomic.Pointer[Service]

func Start(parent context.Context, db *sql.DB) func() {
	ctx, cancel := context.WithCancel(parent)
	s := &Service{ctx: ctx, db: db, fetch: fetch}
	current.Store(s)
	go func() {
		tick := time.NewTicker(2 * time.Second)
		defer tick.Stop()
		for {
			op, stop := context.WithTimeout(ctx, time.Second)
			_, _ = s.read(op)
			stop()
			select {
			case <-ctx.Done():
				return
			case <-tick.C:
			}
		}
	}()
	return func() { current.CompareAndSwap(s, nil); cancel() }
}
func Read(ctx context.Context) (Settings, error) {
	s := current.Load()
	if s == nil {
		return Settings{}, ErrUnavailable
	}
	return s.read(ctx)
}
func (s *Service) read(ctx context.Context) (Settings, error) {
	s.configMu.Lock()
	defer s.configMu.Unlock()
	var raw []byte
	var revision int64
	err := s.db.QueryRowContext(ctx, "SELECT revision,value FROM leyia.settings WHERE name='official_status'").Scan(&revision, &raw)
	var v Settings
	if errors.Is(err, sql.ErrNoRows) {
		v.Config = Config{Enabled: true, OpenAI: true, Claude: true, Google: true, DeepSeek: true, Grok: true, Interval: 120}
		err = nil
	} else if err == nil {
		v, err = Decode(raw, false)
		v.Revision = revision
	}
	s.apply(v, err == nil)
	return v, err
}
func Save(ctx context.Context, v Settings) (Settings, error) {
	s := current.Load()
	if s == nil {
		return Settings{}, ErrUnavailable
	}
	s.configMu.Lock()
	defer s.configMu.Unlock()
	// An older admin form cannot change a newly introduced switch.
	if v.legacy && v.Revision > 0 {
		var raw []byte
		err := s.db.QueryRowContext(ctx, "SELECT value FROM leyia.settings WHERE name='official_status' AND revision=$1", v.Revision).Scan(&raw)
		if errors.Is(err, sql.ErrNoRows) {
			return Settings{}, ErrConflict
		}
		if err != nil {
			return Settings{}, err
		}
		old, err := Decode(raw, false)
		if err != nil {
			return Settings{}, err
		}
		v.Grok = old.Grok
	}
	v.legacy = false
	raw, err := json.Marshal(v.Config)
	if err != nil {
		return Settings{}, err
	}
	if _, err = Decode(raw, false); err != nil || v.Revision < 0 {
		return Settings{}, ErrUnavailable
	}
	var row *sql.Row
	if v.Revision == 0 {
		row = s.db.QueryRowContext(ctx, "INSERT INTO leyia.settings(name,revision,value) VALUES('official_status',1,$1) ON CONFLICT DO NOTHING RETURNING revision", string(raw))
	} else {
		row = s.db.QueryRowContext(ctx, "UPDATE leyia.settings SET value=$1,revision=revision+1,updated_at=now() WHERE name='official_status' AND revision=$2 RETURNING revision", string(raw), v.Revision)
	}
	if err = row.Scan(&v.Revision); errors.Is(err, sql.ErrNoRows) {
		return Settings{}, ErrConflict
	} else if err != nil {
		return Settings{}, err
	}
	s.apply(v, true)
	return v, nil
}
func (s *Service) apply(v Settings, ready bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.ready == ready && s.settings == v {
		return
	}
	next := map[string]*slot{}
	if ready && v.Enabled {
		for k, on := range map[string]bool{"openai": v.OpenAI, "claude": v.Claude, "google": v.Google, "grok": v.Grok, "deepseek": v.DeepSeek} {
			if !on {
				continue
			}
			if old := s.slots[k]; old != nil && v.Interval == s.settings.Interval {
				next[k] = old
			} else {
				next[k] = &slot{entry: Entry{Provider: k, State: "loading"}}
			}
		}
	}
	for k, x := range s.slots {
		if next[k] != x && x.cancel != nil {
			x.cancel()
		}
	}
	s.slots = next
	s.settings = v
	s.ready = ready
}
func Snapshot() ([]Entry, error) {
	s := current.Load()
	if s == nil {
		return nil, ErrUnavailable
	}
	return s.snapshot(time.Now())
}

// Demand driven. No traffic is generated when the V2 page is not in use.
func (s *Service) snapshot(now time.Time) ([]Entry, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if !s.ready || s.ctx.Err() != nil {
		return nil, ErrUnavailable
	}
	result := []Entry{}
	for _, k := range []string{"openai", "claude", "google", "deepseek", "grok"} {
		x := s.slots[k]
		if x == nil {
			continue
		}
		if x.cancel == nil && !now.Before(x.next) {
			ctx, cancel := context.WithTimeout(s.ctx, 15*time.Second)
			x.cancel = cancel
			go s.refresh(ctx, k, x)
		}
		e := x.entry
		if e.Expires > 0 && e.Expires <= now.Unix() {
			e = Entry{Provider: k, State: "stale", Checked: e.Checked}
		}
		result = append(result, e)
	}
	return result, nil
}
func (s *Service) refresh(ctx context.Context, k string, x *slot) {
	e, err := s.fetch(ctx, k, x.entry.Checked)
	s.mu.Lock()
	defer s.mu.Unlock()
	x.cancel()
	x.cancel = nil
	if s.slots[k] != x || s.ctx.Err() != nil {
		return
	}
	now := time.Now()
	ttl := time.Duration(s.settings.Interval) * time.Second
	x.next = now.Add(ttl)
	if err != nil {
		x.next = now.Add(15 * time.Second)
		e = Entry{State: "failed", Checked: x.entry.Checked}
		if e.Checked != 0 {
			e.State = "stale"
		}
	} else {
		e.Checked = now.Unix()
		e.Expires = x.next.Unix()
	}
	e.Provider = k
	x.entry = e
}
