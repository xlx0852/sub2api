package service

import (
	"encoding/json"
	"time"

	"github.com/Wei-Shaw/sub2api/internal/domain"
)

// pricingEconomicsSnapshot is the P0 audit payload persisted alongside one
// usage_logs row. It intentionally contains configuration facts, not request
// content or credential material.
type pricingEconomicsSnapshot struct {
	Source          string   `json:"source,omitempty"`
	Model           string   `json:"model,omitempty"`
	GroupID         *int64   `json:"group_id,omitempty"`
	Currency        string   `json:"currency,omitempty"`
	BillingMode     string   `json:"billing_mode,omitempty"`
	RateMultiplier  float64  `json:"rate_multiplier,omitempty"`
	PricingRowID    *int64   `json:"pricing_row_id,omitempty"`
	PriceVersion    *int64   `json:"price_version,omitempty"`
	FxMode          string   `json:"fx_mode,omitempty"`
	CostID          *int64   `json:"cost_id,omitempty"`
	FxRate          *float64 `json:"fx_rate,omitempty"`
	MarkupPct       *float64 `json:"markup_pct,omitempty"`
	CostDiscountPct *float64 `json:"cost_discount_pct,omitempty"`
	CapturedAt      string   `json:"captured_at,omitempty"`
}

// BuildPricingEconomics derives the P0 sales/purchase/profit snapshot from the
// exact price row and token buckets used by this request. Purchase cost is
// calculated only when an explicit fx_auto cost basis is available; otherwise
// it stays nil so missing cost data can never be mistaken for zero cost.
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
		if row.FxRate != nil {
			r := *row.FxRate
			snapshot.FxRate = &r
		}
		m := row.MarkupPct
		snapshot.MarkupPct = &m
	}
	if costBasis != nil {
		cur := string(domain.NormalizePricingCurrency(string(costBasis.Currency)))
		economics.PurchaseCurrency = &cur
		discount := costBasis.DiscountPct
		snapshot.CostDiscountPct = &discount
	}

	// Purchase cost is only valid for fx_auto rows with an explicit cost basis.
	// The same rate used to derive the sell price is captured so P0 does not
	// silently apply a different exchange assumption.
	if row != nil && NormalizePricingFxMode(row.FxMode) == FxModeAuto && row.FxRate != nil &&
		row.CostID != nil && costBasis != nil && *row.FxRate > 0 {
		purchaseCost, rate := calculatePurchaseCost(costBasis, input.Tokens, row.MarkupPct, *row.FxRate)
		if purchaseCost != nil {
			economics.PurchaseCost = purchaseCost
			economics.PurchaseFxRate = &rate
			// gross_profit is denominated in the sell-price currency.
			sellCurrency := domain.NormalizePricingCurrency(currency)
			converted := *purchaseCost
			if costBasis.Currency == domain.PricingCurrencyUSD && sellCurrency == domain.PricingCurrencyCNY {
				converted *= rate
			}
			profit := cost.ActualCost - converted
			economics.GrossProfit = &profit
		}
	}

	encoded, err := json.Marshal(snapshot)
	if err == nil {
		economics.Snapshot = encoded
	}
	return economics
}

func calculatePurchaseCost(cost *domain.PriceCost, tokens UsageTokens, markupPct, fxRate float64) (*float64, float64) {
	if cost == nil || fxRate <= 0 {
		return nil, 0
	}
	costCurrency := domain.NormalizePricingCurrency(string(cost.Currency))
	discountFactor := 1 - cost.DiscountPct/100
	// PriceCost values are per million tokens. Token buckets are mutually
	// exclusive for the normalized provider usage; do not count cache tokens as
	// regular input again.
	raw := float64(tokens.InputTokens)*cost.InputPerMTok +
		float64(tokens.CacheReadTokens)*cost.CachedPerMTok +
		float64(tokens.OutputTokens)*cost.OutputPerMTok +
		float64(tokens.CacheCreationTokens)*cost.CacheWritePerMTok
	switch costCurrency {
	case domain.PricingCurrencyUSD:
		total := raw * discountFactor * (1 + markupPct/100) / 1_000_000
		return &total, fxRate
	case domain.PricingCurrencyCNY:
		total := raw * discountFactor * (1 + markupPct/100) / 1_000_000
		return &total, fxRate
	default:
		return nil, 0
	}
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

func pricingStringPtr(v string) *string {
	if v == "" {
		return nil
	}
	return &v
}
