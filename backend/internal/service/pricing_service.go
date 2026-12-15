package service

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"os"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/Wei-Shaw/sub2api/internal/config"
	"github.com/Wei-Shaw/sub2api/internal/domain"
	"github.com/Wei-Shaw/sub2api/internal/pkg/logger"
	"github.com/Wei-Shaw/sub2api/internal/pkg/modelcatalog"
	"github.com/Wei-Shaw/sub2api/internal/ports"
	"github.com/Wei-Shaw/sub2api/internal/util/urlvalidator"
)

// LiteLLMModelPricing LiteLLM价格数据结构
// 只保留我们需要的字段，使用指针来处理可能缺失的值
type LiteLLMModelPricing struct {
	Currency                            string  `json:"currency,omitempty"`
	InputCostPerToken                   float64 `json:"input_cost_per_token"`
	InputCostPerTokenPriority           float64 `json:"input_cost_per_token_priority"`
	OutputCostPerToken                  float64 `json:"output_cost_per_token"`
	OutputCostPerTokenPriority          float64 `json:"output_cost_per_token_priority"`
	CacheCreationInputTokenCost         float64 `json:"cache_creation_input_token_cost"`
	CacheCreationInputTokenCostPriority float64 `json:"cache_creation_input_token_cost_priority"`
	CacheCreationInputTokenCostAbove1hr float64 `json:"cache_creation_input_token_cost_above_1hr"`
	CacheReadInputTokenCost             float64 `json:"cache_read_input_token_cost"`
	CacheReadInputTokenCostPriority     float64 `json:"cache_read_input_token_cost_priority"`
	LongContextInputTokenThreshold      int     `json:"long_context_input_token_threshold,omitempty"`
	LongContextInputCostMultiplier      float64 `json:"long_context_input_cost_multiplier,omitempty"`
	LongContextOutputCostMultiplier     float64 `json:"long_context_output_cost_multiplier,omitempty"`
	SupportsServiceTier                 bool    `json:"supports_service_tier"`
	LiteLLMProvider                     string  `json:"litellm_provider"`
	Mode                                string  `json:"mode"`
	SupportsPromptCaching               bool    `json:"supports_prompt_caching"`
	OutputCostPerImage                  float64 `json:"output_cost_per_image"`       // 图片生成模型每张图片价格
	OutputCostPerImageToken             float64 `json:"output_cost_per_image_token"` // 图片输出 token 价格

	// TokenPricingAbsent 表示源数据中 input/output token 价格均缺失（仅有图片价）。
	// 此类条目只可用于图片计费，token 计费必须回退到 fallback 或 fail-closed，
	// 否则 token 流量会被按 $0 计费。零值（false）表示条目具备 token 价格。
	TokenPricingAbsent bool `json:"-"`
}

// PricingRemoteClient 远程价格数据获取接口
type PricingRemoteClient = ports.PricingRemoteClient

// LiteLLMRawEntry 用于解析原始JSON数据
type LiteLLMRawEntry struct {
	Currency                            *string  `json:"currency"`
	InputCostPerToken                   *float64 `json:"input_cost_per_token"`
	InputCostPerTokenPriority           *float64 `json:"input_cost_per_token_priority"`
	OutputCostPerToken                  *float64 `json:"output_cost_per_token"`
	OutputCostPerTokenPriority          *float64 `json:"output_cost_per_token_priority"`
	CacheCreationInputTokenCost         *float64 `json:"cache_creation_input_token_cost"`
	CacheCreationInputTokenCostPriority *float64 `json:"cache_creation_input_token_cost_priority"`
	CacheCreationInputTokenCostAbove1hr *float64 `json:"cache_creation_input_token_cost_above_1hr"`
	CacheReadInputTokenCost             *float64 `json:"cache_read_input_token_cost"`
	CacheReadInputTokenCostPriority     *float64 `json:"cache_read_input_token_cost_priority"`
	LongContextInputTokenThreshold      *int     `json:"long_context_input_token_threshold"`
	LongContextInputCostMultiplier      *float64 `json:"long_context_input_cost_multiplier"`
	LongContextOutputCostMultiplier     *float64 `json:"long_context_output_cost_multiplier"`
	SupportsServiceTier                 bool     `json:"supports_service_tier"`
	LiteLLMProvider                     string   `json:"litellm_provider"`
	Mode                                string   `json:"mode"`
	SupportsPromptCaching               bool     `json:"supports_prompt_caching"`
	OutputCostPerImage                  *float64 `json:"output_cost_per_image"`
	OutputCostPerImageToken             *float64 `json:"output_cost_per_image_token"`
}

