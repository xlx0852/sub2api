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
// 三条硬规则（openspec: move-model-registry-to-db）：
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
	_, err := s.repo.UpsertModelRegistry(ctx, m, expectedVersion)
	return err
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
	registered := false
	for _, m := range models {
		if m.ID == row.ModelID {
			registered = true
			break
		}
	}
	if !registered {
		return fmt.Errorf("%w: %s", ErrModelNotRegistered, row.ModelID)
	}

	// 规则 2：不能存在"没有价"的行。
	if row.IsEmpty() {
		return ErrEmptyPriceRow
	}

	// fx_auto 必须自带成本基与汇率，否则运行时无法派生（fail-closed）。
	if NormalizePricingFxMode(row.FxMode) == FxModeAuto {
		if row.CostID == nil || row.FxRate == nil || *row.FxRate <= 0 {
			return ErrInvalidFxAutoPrice
		}
		if s.GetPriceCost(ctx, *row.CostID) == nil {
			return ErrInvalidFxAutoPrice
		}
	}
	if row.BillingMode == "" {
		row.BillingMode = "token"
	}
	if row.Currency == "" {
		row.Currency = string(domain.PricingCurrencyCNY)
	}
	row.Enabled = true
	return s.repo.UpsertModelPrice(ctx, row)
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

// ErrInvalidFxAutoPrice 表示 fx_auto 行缺少成本基或汇率。
var ErrInvalidFxAutoPrice = infraerrors.BadRequest("INVALID_FX_AUTO_PRICE", "fx_auto requires cost_id and a positive fx_rate")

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
