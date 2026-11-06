package service

import (
	"testing"
	"time"

	"github.com/Wei-Shaw/sub2api/internal/domain"
)

// 回归：DeepSeek 谷时 0.5 折在统一管线里必须生效（openspec: unify-pricing-pipeline 4.2）。
//
// 生产的表达方式是「两条峰时窗口（priority 10，倍率 1.0）+ 一条全时段兜底（空窗口 +
// when_mode=inside + priority 100，倍率 0.5）」。同一 scope 内首个命中生效，所以峰时
// 用 1.0，其余时间（含周末）落到兜底的 0.5。
func TestDeepSeekOffPeakModifierAppliesInUnified(t *testing.T) {
	weekdays := []int{1, 2, 3, 4, 5} // 周一..周五
	modifiers := []PriceModifier{
		{ID: 1, Scope: domain.ModifierScopeVendorTime, Kind: "window", WhenMode: "inside",
			Target: "deepseek-v4*", WindowStart: "01:00", WindowEnd: "04:00", TZ: "UTC",
			Weekdays: weekdays, Multiplier: 1, Enabled: true, Priority: 10},
		{ID: 2, Scope: domain.ModifierScopeVendorTime, Kind: "window", WhenMode: "inside",
			Target: "deepseek-v4*", WindowStart: "06:00", WindowEnd: "10:00", TZ: "UTC",
			Weekdays: weekdays, Multiplier: 1, Enabled: true, Priority: 10},
		// 全时段兜底：空窗口 + inside = 任何时间都命中。
		{ID: 3, Scope: domain.ModifierScopeVendorTime, Kind: "window", WhenMode: "inside",
			Target: "deepseek-v4*", Multiplier: 0.5, Enabled: true, Priority: 100},
	}

	// 2026-11-06 是周五；2026-11-07 是周六。
	at := func(day int, hour, minute int) time.Time {
		return time.Date(2026, 11, day, hour, minute, 0, 0, time.UTC)
	}

	cases := []struct {
		name     string
		when     time.Time
		wantMult float64
	}{
		{"峰窗 A 内（01:30）按原价", at(6, 1, 30), 1},
		{"峰窗 A 边界前（00:30）走谷时", at(6, 0, 30), 0.5},
		{"峰窗 A 之后、B 之前（05:00）走谷时", at(6, 5, 0), 0.5},
		{"峰窗 B 内（07:00）按原价", at(6, 7, 0), 1},
		{"峰窗 B 结束后（11:00）走谷时", at(6, 11, 0), 0.5},
		{"工作日深夜（23:00）走谷时", at(6, 23, 0), 0.5},
		{"周末任意时刻（周六 02:00）走谷时", at(7, 2, 0), 0.5},
		{"周末峰窗时段（周六 07:00）也走谷时", at(7, 7, 0), 0.5},
	}

	for _, tc := range cases {
		ctx := ModifierContext{Model: "deepseek-v4.1-flash-1017", GroupID: 49, Now: tc.when}
		_, applied := ApplyPriceModifiers(
			&ModelPricing{InputPricePerToken: 2e-6, OutputPricePerToken: 8e-6},
			modifiers, ctx,
		)
		got := 1.0
		for _, a := range applied {
			got *= a.Value
		}
		if got != tc.wantMult {
			t.Errorf("%s: factor = %v, want %v (applied=%+v)", tc.name, got, tc.wantMult, applied)
		}
	}
}

// 空窗口的语义（与 modifierWindowMatches 一致）：start/end 任一为空时窗口判定退化为
// 「when_mode != outside」，即 inside = 全时段命中（兜底写法），outside = 永不命中。
// 生产谷时兜底用的就是「全时段 0.5 + 高 priority」，峰时规则靠低 priority 先命中。
func TestModifierWithEmptyWindowSemantics(t *testing.T) {
	now := time.Date(2026, 11, 6, 5, 0, 0, 0, time.UTC)
	cases := []struct {
		mode     string
		wantHits bool
	}{
		{"inside", true},   // 全时段兜底
		{"outside", false}, // 空窗口时 outside 无意义，永不命中
	}
	for _, tc := range cases {
		m := PriceModifier{
			ID: 9, Scope: domain.ModifierScopeVendorTime, Kind: "window", WhenMode: tc.mode,
			Target: "deepseek-v4*", WindowStart: "", WindowEnd: "", TZ: "UTC",
			Multiplier: 0.5, Enabled: true, Priority: 100,
		}
		_, applied := ApplyPriceModifiers(
			&ModelPricing{InputPricePerToken: 2e-6},
			[]PriceModifier{m},
			ModifierContext{Model: "deepseek-v4-flash", Now: now},
		)
		gotHits := len(applied) > 0
		if gotHits != tc.wantHits {
			t.Errorf("empty window with when_mode=%s: applied=%v, want %v", tc.mode, gotHits, tc.wantHits)
		}
	}
}
