//go:build unit

package service

import (
	"context"
	"testing"

	"github.com/Wei-Shaw/sub2api/internal/config"
	"github.com/Wei-Shaw/sub2api/internal/domain"
	"github.com/stretchr/testify/require"
)

func newTestBillingServiceForResolver() *BillingService {
	return NewBillingService(&config.Config{}, newTestPricingService())
}

func TestResolve_NoGroupID(t *testing.T) {
	bs := newTestBillingServiceForResolver()
	r := NewModelPricingResolver(&ChannelService{}, bs)

	resolved := r.Resolve(context.Background(), PricingInput{
		Model:   "claude-sonnet-4",
		GroupID: nil,
	})

	require.NotNil(t, resolved)
	require.Equal(t, BillingModeToken, resolved.Mode)
	require.NotNil(t, resolved.BasePricing)
	require.InDelta(t, 3e-6, resolved.BasePricing.InputPricePerToken, 1e-12)
	// BillingService.GetModelPricing uses fallback internally, but resolveBasePricing
	// reports "litellm" when GetModelPricing succeeds (regardless of internal source)
	require.Equal(t, "litellm", resolved.Source)
}

func TestResolve_UnknownModel(t *testing.T) {
	bs := newTestBillingServiceForResolver()
	r := NewModelPricingResolver(&ChannelService{}, bs)

	resolved := r.Resolve(context.Background(), PricingInput{
		Model:   "unknown-model-xyz",
		GroupID: nil,
	})

	require.NotNil(t, resolved)
	require.Nil(t, resolved.BasePricing)
	// Unknown model: GetModelPricing returns error, source is "fallback"
	require.Equal(t, "fallback", resolved.Source)
}

func TestGetIntervalPricing_NoIntervals(t *testing.T) {
	bs := newTestBillingServiceForResolver()
	r := NewModelPricingResolver(&ChannelService{}, bs)

	basePricing := &ModelPricing{InputPricePerToken: 5e-6}
	resolved := &ResolvedPricing{
		Mode:        BillingModeToken,
		BasePricing: basePricing,
		Intervals:   nil,
	}

	result := r.GetIntervalPricing(resolved, 50000)
	require.Equal(t, basePricing, result)
}

func TestGetIntervalPricing_MatchesInterval(t *testing.T) {
	bs := newTestBillingServiceForResolver()
	r := NewModelPricingResolver(&ChannelService{}, bs)

	resolved := &ResolvedPricing{
		Mode:                   BillingModeToken,
		BasePricing:            &ModelPricing{InputPricePerToken: 5e-6},
		SupportsCacheBreakdown: true,
		Intervals: []PricingInterval{
			{MinTokens: 0, MaxTokens: testPtrInt(128000), InputPrice: testPtrFloat64(1e-6), OutputPrice: testPtrFloat64(2e-6)},
			{MinTokens: 128000, MaxTokens: nil, InputPrice: testPtrFloat64(3e-6), OutputPrice: testPtrFloat64(6e-6)},
		},
	}

	result := r.GetIntervalPricing(resolved, 50000)
	require.NotNil(t, result)
	require.InDelta(t, 1e-6, result.InputPricePerToken, 1e-12)
	require.InDelta(t, 2e-6, result.OutputPricePerToken, 1e-12)
	require.True(t, result.SupportsCacheBreakdown)

	result2 := r.GetIntervalPricing(resolved, 200000)
	require.NotNil(t, result2)
	require.InDelta(t, 3e-6, result2.InputPricePerToken, 1e-12)
}

