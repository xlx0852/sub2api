package service

import (
	"context"
	"encoding/json"
	"math"
	"os"
	"testing"

	"github.com/Wei-Shaw/sub2api/internal/domain"
)

// coverage-audit 快照（tools/model-registry/coverage-audit-20261106.json）记录了
// legacy 链对每个缺口模型的逐字段解析结果；迁移 220 把这些原值物化为
// model_prices 默认行。本测试保证「行 → modelPriceRowToPricing → ModelPricing」
// 与快照一致（含 NULL priority 回落标准价、NULL cache_write = 免费的语义），
// 即回填行的生效计费 == 迁移前 legacy 链的生效计费。
func TestBackfilledDefaultRowsReproduceLegacyPrices(t *testing.T) {
	fixturePath := "../../../tools/model-registry/coverage-audit-20261106.json"
	raw, err := os.ReadFile(fixturePath)
	if err != nil {
		t.Skipf("coverage audit fixture not available: %v", err)
	}
	var payload struct {
		Data struct {
			Entries []struct {
				Model       string  `json:"model"`
				Status      string  `json:"status"`
				LegacyPrice *struct {
					InputPerToken       float64 `json:"input_per_token"`
					OutputPerToken      float64 `json:"output_per_token"`
					CacheReadPerToken   float64 `json:"cache_read_per_token"`
					CacheWritePerToken  float64 `json:"cache_write_per_token"`
					InputPriorityToken  float64 `json:"input_priority_per_token"`
					OutputPriorityToken float64 `json:"output_priority_per_token"`
					Currency            string  `json:"currency"`
				} `json:"legacy_price"`
			} `json:"entries"`
		} `json:"data"`
	}
	if err := json.Unmarshal(raw, &payload); err != nil {
		t.Fatalf("parse fixture: %v", err)
	}

	svc := &ChannelService{}
	ctx := context.Background()
	checked := 0
	for _, entry := range payload.Data.Entries {
		if entry.Status != CoverageStatusWouldFailClosed || entry.LegacyPrice == nil {
			continue
		}
		leg := entry.LegacyPrice
		row := &domain.ModelPriceRow{
			ModelID:     entry.Model,
			BillingMode: string(BillingModeToken),
			Currency:    leg.Currency,
			FxMode:      string(domain.PricingFxModeManual),
			InputPrice:  floatPtr(leg.InputPerToken),
			OutputPrice: floatPtr(leg.OutputPerToken),
		}
		if leg.CacheReadPerToken != 0 {
			row.CacheReadPrice = floatPtr(leg.CacheReadPerToken)
		}
		if leg.CacheWritePerToken != 0 {
			row.CacheWritePrice = floatPtr(leg.CacheWritePerToken)
		}
		if leg.InputPriorityToken != 0 {
			row.InputPricePriority = floatPtr(leg.InputPriorityToken)
		}
		if leg.OutputPriorityToken != 0 {
			row.OutputPricePriority = floatPtr(leg.OutputPriorityToken)
		}

		pricing, err := svc.modelPriceRowToPricing(ctx, row)
		if err != nil {
			t.Fatalf("%s: convert: %v", entry.Model, err)
		}
		if pricing.InputPricePerToken != leg.InputPerToken ||
			pricing.OutputPricePerToken != leg.OutputPerToken ||
			math.Abs(pricing.CacheReadPricePerToken-leg.CacheReadPerToken) > 0 ||
			math.Abs(pricing.CacheCreationPricePerToken-leg.CacheWritePerToken) > 0 {
			t.Fatalf("%s: token prices diverge from snapshot: %+v vs legacy %+v", entry.Model, pricing, *leg)
		}
		// priority：行里 NULL 时 converter 回落到标准价——计费上与 legacy 的
		// 「无 priority 价」等价（usePriorityServiceTierPricing 取到的值相同）。
		wantInputPriority := leg.InputPriorityToken
		if wantInputPriority == 0 {
			wantInputPriority = leg.InputPerToken
		}
		wantOutputPriority := leg.OutputPriorityToken
		if wantOutputPriority == 0 {
			wantOutputPriority = leg.OutputPerToken
		}
		if pricing.InputPricePerTokenPriority != wantInputPriority ||
			pricing.OutputPricePerTokenPriority != wantOutputPriority {
			t.Fatalf("%s: priority prices diverge: %v/%v want %v/%v", entry.Model,
				pricing.InputPricePerTokenPriority, pricing.OutputPricePerTokenPriority,
				wantInputPriority, wantOutputPriority)
		}
		checked++
	}
	if checked == 0 {
		t.Fatal("fixture contained no would_fail_closed entries to verify")
	}
	t.Logf("verified %d backfilled rows reproduce legacy prices", checked)
}
