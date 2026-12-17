//go:build unit

package service

import (
	"encoding/json"
	"testing"

	"github.com/Wei-Shaw/sub2api/internal/domain"
	"github.com/stretchr/testify/require"
)

func TestBuildPricingEconomicsFxAutoCalculatesPurchaseAndGrossProfit(t *testing.T) {
	groupID := int64(49)
	row := &domain.ModelPriceRow{
		ID: 12, Version: 3, Currency: "CNY", FxMode: domain.PricingFxModeAuto,
		CostID: int64Pointer(8), FxRate: float64Pointer(7), MarkupPct: 0,
	}
	costBasis := &domain.PriceCost{
		ID: 8, Currency: domain.PricingCurrencyUSD,
		InputPerMTok: 0.8, CachedPerMTok: 0.08, OutputPerMTok: 1.2, CacheWritePerMTok: 0.8,
	}
	resolved := &ResolvedPricing{
		Mode: BillingModeToken, Currency: domain.PricingCurrencyCNY,
		Source: PricingSourceRegistry, registryPrice: row, priceCost: costBasis,
	}
	input := CostInput{Model: "hinoki-offensive", GroupID: &groupID, RateMultiplier: 1.5, Tokens: UsageTokens{
		InputTokens: 1000000, CacheReadTokens: 1000000, OutputTokens: 1000000, CacheCreationTokens: 1000000,
	}}
	breakdown := &CostBreakdown{PricingCurrency: domain.PricingCurrencyCNY, TotalCost: 31.5, ActualCost: 47.25, BillingMode: "token"}

	economics := BuildPricingEconomics(resolved, input, breakdown, costBasis)
	require.NotNil(t, economics)
	require.NotNil(t, economics.SalesCost)
	require.InDelta(t, 31.5, *economics.SalesCost, 1e-12)
	require.NotNil(t, economics.PurchaseCost)
	// (0.8 + 0.08 + 1.2 + 0.8) USD = 2.88 USD (cost currency stays USD)
	require.InDelta(t, 2.88, *economics.PurchaseCost, 1e-12)
	require.NotNil(t, economics.PurchaseCurrency)
	require.Equal(t, "USD", *economics.PurchaseCurrency)
	require.NotNil(t, economics.PurchaseFxRate)
	require.InDelta(t, 7.0, *economics.PurchaseFxRate, 1e-12)
	require.NotNil(t, economics.GrossProfit)
	// actual 47.25 CNY - cost 2.88 USD × 7 = 27.09 CNY
	require.InDelta(t, 27.09, *economics.GrossProfit, 1e-12)

	var snapshot map[string]any
	require.NoError(t, json.Unmarshal(economics.Snapshot, &snapshot))
	require.Equal(t, "registry", snapshot["source"])
	require.Equal(t, "fx_auto", snapshot["fx_mode"])
}

func TestBuildPricingEconomicsLeavesPurchaseUnknownWithoutCostBasis(t *testing.T) {
	groupID := int64(4)
	row := &domain.ModelPriceRow{ID: 2, Version: 1, Currency: "USD", FxMode: domain.PricingFxModeManual}
	resolved := &ResolvedPricing{
		Mode: BillingModeToken, Currency: domain.PricingCurrencyUSD,
		Source: PricingSourceRegistry, registryPrice: row,
	}
	input := CostInput{Model: "gpt-6.3-astra", GroupID: &groupID, RateMultiplier: 0.2, Tokens: UsageTokens{InputTokens: 10, OutputTokens: 5}}
	breakdown := &CostBreakdown{PricingCurrency: domain.PricingCurrencyUSD, TotalCost: 0.0002, ActualCost: 0.00004, BillingMode: "token"}

	economics := BuildPricingEconomics(resolved, input, breakdown, nil)
	require.NotNil(t, economics)
	require.NotNil(t, economics.SalesCost)
	require.Nil(t, economics.PurchaseCost, "缺成本基时不得伪装成 0 成本")
	require.Nil(t, economics.GrossProfit)
	require.NotEmpty(t, economics.Snapshot)
}

func int64Pointer(v int64) *int64       { return &v }
func float64Pointer(v float64) *float64 { return &v }
