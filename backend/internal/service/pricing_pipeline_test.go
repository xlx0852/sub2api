//go:build unit

package service

import (
	"context"
	"testing"
	"time"

	"github.com/Wei-Shaw/sub2api/internal/domain"
	"github.com/stretchr/testify/require"
)

func TestNormalizePricingFxMode(t *testing.T) {
	require.Equal(t, FxModeManual, NormalizePricingFxMode("fx_auto"), "已退役的 fx_auto 必须降级为 manual")
	require.Equal(t, FxModeCnyNative, NormalizePricingFxMode("CNY_NATIVE"))
	require.Equal(t, FxModeManual, NormalizePricingFxMode(""))
	require.Equal(t, FxModeManual, NormalizePricingFxMode("whatever"), "未知值必须降级为不换汇")
}

func TestApplyPriceModifiersTierAndGroupOrder(t *testing.T) {
	base := &ModelPricing{InputPricePerToken: 10e-6, OutputPricePerToken: 30e-6}
	mods := []PriceModifier{
		{ID: 10, Scope: ModifierScopeRequestTier, Target: "*", Kind: "tier", TierValue: "flex", Multiplier: 0.5, Enabled: true},
		{ID: 20, Scope: ModifierScopeGroupTime, Target: "49", Kind: "window", Multiplier: 2, Enabled: true},
	}
	ctx := ModifierContext{Model: "hinoki-offensive", GroupID: 49, ServiceTier: "flex"}

	out, applied := ApplyPriceModifiers(base, mods, ctx)
	// 10 × 0.5（flex）× 2（group_time）= 10
	require.InDelta(t, 10e-6, out.InputPricePerToken, 1e-15)
	require.Len(t, applied, 2)
	require.EqualValues(t, 10, applied[0].ID)
	require.EqualValues(t, 20, applied[1].ID)
}

// DeepSeek 官方峰谷：工作日 01:00-04:00 / 06:00-10:00 UTC 为峰，其余时间（含周末）半价。
func deepSeekOffPeakModifier() PriceModifier {
	return PriceModifier{
		ID:          1,
		Scope:       ModifierScopeVendorTime,
		Target:      "deepseek-v4*",
		Kind:        "window",
		WhenMode:    "outside",
		WindowStart: "01:00",
		WindowEnd:   "04:00",
		TZ:          "UTC",
		Weekdays:    []int{1, 2, 3, 4, 5},
		Multiplier:  0.5,
		Enabled:     true,
	}
}

func TestApplyPriceModifiersVendorOffPeak(t *testing.T) {
	base := &ModelPricing{InputPricePerToken: 2e-6, OutputPricePerToken: 8e-6, CacheReadPricePerToken: 0.04e-6}
	mods := []PriceModifier{deepSeekOffPeakModifier()}

	// 2026-11-05 是周四；02:00 UTC 落在峰时窗口内 → outside 不命中。
	peak := time.Date(2026, time.November, 5, 2, 0, 0, 0, time.UTC)
	out, applied := ApplyPriceModifiers(base, mods, ModifierContext{Model: "deepseek-v4.1-flash", Now: peak})
	require.InDelta(t, 2e-6, out.InputPricePerToken, 1e-15)
	require.Empty(t, applied)

	// 04:30 UTC 在窗口外 → 半价。
	offPeak := time.Date(2026, time.November, 5, 4, 30, 0, 0, time.UTC)
	out, applied = ApplyPriceModifiers(base, mods, ModifierContext{Model: "deepseek-v4.1-flash", Now: offPeak})
	require.InDelta(t, 1e-6, out.InputPricePerToken, 1e-15)
	require.InDelta(t, 4e-6, out.OutputPricePerToken, 1e-15)
	require.InDelta(t, 0.02e-6, out.CacheReadPricePerToken, 1e-15)
	require.Len(t, applied, 1)
	require.EqualValues(t, 1, applied[0].ID)

	// 周六 02:00 UTC 虽然落在时间窗内，但官方周末无峰时 → 半价。
	saturday := time.Date(2026, time.November, 7, 2, 0, 0, 0, time.UTC)
	out, _ = ApplyPriceModifiers(base, mods, ModifierContext{Model: "deepseek-v4.1-flash", Now: saturday})
	require.InDelta(t, 1e-6, out.InputPricePerToken, 1e-15)
}

