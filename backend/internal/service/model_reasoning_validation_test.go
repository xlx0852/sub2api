//go:build unit

package service

import (
	"context"
	"testing"

	"github.com/Wei-Shaw/sub2api/internal/domain"
	"github.com/stretchr/testify/require"
)

func validationStub(levels []string, def string) *ChannelService {
	return &ChannelService{
		repo: &mockChannelRepository{
			getModelReasoningConfigFn: func(_ context.Context, modelID string) (*domain.ModelReasoningConfig, error) {
				return &domain.ModelReasoningConfig{
					ModelID:                  modelID,
					SupportedReasoningLevels: levels,
					DefaultReasoningLevel:    def,
				}, nil
			},
		},
	}
}

func TestValidateExplicitReasoningEffortAcceptsSupported(t *testing.T) {
	svc := validationStub([]string{"low", "medium", "high", "xhigh", "max"}, "medium")
	for _, raw := range []string{"low", "MEDIUM", " High ", "x-high", "extrahigh", "max"} {
		require.NoErrorf(t, svc.validateExplicitReasoningEffort(context.Background(), "gpt-6.2-astra", raw), "raw=%q", raw)
	}
}

func TestValidateExplicitReasoningEffortRejectsUnsupportedWithHint(t *testing.T) {
	svc := validationStub([]string{"low", "high", "max"}, "high")
	err := svc.validateExplicitReasoningEffort(context.Background(), "deepseek-v4.1-flash", "medium")
	require.Error(t, err)
	var verr *ReasoningEffortValidationError
	require.ErrorAs(t, err, &verr)
	require.Equal(t, "deepseek-v4.1-flash", verr.Model)
	require.Equal(t, "medium", verr.Effort)
	require.Equal(t, []string{"low", "high", "max"}, verr.Supported)
	require.Equal(t, 400, verr.StatusCode())
	msg := verr.Error()
	require.Contains(t, msg, `invalid reasoning effort "medium"`)
	require.Contains(t, msg, "supported reasoning efforts: low, high, max")
	require.Contains(t, msg, "default: high")
}

func TestValidateExplicitReasoningEffortFixedModel(t *testing.T) {
	svc := validationStub(nil, "high")
	require.NoError(t, svc.validateExplicitReasoningEffort(context.Background(), "swe-2-high", "high"))
	err := svc.validateExplicitReasoningEffort(context.Background(), "swe-2-high", "low")
	require.Error(t, err)
	require.Contains(t, err.Error(), "supported reasoning effort: high")

	// 固定档为 xhigh 时，客户端传 high 应报错并列出 xhigh。
	xhighSvc := validationStub(nil, "xhigh")
	err = xhighSvc.validateExplicitReasoningEffort(context.Background(), "gemini-4-neon-xhigh", "high")
	require.Error(t, err)
	require.Contains(t, err.Error(), "supported reasoning effort: xhigh")
}

func TestValidateExplicitReasoningEffortAcceptsDeepSeekCompatibilityLevels(t *testing.T) {
	svc := validationStub([]string{
		"none", "minimal", "low", "medium", "high", "xhigh", "max", "ultra",
	}, "high")
	for _, raw := range []string{
		"none", "minimal", "low", "medium", "high", "xhigh", "max", "ultra",
		"NONE", "x-high", "extrahigh",
	} {
		require.NoErrorf(t, svc.validateExplicitReasoningEffort(context.Background(), "deepseek-v4.1-flash", raw), "raw=%q", raw)
	}
}

func TestValidateExplicitReasoningEffortSkipsUnconfigured(t *testing.T) {
	svc := validationStub(nil, "")
	require.NoError(t, svc.validateExplicitReasoningEffort(context.Background(), "unknown-model", "banana"))
}
