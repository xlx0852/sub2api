//go:build unit

package service

import (
	"testing"

	"github.com/Wei-Shaw/sub2api/internal/pkg/claude"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

const (
	opus5InputPricePerToken         = 5e-6
	opus5OutputPricePerToken        = 25e-6
	opus5CacheCreationPricePerToken = 6.25e-6
	opus5CacheReadPricePerToken     = 0.5e-6
)

// opus-5 家族兜价（opus-5 → 4.8 卡，不落旧 opus 价）是退役匹配器的语义；
// GetModelPricing 本身已 fail-closed（注册表是唯一价格来源）。
func TestClaudeOpus5FamilyFallbackDoesNotUseLegacyOpusRates(t *testing.T) {
	for _, model := range []string{"claude-opus-5", "us.anthropic.claude-opus-5-v1"} {
		t.Run(model, func(t *testing.T) {
			pricing := testGetFallbackPricing(model)
			require.NotNil(t, pricing)
			assert.InDelta(t, opus5InputPricePerToken, pricing.InputPricePerToken, 1e-12)
			assert.InDelta(t, opus5OutputPricePerToken, pricing.OutputPricePerToken, 1e-12)
		})
	}
}

func TestClaudeOpus5HardcodedFallbackPricing(t *testing.T) {
	// fixture 的 claude-opus-5（经 alias 链 → 4.8 卡）承载这份「硬编码」基准。
	for _, model := range []string{"claude-opus-5", "us.anthropic.claude-opus-5-v1", "claude-opus-4-8"} {
		pricing := testGetFallbackPricing(model)
		require.NotNil(t, pricing, "model %s", model)
		assert.InDelta(t, opus5InputPricePerToken, pricing.InputPricePerToken, 1e-12)
		assert.InDelta(t, opus5OutputPricePerToken, pricing.OutputPricePerToken, 1e-12)
	}

	opus5 := testGetFallbackPricing("claude-opus-5")
	require.NotNil(t, opus5)
	assert.InDelta(t, opus5CacheCreationPricePerToken, opus5.CacheCreationPricePerToken, 1e-12)
	assert.InDelta(t, opus5CacheReadPricePerToken, opus5.CacheReadPricePerToken, 1e-12)
}

func TestClaudeOpus5Catalog(t *testing.T) {
	assert.Contains(t, claude.DefaultModelIDs(), "claude-opus-5")
}
