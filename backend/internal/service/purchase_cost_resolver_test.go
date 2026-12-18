//go:build unit

package service

import (
	"context"
	"encoding/json"
	"errors"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	appbilling "github.com/Wei-Shaw/sub2api/internal/app/billing"
	"github.com/Wei-Shaw/sub2api/internal/domain"
	"github.com/stretchr/testify/require"
)

type purchaseRepoStub struct {
	mockChannelRepository
	rows  []domain.PriceCost
	loads atomic.Int32
	err   error
}

func (r *purchaseRepoStub) ListPriceCosts(context.Context) ([]domain.PriceCost, error) {
	r.loads.Add(1)
	return r.rows, r.err
}

func TestPurchaseCostMatching(t *testing.T) {
	rows := []domain.PriceCost{
		{ID: 1, ModelPattern: "*"}, {ID: 2, ModelPattern: "model-*"},
		{ID: 3, ModelPattern: "model-pro*"}, {ID: 4, ModelPattern: "model-pro"},
		{ID: 5, ModelPattern: "MODEL-PRO", Vendor: "another"},
	}
	for _, tc := range []struct {
		n      int
		model  string
		id     int64
		source string
	}{
		{0, "model-pro", 0, "missing"}, {5, "", 0, "missing"},
		{5, "other", 1, "model_pattern"}, {5, "model-pro-2", 3, "model_pattern"},
		{4, " MODEL-Pro ", 4, "model_pattern"}, {5, "model-pro", 0, "ambiguous"},
	} {
		cost, source := matchPurchaseCost(rows[:tc.n], tc.model)
		require.Equal(t, tc.source, source)
		if tc.id == 0 {
			require.Nil(t, cost)
		} else {
			require.NotNil(t, cost)
			require.Equal(t, tc.id, cost.ID)
		}
	}
}

func TestPurchaseCostCache(t *testing.T) {
	ctx := context.Background()
	repo := &purchaseRepoStub{}
	s := NewChannelService(repo, nil, nil)
	lookup := func() (*domain.PriceCost, string) { return s.purchaseCosts.resolve(ctx, s, "model", nil) }
	var wg sync.WaitGroup
	for range 20 {
		wg.Go(func() { lookup() })
	}
	wg.Wait()
	require.EqualValues(t, 1, repo.loads.Load())
	row := domain.PriceCost{ID: 10, Vendor: "v", ModelPattern: "model"}
	repo.rows = []domain.PriceCost{row}
	_, err := s.UpsertPriceCost(ctx, &row)
	require.NoError(t, err)
	cost, source := lookup()
	require.Equal(t, "model_pattern", source)
	require.Equal(t, &row, cost)
	repo.err = errors.New("offline")
	require.NoError(t, s.DeletePriceCost(ctx, 10))
	for range 2 {
		cost, source = lookup()
		require.Nil(t, cost)
		require.Equal(t, "lookup_failed", source)
	}
	require.EqualValues(t, 3, repo.loads.Load())
}

func TestPurchaseCostIndependentOfSale(t *testing.T) {
	ctx := context.Background()
	basis := &domain.PriceCost{ID: 1, Currency: "USD", InputPerMTok: 2, CachedPerMTok: 0.1, DiscountPct: 25}
	row := &domain.ModelPriceRow{ModelID: "model", Currency: "USD", InputPrice: regF64(5e-6), CostID: regI64(1), FxMode: "manual"}
	s := newRegistryStub(map[string]*domain.ModelPriceRow{"model": row}, map[int64]*domain.PriceCost{1: basis})
	s.modifiersAtTime = time.Now()
	bs := &BillingService{}
	resolver := NewModelPricingResolver(s, bs)
	input := CostInput{Ctx: ctx, Model: "model", GroupID: regI64(1), Tokens: UsageTokens{InputTokens: 1_000_000}, Resolver: resolver, RateMultiplier: 1}
	check := func(wantSale, wantProfit float64) {
		t.Helper()
		cost, err := bs.CalculateCostUnified(input)
		require.NoError(t, err)
		require.InDelta(t, wantSale, cost.ActualCost, 1e-10)
		e := cost.PricingEconomics
		require.Equal(t, regF64(1.5), e.PurchaseCost)
		require.InDelta(t, wantProfit, *e.GrossProfit, 1e-10)
	}
	check(5, 3.5)
	row.InputPrice, row.MarkupPct, input.RateMultiplier = regF64(8e-6), 50, 0.1
	check(0.8, -0.7)
	// 售价用价格列显式指定（fx_auto 派生已退役）；成本基换成 USD 报价行，毛利按 FxRate 折算。
	row.InputPrice, row.FxMode, row.FxRate, row.Currency = regF64(15.75e-6), domain.PricingFxModeManual, regF64(7), "CNY"
	input.RateMultiplier = 2
	check(31.5, 21)
	s.modifiers = []domain.PriceModifier{{Scope: ModifierScopeVendorTime, Target: "model", Multiplier: 0.5, Enabled: true}}
	check(15.75, 5.25)
}