func TestApplyPriceModifiersDisabledAndNonMatching(t *testing.T) {
	base := &ModelPricing{InputPricePerToken: 2e-6, OutputPricePerToken: 8e-6}
	mod := deepSeekOffPeakModifier()
	mod.Enabled = false
	offPeak := time.Date(2026, time.November, 5, 4, 30, 0, 0, time.UTC)
	out, applied := ApplyPriceModifiers(base, []PriceModifier{mod}, ModifierContext{Model: "deepseek-v4.1-flash", Now: offPeak})
	require.InDelta(t, 2e-6, out.InputPricePerToken, 1e-15)
	require.Empty(t, applied)

	// 关闭峰谷后任何时刻都是平价。
	mod.Enabled = true
	mod.Multiplier = 1
	out, _ = ApplyPriceModifiers(base, []PriceModifier{mod}, ModifierContext{Model: "deepseek-v4.1-flash", Now: offPeak})
	require.InDelta(t, 2e-6, out.InputPricePerToken, 1e-15)

	// 模型不匹配 → 不生效。
	out, _ = ApplyPriceModifiers(base, []PriceModifier{deepSeekOffPeakModifier()}, ModifierContext{Model: "glm-5.3", Now: offPeak})
	require.InDelta(t, 2e-6, out.InputPricePerToken, 1e-15)
}

// 空 modifiers 时价格原样返回，且不报错。
func TestApplyPriceModifiersNoModifiers(t *testing.T) {
	base := &ModelPricing{InputPricePerToken: 2e-6, OutputPricePerToken: 8e-6}
	out, applied := ApplyPriceModifiers(base, nil, ModifierContext{Model: "m", Now: time.Now()})
	require.Same(t, base, out)
	require.Empty(t, applied)
}

func TestApplyPriceModifiersCrossMidnightWindow(t *testing.T) {
	mod := PriceModifier{
		ID: 5, Scope: ModifierScopeVendorTime, Target: "night-model", Kind: "window",
		WhenMode: "inside", WindowStart: "22:00", WindowEnd: "02:00", TZ: "UTC", Multiplier: 0.8, Enabled: true,
	}
	base := &ModelPricing{InputPricePerToken: 10e-6}
	inside := time.Date(2026, time.November, 5, 23, 0, 0, 0, time.UTC)
	out, _ := ApplyPriceModifiers(base, []PriceModifier{mod}, ModifierContext{Model: "night-model", Now: inside})
	require.InDelta(t, 8e-6, out.InputPricePerToken, 1e-15)

	outside := time.Date(2026, time.November, 5, 12, 0, 0, 0, time.UTC)
	out, _ = ApplyPriceModifiers(base, []PriceModifier{mod}, ModifierContext{Model: "night-model", Now: outside})
	require.InDelta(t, 10e-6, out.InputPricePerToken, 1e-15)
}


// DeepSeek 官方峰谷的正式配置是"两条峰时窗口 + 一条兜底"，必须首个命中生效，
// 否则 0.5 会被两条窗口各乘一次变成 0.25。
func TestApplyPriceModifiersDeepSeekSeedShape(t *testing.T) {
	peakWindows := []PriceModifier{
		{
			ID: 1, Scope: ModifierScopeVendorTime, Target: "deepseek-v4*", Kind: "window",
			WhenMode: "inside", WindowStart: "01:00", WindowEnd: "04:00", TZ: "UTC",
			Weekdays: []int{1, 2, 3, 4, 5}, Multiplier: 1.0, Enabled: true, Priority: 10,
		},
		{
			ID: 2, Scope: ModifierScopeVendorTime, Target: "deepseek-v4*", Kind: "window",
			WhenMode: "inside", WindowStart: "06:00", WindowEnd: "10:00", TZ: "UTC",
			Weekdays: []int{1, 2, 3, 4, 5}, Multiplier: 1.0, Enabled: true, Priority: 10,
		},
		{
			ID: 3, Scope: ModifierScopeVendorTime, Target: "deepseek-v4*", Kind: "window",
			WhenMode: "inside", Multiplier: 0.5, Enabled: true, Priority: 100,
		},
	}
	base := &ModelPricing{InputPricePerToken: 2e-6, OutputPricePerToken: 8e-6}

	cases := []struct {
		name string
		now  time.Time
		want float64
	}{
		{"峰时 02:00 UTC 周四", time.Date(2026, time.November, 5, 2, 0, 0, 0, time.UTC), 2e-6},
		{"峰时 07:00 UTC 周四", time.Date(2026, time.November, 5, 7, 0, 0, 0, time.UTC), 2e-6},
		{"谷时 04:30 UTC 周四", time.Date(2026, time.November, 5, 4, 30, 0, 0, time.UTC), 1e-6},
		{"周六 02:00 UTC 无峰时", time.Date(2026, time.November, 7, 2, 0, 0, 0, time.UTC), 1e-6},
	}
	for _, tc := range cases {
		out, applied := ApplyPriceModifiers(base, peakWindows, ModifierContext{Model: "deepseek-v4.1-flash", Now: tc.now})
		require.InDelta(t, tc.want, out.InputPricePerToken, 1e-15, tc.name)
		require.InDelta(t, tc.want*4, out.OutputPricePerToken, 1e-15, tc.name)
		require.Len(t, applied, 1, "%s: 每次只应有一个时间窗因子生效", tc.name)
	}
}

