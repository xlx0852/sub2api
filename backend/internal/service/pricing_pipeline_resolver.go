package service

import (
	"context"
	"time"

	"github.com/Wei-Shaw/sub2api/internal/domain"
)

// UnifiedPriceRequest 是一次统一管线计算所需的上下文。
type UnifiedPriceRequest struct {
	Model       string
	GroupID     int64
	ServiceTier string
	Now         time.Time
	// Base 是 legacy 管线已经算出的单价（渠道价或默认价），统一管线在它之上应用修饰因子。
	Base *ModelPricing
}

// UnifiedTokenPrice 按统一管线计算 token 模式单价。
//
// 生产 Token 路径只从 model_prices 解析价格（fx_auto 成本派生已退役，售价列即最终价），
// 这里只应用 L3 修饰因子。
func (r *ModelPricingResolver) UnifiedTokenPrice(ctx context.Context, resolved *ResolvedPricing, req UnifiedPriceRequest) (*ModelPricing, []AppliedModifier, bool) {
	_ = resolved
	if r == nil || req.Base == nil {
		return nil, nil, false
	}

	modifiers := r.priceModifiers(ctx)
	adjusted, applied := ApplyPriceModifiers(req.Base, modifiers, ModifierContext{
		Model:       req.Model,
		GroupID:     req.GroupID,
		ServiceTier: req.ServiceTier,
		Now:         req.Now,
	})
	if adjusted == nil {
		return nil, nil, false
	}
	return adjusted, applied, true
}

func (r *ModelPricingResolver) priceModifiers(ctx context.Context) []domain.PriceModifier {
	if r.channelService == nil {
		return nil
	}
	return r.channelService.ListPriceModifiers(ctx)
}
