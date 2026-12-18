package service

import (
	"bufio"
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"strings"
	"time"

	"github.com/Wei-Shaw/sub2api/internal/pkg/apicompat"
	"github.com/Wei-Shaw/sub2api/internal/pkg/logger"
	"github.com/Wei-Shaw/sub2api/internal/ports"

	"github.com/gin-gonic/gin"
	"github.com/tidwall/sjson"
	"go.uber.org/zap"
)

// GeminiGatewayService 承载标准 Gemini 原生协议（/v1beta/models/{model}:{action}）。
//
// 与 AntigravityGatewayService.ForwardGemini 的区别：这里不做任何请求改写
// （antigravity 需要转换成它自己的格式），只做鉴权替换、透传与 usage 提取，
// 因此可以对接任意标准 Gemini 兼容上游（官方、第三方中转）。
type GeminiGatewayService struct {
	httpUpstream   ports.HTTPUpstream
	channelService *ChannelService
}

// NewGeminiGatewayService 创建标准 Gemini 上游服务。
func NewGeminiGatewayService(httpUpstream ports.HTTPUpstream, channelService ...*ChannelService) *GeminiGatewayService {
	svc := &GeminiGatewayService{httpUpstream: httpUpstream}
	if len(channelService) > 0 {
		svc.channelService = channelService[0]
	}
	return svc
}

// GeminiBaseURL 返回账号配置的 Gemini 根地址（默认官方地址）。
func GeminiBaseURL(account *Account) string {
	if account != nil {
		if base := strings.TrimSpace(account.GetCredential("base_url")); base != "" {
			return strings.TrimRight(base, "/")
		}
	}
	return "https://generativelanguage.googleapis.com"
}

// GeminiForwardInput 是一次 Gemini 原生转发的输入。
type GeminiForwardInput struct {
	Account *Account
	// Model 是模型名（不含 models/ 前缀）。
	Model string
	// Action 是 generateContent / streamGenerateContent / countTokens。
	Action string
	// Body 是客户端原始请求体。
	Body []byte
	// Stream 决定响应是否按 SSE 透传。
	Stream bool
}

// GeminiForwardResult 是一次 Gemini 转发的统计结果（响应已写入 gin.Context）。
type GeminiForwardResult struct {
	InputTokens     int
	OutputTokens    int
	CacheRead       int
	Model           string
	ReasoningEffort *string
	StatusCode      int
	Duration        time.Duration
}

// Forward 把 Gemini 原生请求透传到上游，并把响应写回客户端。
//
// 非流式：整体读回、解析 usageMetadata、一次性写出。
// 流式：逐块透传（保留 SSE 帧原样），同时旁路解析 usageMetadata 供计费。
func (s *GeminiGatewayService) Forward(ctx context.Context, c *gin.Context, input GeminiForwardInput) (*GeminiForwardResult, error) {
	if s == nil || s.httpUpstream == nil {
		return nil, fmt.Errorf("gemini gateway service unavailable")
	}
	if input.Account == nil {
		return nil, fmt.Errorf("gemini account is required")
	}

	apiKey := strings.TrimSpace(input.Account.GetCredential("api_key"))
	if apiKey == "" {
		return nil, fmt.Errorf("gemini account %d has no api_key credential", input.Account.ID)
	}

	url := fmt.Sprintf("%s/v1beta/models/%s:%s", GeminiBaseURL(input.Account), input.Model, input.Action)
	requestBody := input.Body
	if s.channelService != nil && input.Action != "countTokens" {
		// 客户端显式传了 thinking level 时校验是否属于模型支持的档位；不支持则本地报错。
		if rawEffort := explicitGeminiEffort(requestBody); rawEffort != "" {
			if err := s.channelService.validateExplicitReasoningEffort(ctx, input.Model, rawEffort); err != nil {
				return nil, err
			}
		}
		// 客户端未指定 thinking 控制时，按模型注册表注入默认档（显式传值不动）。
		if injected := s.channelService.applyDefaultReasoningEffortToGeminiBody(ctx, requestBody, input.Model); len(injected) > 0 {
			requestBody = injected
		}
	}
	reasoningEffort := geminiRequestReasoningEffort(requestBody)
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, url, bytes.NewReader(requestBody))
	if err != nil {
		return nil, fmt.Errorf("build gemini request: %w", err)
	}
	req.Header.Set("Content-Type", "application/json")
	// 标准 Gemini 鉴权：x-goog-api-key（也兼容 ?key= 查询参数，这里用 header 更安全）。
	req.Header.Set("x-goog-api-key", apiKey)

	started := time.Now()
	resp, err := s.httpUpstream.Do(req, input.Account.GetCredential("proxy_url"), input.Account.ID, input.Account.Concurrency)
	if err != nil {
		return nil, fmt.Errorf("gemini upstream request failed: %w", err)
	}
	defer func() { _ = resp.Body.Close() }()

	result := &GeminiForwardResult{StatusCode: resp.StatusCode, Duration: time.Since(started), ReasoningEffort: reasoningEffort}

	// 上游错误：原样透传 Google 错误格式，不翻译。
	if resp.StatusCode != http.StatusOK {
		body, _ := io.ReadAll(resp.Body)
		c.Data(resp.StatusCode, "application/json", body)
		return result, nil
	}

	if input.Stream {
		return s.forwardStream(c, resp, result)
	}
	return s.forwardBuffered(c, resp, result)
}

