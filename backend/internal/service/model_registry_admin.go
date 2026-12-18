package service

import (
	"context"
	"fmt"
	"strings"

	"github.com/Wei-Shaw/sub2api/internal/domain"
	infraerrors "github.com/Wei-Shaw/sub2api/internal/pkg/errors"
)

// 模型注册表后台管理：护栏集中在这里。
//
// 三条硬规则：
//   1. 未登记的模型不能配价（否则"模型存在"又有两个来源）；
//   2. 价格行不能"存在但没有任何价"（历史上正是它导致 0 元计费）；
//   3. 别名不能同时指向两个模型。

// ListModelRegistry 返回模型清单。
func (s *ChannelService) ListModelRegistry(ctx context.Context, platform, search string) ([]domain.ModelRegistryEntry, error) {
	if s == nil || s.repo == nil {
		return nil, nil
	}
	return s.repo.ListModelRegistry(ctx, platform, search)
}

// UpsertModelRegistry 新增/更新一个模型（乐观锁：expectedVersion>0 时必须匹配）。
func (s *ChannelService) UpsertModelRegistry(ctx context.Context, m *domain.ModelRegistryEntry, expectedVersion int64) error {
	if s == nil || s.repo == nil {
		return fmt.Errorf("%w: repository unavailable", ErrInvalidInput)
	}
	if m == nil || strings.TrimSpace(m.ID) == "" {
		return fmt.Errorf("%w: model id is required", ErrInvalidInput)
	}
	m.ID = strings.TrimSpace(m.ID)
	m.Platform = strings.TrimSpace(m.Platform)
	if m.Retired && m.Enabled {
		return ErrRetiredModelEnabled
	}
	levels, defaultLevel, err := normalizeModelReasoningLevels(m.SupportedReasoningLevels, m.DefaultReasoningLevel)
	if err != nil {
		return err
	}
	m.SupportedReasoningLevels = levels
	m.DefaultReasoningLevel = defaultLevel
	inputTypes, err := normalizeModelInputTypes(m.InputTypes)
	if err != nil {
		return err
	}
	m.InputTypes = inputTypes
	if m.MaxOutputTokens != nil && *m.MaxOutputTokens < 0 {
		return fmt.Errorf("%w: max_output_tokens must be >= 0", ErrInvalidInput)
	}
	_, err = s.repo.UpsertModelRegistry(ctx, m, expectedVersion)
	if err == nil {
		s.invalidateModelReasoningCache()
	}
	return err
}

// normalizeModelInputTypes 归一化输入类型：固定顺序 text/image/video/pdf，
// 文本始终保留且不可移除，其余去空白/小写/去重；未知类型直接拒绝。
func normalizeModelInputTypes(types []string) ([]string, error) {
	allowed := map[string]struct{}{
		"text": {}, "image": {}, "video": {}, "pdf": {},
	}
	seen := map[string]struct{}{"text": {}}
	for _, raw := range types {
		value := strings.ToLower(strings.TrimSpace(raw))
		if value == "" {
			continue
		}
		if _, ok := allowed[value]; !ok {
			return nil, fmt.Errorf("%w: unsupported input type %q", ErrInvalidInput, value)
		}
		seen[value] = struct{}{}
	}
	ordered := make([]string, 0, len(seen))
	for _, key := range []string{"text", "image", "video", "pdf"} {
		if _, ok := seen[key]; ok {
			ordered = append(ordered, key)
		}
	}
	return ordered, nil
}