// PricingService 动态价格服务

type PricingService struct {
	cfg          *config.Config
	remoteClient PricingRemoteClient
	mu           sync.RWMutex
	pricingData  map[string]*LiteLLMModelPricing
	lastUpdated  time.Time
	localHash    string

	// 停止信号
	stopCh   chan struct{}
	stopOnce sync.Once
	wg       sync.WaitGroup
}

// NewPricingService 创建价格服务
func NewPricingService(cfg *config.Config, remoteClient PricingRemoteClient) *PricingService {
	s := &PricingService{
		cfg:          cfg,
		remoteClient: remoteClient,
		pricingData:  make(map[string]*LiteLLMModelPricing),
		stopCh:       make(chan struct{}),
	}
	return s
}

// Initialize 初始化价格服务
// Initialize 构建运行期价格数据。
//
// 文件层（/app/data/pricing 下载、热更新调度、fallback 文件）已随 Phase 4.3 退役：
// 价格来自 model_prices 注册表（主）与编译进二进制的 catalog（兜底）。这里只把
// 内嵌 catalog 的 fallback 数据装载进内存，供 runtimeDataLookup 命中历史请求的
// 模型名；注册表覆盖它。
func (s *PricingService) Initialize() error {
	for key, entry := range modelcatalog.FallbackPricing() {
		e := entry
		s.pricingData[strings.ToLower(key)] = &LiteLLMModelPricing{
			Currency:                        string(domain.NormalizePricingCurrency(e.Currency)),
			InputCostPerToken:               e.InputCostPerToken,
			OutputCostPerToken:              e.OutputCostPerToken,
			CacheCreationInputTokenCost:     e.CacheCreationInputTokenCost,
			CacheReadInputTokenCost:         e.CacheReadInputTokenCost,
			LongContextInputTokenThreshold:  e.LongContextInputTokenThreshold,
			LongContextInputCostMultiplier:  e.LongContextInputCostMultiplier,
			LongContextOutputCostMultiplier: e.LongContextOutputCostMultiplier,
			Mode:                            "chat",
		}
	}
	logger.LegacyPrintf("service.pricing", "[Pricing] Service initialized with %d embedded models", len(s.pricingData))
	return nil
}

// Stop 停止价格服务（幂等，重复调用不会 panic）
func (s *PricingService) Stop() {
	s.stopOnce.Do(func() {
		close(s.stopCh)
		s.wg.Wait()
		logger.LegacyPrintf("service.pricing", "%s", "[Pricing] Service stopped")
	})
}