// forwardBuffered 处理非流式响应：解析 usageMetadata 后整体写出。
func (s *GeminiGatewayService) forwardBuffered(c *gin.Context, resp *http.Response, result *GeminiForwardResult) (*GeminiForwardResult, error) {
	body, err := io.ReadAll(resp.Body)
	if err != nil {
		return result, fmt.Errorf("read gemini response: %w", err)
	}

	var parsed struct {
		ModelVersion  string `json:"modelVersion"`
		UsageMetadata struct {
			PromptTokenCount        int `json:"promptTokenCount"`
			CandidatesTokenCount    int `json:"candidatesTokenCount"`
			CachedContentTokenCount int `json:"cachedContentTokenCount"`
		} `json:"usageMetadata"`
	}
	if err := json.Unmarshal(body, &parsed); err == nil {
		result.Model = parsed.ModelVersion
		result.InputTokens = parsed.UsageMetadata.PromptTokenCount
		result.OutputTokens = parsed.UsageMetadata.CandidatesTokenCount
		result.CacheRead = parsed.UsageMetadata.CachedContentTokenCount
	} else {
		logger.L().Warn("gemini.usage_parse_failed", zap.Error(err))
	}

	c.Data(http.StatusOK, "application/json", body)
	return result, nil
}

// forwardStream 处理流式响应：逐块透传并旁路累计 usageMetadata。
//
// Gemini 的 streamGenerateContent 返回 JSON 数组或 SSE（取决于 alt=sse）。
// 这里不解析帧结构，只做字节透传；usage 从每个 chunk 里尽力提取（最后一个 chunk
// 通常带完整 usageMetadata）。
func (s *GeminiGatewayService) forwardStream(c *gin.Context, resp *http.Response, result *GeminiForwardResult) (*GeminiForwardResult, error) {
	contentType := resp.Header.Get("Content-Type")
	if contentType == "" {
		contentType = "text/event-stream"
	}
	c.Header("Content-Type", contentType)
	c.Header("Cache-Control", "no-cache")
	c.Header("X-Accel-Buffering", "no")
	c.Status(http.StatusOK)

	flusher, _ := c.Writer.(http.Flusher)
	// 按行读取：SSE 帧以换行分隔，逐行透传的同时旁路解析 usage。
	// 直接按字节块透传会把帧切碎，导致 usage 提取失败。
	reader := bufio.NewReaderSize(resp.Body, 32*1024)
	for {
		line, readErr := reader.ReadBytes('\n')
		if len(line) > 0 {
			s.extractStreamUsage(line, result)
			if _, writeErr := c.Writer.Write(line); writeErr != nil {
				return result, nil // 客户端断开
			}
			if flusher != nil {
				flusher.Flush()
			}
		}
		if readErr != nil {
			if readErr == io.EOF {
				return result, nil
			}
			return result, fmt.Errorf("read gemini stream: %w", readErr)
		}
	}
}

