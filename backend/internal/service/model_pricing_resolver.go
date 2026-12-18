package service

import (
	"context"
	"log/slog"

	"github.com/Wei-Shaw/sub2api/internal/domain"
)

// PricingSource 定价来源标识
const (
	PricingSourceChannel  = "channel"
	PricingSourceLiteLLM  = "litellm"
	PricingSourceFallback = "fallback"
	// PricingSourceRegistry 表示价格来自 model_prices（模型注册表）。
	PricingSourceRegistry = "registry"
)

// ResolvedPricing 统一定价解析结果
type ResolvedPricing struct {
	// Mode 计费模式
	Mode BillingMode
	// Currency is source-price metadata only. Billing never performs FX conversion.
	Currency domain.PricingCurrency

	// Token 模式：基础定价（运行期数据层；注册表未命中时被置空 → fail-closed）
	BasePricing *ModelPricing

	// Token 模式：区间定价列表（如有，覆盖 BasePricing 中的对应字段）
	Intervals []PricingInterval

	// 按次/图片模式：分层定价
	RequestTiers []PricingInterval

	// 按次/图片模式：默认价格（未命中层级时使用）
	DefaultPerRequestPrice float64

	// 来源标识
	Source string // "channel", "litellm", "registry"

	// 是否支持缓存细分
	SupportsCacheBreakdown bool

	// 注册表命中的原始价格行（P0 价格快照与采购成本计算使用）
	registryPrice *domain.ModelPriceRow
}

// ModelPricingResolver 统一模型定价解析器。
//
// 当前解析序：
//  1. 渠道策略行（per_request / image 直接短路；token 行作 L2 覆盖）
//  2. 运行期数据层（BillingService.GetModelPricing，生产为空目录 → 通常未命中）
//  3. model_prices 注册表行终审：命中即覆盖；未命中置空 BasePricing → fail-closed
//
// 历史 fallback（静态层 / catalog fallback_pricing / 文件层）与双跑开关已全部退役。
type ModelPricingResolver struct {
	channelService *ChannelService
	billingService *BillingService
}

// NewModelPricingResolver 创建定价解析器实例
func NewModelPricingResolver(channelService *ChannelService, billingService *BillingService) *ModelPricingResolver {
	return &ModelPricingResolver{
		channelService: channelService,
		billingService: billingService,
	}
}

// PricingInput 定价解析输入
type PricingInput struct {
	Model   string
	GroupID *int64 // nil 表示不检查渠道
}

// Resolve 解析模型定价。
//
// P1 后销售价格来源收敛：
//  1. 有分组上下文时，per_request / image 仍保留 channel_model_pricing 兼容短路；
//  2. Token 售价只信 model_prices（分组行 → 默认行），旧 Token 策略不再生效；
//  3. 注册表无价时 fail-closed；无分组上下文仍保留旧解析供诊断/兼容调用使用。
func (r *ModelPricingResolver) Resolve(ctx context.Context, input PricingInput) *ResolvedPricing {
	if input.GroupID != nil {
		resolved := &ResolvedPricing{Mode: BillingModeToken, Currency: domain.PricingCurrencyUSD, Source: PricingSourceRegistry}
		if r == nil || r.channelService == nil {
			return resolved
		}
		row := r.channelService.GetModelPrice(ctx, input.Model, input.GroupID)
		if row != nil && isRegistryNonTokenMode(row.BillingMode) {
			r.applyRegistryRow(ctx, row, resolved)
			return resolved
		}
		// 注册表没有非 token 价格时，保留旧渠道策略的按次/图片兼容短路。
		if chPricing := r.channelService.GetChannelModelPricing(ctx, *input.GroupID, input.Model); chPricing != nil &&
			(chPricing.BillingMode == BillingModePerRequest || chPricing.BillingMode == BillingModeImage) {
			stub := &ResolvedPricing{
				Mode:     chPricing.BillingMode,
				Currency: domain.NormalizePricingCurrency(string(chPricing.Currency)),
				Source:   PricingSourceChannel,
			}
			r.applyRequestTierOverrides(chPricing, stub)
			return stub
		}
		r.applyRegistryRow(ctx, row, resolved)
		return resolved
	}
	var basePricing *ModelPricing
	source := PricingSourceRegistry
	if r.billingService != nil {
		basePricing, source = r.resolveBasePricing(input.Model)
	}
	return &ResolvedPricing{
		Mode:                   BillingModeToken,
		Currency:               domain.PricingCurrencyUSD,
		BasePricing:            basePricing,
		Source:                 source,
		SupportsCacheBreakdown: basePricing != nil && basePricing.SupportsCacheBreakdown,
	}
}

func isRegistryNonTokenMode(mode string) bool {
	m := BillingMode(mode)
	return m == BillingModePerRequest || m == BillingModeImage
}

// applyRegistryPricing 用 model_prices 注册表价格终审：命中即覆盖，未命中保持 fail-closed
// 语义（由计费层报 ErrModelPricingUnavailable）。
func (r *ModelPricingResolver) applyRegistryPricing(ctx context.Context, input PricingInput, resolved *ResolvedPricing) {
	if r == nil || r.channelService == nil || resolved == nil || input.GroupID == nil {
		return
	}
	r.applyRegistryRow(ctx, r.channelService.GetModelPrice(ctx, input.Model, input.GroupID), resolved)
}

