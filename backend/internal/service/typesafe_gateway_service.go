package service

import (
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

	"go.uber.org/zap"
)

// TypeSafe AI 的 Jev 是 System One 模型：协议为 POST /v1/systemone，
// 请求 = state + 命名 questions，响应 = 结构化 answers + usage。
// 与 chat/messages/responses 语义完全不同，因此走独立的服务与 handler，
// 不接入现有转发管道（openspec: add-typesafe-jev-platform）。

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
	Account  *Account
	Body     []byte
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
