package smartkey

import (
	"net/http"
	"testing"
	"testing/synctest"
	"time"
)

func TestSmartTerminal(t *testing.T) {
	for _, tt := range []struct {
		name     string
		terminal Terminal
		want     int
	}{
		{"success", Terminal{Wire: 200}, 200},
		{"wire error", Terminal{Wire: 429, Captured: 502}, 429},
		{"captured", Terminal{Wire: 200, Captured: 503}, 503},
		{"marker", Terminal{Wire: 200, HasMarker: true, Marked: 504}, 504},
		{"unknown failure", Terminal{Wire: 200, HasMarker: true}, 502},
		{"quota", Terminal{Wire: 200, HasMarker: true, Marked: 429, Captured: 502}, 429},
		{"request failure", Terminal{Wire: 200, HasMarker: true, Marked: 503, RequestScoped: true}, 400},
		{"client", Terminal{Wire: 200, HasMarker: true, Marked: 502, Captured: 400}, 400},
		{"disconnect", Terminal{Wire: 200, Canceled: true, Captured: 502}, 499},
	} {
		t.Run(tt.name, func(t *testing.T) {
			if n := tt.terminal.Status(); n != tt.want {
				t.Fatalf("got %d want %d", n, tt.want)
			}
		})
	}
}

func TestSmartTerminalFeedback(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		e := &Engine{events: make(chan Event, 8), state: state{breakers: map[bucket]breaker{}, pins: map[string]pin{}}}
		p := configured()
		ttl := 5
		p.StickyMinutes = &ttl
		b := bucket{1, "m"}
		n := 0
		finish := func(verdict Terminal, want int) {
			t.Helper()
			ev, err := e.Select(p, Event{Model: "m", Session: "pin", Conversation: "anon"}, pool(), func(int64) bool { return true })
			if err != nil || ev.Group != 1 {
				t.Fatalf("select: %d %v", ev.Group, err)
			}
			e.Finish(ev, verdict.Status())
			n++
			if len(e.events) != 1 {
				t.Fatal("wrong event count")
			}
			v := <-e.events
			if v.Status != want || v.Session != "" || (v.Conversation != "") == (want >= 400) {
				t.Fatalf("unexpected result %d at step %d", v.Status, n)
			}
		}
		finish(Terminal{Wire: 200}, 200)
		start := e.pins["pin"].until
		time.Sleep(4 * time.Minute)
		for _, failed := range []Terminal{{Wire: 200, Captured: 502}, {Wire: 200, Marked: 503, HasMarker: true}} {
			finish(failed, failed.Status())
		}
		finish(Terminal{Wire: 200, RequestScoped: true}, 400)
		finish(Terminal{Wire: 200, Canceled: true}, 499)
		if e.breakers[b].failures != 2 || e.pins["pin"].until != start {
			t.Fatal("client/cancel cleared or penalized channel or renewed pin")
		}
		finish(Terminal{Wire: 200, Captured: 502}, 502)
		if e.admit(b, time.Now()) {
			t.Fatal("final provider errors did not open breaker")
		}
		time.Sleep(61 * time.Second)
		if e.pinned("pin", 0, time.Now()) != 0 {
			t.Fatal("failure extended pin")
		}
		finish(Terminal{Wire: 200}, 200)
		if len(e.breakers) != 0 || e.pinned("pin", 0, time.Now()) != 1 {
			t.Fatal("successful probe not restored")
		}
	})
}

func TestSmartIdentityScopeAndRotation(t *testing.T) {
	h := http.Header{}
	now := time.Date(2026, 1, 1, 12, 0, 0, 0, time.UTC)
	ConfigureReportingKey("local-fixture")
	pin, tag := Identity(h, "conversation", nil, 1, "m", now)
	ConfigureReportingKey("local-fixture")
	_, same := Identity(h, "conversation", nil, 1, "m", now.Add(time.Hour))
	if len(tag) != 64 || same != tag || pin == tag {
		t.Fatal("anonymous worker handover")
	}
	for _, a := range []struct {
		key            int64
		model, session string
		day            int
	}{{1, "other", "conversation", 0}, {2, "m", "conversation", 0}, {1, "m", "other", 0}, {1, "m", "conversation", 1}} {
		_, next := Identity(h, a.session, nil, a.key, a.model, now.AddDate(0, 0, a.day))
		if next == tag {
			t.Fatal("cross-scope link")
		}
	}
	for _, s := range []string{`{"prompt_cache_key":"conversation"}`, `{"metadata":{"user_id":"conversation"}}`} {
		hint, untrusted := Identity(h, "", []byte(s), 1, "m", now)
		if hint == pin || untrusted != "" {
			t.Fatal("hint linked as identity")
		}
	}
	ConfigureReportingKey("other-fixture")
	_, other := Identity(h, "conversation", nil, 1, "m", now)
	if other == tag {
		t.Fatal("key rotation")
	}
}