func TestPurchaseCostPatternAndSettlement(t *testing.T) {
	repo := &purchaseRepoStub{rows: []domain.PriceCost{{ID: 8, Vendor: "vendor", ModelPattern: "model*", Currency: "USD", InputPerMTok: 2}}}
	s := NewChannelService(repo, nil, nil)
	bs := &BillingService{}
	row := &domain.ModelPriceRow{FxMode: "manual"}
	resolved := &ResolvedPricing{Mode: BillingModeToken, Currency: "USD", Source: PricingSourceRegistry, registryPrice: row,
		BasePricing: &ModelPricing{CacheReadPricePerToken: 0.25e-6}}
	input := CostInput{Ctx: context.Background(), Model: "model-a", RateMultiplier: 0.5, Resolved: resolved, Resolver: NewModelPricingResolver(s, bs),
		Tokens: UsageTokens{CacheReadTokens: 1}, PurchaseUsage: &UsageTokens{InputTokens: 1}}
	cost, err := bs.CalculateCostUnified(input)
	require.NoError(t, err)
	log := appbilling.BuildUsageLog(appbilling.RecordInput{User: &User{}, APIKey: &APIKey{}, Account: &Account{}}, cost, input.RateMultiplier)
	cmd := &UsageBillingCommand{BalanceCost: cost.ActualCost}
	cmd.Normalize()
	applyCanonicalUsageBillingAmounts(log, &postUsageBillingParams{Cost: cost}, cmd)
	log = domain.NewUsageLogSnapshot(log).UsageLog()
	require.Equal(t, 0.000001, log.ActualCost)
	require.Equal(t, log.TotalCost, *log.SalesCost)
	require.Equal(t, regF64(0.000002), log.PurchaseCost)
	require.Equal(t, regF64(-0.000001), log.GrossProfit)
	var snap pricingEconomicsSnapshot
	require.NoError(t, json.Unmarshal(log.PricingSnapshot, &snap))
	require.Equal(t, "model_pattern", snap.PurchaseCostSource)
	require.Equal(t, regI64(8), snap.CostID)
	require.Equal(t, "vendor", snap.PurchaseVendor)
	row.CostID = regI64(99)
	cost, err = bs.CalculateCostUnified(input)
	require.NoError(t, err)
	require.Nil(t, cost.PricingEconomics.PurchaseCost)
	require.Nil(t, cost.PricingEconomics.GrossProfit)
	require.NoError(t, json.Unmarshal(cost.PricingEconomics.Snapshot, &snap))
	require.Equal(t, "missing_cost_id", snap.PurchaseCostSource)
}

func TestPurchaseCostMissingSale(t *testing.T) {
	logs := &openAIRecordUsageLogRepoStub{inserted: true}
	charges := &openAIRecordUsageBillingRepoStub{result: &UsageBillingApplyResult{Applied: true}}
	svc := newOpenAIRecordUsageServiceWithBillingRepoForTest(logs, charges, &openAIRecordUsageUserRepoStub{})
	repo := &purchaseRepoStub{rows: []domain.PriceCost{{ID: 1, ModelPattern: "unpriced", Currency: "USD", InputPerMTok: 2}}}
	svc.resolver = NewModelPricingResolver(NewChannelService(repo, nil, nil), svc.billingService)
	err := svc.RecordUsage(context.Background(), &OpenAIRecordUsageInput{
		Result: &OpenAIForwardResult{RequestID: "missing-sale", Model: "unpriced", Usage: OpenAIUsage{InputTokens: 1000}},
		APIKey: &APIKey{ID: 1, GroupID: regI64(4), Group: &Group{ID: 4, RateMultiplier: 1}},
		User:   &User{ID: 2}, Account: &Account{ID: 3, Type: AccountTypeAPIKey},
	})
	require.NoError(t, err)
	require.NotNil(t, charges.lastCmd)
	require.Zero(t, charges.lastCmd.BalanceCost)
	require.Zero(t, charges.lastCmd.AccountQuotaCost)
	require.NotNil(t, logs.lastLog)
	require.Zero(t, logs.lastLog.ActualCost)
	require.Equal(t, regF64(0.002), logs.lastLog.PurchaseCost)
	require.Equal(t, regF64(-0.002), logs.lastLog.GrossProfit)
}

