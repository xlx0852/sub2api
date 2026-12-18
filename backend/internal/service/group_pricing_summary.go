package service

import (
	"context"
	"fmt"
	"math"
	"sort"
	"strings"

	"github.com/Wei-Shaw/sub2api/internal/domain"
)

// Sell price source constants for admin pricing summary.
const (
	SellPriceSourceOfficial = "official"
	SellPriceSourcePolicy   = "policy"
)

// GroupSellPriceSource is a compact sell-source snapshot for list views.
type GroupSellPriceSource struct {
	Source       string `json:"source"` // official | policy
	PolicyID     *int64 `json:"policy_id,omitempty"`
	PolicyName   string `json:"policy_name,omitempty"`
	PolicyStatus string `json:"policy_status,omitempty"`
	// Effective is true when a bound policy is active and will override official prices.
	Effective bool `json:"effective"`
	// UnboundPolicy means a policy exists in DB but is inactive or otherwise not applied.
	InactivePolicy bool `json:"inactive_policy"`
	// ModelCount is the number of sell pricing entries on the bound policy.
	ModelCount int `json:"model_count"`
	// SampleModels is a short list of models covered by the policy (for UI chips).
	SampleModels []string `json:"sample_models,omitempty"`

	// 卡片上的价格示例（取策略里第一条 token 定价行）：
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

// GroupPricingModelPreview is one model row in the group pricing summary.
type GroupPricingModelPreview struct {
	Model             string   `json:"model"`
	BillingMode       string   `json:"billing_mode"`
	OfficialCurrency  string   `json:"official_currency"`
	SellCurrency      string   `json:"sell_currency"`
	EffectiveCurrency string   `json:"effective_currency"`
	OfficialInput     *float64 `json:"official_input"`  // source currency / 1M tokens (token mode)
	OfficialOutput    *float64 `json:"official_output"` // source currency / 1M tokens
	SellInput         *float64 `json:"sell_input"`
	SellOutput        *float64 `json:"sell_output"`
	// Source for this model: official | policy
	Source string `json:"source"`
	// Effective = sell unit × group rate (what user is charged per 1M before cache etc.)
	EffectiveInput  *float64 `json:"effective_input"`
	EffectiveOutput *float64 `json:"effective_output"`
	// MarkupN is sell/official when both sides have positive input price; nil if unknown.
	MarkupN *float64 `json:"markup_n,omitempty"`

	// --- 统一定价管线（L2 售价）---
	// FxMode 为 manual / cny_native（历史 fx_auto 归一为 manual）。
	// 采购成本与毛利由账单价格经济学快照记录（pricing_economics.go）。
	FxMode    string   `json:"fx_mode"`
	FxRate    *float64 `json:"fx_rate,omitempty"`
	MarkupPct float64  `json:"markup_pct,omitempty"`
}

// GroupPricingSummary is the admin-facing pricing view for one group.
type GroupPricingSummary struct {
	GroupID        int64   `json:"group_id"`
	GroupName      string  `json:"group_name"`
	Platform       string  `json:"platform"`
	RateMultiplier float64 `json:"rate_multiplier"`

	Source         string `json:"source"` // official | policy
	PolicyID       *int64 `json:"policy_id,omitempty"`
	PolicyName     string `json:"policy_name,omitempty"`
	PolicyStatus   string `json:"policy_status,omitempty"`
	Effective      bool   `json:"effective"`
	InactivePolicy bool   `json:"inactive_policy"`

	// Hint is a short human-readable source line for UI badges.
	Hint string `json:"hint"`

	BillingModelSource string `json:"billing_model_source,omitempty"`
	RestrictModels     bool   `json:"restrict_models"`

	Models []GroupPricingModelPreview `json:"models"`

	// AvailablePolicies lists active sell-price policies for the bind selector.
	AvailablePolicies []SellPricePolicyOption `json:"available_policies,omitempty"`
}

// SellPricePolicyOption is a selectable policy in the group pricing UI.
type SellPricePolicyOption struct {
	ID           int64    `json:"id"`
	Name         string   `json:"name"`
	Status       string   `json:"status"`
	GroupCount   int      `json:"group_count"`
	ModelCount   int      `json:"model_count"`
	SampleModels []string `json:"sample_models,omitempty"`
	// BoundHere is true when this policy is currently bound to the requesting group.
	BoundHere bool `json:"bound_here"`
	// BoundOtherGroups lists other group names already using this policy (share warning).
	BoundOtherGroupNames []string `json:"bound_other_group_names,omitempty"`
}

// BindGroupSellPricePolicy binds or unbinds a group's sell-price policy.
// policyID == nil unbinds (group follows official pricing).
// Underlying storage remains channels + channel_groups.
func (s *ChannelService) BindGroupSellPricePolicy(ctx context.Context, groupID int64, policyID *int64) error {
	if groupID <= 0 {
		return fmt.Errorf("%w: invalid group id", ErrInvalidInput)
	}

	currentID, err := s.repo.GetChannelIDByGroupID(ctx, groupID)
	if err != nil {
		return fmt.Errorf("get current policy for group: %w", err)
	}

	// Unbind
	if policyID == nil || *policyID <= 0 {
		if currentID == 0 {
			return nil
		}
		return s.removeGroupFromPolicy(ctx, currentID, groupID)
	}

	targetID := *policyID
	if currentID == targetID {
		// Ensure target is loadable
		if _, err := s.GetByID(ctx, targetID); err != nil {
			return err
		}
		return nil
	}

	target, err := s.GetByID(ctx, targetID)
	if err != nil {
		return err
	}

	// Remove from old policy first if needed
	if currentID > 0 {
		if err := s.removeGroupFromPolicy(ctx, currentID, groupID); err != nil {
			return err
		}
	}

	// Add to target
	newGroupIDs := append([]int64{}, target.GroupIDs...)
	already := false
	for _, gid := range newGroupIDs {
		if gid == groupID {
			already = true
			break
		}
	}
	if !already {
		newGroupIDs = append(newGroupIDs, groupID)
	}

	_, err = s.Update(ctx, targetID, &UpdateChannelInput{GroupIDs: &newGroupIDs})
	return err
}

func (s *ChannelService) removeGroupFromPolicy(ctx context.Context, policyID, groupID int64) error {
	ch, err := s.GetByID(ctx, policyID)
	if err != nil {
		return err
	}
	next := make([]int64, 0, len(ch.GroupIDs))
	for _, gid := range ch.GroupIDs {
		if gid != groupID {
			next = append(next, gid)
		}
	}
	// Always pass a non-nil slice so Update applies the change (including empty = unbind all).
	_, err = s.Update(ctx, policyID, &UpdateChannelInput{GroupIDs: &next})
	return err
}

// ListGroupSellPriceSources returns sell-source info for many groups (list column).
//
// 定价收敛后“分组专属售价”只来自 model_prices（group_id = 分组）：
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
			Source:            SellPriceSourcePolicy,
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

func buildSellSourceFromChannel(ch *Channel, effective bool) GroupSellPriceSource {
	if ch == nil {
		return GroupSellPriceSource{Source: SellPriceSourceOfficial}
	}
	id := ch.ID
	src := GroupSellPriceSource{
		Source:         SellPriceSourcePolicy,
		PolicyID:       &id,
		PolicyName:     ch.Name,
		PolicyStatus:   ch.Status,
		Effective:      effective && ch.IsActive(),
		InactivePolicy: !ch.IsActive(),
		ModelCount:     countPricingModels(ch.ModelPricing),
		SampleModels:   samplePricingModels(ch.ModelPricing, 3),
	}
	// 取第一条带输入价的 token 行作为卡片示例，让后台一眼看到"这组收多少钱"。
	for i := range ch.ModelPricing {
		row := ch.ModelPricing[i]
		if row.InputPrice == nil || len(row.Models) == 0 {
			continue
		}
		if row.BillingMode != "" && row.BillingMode != BillingModeToken {
			continue
		}
		price := *row.InputPrice * 1_000_000
		src.ExampleModel = strings.TrimSpace(row.Models[0])
		src.ExampleSellInput = &price
		src.ExampleCurrency = string(domain.NormalizePricingCurrency(string(row.Currency)))
		src.ExampleFxMode = string(NormalizePricingFxMode(row.FxMode))
		break
	}
	if !src.Effective {
		// Bound but not applied — UI should still show policy name with warning.
		src.Source = SellPriceSourcePolicy
	}
	return src
}

func countPricingModels(pricing []ChannelModelPricing) int {
	n := 0
	for _, p := range pricing {
		n += len(p.Models)
	}
	return n
}

func samplePricingModels(pricing []ChannelModelPricing, limit int) []string {
	if limit <= 0 {
		return nil
	}
	seen := make(map[string]struct{})
	out := make([]string, 0, limit)
	for _, p := range pricing {
		for _, m := range p.Models {
			m = strings.TrimSpace(m)
			if m == "" {
				continue
			}
			key := strings.ToLower(m)
			if _, ok := seen[key]; ok {
				continue
			}
			seen[key] = struct{}{}
			out = append(out, m)
			if len(out) >= limit {
				return out
			}
		}
	}
	return out
}

// BuildGroupPricingSummary builds the full pricing summary for one group.
func (s *ChannelService) BuildGroupPricingSummary(ctx context.Context, group *Group, billing *BillingService) (*GroupPricingSummary, error) {
	if group == nil {
		return nil, fmt.Errorf("%w: group is nil", ErrInvalidInput)
	}

	summary := &GroupPricingSummary{
		GroupID:        group.ID,
		GroupName:      group.Name,
		Platform:       group.Platform,
		RateMultiplier: group.RateMultiplier,
		Source:         SellPriceSourceOfficial,
		Hint:           "official",
		Models:         []GroupPricingModelPreview{},
	}
	if summary.RateMultiplier <= 0 {
		summary.RateMultiplier = 1
	}

	// Load bound policy (including inactive)
	var policy *Channel
	if chID, err := s.repo.GetChannelIDByGroupID(ctx, group.ID); err != nil {
		return nil, err
	} else if chID > 0 {
		if ch, err := s.GetByID(ctx, chID); err == nil {
			policy = ch
		}
	}

	if policy != nil {
		id := policy.ID
		summary.PolicyID = &id
		summary.PolicyName = policy.Name
		summary.PolicyStatus = policy.Status
		summary.Source = SellPriceSourcePolicy
		summary.Effective = policy.IsActive()
		summary.InactivePolicy = !policy.IsActive()
		summary.BillingModelSource = policy.BillingModelSource
		summary.RestrictModels = policy.RestrictModels
		if summary.Effective {
			summary.Hint = "policy"
		} else {
			summary.Hint = "policy_inactive"
		}
	}

	// Model previews from policy entries (or empty → official-only message)
	if policy != nil && len(policy.ModelPricing) > 0 {
		summary.Models = buildModelPreviews(policy, group, billing, summary.Effective)
	}

	// Available policies for selector
	all, err := s.repo.ListAll(ctx)
	if err != nil {
		return nil, fmt.Errorf("list policies: %w", err)
	}
	// Need group names for "shared with" hints — best-effort via GroupRepository if present.
	groupNameByID := map[int64]string{group.ID: group.Name}
	if s.groupRepo != nil {
		// Collect all referenced group IDs
		need := make([]int64, 0)
		for i := range all {
			need = append(need, all[i].GroupIDs...)
		}
		if len(need) > 0 {
			if platforms, pErr := s.repo.GetGroupPlatforms(ctx, need); pErr == nil {
				_ = platforms // platforms already known; names need separate path
			}
		}
		// Prefer groupRepo.GetByIDLite for names when available
		for i := range all {
			for _, gid := range all[i].GroupIDs {
				if _, ok := groupNameByID[gid]; ok {
					continue
				}
				if g, gErr := s.groupRepo.GetByIDLite(ctx, gid); gErr == nil && g != nil {
					groupNameByID[gid] = g.Name
				}
			}
		}
	}

	opts := make([]SellPricePolicyOption, 0, len(all))
	for i := range all {
		ch := &all[i]
		opt := SellPricePolicyOption{
			ID:           ch.ID,
			Name:         ch.Name,
			Status:       ch.Status,
			GroupCount:   len(ch.GroupIDs),
			ModelCount:   countPricingModels(ch.ModelPricing),
			SampleModels: samplePricingModels(ch.ModelPricing, 3),
			BoundHere:    summary.PolicyID != nil && *summary.PolicyID == ch.ID,
		}
		others := make([]string, 0)
		for _, gid := range ch.GroupIDs {
			if gid == group.ID {
				continue
			}
			if name, ok := groupNameByID[gid]; ok && name != "" {
				others = append(others, name)
			} else {
				others = append(others, fmt.Sprintf("#%d", gid))
			}
		}
		sort.Strings(others)
		opt.BoundOtherGroupNames = others
		opts = append(opts, opt)
	}
	sort.SliceStable(opts, func(i, j int) bool {
		// Bound first, then active, then name
		if opts[i].BoundHere != opts[j].BoundHere {
			return opts[i].BoundHere
		}
		if (opts[i].Status == StatusActive) != (opts[j].Status == StatusActive) {
			return opts[i].Status == StatusActive
		}
		return strings.ToLower(opts[i].Name) < strings.ToLower(opts[j].Name)
	})
	summary.AvailablePolicies = opts

	return summary, nil
}

func buildModelPreviews(policy *Channel, group *Group, billing *BillingService, policyEffective bool) []GroupPricingModelPreview {
	rate := 1.0
	if group != nil && group.RateMultiplier > 0 {
		rate = group.RateMultiplier
	}

	previews := make([]GroupPricingModelPreview, 0)
	seen := make(map[string]struct{})

	for _, entry := range policy.ModelPricing {
		// Skip entries for other platforms when group platform is set
		if group != nil && group.Platform != "" && entry.Platform != "" &&
			!isPlatformPricingMatch(group.Platform, entry.Platform) {
			continue
		}
		mode := string(entry.BillingMode)
		if mode == "" {
			mode = string(BillingModeToken)
		}
		for _, model := range entry.Models {
			model = strings.TrimSpace(model)
			if model == "" {
				continue
			}
			key := strings.ToLower(model)
			if _, ok := seen[key]; ok {
				continue
			}
			seen[key] = struct{}{}

			p := GroupPricingModelPreview{
				Model:             model,
				BillingMode:       mode,
				Source:            SellPriceSourceOfficial,
				OfficialCurrency:  string(domain.PricingCurrencyUSD),
				SellCurrency:      string(domain.NormalizePricingCurrency(string(entry.Currency))),
				EffectiveCurrency: string(domain.PricingCurrencyUSD),
			}

			// Official
			if billing != nil {
				if mp, err := billing.GetModelPricing(model); err == nil && mp != nil {
					p.OfficialCurrency = string(domain.NormalizePricingCurrency(string(mp.Currency)))
					p.OfficialInput = floatPtr(mp.InputPricePerToken * 1_000_000)
					p.OfficialOutput = floatPtr(mp.OutputPricePerToken * 1_000_000)
				}
			}

			// Sell from channel entry (token flat prices; intervals omitted in summary)
			if entry.InputPrice != nil {
				p.SellInput = floatPtr(*entry.InputPrice * 1_000_000)
			}
			if entry.OutputPrice != nil {
				p.SellOutput = floatPtr(*entry.OutputPrice * 1_000_000)
			}

			if policyEffective && (entry.InputPrice != nil || entry.OutputPrice != nil || len(entry.Intervals) > 0 || entry.PerRequestPrice != nil) {
				p.Source = SellPriceSourcePolicy
				p.EffectiveCurrency = p.SellCurrency
			} else {
				p.EffectiveCurrency = p.OfficialCurrency
			}

			// Effective unit for user = sell (or official if sell empty) × rate
			effIn := firstFloatPtr(p.SellInput, p.OfficialInput)
			effOut := firstFloatPtr(p.SellOutput, p.OfficialOutput)
			if effIn != nil {
				p.EffectiveInput = floatPtr(*effIn * rate)
			}
			if effOut != nil {
				p.EffectiveOutput = floatPtr(*effOut * rate)
			}

			if p.SellInput != nil && p.OfficialInput != nil && *p.OfficialInput > 0 {
				n := *p.SellInput / *p.OfficialInput
				// Round to 2 decimals for display stability
				n = math.Round(n*100) / 100
				p.MarkupN = &n
			}

			// 统一管线信息：售价行已固化在价格列，这里只展示 fx 标签与历史字段。
			p.FxMode = NormalizePricingFxModeString(entry.FxMode)
			p.MarkupPct = entry.MarkupPct
			if entry.FxRate != nil {
				rate := *entry.FxRate
				p.FxRate = &rate
			}

			previews = append(previews, p)
		}
	}

	sort.SliceStable(previews, func(i, j int) bool {
		return strings.ToLower(previews[i].Model) < strings.ToLower(previews[j].Model)
	})
	return previews
}

func floatPtr(v float64) *float64 { return &v }

func firstFloatPtr(vals ...*float64) *float64 {
	for _, v := range vals {
		if v != nil {
			return v
		}
	}
	return nil
}

// NormalizePricingFxModeString 把任意输入收敛成受支持的 fx_mode 字符串。
func NormalizePricingFxModeString(mode string) string {
	return string(NormalizePricingFxMode(mode))
}
