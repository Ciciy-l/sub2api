package smartkey

import (
	"context"
	"errors"
	"math"
	"testing"
	"time"
)

func TestNoRouteRequiresOnlyChannelRestrictions(t *testing.T) {
	for _, tc := range []struct {
		name        string
		change      func(*Policy, []Candidate) []Candidate
		unavailable int64
		want        error
	}{
		{"all", nil, 0, ErrModelRestricted},
		{"empty", func(_ *Policy, _ []Candidate) []Candidate { return nil }, 0, ErrNoRoute},
		{"one missing", func(_ *Policy, c []Candidate) []Candidate { return c[:2] }, 0, ErrNoRoute},
		{"duplicate", func(_ *Policy, c []Candidate) []Candidate { c[1] = c[0]; return c }, 0, ErrNoRoute},
		{"bad price", func(_ *Policy, c []Candidate) []Candidate { c[2].Price = math.NaN(); return c }, 0, ErrNoRoute},
		{"max rate", func(p *Policy, c []Candidate) []Candidate { p.MaxRate = .7; return c }, 0, ErrNoRoute},
		{"price guard", func(p *Policy, c []Candidate) []Candidate { p.AllowHigher = false; return c }, 0, ErrNoRoute},
		{"disabled", func(p *Policy, c []Candidate) []Candidate { p.Enabled = false; return c }, 0, ErrNoRoute},
		{"unavailable account", nil, 3, ErrNoRoute},
	} {
		t.Run(tc.name, func(t *testing.T) {
			p, c := configured(), pool()
			if tc.change != nil {
				c = tc.change(&p, c)
			}
			err := new(Engine).NoRouteError(t.Context(), p, "m", c, func(id int64) bool { return id != tc.unavailable })
			if !errors.Is(err, tc.want) {
				t.Fatalf("got %v, want %v", err, tc.want)
			}
		})
	}
}

func TestNoRouteDoesNotClaimProbe(t *testing.T) {
	e := new(Engine)
	b := bucket{2, "m"}
	e.breakers = map[bucket]breaker{b: {failures: 3, until: time.Now().Add(time.Minute)}}
	ready := func(int64) bool { return true }
	for _, model := range []string{"m", "other"} {
		err := e.NoRouteError(t.Context(), configured(), model, pool(), ready)
		if errors.Is(err, ErrModelRestricted) != (model == "other") {
			t.Fatalf("%s: %v", model, err)
		}
	}
	before := breaker{failures: 3, until: time.Now().Add(-time.Minute)}
	e.breakers[b] = before
	if err := e.NoRouteError(t.Context(), configured(), "m", pool(), ready); !errors.Is(err, ErrModelRestricted) || e.breakers[b] != before {
		t.Fatalf("changed half-open probe or unexpected error: %v", err)
	}
	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()
	err := e.NoRouteError(ctx, configured(), "m", pool(), func(id int64) bool {
		if id == 3 {
			cancel()
		}
		return true
	})
	if !errors.Is(err, ErrNoRoute) {
		t.Fatalf("incomplete check: %v", err)
	}
}
