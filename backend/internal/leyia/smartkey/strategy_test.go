package smartkey

import (
	"math"
	"sync"
	"testing"
	"time"
)

func configured() Policy {
	return Policy{Enabled: true, Groups: []int64{1, 2, 3}, Primary: 2, Strategy: "cost", AllowHigher: true, Sticky: true}
}

func pool() []Candidate {
	return []Candidate{
		{ID: 1, Rate: .3, Price: .003, Metric: Metric{Good: 70, Bad: 30, FirstMS: 2200, TPS: 10}},
		{ID: 2, Rate: .6, Price: .006, Metric: Metric{Good: 100, FirstMS: 1200, TPS: 50}},
		{ID: 3, Rate: .8, Price: .008, Metric: Metric{Good: 84, Bad: 16, FirstMS: 150, TPS: 200}},
	}
}

func TestSmartPolicies(t *testing.T) {
	p := configured()
	p.Weights = Weights{0, 0, 100}
	for mode, want := range map[string]int64{"cost": 1, "speed": 3, "health": 2, "custom": 3, "balanced": 1} {
		p.Strategy = mode
		if got := Rank(p, pool(), 0); len(got) != 3 || got[0].ID != want {
			t.Errorf("%s: %v", mode, got)
		}
	}
	p.Strategy = "speed"
	p.MaxRate = .65
	if Rank(p, pool(), 3)[0].ID != 2 {
		t.Fatal("pinned key bypassed cap")
	}
	p.AllowHigher = false
	if got := Rank(p, pool(), 2); len(got) != 1 || got[0].ID != 1 {
		t.Fatal("higher price bypass")
	}
	p.MaxRate = .2
	if len(Rank(p, pool(), 0)) != 0 {
		t.Fatal("over-cap fallback")
	}
	p.MaxRate = 1
	if len(Rank(p, []Candidate{{ID: 4}, {ID: 1, Price: math.NaN()}}, 0)) != 0 {
		t.Fatal("unknown group or invalid price")
	}
}

func TestSmartValidation(t *testing.T) {
	p := configured()
	for _, g := range [][]int64{nil, {2}, {1, 1, 2}, {1, 3}, {-1, 2}, {1, 2, 3, 4, 5, 6, 7, 8, 9}} {
		p.Groups = g
		if p.Validate() == nil {
			t.Errorf("invalid %v", g)
		}
	}
	p = configured()
	p.Strategy = "custom"
	for _, w := range []Weights{{1, 1, 1}, {101, -1, 0}, {100, 1, -1}} {
		p.Weights = w
		if p.Validate() == nil {
			t.Error(w)
		}
	}
}

func TestSmartBreakerRecoveryAndPin(t *testing.T) {
	s := state{pins: map[string]pin{}, breakers: map[bucket]breaker{}}
	now := time.Now()
	b := bucket{2, "m"}
	ev := Event{Group: b.group, Model: b.model, Session: "session", stickyTTL: 15 * time.Minute, Status: 403}
	for i := 0; i < 5; i++ {
		s.observe(ev, now)
	}
	if !s.admit(b, now) {
		t.Fatal("client fault opened breaker")
	}
	ev.Status = 502
	for i := 0; i < 3; i++ {
		s.observe(ev, now)
	}
	if s.admit(b, now) || !s.admit(bucket{2, "other"}, now) {
		t.Fatal("wrong breaker scope")
	}
	later := now.Add(61 * time.Second)
	if !s.admit(b, later) || s.admit(b, later) {
		t.Fatal("expected one recovery probe")
	}
	ev.Status = 200
	s.observe(ev, later)
	if !s.admit(b, later) || s.pinned("session", 0, later) != 2 || s.pinned("session", 0, later.Add(16*time.Minute)) != 0 {
		t.Fatal("recovery or expiry")
	}
}

func TestSmartFailoverAndEstimates(t *testing.T) {
	e := &Engine{state: state{pins: map[string]pin{}, breakers: map[bucket]breaker{}}}
	p := configured()
	ev := Event{Model: "m", Session: "key1"}
	calls := 0
	got, err := e.Select(p, ev, pool(), func(id int64) bool { calls++; return id != 1 })
	if err != nil || calls != 2 || got.Group != 2 || got.Reason != "failover" {
		t.Fatal(got, err)
	}
	got, err = e.Select(p, ev, pool(), func(int64) bool { return true })
	if err != nil || got.Saving == nil || *got.Saving != .5 {
		t.Fatal(got, err)
	}
	p.AllowHigher = false
	if _, err = e.Select(p, ev, pool(), func(id int64) bool { return id != 1 }); err != ErrNoRoute {
		t.Fatal("premium retry")
	}
}

func TestSmartModelWindowAndConcurrency(t *testing.T) {
	e := &Engine{state: state{pins: map[string]pin{}, breakers: map[bucket]breaker{}}}
	p := configured()
	p.Strategy = "health"
	e.stats.Store(&metrics{time.Now(), map[bucket]Metric{{1, "a"}: {Good: 500}, {3, "b"}: {Good: 300}}})
	var tasks sync.WaitGroup
	for i := 0; i < 50; i++ {
		tasks.Go(func() {
			for model, want := range map[string]int64{"a": 1, "b": 3} {
				ev, err := e.Select(p, Event{Model: model}, pool(), func(int64) bool { return true })
				if err != nil || ev.Group != want {
					t.Errorf("%s: %v", model, ev)
				}
				e.Finish(ev, 200)
			}
		})
	}
	tasks.Wait()
}

func TestSmartStickyTie(t *testing.T) {
	p := configured()
	p.Strategy = "health"
	all := pool()
	all[0].Metric = all[1].Metric
	if Rank(p, all, 2)[0].ID != 2 {
		t.Fatal("session lost")
	}
	p.Strategy = "cost"
	if Rank(p, all, 2)[0].ID != 1 {
		t.Fatal("cost mode must prefer cheapest")
	}
}
