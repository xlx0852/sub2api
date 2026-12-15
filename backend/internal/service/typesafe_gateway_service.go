package service

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"sort"
	"strings"
	"sync"
	"time"

	"github.com/Wei-Shaw/sub2api/internal/pkg/logger"
	"github.com/Wei-Shaw/sub2api/internal/ports"

	"go.uber.org/zap"
)

// TypeSafe AI 的 Jev 是 System One 模型：协议为 POST /v1/systemone，
// 请求 = state + 命名 questions，响应 = 结构化 answers + usage。
// 与 chat/messages/responses 语义完全不同，因此走独立的服务与 handler，
// 不接入现有转发管道。

const (
	// DefaultTypesafeBaseURL 是 TypeSafe 官方 API 根地址。
	DefaultTypesafeBaseURL = "https://api.typesafe.ai"

	// TypeSafe 的默认 System One 端点。第三方兼容网关常换路径
	// （例如 api.b.ai 用 /v1/decisions），因此两者都可由账号 credentials 覆盖：
	//   systemone_path / models_path
	typesafeSystemOnePath = "/v1/systemone"
	typesafeModelsPath    = "/v1/models"

	// 两个「危险区」开关头：长上下文与图片/Box 均为预览能力，需显式开启。
	typesafeHeaderLongContext = "TypeSafe-Danger-Zone-Long-Context"
	typesafeHeaderImages      = "TypeSafe-Danger-Zone-Images"
)

// TypesafeGatewayService 承载 Jev System One 请求的上游转发。
type TypesafeGatewayService struct {
	httpUpstream ports.HTTPUpstream

	// 上游模型清单缓存（按账号 ID）。/v1/models 是发现接口，允许短暂陈旧；
	// 缓存避免每个客户端请求都打一次上游。
	modelsMu    sync.Mutex
	modelsCache map[int64]typesafeModelsCacheEntry
}

// NewTypesafeGatewayService 创建 TypeSafe 上游服务。
func NewTypesafeGatewayService(httpUpstream ports.HTTPUpstream) *TypesafeGatewayService {
	return &TypesafeGatewayService{httpUpstream: httpUpstream}
}

// TypesafeForwardResult 是一次 System One 转发的原始结果。
type TypesafeForwardResult struct {
	// Body 是上游响应体原文（成功时原样返回给客户端）。
	Body []byte
	// StatusCode 是上游 HTTP 状态码。
	StatusCode int
	// InputTokens / OutputTokens 取自响应体 usage；解析失败时为 0。
	InputTokens  int
	OutputTokens int
	// Model 是上游实际使用的模型名（可能由别名解析而来）。
	Model string
	// UpstreamEndpoint 用于 usage 日志。
	UpstreamEndpoint string
	// Duration 是上游往返耗时。
	Duration time.Duration
}

// TypesafeForwardInput 是一次 System One 转发的输入。
type TypesafeForwardInput struct {
	Account *Account
	Body    []byte
	// LongContext / Images 来自客户端请求头，原样透传给上游。
	LongContext bool
	Images      bool
}

// TypesafeSystemOnePath 返回账号配置的 System One 路径。
// 第三方兼容网关可能用不同路径（如 /v1/decisions），默认走官方 /v1/systemone。
func TypesafeSystemOnePath(account *Account) string {
	return typesafePath(account, "systemone_path", typesafeSystemOnePath)
}

// TypesafeModelsPath 返回账号配置的模型清单路径。
func TypesafeModelsPath(account *Account) string {
	return typesafePath(account, "models_path", typesafeModelsPath)
}

// typesafePath 读取账号 credentials 里覆盖的路径，保证以 / 开头。
func typesafePath(account *Account, credentialKey, fallback string) string {
	if account != nil {
		if p := strings.TrimSpace(account.GetCredential(credentialKey)); p != "" {
			if !strings.HasPrefix(p, "/") {
				p = "/" + p
			}
			return p
		}
	}
	return fallback
}

// TypesafeBaseURL 返回账号配置的 TypeSafe 根地址（默认官方地址）。
func TypesafeBaseURL(account *Account) string {
	if account != nil {
		if base := strings.TrimSpace(account.GetCredential("base_url")); base != "" {
			return strings.TrimRight(base, "/")
		}
	}
	return DefaultTypesafeBaseURL
}

