package service

import (
	"context"
	"math"
	"time"

	"github.com/Wei-Shaw/sub2api/internal/leyia/smartkey"
	infraerrors "github.com/Wei-Shaw/sub2api/internal/pkg/errors"
)

// SmartRouting uses the same group, channel, pricing and scheduler sources as the gateway.
type SmartRouting struct {
	Pricing   *ModelPricingResolver
	Scheduler *SchedulerSnapshotService
}

func (s *APIKeyService) SetSmartRouting(r *SmartRouting) { s.smart = r }

func SmartCompatible(base, g *Group) bool {
	if base == nil || g == nil || base.Platform != g.Platform || base.IsSubscriptionType() != g.IsSubscriptionType() || !g.IsActive() {
		return false
	}
	switch g.Platform {
	case PlatformOpenAI, PlatformAnthropic, PlatformGemini, PlatformGrok, PlatformDeepseek:
		return true
	}
	return false
}

func (s *APIKeyService) ValidateSmartPolicy(ctx context.Context, key *APIKey, p smartkey.Policy) error {
	if err := p.Validate(); err != nil || !p.Enabled {
		return err
	}
	if key.GroupID == nil || *key.GroupID != p.Primary {
		return smartkey.ErrInvalid
	}
	groups, err := s.GetAvailableGroups(ctx, key.UserID)
	if err != nil {
		return err
	}
	byID := map[int64]*Group{}
	for i := range groups {
		byID[groups[i].ID] = &groups[i]
	}
	for _, id := range p.Groups {
		if !SmartCompatible(byID[p.Primary], byID[id]) {
			return smartkey.ErrInvalid
		}
	}
	return nil
}

// Compare a fixed workload, not an invoice. Output length, cache hits and
// upstream remapping are unknown at admission. Use the actual billing resolver.
type smartPrice struct {
	at   time.Time
	base float64
}

func (r *SmartRouting) quote(ctx context.Context, g *Group, model string, rate float64, at time.Time, tier, effort string) (float64, string, error) {
	mapped, bill := model, model
	var restriction error
	if channels := r.Pricing.channelService; channels != nil {
		lk, err := channels.lookupGroupChannel(ctx, g.ID)
		if err != nil {
			return 0, "", smartkey.ErrNoRoute
		}
		if lk != nil {
			mapping := resolveMapping(lk, g.ID, model)
			if mapping.Mapped {
				mapped = mapping.MappedModel
				if mapping.BillingModelSource != "requested" {
					bill = mapped
				}
			}
			// Keep the existing smart prefilter. Only a restriction confirmed
			// against the gateway's billing model can explain a local 404.
			if checkRestricted(lk, g.ID, model) {
				target := billingModelForRestriction(mapping.BillingModelSource, model, mapped)
				if target == "" || (target != model && !checkRestricted(lk, g.ID, target)) {
					return 0, "", smartkey.ErrNoRoute
				}
				restriction = smartkey.ErrModelRestricted
			}
		}
	}
	resolved := r.Pricing.Resolve(ctx, PricingInput{Model: bill, GroupID: &g.ID, Group: g})
	if resolved == nil || r.Pricing.billingService == nil || resolved.Mode == BillingModeImage || resolved.Mode == BillingModeVideo {
		return 0, "", smartkey.ErrNoRoute
	}
	tier = normalizeBillingServiceTier(tier)
	if g.ForceOpenAIFast {
		tier = "priority"
	}
	if g.ForceOpenAIUltrafast {
		tier = "ultrafast"
	}
	if g.FreeOpenAIFast && (tier == "priority" || tier == "fast") {
		tier = ""
	}
	cost, err := r.Pricing.billingService.CalculateCostUnified(CostInput{Ctx: ctx, Model: bill, GroupID: &g.ID, Group: g, Tokens: UsageTokens{InputTokens: 1000, OutputTokens: 500}, RequestCount: 1, RateMultiplier: rate, PricingAt: at, ServiceTier: tier, ReasoningEffort: effort, Resolver: r.Pricing, Resolved: resolved})
	if err != nil || cost == nil || cost.ActualCost < 0 || math.IsNaN(cost.ActualCost) || math.IsInf(cost.ActualCost, 0) {
		return 0, "", smartkey.ErrNoRoute
	}
	return cost.ActualCost, mapped, restriction
}

