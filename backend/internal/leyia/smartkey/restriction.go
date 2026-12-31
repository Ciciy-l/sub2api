package smartkey

import (
	"context"
	"errors"
	"time"
)

var ErrModelRestricted = errors.New("model not enabled by channel pricing")

// NoRouteError is called only when no unrestricted quote remains. A missing
// group (including a failed eligibility or pricing check) is inconclusive.
// Restricted quotes never participate in selection or affect the price floor.
func (e *Engine) NoRouteError(ctx context.Context, p Policy, model string, restricted []Candidate, ready func(int64) bool) error {
	if len(restricted) == 0 || len(restricted) != len(p.Groups) || len(Rank(p, restricted, 0)) != len(p.Groups) {
		return ErrNoRoute
	}
	for i, id := range p.Groups {
		if restricted[i].ID != id || ctx.Err() != nil || !ready(id) {
			return ErrNoRoute
		}
	}
	// Inspect cooldowns without claiming a half-open probe or renewing affinity.
	e.state.mu.Lock()
	defer e.state.mu.Unlock()
	now := time.Now()
	for _, id := range p.Groups {
		if now.Before(e.breakers[bucket{id, model}].until) {
			return ErrNoRoute
		}
	}
	if ctx.Err() != nil {
		return ErrNoRoute
	}
	return ErrModelRestricted
}
