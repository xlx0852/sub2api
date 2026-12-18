package service

import (
	"encoding/json"
	"math"
	"time"

	"github.com/Wei-Shaw/sub2api/internal/domain"
	"github.com/shopspring/decimal"
)

// pricingEconomicsSnapshot is the P0 audit payload persisted alongside one
// usage_logs row. It intentionally contains configuration facts, not request
// content or credential material.
type pricingEconomicsSnapshot struct {
	Source             string   `json:"source,omitempty"`
	Model              string   `json:"model,omitempty"`
	GroupID            *int64   `json:"group_id,omitempty"`
	Currency           string   `json:"currency,omitempty"`
	BillingMode        string   `json:"billing_mode,omitempty"`
	RateMultiplier     float64  `json:"rate_multiplier,omitempty"`
	PricingRowID       *int64   `json:"pricing_row_id,omitempty"`
	PriceVersion       *int64   `json:"price_version,omitempty"`
	FxMode             string   `json:"fx_mode,omitempty"`
	CostID             *int64   `json:"cost_id,omitempty"`
	FxRate             *float64 `json:"fx_rate,omitempty"`
	MarkupPct          *float64 `json:"markup_pct,omitempty"`
	CostDiscountPct    *float64 `json:"cost_discount_pct,omitempty"`
	PurchaseCostSource string   `json:"purchase_cost_source"`
	PurchaseVendor     string   `json:"purchase_vendor,omitempty"`
	PurchasePattern    string   `json:"purchase_pattern,omitempty"`
	CapturedAt         string   `json:"captured_at,omitempty"`
}

// BuildPricingEconomics 独立记录销售额和采购原币成本。成本不可用不影响扣款。
func BuildPricingEconomics(
	resolved *ResolvedPricing,
	input CostInput,
	cost *CostBreakdown,
	costBasis *domain.PriceCost,
) *domain.PricingEconomics {
	if cost == nil {
		return nil
	}
	sales := cost.TotalCost
	economics := &domain.PricingEconomics{SalesCost: &sales}

	var row *domain.ModelPriceRow
	if resolved != nil {
		row = resolved.registryPrice
	}

	currency := string(domain.NormalizePricingCurrency(string(cost.PricingCurrency)))
	if cost.PricingCurrency == "" && resolved != nil {
		currency = string(domain.NormalizePricingCurrency(string(resolved.Currency)))
	}
	snapshot := pricingEconomicsSnapshot{
		Source:         resolvedSource(resolved),
		Model:          input.Model,
		GroupID:        input.GroupID,
		Currency:       currency,
		BillingMode:    cost.BillingMode,
		RateMultiplier: input.RateMultiplier,
		CapturedAt:     time.Now().UTC().Format(time.RFC3339Nano),
	}
	if resolved != nil && resolved.Mode != "" && snapshot.BillingMode == "" {
		snapshot.BillingMode = string(resolved.Mode)
	}
	if row != nil {
		snapshot.PricingRowID = pricingInt64Ptr(row.ID)
		snapshot.PriceVersion = pricingInt64Ptr(row.Version)
		snapshot.FxMode = row.FxMode
		if row.CostID != nil {
			cp := *row.CostID
			snapshot.CostID = &cp
		}
		if validPurchaseFX(row.FxRate) {
			r := *row.FxRate
			snapshot.FxRate = &r
		}
		m := row.MarkupPct
		snapshot.MarkupPct = &m
	}
	snapshot.PurchaseCostSource = "unsupported"
	if snapshot.BillingMode == string(BillingModeToken) && input.Tokens.ImageInputTokens == 0 && input.Tokens.ImageOutputTokens == 0 {
		basis, source := resolvePurchaseBasis(input, snapshot.CostID, costBasis)
		snapshot.PurchaseCostSource = source
		if basis != nil {
			snapshot.CostID = pricingInt64Ptr(basis.ID)
			snapshot.PurchaseVendor, snapshot.PurchasePattern = basis.Vendor, basis.ModelPattern
			if amount := calculatePurchaseCost(basis, input.Tokens); amount != nil {
				cur := string(basis.Currency)
				economics.PurchaseCost, economics.PurchaseCurrency = amount, &cur
				snapshot.CostDiscountPct = &basis.DiscountPct
				if currency != cur {
					economics.PurchaseFxRate = snapshot.FxRate
				}
				economics.GrossProfit = purchaseProfit(cost.ActualCost, currency, *amount, cur, economics.PurchaseFxRate)
			} else {
				snapshot.PurchaseCostSource = "incomplete_quote"
			}
		}
	}

	encoded, err := json.Marshal(snapshot)
	if err == nil {
		economics.Snapshot = encoded
	}
	return economics
}

