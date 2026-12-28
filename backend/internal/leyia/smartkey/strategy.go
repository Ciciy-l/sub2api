// Package smartkey ranks already-authorized groups. It never forwards or bills requests.
package smartkey

import (
	"container/list"
	"errors"
	"math"
	"slices"
	"sort"
	"sync"
	"time"
)

var ErrUnsafeDisable = errors.New("current base group is unavailable for ordinary billing")
var ErrInvalid = errors.New("invalid smart key policy")
var ErrConflict = errors.New("revision conflict")
var ErrUnavailable = errors.New("smart routing unavailable")
var ErrNoRoute = errors.New("no eligible group within policy")

type Weights struct {
	Cost   int `json:"cost"`
	Health int `json:"health"`
	Speed  int `json:"speed"`
}

const defaultStickyMinutes = 15

type Policy struct {
	Enabled       bool    `json:"enabled"`
	Revision      int64   `json:"revision"`
	Primary       int64   `json:"primary"`
	Groups        []int64 `json:"groups,omitempty"`
	Strategy      string  `json:"strategy"`
	MaxRate       float64 `json:"max_rate"`
	AllowHigher   bool    `json:"allow_higher"`
	Sticky        bool    `json:"sticky"`
	StickyMinutes *int    `json:"sticky_minutes,omitempty"`
	Weights       Weights `json:"weights"`
}

// Existing policies have no duration field. Explicit zero is invalid: the
// sticky switch controls whether affinity is used.
func (p Policy) stickyMinutes() int {
	if p.StickyMinutes == nil {
		return defaultStickyMinutes
	}
	return *p.StickyMinutes
}

func (p Policy) Validate() error {
	switch p.stickyMinutes() {
	case 5, 10, 15:
	default:
		return ErrInvalid
	}
	if p.Revision < 0 {
		return ErrInvalid
	}
	if !p.Enabled {
		return nil
	}
	if len(p.Groups) < 2 || len(p.Groups) > 8 || p.Primary <= 0 || p.MaxRate < 0 || p.MaxRate > 100000 || math.IsNaN(p.MaxRate) {
		return ErrInvalid
	}
	seen := map[int64]bool{}
	for _, id := range p.Groups {
		if id <= 0 || seen[id] {
			return ErrInvalid
		}
		seen[id] = true
	}
	if !seen[p.Primary] {
		return ErrInvalid
	}
	switch p.Strategy {
	case "cost", "health", "speed", "balanced":
	case "custom":
		w := p.Weights
		if min(w.Cost, w.Health, w.Speed) < 0 || max(w.Cost, w.Health, w.Speed) > 100 || w.Cost+w.Health+w.Speed != 100 {
			return ErrInvalid
		}
	default:
		return ErrInvalid
	}
	return nil
}

type Metric struct {
	Good, Bad    int
	FirstMS, TPS float64
}

func (m Metric) health() float64 { return float64(m.Good+9) / float64(m.Good+m.Bad+10) }

func (m Metric) speed() float64 {
	latency, rate := 0.5, 0.5
	if m.FirstMS > 0 {
		latency = 1000 / (1000 + m.FirstMS)
	}
	if m.TPS > 0 {
		rate = m.TPS / (m.TPS + 40)
	}
	return .5 + min(1, float64(m.Good)/5)*(.7*latency+.3*rate-.5)
}

type Candidate struct {
	ID          int64
	Rate, Price float64
	Metric      Metric
	score       float64
}

