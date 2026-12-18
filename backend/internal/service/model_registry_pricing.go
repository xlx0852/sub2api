package service

import (
	"context"
	"encoding/json"
	"fmt"
	"log/slog"
	"math"
	"strings"

	"github.com/Wei-Shaw/sub2api/internal/domain"
)

// 定价来源标识：统一管线消费的唯一来源（注册表）。
const PricingModelSourceRegistry = "model_prices"

// modelPricingSource 恒为 model_prices。
//
// 价格来源开关已随双跑收口退役：
// 生产自 2026-11-06 起只用注册表，legacy 链路仅作为「注册表无价」时的内部兜底，
// 不再由外部配置选择。
func (s *ChannelService) modelPricingSource(ctx context.Context) string {
	_ = ctx
	return PricingModelSourceRegistry
}

// GetModelPrice 返回模型在某分组下的注册表价格（精确分组行 → 默认行 → alias 目标行）。
func (s *ChannelService) GetModelPrice(ctx context.Context, modelID string, groupID *int64) *domain.ModelPriceRow {
	if s == nil || s.repo == nil || strings.TrimSpace(modelID) == "" {
		return nil
	}
	row, err := s.repo.GetModelPrice(ctx, modelID, groupID)
	if err != nil {
		slog.Warn("model registry price lookup failed", "model", modelID, "error", err)
		return nil
	}
	if row != nil {
		return row
	}
	target, err := s.repo.LookupModelAliasTarget(ctx, modelID)
	if err != nil {
		slog.Warn("model registry alias lookup failed", "model", modelID, "error", err)
		return nil
	}
	if target == "" || strings.EqualFold(strings.TrimSpace(target), strings.TrimSpace(modelID)) {
		return nil
	}
	row, err = s.repo.GetModelPrice(ctx, target, groupID)
	if err != nil {
		slog.Warn("model registry alias price lookup failed", "model", modelID, "target", target, "error", err)
		return nil
	}
	return row
}

// modelPriceRowToPricing 把注册表价格行转成计费用的 ModelPricing。
// 售价列即最终价（自定义分组价或 official 派生结果），这里不再做成本派生。
func (s *ChannelService) modelPriceRowToPricing(_ context.Context, row *domain.ModelPriceRow) (*ModelPricing, error) {
	return registrySellPrice(row)
}

