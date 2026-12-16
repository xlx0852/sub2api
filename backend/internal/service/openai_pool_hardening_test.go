//go:build unit

package service

import (
	"testing"
	"time"

	"github.com/stretchr/testify/require"
)

func TestOpenAICredentialClassFilterInLoadBalance(t *testing.T) {
	unsupported := &Account{ID: 1, Platform: PlatformOpenAI, Type: "retired"}
	apiKey := &Account{ID: 2, Platform: PlatformOpenAI, Type: AccountTypeAPIKey}
	require.False(t, OpenAICredentialClassMatches(unsupported, OpenAICredentialClassAPIKey))
	require.False(t, OpenAICredentialClassMatches(apiKey, "retired"))
	require.True(t, OpenAICredentialClassMatches(apiKey, OpenAICredentialClassAPIKey))
	require.Equal(t, OpenAICredentialClassUnspecified, OpenAIAccountCredentialClass(unsupported))
	require.Equal(t, OpenAICredentialClassAPIKey, OpenAIAccountCredentialClass(apiKey))
}

func TestComputeOpenAIQuotaCooldownUntilFallsBackDefault(t *testing.T) {
	now := time.Now()
	until := ComputeOpenAIQuotaCooldownUntil(nil, nil, now)
	require.WithinDuration(t, now.Add(openAIDefaultQuotaCooldown), until, time.Second)
}

func TestComputeOpenAIUsageScorePrefersHottestWindow(t *testing.T) {
	now := time.Now().UTC()
	account := &Account{Extra: map[string]any{
		"codex_primary_used_percent":   12.0,
		"codex_secondary_used_percent": 88.0,
		"codex_usage_updated_at":       now.Format(time.RFC3339),
	}}
	require.Equal(t, 88.0, ComputeOpenAIUsageScore(account, now))
}

func TestOpenAIAccountCredentialGenerationUsesExtraThenUpdatedAt(t *testing.T) {
	updatedAt := time.Unix(1_790_000_000, 0)

	fallback := &Account{ID: 42, UpdatedAt: updatedAt}
	require.Equal(t, updatedAt.Unix(), OpenAIAccountCredentialGeneration(fallback))

	override := &Account{
		ID:        42,
		UpdatedAt: updatedAt.Add(time.Hour),
		Extra:     map[string]any{"credential_generation": "1790000123"},
	}
	require.Equal(t, int64(1_790_000_123), OpenAIAccountCredentialGeneration(override))

	invalidOverride := &Account{
		ID:        42,
		UpdatedAt: updatedAt,
		Extra:     map[string]any{"credential_generation": float64(0)},
	}
	require.Equal(t, updatedAt.Unix(), OpenAIAccountCredentialGeneration(invalidOverride))
}

func TestBumpOpenAIAccountStickyEpochInvalidatesMatch(t *testing.T) {
	account := &Account{ID: 42, Platform: PlatformOpenAI, Type: AccountTypeAPIKey}
	// Ensure deterministic baseline.
	openAIStickyInvalidEpoch.Store(account.ID, int64(0))
	before := OpenAIAccountStickyEpoch(account)
	BumpOpenAIAccountStickyEpoch(account.ID)
	after := OpenAIAccountStickyEpoch(account)
	require.NotEqual(t, before, after)
	require.Greater(t, after, before)
}

func TestStickyEpochCacheKeyHelpers(t *testing.T) {
	require.Equal(t, "openai:sticky-epoch:abc", openAIStickyEpochCacheKey("abc"))
	require.Equal(t, "openai:resp-epoch:resp_1", openAIResponseStickyEpochCacheKey("resp_1"))
	require.Equal(t, "", openAIStickyEpochCacheKey(" "))
}
