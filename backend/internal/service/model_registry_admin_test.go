//go:build unit

package service

import (
	"context"
	"testing"

	"github.com/Wei-Shaw/sub2api/internal/domain"
	"github.com/stretchr/testify/require"
)

func registryStub(models []domain.ModelRegistryEntry) *ChannelService {
	return &ChannelService{
		repo: &mockChannelRepository{
			listModelRegistryFn: func(context.Context, string, string) ([]domain.ModelRegistryEntry, error) {
				return models, nil
			},
		},
	}
}

// 规则 2：一行价格都没有 → 拒绝（历史上这种行会把请求按 0 元结算）。
func TestUpsertModelPriceRejectsEmptyRow(t *testing.T) {
	svc := registryStub([]domain.ModelRegistryEntry{{ID: "m-1", Platform: "openai", Enabled: true}})
	err := svc.UpsertModelPrice(context.Background(), &domain.ModelPriceRow{ModelID: "m-1"})
	require.ErrorIs(t, err, ErrEmptyPriceRow)
}

// 规则 1：未登记模型禁止配价。
func TestUpsertModelPriceRejectsUnregisteredModel(t *testing.T) {
	svc := registryStub(nil)
	price := 1e-6
	err := svc.UpsertModelPrice(context.Background(), &domain.ModelPriceRow{ModelID: "ghost", InputPrice: &price})
	require.ErrorIs(t, err, ErrModelNotRegistered)
}

// fx_auto 已退役：写入时归一为 manual，售价列即最终价；成本基引用保留给采购快照。
func TestUpsertModelPriceNormalizesRetiredFxAutoToManual(t *testing.T) {
	svc := registryStub([]domain.ModelRegistryEntry{{ID: "m-1", Platform: "openai", Enabled: true}})
	price := 1e-6
	row := &domain.ModelPriceRow{
		ModelID: "m-1", InputPrice: &price, FxMode: "fx_auto",
		CostID: regI64(3), FxRate: regF64(7), MarkupPct: 10,
	}
	err := svc.UpsertModelPrice(context.Background(), row)
	require.NoError(t, err)
	require.Equal(t, domain.PricingFxModeManual, row.FxMode)
	require.Equal(t, regI64(3), row.CostID)
	require.Equal(t, regF64(7), row.FxRate)
}

// 正常行（手工价）应通过校验。
func TestUpsertModelPriceAcceptsManualRow(t *testing.T) {
	svc := registryStub([]domain.ModelRegistryEntry{{ID: "m-1", Platform: "openai", Enabled: true}})
	price := 1e-6
	err := svc.UpsertModelPrice(context.Background(), &domain.ModelPriceRow{
		ModelID: "m-1", InputPrice: &price, FxMode: domain.PricingFxModeManual,
	})
	require.NoError(t, err)
}

func TestUpsertModelPriceValidatesContextTiers(t *testing.T) {
	svc := registryStub([]domain.ModelRegistryEntry{{ID: "m-1", Platform: "openai", Enabled: true}})
	price := 1e-6

	err := svc.UpsertModelPrice(context.Background(), &domain.ModelPriceRow{
		ModelID: "m-1", InputPrice: &price, FxMode: domain.PricingFxModeManual,
		ContextTiers: []byte(`[{"min":100,"max":100,"multiplier":2}]`),
	})
	require.ErrorIs(t, err, ErrInvalidContextTier)

	err = svc.UpsertModelPrice(context.Background(), &domain.ModelPriceRow{
		ModelID: "m-1", InputPrice: &price, FxMode: domain.PricingFxModeManual,
		ContextTiers: []byte(`[{"min":0,"max":100000,"multiplier":1},{"min":100000,"max":null,"multiplier":5}]`),
	})
	require.NoError(t, err)
}

// 规则 3：别名已指向别的模型 → 整体拒绝。
func TestReplaceModelAliasesRejectsConflict(t *testing.T) {
	svc := &ChannelService{repo: &mockChannelRepository{
		aliasConflictFn: func(context.Context, string, string, string) (string, error) { return "other-model", nil },
	}}
	err := svc.ReplaceModelAliases(context.Background(), "m-1", []domain.ModelAliasEntry{{Alias: "a", Platform: "openai"}})
	require.ErrorIs(t, err, ErrInvalidInput)
}

// retired 与 enabled 不能同时为真。
func TestUpsertModelRegistryRejectsRetiredEnabled(t *testing.T) {
	svc := registryStub(nil)
	err := svc.UpsertModelRegistry(context.Background(), &domain.ModelRegistryEntry{
		ID: "m-1", Platform: "openai", Retired: true, Enabled: true,
	}, 0)
	require.ErrorIs(t, err, ErrRetiredModelEnabled)
}

