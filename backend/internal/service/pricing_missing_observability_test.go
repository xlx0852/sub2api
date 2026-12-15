//go:build unit

package service

import (
	"errors"
	"fmt"
	"testing"

	"github.com/stretchr/testify/require"
)

// 2026-12 的 gemini-4-neon 漏扣（267 次 / ~$129）之所以两天无人发现，是因为
// Gateway 计费路径在缺价时只打印 LegacyPrintf("Calculate cost failed")，不带模型名。
// 现在缺价会单独计数并打带 model/account 的结构化日志；本测试锁住判定边界，
// 避免把普通的成本计算错误也算成"缺定价"。
func TestIsUsagePricingUnavailableErrorBoundary(t *testing.T) {
	cases := []struct {
		name string
		err  error
		want bool
	}{
		{"nil", nil, false},
		{"sentinel", ErrModelPricingUnavailable, true},
		{"wrapped sentinel", fmt.Errorf("calculate cost: %w", ErrModelPricingUnavailable), true},
		{"no pricing available", errors.New("no pricing available for model: gemini-4-neon"), true},
		{"pricing not found", errors.New("pricing not found for model: gemini-4-neon"), true},
		{"uppercase", errors.New("No Pricing Available"), true},
		{"unrelated cost error", errors.New("fx rate missing"), false},
		{"empty", errors.New(""), false},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			require.Equal(t, tc.want, isUsagePricingUnavailableError(tc.err))
		})
	}
}

// 计数是只增的累计值，供 ops 按斜率告警；这里只验证读写一致。
func TestGatewayPricingMissingZeroCostStats(t *testing.T) {
	before := GatewayPricingMissingZeroCostStats()
	gatewayPricingMissingZeroCostTotal.Add(1)
	require.Equal(t, before+1, GatewayPricingMissingZeroCostStats())
	gatewayPricingMissingZeroCostTotal.Add(-1)
	require.Equal(t, before, GatewayPricingMissingZeroCostStats())
}
