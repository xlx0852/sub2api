//go:build unit

package service

import (
	"context"

	"github.com/Wei-Shaw/sub2api/internal/domain"
)

// mockChannelRepository 是模型注册表与定价管线仓储（ChannelRepository）的测试替身。
type mockChannelRepository struct {
	getModelPriceFn            func(ctx context.Context, modelID string, groupID *int64) (*domain.ModelPriceRow, error)
	getModelReasoningConfigFn  func(ctx context.Context, modelID string) (*domain.ModelReasoningConfig, error)
	lookupModelAliasTargetFn   func(ctx context.Context, alias string) (string, error)
	listModelRegistryFn        func(ctx context.Context, platform, search string) ([]domain.ModelRegistryEntry, error)
	upsertModelPriceFn         func(ctx context.Context, row *domain.ModelPriceRow) error
	deleteModelRegistryFn      func(ctx context.Context, modelID string) error
	modelRegistryReferencesFn  func(ctx context.Context, modelID string) ([]domain.ModelReference, error)
	aliasConflictFn            func(ctx context.Context, alias, platform, modelID string) (string, error)
	listGroupModelPriceStatsFn func(ctx context.Context, groupIDs []int64) (map[int64]domain.GroupModelPriceStat, error)
}

func (m *mockChannelRepository) ListPriceModifiers(context.Context) ([]domain.PriceModifier, error) {
	return nil, nil
}

func (m *mockChannelRepository) ListAllPriceModifiers(context.Context) ([]domain.PriceModifier, error) {
	return nil, nil
}

func (m *mockChannelRepository) UpsertPriceModifier(_ context.Context, modifier *domain.PriceModifier) (*domain.PriceModifier, error) {
	return modifier, nil
}

func (m *mockChannelRepository) DeletePriceModifier(context.Context, int64) error {
	return nil
}

func (m *mockChannelRepository) GetPriceCost(context.Context, int64) (*domain.PriceCost, error) {
	return nil, nil
}

func (m *mockChannelRepository) ListPriceCosts(context.Context) ([]domain.PriceCost, error) {
	return nil, nil
}

func (m *mockChannelRepository) UpsertPriceCost(_ context.Context, cost *domain.PriceCost) (*domain.PriceCost, error) {
	return cost, nil
}

func (m *mockChannelRepository) DeletePriceCost(context.Context, int64) error {
	return nil
}

func (m *mockChannelRepository) GetModelReasoningConfig(ctx context.Context, modelID string) (*domain.ModelReasoningConfig, error) {
	if m.getModelReasoningConfigFn != nil {
		return m.getModelReasoningConfigFn(ctx, modelID)
	}
	return nil, nil
}

func (m *mockChannelRepository) LookupModelAliasTarget(ctx context.Context, alias string) (string, error) {
	if m.lookupModelAliasTargetFn != nil {
		return m.lookupModelAliasTargetFn(ctx, alias)
	}
	return "", nil
}

func (m *mockChannelRepository) GetModelPrice(ctx context.Context, modelID string, groupID *int64) (*domain.ModelPriceRow, error) {
	if m.getModelPriceFn != nil {
		return m.getModelPriceFn(ctx, modelID, groupID)
	}
	return nil, nil
}

func (m *mockChannelRepository) ListModelRegistry(ctx context.Context, platform, search string) ([]domain.ModelRegistryEntry, error) {
	if m.listModelRegistryFn != nil {
		return m.listModelRegistryFn(ctx, platform, search)
	}
	return nil, nil
}

func (m *mockChannelRepository) UpsertModelRegistry(context.Context, *domain.ModelRegistryEntry, int64) (int64, error) {
	return 1, nil
}

func (m *mockChannelRepository) DeleteModelRegistry(ctx context.Context, modelID string) error {
	if m.deleteModelRegistryFn != nil {
		return m.deleteModelRegistryFn(ctx, modelID)
	}
	return nil
}

func (m *mockChannelRepository) ModelRegistryReferences(ctx context.Context, modelID string) ([]domain.ModelReference, error) {
	if m.modelRegistryReferencesFn != nil {
		return m.modelRegistryReferencesFn(ctx, modelID)
	}
	return nil, nil
}

func (m *mockChannelRepository) ListModelAliases(context.Context, string) ([]domain.ModelAliasEntry, error) {
	return nil, nil
}

func (m *mockChannelRepository) AliasConflict(ctx context.Context, alias, platform, modelID string) (string, error) {
	if m.aliasConflictFn != nil {
		return m.aliasConflictFn(ctx, alias, platform, modelID)
	}
	return "", nil
}

func (m *mockChannelRepository) ReplaceModelAliases(context.Context, string, []domain.ModelAliasEntry) error {
	return nil
}

func (m *mockChannelRepository) UpsertModelPrice(ctx context.Context, row *domain.ModelPriceRow) error {
	if m.upsertModelPriceFn != nil {
		return m.upsertModelPriceFn(ctx, row)
	}
	return nil
}

func (m *mockChannelRepository) DeleteModelPrice(context.Context, string, *int64) error {
	return nil
}

func (m *mockChannelRepository) ListModelPrices(context.Context, string) ([]domain.ModelPriceRow, error) {
	return nil, nil
}

func (m *mockChannelRepository) ListAllModelPrices(context.Context, string, *int64) ([]domain.ModelPriceListItem, error) {
	return nil, nil
}

func (m *mockChannelRepository) ListGroupModelPriceStats(ctx context.Context, groupIDs []int64) (map[int64]domain.GroupModelPriceStat, error) {
	if m.listGroupModelPriceStatsFn != nil {
		return m.listGroupModelPriceStatsFn(ctx, groupIDs)
	}
	return map[int64]domain.GroupModelPriceStat{}, nil
}

func (m *mockChannelRepository) ListPricedModelsWithoutSupply(context.Context) ([]domain.SupplyGapRow, error) {
	return nil, nil
}