// applyRegistryRow 把已查到的注册表行（可为 nil）写入解析结果。
func (r *ModelPricingResolver) applyRegistryRow(ctx context.Context, row *domain.ModelPriceRow, resolved *ResolvedPricing) {
	if resolved == nil {
		return
	}
	if row == nil {
		// 注册表里没有价：置空 BasePricing，计费层会报 ErrModelPricingUnavailable。
		resolved.BasePricing = nil
		resolved.Source = PricingSourceRegistry
		return
	}
	// 即使售价派生失败，零扣款结算仍需识别原采购绑定。
	resolved.registryPrice = row
	if isRegistryNonTokenMode(row.BillingMode) {
		resolved.Mode = BillingMode(row.BillingMode)
		resolved.Source = PricingSourceRegistry
		resolved.Currency = domain.NormalizePricingCurrency(row.Currency)
		resolved.BasePricing = nil
		if row.PerRequestPrice != nil {
			resolved.DefaultPerRequestPrice = *row.PerRequestPrice
		}
		if tiers, err := parseImageTiers(row.ImageTiers); err != nil {
			slog.Warn("invalid model_prices image_tiers ignored", "model", row.ModelID, "error", err)
		} else if len(tiers) > 0 {
			resolved.RequestTiers = imageTiersToIntervals(tiers)
		}
		return
	}
	registryPricing, err := registrySellPrice(row)
	if err != nil || registryPricing == nil {
		resolved.BasePricing = nil
		return
	}
	resolved.BasePricing = registryPricing
	resolved.Source = PricingSourceRegistry
	resolved.Currency = domain.NormalizePricingCurrency(string(registryPricing.Currency))
	if row.BillingMode != "" {
		resolved.Mode = BillingMode(row.BillingMode)
	}
}

// resolveBasePricing 从 LiteLLM 或 Fallback 获取基础定价
func (r *ModelPricingResolver) resolveBasePricing(model string) (*ModelPricing, string) {
	pricing, err := r.billingService.GetModelPricing(model)
	if err != nil {
		slog.Debug("failed to get model pricing from LiteLLM, using fallback",
			"model", model, "error", err)
		return nil, PricingSourceFallback
	}
	return pricing, PricingSourceLiteLLM
}

// applyRequestTierOverrides 应用按次/图片模式的渠道覆盖
func (r *ModelPricingResolver) applyRequestTierOverrides(chPricing *ChannelModelPricing, resolved *ResolvedPricing) {
	resolved.RequestTiers = filterValidIntervals(chPricing.Intervals)
	if chPricing.PerRequestPrice != nil {
		resolved.DefaultPerRequestPrice = *chPricing.PerRequestPrice
	}
}

// filterValidIntervals 过滤掉所有价格字段都为空的无效 interval。
// 前端可能创建了只有 min/max 但无价格的空 interval。
func filterValidIntervals(intervals []PricingInterval) []PricingInterval {
	var valid []PricingInterval
	for _, iv := range intervals {
		if iv.InputPrice != nil || iv.OutputPrice != nil ||
			iv.CacheWritePrice != nil || iv.CacheReadPrice != nil ||
			iv.PerRequestPrice != nil {
			valid = append(valid, iv)
		}
	}
	return valid
}

// GetIntervalPricing 根据 context token 数获取区间定价。
// 如果有区间列表，找到匹配区间并构造 ModelPricing；否则直接返回 BasePricing。
func (r *ModelPricingResolver) GetIntervalPricing(resolved *ResolvedPricing, totalContextTokens int) *ModelPricing {
	if len(resolved.Intervals) == 0 {
		return resolved.BasePricing
	}

	iv := FindMatchingInterval(resolved.Intervals, totalContextTokens)
	if iv == nil {
		return resolved.BasePricing
	}

	return intervalToModelPricing(iv, resolved.BasePricing, resolved.SupportsCacheBreakdown)
}

// intervalToModelPricing 将区间定价叠加到基础定价上。
func intervalToModelPricing(iv *PricingInterval, base *ModelPricing, supportsCacheBreakdown bool) *ModelPricing {
	pricing := &ModelPricing{}
	if base != nil {
		*pricing = *base
	}
	pricing.SupportsCacheBreakdown = supportsCacheBreakdown
	if iv.InputPrice != nil {
		pricing.InputPricePerToken = *iv.InputPrice
		pricing.InputPricePerTokenPriority = *iv.InputPrice
	}
	if iv.OutputPrice != nil {
		pricing.OutputPricePerToken = *iv.OutputPrice
		pricing.OutputPricePerTokenPriority = *iv.OutputPrice
	}
	if iv.CacheWritePrice != nil {
		pricing.CacheCreationPricePerToken = *iv.CacheWritePrice
		pricing.CacheCreationPricePerTokenPriority = *iv.CacheWritePrice
		pricing.CacheCreationPriceExplicit = true
		pricing.CacheCreation5mPrice = *iv.CacheWritePrice
		pricing.CacheCreation1hPrice = *iv.CacheWritePrice
	}
	if iv.CacheReadPrice != nil {
		pricing.CacheReadPricePerToken = *iv.CacheReadPrice
		pricing.CacheReadPricePerTokenPriority = *iv.CacheReadPrice
	}
	return pricing
}

// GetRequestTierPrice 根据层级标签获取按次价格
func (r *ModelPricingResolver) GetRequestTierPrice(resolved *ResolvedPricing, tierLabel string) float64 {
	for _, tier := range resolved.RequestTiers {
		if tier.TierLabel == tierLabel && tier.PerRequestPrice != nil {
			return *tier.PerRequestPrice
		}
	}
	return 0
}

// GetRequestTierPriceByContext 根据 context token 数获取按次价格
func (r *ModelPricingResolver) GetRequestTierPriceByContext(resolved *ResolvedPricing, totalContextTokens int) float64 {
	iv := FindMatchingInterval(resolved.RequestTiers, totalContextTokens)
	if iv != nil && iv.PerRequestPrice != nil {
		return *iv.PerRequestPrice
	}
	return 0
}