// ForwardSystemOne 把 System One 请求透传到上游并解析 usage。
//
// 不做任何请求体改写：Jev 的 state/questions/assets 结构由客户端与上游约定，
// 网关只负责鉴权替换、header 透传与计费所需的 usage 提取。
func (s *TypesafeGatewayService) ForwardSystemOne(ctx context.Context, input TypesafeForwardInput) (*TypesafeForwardResult, error) {
	if s == nil || s.httpUpstream == nil {
		return nil, fmt.Errorf("typesafe gateway service unavailable")
	}
	if input.Account == nil {
		return nil, fmt.Errorf("typesafe account is required")
	}

	apiKey := strings.TrimSpace(input.Account.GetCredential("api_key"))
	if apiKey == "" {
		return nil, fmt.Errorf("typesafe account %d has no api_key credential", input.Account.ID)
	}

	systemOnePath := TypesafeSystemOnePath(input.Account)
	url := TypesafeBaseURL(input.Account) + systemOnePath
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, url, bytes.NewReader(input.Body))
	if err != nil {
		return nil, fmt.Errorf("build typesafe request: %w", err)
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Authorization", "Bearer "+apiKey)
	if input.LongContext {
		req.Header.Set(typesafeHeaderLongContext, "true")
	}
	if input.Images {
		req.Header.Set(typesafeHeaderImages, "true")
	}

	started := time.Now()
	resp, err := s.httpUpstream.Do(req, input.Account.GetCredential("proxy_url"), input.Account.ID, input.Account.Concurrency)
	if err != nil {
		return nil, fmt.Errorf("typesafe upstream request failed: %w", err)
	}
	defer func() { _ = resp.Body.Close() }()

	body, readErr := io.ReadAll(resp.Body)
	result := &TypesafeForwardResult{
		Body:             body,
		StatusCode:       resp.StatusCode,
		UpstreamEndpoint: systemOnePath,
		Duration:         time.Since(started),
	}
	if readErr != nil {
		return result, fmt.Errorf("read typesafe response: %w", readErr)
	}

	// usage 只在成功响应里存在；解析失败不阻断转发（客户端仍应拿到原文）。
	if resp.StatusCode == http.StatusOK {
		var parsed struct {
			Model string `json:"model"`
			Usage struct {
				InputTokens  int `json:"input_tokens"`
				OutputTokens int `json:"output_tokens"`
			} `json:"usage"`
		}
		if err := json.Unmarshal(body, &parsed); err == nil {
			result.Model = parsed.Model
			result.InputTokens = parsed.Usage.InputTokens
			result.OutputTokens = parsed.Usage.OutputTokens
		} else {
			logger.L().Warn("typesafe.usage_parse_failed",
				zap.Int64("account_id", input.Account.ID),
				zap.Error(err),
			)
		}
	}
	return result, nil
}

// ListModels 透传 GET /v1/models（用于客户端发现可用模型与别名）。
func (s *TypesafeGatewayService) ListModels(ctx context.Context, account *Account) ([]byte, int, error) {
	if s == nil || s.httpUpstream == nil {
		return nil, 0, fmt.Errorf("typesafe gateway service unavailable")
	}
	if account == nil {
		return nil, 0, fmt.Errorf("typesafe account is required")
	}
	apiKey := strings.TrimSpace(account.GetCredential("api_key"))
	if apiKey == "" {
		return nil, 0, fmt.Errorf("typesafe account %d has no api_key credential", account.ID)
	}

	url := TypesafeBaseURL(account) + TypesafeModelsPath(account)
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, url, nil)
	if err != nil {
		return nil, 0, fmt.Errorf("build typesafe models request: %w", err)
	}
	req.Header.Set("Authorization", "Bearer "+apiKey)

	resp, err := s.httpUpstream.Do(req, account.GetCredential("proxy_url"), account.ID, account.Concurrency)
	if err != nil {
		return nil, 0, fmt.Errorf("typesafe models request failed: %w", err)
	}
	defer func() { _ = resp.Body.Close() }()

	body, err := io.ReadAll(resp.Body)
	if err != nil {
		return nil, resp.StatusCode, fmt.Errorf("read typesafe models response: %w", err)
	}
	return body, resp.StatusCode, nil
}

// typesafeDecisionsEndpointType 是上游 /v1/models 里标记"可走 System One /
// decisions 协议"的 endpoint 类型。
//
// 第三方兼容网关（如 api.b.ai）的 /v1/models 返回的是**整站**目录：实测 69 个
// 模型里 67 个是 openai/anthropic/openai-response 通道，只有 jev 条目带
// `"supported_endpoint_types":["decisions"]`；把非 jev 模型打到 decisions 端点会
// 直接 400「model has no TypeSafe decisions channel」。因此同步时必须按这个标注
// 过滤，而不是原样透传整站目录。
const typesafeDecisionsEndpointType = "decisions"

// typesafeModelsCacheTTL 是上游模型清单的缓存时长。
//
// 该清单只在客户端发现模型与后台"同步上游模型"时用到，5 分钟足够新鲜，
// 又能避免每个 /v1/models 请求都打一次上游。
const typesafeModelsCacheTTL = 5 * time.Minute

type typesafeModelsCacheEntry struct {
	modelIDs  []string
	expiresAt time.Time
}

// ListServableModels 返回上游真实声明可走 decisions 协议的模型清单（已同步上游）。
//
// 与 ListModels 的区别：ListModels 原样返回上游响应体，适合透传；本方法解析并按
// supported_endpoint_types 过滤，只留下能经 System One 调用、且我们配了定价行的
// 那部分，供 GET /v1/models 与后台同步使用。
func (s *TypesafeGatewayService) ListServableModels(ctx context.Context, account *Account) ([]string, error) {
	cacheKey, cached, ok := s.servableModelsCacheLookup(account)
	if ok {
		return cached, nil
	}
	return s.fetchServableModels(ctx, account, cacheKey)
}

