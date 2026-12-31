package service

import (
	"context"
	"testing"
	"time"

	"github.com/Wei-Shaw/sub2api/internal/leyia/smartkey"
	"github.com/stretchr/testify/require"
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

func TestSmartQuoteUsesChannelBillingModel(t *testing.T) {
	price := .02
	for _, tc := range []struct {
		source, allowed string
		want            error
	}{
		{BillingModelSourceRequested, "original", nil},
		{BillingModelSourceRequested, "target", smartkey.ErrModelRestricted},
		{BillingModelSourceChannelMapped, "original", smartkey.ErrModelRestricted},
		{BillingModelSourceChannelMapped, "target", nil},
		{BillingModelSourceResponse, "original", smartkey.ErrModelRestricted},
		{BillingModelSourceUpstream, "target", smartkey.ErrNoRoute},
	} {
		t.Run(tc.source+"/"+tc.allowed, func(t *testing.T) {
			g := &Group{ID: 31, Platform: PlatformOpenAI, ModelPricing: []ChannelModelPricing{{Models: []string{"original", "target"}, Platform: PlatformOpenAI, BillingMode: BillingModePerRequest, PerRequestPrice: &price}}}
			ch := Channel{ID: 1, Status: StatusActive, GroupIDs: []int64{31}, RestrictModels: true, BillingModelSource: tc.source,
				ModelMapping: map[string]map[string]string{PlatformOpenAI: {"original": "target"}},
				ModelPricing: []ChannelModelPricing{{Models: []string{tc.allowed}, Platform: PlatformOpenAI, BillingMode: BillingModePerRequest, PerRequestPrice: &price}}}
			channels := new(ChannelService)
			channels.cache.Store(populateChannelCache([]Channel{ch}, map[int64]string{31: PlatformOpenAI}))
			r := &SmartRouting{Pricing: NewModelPricingResolver(channels, &BillingService{})}
			_, _, err := r.quote(t.Context(), g, "original", 1, time.Now(), "", "")
			require.ErrorIs(t, err, tc.want)
		})
	}
}
