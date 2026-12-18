package service

import (
	"context"
	"encoding/json"
	"strings"
	"sync"
	"time"

	"github.com/Wei-Shaw/sub2api/internal/domain"
	"github.com/Wei-Shaw/sub2api/internal/pkg/logger"
	"github.com/tidwall/sjson"
)

const modelReasoningConfigCacheTTL = 5 * time.Minute

type modelReasoningCacheEntry struct {
	cfg       *domain.ModelReasoningConfig
	expiresAt time.Time
}

// modelReasoningCache 是模型档位配置的进程内缓存（请求热路径）。
// 通过 sync.Map 保证 ChannelService 零值可用（测试中直接构造 ChannelService 也安全）。
type modelReasoningCache struct {
	entries sync.Map // key: lowercase model id → modelReasoningCacheEntry
}

func (c *modelReasoningCache) get(key string) (*domain.ModelReasoningConfig, bool) {
	if c == nil {
		return nil, false
	}
	raw, ok := c.entries.Load(key)
	if !ok {
		return nil, false
	}
	entry := raw.(modelReasoningCacheEntry)
	if time.Now().After(entry.expiresAt) {
		c.entries.Delete(key)
		return nil, false
	}
	return entry.cfg, true
}

func (c *modelReasoningCache) put(key string, cfg *domain.ModelReasoningConfig) {
	if c == nil {
		return
	}
	c.entries.Store(key, modelReasoningCacheEntry{
		cfg:       cfg,
		expiresAt: time.Now().Add(modelReasoningConfigCacheTTL),
	})
}

func (c *modelReasoningCache) clear() {
	if c == nil {
		return
	}
	c.entries.Range(func(key, _ any) bool {
		c.entries.Delete(key)
		return true
	})
}

func (s *ChannelService) invalidateModelReasoningCache() {
	if s == nil {
		return
	}
	s.reasoningCache.clear()
}

// modelReasoningModelCandidates 生成模型 ID 的查询候选（去重保序）。
// 兼容 provider 前缀（openai/gpt-5）、别名/拼写归一（gpt5 → gpt-5）和已知 Codex 家族折叠。
func modelReasoningModelCandidates(model string) []string {
	trimmed := strings.TrimSpace(model)
	if trimmed == "" {
		return nil
	}
	out := make([]string, 0, 6)
	seen := make(map[string]struct{}, 6)
	add := func(candidate string) {
		candidate = strings.TrimSpace(candidate)
		if candidate == "" {
			return
		}
		key := strings.ToLower(candidate)
		if _, ok := seen[key]; ok {
			return
		}
		seen[key] = struct{}{}
		out = append(out, candidate)
	}
	add(trimmed)
	add(lastOpenAIModelSegment(trimmed))
	if canonical := canonicalizeOpenAIModelAliasSpelling(trimmed); canonical != "" {
		add(canonical)
	}
	if normalized := normalizeKnownOpenAICodexModel(trimmed); normalized != "" {
		add(normalized)
	}
	return out
}

// GetModelReasoningConfig 查询模型注册表的推理档位配置。
// 先按模型 ID 候选精确查找；未命中时再解析 model_aliases(kind=alias) 到目标模型。
// 查不到/读库失败返回 nil，绝不阻断请求（调用方仅在非 nil 且默认档非空时注入）。
func (s *ChannelService) GetModelReasoningConfig(ctx context.Context, model string) *domain.ModelReasoningConfig {
	if s == nil || s.repo == nil {
		return nil
	}
	candidates := modelReasoningModelCandidates(model)
	for _, candidate := range candidates {
		if cfg := s.lookupModelReasoningConfigCached(ctx, candidate); cfg != nil {
			return cfg
		}
	}
	// 别名回退：模型 ID 未直接登记时，查 model_aliases 指向的目标模型。
	for _, candidate := range candidates {
		target, err := s.repo.LookupModelAliasTarget(ctx, candidate)
		if err != nil {
			logger.LegacyPrintf("service.model_reasoning", "Model alias lookup failed for %s: %v", candidate, err)
			return nil
		}
		target = strings.TrimSpace(target)
		if target == "" || strings.EqualFold(target, candidate) {
			continue
		}
		for _, targetCandidate := range modelReasoningModelCandidates(target) {
			if cfg := s.lookupModelReasoningConfigCached(ctx, targetCandidate); cfg != nil {
				return cfg
			}
		}
	}
	return nil
}