func Rank(p Policy, all []Candidate, pinned int64) []Candidate {
	if !p.Enabled || p.Validate() != nil {
		return nil
	}
	candidates := make([]Candidate, 0, len(all))
	cheapest := math.Inf(1)
	for _, c := range all {
		if !slices.Contains(p.Groups, c.ID) || c.Rate < 0 || c.Price < 0 || math.IsNaN(c.Price) || math.IsInf(c.Price, 0) || math.IsNaN(c.Rate) || math.IsInf(c.Rate, 0) || p.MaxRate > 0 && c.Rate > p.MaxRate {
			continue
		}
		cheapest = min(cheapest, c.Price)
		candidates = append(candidates, c)
	}
	w := p.Weights
	switch p.Strategy {
	case "cost":
		w = Weights{Cost: 100}
	case "health":
		w = Weights{Health: 100}
	case "speed":
		w = Weights{Speed: 100}
	case "balanced":
		w = Weights{35, 40, 25}
	}
	ranked := candidates[:0]
	for _, c := range candidates {
		if !p.AllowHigher && c.Price > cheapest {
			continue
		}
		priceScore := 1.0
		if c.Price > 0 {
			priceScore = cheapest / c.Price
		}
		c.score = float64(w.Cost)*priceScore + float64(w.Health)*c.Metric.health() + float64(w.Speed)*c.Metric.speed()
		ranked = append(ranked, c)
	}
	sort.SliceStable(ranked, func(i, j int) bool {
		a, b := ranked[i], ranked[j]
		if a.score != b.score {
			return a.score > b.score
		}
		if a.Price != b.Price {
			return a.Price < b.Price
		}
		return a.ID == p.Primary && b.ID != p.Primary
	})
	// Preserve an eligible session within five points. Never override a price guard.
	if p.Sticky && pinned != 0 && len(ranked) > 0 {
		for i, c := range ranked {
			if c.ID == pinned && ranked[0].score-c.score <= 5 && (p.Strategy != "cost" || c.Price == ranked[0].Price) {
				copy(ranked[1:i+1], ranked[:i])
				ranked[0] = c
				break
			}
		}
	}
	return ranked
}

type bucket struct {
	group int64
	model string
}
type breaker struct {
	failures    int
	until, last time.Time
}

const maxPins = 20000

type pin struct {
	entry        *list.Element
	id, revision int64
	until        time.Time
}
type state struct {
	pinOrder list.List
	mu       sync.Mutex
	breakers map[bucket]breaker
	pins     map[string]pin
}

func (s *state) pinned(key string, revision int64, now time.Time) int64 {
	s.mu.Lock()
	defer s.mu.Unlock()
	p := s.pins[key]
	if p.revision == revision && now.Before(p.until) {
		return p.id
	}
	return 0
}

func (s *state) admit(b bucket, now time.Time) bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	v := s.breakers[b]
	if now.Before(v.until) {
		return false
	}
	if v.failures >= 3 {
		v.until = now.Add(30 * time.Second)
		s.breakers[b] = v
	}
	return true
}

func (s *state) observe(ev Event, now time.Time) {
	b := bucket{ev.Group, ev.Model}
	status := ev.Status
	s.mu.Lock()
	defer s.mu.Unlock()
	if status >= 200 && status < 300 {
		delete(s.breakers, b)
		if ev.Session == "" || ev.stickyTTL <= 0 {
			return
		}
		// A delayed response from an older policy must not overwrite a newer pin.
		previous, exists := s.pins[ev.Session]
		if exists && previous.revision > ev.policyRevision {
			return
		}
		// One queue entry per session. Under pressure, replace the least
		// recently successful session instead of scanning the entire map.
		entry := previous.entry
		if exists {
			s.pinOrder.MoveToBack(entry)
		} else {
			if len(s.pins) >= maxPins {
				first := s.pinOrder.Front()
				oldest, ok := first.Value.(string)
				if !ok {
					return
				}
				delete(s.pins, oldest)
				s.pinOrder.Remove(first)
			}
			entry = s.pinOrder.PushBack(ev.Session)
		}
		s.pins[ev.Session] = pin{entry: entry, id: ev.Group, revision: ev.policyRevision, until: now.Add(ev.stickyTTL)}
		return
	}
	if status < 500 || status == 501 {
		return
	}
	v := s.breakers[b]
	if now.Sub(v.last) > 2*time.Minute {
		v = breaker{}
	}
	v.failures++
	v.last = now
	if v.failures >= 3 {
		v.until = now.Add(time.Minute)
	}
	if len(s.breakers) >= 10000 {
		for k, x := range s.breakers {
			if now.Sub(x.last) > 2*time.Minute {
				delete(s.breakers, k)
			}
		}
	}
	if len(s.breakers) < 10000 || v.failures > 1 {
		s.breakers[b] = v
	}
}