// parsePricingData 解析价格数据（处理各种格式）
func (s *PricingService) parsePricingData(body []byte) (map[string]*LiteLLMModelPricing, error) {
	// 首先解析为 map[string]json.RawMessage
	var rawData map[string]json.RawMessage
	if err := json.Unmarshal(body, &rawData); err != nil {
		return nil, fmt.Errorf("parse raw JSON: %w", err)
	}

	result := make(map[string]*LiteLLMModelPricing)
	skipped := 0

	for modelName, rawEntry := range rawData {
		// 跳过 sample_spec 等文档条目
		if modelName == "sample_spec" {
			continue
		}

		// 尝试解析每个条目
		var entry LiteLLMRawEntry
		if err := json.Unmarshal(rawEntry, &entry); err != nil {
			skipped++
			continue
		}

		// 只保留有有效价格的条目
		if entry.InputCostPerToken == nil && entry.OutputCostPerToken == nil && entry.OutputCostPerImage == nil && entry.OutputCostPerImageToken == nil {
			continue
		}

		pricing := &LiteLLMModelPricing{
			Currency:              "USD",
			LiteLLMProvider:       entry.LiteLLMProvider,
			Mode:                  entry.Mode,
			SupportsPromptCaching: entry.SupportsPromptCaching,
			SupportsServiceTier:   entry.SupportsServiceTier,
			TokenPricingAbsent:    entry.InputCostPerToken == nil && entry.OutputCostPerToken == nil,
		}
		if entry.Currency != nil {
			pricing.Currency = strings.ToUpper(strings.TrimSpace(*entry.Currency))
		}

		if entry.InputCostPerToken != nil {
			pricing.InputCostPerToken = *entry.InputCostPerToken
		}
		if entry.InputCostPerTokenPriority != nil {
			pricing.InputCostPerTokenPriority = *entry.InputCostPerTokenPriority
		}
		if entry.OutputCostPerToken != nil {
			pricing.OutputCostPerToken = *entry.OutputCostPerToken
		}
		if entry.OutputCostPerTokenPriority != nil {
			pricing.OutputCostPerTokenPriority = *entry.OutputCostPerTokenPriority
		}
		if entry.CacheCreationInputTokenCost != nil {
			pricing.CacheCreationInputTokenCost = *entry.CacheCreationInputTokenCost
		}
		if entry.CacheCreationInputTokenCostPriority != nil {
			pricing.CacheCreationInputTokenCostPriority = *entry.CacheCreationInputTokenCostPriority
		}
		if entry.CacheCreationInputTokenCostAbove1hr != nil {
			pricing.CacheCreationInputTokenCostAbove1hr = *entry.CacheCreationInputTokenCostAbove1hr
		}
		if entry.CacheReadInputTokenCost != nil {
			pricing.CacheReadInputTokenCost = *entry.CacheReadInputTokenCost
		}
		if entry.CacheReadInputTokenCostPriority != nil {
			pricing.CacheReadInputTokenCostPriority = *entry.CacheReadInputTokenCostPriority
		}
		if entry.LongContextInputTokenThreshold != nil {
			pricing.LongContextInputTokenThreshold = *entry.LongContextInputTokenThreshold
		}
		if entry.LongContextInputCostMultiplier != nil {
			pricing.LongContextInputCostMultiplier = *entry.LongContextInputCostMultiplier
		}
		if entry.LongContextOutputCostMultiplier != nil {
			pricing.LongContextOutputCostMultiplier = *entry.LongContextOutputCostMultiplier
		}

		// LiteLLM 风格的长上下文绝对价字段（如 input_cost_per_token_above_272k_tokens）
		// 并未携带 multiplier。解析为「阈值 + 超阈值单价 / 基准单价」的倍率形式，
		// 使 >threshold 的整请求按官方阶梯翻倍（见 gpt-6-astra、gpt-5.4 等）。
		applyLiteLLMAbovePricing(rawEntry, pricing)

		if entry.OutputCostPerImage != nil {
			pricing.OutputCostPerImage = *entry.OutputCostPerImage
		}
		if entry.OutputCostPerImageToken != nil {
			pricing.OutputCostPerImageToken = *entry.OutputCostPerImageToken
		}

		result[modelName] = pricing
	}

	if skipped > 0 {
		logger.LegacyPrintf("service.pricing", "[Pricing] Skipped %d invalid entries", skipped)
	}

	if len(result) == 0 {
		return nil, fmt.Errorf("no valid pricing entries found")
	}

	return result, nil
}

// liteLLMAboveFieldPattern 匹配 LiteLLM 长上下文绝对价字段，如
// input_cost_per_token_above_272k_tokens / output_cost_per_token_above_200k_tokens /
// cache_read_input_token_cost_above_200k_tokens / cache_creation_input_token_cost_above_200k_tokens。
// 捕获组：1=价格槽位（input/output/cache_read_input/cache_creation_input），2=阈值（千 token）。
var liteLLMAboveFieldPattern = regexp.MustCompile(
	`^(input|output|cache_read_input|cache_creation_input)_cost_per_token(?:_priority)?_above_(\d+)k_tokens$`,
)

