//go:build unit

package service

import (
	"testing"

	"github.com/Wei-Shaw/sub2api/internal/domain"
	"github.com/stretchr/testify/require"
)

// 锁定 TypeSafe Jev 的计费口径（openspec: add-typesafe-jev-platform）：
// 仅 input token 计价（$42/Btok = 4.2e-8 USD/token），output token 免费。

const typesafeInputPricePerToken = 4.2e-8 // $42 / 1e9

func newTypesafeBillingService() *BillingService {
	ps := NewPricingService(nil, nil)
	ps.pricingData["jev-1.13.0"] = &LiteLLMModelPricing{
		Currency:          "USD",
		InputCostPerToken: typesafeInputPricePerToken,
		// output 价缺省为 0：TypeSafe 的 output token 免费。
	}
	ps.pricingData["jev-1.14.0"] = &LiteLLMModelPricing{
		Currency:          "USD",
		InputCostPerToken: typesafeInputPricePerToken,
	}
	return NewBillingService(nil, ps)
}

func TestTypesafeJevBilling_InputOnly(t *testing.T) {
	svc := newTypesafeBillingService()

	cost, err := svc.CalculateCost("jev-1.13.0", UsageTokens{
		InputTokens:  1000,
		OutputTokens: 500,
	}, 1.0)
	require.NoError(t, err)

	// 1000 × 4.2e-8 = 4.2e-5 USD
	require.InDelta(t, 1000*typesafeInputPricePerToken, cost.InputCost, 1e-15)
	require.InDelta(t, 0, cost.OutputCost, 1e-15, "output token 免费")
	require.InDelta(t, 1000*typesafeInputPricePerToken, cost.TotalCost, 1e-15)
}

func TestTypesafeJevBilling_OutputTokensAreFree(t *testing.T) {
	svc := newTypesafeBillingService()

	// 同样的 input，output 从 0 涨到 100 万，费用不变。
	small, err := svc.CalculateCost("jev-1.14.0", UsageTokens{InputTokens: 2000, OutputTokens: 0}, 1.0)
	require.NoError(t, err)
	large, err := svc.CalculateCost("jev-1.14.0", UsageTokens{InputTokens: 2000, OutputTokens: 1_000_000}, 1.0)
	require.NoError(t, err)

	require.InDelta(t, small.TotalCost, large.TotalCost, 1e-15,
		"output token 不应产生任何费用")
}

func TestTypesafeJevBilling_MatchesPublishedRate(t *testing.T) {
	svc := newTypesafeBillingService()

	// $42 per Btok：10 亿 input token = $42。
	cost, err := svc.CalculateCost("jev-1.13.0", UsageTokens{InputTokens: 1_000_000_000}, 1.0)
	require.NoError(t, err)
	require.InDelta(t, 42.0, cost.TotalCost, 1e-6, "10 亿 token 应恰好 $42")

	// $0.042 per Mtok：100 万 input token = $0.042。
	cost, err = svc.CalculateCost("jev-1.13.0", UsageTokens{InputTokens: 1_000_000}, 1.0)
	require.NoError(t, err)
	require.InDelta(t, 0.042, cost.TotalCost, 1e-9)
}

func TestTypesafeJevBilling_UnknownModelFailsClosed(t *testing.T) {
	svc := newTypesafeBillingService()

	_, err := svc.CalculateCost("jev-9.99.0", UsageTokens{InputTokens: 1000}, 1.0)
	require.Error(t, err, "注册表无定价行必须 fail-closed，不能按 0 元计费")
	require.Contains(t, err.Error(), "pricing not found")
}

func TestTypesafeJevBilling_RateMultiplierApplies(t *testing.T) {
	svc := newTypesafeBillingService()

	base, err := svc.CalculateCost("jev-1.13.0", UsageTokens{InputTokens: 100_000}, 1.0)
	require.NoError(t, err)
	doubled, err := svc.CalculateCost("jev-1.13.0", UsageTokens{InputTokens: 100_000}, 2.0)
	require.NoError(t, err)

	require.InDelta(t, base.TotalCost, doubled.TotalCost, 1e-15, "TotalCost 是成本，不受倍率影响")
	require.InDelta(t, base.ActualCost*2, doubled.ActualCost, 1e-15, "ActualCost 按倍率放大")
}

// 平台常量与注册表平台值必须一致（迁移 221 用的是 'typesafe'）。
func TestTypesafePlatformConstant(t *testing.T) {
	require.Equal(t, "typesafe", domain.PlatformTypesafe)
	require.Equal(t, domain.PlatformTypesafe, PlatformTypesafe)
}
