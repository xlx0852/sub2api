//go:build unit

package service

// catalog fallback 层已随 retire-legacy-pricing-layers 4.2 退役：生产价格只来自
// model_prices 注册表，GetModelPricing 未命中即 fail-closed。本文件保留的是当年的
// 家族/别名匹配逻辑与 fixture 解析，仅作为测试价格基准（fixture key 的语义定义）。
// 诊断端点的 catalog 层报告由 modelcatalog.ResolvePriceEntry 直查内嵌目录。

import (
	"encoding/json"
	"os"
	"strings"
	"sync"

	"github.com/Wei-Shaw/sub2api/internal/domain"
	"github.com/Wei-Shaw/sub2api/internal/pkg/modelcatalog"
	"github.com/Wei-Shaw/sub2api/internal/pkg/xai"
)

func priceEntryToModelPricing(e modelcatalog.PriceEntry) *ModelPricing {
	return &ModelPricing{
		Currency:                           domain.NormalizePricingCurrency(e.Currency),
		InputPricePerToken:                 e.InputCostPerToken,
		InputPricePerTokenPriority:         e.InputCostPerTokenPriority,
		ImageInputPricePerToken:            e.ImageInputCostPerToken,
		OutputPricePerToken:                e.OutputCostPerToken,
		OutputPricePerTokenPriority:        e.OutputCostPerTokenPriority,
		CacheCreationPricePerToken:         e.CacheCreationInputTokenCost,
		CacheCreationPricePerTokenPriority: e.CacheCreationInputTokenCostPriority,
		CacheReadPricePerToken:             e.CacheReadInputTokenCost,
		CacheReadPricePerTokenPriority:     e.CacheReadInputTokenCostPriority,
		SupportsCacheBreakdown:             e.SupportsCacheBreakdown,
		LongContextInputThreshold:          e.LongContextInputTokenThreshold,
		LongContextInputMultiplier:         e.LongContextInputCostMultiplier,
		LongContextOutputMultiplier:        e.LongContextOutputCostMultiplier,
	}
}

// testFixturePricing 解析 fixture（含 alias_of 递归继承），作为 testFallbackPrice 的数据源。
var testFixturePricing = sync.OnceValue(func() map[string]*ModelPricing {
	m := make(map[string]*ModelPricing)
	raw, err := os.ReadFile("testdata/fallback_pricing_fixture.json")
	if err != nil {
		return m
	}
	var fixture struct {
		Entries map[string]modelcatalog.PriceEntry `json:"entries"`
	}
	if err := json.Unmarshal(raw, &fixture); err != nil {
		return m
	}
	resolved := make(map[string]*ModelPricing, len(fixture.Entries))
	var resolve func(key string, depth int) *ModelPricing
	resolve = func(key string, depth int) *ModelPricing {
		key = strings.ToLower(strings.TrimSpace(key))
		if p, ok := resolved[key]; ok {
			return p
		}
		if depth > 8 {
			return nil
		}
		entry, ok := fixture.Entries[key]
		if !ok {
			return nil
		}
		if entry.AliasOf != "" {
			target := resolve(entry.AliasOf, depth+1)
			if target == nil {
				return nil
			}
			cp := *target
			resolved[key] = &cp
			return &cp
		}
		p := priceEntryToModelPricing(entry)
		if p == nil {
			return nil
		}
		resolved[key] = p
		return p
	}
	for key := range fixture.Entries {
		if p := resolve(key, 0); p != nil {
			m[strings.ToLower(strings.TrimSpace(key))] = p
		}
	}
	return m
})

// testFallbackPrice 从 fixture 取一条价格基准。
func testFallbackPrice(key string) *ModelPricing {
	return testFixturePricing()[strings.ToLower(strings.TrimSpace(key))]
}

