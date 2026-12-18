package service

import "context"

// Sell price source constants for admin group pricing summary.
const (
	SellPriceSourceOfficial = "official"
	SellPriceSourceGroup    = "group"
)

// GroupSellPriceSource is a compact sell-source snapshot for list views.
type GroupSellPriceSource struct {
	Source string `json:"source"` // official | group（分组专属价）
	// Effective is true when the group has its own sell prices and they override the default ones.
	Effective bool `json:"effective"`
	// ModelCount is the number of model_prices rows bound to this group.
	ModelCount int `json:"model_count"`
	// SampleModels is a short list of models with group-specific prices (for UI chips).
	SampleModels []string `json:"sample_models,omitempty"`

	// 卡片上的价格示例（取该分组第一条 token 售价行）：
	// ExampleSellInput 是售价（该行币种，元或美元/百万 token），
	// ExampleEffectiveInput 由 handler 乘上分组倍率后回填，等于用户实付。
	ExampleModel          string   `json:"example_model,omitempty"`
	ExampleSellInput      *float64 `json:"example_sell_input,omitempty"`
	ExampleEffectiveInput *float64 `json:"example_effective_input,omitempty"`
	ExampleCurrency       string   `json:"example_currency,omitempty"`
	ExampleFxMode         string   `json:"example_fx_mode,omitempty"`
	ExamplePriceMode      string   `json:"example_price_mode,omitempty"`
	ExampleMultiplier     float64  `json:"example_price_multiplier,omitempty"`
}

// ListGroupSellPriceSources returns sell-source info for many groups (list column).
//
// “分组专属售价”只来自 model_prices（group_id = 分组）：
// 有专属行 → 显示专属价数量与示例；否则表示跟随平台默认价（默认价即基准售价）。
func (s *ChannelService) ListGroupSellPriceSources(ctx context.Context, groupIDs []int64) (map[int64]GroupSellPriceSource, error) {
	out := make(map[int64]GroupSellPriceSource, len(groupIDs))
	for _, gid := range groupIDs {
		out[gid] = GroupSellPriceSource{Source: SellPriceSourceOfficial}
	}
	if len(groupIDs) == 0 || s == nil || s.repo == nil {
		return out, nil
	}
	stats, err := s.repo.ListGroupModelPriceStats(ctx, groupIDs)
	if err != nil {
		return nil, err
	}
	for gid, stat := range stats {
		if stat.Count == 0 {
			continue
		}
		src := GroupSellPriceSource{
			Source:            SellPriceSourceGroup,
			Effective:         true,
			ModelCount:        stat.Count,
			SampleModels:      stat.SampleModels,
			ExampleModel:      stat.ExampleModel,
			ExampleCurrency:   stat.ExampleCurrency,
			ExampleFxMode:     stat.ExampleFxMode,
			ExamplePriceMode:  stat.ExamplePriceMode,
			ExampleMultiplier: stat.ExampleMultiplier,
		}
		if stat.ExampleInput != nil {
			price := *stat.ExampleInput * 1_000_000
			src.ExampleSellInput = &price
		}
		out[gid] = src
	}
	return out, nil
}