// DeleteModelRegistry 删除模型条目。存在账号映射/渠道映射/渠道定价/分组路由/定时诊断/
// 被其他模型别名指向等引用时返回冲突，不物理删除；模型自身的别名与价格行由外键级联删除。
func (s *ChannelService) DeleteModelRegistry(ctx context.Context, modelID string) error {
	if s == nil || s.repo == nil {
		return fmt.Errorf("%w: repository unavailable", ErrInvalidInput)
	}
	modelID = strings.TrimSpace(modelID)
	if modelID == "" {
		return fmt.Errorf("%w: model id is required", ErrInvalidInput)
	}
	refs, err := s.repo.ModelRegistryReferences(ctx, modelID)
	if err != nil {
		return err
	}
	if len(refs) > 0 {
		parts := make([]string, 0, len(refs))
		for _, r := range refs {
			parts = append(parts, r.Kind+": "+r.Ref)
		}
		msg := fmt.Sprintf("model %s is still referenced by %s; remove these references before deleting", modelID, strings.Join(parts, ", "))
		return infraerrors.Conflict("MODEL_IN_USE", msg).WithMetadata(map[string]string{
			"model_id": modelID,
			"count":    fmt.Sprintf("%d", len(refs)),
		})
	}
	if err := s.repo.DeleteModelRegistry(ctx, modelID); err != nil {
		return err
	}
	s.invalidateModelReasoningCache()
	return nil
}

// normalizeModelReasoningLevels 归一化档位列表与默认档。
// 规则：档位去空白/小写/去重保序；默认档 trim+lower；
// 支持列表非空时默认档必须为空或属于列表（否则 400），列表为空时默认档可独立存在（固定档）。
func normalizeModelReasoningLevels(levels []string, defaultLevel string) ([]string, string, error) {
	normalized := make([]string, 0, len(levels))
	seen := make(map[string]struct{}, len(levels))
	for _, raw := range levels {
		value := strings.ToLower(strings.TrimSpace(raw))
		if value == "" {
			continue
		}
		if _, dup := seen[value]; dup {
			continue
		}
		seen[value] = struct{}{}
		normalized = append(normalized, value)
	}
	def := strings.ToLower(strings.TrimSpace(defaultLevel))
	if def != "" && len(normalized) > 0 {
		if _, ok := seen[def]; !ok {
			return nil, "", fmt.Errorf("%w: default reasoning level %q must be one of supported levels", ErrInvalidInput, def)
		}
	}
	return normalized, def, nil
}

// ReplaceModelAliases 覆盖某模型的别名集合；任一别名已被别的模型占用则整体拒绝。
func (s *ChannelService) ReplaceModelAliases(ctx context.Context, modelID string, aliases []domain.ModelAliasEntry) error {
	if s == nil || s.repo == nil {
		return fmt.Errorf("%w: repository unavailable", ErrInvalidInput)
	}
	modelID = strings.TrimSpace(modelID)
	if modelID == "" {
		return fmt.Errorf("%w: model id is required", ErrInvalidInput)
	}
	cleaned := make([]domain.ModelAliasEntry, 0, len(aliases))
	for _, a := range aliases {
		a.Alias = strings.TrimSpace(a.Alias)
		a.Platform = strings.TrimSpace(a.Platform)
		if a.Alias == "" {
			continue
		}
		if a.ModelID == "" {
			a.ModelID = modelID
		}
		if a.ModelID != modelID {
			return fmt.Errorf("%w: alias entry must point at %s", ErrInvalidInput, modelID)
		}
		if a.Kind == "" {
			a.Kind = "alias"
		}
		switch a.Kind {
		case "alias", "id_override", "id_reverse", "retired":
		default:
			return fmt.Errorf("%w: unsupported alias kind %q", ErrInvalidInput, a.Kind)
		}
		if existing, err := s.repo.AliasConflict(ctx, a.Alias, a.Platform, modelID); err != nil {
			return err
		} else if existing != "" {
			return fmt.Errorf("%w: alias %q already points at %s", ErrInvalidInput, a.Alias, existing)
		}
		cleaned = append(cleaned, a)
	}
	return s.repo.ReplaceModelAliases(ctx, modelID, cleaned)
}