// testGetFallbackPricing 是退役 catalog fallback 的家族/别名匹配器
// （原 BillingService.getFallbackPricing），现在只服务于测试基准解析：
// 长 key 优先（具体模型 → 系列 / 厂商），未知型号不回退以避免误计价。
func testGetFallbackPricing(model string) *ModelPricing {
	modelLower := strings.ToLower(model)

	if p := testFallbackPrice(modelLower); p != nil {
		return p
	}
	if strings.HasPrefix(modelLower, "models/") {
		if p := testFallbackPrice(strings.TrimPrefix(modelLower, "models/")); p != nil {
			return p
		}
	}

	// Cognition SWE-2: Medium/High/Max share one list price.
	if strings.HasPrefix(modelLower, "swe-2") {
		return testFallbackPrice("swe-2")
	}

	// 按模型系列匹配
	if strings.Contains(modelLower, "opus") {
		// 必须先判断 opus-5；使用裸 "5" 会误伤 claude-opus-4-5。
		if strings.Contains(modelLower, "opus-5") || strings.Contains(modelLower, "opus5") {
			return testFallbackPrice("claude-opus-5")
		}
		if strings.Contains(modelLower, "4.8") || strings.Contains(modelLower, "4-8") {
			return testFallbackPrice("claude-opus-4.8")
		}
		if strings.Contains(modelLower, "4.7") || strings.Contains(modelLower, "4-7") {
			return testFallbackPrice("claude-opus-4.7")
		}
		if strings.Contains(modelLower, "4.6") || strings.Contains(modelLower, "4-6") {
			return testFallbackPrice("claude-opus-4.6")
		}
		if strings.Contains(modelLower, "4.5") || strings.Contains(modelLower, "4-5") {
			return testFallbackPrice("claude-opus-4.5")
		}
		return testFallbackPrice("claude-3-opus")
	}
	if strings.Contains(modelLower, "sonnet") {
		if strings.Contains(modelLower, "4") && !strings.Contains(modelLower, "3") {
			return testFallbackPrice("claude-sonnet-4")
		}
		return testFallbackPrice("claude-3-5-sonnet")
	}
	if strings.Contains(modelLower, "haiku") {
		if strings.Contains(modelLower, "3-5") || strings.Contains(modelLower, "3.5") {
			return testFallbackPrice("claude-3-5-haiku")
		}
		return testFallbackPrice("claude-3-haiku")
	}
	// Claude 未知型号统一回退到 Sonnet，避免计费中断。
	if strings.Contains(modelLower, "claude") {
		return testFallbackPrice("claude-sonnet-4")
	}
	if strings.Contains(modelLower, "gemini") {
		if strings.Contains(modelLower, "pro") {
			return testFallbackPrice("gemini-3.1-pro")
		}
		if strings.Contains(modelLower, "flash") {
			return testFallbackPrice("gemini-3.8-flash")
		}
	}

	// DeepSeek V4 系列：仅匹配已知 V4 Pro/Flash 与官方兼容别名
	if modelLower == "deepseek-flash" || modelLower == "deepseek-v4.1-flash" {
		return testFallbackPrice("deepseek-flash")
	}
	// （deepseek-chat / deepseek-reasoner → V4 Flash），未知 deepseek-* 型号不回退，避免误计价。
	if strings.Contains(modelLower, "deepseek-v4-flash") {
		return testFallbackPrice("deepseek-v4-flash")
	}
	if strings.Contains(modelLower, "deepseek-v4-pro") {
		return testFallbackPrice("deepseek-v4-pro")
	}
	if strings.Contains(modelLower, "deepseek-chat") || strings.Contains(modelLower, "deepseek-reasoner") {
		return testFallbackPrice("deepseek-v4-flash")
	}

	// ---- 国产 LLM 兜底匹配（白名单语义：未命中不返回兜底价） ----

	// 智谱 GLM：先判别最高 tier，再依次降级。
	if strings.Contains(modelLower, "glm-5.1") {
		return testFallbackPrice("glm-5.1")
	}
	if strings.Contains(modelLower, "glm-5-turbo") || strings.Contains(modelLower, "glm-5turbo") {
		return testFallbackPrice("glm-5-turbo")
	}
	if strings.Contains(modelLower, "glm-5") {
		return testFallbackPrice("glm-5")
	}
	if strings.Contains(modelLower, "glm-4.7-flashx") {
		return testFallbackPrice("glm-4.7-flashx")
	}
	if strings.Contains(modelLower, "glm-4.7-flash") {
		return testFallbackPrice("glm-4.7-flash")
	}
	if strings.Contains(modelLower, "glm-4.7") {
		return testFallbackPrice("glm-4.7")
	}
	if strings.Contains(modelLower, "glm-4.6") {
		return testFallbackPrice("glm-4.6")
	}
	if strings.Contains(modelLower, "glm-4.5-flash") {
		return testFallbackPrice("glm-4.5-flash")
	}
	if strings.Contains(modelLower, "glm-4.5-x") || strings.Contains(modelLower, "glm-4.5x") {
		return testFallbackPrice("glm-4.5-x")
	}
	if strings.Contains(modelLower, "glm-4.5-airx") || strings.Contains(modelLower, "glm-4.5airx") {
		return testFallbackPrice("glm-4.5-airx")
	}
	if strings.Contains(modelLower, "glm-4.5-air") || strings.Contains(modelLower, "glm-4.5air") {
		return testFallbackPrice("glm-4.5-air")
	}
	if strings.Contains(modelLower, "glm-4.5") {
		return testFallbackPrice("glm-4.5")
	}
	if strings.Contains(modelLower, "glm-4-32b") {
		return testFallbackPrice("glm-4-32b-0414-128k")
	}

	// 月之暗面 Kimi：K3.1 Pro 必须先精确匹配，避免被下方宽泛的 kimi-k3 规则命中。
	switch modelLower {
	case "kimi3.1", "kimi-k3.1-pro", "moonshot/kimi-k3.1-pro":
		return testFallbackPrice("kimi-k3.1-pro")
	}
	// Kimi Coding 上游短名 "k3" / "kimi-k3"：优先专用价，否则回落 coding/k2.6 价。
	if modelLower == "k3" || strings.Contains(modelLower, "kimi-k3") || strings.Contains(modelLower, "kimi/k3") {
		if p := testFallbackPrice("k3"); p != nil {
			return p
		}
		if p := testFallbackPrice("kimi-k3"); p != nil {
			return p
		}
		if p := testFallbackPrice("kimi-for-coding"); p != nil {
			return p
		}
		return testFallbackPrice("kimi-k2.6")
	}
	if strings.Contains(modelLower, "kimi-for-coding") {
		return testFallbackPrice("kimi-for-coding")
	}
	if strings.Contains(modelLower, "kimi-k2.7-code") || strings.Contains(modelLower, "kimi-k2-7-code") {
		return testFallbackPrice("kimi-for-coding")
	}
	if strings.Contains(modelLower, "kimi-k2.6") || strings.Contains(modelLower, "kimi-k2-6") {
		return testFallbackPrice("kimi-k2.6")
	}
	if strings.Contains(modelLower, "kimi-k2.5") || strings.Contains(modelLower, "kimi-k2-5") {
		return testFallbackPrice("kimi-k2.5")
	}
	if strings.Contains(modelLower, "kimi-k2-thinking") || strings.Contains(modelLower, "kimi-k2-thinking-") {
		return testFallbackPrice("kimi-k2-thinking")
	}
	if strings.Contains(modelLower, "kimi-k2") || strings.Contains(modelLower, "kimi/k2") {
		return testFallbackPrice("kimi-k2")
	}

	// MiniMax M 系列（M3 / M2.7 / M2.5 / M2.1 / M2；含 highspeed 变体）
	if strings.Contains(modelLower, "minimax-m3") {
		return testFallbackPrice("minimax-m3")
	}
	if strings.Contains(modelLower, "minimax-m2.7-highspeed") || strings.Contains(modelLower, "minimax-m2-7-highspeed") {
		return testFallbackPrice("minimax-m2.7-highspeed")
	}
	if strings.Contains(modelLower, "minimax-m2.7") || strings.Contains(modelLower, "minimax-m2-7") {
		return testFallbackPrice("minimax-m2.7")
	}
	if strings.Contains(modelLower, "minimax-m2.5") || strings.Contains(modelLower, "minimax-m2-5") {
		return testFallbackPrice("minimax-m2.5")
	}
	if strings.Contains(modelLower, "minimax-m2.1") || strings.Contains(modelLower, "minimax-m2-1") {
		return testFallbackPrice("minimax-m2.1")
	}
	if strings.Contains(modelLower, "minimax-m2") || strings.Contains(modelLower, "minimax-m-2") {
		return testFallbackPrice("minimax-m2")
	}

	// 火山方舟 豆包 Embedding（多模态向量化）。
	// most-specific-first：放在未来任何 doubao-embedding / doubao 宽匹配之前。
	// 覆盖带版本后缀的别名（如 doubao-embedding-vision-251215）。
	if strings.Contains(modelLower, "doubao-embedding-vision") {
		return testFallbackPrice("doubao-embedding-vision")
	}

	// 通义千问 Qwen（严格限定具体官方 SKU）
	switch modelLower {
	case "qwen3.7-max", "qwen3.8-flash", "qwen3.8-max":
		return testFallbackPrice(modelLower)
	}

	// 小米 MiMo（严格限定具体官方 SKU）
	switch modelLower {
	case "mimo-v2.5", "mimo-v2.5-pro":
		return testFallbackPrice(modelLower)
	}

	// OpenAI（GPT-5 / Codex 族）：仅匹配已知型号。
	if normalized := normalizeKnownOpenAICodexModel(modelLower); normalized != "" {
		switch normalized {
		case "gpt-5.6-sol":
			return testFallbackPrice("gpt-5.6-sol")
		case "gpt-5.6-terra":
			return testFallbackPrice("gpt-5.6-terra")
		case "gpt-5.6-luna":
			return testFallbackPrice("gpt-5.6-luna")
		case "gpt-5.5-pro":
			return testFallbackPrice("gpt-5.5-pro")
		case "gpt-5.5":
			return testFallbackPrice("gpt-5.5")
		case "gpt-5.4-mini":
			return testFallbackPrice("gpt-5.4-mini")
		case "gpt-5.4-nano":
			return testFallbackPrice("gpt-5.4-nano")
		case "gpt-5.4":
			return testFallbackPrice("gpt-5.4")
		case "gpt-5.2":
			return testFallbackPrice("gpt-5.2")
		case "gpt-5.3-codex", "gpt-5.3-codex-spark":
			return testFallbackPrice("gpt-5.3-codex")
		}
	}

	switch modelLower {
	case "grok", "grok-latest", "grok-4.7", "grok-build-latest":
		return testFallbackPrice(xai.CurrentDefaultChatModel())
	case "grok-4.6":
		return testFallbackPrice("grok-4.6")
	case "grok-4.5", "grok-4.5-latest":
		return testFallbackPrice("grok-4.5")
	case "grok-4.3":
		return testFallbackPrice("grok-4.3")
	case "grok-build", "grok-build-0.1":
		return testFallbackPrice("grok-build-0.1")
	}

	// Cursor sandbox 网关模型：cursor-<base>-<effort>[-fast]。effort/fast 档位
	// 只影响行为档不改变成本，剥离后按底层模型解析。
	if strings.HasPrefix(modelLower, "cursor-") {
		if base := normalizeCursorBillingModel(modelLower); base != "" && base != modelLower {
			if p := testGetFallbackPricing(base); p != nil {
				return p
			}
		}
	}
	// Cursor 自研 Composer 无公开价目；锚定 grok-4.7 兜底价。
	if modelLower == "composer-2.5" || modelLower == "composer-2.5-fast" {
		return testFallbackPrice("grok-4.7")
	}

	return nil
}

// normalizeCursorBillingModel strips the "cursor-" prefix and trailing
// effort/fast tier markers ("-low"/"-medium"/"-high"/"-xhigh"/"-fast") from a
// Cursor gateway model name, returning the underlying billable base model.
// "-xhigh" is stripped before "-high" so "xhigh" doesn't leave a dangling "-x".
func normalizeCursorBillingModel(model string) string {
	s := strings.TrimPrefix(strings.TrimSpace(model), "cursor-")
	for {
		prev := s
		for _, suffix := range []string{"-fast", "-xhigh", "-low", "-medium", "-high"} {
			s = strings.TrimSuffix(s, suffix)
		}
		if s == prev {
			return s
		}
	}
}