func TestGetIntervalPricing_PartialIntervalInheritsBasePricing(t *testing.T) {
	r := NewModelPricingResolver(&ChannelService{}, newTestBillingServiceForResolver())
	basePricing := &ModelPricing{
		InputPricePerToken:                 5e-6,
		InputPricePerTokenPriority:         10e-6,
		OutputPricePerToken:                15e-6,
		OutputPricePerTokenPriority:        30e-6,
		CacheCreationPricePerToken:         6.25e-6,
		CacheCreationPricePerTokenPriority: 12.5e-6,
		CacheCreationPriceExplicit:         true,
		CacheReadPricePerToken:             0.5e-6,
		CacheReadPricePerTokenPriority:     1e-6,
	}
	resolved := &ResolvedPricing{
		Mode:                   BillingModeToken,
		BasePricing:            basePricing,
		SupportsCacheBreakdown: true,
		Intervals: []PricingInterval{
			{MinTokens: 0, MaxTokens: testPtrInt(128000), InputPrice: testPtrFloat64(7e-6)},
		},
	}

	result := r.GetIntervalPricing(resolved, 50000)
	require.NotSame(t, basePricing, result)
	require.InDelta(t, 7e-6, result.InputPricePerToken, 1e-12)
	require.InDelta(t, 7e-6, result.InputPricePerTokenPriority, 1e-12)
	require.InDelta(t, 15e-6, result.OutputPricePerToken, 1e-12)
	require.InDelta(t, 30e-6, result.OutputPricePerTokenPriority, 1e-12)
	require.InDelta(t, 6.25e-6, result.CacheCreationPricePerToken, 1e-12)
	require.InDelta(t, 12.5e-6, result.CacheCreationPricePerTokenPriority, 1e-12)
	require.True(t, result.CacheCreationPriceExplicit)
	require.InDelta(t, 0.5e-6, result.CacheReadPricePerToken, 1e-12)
	require.InDelta(t, 1e-6, result.CacheReadPricePerTokenPriority, 1e-12)
	require.True(t, result.SupportsCacheBreakdown)
}

func TestGetIntervalPricing_NoMatch_FallsBackToBase(t *testing.T) {
	bs := newTestBillingServiceForResolver()
	r := NewModelPricingResolver(&ChannelService{}, bs)

	basePricing := &ModelPricing{InputPricePerToken: 99e-6}
	resolved := &ResolvedPricing{
		Mode:        BillingModeToken,
		BasePricing: basePricing,
		Intervals: []PricingInterval{
			{MinTokens: 10000, MaxTokens: testPtrInt(50000), InputPrice: testPtrFloat64(1e-6)},
		},
	}

	result := r.GetIntervalPricing(resolved, 5000)
	require.Equal(t, basePricing, result)
}

func TestGPT56ExplicitZeroCacheWritePriceIsPreserved(t *testing.T) {
	bs := &BillingService{}
	zero := 0.0

	t.Run("flat price", func(t *testing.T) {
		pricing := &ModelPricing{
			InputPricePerToken:         5e-6,
			OutputPricePerToken:        30e-6,
			CacheCreationPricePerToken: 0,
			CacheCreationPriceExplicit: true,
		}
		cost, err := bs.CalculateCostUnified(CostInput{
			Model:          "gpt-5.6-sol",
			Tokens:         UsageTokens{CacheCreationTokens: 100},
			RateMultiplier: 1,
			Resolver:       &ModelPricingResolver{},
			Resolved: &ResolvedPricing{
				Mode:        BillingModeToken,
				BasePricing: pricing,
			},
		})
		require.NoError(t, err)
		require.Zero(t, cost.CacheCreationCost)
	})

	t.Run("interval price", func(t *testing.T) {
		pricing := intervalToModelPricing(&PricingInterval{CacheWritePrice: &zero}, nil, false)
		require.True(t, pricing.CacheCreationPriceExplicit)

		cost, err := bs.CalculateCostUnified(CostInput{
			Model:          "gpt-5.6-sol",
			Tokens:         UsageTokens{CacheCreationTokens: 100},
			RateMultiplier: 1,
			Resolver:       &ModelPricingResolver{},
			Resolved: &ResolvedPricing{
				Mode:        BillingModeToken,
				BasePricing: pricing,
			},
		})
		require.NoError(t, err)
		require.Zero(t, cost.CacheCreationCost)
	})
}