// UpsertModelPrice 写入一条价格行（groupID 为空 = 平台默认价）。
//
// 卖价来源（price_mode）二选一：
//   - official：官方价 × 倍率（倍率默认 1），有效售价由模型库的 official_price 派生；
//   - manual：手动固定价，直接写价格列。
//
// 无论哪种来源，有效售价都落到价格列里，计费路径只读价格列。
func (s *ChannelService) UpsertModelPrice(ctx context.Context, row *domain.ModelPriceRow) error {
	if s == nil || s.repo == nil {
		return fmt.Errorf("%w: repository unavailable", ErrInvalidInput)
	}
	if row == nil || strings.TrimSpace(row.ModelID) == "" {
		return fmt.Errorf("%w: model id is required", ErrInvalidInput)
	}
	row.ModelID = strings.TrimSpace(row.ModelID)

	// 规则 1：模型必须先登记。
	models, err := s.repo.ListModelRegistry(ctx, "", row.ModelID)
	if err != nil {
		return err
	}
	var model *domain.ModelRegistryEntry
	for i := range models {
		if models[i].ID == row.ModelID {
			model = &models[i]
			break
		}
	}
	if model == nil {
		return fmt.Errorf("%w: %s", ErrModelNotRegistered, row.ModelID)
	}

	// 卖价来源：official = 官方价 × 倍率，manual = 手动固定价。
	row.PriceMode = normalizeModelPriceMode(row.PriceMode)
	if row.PriceMode == domain.ModelPriceModeOfficial {
		if row.PriceMultiplier <= 0 {
			row.PriceMultiplier = 1
		}
		if model.OfficialPrice == nil || model.OfficialPrice.IsEmpty() {
			return ErrOfficialPriceMissing
		}
		applyOfficialSellPrice(row, model.OfficialPrice)
		// official 模式的有效价来自官方价 × 倍率；成本基仅保留给采购/毛利快照。
		row.FxMode = domain.PricingFxModeManual
	} else {
		row.PriceMode = domain.ModelPriceModeManual
		// 手动固定价的倍率无意义，统一存 1，避免列表/重算时产生误解。
		row.PriceMultiplier = 1
	}

	// 规则 2：不能存在"没有价"的行。
	if row.IsEmpty() {
		return ErrEmptyPriceRow
	}

	// fx_auto 成本派生模式已退役：售价列即最终价；成本基与汇率仅保留给采购/毛利快照。
	row.FxMode = string(NormalizePricingFxMode(row.FxMode))

	if row.BillingMode == "" {
		row.BillingMode = "token"
	}
	if row.Currency == "" {
		row.Currency = string(domain.PricingCurrencyCNY)
	}
	if len(row.ContextTiers) > 0 {
		if strings.EqualFold(strings.TrimSpace(string(row.ContextTiers)), "null") {
			row.ContextTiers = []byte("[]")
		} else if _, err := parseContextTiers(row.ContextTiers); err != nil {
			return ErrInvalidContextTier
		}
	}
	if len(row.ImageTiers) > 0 {
		if strings.EqualFold(strings.TrimSpace(string(row.ImageTiers)), "null") {
			row.ImageTiers = []byte("[]")
		} else if _, err := parseImageTiers(row.ImageTiers); err != nil {
			return ErrInvalidImageTier
		}
	}
	row.Enabled = true
	return s.repo.UpsertModelPrice(ctx, row)
}

func normalizeModelPriceMode(mode string) string {
	if strings.EqualFold(strings.TrimSpace(mode), domain.ModelPriceModeOfficial) {
		return domain.ModelPriceModeOfficial
	}
	return domain.ModelPriceModeManual
}

// applyOfficialSellPrice 用官方价 × 倍率填充有效售价列。
// 官方价未有的字段保持 NULL（不回退为 0，避免误判为空价）。
func applyOfficialSellPrice(row *domain.ModelPriceRow, official *domain.ModelOfficialPrice) {
	scale := func(v *float64) *float64 {
		if v == nil {
			return nil
		}
		out := *v * row.PriceMultiplier
		return &out
	}
	if official.BillingMode != "" {
		row.BillingMode = official.BillingMode
	}
	if official.Currency != "" {
		row.Currency = official.Currency
	}
	row.InputPrice = scale(official.InputPrice)
	row.OutputPrice = scale(official.OutputPrice)
	row.CacheWritePrice = scale(official.CacheWritePrice)
	row.CacheReadPrice = scale(official.CacheReadPrice)
	row.InputPricePriority = scale(official.InputPricePriority)
	row.OutputPricePriority = scale(official.OutputPricePriority)
	row.ImageOutputPrice = scale(official.ImageOutputPrice)
	row.PerRequestPrice = scale(official.PerRequestPrice)
}