func resolvePurchaseBasis(input CostInput, id *int64, basis *domain.PriceCost) (*domain.PriceCost, string) {
	if basis != nil {
		if id != nil && basis.ID != *id {
			return nil, "missing_cost_id"
		}
		return basis, "cost_id"
	}
	if input.Resolver == nil || input.Resolver.channelService == nil {
		return nil, "missing"
	}
	s := input.Resolver.channelService
	return s.purchaseCosts.resolve(input.Ctx, s, input.Model, id)
}

// 单价按百万 Token，输入、输出、缓存读写是互斥桶。采购只用供应商折扣。
func calculatePurchaseCost(cost *domain.PriceCost, t UsageTokens) *float64 {
	if cost == nil || (cost.Currency != domain.PricingCurrencyUSD && cost.Currency != domain.PricingCurrencyCNY) ||
		cost.DiscountPct < 0 || cost.DiscountPct > 100 || math.IsNaN(cost.DiscountPct) {
		return nil
	}
	var raw decimal.Decimal
	for _, bucket := range []struct {
		count   int
		unit    float64
		missing bool
	}{
		{t.InputTokens, cost.InputPerMTok, false},
		{t.OutputTokens, cost.OutputPerMTok, cost.MissingOutputPrice},
		{t.CacheReadTokens, cost.CachedPerMTok, cost.MissingCachedPrice},
		{t.CacheCreationTokens, cost.CacheWritePerMTok, cost.MissingWritePrice},
	} {
		if bucket.count == 0 {
			continue
		}
		if bucket.count < 0 || bucket.missing || bucket.unit < 0 || math.IsNaN(bucket.unit) || math.IsInf(bucket.unit, 0) {
			return nil
		}
		raw = raw.Add(decimal.NewFromInt(int64(bucket.count)).Mul(decimal.NewFromFloat(bucket.unit)))
	}
	total := raw.Mul(decimal.NewFromInt(100).Sub(decimal.NewFromFloat(cost.DiscountPct))).Shift(-8)
	return snapshotAmount(total)
}

// 新快照不能因超出 NUMERIC(20,10) 的范围而使原扣款事务回滚。
func snapshotAmount(value decimal.Decimal) *float64 {
	amount := value.Round(10).InexactFloat64()
	if math.Abs(amount) >= 1e10 {
		return nil
	}
	return &amount
}

func validPurchaseFX(rate *float64) bool {
	return rate != nil && *rate > 0 && *rate < 1e6
}

// 汇率方向固定为 CNY/USD；不同币种没有汇率时只保留采购原币金额。
func purchaseProfit(actual float64, saleCurrency string, purchase float64, purchaseCurrency string, rate *float64) *float64 {
	if !domain.IsSupportedPricingCurrency(saleCurrency) || !domain.IsSupportedPricingCurrency(purchaseCurrency) || math.IsNaN(actual) || math.IsInf(actual, 0) {
		return nil
	}
	converted := decimal.NewFromFloat(purchase)
	if saleCurrency != purchaseCurrency {
		if !validPurchaseFX(rate) {
			return nil
		}
		if saleCurrency == string(domain.PricingCurrencyCNY) {
			converted = converted.Mul(decimal.NewFromFloat(*rate))
		} else {
			converted = converted.Div(decimal.NewFromFloat(*rate))
		}
	}
	return snapshotAmount(decimal.NewFromFloat(actual).Sub(converted))
}

func resolvedSource(resolved *ResolvedPricing) string {
	if resolved == nil {
		return ""
	}
	return resolved.Source
}

func pricingInt64Ptr(v int64) *int64 {
	if v == 0 {
		return nil
	}
	return &v
}