// ListServableModelsForceRefresh 跳过缓存直读上游，并把结果写回缓存。
//
// 后台「同步上游模型」是显式动作：上游刚变更模型时，命中 5 分钟缓存会让按钮返回旧
// 清单。与 mirasim 同步的 force=true 语义保持一致。
func (s *TypesafeGatewayService) ListServableModelsForceRefresh(ctx context.Context, account *Account) ([]string, error) {
	cacheKey, _, _ := s.servableModelsCacheLookup(account)
	return s.fetchServableModels(ctx, account, cacheKey)
}

// servableModelsCacheLookup 校验前置条件并尝试命中缓存。
// 第三个返回值为 true 表示缓存命中，调用方应直接返回 cached。
func (s *TypesafeGatewayService) servableModelsCacheLookup(account *Account) (int64, []string, bool) {
	if s == nil || s.httpUpstream == nil {
		return 0, nil, false
	}
	if account == nil {
		return 0, nil, false
	}
	cacheKey := account.ID
	if ids, ok := s.getCachedModels(cacheKey); ok {
		return cacheKey, ids, true
	}
	return cacheKey, nil, false
}

// fetchServableModels 真正打一次上游并刷新缓存。
func (s *TypesafeGatewayService) fetchServableModels(ctx context.Context, account *Account, cacheKey int64) ([]string, error) {
	if s == nil || s.httpUpstream == nil {
		return nil, fmt.Errorf("typesafe gateway service unavailable")
	}
	if account == nil {
		return nil, fmt.Errorf("typesafe account is required")
	}

	body, status, err := s.ListModels(ctx, account)
	if err != nil {
		return nil, err
	}
	if status < http.StatusOK || status >= http.StatusMultipleChoices {
		return nil, fmt.Errorf("upstream model list returned HTTP %d", status)
	}

	ids, err := extractTypesafeServableModelIDs(body)
	if err != nil {
		return nil, err
	}
	s.setCachedModels(cacheKey, ids)
	return ids, nil
}

// InvalidateModelsCache 清空模型清单缓存（账号凭据/上游变更后调用）。
func (s *TypesafeGatewayService) InvalidateModelsCache() {
	if s == nil {
		return
	}
	s.modelsMu.Lock()
	s.modelsCache = nil
	s.modelsMu.Unlock()
}

func (s *TypesafeGatewayService) getCachedModels(key int64) ([]string, bool) {
	s.modelsMu.Lock()
	defer s.modelsMu.Unlock()
	if s.modelsCache == nil {
		return nil, false
	}
	entry, ok := s.modelsCache[key]
	if !ok || time.Now().After(entry.expiresAt) {
		return nil, false
	}
	return append([]string(nil), entry.modelIDs...), true
}

func (s *TypesafeGatewayService) setCachedModels(key int64, ids []string) {
	s.modelsMu.Lock()
	defer s.modelsMu.Unlock()
	if s.modelsCache == nil {
		s.modelsCache = make(map[int64]typesafeModelsCacheEntry)
	}
	s.modelsCache[key] = typesafeModelsCacheEntry{
		modelIDs:  append([]string(nil), ids...),
		expiresAt: time.Now().Add(typesafeModelsCacheTTL),
	}
}

// extractTypesafeServableModelIDs 解析上游 /v1/models 并按 endorsed endpoint 过滤。
//
// 上游可能不发布 supported_endpoint_types（官方 API 的形态未验证到该字段）：
// 一旦整份响应都没有任何条目带标注，就视为"无法区分"并保留全部——宁可多列，
// 也不要因为上游没标注而返回空清单让客户端以为无模型可用。
func extractTypesafeServableModelIDs(body []byte) ([]string, error) {
	var response struct {
		Data []struct {
			ID                    string   `json:"id"`
			Name                  string   `json:"name"`
			SupportedEndpointType []string `json:"supported_endpoint_types"`
		} `json:"data"`
	}
	if err := json.Unmarshal(body, &response); err != nil {
		return nil, fmt.Errorf("parse typesafe model list: %w", err)
	}
	if len(response.Data) == 0 {
		return nil, fmt.Errorf("upstream returned no models")
	}

	annotated := false
	for _, entry := range response.Data {
		if len(entry.SupportedEndpointType) > 0 {
			annotated = true
			break
		}
	}

	seen := make(map[string]struct{}, len(response.Data))
	ids := make([]string, 0, len(response.Data))
	for _, entry := range response.Data {
		id := strings.TrimSpace(entry.ID)
		if id == "" {
			id = strings.TrimSpace(entry.Name)
		}
		if id == "" {
			continue
		}
		if annotated && !containsString(entry.SupportedEndpointType, typesafeDecisionsEndpointType) {
			continue
		}
		if _, exists := seen[id]; exists {
			continue
		}
		seen[id] = struct{}{}
		ids = append(ids, id)
	}
	sort.Strings(ids)
	return ids, nil
}

func containsString(values []string, target string) bool {
	for _, value := range values {
		if strings.EqualFold(strings.TrimSpace(value), target) {
			return true
		}
	}
	return false
}
