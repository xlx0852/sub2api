package service

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/Wei-Shaw/sub2api/internal/config"
	"github.com/stretchr/testify/require"
)

// newPricingServiceFromMirror 装载仓库内的定价镜像，走与生产相同的解析路径。
func newPricingServiceFromMirror(t *testing.T) *BillingService {
	t.Helper()
	data, err := os.ReadFile(filepath.Join("..", "..", "resources", "model-pricing", "model_prices_and_context_window.json"))
	require.NoError(t, err)

	pricingSvc := &PricingService{}
	pricingData, err := pricingSvc.parsePricingData(data)
	require.NoError(t, err)
	pricingSvc.pricingData = pricingData
	return NewBillingService(&config.Config{}, pricingSvc)
}

// 2026-11-17 上架的 GPT-6.2 系与 2026-10-26 上架的 GPT-6.1 Terra，官方价
// （USD per MTok，短上下文）：astra 8/0.4/10/40、sol 2/0.1/2.5/10、terra 1/0.05/1.25/5。
// Fast 档一律 2 倍，>272K 整单 input×2 / output×1.5。
func TestDefaultPricingIncludesOfficialGPT62AndTerraRates(t *testing.T) {
	billingSvc := newPricingServiceFromMirror(t)

	cases := []struct {
		model             string
		input             float64
		cacheRead         float64
		cacheWrite        float64
		output            float64
		inputPriority     float64
		cacheReadPriority float64
		cacheWritePrior   float64
		outputPriority    float64
	}{
		{"gpt-6.2-astra", 8e-6, 4e-7, 1e-5, 4e-5, 16e-6, 8e-7, 2e-5, 8e-5},
		{"gpt-6.2-sol", 2e-6, 1e-7, 2.5e-6, 1e-5, 4e-6, 2e-7, 5e-6, 2e-5},
		{"gpt-6.1-terra", 1e-6, 5e-8, 1.25e-6, 5e-6, 2e-6, 1e-7, 2.5e-6, 1e-5},
	}

	for _, c := range cases {
		t.Run(c.model, func(t *testing.T) {
			pricing, err := billingSvc.GetModelPricing(c.model)
			require.NoError(t, err)
			require.NotNil(t, pricing)

			require.InDelta(t, c.input, pricing.InputPricePerToken, 1e-12)
			require.InDelta(t, c.cacheRead, pricing.CacheReadPricePerToken, 1e-12)
			require.InDelta(t, c.cacheWrite, pricing.CacheCreationPricePerToken, 1e-12)
			require.InDelta(t, c.output, pricing.OutputPricePerToken, 1e-12)

			require.InDelta(t, c.inputPriority, pricing.InputPricePerTokenPriority, 1e-12)
			require.InDelta(t, c.cacheReadPriority, pricing.CacheReadPricePerTokenPriority, 1e-12)
			require.InDelta(t, c.cacheWritePrior, pricing.CacheCreationPricePerTokenPriority, 1e-12)
			require.InDelta(t, c.outputPriority, pricing.OutputPricePerTokenPriority, 1e-12)

			require.Equal(t, 272000, pricing.LongContextInputThreshold)
			require.InDelta(t, 2.0, pricing.LongContextInputMultiplier, 1e-12)
			require.InDelta(t, 1.5, pricing.LongContextOutputMultiplier, 1e-12)
		})
	}
}

// 新条目必须各自命中，不能串到兄弟模型：旧 gpt-6-sol 的缓存读是输入价 10%，
// 6.2/6.1 是 5%；terra 整档价格又完全不同。
func TestGPT62AndTerraDoNotInheritSiblingRates(t *testing.T) {
	billingSvc := newPricingServiceFromMirror(t)

	sol6, err := billingSvc.GetModelPricing("gpt-6-sol")
	require.NoError(t, err)
	require.InDelta(t, 2e-7, sol6.CacheReadPricePerToken, 1e-12)

	sol62, err := billingSvc.GetModelPricing("gpt-6.2-sol")
	require.NoError(t, err)
	require.InDelta(t, 1e-7, sol62.CacheReadPricePerToken, 1e-12)
	require.NotEqual(t, sol6.CacheReadPricePerToken, sol62.CacheReadPricePerToken)

	astra62, err := billingSvc.GetModelPricing("gpt-6.2-astra")
	require.NoError(t, err)
	astra6, err := billingSvc.GetModelPricing("gpt-6-astra")
	require.NoError(t, err)
	require.InDelta(t, 8e-6, astra62.InputPricePerToken, 1e-12)
	require.InDelta(t, 10e-6, astra6.InputPricePerToken, 1e-12)
}