// 官方价 × 倍率：派生售价写回价格列，不再保留 fx_auto 成本派生。
func TestUpsertModelPriceOfficialModeDerivesFromOfficial(t *testing.T) {
	official := &domain.ModelOfficialPrice{
		BillingMode: "token", Currency: "USD",
		InputPrice: regF64(2e-6), OutputPrice: regF64(8e-6), CacheReadPrice: regF64(0.2e-6),
	}
	var saved *domain.ModelPriceRow
	svc := &ChannelService{repo: &mockChannelRepository{
		listModelRegistryFn: func(context.Context, string, string) ([]domain.ModelRegistryEntry, error) {
			return []domain.ModelRegistryEntry{{ID: "m-1", Platform: "openai", Enabled: true, OfficialPrice: official}}, nil
		},
		upsertModelPriceFn: func(_ context.Context, row *domain.ModelPriceRow) error {
			saved = row
			return nil
		},
	}}
	err := svc.UpsertModelPrice(context.Background(), &domain.ModelPriceRow{
		ModelID: "m-1", PriceMode: domain.ModelPriceModeOfficial, PriceMultiplier: 1.5,
		FxMode: "fx_auto", CostID: regI64(3), FxRate: regF64(7), MarkupPct: 10,
	})
	require.NoError(t, err)
	require.NotNil(t, saved)
	require.Equal(t, domain.ModelPriceModeOfficial, saved.PriceMode)
	require.InDelta(t, 1.5, saved.PriceMultiplier, 1e-12)
	require.InDelta(t, 3e-6, *saved.InputPrice, 1e-15)
	require.InDelta(t, 12e-6, *saved.OutputPrice, 1e-15)
	require.InDelta(t, 0.3e-6, *saved.CacheReadPrice, 1e-15)
	require.Nil(t, saved.CacheWritePrice)
	require.Equal(t, domain.PricingFxModeManual, saved.FxMode)
	require.Equal(t, regI64(3), saved.CostID, "成本基引用保留给采购/毛利快照")
	require.Equal(t, regF64(7), saved.FxRate)
	require.Equal(t, "USD", saved.Currency)
	require.Equal(t, "token", saved.BillingMode)
}

// 模型没有官方价时，选 official 模式必须拒绝。
func TestUpsertModelPriceOfficialModeRequiresOfficialPrice(t *testing.T) {
	svc := registryStub([]domain.ModelRegistryEntry{{ID: "m-1", Platform: "openai", Enabled: true}})
	err := svc.UpsertModelPrice(context.Background(), &domain.ModelPriceRow{
		ModelID: "m-1", PriceMode: domain.ModelPriceModeOfficial, PriceMultiplier: 2,
	})
	require.ErrorIs(t, err, ErrOfficialPriceMissing)
}

func TestNormalizeModelReasoningLevels(t *testing.T) {
	levels, def, err := normalizeModelReasoningLevels([]string{" Low ", "MEDIUM", "low", "", "high"}, " Medium ")
	require.NoError(t, err)
	require.Equal(t, []string{"low", "medium", "high"}, levels)
	require.Equal(t, "medium", def)

	// supported 为空 → 固定档（default 可独立存在）。
	levels, def, err = normalizeModelReasoningLevels(nil, "HIGH")
	require.NoError(t, err)
	require.Empty(t, levels)
	require.Equal(t, "high", def)

	// supported 非空但 default 不在列表 → 拒绝。
	_, _, err = normalizeModelReasoningLevels([]string{"low", "high"}, "max")
	require.ErrorIs(t, err, ErrInvalidInput)

	// 两者都为空 → 不支持思考/未配置。
	levels, def, err = normalizeModelReasoningLevels([]string{"", "  "}, "")
	require.NoError(t, err)
	require.Empty(t, levels)
	require.Empty(t, def)
}

func TestModelReasoningConfigCandidatesAndDefaultInjection(t *testing.T) {
	svc := &ChannelService{repo: &mockChannelRepository{
		getModelReasoningConfigFn: func(_ context.Context, modelID string) (*domain.ModelReasoningConfig, error) {
			if modelID == "gpt-6-astra" {
				return &domain.ModelReasoningConfig{
					ModelID:                  "gpt-6-astra",
					SupportedReasoningLevels: []string{"low", "medium", "high", "xhigh", "max", "ultra"},
					DefaultReasoningLevel:    "low",
				}, nil
			}
			return nil, nil
		},
	}}

	body := svc.applyDefaultReasoningEffortToOpenAIResponsesBody(context.Background(), []byte(`{"model":"gpt-6-astra","input":"hi"}`), "openai/gpt-6-astra-max")
	require.Contains(t, string(body), `"reasoning":{"effort":"low"}`)

	// 客户端已显式指定 effort → 不覆盖。
	explicit := []byte(`{"model":"gpt-6-astra","reasoning":{"effort":"high"},"input":"hi"}`)
	got := svc.applyDefaultReasoningEffortToOpenAIResponsesBody(context.Background(), explicit, "gpt-6-astra")
	require.JSONEq(t, string(explicit), string(got))

	// 仅有 reasoning.summary 没有 effort → 仍视为未指定，注入默认档。
	summaryOnly := []byte(`{"model":"gpt-6-astra","reasoning":{"summary":"auto"},"input":"hi"}`)
	got = svc.applyDefaultReasoningEffortToOpenAIResponsesBody(context.Background(), summaryOnly, "gpt-6-astra")
	require.Contains(t, string(got), `"effort":"low"`)
	require.Contains(t, string(got), `"summary":"auto"`)

	// 未配置模型 → 不改写。
	untouched := []byte(`{"model":"unknown","input":"hi"}`)
	require.JSONEq(t, string(untouched), string(svc.applyDefaultReasoningEffortToOpenAIResponsesBody(context.Background(), untouched, "unknown")))
}

