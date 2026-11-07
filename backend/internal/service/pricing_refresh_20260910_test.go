//go:build unit

package service

import (
	"testing"

	"github.com/stretchr/testify/require"
)

// 2026-09-10 定价刷新回归：DeepSeek V4.1 Flash 家族按官方 CNY 峰值价计费。
// 谷时折扣已迁到 price_modifiers（vendor_time），由 TestDeepSeekOffPeakLivesInPriceModifiers 覆盖。
func TestDeepSeekV41FlashBillingPeakAndOffPeak(t *testing.T) {
	for _, model := range []string{"deepseek-flash", "deepseek-v4.1-flash", "deepseek-v4-flash", "deepseek-v4-flash-vision-exp"} {
		t.Run(model, func(t *testing.T) {
			svc := newTestBillingService()
			usage := UsageTokens{InputTokens: 1000000, OutputTokens: 1000000, CacheReadTokens: 1000000}
			peak, err := svc.CalculateCost(model, usage, 1)
			require.NoError(t, err)
			require.Equal(t, "CNY", string(peak.PricingCurrency))
			require.InDelta(t, 2, peak.InputCost, 1e-9)
			require.InDelta(t, 8, peak.OutputCost, 1e-9)
			require.InDelta(t, .04, peak.CacheReadCost, 1e-9)
		})
	}
}
