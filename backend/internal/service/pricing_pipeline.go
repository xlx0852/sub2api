package service

import (
	"fmt"
	"strings"
	"time"

	"github.com/Wei-Shaw/sub2api/internal/domain"
)

// 统一定价管线（L3 修饰因子）。
//
// 设计约束：
//   - 扣费只认 model_prices 的价格列；fx_auto 由成本派生售价已退役，
//     采购成本基只用于采购/毛利快照（pricing_economics.go），不参与售价计算；
//   - Currency 仅是标签，永远不参与扣费计算；
//   - 修饰因子按 vendor_time → request_tier → group_time 的固定顺序连乘，并记录生效的
//     modifier id，便于账单事后复盘。

// PricingPipelineUnified 是唯一管线模式。legacy/shadow 双跑已随统一切换收口删除
// 仅作诊断报告的展示值。
const PricingPipelineUnified = "unified"

// groupIDValue 把可空分组 id 折成 int64（nil → 0）。
func groupIDValue(id *int64) int64 {
	if id == nil || *id <= 0 {
		return 0
	}
	return *id
}

// PricingFxMode 是 L2 价格行的币种标签（fx_auto 派生模式已退役）。
type PricingFxMode string

const (
	// FxModeManual 人工填写的售价，永不换汇。
	FxModeManual PricingFxMode = domain.PricingFxModeManual
	// FxModeCnyNative 以人民币报价的售价，永不换汇。
	FxModeCnyNative PricingFxMode = domain.PricingFxModeCnyNative
)

// NormalizePricingFxMode 收敛 fx_mode，未知值与已退役的 fx_auto 一律降级为 manual。
func NormalizePricingFxMode(value string) PricingFxMode {
	if strings.EqualFold(strings.TrimSpace(value), string(FxModeCnyNative)) {
		return FxModeCnyNative
	}
	return FxModeManual
}

// 修饰因子与成本基的实体定义在 domain 层（仓储要直接读写），这里保留别名。
type PriceModifierScope = domain.PriceModifierScope

const (
	ModifierScopeVendorTime  = domain.ModifierScopeVendorTime
	ModifierScopeRequestTier = domain.ModifierScopeRequestTier
	ModifierScopeGroupTime   = domain.ModifierScopeGroupTime
)

type PriceModifier = domain.PriceModifier

type PriceCost = domain.PriceCost

// ModifierContext 是判定所需的请求上下文。
type ModifierContext struct {
	Model       string
	GroupID     int64
	ServiceTier string
	Now         time.Time
}

// AppliedModifier 记录实际生效的因子。
type AppliedModifier struct {
	ID    int64
	Scope PriceModifierScope
	Value float64
}

// ApplyPriceModifiers 按固定顺序（vendor_time → request_tier → group_time）连乘修饰因子。
//
// 返回的价格是副本；未命中的因子不参与计算。空 modifiers 时，价格原样返回。
func ApplyPriceModifiers(pricing *ModelPricing, modifiers []PriceModifier, ctx ModifierContext) (*ModelPricing, []AppliedModifier) {
	if pricing == nil {
		return nil, nil
	}
	applied := make([]AppliedModifier, 0, len(modifiers))
	result := pricing

	multiply := func(factor float64) {
		if factor == 1 {
			return
		}
		if result == pricing {
			cloned := *pricing
			result = &cloned
		}
		result.InputPricePerToken *= factor
		result.InputPricePerTokenPriority *= factor
		result.OutputPricePerToken *= factor
		result.OutputPricePerTokenPriority *= factor
		result.CacheReadPricePerToken *= factor
		result.CacheReadPricePerTokenPriority *= factor
		result.CacheCreationPricePerToken *= factor
		result.CacheCreationPricePerTokenPriority *= factor
		result.CacheCreation5mPrice *= factor
		result.CacheCreation1hPrice *= factor
		result.ImageOutputPricePerToken *= factor
	}

	for _, scope := range []PriceModifierScope{
		ModifierScopeVendorTime,
		ModifierScopeRequestTier,
		ModifierScopeGroupTime,
	} {
		// 同一 scope 内"首个命中生效"：时间窗彼此互斥（峰时 / 谷时是并列分支），
		// 若改成连乘，配两条窗口就会把 0.5 叠成 0.25。多个窗口用 priority 表达优先级，
		// 例如"峰时窗口 ×1.0（priority 10）"+"兜底 ×0.5（priority 100）"。
		if m, ok := firstMatchingModifier(modifiers, scope, ctx); ok {
			multiply(m.Multiplier)
			applied = append(applied, AppliedModifier{ID: m.ID, Scope: m.Scope, Value: m.Multiplier})
		}
	}

	return result, applied
}

