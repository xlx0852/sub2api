//go:build unit

package service

import (
	"context"
	"testing"

	"github.com/Wei-Shaw/sub2api/internal/domain"
	"github.com/stretchr/testify/require"
	"github.com/tidwall/gjson"
)

func reasoningConfigStub(defaultLevel string) *ChannelService {
	return &ChannelService{
		repo: &mockChannelRepository{
			getModelReasoningConfigFn: func(_ context.Context, modelID string) (*domain.ModelReasoningConfig, error) {
				return &domain.ModelReasoningConfig{
					ModelID:               modelID,
					DefaultReasoningLevel: defaultLevel,
				}, nil
			},
		},
	}
}

func TestApplyDefaultReasoningEffortAnthropic(t *testing.T) {
	svc := reasoningConfigStub("high")

	body := []byte(`{"model":"claude-opus-5","messages":[]}`)
	got := svc.applyDefaultReasoningEffortToAnthropicBody(context.Background(), body, "claude-opus-5")
	require.Equal(t, "high", gjson.GetBytes(got, "output_config.effort").String())

	// 已显式指定 effort → 不覆盖。
	explicit := []byte(`{"model":"claude-opus-5","output_config":{"effort":"low"},"messages":[]}`)
	got = svc.applyDefaultReasoningEffortToAnthropicBody(context.Background(), explicit, "claude-opus-5")
	require.JSONEq(t, string(explicit), string(got))

	// 只有 thinking 块（未指定 effort）→ 仍注入默认档。
	thinking := []byte(`{"model":"claude-opus-5","thinking":{"type":"enabled","budget_tokens":2048},"messages":[]}`)
	got = svc.applyDefaultReasoningEffortToAnthropicBody(context.Background(), thinking, "claude-opus-5")
	require.Equal(t, "high", gjson.GetBytes(got, "output_config.effort").String())
}

func TestApplyDefaultReasoningEffortGemini(t *testing.T) {
	svc := reasoningConfigStub("medium")

	body := []byte(`{"contents":[{"role":"user","parts":[{"text":"hi"}]}]}`)
	got := svc.applyDefaultReasoningEffortToGeminiBody(context.Background(), body, "gemini-4-hydrogen")
	require.Equal(t, "medium", gjson.GetBytes(got, "generationConfig.thinkingConfig.thinkingLevel").String())

	// 已有 thinkingConfig → 不覆盖（含 snake_case 形式）。
	explicit := []byte(`{"contents":[],"generationConfig":{"thinking_config":{"thinkingLevel":"high"}}}`)
	got = svc.applyDefaultReasoningEffortToGeminiBody(context.Background(), explicit, "gemini-4-hydrogen")
	require.JSONEq(t, string(explicit), string(got))

	// 默认档原样写入 thinkingLevel，不再把 xhigh/max 折成 high。
	xhigh := reasoningConfigStub("max").applyDefaultReasoningEffortToGeminiBody(context.Background(), body, "gemini-4-neon")
	require.Equal(t, "max", gjson.GetBytes(xhigh, "generationConfig.thinkingConfig.thinkingLevel").String())
}

func TestApplyDefaultReasoningEffortOpenAIChat(t *testing.T) {
	svc := reasoningConfigStub("medium")

	body := []byte(`{"model":"gpt-5.6-sol","messages":[{"role":"user","content":"hi"}]}`)
	got := svc.applyDefaultReasoningEffortToOpenAIChatBody(context.Background(), body, "gpt-5.6-sol")
	require.Equal(t, "medium", gjson.GetBytes(got, "reasoning_effort").String())

	explicit := []byte(`{"model":"gpt-5.6-sol","reasoning_effort":"max","messages":[]}`)
	got = svc.applyDefaultReasoningEffortToOpenAIChatBody(context.Background(), explicit, "gpt-5.6-sol")
	require.JSONEq(t, string(explicit), string(got))
}

func TestDefaultReasoningConfigLookupFailureDoesNotBreak(t *testing.T) {
	svc := &ChannelService{repo: &mockChannelRepository{
		getModelReasoningConfigFn: func(context.Context, string) (*domain.ModelReasoningConfig, error) {
			return nil, context.DeadlineExceeded
		},
	}}
	body := []byte(`{"model":"gpt-6-astra","input":"hi"}`)
	got := svc.applyDefaultReasoningEffortToOpenAIResponsesBody(context.Background(), body, "gpt-6-astra")
	require.JSONEq(t, string(body), string(got))
}
