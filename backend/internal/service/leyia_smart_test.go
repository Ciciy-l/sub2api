package service

import (
	"context"
	"github.com/stretchr/testify/require"
	"testing"
	"time"
)

func TestSmartRequestTierQuote(t *testing.T) {
	low, high, limit := .02, .09, 10000
	g := &Group{ID: 33, Platform: PlatformOpenAI, ModelPricing: []ChannelModelPricing{{Models: []string{"test-smart"}, Platform: PlatformOpenAI, BillingMode: BillingModePerRequest, PerRequestPrice: &high, Intervals: []PricingInterval{{MinTokens: 0, MaxTokens: &limit, PerRequestPrice: &low}}}}}
	r := &SmartRouting{Pricing: NewModelPricingResolver(nil, &BillingService{})}
	price, model, err := r.quote(context.Background(), g, "test-smart", .4, time.Now(), "", "")
	require.NoError(t, err)
	require.Equal(t, "test-smart", model)
	require.InDelta(t, .008, price, 1e-10)
}
func TestSmartRatePinnedAtAdmission(t *testing.T) {
	now := time.Now()
	g := &Group{ID: 34, RateMultiplier: 12, smartPrice: &smartPrice{at: now, base: .4}}
	k := &APIKey{GroupID: &g.ID, Group: g}
	svc := new(GatewayService)
	rate, _, at := svc.recordUsageMultipliers(context.Background(), k, &User{ID: 1}, now.Add(time.Hour))
	require.Equal(t, .4, rate)
	require.Equal(t, now, at)
	g.smartPrice = nil
	rate, _, _ = svc.recordUsageMultipliers(context.Background(), k, nil, now)
	require.Equal(t, 12., rate)
}
func TestSmartPreflightSkipsBlockedAccount(t *testing.T) {
	ctx := context.Background()
	g := &Group{ID: 31, Platform: PlatformOpenAI}
	a := &Account{ID: 3, Platform: PlatformOpenAI, Status: StatusActive, Schedulable: true, Type: "apikey"}
	require.True(t, smartReady(ctx, g, a, "gpt-4o", 1))
	a.Extra = map[string]any{"model_rate_limits": map[string]any{"gpt-4o": map[string]any{"rate_limit_reset_at": time.Now().Add(time.Hour).UTC().Format(time.RFC3339)}}}
	require.False(t, smartReady(ctx, g, a, "gpt-4o", 1))
	require.True(t, smartReady(ctx, g, a, "other", 1))
	g.RequireOAuthOnly = true
	require.False(t, smartReady(ctx, g, a, "other", 1))
	g.RequireOAuthOnly = false
	g.ProfitControlEnabled = true
	g.ProfitMinMargin = .15
	upstream := .9
	a.RateMultiplier = &upstream
	require.False(t, smartReady(ctx, g, a, "other", 1))
	require.True(t, smartReady(ctx, g, a, "other", 2))
}