func smartReady(ctx context.Context, g *Group, a *Account, model string, rate float64) bool {
	if !a.IsSchedulable() || a.isModelRateLimitedWithContext(ctx, model) || !a.IsModelSupported(model) {
		return false
	}
	if g.RequireOAuthOnly && !a.IsOAuth() || g.RequirePrivacySet && !a.IsPrivacySet() {
		return false
	}
	if g.ProfitControlEnabled && profitControlPlatformSupported(g.Platform) {
		threshold := clampProfitControlThreshold(rate * (1 - g.ProfitMinMargin - g.ProfitSafetyBuffer))
		if a.RateMultiplier == nil || *a.RateMultiplier < 0 || math.IsNaN(*a.RateMultiplier) || math.IsInf(*a.RateMultiplier, 0) || profitControlOverThreshold(*a.RateMultiplier, threshold) {
			return false
		}
	}
	return true
}

func (s *APIKeyService) RouteSmart(ctx context.Context, e *smartkey.Engine, key *APIKey, p smartkey.Policy, ev smartkey.Event, tier, effort string, subscriptions *SubscriptionService) (*APIKey, smartkey.Event, error) {
	if key.GroupID == nil || p.Primary != *key.GroupID || key.Group == nil || key.User == nil || s.smart == nil || s.smart.Pricing == nil || s.smart.Scheduler == nil {
		return nil, ev, smartkey.ErrUnavailable
	}
	reader, ok := s.groupRepo.(interface {
		SmartGroups(context.Context, []int64) (map[int64]*Group, error)
	})
	if !ok {
		return nil, ev, smartkey.ErrUnavailable
	}
	byID, err := reader.SmartGroups(ctx, p.Groups)
	if err != nil {
		return nil, ev, err
	}
	user, err := s.userRepo.GetByID(ctx, key.UserID)
	if err != nil || user == nil || !user.IsActive() {
		return nil, ev, smartkey.ErrUnavailable
	}
	rates, err := s.GetUserGroupRates(ctx, key.UserID)
	if err != nil {
		return nil, ev, err
	}
	mapped := map[int64]string{}
	bases := map[int64]float64{}
	candidates := make([]smartkey.Candidate, 0, len(p.Groups))
	var restricted []smartkey.Candidate
	now := time.Now()
	for _, id := range p.Groups {
		g := byID[id]
		if !SmartCompatible(key.Group, g) || !g.ModelAllowlist.Allows(ev.Model) {
			continue
		}
		if g.IsSubscriptionType() {
			if subscriptions == nil {
				continue
			}
			sub, err := subscriptions.GetActiveSubscription(ctx, key.UserID, g.ID)
			if err != nil || sub == nil {
				continue
			}
			clone := *sub
			if _, err = subscriptions.ValidateAndCheckLimits(&clone, g); err != nil {
				continue
			}
		} else if !user.CanBindGroup(id, g.IsExclusive) || !key.User.CanBindGroup(id, g.IsExclusive) {
			continue
		}
		rate, ok := rates[id]
		if !ok {
			rate = g.RateMultiplier
		}
		bases[id] = rate
		rate *= g.PeakMultiplierAt(now)
		price, model, quoteErr := s.smart.quote(ctx, g, ev.Model, rate, now, tier, effort)
		candidate := smartkey.Candidate{ID: id, Rate: rate, Price: price}
		switch quoteErr {
		case nil:
			candidates = append(candidates, candidate)
		case smartkey.ErrModelRestricted:
			restricted = append(restricted, candidate)
		default:
			continue
		}
		mapped[id] = model
	}
	ready := func(id int64) bool {
		g := byID[id]
		accounts, _, err := s.smart.Scheduler.ListSchedulableAccounts(ctx, &g.ID, g.Platform, false)
		if err != nil {
			return false
		}
		for i := range accounts {
			a := &accounts[i]
			if smartReady(ctx, g, a, mapped[id], bases[id]*g.PeakMultiplierAt(now)) {
				return true
			}
		}
		return false
	}
	if len(candidates) == 0 {
		return nil, ev, e.NoRouteError(ctx, p, ev.Model, restricted, ready)
	}
	picked, err := e.Select(p, ev, candidates, ready)
	if err != nil {
		return nil, ev, err
	}
	// Never mutate objects held by the shared authentication cache. The only
	// credential and quota identity remains the original key. Prevent downstream
	// legacy fallback settings from escaping the user's group allowlist.
	routed := *key
	group := *byID[picked.Group]
	group.smartPrice = &smartPrice{at: now, base: bases[picked.Group]}
	group.FallbackGroupID = nil
	group.FallbackGroupIDOnInvalidRequest = nil
	routed.Group = &group
	routed.GroupID = &group.ID
	return &routed, picked, nil
}