func TestPurchaseCostFailedBindingAndFallback(t *testing.T) {
	for _, fallback := range []string{"missing", "priced"} {
		t.Run(fallback, func(t *testing.T) {
			logs := &openAIRecordUsageLogRepoStub{inserted: true}
			charges := &openAIRecordUsageBillingRepoStub{}
			svc := newOpenAIRecordUsageServiceWithBillingRepoForTest(logs, charges, &openAIRecordUsageUserRepoStub{})
			repo := &purchaseRepoStub{rows: []domain.PriceCost{{ID: 1, ModelPattern: "broken", Currency: "USD", InputPerMTok: 99}}}
			var tried []string
			repo.getModelPriceFn = func(_ context.Context, model string, _ *int64) (*domain.ModelPriceRow, error) {
				tried = append(tried, model)
				switch model {
				case "broken":
					return &domain.ModelPriceRow{ModelID: model, Currency: "CNY", FxMode: "fx_auto", FxRate: regF64(7), CostID: regI64(99)}, nil
				case "priced":
					return &domain.ModelPriceRow{ModelID: model, Currency: "USD", InputPrice: regF64(4e-6), CostID: regI64(2)}, nil
				}
				return nil, nil
			}
			cs := NewChannelService(repo, nil, nil)
			cs.costs = map[int64]*domain.PriceCost{2: {ID: 2, Currency: "USD", InputPerMTok: 1}}
			svc.resolver = NewModelPricingResolver(cs, svc.billingService)
			err := svc.RecordUsage(context.Background(), &OpenAIRecordUsageInput{
				Result: &OpenAIForwardResult{RequestID: "test-fallback", BillingModel: "broken", Model: fallback, Usage: OpenAIUsage{InputTokens: 1000}},
				APIKey: &APIKey{ID: 1, GroupID: regI64(4), Group: &Group{ID: 4, RateMultiplier: 1}},
				User:   &User{ID: 2}, Account: &Account{ID: 3, Type: AccountTypeAPIKey},
			})
			require.NoError(t, err)
			require.Equal(t, []string{"broken", fallback}, tried)
			require.Zero(t, repo.loads.Load(), "显式绑定不能降级为同名报价")
			require.NotNil(t, logs.lastLog)
			var snap pricingEconomicsSnapshot
			require.NoError(t, json.Unmarshal(logs.lastLog.PricingSnapshot, &snap))
			if fallback == "missing" {
				require.Equal(t, "missing_cost_id", snap.PurchaseCostSource)
				require.Equal(t, regI64(99), snap.CostID)
				require.Zero(t, charges.lastCmd.BalanceCost)
				require.Nil(t, logs.lastLog.PurchaseCost)
				require.Nil(t, logs.lastLog.GrossProfit)
				return
			}
			require.Equal(t, regI64(2), snap.CostID)
			require.Equal(t, 0.004, charges.lastCmd.BalanceCost)
			require.Equal(t, regF64(0.001), logs.lastLog.PurchaseCost)
			require.Equal(t, regF64(0.003), logs.lastLog.GrossProfit)
		})
	}
}

func TestPurchaseCostNullAndFX(t *testing.T) {
	quote := &domain.PriceCost{ID: 1, Currency: "CNY", InputPerMTok: 7, MissingCachedPrice: true}
	resolved := &ResolvedPricing{Mode: BillingModeToken, registryPrice: &domain.ModelPriceRow{CostID: regI64(1)}}
	input := CostInput{Tokens: UsageTokens{InputTokens: 1_000_000}}
	build := func() *domain.PricingEconomics {
		return BuildPricingEconomics(resolved, input, &CostBreakdown{ActualCost: 3, PricingCurrency: "USD"}, quote)
	}
	e := build()
	require.Equal(t, regF64(7), e.PurchaseCost)
	require.Nil(t, e.GrossProfit)
	resolved.registryPrice.FxRate = regF64(7)
	require.Equal(t, regF64(2), build().GrossProfit)
	input.Tokens.CacheReadTokens = 10
	require.Nil(t, build().PurchaseCost)
	quote.MissingCachedPrice = false
	quote.DiscountPct = 100
	require.Equal(t, regF64(0), build().PurchaseCost)
	quote.Currency = "EUR"
	require.Nil(t, build().PurchaseCost)
	quote.Currency = "USD"
	resolved.Mode = BillingModeImage
	require.Nil(t, build().PurchaseCost)
}
