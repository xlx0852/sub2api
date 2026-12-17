package service

import (
	"context"
	"time"

	"github.com/Wei-Shaw/sub2api/internal/domain"
)

// UnifiedPriceRequest 是一次统一管线计算所需的上下文。
type UnifiedPriceRequest struct {
	Model               string
	GroupID             int64
	ServiceTier         string
	Now                 time.Time
	GroupPeakMultiplier float64
	// Base 是 legacy 管线已经算出的单价（渠道价或默认价），统一管线在它之上做派生与因子。
	Base *ModelPricing
}

// UnifiedTokenPrice 按统一管线计算 token 模式单价。
//
// 生产 Token 路径在 P1 后只从 model_prices 解析价格，已不会把旧
// channel_model_pricing 的 Token 行放入 resolved.channelPricing；这里保留
// channelPricing 的 fx_auto 处理仅用于兼容底层调用和既有单元测试。
func (r *ModelPricingResolver) UnifiedTokenPrice(ctx context.Context, resolved *ResolvedPricing, req UnifiedPriceRequest) (*ModelPricing, []AppliedModifier, bool) {
	if r == nil || resolved == nil || req.Base == nil {
		return nil, nil, false
	}

	pricing := req.Base
	if chPricing := resolved.channelPricing; chPricing != nil {
		mode := NormalizePricingFxMode(chPricing.FxMode)
		if mode == FxModeAuto {
			if chPricing.CostID == nil || chPricing.FxRate == nil {
				return nil, nil, false
			}
			cost := r.priceCost(ctx, *chPricing.CostID)
			if cost == nil {
				return nil, nil, false
			}
			derived, err := DeriveSellPrice(*cost, chPricing.MarkupPct, *chPricing.FxRate)
			if err != nil {
				return nil, nil, false
			}
			pricing = ApplyDerivedSellPrice(pricing, derived)
		}
	}

	modifiers := r.priceModifiers(ctx)
	adjusted, applied := ApplyPriceModifiers(pricing, modifiers, ModifierContext{
		Model:               req.Model,
		GroupID:             req.GroupID,
		ServiceTier:         req.ServiceTier,
		Now:                 req.Now,
		GroupPeakMultiplier: req.GroupPeakMultiplier,
	})
	if adjusted == nil {
		return nil, nil, false
	}
	return adjusted, applied, true
}
func (r *ModelPricingResolver) priceCost(ctx context.Context, id int64) *domain.PriceCost {
	if r.channelService == nil {
		return nil
	}
	return r.channelService.GetPriceCost(ctx, id)
}

func (r *ModelPricingResolver) priceModifiers(ctx context.Context) []domain.PriceModifier {
	if r.channelService == nil {
		return nil
	}
	return r.channelService.ListPriceModifiers(ctx)
}
