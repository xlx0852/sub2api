//go:build unit

package service

import (
	"context"
	"testing"

	"github.com/Wei-Shaw/sub2api/internal/domain"
	"github.com/stretchr/testify/require"
)

// 注册表 per_request 行带价时，即使注册表来源也要让按次计费生效（不再只认 channel 短路）。
func TestResolveRegistryPerRequestRowIsChargeable(t *testing.T) {
	price := 0.25
	svc := newRegistryStub(map[string]*domain.ModelPriceRow{
		"grok-imagine-image": {
			ModelID: "grok-imagine-image", BillingMode: "per_request", Currency: "USD",
			FxMode: domain.PricingFxModeManual, PerRequestPrice: regF64(price),
		},
	}, nil)
	cs := svc
	// 无渠道策略行
	cs.cache.Store(newEmptyChannelCache())
	r := &ModelPricingResolver{channelService: cs}
	groupID := int64(49)
	resolved := r.Resolve(context.Background(), PricingInput{Model: "grok-imagine-image", GroupID: &groupID})
	require.NotNil(t, resolved)
	require.Equal(t, BillingModePerRequest, resolved.Mode)
	require.Equal(t, PricingSourceRegistry, resolved.Source)
	require.InDelta(t, price, resolved.DefaultPerRequestPrice, 1e-12)
	require.NoError(t, validatePricingAdmission(context.Background(), r, &groupID, "grok-imagine-image"))
}

// 注册表 image 行带 image_tiers 时，标签档位进入 RequestTiers。
func TestResolveRegistryImageTiersPopulateRequestTiers(t *testing.T) {
	svc := newRegistryStub(map[string]*domain.ModelPriceRow{
		"gemini-nano-banana-3": {
			ModelID: "gemini-nano-banana-3", BillingMode: "image", Currency: "USD",
			FxMode:     domain.PricingFxModeManual,
			ImageTiers: []byte(`[{"tier":"1K","price":0.04},{"tier":"2K","price":0.08}]`),
		},
	}, nil)
	r := &ModelPricingResolver{channelService: svc}
	groupID := int64(4)
	resolved := r.Resolve(context.Background(), PricingInput{Model: "gemini-nano-banana-3", GroupID: &groupID})
	require.Equal(t, BillingModeImage, resolved.Mode)
	require.InDelta(t, 0.04, r.GetRequestTierPrice(resolved, "1K"), 1e-12)
	require.InDelta(t, 0.08, r.GetRequestTierPrice(resolved, "2K"), 1e-12)
	require.NoError(t, validatePricingAdmission(context.Background(), r, &groupID, "gemini-nano-banana-3"))
}

// 注册表 per_request 但没有任何价：准入必须拒绝（fail-closed）。
func TestResolveRegistryPerRequestWithoutPriceFailsAdmission(t *testing.T) {
	svc := newRegistryStub(map[string]*domain.ModelPriceRow{
		"empty-per-request": {
			ModelID: "empty-per-request", BillingMode: "per_request", Currency: "USD",
			FxMode: domain.PricingFxModeManual,
		},
	}, nil)
	r := &ModelPricingResolver{channelService: svc}
	groupID := int64(4)
	require.ErrorIs(t, validatePricingAdmission(context.Background(), r, &groupID, "empty-per-request"), ErrPricingUnavailable)
}

// parseImageTiers 校验与容错。
func TestParseImageTiers(t *testing.T) {
	tiers, err := parseImageTiers([]byte(`[{"tier":"1K","price":0.04},{"tier":"2K","per_request_price":0.08}]`))
	require.NoError(t, err)
	require.Len(t, tiers, 2)
	require.Equal(t, "1K", tiers[0].Tier)
	require.InDelta(t, 0.08, tiers[1].Price, 1e-12)

	empty, err := parseImageTiers([]byte(`[]`))
	require.NoError(t, err)
	require.Empty(t, empty)

	_, err = parseImageTiers([]byte(`[{"price":0.04}]`))
	require.ErrorIs(t, err, ErrInvalidImageTier)
	_, err = parseImageTiers([]byte(`[{"tier":"1K","price":-1}]`))
	require.ErrorIs(t, err, ErrInvalidImageTier)
}

// 修饰因子校验：非法 scope/倍率/时间窗被拒绝，合法行被规范化并清缓存。
func TestUpsertPriceModifierValidation(t *testing.T) {
	svc := &ChannelService{repo: &mockChannelRepository{}}

	ok := &domain.PriceModifier{
		Scope: "vendor_time", Target: "deepseek-v4*", Kind: "window", WhenMode: "inside",
		WindowStart: "01:00", WindowEnd: "04:00", TZ: "UTC", Weekdays: []int{1, 2, 3, 4, 5},
		Multiplier: 0.5, Enabled: true,
	}
	saved, err := svc.UpsertPriceModifier(context.Background(), ok)
	require.NoError(t, err)
	require.Equal(t, 100, saved.Priority)

	_, err = svc.UpsertPriceModifier(context.Background(), &domain.PriceModifier{
		Scope: "unknown", Target: "*", Kind: "window", Multiplier: 1,
	})
	require.ErrorIs(t, err, ErrInvalidPriceModifier)

	_, err = svc.UpsertPriceModifier(context.Background(), &domain.PriceModifier{
		Scope: "group_time", Target: "49", Kind: "window", WindowStart: "01:00", WindowEnd: "bad", Multiplier: 1,
	})
	require.ErrorIs(t, err, ErrInvalidPriceModifier)

	_, err = svc.UpsertPriceModifier(context.Background(), &domain.PriceModifier{
		Scope: "vendor_time", Target: "*", Kind: "window", Multiplier: -1,
	})
	require.ErrorIs(t, err, ErrInvalidPriceModifier)

	_, err = svc.UpsertPriceModifier(context.Background(), &domain.PriceModifier{
		Scope: "request_tier", Target: "*", Kind: "tier", Multiplier: 0.5,
	})
	require.ErrorIs(t, err, ErrInvalidPriceModifier)
}