// applyLiteLLMAbovePricing 解析 LiteLLM 的 *_above_<N>k_tokens 绝对价字段，
// 统一换算为 LongContextInputTokenThreshold + Input/Output 倍率。
//
// 语义对齐 computeTokenBreakdown：当整请求 input+ cache 超过阈值时，input/output/
// cache_read/cache_creation 均按 multiplier 翻倍。LiteLLM 的 above 价本身就是「上下文
// 超阈值时的整单单价」，所以 multiplier = abovePrice / basePrice。
//
// 已有显式 multiplier 字段时以显式值为准（如 gpt-5.6-luna 同时给两种格式）。
func applyLiteLLMAbovePricing(rawEntry json.RawMessage, pricing *LiteLLMModelPricing) {
	if pricing == nil {
		return
	}
	var fields map[string]json.RawMessage
	if err := json.Unmarshal(rawEntry, &fields); err != nil {
		return
	}

	type abovePrice struct {
		slot      string // input / output / cache_read_input / cache_creation_input
		threshold int    // tokens
		price     float64
		priority  bool
	}
	var found []abovePrice
	for key, raw := range fields {
		m := liteLLMAboveFieldPattern.FindStringSubmatch(key)
		if m == nil {
			continue
		}
		thresholdK, err := strconv.Atoi(m[2])
		if err != nil || thresholdK <= 0 {
			continue
		}
		var price float64
		if err := json.Unmarshal(raw, &price); err != nil || price <= 0 {
			continue
		}
		found = append(found, abovePrice{
			slot:      m[1],
			threshold: thresholdK * 1000,
			price:     price,
			priority:  strings.Contains(key, "_priority"),
		})
	}
	if len(found) == 0 {
		return
	}

	// 取最小的 above 阈值作为长上下文阈值（模型可能同时声明 200k/272k 多档，
	// LiteLLM 对同族模型一般一致；取最小保证 earliest 触发，偏保守）。
	minThreshold := 0
	for _, f := range found {
		if minThreshold == 0 || f.threshold < minThreshold {
			minThreshold = f.threshold
		}
	}
	if pricing.LongContextInputTokenThreshold <= 0 {
		pricing.LongContextInputTokenThreshold = minThreshold
	}

	// 换算 multiplier：above/base。input 基准价与 output 基准价分别对应。
	// cache_read/cache_creation 本身没有独立倍率字段，复用 input 侧倍率
	// （computeTokenBreakdown 里 cacheRead 与 input 同乘 LongContextInputMultiplier）。
	for _, f := range found {
		if f.threshold != minThreshold {
			continue
		}
		switch f.slot {
		case "input":
			if f.priority {
				continue // priority above 价仅用于 priority tier，不驱动通用倍率
			}
			if pricing.InputCostPerToken > 0 && pricing.LongContextInputCostMultiplier <= 0 {
				pricing.LongContextInputCostMultiplier = f.price / pricing.InputCostPerToken
			}
		case "output":
			if f.priority {
				continue
			}
			if pricing.OutputCostPerToken > 0 && pricing.LongContextOutputCostMultiplier <= 0 {
				pricing.LongContextOutputCostMultiplier = f.price / pricing.OutputCostPerToken
			}
		}
	}
}

// loadPricingData 从本地文件加载价格数据
func (s *PricingService) loadPricingData(filePath string) error {
	data, err := os.ReadFile(filePath)
	if err != nil {
		return fmt.Errorf("read file failed: %w", err)
	}

	// 使用灵活的解析方式
	pricingData, err := s.parsePricingData(data)
	if err != nil {
		return fmt.Errorf("parse pricing data: %w", err)
	}
	pricingData = s.mergeFallbackPricingData(pricingData)

	// 计算哈希
	hash := sha256.Sum256(data)
	hashStr := hex.EncodeToString(hash[:])

	s.mu.Lock()
	s.pricingData = pricingData
	s.localHash = hashStr

	info, _ := os.Stat(filePath)
	if info != nil {
		s.lastUpdated = info.ModTime()
	} else {
		s.lastUpdated = time.Now()
	}
	s.mu.Unlock()

	logger.LegacyPrintf("service.pricing", "[Pricing] Loaded %d models from %s", len(pricingData), filePath)
	return nil
}

func (s *PricingService) mergeFallbackPricingData(data map[string]*LiteLLMModelPricing) map[string]*LiteLLMModelPricing {
	if data == nil {
		data = make(map[string]*LiteLLMModelPricing)
	}
	if s == nil || s.cfg == nil || strings.TrimSpace(s.cfg.Pricing.FallbackFile) == "" {
		return data
	}
	fallbackBody, err := os.ReadFile(s.cfg.Pricing.FallbackFile)
	if err != nil {
		logger.LegacyPrintf("service.pricing", "[Pricing] Fallback merge skipped: %v", err)
		return data
	}
	fallbackData, err := s.parsePricingData(fallbackBody)
	if err != nil {
		logger.LegacyPrintf("service.pricing", "[Pricing] Fallback merge parse skipped: %v", err)
		return data
	}
	merged := 0
	for modelName, pricing := range fallbackData {
		if _, ok := data[modelName]; ok {
			continue
		}
		data[modelName] = pricing
		merged++
	}
	if merged > 0 {
		logger.LegacyPrintf("service.pricing", "[Pricing] Merged %d fallback-only models", merged)
	}
	return data
}