func (s *APIKeyService) createKeyWithPolicy(ctx context.Context, key *APIKey, p *smartkey.Policy) error {
	if p == nil {
		return s.apiKeyRepo.Create(ctx, key)
	}
	if !p.Enabled || p.Revision != 0 {
		return infraerrors.BadRequest("SMART_POLICY_INVALID", "Invalid initial smart policy")
	}
	if err := s.ValidateSmartPolicy(ctx, key, *p); err != nil {
		return infraerrors.BadRequest("SMART_POLICY_INVALID", "Choose compatible groups and valid strategy")
	}
	e := smartkey.Current()
	control, err := e.Control()
	writer, ok := s.apiKeyRepo.(interface {
		CreateSmart(context.Context, *APIKey, smartkey.Policy) error
	})
	if !ok || err != nil || !control.Enabled {
		return infraerrors.ServiceUnavailable("SMART_PAUSED", "Smart routing unavailable")
	}
	return e.Create(ctx, key.UserID, *p, func() (int64, error) { err := writer.CreateSmart(ctx, key, *p); return key.ID, err })
}

// A v2 edit may change the ordinary binding as part of the same transaction.
// Revalidate the caller's current catalogue, including active subscriptions.
func (s *APIKeyService) SaveSmartPolicy(ctx context.Context, e *smartkey.Engine, key *APIKey, p smartkey.Policy, expected *int64) error {
	if err := p.Validate(); err != nil {
		return err
	}
	var current int64
	if key.GroupID != nil {
		current = *key.GroupID
	}
	move := p.Enabled && p.Primary != current
	if move && expected == nil {
		return smartkey.ErrConflict
	}
	if current != 0 && (move || !p.Enabled) {
		allowed, err := s.GetAvailableGroups(ctx, key.UserID)
		if err != nil {
			return err
		}
		var source, target *Group
		for i := range allowed {
			g := &allowed[i]
			if g.ID == current {
				source = g
			}
			if g.ID == p.Primary {
				target = g
			}
		}
		// Disabling restores ordinary billing. A retired group is only a
		// source of type metadata for an explicit move, never a target.
		if !p.Enabled && (source == nil || !source.IsActive()) {
			return smartkey.ErrUnsafeDisable
		}
		if move && source == nil && key.Group != nil && key.Group.ID == current && !key.Group.IsActive() {
			source = key.Group
		}
		if move && !SmartCompatible(source, target) {
			return smartkey.ErrInvalid
		}
	}
	proposed := *key
	if move {
		proposed.GroupID = &p.Primary
	}
	if err := s.ValidateSmartPolicy(ctx, &proposed, p); err != nil {
		return err
	}
	// Even a legacy disable must check that the owner/group have not changed.
	err := e.SaveChecked(ctx, key.UserID, key.ID, p, current, expected != nil)
	if move || !p.Enabled {
		// COMMIT can succeed even if the response or subsequent refresh fails.
		s.invalidateBindingCache(ctx, key.Key)
	}
	return err
}

func (s *APIKeyService) invalidateBindingCache(ctx context.Context, key string) {
	// A disconnected client must not cancel Redis invalidation.
	cleanup, cancel := context.WithTimeout(context.WithoutCancel(ctx), 2*time.Second)
	defer cancel()
	s.InvalidateAuthCacheByKey(cleanup, key)
}