// extractStreamUsage 从流式 chunk 里尽力提取 usageMetadata。
func (s *GeminiGatewayService) extractStreamUsage(chunk []byte, result *GeminiForwardResult) {
	if !bytes.Contains(chunk, []byte("usageMetadata")) {
		return
	}
	// chunk 可能是 SSE 帧（"data: {...}"）或裸 JSON 片段；取最外层 { 到 } 尝试解析。
	start := bytes.IndexByte(chunk, '{')
	end := bytes.LastIndexByte(chunk, '}')
	if start < 0 || end <= start {
		return
	}
	var parsed struct {
		ModelVersion  string `json:"modelVersion"`
		UsageMetadata struct {
			PromptTokenCount        int `json:"promptTokenCount"`
			CandidatesTokenCount    int `json:"candidatesTokenCount"`
			CachedContentTokenCount int `json:"cachedContentTokenCount"`
		} `json:"usageMetadata"`
	}
	if err := json.Unmarshal(chunk[start:end+1], &parsed); err != nil {
		return
	}
	if parsed.UsageMetadata.PromptTokenCount > 0 {
		result.InputTokens = parsed.UsageMetadata.PromptTokenCount
	}
	if parsed.UsageMetadata.CandidatesTokenCount > 0 {
		result.OutputTokens = parsed.UsageMetadata.CandidatesTokenCount
	}
	if parsed.UsageMetadata.CachedContentTokenCount > 0 {
		result.CacheRead = parsed.UsageMetadata.CachedContentTokenCount
	}
	if parsed.ModelVersion != "" {
		result.Model = parsed.ModelVersion
	}
}

