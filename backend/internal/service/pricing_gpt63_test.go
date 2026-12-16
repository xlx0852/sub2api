package service

import (
	"context"
	"testing"

	"github.com/Wei-Shaw/sub2api/internal/domain"
	"github.com/stretchr/testify/require"
)

func TestGPT63AstraLongContextBilling(t *testing.T) {
	svc := &BillingService{}
	base := &ModelPricing{InputPricePerToken: 8e-6, CacheReadPricePerToken: 0.4e-6, CacheCreationPricePerToken: 10e-6, OutputPricePerToken: 40e-6}
	intervalPrice := 12e-6
	for _, tc := range []struct {
		name      string
		model     string
		tokens    UsageTokens
		disabled  bool
		intervals []PricingInterval
		want      float64
	}{
		{"at threshold", "gpt-6.3-astra", UsageTokens{InputTokens: 272000, OutputTokens: 100}, false, nil, 2.18},
		{"over threshold", "gpt-6.3-astra", UsageTokens{InputTokens: 272001, OutputTokens: 100}, false, nil, 4.358016},
		{"cached", "gpt-6.3-astra", UsageTokens{InputTokens: 4928, CacheReadTokens: 457333, OutputTokens: 169}, false, nil, 0.4548544},
		{"uncached", "gpt-6.3-astra", UsageTokens{InputTokens: 455992, OutputTokens: 801}, false, nil, 7.343932},
		{"cache write", "gpt-6.3-astra-xhigh", UsageTokens{InputTokens: 272000, CacheCreationTokens: 1}, false, nil, 4.35202},
		{"dated", "openai/gpt-6.3-astra-2026-12-17", UsageTokens{InputTokens: 300000}, false, nil, 4.8},
		{"disabled", "gpt-6.3-astra", UsageTokens{InputTokens: 300000}, true, nil, 2.4},
		{"explicit interval", "gpt-6.3-astra", UsageTokens{InputTokens: 300000}, false, []PricingInterval{{MinTokens: 272001, InputPrice: &intervalPrice}}, 3.6},
		{"unknown sibling", "gpt-6.3-nova", UsageTokens{InputTokens: 300000}, false, nil, 2.4},
		{"unknown suffix", "gpt-6.3-astra-custom", UsageTokens{InputTokens: 300000}, false, nil, 2.4},
	} {
		t.Run(tc.name, func(t *testing.T) {
			enabled := !tc.disabled
			cost, err := svc.CalculateCostUnified(CostInput{
				Ctx: context.Background(), Model: tc.model, Tokens: tc.tokens, RateMultiplier: 0.2,
				Resolver: NewModelPricingResolver(nil, svc), LongContextBillingEnabled: &enabled,
				Resolved: &ResolvedPricing{Mode: BillingModeToken, BasePricing: base, Intervals: tc.intervals},
			})
			require.NoError(t, err)
			require.InDelta(t, tc.want, cost.TotalCost, 1e-10)
			require.Equal(t, domain.QuantizeUsageBillingAmount(tc.want*0.2), domain.QuantizeUsageBillingAmount(cost.ActualCost))
			require.Zero(t, base.LongContextInputThreshold)
		})
	}
}