func TestModelReasoningConfigFallsBackToAliasTarget(t *testing.T) {
	svc := &ChannelService{repo: &mockChannelRepository{
		getModelReasoningConfigFn: func(_ context.Context, modelID string) (*domain.ModelReasoningConfig, error) {
			if modelID == "k3" {
				return &domain.ModelReasoningConfig{
					ModelID:                  "k3",
					SupportedReasoningLevels: []string{"low", "medium", "high", "xhigh", "max"},
					DefaultReasoningLevel:    "high",
				}, nil
			}
			return nil, nil
		},
		lookupModelAliasTargetFn: func(_ context.Context, alias string) (string, error) {
			if alias == "kimi-k3" {
				return "k3", nil
			}
			return "", nil
		},
	}}

	cfg := svc.GetModelReasoningConfig(context.Background(), "kimi-k3")
	require.NotNil(t, cfg)
	require.Equal(t, "k3", cfg.ModelID)
	require.Equal(t, "high", cfg.DefaultReasoningLevel)
}

// 手动固定价：保留价格列原值，PriceMultiplier 归一为 1。
func TestUpsertModelPriceManualModeKeepsTypedPrices(t *testing.T) {
	official := &domain.ModelOfficialPrice{InputPrice: regF64(2e-6), OutputPrice: regF64(8e-6)}
	var saved *domain.ModelPriceRow
	svc := &ChannelService{repo: &mockChannelRepository{
		listModelRegistryFn: func(context.Context, string, string) ([]domain.ModelRegistryEntry, error) {
			return []domain.ModelRegistryEntry{{ID: "m-1", Platform: "openai", Enabled: true, OfficialPrice: official}}, nil
		},
		upsertModelPriceFn: func(_ context.Context, row *domain.ModelPriceRow) error {
			saved = row
			return nil
		},
	}}
	err := svc.UpsertModelPrice(context.Background(), &domain.ModelPriceRow{
		ModelID: "m-1", PriceMode: domain.ModelPriceModeManual, PriceMultiplier: 2.5,
		InputPrice: regF64(1e-6), OutputPrice: regF64(4e-6), FxMode: domain.PricingFxModeManual,
	})
	require.NoError(t, err)
	require.Equal(t, domain.ModelPriceModeManual, saved.PriceMode)
	require.InDelta(t, 1.0, saved.PriceMultiplier, 1e-12)
	require.InDelta(t, 1e-6, *saved.InputPrice, 1e-15)
	require.InDelta(t, 4e-6, *saved.OutputPrice, 1e-15)
}

// 删除模型：引用存在时拒绝并带引用信息；无引用时删除并清缓存。
func TestDeleteModelRegistryRejectsReferences(t *testing.T) {
	deleted := false
	svc := &ChannelService{repo: &mockChannelRepository{
		modelRegistryReferencesFn: func(context.Context, string) ([]domain.ModelReference, error) {
			return []domain.ModelReference{{Kind: "account_mapping", Ref: "account #3 (test)"}}, nil
		},
		deleteModelRegistryFn: func(context.Context, string) error {
			deleted = true
			return nil
		},
	}}
	err := svc.DeleteModelRegistry(context.Background(), "m-1")
	require.Error(t, err)
	require.Contains(t, err.Error(), "account_mapping")
	require.False(t, deleted)
}

func TestDeleteModelRegistryDeletesWhenNoReferences(t *testing.T) {
	deletedID := ""
	svc := &ChannelService{repo: &mockChannelRepository{
		modelRegistryReferencesFn: func(context.Context, string) ([]domain.ModelReference, error) { return nil, nil },
		deleteModelRegistryFn: func(_ context.Context, id string) error {
			deletedID = id
			return nil
		},
	}}
	require.NoError(t, svc.DeleteModelRegistry(context.Background(), "  m-1  "))
	require.Equal(t, "m-1", deletedID)
}