// resolveViaBillingCandidates 复现生产计费路径（calculateUsageBillingCost）：
// 先由 usageBillingModelCandidates 展开「原始名 + 折叠名」，再逐个尝试定价查询。
func resolveViaBillingCandidates(t *testing.T, billingSvc *BillingService, model string) *ModelPricing {
	t.Helper()
	var lastErr error
	for _, candidate := range usageBillingModelCandidates(model) {
		pricing, err := billingSvc.GetModelPricing(candidate)
		if err == nil && pricing != nil {
			return pricing
		}
		lastErr = err
	}
	t.Fatalf("no billing candidate resolved for %s: %v", model, lastErr)
	return nil
}

// 变体（effort / 日期后缀）必须解析到自身条目，而不是落到家族兜底。
func TestGPT62VariantResolvesToItsOwnEntry(t *testing.T) {
	billingSvc := newPricingServiceFromMirror(t)

	variant := resolveViaBillingCandidates(t, billingSvc, "gpt-6.2-sol-high")
	require.InDelta(t, 2e-6, variant.InputPricePerToken, 1e-12)
	require.InDelta(t, 1e-7, variant.CacheReadPricePerToken, 1e-12)

	dated := resolveViaBillingCandidates(t, billingSvc, "gpt-6.1-terra-2026-10-26")
	require.InDelta(t, 1e-6, dated.InputPricePerToken, 1e-12)
	require.InDelta(t, 5e-6, dated.OutputPricePerToken, 1e-12)

	// 兄弟模型的同名变体不能互相串价。
	astraVariant := resolveViaBillingCandidates(t, billingSvc, "gpt-6.2-astra-xhigh")
	require.InDelta(t, 8e-6, astraVariant.InputPricePerToken, 1e-12)
}

// 长上下文整单倍数：272000 不触发，272001 触发，输入与输出分别应用 2x / 1.5x。
func TestGPT62LongContextTierBoundary(t *testing.T) {
	billingSvc := newPricingServiceFromMirror(t)

	// 50 万输入 / 10 万输出：全部超过 272K，整单按 2x / 1.5x。
	tokens := UsageTokens{InputTokens: 500000, OutputTokens: 100000}
	cost, err := billingSvc.CalculateCost("gpt-6.2-sol", tokens, 1.0)
	require.NoError(t, err)

	// 2.00 * 2 = 4.00 USD per MTok * 0.5M = 2.00 USD
	require.InDelta(t, 2.0, cost.InputCost, 1e-6)
	// 10.00 * 1.5 = 15.00 USD per MTok * 0.1M = 1.50 USD
	require.InDelta(t, 1.5, cost.OutputCost, 1e-6)

	// 恰好等于阈值：不触发。
	atThreshold := UsageTokens{InputTokens: 272000, OutputTokens: 0}
	cost, err = billingSvc.CalculateCost("gpt-6.2-sol", atThreshold, 1.0)
	require.NoError(t, err)
	require.InDelta(t, 272000*2e-6, cost.InputCost, 1e-6)

	// 超出一个 token：整单触发。
	overThreshold := UsageTokens{InputTokens: 272001, OutputTokens: 0}
	cost, err = billingSvc.CalculateCost("gpt-6.2-sol", overThreshold, 1.0)
	require.NoError(t, err)
	require.InDelta(t, 272001*2e-6*2.0, cost.InputCost, 1e-4)
}

// GPT-6 全代都应命中长上下文策略；这是本次有意引入的计费行为变化。
func TestGPT6FamilyAllUseLongContextTier(t *testing.T) {
	billingSvc := newPricingServiceFromMirror(t)

	for _, model := range []string{
		"gpt-6-astra", "gpt-6-sol", "gpt-6.1-sol", "gpt-6-luna",
		"gpt-6.2-astra", "gpt-6.2-sol", "gpt-6.1-terra",
	} {
		pricing, err := billingSvc.GetModelPricing(model)
		require.NoErrorf(t, err, "%s pricing", model)
		require.NotNil(t, pricing)
		require.Equalf(t, 272000, pricing.LongContextInputThreshold, "%s threshold", model)
		require.InDeltaf(t, 2.0, pricing.LongContextInputMultiplier, 1e-12, "%s input multiplier", model)
		require.InDeltaf(t, 1.5, pricing.LongContextOutputMultiplier, 1e-12, "%s output multiplier", model)
	}
}
