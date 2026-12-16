package service

import (
	"context"
	"testing"

	"github.com/Wei-Shaw/sub2api/internal/config"
	"github.com/stretchr/testify/require"
)

func TestSparkRoutingByModel(t *testing.T) {
	ctx := context.Background()
	const model = "gpt-5.3-codex-spark"
	scheduler := &defaultOpenAIAccountScheduler{service: &OpenAIGatewayService{cfg: &config.Config{}}}
	req := OpenAIAccountScheduleRequest{RequestedModel: model, Platform: PlatformOpenAI}
	account := &Account{ID: 1, Platform: PlatformOpenAI, Type: AccountTypeAPIKey, Status: StatusActive, Schedulable: true,
		Credentials: map[string]any{"model_mapping": map[string]any{model: model}}}
	require.True(t, scheduler.isAccountRequestCompatible(ctx, account, req))
	require.False(t, scheduler.isAccountRequestCompatible(ctx, account, OpenAIAccountScheduleRequest{
		RequestedModel: "gpt-5.3-codex", Platform: PlatformOpenAI,
	}))

	parentID := int64(100)
	account.ParentAccountID = &parentID
	account.QuotaDimension = QuotaDimensionSpark
	for _, typ := range []string{AccountTypeOAuth, AccountTypeAPIKey} {
		account.Type = typ
		for _, requested := range []string{model, ""} {
			req.RequestedModel = requested
			require.False(t, scheduler.isAccountRequestCompatible(ctx, account, req))
			require.False(t, isOpenAICompatibleAccountEligibleForRequest(ctx, account, PlatformOpenAI, requested, false, ""))
		}
	}
}
