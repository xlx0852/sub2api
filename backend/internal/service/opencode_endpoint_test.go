package service

import (
	"testing"

	"github.com/stretchr/testify/require"
)

func TestNormalizeOpenCodeBaseURL(t *testing.T) {
	t.Parallel()

	tests := []struct {
		base string
		want string
	}{
		{"https://opencode.ai/inference", "https://opencode.ai/inference"},
		{"https://opencode.ai/inference/v1", "https://opencode.ai/inference"},
		{"https://opencode.ai/inference/openai/v1", "https://opencode.ai/inference"},
		{"https://opencode.ai/inference/go", "https://opencode.ai/inference/go"},
		{"https://opencode.ai/inference/go/v1", "https://opencode.ai/inference/go"},
		{"https://opencode.ai/inference/go/openai/v1", "https://opencode.ai/inference/go"},
		{"https://opencode.ai/zen", "https://opencode.ai/inference"},
		{"https://opencode.ai/zen/v1", "https://opencode.ai/inference"},
		{"https://opencode.ai/zen/go", "https://opencode.ai/inference/go"},
		{"https://opencode.ai/zen/go/v1", "https://opencode.ai/inference/go"},
	}
	for _, tt := range tests {
		got, ok := normalizeOpenCodeBaseURL(tt.base)
		require.True(t, ok, tt.base)
		require.Equal(t, tt.want, got, tt.base)
	}
}

func TestNormalizeOpenCodeBaseURLRejectsUnsafeOrUnknownURLs(t *testing.T) {
	t.Parallel()

	for _, raw := range []string{
		"",
		"http://opencode.ai/inference/go",
		"https://opencode.ai.evil.example/inference/go",
		"https://evil.example/inference/go",
		"https://opencode.ai/inference/go/v1x",
		"https://opencode.ai/inference/go/v1/../other",
		"https://opencode.ai/inference/go/v1?x=1",
		"https://opencode.ai/inference/go/v1#fragment",
	} {
		_, ok := normalizeOpenCodeBaseURL(raw)
		require.False(t, ok, raw)
	}
}

func TestOpenCodeEndpointURLs(t *testing.T) {
	t.Parallel()

	legacyGo := "https://opencode.ai/zen/go/v1"
	legacyBase := "https://opencode.ai/zen/v1"
	currentGo := "https://opencode.ai/inference/go"

	tests := []struct {
		name string
		got  string
		want string
	}{
		{"go chat completions", buildOpenAIChatCompletionsURL(legacyGo), "https://opencode.ai/inference/go/openai/v1/chat/completions"},
		{"go responses", buildOpenAIResponsesURL(legacyGo), "https://opencode.ai/inference/go/openai/v1/responses"},
		{"go embeddings", buildOpenAIEmbeddingsURL(legacyGo), "https://opencode.ai/inference/go/openai/v1/embeddings"},
		{"go images", buildOpenAIImagesURL(legacyGo, "/v1/images/generations"), "https://opencode.ai/inference/go/openai/v1/images/generations"},
		{"go models", buildOpenAIModelsURL(legacyGo), "https://opencode.ai/inference/go/v1/models"},
		{"base chat completions", buildOpenAIChatCompletionsURL(legacyBase), "https://opencode.ai/inference/openai/v1/chat/completions"},
		{"base responses", buildOpenAIResponsesURL(legacyBase), "https://opencode.ai/inference/openai/v1/responses"},
		{"current go responses", buildOpenAIResponsesURL(currentGo), "https://opencode.ai/inference/go/openai/v1/responses"},
	}
	for _, tt := range tests {
		require.Equal(t, tt.want, tt.got, tt.name)
	}
}