// fetchRemoteHash 从远程获取哈希值
func (s *PricingService) fetchRemoteHash() (string, error) {
	hashURL, err := s.validatePricingURL(s.cfg.Pricing.HashURL)
	if err != nil {
		return "", err
	}

	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()

	hash, err := s.remoteClient.FetchHashText(ctx, hashURL)
	if err != nil {
		return "", err
	}
	return strings.TrimSpace(hash), nil
}

func (s *PricingService) validatePricingURL(raw string) (string, error) {
	if s.cfg != nil && !s.cfg.Security.URLAllowlist.Enabled {
		normalized, err := urlvalidator.ValidateURLFormat(raw, s.cfg.Security.URLAllowlist.AllowInsecureHTTP)
		if err != nil {
			return "", fmt.Errorf("invalid pricing url: %w", err)
		}
		return normalized, nil
	}
	normalized, err := urlvalidator.ValidateHTTPSURL(raw, urlvalidator.ValidationOptions{
		AllowedHosts:     s.cfg.Security.URLAllowlist.PricingHosts,
		RequireAllowlist: true,
		AllowPrivate:     s.cfg.Security.URLAllowlist.AllowPrivateHosts,
	})
	if err != nil {
		return "", fmt.Errorf("invalid pricing url: %w", err)
	}
	return normalized, nil
}

// GetModelPricing 获取模型价格（带模糊匹配）
func (s *PricingService) GetModelPricing(modelName string) *LiteLLMModelPricing {
	s.mu.RLock()
	defer s.mu.RUnlock()

	if modelName == "" {
		return nil
	}

	// 标准化模型名称（同时兼容 "models/xxx"、VertexAI 资源名等前缀）
	modelLower := strings.ToLower(strings.TrimSpace(modelName))
	lookupCandidates := s.buildModelLookupCandidates(modelLower)

	// 运行期数据层：精确 → 变体归一 → 去版本号模糊匹配。
	//
	// 静态常量层（openAIGPT5x* 系列）与模型家族/前缀匹配已随 Phase 4 退役：
	// 生产自 2026-11-06 起价格来自 model_prices 注册表，静态层只会用过期常量
	// 覆盖正确价（gpt-5.5 曾因此少收一半）。未命中即返回 nil，由调用方 fail-closed。
	if _, pricing := s.runtimeDataLookup(lookupCandidates); pricing != nil {
		return pricing
	}
	return nil
}

// runtimeDataLookup 返回运行期数据层（pricingData，来自定价文件装载）的命中键与价格，
// 即 GetModelPricing 的第 1-3 步。供 GetModelPricing 与诊断（RuntimeDataMatch）共用，
// 保证「生效判断」只有一份实现。
func (s *PricingService) runtimeDataLookup(lookupCandidates []string) (string, *LiteLLMModelPricing) {
	// 1. 精确匹配
	for _, candidate := range lookupCandidates {
		if candidate == "" {
			continue
		}
		if pricing, ok := s.pricingData[candidate]; ok {
			return candidate, pricing
		}
	}

	// 2. 处理常见的模型名称变体
	// claude-opus-4-5-20251101 -> claude-opus-4.5-20251101
	for _, candidate := range lookupCandidates {
		normalized := strings.ReplaceAll(candidate, "-4-5-", "-4.5-")
		if pricing, ok := s.pricingData[normalized]; ok {
			return normalized, pricing
		}
	}

	// 3. 尝试模糊匹配（去掉版本号后缀）
	// claude-opus-4-5-20251101 -> claude-opus-4.5
	baseName := s.extractBaseName(lookupCandidates[0])
	for key, pricing := range s.pricingData {
		keyBase := s.extractBaseName(strings.ToLower(key))
		if keyBase == baseName {
			return key, pricing
		}
	}
	return "", nil
}

// RuntimeDataMatch 诊断用：仅报告运行期数据层（启动期从内嵌目录装载）是否命中。
// 不做家族/前缀兜底，用于区分「目录里有这条价」与「注册表兜上来的」。
func (s *PricingService) RuntimeDataMatch(modelName string) (string, bool) {
	if s == nil || modelName == "" {
		return "", false
	}
	modelLower := strings.ToLower(strings.TrimSpace(modelName))
	s.mu.RLock()
	defer s.mu.RUnlock()
	key, _ := s.runtimeDataLookup(s.buildModelLookupCandidates(modelLower))
	return key, key != ""
}