func (s *ChannelService) lookupModelReasoningConfigCached(ctx context.Context, candidate string) *domain.ModelReasoningConfig {
	key := strings.ToLower(candidate)
	if cached, ok := s.reasoningCache.get(key); ok {
		return cached
	}
	cfg, err := s.repo.GetModelReasoningConfig(ctx, candidate)
	if err != nil {
		logger.LegacyPrintf("service.model_reasoning", "Model reasoning config lookup failed for %s: %v", candidate, err)
		return nil
	}
	s.reasoningCache.put(key, cfg)
	return cfg
}

// defaultReasoningEffortForModel 返回模型注册表里配置的默认档（未配置返回 ""）。
func (s *ChannelService) defaultReasoningEffortForModel(ctx context.Context, model string) string {
	cfg := s.GetModelReasoningConfig(ctx, model)
	if cfg == nil {
		return ""
	}
	return strings.TrimSpace(cfg.DefaultReasoningLevel)
}

// applyDefaultReasoningEffortToOpenAIResponsesBody 在请求体没有显式推理控制时，
// 写入该模型的默认档（reasoning.effort）。返回新 body（未注入时原样返回）。
func (s *ChannelService) applyDefaultReasoningEffortToOpenAIResponsesBody(ctx context.Context, body []byte, model string) []byte {
	if s == nil || len(body) == 0 {
		return body
	}
	if openAIResponsesBodyHasReasoningControl(body) {
		return body
	}
	effort := s.defaultReasoningEffortForModel(ctx, model)
	if effort == "" {
		return body
	}
	updated, err := setJSONStringPath(body, "reasoning.effort", effort)
	if err != nil {
		return body
	}
	logger.LegacyPrintf("service.model_reasoning", "Injected default reasoning effort %q for model=%s", effort, model)
	return updated
}

// applyDefaultReasoningEffortToOpenAIChatBody 在 Chat Completions 请求体没有显式推理控制时，
// 写入 reasoning_effort 默认档。返回新 body（未注入时原样返回）。
func (s *ChannelService) applyDefaultReasoningEffortToOpenAIChatBody(ctx context.Context, body []byte, model string) []byte {
	if s == nil || len(body) == 0 {
		return body
	}
	if openAIResponsesBodyHasReasoningControl(body) {
		return body
	}
	effort := s.defaultReasoningEffortForModel(ctx, model)
	if effort == "" {
		return body
	}
	updated, err := setJSONStringPath(body, "reasoning_effort", effort)
	if err != nil {
		return body
	}
	logger.LegacyPrintf("service.model_reasoning", "Injected default reasoning_effort %q for model=%s", effort, model)
	return updated
}

// applyDefaultReasoningEffortToAnthropicBody 在 Anthropic 请求体没有显式推理控制时，
// 写入 output_config.effort 默认档。返回新 body（未注入时原样返回）。
func (s *ChannelService) applyDefaultReasoningEffortToAnthropicBody(ctx context.Context, body []byte, model string) []byte {
	if s == nil || len(body) == 0 {
		return body
	}
	if anthropicBodyHasReasoningControl(body) {
		return body
	}
	effort := s.defaultReasoningEffortForModel(ctx, model)
	if effort == "" {
		return body
	}
	updated, err := setJSONStringPath(body, "output_config.effort", effort)
	if err != nil {
		return body
	}
	logger.LegacyPrintf("service.model_reasoning", "Injected default output_config.effort %q for model=%s", effort, model)
	return updated
}

// applyDefaultReasoningEffortToGeminiBody 在 Gemini 原生请求体没有显式 thinkingConfig 时，
// 写入 generationConfig.thinkingConfig.thinkingLevel 默认档。返回新 body（未注入时原样返回）。
func (s *ChannelService) applyDefaultReasoningEffortToGeminiBody(ctx context.Context, body []byte, model string) []byte {
	if s == nil || len(body) == 0 {
		return body
	}
	if geminiBodyHasThinkingControl(body) {
		return body
	}
	effort := normalizeReasoningEffortValue(s.defaultReasoningEffortForModel(ctx, model))
	if effort == "" {
		return body
	}
	updated, err := setJSONStringPath(body, "generationConfig.thinkingConfig.thinkingLevel", effort)
	if err != nil {
		return body
	}
	logger.LegacyPrintf("service.model_reasoning", "Injected default Gemini thinkingLevel %q for model=%s", effort, model)
	return updated
}