func newStubChannelService(mods []PriceModifier, costs map[int64]*PriceCost) *ChannelService {
	return &ChannelService{
		modifiers:       mods,
		modifiersLoaded: true,
		modifiersAtTime: time.Now(),
		costs:           costs,
	}
}

// 统一管线只应用 L3 修饰因子：基础售价来自价格列，叠加 vendor_time 谷时折扣。
func TestUnifiedTokenPriceAppliesModifiers(t *testing.T) {
	svc := newStubChannelService(
		[]PriceModifier{
			{ID: 1, Scope: ModifierScopeVendorTime, Target: "hinoki-*", Kind: "window", WhenMode: "inside", Multiplier: 0.5, Enabled: true, Priority: 10},
		},
		nil,
	)
	resolver := &ModelPricingResolver{channelService: svc}

	resolved := &ResolvedPricing{
		Mode:     BillingModeToken,
		Currency: domain.PricingCurrencyCNY,
		Source:   PricingSourceRegistry,
	}
	base := &ModelPricing{Currency: domain.PricingCurrencyCNY, InputPricePerToken: 5.6e-6, OutputPricePerToken: 8.4e-6}

	out, applied, ok := resolver.UnifiedTokenPrice(context.Background(), resolved, UnifiedPriceRequest{
		Model: "hinoki-offensive", GroupID: 49, Now: time.Now(), Base: base,
	})
	require.True(t, ok)
	// 5.6e-6 × 0.5 的窗口因子
	require.InDelta(t, 2.8e-6, out.InputPricePerToken, 1e-15)
	require.InDelta(t, 4.2e-6, out.OutputPricePerToken, 1e-15)
	require.Len(t, applied, 1)
}

// 无 base 单价时放弃统一管线（由调用方按 fail-closed 处理）。
func TestUnifiedTokenPriceFailsWithoutBase(t *testing.T) {
	resolver := &ModelPricingResolver{channelService: newStubChannelService(nil, nil)}
	_, _, ok := resolver.UnifiedTokenPrice(context.Background(), &ResolvedPricing{Mode: BillingModeToken}, UnifiedPriceRequest{Model: "m"})
	require.False(t, ok)
}

// 线上 8 行迁移后固化的 CNY 售价（单位 元/百万 token）经 registrySellPrice 读出后
// 原样生效：售价列即最终价，不再按成本基重新派生。
func TestRegistrySellPriceKeepsFrozenLivePriceRows(t *testing.T) {
	cases := []struct {
		model     string
		in, out   float64
		cacheRead float64
	}{
		{model: "deepseek-v4-1-flash-1017-uncensored", in: 2.31, out: 9.24, cacheRead: 0.05775},
		{model: "deepseek-v4.1-flash-abliterated", in: 0.98, out: 3.50, cacheRead: 0.245},
		{model: "deepseek-v4.1-flash-fast", in: 0.07, out: 0.56, cacheRead: 0.014},
		{model: "glm-5.3-abliterated", in: 7.00, out: 14.00, cacheRead: 1.05},
		{model: "glm-5.3-flash-abliterated", in: 0.84, out: 3.50, cacheRead: 0.28},
		{model: "minimax-m3.1-flash", in: 0.14, out: 0.56, cacheRead: 0.014},
		{model: "hinoki-offensive", in: 5.60, out: 8.40, cacheRead: 0.56},
	}
	for _, tc := range cases {
		in, out, cr := tc.in/1e6, tc.out/1e6, tc.cacheRead/1e6
		row := &domain.ModelPriceRow{
			ModelID: tc.model, Currency: "CNY", FxMode: domain.PricingFxModeManual,
			InputPrice: &in, OutputPrice: &out, CacheReadPrice: &cr,
		}
		pricing, err := registrySellPrice(row)
		require.NoError(t, err, tc.model)
		require.InDelta(t, tc.in, pricing.InputPricePerToken*1e6, 1e-9, "%s 输入价", tc.model)
		require.InDelta(t, tc.out, pricing.OutputPricePerToken*1e6, 1e-9, "%s 输出价", tc.model)
		require.InDelta(t, tc.cacheRead, pricing.CacheReadPricePerToken*1e6, 1e-9, "%s 缓存价", tc.model)
	}
}
