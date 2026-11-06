package service

import (
	"context"
	"log/slog"
	"strings"

	"github.com/Wei-Shaw/sub2api/internal/domain"
)

// 定价来源开关（注册表价格 vs 现有链路）。
const (
	PricingModelSourceLegacy   = "legacy"
	PricingModelSourceRegistry = "model_prices"

	// SettingKeyModelPricingSource 控制价格来源：legacy（旧链路，仅内部回退）/
	// model_prices（只用 model_prices 表，生产唯一对外值）。
	SettingKeyModelPricingSource = "model_pricing_source"
)

// normalizeModelPricingSource 收敛价格来源。
//
// 双算（dual）已随 2026-11-06 的注册表切换收口：存量 "dual" 视为 model_prices ——
// 双算的全部意义是「按旧链路扣费 + 比对打点」，而旧链路已不是生产路径。
func normalizeModelPricingSource(value string) string {
	switch strings.ToLower(strings.TrimSpace(value)) {
	case PricingModelSourceRegistry, "registry", "dual":
		return PricingModelSourceRegistry
	default:
		return PricingModelSourceLegacy
	}
}

// modelPricingSource 恒为 model_prices。
//
// 价格来源开关已随双跑收口退役（openspec: retire-legacy-pricing-layers 5.1）：
// 生产自 2026-11-06 起只用注册表，legacy 链路仅作为「注册表无价」时的内部兜底，
// 不再由外部配置选择。
func (s *ChannelService) modelPricingSource(ctx context.Context) string {
	_ = ctx
	return PricingModelSourceRegistry
}

// SetSettingsReader 让渠道服务也能读运维开关（与 BillingService 共用同一个读取器）。
func (s *ChannelService) SetSettingsReader(reader billingSettingsReader) {
	if s == nil {
		return
	}
	s.settingsReader = reader
}

// GetModelPrice 返回模型在某分组下的注册表价格（精确分组行 → 默认行 → nil）。
func (s *ChannelService) GetModelPrice(ctx context.Context, modelID string, groupID *int64) *domain.ModelPriceRow {
	if s == nil || s.repo == nil || strings.TrimSpace(modelID) == "" {
		return nil
	}
	row, err := s.repo.GetModelPrice(ctx, modelID, groupID)
	if err != nil {
		slog.Warn("model registry price lookup failed", "model", modelID, "error", err)
		return nil
	}
	return row
}

// modelPriceRowToPricing 把注册表价格行转成计费用的 ModelPricing。
// fx_auto 行在这里完成派生（成本基 × 汇率 × (1+加价)）。
func (s *ChannelService) modelPriceRowToPricing(ctx context.Context, row *domain.ModelPriceRow) (*ModelPricing, error) {
	if row == nil {
		return nil, ErrPriceCostMissing
	}
	currency := domain.NormalizePricingCurrency(row.Currency)
	pricing := &ModelPricing{Currency: currency}

	if row.InputPrice != nil {
		pricing.InputPricePerToken = *row.InputPrice
	}
	if row.OutputPrice != nil {
		pricing.OutputPricePerToken = *row.OutputPrice
	}
	if row.CacheReadPrice != nil {
		pricing.CacheReadPricePerToken = *row.CacheReadPrice
	}
	if row.CacheWritePrice != nil {
		pricing.CacheCreationPricePerToken = *row.CacheWritePrice
		pricing.CacheCreationPriceExplicit = true
	}
	if row.InputPricePriority != nil {
		pricing.InputPricePerTokenPriority = *row.InputPricePriority
	} else {
		pricing.InputPricePerTokenPriority = pricing.InputPricePerToken
	}
	if row.OutputPricePriority != nil {
		pricing.OutputPricePerTokenPriority = *row.OutputPricePriority
	} else {
		pricing.OutputPricePerTokenPriority = pricing.OutputPricePerToken
	}
	if row.ImageOutputPrice != nil {
		pricing.ImageOutputPricePerToken = *row.ImageOutputPrice
		pricing.ImageOutputPriceExplicit = true
	}

	if NormalizePricingFxMode(row.FxMode) == FxModeAuto {
		if row.CostID == nil || row.FxRate == nil {
			return nil, ErrPriceCostMissing
		}
		cost := s.GetPriceCost(ctx, *row.CostID)
		if cost == nil {
			return nil, ErrPriceCostMissing
		}
		derived, err := DeriveSellPrice(*cost, row.MarkupPct, *row.FxRate)
		if err != nil {
			return nil, err
		}
		pricing = ApplyDerivedSellPrice(pricing, derived)
	}

	return pricing, nil
}

// NormalizeModelPricingSourceForAPI 供 handler 使用（导出受支持的三态字符串）。
func NormalizeModelPricingSourceForAPI(value string) string {
	return normalizeModelPricingSource(value)
}

// 模型注册表来源三态（与 repository 的读取常量保持一致）。
const (
	ModelRegistrySourceFile = "file"
	ModelRegistrySourceDual = "dual"
	ModelRegistrySourceDB   = "db"

	// SettingKeyModelRegistrySource 供管理端读写；启动时由 repository 读取生效。
	SettingKeyModelRegistrySource = "model_registry_source"
)

// NormalizeModelRegistrySourceForAPI 收敛为受支持的三态字符串。
func NormalizeModelRegistrySourceForAPI(value string) string {
	switch strings.ToLower(strings.TrimSpace(value)) {
	case ModelRegistrySourceDual:
		return ModelRegistrySourceDual
	case ModelRegistrySourceDB, "database":
		return ModelRegistrySourceDB
	default:
		return ModelRegistrySourceFile
	}
}