func registrySellPrice(row *domain.ModelPriceRow) (*ModelPricing, error) {
	if row == nil {
		return nil, fmt.Errorf("nil model price row")
	}
	if row.IsEmpty() {
		return nil, fmt.Errorf("%w: %s", ErrEmptyPriceRow, row.ModelID)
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

	if tiers, err := parseContextTiers(row.ContextTiers); err != nil {
		slog.Warn("invalid model_prices context_tiers ignored", "model", row.ModelID, "error", err)
	} else if len(tiers) > 0 {
		pricing.ContextTiers = tiers
	}

	return pricing, nil
}

// parseImageTiers 解析 model_prices.image_tiers 的 JSON 数组。
// 期望格式（图片/按次标签档位）：
//
//	[{"tier":"1K","price":0.04},{"tier":"2K","price":0.08}]
//
// 也可用区间表达按次分层：[{"min":0,"max":100000,"price":0.05}]
// 空数组 / "[]" / nil 表示未配置；任意非法元素整组忽略（不静默启用半截价格）。
func parseImageTiers(raw []byte) ([]PricingImageTier, error) {
	if len(raw) == 0 {
		return nil, nil
	}
	trimmed := strings.TrimSpace(string(raw))
	if trimmed == "" || trimmed == "[]" || trimmed == "null" {
		return nil, nil
	}
	var decoded []struct {
		Tier            string   `json:"tier"`
		Min             *int     `json:"min"`
		Max             *int     `json:"max"`
		Price           *float64 `json:"price"`
		PerRequestPrice *float64 `json:"per_request_price"`
	}
	if err := json.Unmarshal([]byte(trimmed), &decoded); err != nil {
		return nil, err
	}
	if len(decoded) == 0 {
		return nil, nil
	}
	tiers := make([]PricingImageTier, 0, len(decoded))
	for _, item := range decoded {
		tier := strings.TrimSpace(item.Tier)
		price := item.Price
		if price == nil {
			price = item.PerRequestPrice
		}
		if price == nil || math.IsNaN(*price) || math.IsInf(*price, 0) || *price < 0 {
			return nil, ErrInvalidImageTier
		}
		if tier == "" && item.Min == nil && item.Max == nil {
			return nil, ErrInvalidImageTier
		}
		minVal := 0
		if item.Min != nil {
			if *item.Min < 0 {
				return nil, ErrInvalidImageTier
			}
			minVal = *item.Min
		}
		if item.Max != nil && *item.Max <= minVal {
			return nil, ErrInvalidImageTier
		}
		tiers = append(tiers, PricingImageTier{
			Tier: tier, MinTokens: minVal, MaxTokens: item.Max, Price: *price,
		})
	}
	return tiers, nil
}

// PricingImageTier 是 model_prices.image_tiers 单个档位（标签或 token 区间）。
type PricingImageTier struct {
	Tier      string
	MinTokens int
	MaxTokens *int
	Price     float64
}

// imageTiersToIntervals 把档位转成按次计费使用的 PricingInterval 列表。
func imageTiersToIntervals(tiers []PricingImageTier) []PricingInterval {
	out := make([]PricingInterval, 0, len(tiers))
	for _, t := range tiers {
		price := t.Price
		out = append(out, PricingInterval{
			MinTokens:       t.MinTokens,
			MaxTokens:       t.MaxTokens,
			TierLabel:       t.Tier,
			PerRequestPrice: &price,
		})
	}
	return out
}

// ErrInvalidImageTier 表示 image_tiers 存在非法档位（空标签、负价或非法 JSON）。
var ErrInvalidImageTier = errInvalidImageTier{}

type errInvalidImageTier struct{}

func (errInvalidImageTier) Error() string {
	return "invalid image_tiers: each tier requires tier and price>=0"
}

// parseContextTiers 解析 model_prices.context_tiers 的 JSON 数组。
// 期望格式：[{"min":0,"max":100000,"multiplier":1.0},{"min":100000,"max":null,"multiplier":5.0}]
// 空数组 / "[]" / nil 表示未配置分档；任意非法元素整组忽略（不静默启用半截倍率）。
func parseContextTiers(raw []byte) ([]PricingContextTier, error) {
	if len(raw) == 0 {
		return nil, nil
	}
	trimmed := strings.TrimSpace(string(raw))
	if trimmed == "" || trimmed == "[]" || trimmed == "null" {
		return nil, nil
	}
	var decoded []struct {
		Min        int      `json:"min"`
		Max        *int     `json:"max"`
		Multiplier *float64 `json:"multiplier"`
	}
	if err := json.Unmarshal([]byte(trimmed), &decoded); err != nil {
		return nil, err
	}
	if len(decoded) == 0 {
		return nil, nil
	}
	tiers := make([]PricingContextTier, 0, len(decoded))
	for _, item := range decoded {
		if item.Min < 0 || item.Multiplier == nil || math.IsNaN(*item.Multiplier) || math.IsInf(*item.Multiplier, 0) || *item.Multiplier <= 0 {
			return nil, ErrInvalidContextTier
		}
		if item.Max != nil && *item.Max <= item.Min {
			return nil, ErrInvalidContextTier
		}
		tiers = append(tiers, PricingContextTier{
			MinTokens:  item.Min,
			MaxTokens:  item.Max,
			Multiplier: *item.Multiplier,
		})
	}
	return tiers, nil
}

// ErrInvalidContextTier 表示 context_tiers 存在非法档位（负 min、非正倍率、max<=min 或非法 JSON）。
var ErrInvalidContextTier = errInvalidContextTier{}

type errInvalidContextTier struct{}

func (errInvalidContextTier) Error() string {
	return "invalid context_tiers: each tier requires min>=0, max>min and multiplier>0"
}
