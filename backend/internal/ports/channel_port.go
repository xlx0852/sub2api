// Package ports —— 自 internal/service 机械搬移。
package ports

import (
	"context"

	"github.com/Wei-Shaw/sub2api/internal/domain"
)

// ChannelRepository 是模型注册表与定价管线的仓储接口。
// 名称沿用历史（早期挂在「渠道」下），渠道实体本身已下线。
type ChannelRepository interface {
	// 统一定价管线（L1 成本基 / L3 修饰因子）
	ListPriceModifiers(ctx context.Context) ([]domain.PriceModifier, error)
	ListAllPriceModifiers(ctx context.Context) ([]domain.PriceModifier, error)
	UpsertPriceModifier(ctx context.Context, modifier *domain.PriceModifier) (*domain.PriceModifier, error)
	DeletePriceModifier(ctx context.Context, id int64) error
	GetPriceCost(ctx context.Context, id int64) (*domain.PriceCost, error)
	// GetModelPrice 返回模型在分组下的价格行（精确分组行优先，其次平台默认行）。
	GetModelPrice(ctx context.Context, modelID string, groupID *int64) (*domain.ModelPriceRow, error)
	// GetModelReasoningConfig 返回模型注册表里的推理档位配置（未登记返回 nil, nil）。
	GetModelReasoningConfig(ctx context.Context, modelID string) (*domain.ModelReasoningConfig, error)
	// LookupModelAliasTarget 返回别名 kind=alias 指向的目标模型 ID（未命中返回 "", nil）。
	LookupModelAliasTarget(ctx context.Context, alias string) (string, error)

	// —— 模型注册表后台管理 ——
	ListModelRegistry(ctx context.Context, platform, search string) ([]domain.ModelRegistryEntry, error)
	ListPricedModelsWithoutSupply(ctx context.Context) ([]domain.SupplyGapRow, error)
	UpsertModelRegistry(ctx context.Context, m *domain.ModelRegistryEntry, expectedVersion int64) (int64, error)
	DeleteModelRegistry(ctx context.Context, modelID string) error
	ModelRegistryReferences(ctx context.Context, modelID string) ([]domain.ModelReference, error)
	ListModelAliases(ctx context.Context, modelID string) ([]domain.ModelAliasEntry, error)
	AliasConflict(ctx context.Context, alias, platform, modelID string) (string, error)
	ReplaceModelAliases(ctx context.Context, modelID string, aliases []domain.ModelAliasEntry) error
	UpsertModelPrice(ctx context.Context, row *domain.ModelPriceRow) error
	DeleteModelPrice(ctx context.Context, modelID string, groupID *int64) error
	ListModelPrices(ctx context.Context, modelID string) ([]domain.ModelPriceRow, error)
	ListAllModelPrices(ctx context.Context, search string, groupID *int64) ([]domain.ModelPriceListItem, error)
	ListGroupModelPriceStats(ctx context.Context, groupIDs []int64) (map[int64]domain.GroupModelPriceStat, error)
	ListPriceCosts(ctx context.Context) ([]domain.PriceCost, error)
	UpsertPriceCost(ctx context.Context, cost *domain.PriceCost) (*domain.PriceCost, error)
	DeletePriceCost(ctx context.Context, id int64) error
}