func TestGetRequestTierPrice(t *testing.T) {
	bs := newTestBillingServiceForResolver()
	r := NewModelPricingResolver(&ChannelService{}, bs)

	resolved := &ResolvedPricing{
		Mode: BillingModePerRequest,
		RequestTiers: []PricingInterval{
			{TierLabel: "1K", PerRequestPrice: testPtrFloat64(0.04)},
			{TierLabel: "2K", PerRequestPrice: testPtrFloat64(0.08)},
		},
	}

	require.InDelta(t, 0.04, r.GetRequestTierPrice(resolved, "1K"), 1e-12)
	require.InDelta(t, 0.08, r.GetRequestTierPrice(resolved, "2K"), 1e-12)
	require.InDelta(t, 0.0, r.GetRequestTierPrice(resolved, "4K"), 1e-12)
}

func TestGetRequestTierPriceByContext(t *testing.T) {
	bs := newTestBillingServiceForResolver()
	r := NewModelPricingResolver(&ChannelService{}, bs)

	resolved := &ResolvedPricing{
		Mode: BillingModePerRequest,
		RequestTiers: []PricingInterval{
			{MinTokens: 0, MaxTokens: testPtrInt(128000), PerRequestPrice: testPtrFloat64(0.05)},
			{MinTokens: 128000, MaxTokens: nil, PerRequestPrice: testPtrFloat64(0.10)},
		},
	}

	require.InDelta(t, 0.05, r.GetRequestTierPriceByContext(resolved, 50000), 1e-12)
	require.InDelta(t, 0.10, r.GetRequestTierPriceByContext(resolved, 200000), 1e-12)
}

func TestGetRequestTierPrice_NilPerRequestPrice(t *testing.T) {
	bs := newTestBillingServiceForResolver()
	r := NewModelPricingResolver(&ChannelService{}, bs)

	resolved := &ResolvedPricing{
		Mode: BillingModePerRequest,
		RequestTiers: []PricingInterval{
			{TierLabel: "1K", PerRequestPrice: nil},
		},
	}

	require.InDelta(t, 0.0, r.GetRequestTierPrice(resolved, "1K"), 1e-12)
}

// ===========================================================================
// 注册表按次 / 图片价（model_prices.billing_mode = per_request / image）
// ===========================================================================

// helper: 构造一个只返回给定注册表价格行的 resolver（按模型 ID 命中，忽略分组）。
func newResolverWithRegistryRows(rows map[string]*domain.ModelPriceRow) *ModelPricingResolver {
	repo := &mockChannelRepository{
		getModelPriceFn: func(_ context.Context, modelID string, _ *int64) (*domain.ModelPriceRow, error) {
			return rows[modelID], nil
		},
	}
	return NewModelPricingResolver(NewChannelService(repo), newTestBillingServiceForResolver())
}

// groupIDPtr returns a pointer to groupID 100 (the test constant).
func groupIDPtr() *int64 { v := int64(100); return &v }

func TestResolve_RegistryMissingFailsClosed(t *testing.T) {
	r := newResolverWithRegistryRows(nil)

	resolved := r.Resolve(context.Background(), PricingInput{
		Model:   "unknown-model-xyz",
		GroupID: groupIDPtr(),
	})

	require.NotNil(t, resolved)
	require.Equal(t, PricingSourceRegistry, resolved.Source, "来源恒为注册表")
	require.Nil(t, resolved.BasePricing, "注册表无价 → fail-closed")
}

