package service

import (
	"testing"

	"github.com/stretchr/testify/require"
)

// GPT-6 家族必须在 normalizeKnownOpenAICodexModel 里折叠，否则 effort/日期变体会
// 落到兄弟型号的价目上：6.2-sol 与 6.1-sol 同价但缓存读价不同，6.1-terra 与
// 6.2-astra 的价格又完全不同。
func TestNormalizeKnownOpenAICodexModel_GPT6Family(t *testing.T) {
	tests := map[string]string{
		// 精确 ID
		"gpt-6.2-astra": "gpt-6.2-astra",
		"gpt-6.2-sol":   "gpt-6.2-sol",
		"gpt-6.1-terra": "gpt-6.1-terra",
		"gpt-6-astra":   "gpt-6-astra",
		"gpt-6-sol":     "gpt-6-sol",
		"gpt-6.1-sol":   "gpt-6.1-sol",
		"gpt-6-luna":    "gpt-6-luna",

		// effort 后缀
		"gpt-6.2-astra-low":  "gpt-6.2-astra",
		"gpt-6.2-astra-max":  "gpt-6.2-astra",
		"gpt-6.2-sol-high":   "gpt-6.2-sol",
		"gpt-6.2-sol-xhigh":  "gpt-6.2-sol",
		"gpt-6.1-terra-none": "gpt-6.1-terra",
		"gpt-6.1-terra-max":  "gpt-6.1-terra",

		// 日期后缀
		"gpt-6.2-sol-2026-11-17":   "gpt-6.2-sol",
		"gpt-6.2-astra-2026-11-17": "gpt-6.2-astra",
		"gpt-6.1-terra-2026-10-26": "gpt-6.1-terra",

		// compact 变体与 provider 前缀
		"gpt-6.2-sol-openai-compact": "gpt-6.2-sol",
		"openai/gpt-6.2-sol":         "gpt-6.2-sol",
		"openai/gpt-6.1-terra-max":   "gpt-6.1-terra",

		// 裸名与 effort 变体折叠到当前一代 sol 档
		"gpt-6":      "gpt-6.2-sol",
		"gpt-6-high": "gpt-6.2-sol",
	}

	for input, expected := range tests {
		t.Run(input, func(t *testing.T) {
			require.Equal(t, expected, normalizeKnownOpenAICodexModel(input))
		})
	}
}

// 6.2-sol 与 6.1-sol 缓存读价相同（均为输入价 5%），但 6-sol 是 10%。
// 这里锁住"新条目不会串到旧条目"这一点：一旦把 gpt-6 分支放宽成前缀匹配，
// 6.2 的请求就会按 6-sol 的缓存读价多收一倍。
func TestNormalizeKnownOpenAICodexModel_GPT6SiblingsDoNotMerge(t *testing.T) {
	require.Equal(t, "gpt-6.2-sol", normalizeKnownOpenAICodexModel("gpt-6.2-sol-low"))
	require.Equal(t, "gpt-6-sol", normalizeKnownOpenAICodexModel("gpt-6-sol-low"))
	require.Equal(t, "gpt-6.1-sol", normalizeKnownOpenAICodexModel("gpt-6.1-sol-low"))
	require.Equal(t, "gpt-6.2-astra", normalizeKnownOpenAICodexModel("gpt-6.2-astra-ultra"))
}

// 计费候选列表必须把新模型排在原始名之后，保证价格查询先精确命中自身条目。
func TestUsageBillingModelCandidates_GPT62(t *testing.T) {
	require.Equal(t,
		[]string{"gpt-6.2-sol-high", "gpt-6.2-sol"},
		usageBillingModelCandidates("gpt-6.2-sol-high"),
	)
	require.Equal(t,
		[]string{"gpt-6.1-terra"},
		usageBillingModelCandidates("gpt-6.1-terra"),
	)
}

// GPT-6 全代都要吃到 272K 长上下文梯度；非 OpenAI 模型和 GPT-5.x 的既有语义不变。
func TestIsOpenAIGPT54Model_GPT6Family(t *testing.T) {
	for _, model := range []string{
		"gpt-6.2-astra", "gpt-6.2-sol", "gpt-6.1-terra",
		"gpt-6-astra", "gpt-6-sol", "gpt-6.1-sol", "gpt-6-luna",
		"gpt-6.2-sol-high", "gpt-6.1-terra-2026-10-26",
	} {
		require.Truef(t, isOpenAIGPT54Model(model), "%s must use the long-context policy", model)
	}

	// 既有 GPT-5.x 家族不受影响。
	for _, model := range []string{"gpt-5.4", "gpt-5.5", "gpt-5.5-pro", "gpt-5.6-sol", "gpt-5.6-terra", "gpt-5.6-luna"} {
		require.Truef(t, isOpenAIGPT54Model(model), "%s must keep the long-context policy", model)
	}

	// 非 GPT 模型不能被误判。
	for _, model := range []string{"claude-sonnet-4-5-20250929", "gemini-3.1-pro-preview", "gpt-4o", "deepseek-v4-pro", ""} {
		require.Falsef(t, isOpenAIGPT54Model(model), "%s must not use the GPT long-context policy", model)
	}
}

// 两个谓词的边界必须分开：max 档出现在新 GPT-6 型号上，但 compact 端点的 max→xhigh
// 降级集合仍然只有 GPT-5.6 与 Astra。合并两者会顺带改掉 compact 的上游兼容行为。
func TestReasoningEffortPredicatesStaySeparate(t *testing.T) {
	maxModels := []string{
		"gpt-5.6-sol", "gpt-5.6-terra", "gpt-5.6-luna",
		"gpt-6-astra", "gpt-6.2-astra", "gpt-6.2-sol", "gpt-6.1-terra",
		"gpt-6.2-sol-high", "openai/gpt-6.1-terra-max",
	}
	for _, model := range maxModels {
		require.Truef(t, openAIModelSupportsMaxReasoningEffort(model), "%s must keep max", model)
		require.Equal(t, "max", normalizeOpenAIReasoningEffortForModel("max", model))
	}

	// compact 降级集合保持原样，新 GPT-6 型号不在其中。
	for _, model := range []string{"gpt-6.2-astra", "gpt-6.2-sol", "gpt-6.1-terra"} {
		require.Falsef(t, isOpenAIGPT56Model(model), "%s must not join the compact downgrade set", model)
	}
	for _, model := range []string{"gpt-5.6-sol", "gpt-5.6-terra", "gpt-5.6-luna", "gpt-6-astra"} {
		require.Truef(t, isOpenAIGPT56Model(model), "%s must keep the compact downgrade set", model)
	}

	// 不支持 max 的模型仍然归一为 xhigh。
	require.Equal(t, "xhigh", normalizeOpenAIReasoningEffortForModel("max", "gpt-5.4"))
	require.Equal(t, "xhigh", normalizeOpenAIReasoningEffortForModel("max", "deepseek-v4-pro"))
}
