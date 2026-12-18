//go:build unit

package service

import (
	"context"
	"testing"

	"github.com/Wei-Shaw/sub2api/internal/domain"
	"github.com/stretchr/testify/require"
)

func TestParseContextTiers(t *testing.T) {
	t.Run("empty and null are treated as unconfigured", func(t *testing.T) {
		for _, raw := range [][]byte{nil, []byte(""), []byte("[]"), []byte(" null ")} {
			tiers, err := parseContextTiers(raw)
			require.NoError(t, err)
			require.Empty(t, tiers)
		}
	})

	t.Run("valid tiers parse in order", func(t *testing.T) {
		raw := []byte(`[{"min":0,"max":100000,"multiplier":1.0},{"min":100000,"max":null,"multiplier":5.0}]`)
		tiers, err := parseContextTiers(raw)
		require.NoError(t, err)
		require.Len(t, tiers, 2)
		require.Equal(t, 0, tiers[0].MinTokens)
		require.NotNil(t, tiers[0].MaxTokens)
		require.Equal(t, 100000, *tiers[0].MaxTokens)
		require.Equal(t, 1.0, tiers[0].Multiplier)
		require.Equal(t, 100000, tiers[1].MinTokens)
		require.Nil(t, tiers[1].MaxTokens)
		require.Equal(t, 5.0, tiers[1].Multiplier)
	})

	t.Run("invalid entries reject whole list", func(t *testing.T) {
		for _, raw := range []string{
			`[{"min":-1,"max":null,"multiplier":2}]`,
			`[{"min":0,"max":100,"multiplier":0}]`,
			`[{"min":0,"max":100,"multiplier":-2}]`,
			`[{"min":100,"max":100,"multiplier":2}]`,
			`[{"min":0,"max":100}]`,
			`not-json`,
		} {
			_, err := parseContextTiers([]byte(raw))
			require.Error(t, err, raw)
		}
	})
}

func TestRegistrySellPriceAttachesContextTiers(t *testing.T) {
	row := &domain.ModelPriceRow{
		ModelID:      "claude-haiku-5-5",
		Currency:     "USD",
		FxMode:       domain.PricingFxModeManual,
		InputPrice:   regF64(1e-7),
		OutputPrice:  regF64(5e-7),
		ContextTiers: []byte(`[{"min":0,"max":100000,"multiplier":1.0},{"min":100000,"max":null,"multiplier":5.0}]`),
	}
	pricing, err := registrySellPrice(row)
	require.NoError(t, err)
	require.Len(t, pricing.ContextTiers, 2)
	require.Equal(t, 5.0, pricing.ContextTiers[1].Multiplier)
}

func TestComputeTokenBreakdownAppliesExplicitContextTierToAllBuckets(t *testing.T) {
	svc := &BillingService{}
	base := &ModelPricing{
		InputPricePerToken:         1e-6,
		OutputPricePerToken:        5e-6,
		CacheReadPricePerToken:     0.1e-6,
		CacheCreationPricePerToken: 1.25e-6,
		CacheCreationPriceExplicit: true,
		ContextTiers: []PricingContextTier{
			{MinTokens: 0, MaxTokens: ctIntPtr(100000), Multiplier: 1.0},
			{MinTokens: 100000, MaxTokens: nil, Multiplier: 5.0},
		},
	}

	// 刚好 100000 输入 token：第一档 (min,max] 包含 100000，倍率 1。
	atBoundary := svc.computeTokenBreakdown(base, UsageTokens{InputTokens: 100000, OutputTokens: 1000}, 1, "", true)
	require.InDelta(t, 100000*1e-6+1000*5e-6, atBoundary.TotalCost, 1e-12)

	// 超过 100000：整单所有 token 桶乘 5。
	over := svc.computeTokenBreakdown(base, UsageTokens{
		InputTokens: 100001, OutputTokens: 1000, CacheReadTokens: 2000, CacheCreationTokens: 300,
	}, 1, "", true)
	expected := (float64(100001)*1e-6 + float64(1000)*5e-6 + float64(2000)*0.1e-6 + float64(300)*1.25e-6) * 5
	require.InDelta(t, expected, over.TotalCost, 1e-10)
	require.InDelta(t, expected, over.InputCost+over.OutputCost+over.CacheReadCost+over.CacheCreationCost, 1e-10)
}

func TestContextTiersDoNotStackWithLegacyFamilyLongContext(t *testing.T) {
	svc := &BillingService{}
	// gpt-6-luna-decision 归一化后属于 GPT-6 家族（内置 272K ×2 输入 / ×1.5 输出）。
	// 显式 context_tiers 配置了大于 272K 的 ×2，整单统一 ×2，不能再叠家族倍率。
	base := &ModelPricing{
		InputPricePerToken:         1e-7,
		OutputPricePerToken:        5e-6,
		CacheCreationPricePerToken: 1.25e-7,
		CacheReadPricePerToken:     1e-8,
		ContextTiers: []PricingContextTier{
			{MinTokens: 0, MaxTokens: ctIntPtr(272000), Multiplier: 1.0},
			{MinTokens: 272000, MaxTokens: nil, Multiplier: 2.0},
		},
	}
	cost, err := svc.CalculateCostUnified(CostInput{
		Ctx: context.Background(), Model: "gpt-6-luna-decision",
		Tokens:         UsageTokens{InputTokens: 300000, OutputTokens: 1000},
		RateMultiplier: 1, Resolver: NewModelPricingResolver(nil, svc),
		Resolved: &ResolvedPricing{Mode: BillingModeToken, BasePricing: base},
	})
	require.NoError(t, err)
	// 若与家族倍率叠加，输出会变成 ×2(家族输出1.5 × 显式2?) 等错误值；这里断言整单只乘 2。
	require.InDelta(t, (300000*1e-7+1000*5e-6)*2, cost.TotalCost, 1e-10)
}

func TestContextTiersRespectLongContextSwitch(t *testing.T) {
	svc := &BillingService{}
	disabled := false
	base := &ModelPricing{
		InputPricePerToken: 1e-6,
		ContextTiers: []PricingContextTier{
			{MinTokens: 100000, MaxTokens: nil, Multiplier: 5.0},
		},
	}
	cost, err := svc.CalculateCostUnified(CostInput{
		Ctx: context.Background(), Model: "claude-haiku-5-5",
		Tokens: UsageTokens{InputTokens: 200000}, RateMultiplier: 1,
		Resolver: NewModelPricingResolver(nil, svc), LongContextBillingEnabled: &disabled,
		Resolved: &ResolvedPricing{Mode: BillingModeToken, BasePricing: base},
	})
	require.NoError(t, err)
	require.InDelta(t, 200000*1e-6, cost.TotalCost, 1e-12)

	enabled := true
	base2 := *base
	cost, err = svc.CalculateCostUnified(CostInput{
		Ctx: context.Background(), Model: "claude-haiku-5-5",
		Tokens: UsageTokens{InputTokens: 200000}, RateMultiplier: 1,
		Resolver: NewModelPricingResolver(nil, svc), LongContextBillingEnabled: &enabled,
		Resolved: &ResolvedPricing{Mode: BillingModeToken, BasePricing: &base2},
	})
	require.NoError(t, err)
	require.InDelta(t, 200000*1e-6*5, cost.TotalCost, 1e-12)
}

func ctIntPtr(v int) *int { return &v }