func TestResolve_RegistryPerRequest(t *testing.T) {
	r := newResolverWithRegistryRows(map[string]*domain.ModelPriceRow{
		"claude-sonnet-4": {ModelID: "claude-sonnet-4", Currency: "USD", FxMode: domain.PricingFxModeManual,
			BillingMode: string(BillingModePerRequest), PerRequestPrice: testPtrFloat64(0.05),
			ImageTiers: []byte(`[{"min":0,"max":128000,"price":0.03},{"min":128000,"max":null,"price":0.10}]`)},
	})

	resolved := r.Resolve(context.Background(), PricingInput{
		Model:   "claude-sonnet-4",
		GroupID: groupIDPtr(),
	})

	require.NotNil(t, resolved)
	require.Equal(t, BillingModePerRequest, resolved.Mode)
	require.Equal(t, PricingSourceRegistry, resolved.Source)
	require.InDelta(t, 0.05, resolved.DefaultPerRequestPrice, 1e-12)
	require.Len(t, resolved.RequestTiers, 2)

	// Verify tier lookups
	require.InDelta(t, 0.03, r.GetRequestTierPriceByContext(resolved, 50000), 1e-12)
	require.InDelta(t, 0.10, r.GetRequestTierPriceByContext(resolved, 200000), 1e-12)
}

func TestResolve_RegistryPerRequestNilPrice(t *testing.T) {
	// PerRequestPrice nil → DefaultPerRequestPrice stays 0.
	r := newResolverWithRegistryRows(map[string]*domain.ModelPriceRow{
		"claude-sonnet-4": {ModelID: "claude-sonnet-4", Currency: "USD", FxMode: domain.PricingFxModeManual,
			BillingMode: string(BillingModePerRequest),
			ImageTiers:  []byte(`[{"min":0,"max":128000,"price":0.02}]`)},
	})

	resolved := r.Resolve(context.Background(), PricingInput{
		Model:   "claude-sonnet-4",
		GroupID: groupIDPtr(),
	})

	require.NotNil(t, resolved)
	require.Equal(t, BillingModePerRequest, resolved.Mode)
	require.InDelta(t, 0.0, resolved.DefaultPerRequestPrice, 1e-12)
	require.Len(t, resolved.RequestTiers, 1)
}

func TestResolve_RegistryImageTierLabels(t *testing.T) {
	r := newResolverWithRegistryRows(map[string]*domain.ModelPriceRow{
		"claude-sonnet-4": {ModelID: "claude-sonnet-4", Currency: "USD", FxMode: domain.PricingFxModeManual,
			BillingMode: string(BillingModeImage), PerRequestPrice: testPtrFloat64(0.08),
			ImageTiers: []byte(`[{"tier":"1K","price":0.04},{"tier":"2K","price":0.08},{"tier":"4K","price":0.16}]`)},
	})

	resolved := r.Resolve(context.Background(), PricingInput{
		Model:   "claude-sonnet-4",
		GroupID: groupIDPtr(),
	})

	require.NotNil(t, resolved)
	require.Equal(t, BillingModeImage, resolved.Mode)
	require.Equal(t, PricingSourceRegistry, resolved.Source)
	require.InDelta(t, 0.08, resolved.DefaultPerRequestPrice, 1e-12)
	require.Len(t, resolved.RequestTiers, 3)

	require.InDelta(t, 0.04, r.GetRequestTierPrice(resolved, "1K"), 1e-12)
	require.InDelta(t, 0.08, r.GetRequestTierPrice(resolved, "2K"), 1e-12)
	require.InDelta(t, 0.16, r.GetRequestTierPrice(resolved, "4K"), 1e-12)
	require.InDelta(t, 0.0, r.GetRequestTierPrice(resolved, "8K"), 1e-12) // not found
}

func TestGetRequestTierPriceByContext_EmptyTiers(t *testing.T) {
	bs := newTestBillingServiceForResolver()
	r := NewModelPricingResolver(&ChannelService{}, bs)

	resolved := &ResolvedPricing{
		Mode:         BillingModePerRequest,
		RequestTiers: nil, // empty
	}

	price := r.GetRequestTierPriceByContext(resolved, 50000)
	require.InDelta(t, 0.0, price, 1e-12)

	// Also test with explicit empty slice
	resolved2 := &ResolvedPricing{
		Mode:         BillingModePerRequest,
		RequestTiers: []PricingInterval{},
	}

	price2 := r.GetRequestTierPriceByContext(resolved2, 50000)
	require.InDelta(t, 0.0, price2, 1e-12)
}