// ForwardAsChatCompletions 以 OpenAI chat/completions 协议承载一次 Gemini 请求。
//
// 入站是 OpenAI 请求体，出站是 OpenAI 响应体；中间负责双向转换。供只会说
// chat/completions 的客户端（ZCode 等）使用 gemini 供给。
//
// 与 Forward 的区别：Forward 是原生协议直透（请求体与响应体都不改），
// 本方法需要改写两侧，因此单独实现，不污染原生路径。
func (s *GeminiGatewayService) ForwardAsChatCompletions(
	ctx context.Context,
	c *gin.Context,
	account *Account,
	model string,
	body []byte,
	stream bool,
) (*GeminiForwardResult, error) {
	if s == nil || s.httpUpstream == nil {
		return nil, fmt.Errorf("gemini gateway service unavailable")
	}
	if account == nil {
		return nil, fmt.Errorf("gemini account is required")
	}

	apiKey := strings.TrimSpace(account.GetCredential("api_key"))
	if apiKey == "" {
		return nil, fmt.Errorf("gemini account %d has no api_key credential", account.ID)
	}

	// 账号级模型映射：入站模型名 → 上游模型名（与原生 /v1beta 路径同一套语义）。
	upstreamModel := model
	if mapped, matched := account.ResolveMappedModel(model); matched && mapped != "" {
		upstreamModel = mapped
	}

	converted, err := apicompat.ChatCompletionsToGeminiRequest(body)
	if err != nil {
		return nil, err
	}
	if s.channelService != nil {
		// 客户端显式传了推理强度时校验是否属于模型支持的档位；不支持则本地报错。
		if rawEffort := explicitOpenAIChatEffort(body); rawEffort != "" {
			if err := s.channelService.validateExplicitReasoningEffort(ctx, upstreamModel, rawEffort); err != nil {
				return nil, err
			}
		}
		// Chat Completions 转换本身忽略 reasoning 字段；把客户端显式档位映射到 Gemini
		// thinkingConfig，未指定时再按模型注册表注入默认档。
		if rawEffort := explicitOpenAIChatEffort(body); rawEffort != "" {
			if updated, setErr := sjson.SetBytes(converted, "generationConfig.thinkingConfig.thinkingLevel", normalizeReasoningEffortValue(rawEffort)); setErr == nil {
				converted = updated
			}
		}
		if injected := s.channelService.applyDefaultReasoningEffortToGeminiBody(ctx, converted, upstreamModel); len(injected) > 0 {
			converted = injected
		}
	}
	reasoningEffort := geminiRequestReasoningEffort(converted)

	action := "generateContent"
	if stream {
		action = "streamGenerateContent"
	}
	url := fmt.Sprintf("%s/v1beta/models/%s:%s", GeminiBaseURL(account), upstreamModel, action)
	if stream {
		// alt=sse 让上游返回 SSE；否则 streamGenerateContent 返回 JSON 数组，
		// 逐帧解析会复杂得多。
		url += "?alt=sse"
	}

	req, err := http.NewRequestWithContext(ctx, http.MethodPost, url, bytes.NewReader(converted))
	if err != nil {
		return nil, fmt.Errorf("build gemini request: %w", err)
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("x-goog-api-key", apiKey)

	started := time.Now()
	resp, err := s.httpUpstream.Do(req, account.GetCredential("proxy_url"), account.ID, account.Concurrency)
	if err != nil {
		return nil, fmt.Errorf("gemini upstream request failed: %w", err)
	}
	defer func() { _ = resp.Body.Close() }()

	result := &GeminiForwardResult{StatusCode: resp.StatusCode, Duration: time.Since(started), ReasoningEffort: reasoningEffort}

	if resp.StatusCode != http.StatusOK {
		upstreamBody, _ := io.ReadAll(resp.Body)
		// 上游拒绝时记录转换后请求体的摘要与开头，用于定位协议转换问题
		// （例如上游对某个字段比官方更严格）。请求体不含凭据，只有消息内容。
		logger.L().Warn("gemini.cc_upstream_rejected",
			zap.Int64("account_id", account.ID),
			zap.Int("status", resp.StatusCode),
			zap.String("url", url),
			zap.String("upstream_model", upstreamModel),
			zap.String("converted_sha256", fmt.Sprintf("%x", sha256.Sum256(converted))),
			zap.Int("converted_bytes", len(converted)),
			zap.String("converted_excerpt", truncateGeminiDebugBody(converted, 4096)),
			zap.String("upstream_error", truncateGeminiDebugBody(upstreamBody, 512)),
		)
		// 上游错误体是 Google 格式，翻译成 OpenAI 错误形状以保持客户端协议一致。
		writeGeminiUpstreamErrorAsOpenAI(c, resp.StatusCode, upstreamBody)
		return result, nil
	}

	if stream {
		return s.forwardStreamAsChatCompletions(c, resp, result, model)
	}
	return s.forwardBufferedAsChatCompletions(c, resp, result, model)
}

// forwardBufferedAsChatCompletions 非流式：读全量 Gemini 响应，转成 chat.completion。
func (s *GeminiGatewayService) forwardBufferedAsChatCompletions(
	c *gin.Context,
	resp *http.Response,
	result *GeminiForwardResult,
	model string,
) (*GeminiForwardResult, error) {
	body, err := io.ReadAll(resp.Body)
	if err != nil {
		return result, fmt.Errorf("read gemini response: %w", err)
	}

	var parsed apicompat.GeminiResponse
	if err := json.Unmarshal(body, &parsed); err == nil {
		result.Model = parsed.ModelVersion
		result.InputTokens = parsed.UsageMetadata.PromptTokenCount
		result.OutputTokens = parsed.UsageMetadata.CandidatesTokenCount
		result.CacheRead = parsed.UsageMetadata.CachedContentTokenCount
	} else {
		logger.L().Warn("gemini.cc_usage_parse_failed", zap.Error(err))
	}

	converted, err := apicompat.GeminiToChatCompletionsResponse(body, model)
	if err != nil {
		return result, err
	}
	c.Data(http.StatusOK, "application/json", converted)
	return result, nil
}

// forwardStreamAsChatCompletions 流式：逐行读 Gemini SSE，转成 OpenAI chunk 帧。
func (s *GeminiGatewayService) forwardStreamAsChatCompletions(
	c *gin.Context,
	resp *http.Response,
	result *GeminiForwardResult,
	model string,
) (*GeminiForwardResult, error) {
	c.Header("Content-Type", "text/event-stream")
	c.Header("Cache-Control", "no-cache")
	c.Header("X-Accel-Buffering", "no")
	c.Status(http.StatusOK)

	flusher, _ := c.Writer.(http.Flusher)
	writeChunk := func(payload []byte) bool {
		if _, err := c.Writer.Write([]byte("data: ")); err != nil {
			return false
		}
		if _, err := c.Writer.Write(payload); err != nil {
			return false
		}
		if _, err := c.Writer.Write([]byte("\n\n")); err != nil {
			return false
		}
		if flusher != nil {
			flusher.Flush()
		}
		return true
	}

	reader := bufio.NewReaderSize(resp.Body, 32*1024)
	firstChunk := true
	// 工具调用 index 跨 chunk 持续累加；见 apicompat.GeminiToChatCompletionChunk。
	callIndex := 0
	toolCallSeen := false
	for {
		line, readErr := reader.ReadBytes('\n')
		if len(line) > 0 {
			trimmed := bytes.TrimSpace(line)
			if bytes.HasPrefix(trimmed, []byte("data:")) {
				payload := bytes.TrimSpace(bytes.TrimPrefix(trimmed, []byte("data:")))
				if len(payload) > 0 && !bytes.Equal(payload, []byte("[DONE]")) {
					// 先用原始 chunk 累计 usage（计费口径与原生路径一致）。
					s.extractStreamUsage(payload, result)

					chunk, convErr := apicompat.GeminiToChatCompletionChunk(payload, model, firstChunk, &callIndex, &toolCallSeen)
					if convErr == nil {
						firstChunk = false
						if !writeChunk(chunk) {
							return result, nil // 客户端断开
						}
					}
				}
			}
		}
		if readErr != nil {
			if readErr == io.EOF {
				break
			}
			return result, fmt.Errorf("read gemini stream: %w", readErr)
		}
	}

	// OpenAI 流以 [DONE] 收尾。
	_, _ = c.Writer.Write([]byte("data: [DONE]\n\n"))
	if flusher != nil {
		flusher.Flush()
	}
	return result, nil
}

// writeGeminiUpstreamErrorAsOpenAI 把 Google 错误体转成 OpenAI 错误形状。
func writeGeminiUpstreamErrorAsOpenAI(c *gin.Context, status int, body []byte) {
	var googleErr struct {
		Error struct {
			Code    int    `json:"code"`
			Message string `json:"message"`
			Status  string `json:"status"`
		} `json:"error"`
	}
	message := strings.TrimSpace(string(body))
	errType := "upstream_error"
	if err := json.Unmarshal(body, &googleErr); err == nil && googleErr.Error.Message != "" {
		message = googleErr.Error.Message
		if googleErr.Error.Status != "" {
			errType = strings.ToLower(googleErr.Error.Status)
		}
	}
	c.JSON(status, gin.H{"error": gin.H{
		"message": message,
		"type":    errType,
	}})
}

// ListModels 透传 GET /v1beta/models（供客户端发现可用模型）。
func (s *GeminiGatewayService) ListModels(ctx context.Context, account *Account) ([]byte, int, error) {
	if s == nil || s.httpUpstream == nil {
		return nil, 0, fmt.Errorf("gemini gateway service unavailable")
	}
	if account == nil {
		return nil, 0, fmt.Errorf("gemini account is required")
	}
	apiKey := strings.TrimSpace(account.GetCredential("api_key"))
	if apiKey == "" {
		return nil, 0, fmt.Errorf("gemini account %d has no api_key credential", account.ID)
	}

	url := GeminiBaseURL(account) + "/v1beta/models"
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, url, nil)
	if err != nil {
		return nil, 0, fmt.Errorf("build gemini models request: %w", err)
	}
	req.Header.Set("x-goog-api-key", apiKey)

	resp, err := s.httpUpstream.Do(req, account.GetCredential("proxy_url"), account.ID, account.Concurrency)
	if err != nil {
		return nil, 0, fmt.Errorf("gemini models request failed: %w", err)
	}
	defer func() { _ = resp.Body.Close() }()

	body, err := io.ReadAll(resp.Body)
	if err != nil {
		return nil, resp.StatusCode, fmt.Errorf("read gemini models response: %w", err)
	}
	return body, resp.StatusCode, nil
}

// geminiRequestReasoningEffort 提取最终出站 Gemini 请求的 thinkingLevel（含默认注入值）。
// 递归查 thinkingConfig，与显式校验使用同一套语义；thinkingBudget 映射由 handler 的兼容展示逻辑处理。
func geminiRequestReasoningEffort(body []byte) *string {
	raw := explicitGeminiEffort(body)
	if raw == "" {
		return nil
	}
	return NormalizeClaudeOutputEffort(raw)
}

// truncateGeminiDebugBody 截断调试日志用的请求体/错误体，保证单行可读。
func truncateGeminiDebugBody(body []byte, limit int) string {
	if len(body) <= limit {
		return string(body)
	}
	return string(body[:limit]) + fmt.Sprintf("…(+%d bytes)", len(body)-limit)
}
