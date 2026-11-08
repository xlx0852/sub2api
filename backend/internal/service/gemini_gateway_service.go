package service

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"strings"
	"time"

	"github.com/Wei-Shaw/sub2api/internal/pkg/logger"
	"github.com/Wei-Shaw/sub2api/internal/ports"

	"github.com/gin-gonic/gin"
	"go.uber.org/zap"
)

// GeminiGatewayService 承载标准 Gemini 原生协议（/v1beta/models/{model}:{action}）。
//
// 与 AntigravityGatewayService.ForwardGemini 的区别：这里不做任何请求改写
// （antigravity 需要转换成它自己的格式），只做鉴权替换、透传与 usage 提取，
// 因此可以对接任意标准 Gemini 兼容上游（官方、第三方中转）。
// openspec: restore-gemini-native-supply。
type GeminiGatewayService struct {
	httpUpstream ports.HTTPUpstream
}

// NewGeminiGatewayService 创建标准 Gemini 上游服务。
func NewGeminiGatewayService(httpUpstream ports.HTTPUpstream) *GeminiGatewayService {
	return &GeminiGatewayService{httpUpstream: httpUpstream}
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
	InputTokens  int
	OutputTokens int
	CacheRead    int
	Model        string
	StatusCode   int
	Duration     time.Duration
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
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, url, bytes.NewReader(input.Body))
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

	result := &GeminiForwardResult{StatusCode: resp.StatusCode, Duration: time.Since(started)}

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