func setJSONStringPath(body []byte, path, value string) ([]byte, error) {
	return sjson.SetBytes(body, path, value)
}

func parseJSONObjectLoose(body []byte) map[string]any {
	var out map[string]any
	if err := json.Unmarshal(body, &out); err != nil {
		return nil
	}
	return out
}

// openAIResponsesBodyHasReasoningControl 判断 OpenAI 协议请求体是否已经携带推理强度。
// 只看 reasoning.effort / reasoning_effort（即使值是空串/非法值也视为显式控制，不覆盖）；
// 只有 reasoning.summary 等附属字段而没有 effort 时仍视为未指定。
func openAIResponsesBodyHasReasoningControl(body []byte) bool {
	root := parseJSONObjectLoose(body)
	if root == nil {
		return false
	}
	if raw, ok := root["reasoning"]; ok && raw != nil {
		if obj, ok := raw.(map[string]any); ok {
			if effort, exists := obj["effort"]; exists && effort != nil {
				return true
			}
		} else {
			// 非对象 reasoning（兼容字段）也视为显式控制。
			return true
		}
	}
	if raw, ok := root["reasoning_effort"]; ok && raw != nil {
		return true
	}
	return false
}

// anthropicBodyHasReasoningControl 判断 Anthropic 请求体是否已经指定了推理强度。
// 只看 output_config.effort；thinking 块本身是思考形态开关，不等于指定档位。
func anthropicBodyHasReasoningControl(body []byte) bool {
	root := parseJSONObjectLoose(body)
	if root == nil {
		return false
	}
	if raw, ok := root["output_config"]; ok {
		if obj, ok := raw.(map[string]any); ok {
			if effort, exists := obj["effort"]; exists && effort != nil {
				return true
			}
		}
	}
	return false
}

// geminiBodyHasThinkingControl 判断 Gemini 原生请求体是否已经携带 thinkingConfig。
func geminiBodyHasThinkingControl(body []byte) bool {
	root := parseJSONObjectLoose(body)
	if root == nil {
		return false
	}
	if _, ok := findGeminiThinkingConfigValue(root); ok {
		return true
	}
	if raw, ok := root["generationConfig"]; ok {
		if gen, ok := raw.(map[string]any); ok {
			if tc, exists := gen["thinkingConfig"]; exists && tc != nil {
				return true
			}
		}
	}
	return false
}

// findGeminiThinkingConfigValue 递归查找 thinkingConfig/thinking_config 对象（与 handler 侧语义一致）。
func findGeminiThinkingConfigValue(value any) (map[string]any, bool) {
	object, ok := value.(map[string]any)
	if !ok {
		return nil, false
	}
	for key, child := range object {
		normalized := strings.ToLower(strings.ReplaceAll(key, "_", ""))
		if normalized == "thinkingconfig" {
			if cfg, ok := child.(map[string]any); ok {
				return cfg, true
			}
		}
	}
	for _, child := range object {
		if cfg, ok := findGeminiThinkingConfigValue(child); ok {
			return cfg, true
		}
	}
	return nil, false
}

func jsonUnmarshalLoose(body []byte, out any) error {
	return json.Unmarshal(body, out)
}

func stringPtrForReasoning(effort string) *string {
	v := strings.TrimSpace(effort)
	if v == "" {
		return nil
	}
	return &v
}

// mapAnthropicEffortToResponsesValue 返回写入 Responses 协议的同名档位。
// 不再把 Anthropic 的 max 硬编码成 xhigh：模型注册表与本地校验已经负责
// 判断该模型是否接受该档位，协议转换只做拼写归一。
func mapAnthropicEffortToResponsesValue(effort string) string {
	return normalizeReasoningEffortValue(effort)
}

// mapResponsesEffortToAnthropicValue 返回写入 Anthropic 协议的同名档位。
// 不再把 Responses 的 xhigh 硬编码成 max，避免记录值/实际请求被静默改写。
func mapResponsesEffortToAnthropicValue(effort string) string {
	return normalizeReasoningEffortValue(effort)
}
