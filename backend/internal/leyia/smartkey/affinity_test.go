package smartkey

import (
	"encoding/json"
	"fmt"
	"testing"
	"testing/synctest"
	"time"
)

func TestSmartDurationValidation(t *testing.T) {
	p := configured()
	if p.stickyMinutes() != 15 || p.Validate() != nil {
		t.Fatal("legacy duration")
	}
	for _, minutes := range []int{-5, 0, 1, 6, 9, 11, 30, 1000000000} {
		p.StickyMinutes = &minutes
		if p.Validate() != ErrInvalid {
			t.Fatalf("accepted %d minutes", minutes)
		}
	}
	for _, minutes := range []int{5, 10, 15} {
		p.StickyMinutes = &minutes
		raw, err := json.Marshal(p)
		if err != nil {
			t.Fatal(err)
		}
		var restored Policy
		if err = json.Unmarshal(raw, &restored); err != nil || restored.Validate() != nil || restored.StickyMinutes == nil || *restored.StickyMinutes != minutes {
			t.Fatalf("duration %d not preserved", minutes)
		}
	}
}

// The clock is scoped to the test. Exercise Select and Finish as the gateway
// uses them, including the instant the selected duration expires.
func TestSmartAffinityClock(t *testing.T) {
	for _, minutes := range []int{0, 5, 10, 15} {
		t.Run(fmt.Sprintf("minutes_%d", minutes), func(t *testing.T) {
			synctest.Test(t, func(t *testing.T) {
				p := configured()
				p.Strategy = "health"
				if minutes != 0 {
					p.StickyMinutes = &minutes
				}
				ttl := time.Duration(minutes) * time.Minute
				if minutes == 0 {
					ttl = 15 * time.Minute
				}
				e := &Engine{state: state{pins: map[string]pin{}, breakers: map[bucket]breaker{}}}
				// Equal candidates: the base wins absent affinity. Force the first successful selection off base.
				route := func(sess string, baseReady bool) Event {
					t.Helper()
					ev, err := e.Select(p, Event{Model: "m", Session: sess}, []Candidate{{ID: 1}, {ID: 2}}, func(id int64) bool { return baseReady || id != 2 })
					if err != nil {
						t.Fatal(err)
					}
					return ev
				}
				e.Finish(route("a", false), 200)
				if route("b", true).Group != 2 || route("", true).Group != 2 {
					t.Fatal("affinity applied to another session")
				}
				time.Sleep(ttl - time.Nanosecond)
				last := route("a", true)
				if last.Group != 1 || last.Reason != "sticky" {
					t.Fatal("expired early")
				}
				e.Finish(last, 204)
				time.Sleep(ttl / 2)
				e.Finish(route("a", true), 503)
				time.Sleep(ttl/2 - time.Nanosecond)
				if route("a", true).Group != 1 {
					t.Fatal("success did not renew")
				}
				time.Sleep(time.Nanosecond)
				if route("a", true).Group != 2 {
					t.Fatal("failed request renewed session or expiry too late")
				}
			})
		})
	}
}

func TestSmartAffinityRevisionAndOff(t *testing.T) {
	e := &Engine{state: state{pins: map[string]pin{}, breakers: map[bucket]breaker{}}}
	p := configured()
	p.Strategy = "health"
	p.Revision = 1
	route := func(ready int64) Event {
		t.Helper()
		ev, err := e.Select(p, Event{Model: "m", Session: "key-model-session"}, []Candidate{{ID: 1}, {ID: 2}, {ID: 3}}, func(id int64) bool { return ready == 0 || id == ready })
		if err != nil {
			t.Fatal(err)
		}
		return ev
	}
	e.Finish(route(1), 200)
	delayed := route(0)
	if delayed.Group != 1 {
		t.Fatal("missing pin")
	}
	p.Revision++
	minutes := 5
	p.StickyMinutes = &minutes
	if route(0).Group != 2 {
		t.Fatal("new policy reused old pin")
	}
	e.Finish(route(3), 200)
	e.Finish(delayed, 200)
	if route(0).Group != 3 {
		t.Fatal("late response replaced current pin")
	}
	p.Sticky = false
	off := route(0)
	if off.Group != 2 || off.Session != "" {
		t.Fatal("disabled policy read session")
	}
	e.Finish(off, 200)
	if len(e.pins) != 1 || e.pins[delayed.Session].id != 3 {
		t.Fatal("disabled policy wrote pin")
	}
}

func TestSmartBaseGroupOnlyBreaksTies(t *testing.T) {
	p := configured()
	p.Strategy = "health"
	all := []Candidate{{ID: 1, Price: 1}, {ID: 2, Price: 1}}
	if Rank(p, all, 0)[0].ID != 2 {
		t.Fatal("base should win an exact tie")
	}
	if Rank(p, all, 1)[0].ID != 1 {
		t.Fatal("base overrode eligible session")
	}
	all[1].Price = 2
	if Rank(p, all, 0)[0].ID != 1 {
		t.Fatal("base overrode cheaper group on equal score")
	}
	all[1].Price = 0.5
	all[0].Metric.Good = 100
	if Rank(p, all, 0)[0].ID != 1 {
		t.Fatal("base overrode higher reliability score")
	}
	p.AllowHigher = false
	if Rank(p, all, 1)[0].ID != 2 {
		t.Fatal("affinity bypassed price protection")
	}
	p.Strategy = "cost"
	p.AllowHigher = true
	all[1].Price = 2
	if Rank(p, all, 2)[0].ID != 1 {
		t.Fatal("base or affinity bypassed lowest price")
	}
}