// extractBaseName 提取基础模型名称（去掉日期版本号与 v1:0 之类的版本标记）。
// runtimeDataLookup 第 3 步（去版本号模糊匹配）使用。
func (s *PricingService) extractBaseName(model string) string {
	parts := strings.Split(model, "-")
	result := make([]string, 0, len(parts))
	for _, part := range parts {
		// 跳过看起来像日期的部分（8位数字）
		if len(part) == 8 && isNumeric(part) {
			continue
		}
		// 跳过版本号（如 v1:0）
		if strings.Contains(part, ":") {
			continue
		}
		result = append(result, part)
	}
	return strings.Join(result, "-")
}

func (s *PricingService) buildModelLookupCandidates(modelLower string) []string {
	// Prefer canonical model name first (this also improves billing compatibility with "models/xxx").
	candidates := []string{
		normalizeModelNameForPricing(modelLower),
		modelLower,
	}
	candidates = append(candidates,
		strings.TrimPrefix(modelLower, "models/"),
		lastSegment(modelLower),
		lastSegment(strings.TrimPrefix(modelLower, "models/")),
	)

	seen := make(map[string]struct{}, len(candidates))
	out := make([]string, 0, len(candidates))
	for _, c := range candidates {
		c = strings.TrimSpace(c)
		if c == "" {
			continue
		}
		if _, ok := seen[c]; ok {
			continue
		}
		seen[c] = struct{}{}
		out = append(out, c)
	}
	if len(out) == 0 {
		return []string{modelLower}
	}
	return out
}

func normalizeModelNameForPricing(model string) string {
	// Common Gemini/VertexAI forms:
	// - models/gemini-2.0-flash-exp
	// - publishers/google/models/gemini-2.5-pro
	// - projects/.../locations/.../publishers/google/models/gemini-2.5-pro
	model = strings.TrimSpace(model)
	model = strings.TrimLeft(model, "/")
	model = strings.TrimPrefix(model, "models/")
	model = strings.TrimPrefix(model, "publishers/google/models/")

	if idx := strings.LastIndex(model, "/publishers/google/models/"); idx != -1 {
		model = model[idx+len("/publishers/google/models/"):]
	}
	if idx := strings.LastIndex(model, "/models/"); idx != -1 {
		model = model[idx+len("/models/"):]
	}

	model = strings.TrimLeft(model, "/")
	if canonical := canonicalizeOpenAIModelAliasSpelling(model); canonical != "" {
		if canonical == "gpt-5.6" {
			return "gpt-5.6-sol"
		}
		if suffix, ok := strings.CutPrefix(canonical, "gpt-5.6-"); ok && (suffix == "max" || isKnownCodexModelSuffix(suffix)) {
			return "gpt-5.6-sol"
		}
		// GPT-6 家族同理：裸 gpt-6 与 effort 变体落到当前一代 sol 档，具体型号
		// （6.2-astra / 6.2-sol / 6.1-terra / 6-astra …）在 canonicalize 后精确匹配。
		if canonical == "gpt-6" {
			return "gpt-6.2-sol"
		}
		if suffix, ok := strings.CutPrefix(canonical, "gpt-6-"); ok && isKnownCodexModelSuffix(suffix) {
			return "gpt-6.2-sol"
		}
		return canonical
	}
	return model
}

func lastSegment(model string) string {
	if idx := strings.LastIndex(model, "/"); idx != -1 {
		return model[idx+1:]
	}
	return model
}

// ListModelNamesByProvider returns all model names in the catalog whose
// LiteLLMProvider matches the given provider string (case-insensitive).
// The returned slice is sorted alphabetically.
func (s *PricingService) ListModelNamesByProvider(provider string) []string {
	s.mu.RLock()
	defer s.mu.RUnlock()

	provider = strings.ToLower(strings.TrimSpace(provider))
	names := make([]string, 0)
	for name, p := range s.pricingData {
		if strings.ToLower(p.LiteLLMProvider) == provider {
			names = append(names, name)
		}
	}
	sort.Strings(names)
	return names
}

// isNumeric 检查字符串是否为纯数字
func isNumeric(s string) bool {
	for _, c := range s {
		if c < '0' || c > '9' {
			return false
		}
	}
	return true
}