func TestGetRequestTierPriceByContext_ExactBoundary(t *testing.T) {
	bs := newTestBillingServiceForResolver()
	r := NewModelPricingResolver(&ChannelService{}, bs)

	resolved := &ResolvedPricing{
		Mode: BillingModePerRequest,
		RequestTiers: []PricingInterval{
			{MinTokens: 0, MaxTokens: testPtrInt(128000), PerRequestPrice: testPtrFloat64(0.05)},
			{MinTokens: 128000, MaxTokens: nil, PerRequestPrice: testPtrFloat64(0.10)},
		},
	}

	// totalContextTokens = 128000 exactly:
	// FindMatchingInterval checks: totalTokens > MinTokens && totalTokens <= MaxTokens
	// For first interval: 128000 > 0 (true) && 128000 <= 128000 (true) → matches first interval
	price := r.GetRequestTierPriceByContext(resolved, 128000)
	require.InDelta(t, 0.05, price, 1e-12)

	// totalContextTokens = 128001 should match second interval
	// For first interval: 128001 > 0 (true) && 128001 <= 128000 (false) → no match
	// For second interval: 128001 > 128000 (true) && MaxTokens == nil → matches
	price2 := r.GetRequestTierPriceByContext(resolved, 128001)
	require.InDelta(t, 0.10, price2, 1e-12)
}

// ===========================================================================
// 9. ImageOutputPriceExplicit tests（注册表图片输出价）
// ===========================================================================

func TestResolveRegistry_ImageOutputPriceExplicit(t *testing.T) {
	cases := []struct {
		name         string
		image        *float64
		wantExplicit bool
		wantPrice    float64
	}{
		{"unset is not explicit", nil, false, 0},
		{"explicit zero", testPtrFloat64(0), true, 0},
		{"explicit price", testPtrFloat64(50e-6), true, 50e-6},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			repo := &mockChannelRepository{
				getModelPriceFn: func(_ context.Context, modelID string, _ *int64) (*domain.ModelPriceRow, error) {
					return &domain.ModelPriceRow{
						ModelID: "claude-sonnet-4", Currency: "USD", FxMode: domain.PricingFxModeManual,
						InputPrice: testPtrFloat64(3e-6), OutputPrice: testPtrFloat64(15e-6),
						ImageOutputPrice: tc.image,
					}, nil
				},
			}
			cs := NewChannelService(repo)
			r := NewModelPricingResolver(cs, newTestBillingServiceForResolver())
			resolved := r.Resolve(context.Background(), PricingInput{
				Model: "claude-sonnet-4", GroupID: groupIDPtr(),
			})
			require.NotNil(t, resolved.BasePricing)
			require.Equal(t, tc.wantExplicit, resolved.BasePricing.ImageOutputPriceExplicit)
			require.InDelta(t, tc.wantPrice, resolved.BasePricing.ImageOutputPricePerToken, 1e-12)
		})
	}
}

func TestIntervalToModelPricingPreservesImageOutputExplicit(t *testing.T) {
	base := &ModelPricing{
		InputPricePerToken:       3e-6,
		OutputPricePerToken:      15e-6,
		ImageOutputPricePerToken: 50e-6,
		ImageOutputPriceExplicit: true,
	}
	iv := &PricingInterval{
		MinTokens: 0, MaxTokens: testPtrInt(100000),
		InputPrice: testPtrFloat64(4e-6), OutputPrice: testPtrFloat64(20e-6),
	}
	got := intervalToModelPricing(iv, base, false)
	require.True(t, got.ImageOutputPriceExplicit)
	require.InDelta(t, 50e-6, got.ImageOutputPricePerToken, 1e-12)
	require.InDelta(t, 4e-6, got.InputPricePerToken, 1e-12)
	require.InDelta(t, 20e-6, got.OutputPricePerToken, 1e-12)
}