// firstMatchingModifier 在指定 scope 内按 (priority, id) 顺序返回第一个命中的因子。
func firstMatchingModifier(modifiers []PriceModifier, scope PriceModifierScope, ctx ModifierContext) (PriceModifier, bool) {
	var best PriceModifier
	found := false
	for _, m := range modifiers {
		if !m.Enabled || m.Scope != scope {
			continue
		}
		if !modifierMatches(m, ctx) {
			continue
		}
		if !found || m.Priority < best.Priority || (m.Priority == best.Priority && m.ID < best.ID) {
			best = m
			found = true
		}
	}
	return best, found
}

func modifierMatches(m PriceModifier, ctx ModifierContext) bool {
	switch m.Scope {
	case ModifierScopeVendorTime:
		if !domain.MatchModelPattern(strings.ToLower(strings.TrimSpace(m.Target)), strings.ToLower(strings.TrimSpace(ctx.Model))) {
			return false
		}
		return modifierWindowMatches(m, ctx.Now)
	case ModifierScopeRequestTier:
		if !domain.MatchModelPattern(strings.ToLower(strings.TrimSpace(m.Target)), strings.ToLower(strings.TrimSpace(ctx.Model))) {
			return false
		}
		return strings.EqualFold(strings.TrimSpace(m.TierValue), strings.TrimSpace(ctx.ServiceTier))
	case ModifierScopeGroupTime:
		if strings.TrimSpace(m.Target) == "" {
			return false
		}
		if fmt.Sprintf("%d", ctx.GroupID) != strings.TrimSpace(m.Target) {
			return false
		}
		return modifierWindowMatches(m, ctx.Now)
	default:
		return false
	}
}

// modifierWindowMatches 判定时间窗：when_mode=inside 命中区间时生效；outside 在区间外生效。
func modifierWindowMatches(m PriceModifier, now time.Time) bool {
	if strings.TrimSpace(m.WindowStart) == "" || strings.TrimSpace(m.WindowEnd) == "" {
		return m.WhenMode != "outside"
	}
	loc, err := time.LoadLocation(strings.TrimSpace(m.TZ))
	if err != nil || loc == nil {
		loc = time.UTC
	}
	t := now.In(loc)
	if len(m.Weekdays) > 0 {
		matched := false
		for _, d := range m.Weekdays {
			if int(t.Weekday()) == d {
				matched = true
				break
			}
		}
		if !matched {
			// 不在允许的星期内：window 视为不命中；outside 语义下"不在窗口"成立。
			return strings.EqualFold(m.WhenMode, "outside")
		}
	}
	start, okStart := domain.ParseMinutes(strings.TrimSpace(m.WindowStart))
	end, okEnd := domain.ParseMinutes(strings.TrimSpace(m.WindowEnd))
	if !okStart || !okEnd {
		return false
	}
	cur := t.Hour()*60 + t.Minute()
	var inside bool
	if start <= end {
		inside = cur >= start && cur < end
	} else {
		// 跨天窗口（如 22:00–02:00）
		inside = cur >= start || cur < end
	}
	if strings.EqualFold(m.WhenMode, "outside") {
		return !inside
	}
	return inside
}