// DeleteModelPrice 删除一条价格行。
func (s *ChannelService) DeleteModelPrice(ctx context.Context, modelID string, groupID *int64) error {
	if s == nil || s.repo == nil {
		return fmt.Errorf("%w: repository unavailable", ErrInvalidInput)
	}
	return s.repo.DeleteModelPrice(ctx, strings.TrimSpace(modelID), groupID)
}

// ErrModelNotRegistered 表示尝试为未登记的模型配价（映射为 400，而不是 500）。
var ErrModelNotRegistered = infraerrors.BadRequest("MODEL_NOT_REGISTERED", "model is not registered")

// ErrEmptyPriceRow 表示价格行没有任何价格（历史上这种行会把请求按 0 元结算）。
var ErrEmptyPriceRow = infraerrors.BadRequest("EMPTY_PRICE_ROW", "a price row must have at least one price")

// ErrOfficialPriceMissing 表示卖价选了「官方价 × 倍率」但模型库还没有官方价。
var ErrOfficialPriceMissing = infraerrors.BadRequest("OFFICIAL_PRICE_MISSING", "model has no official price; set it in the model registry first")

// ErrRetiredModelEnabled 表示 retired 与 enabled 同时为真。
var ErrRetiredModelEnabled = infraerrors.BadRequest("RETIRED_MODEL_ENABLED", "retired model cannot stay enabled")

// ListModelAliasesFor 返回某模型的别名（后台展示用）。
func (s *ChannelService) ListModelAliasesFor(ctx context.Context, modelID string) ([]domain.ModelAliasEntry, error) {
	if s == nil || s.repo == nil {
		return nil, nil
	}
	return s.repo.ListModelAliases(ctx, strings.TrimSpace(modelID))
}

// ListModelPricesFor 返回某模型的全部价格行（默认价排在最前）。
func (s *ChannelService) ListModelPricesFor(ctx context.Context, modelID string) ([]domain.ModelPriceRow, error) {
	if s == nil || s.repo == nil {
		return nil, nil
	}
	return s.repo.ListModelPrices(ctx, strings.TrimSpace(modelID))
}

// ListAllModelPrices 返回全量价格行（带模型/分组元信息），后台价目总览用。
func (s *ChannelService) ListAllModelPrices(ctx context.Context, search string, groupID *int64) ([]domain.ModelPriceListItem, error) {
	if s == nil || s.repo == nil {
		return nil, nil
	}
	return s.repo.ListAllModelPrices(ctx, strings.TrimSpace(search), groupID)
}

// SupplyGap 是「有价无供给」审计结果。
type SupplyGap struct {
	Total       int                   `json:"total"`
	CallableVia int                   `json:"callable_via_alias"`
	Entries     []domain.SupplyGapRow `json:"entries"`
}

// DescribeSupplyGaps 列出「有启用价格、但没有任何可调度账号映射」的模型。
//
// 这类模型在注册表里可见、价格正确，但客户调用会 503（无可用账号）。区分两种：
//   - AliasTarget=true：仍可通过别名调用（别名解析到别的模型）
//   - AliasTarget=false：完全不可达，属于配置残留或供给缺失
func (s *ChannelService) DescribeSupplyGaps(ctx context.Context) (*SupplyGap, error) {
	if s == nil || s.repo == nil {
		return nil, fmt.Errorf("%w: repository unavailable", ErrInvalidInput)
	}
	rows, err := s.repo.ListPricedModelsWithoutSupply(ctx)
	if err != nil {
		return nil, err
	}
	out := &SupplyGap{Total: len(rows), Entries: rows}
	for _, row := range rows {
		if row.AliasTarget {
			out.CallableVia++
		}
	}
	return out, nil
}
