package handler

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"strings"

	"github.com/Wei-Shaw/sub2api/internal/pkg/logger"
	middleware2 "github.com/Wei-Shaw/sub2api/internal/server/middleware"
	"github.com/Wei-Shaw/sub2api/internal/service"

	"github.com/gin-gonic/gin"
	"go.uber.org/zap"
)

// TypesafeGatewayHandler 承载 TypeSafe AI 的 Jev System One 协议。
//
// 与 chat/messages/responses 完全不同：请求是 state + 命名 questions，
// 响应是结构化 answers + usage。因此独立成 handler，不接入现有转发管道。
type TypesafeGatewayHandler struct {
	typesafeService *service.TypesafeGatewayService
	gatewayService  *service.GatewayService
	apiKeyService   *service.APIKeyService
	usageWorkerPool *service.UsageRecordWorkerPool
}

// NewTypesafeGatewayHandler 创建 TypeSafe handler。
//
// System One 路径只做一次账号选择、没有重试/换号循环，因此不需要
// max_account_switches；此前多挂的 int 参数是未使用的死字段，还会让 wire 无法
// 构造（没有 provider 能提供裸 int），导致 DI 代码生成失败。
func NewTypesafeGatewayHandler(
	typesafeService *service.TypesafeGatewayService,
	gatewayService *service.GatewayService,
	apiKeyService *service.APIKeyService,
	usageWorkerPool *service.UsageRecordWorkerPool,
) *TypesafeGatewayHandler {
	return &TypesafeGatewayHandler{
		typesafeService: typesafeService,
		gatewayService:  gatewayService,
		apiKeyService:   apiKeyService,
		usageWorkerPool: usageWorkerPool,
	}
}

// SystemOne 处理 POST /v1/systemone。
//
// 网关职责只有四件事：鉴权（上游中间件已完成）、账号选择、请求透传、usage 计费。
// 请求体不做任何改写——state/questions/assets 的结构由客户端与上游约定。
func (h *TypesafeGatewayHandler) SystemOne(c *gin.Context) {
	apiKey, ok := middleware2.GetAPIKeyFromContext(c)
	if !ok || apiKey == nil {
		c.JSON(http.StatusUnauthorized, gin.H{"error": gin.H{
			"type": "authentication_error", "message": "API key required",
		}})
		return
	}

	body, err := io.ReadAll(c.Request.Body)
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": gin.H{
			"type": "invalid_request_error", "message": "failed to read request body",
		}})
		return
	}

	// 最小校验：model 与 questions 必填（其余交给上游 422 判定，保持协议原样）。
	var probe struct {
		Model     string                     `json:"model"`
		Questions map[string]json.RawMessage `json:"questions"`
	}
	if err := json.Unmarshal(body, &probe); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": gin.H{
			"type": "invalid_request_error", "message": "request body must be valid JSON",
		}})
		return
	}
	model := strings.TrimSpace(probe.Model)
	if model == "" {
		c.JSON(http.StatusBadRequest, gin.H{"error": gin.H{
			"type": "invalid_request_error", "message": "model is required",
		}})
		return
	}
	if len(probe.Questions) == 0 {
		c.JSON(http.StatusBadRequest, gin.H{"error": gin.H{
			"type": "invalid_request_error", "message": "questions must contain at least one question",
		}})
		return
	}

	var groupID *int64
	if apiKey.Group != nil {
		groupID = &apiKey.Group.ID
	}

	// 账号选择复用统一调度（平台由分组决定，模型级映射与粘性会话一并生效）。
	account, selErr := h.gatewayService.SelectAccountForModelWithExclusions(
		c.Request.Context(), groupID, "", model, nil,
	)
	if selErr != nil || account == nil {
		service.MarkOpsClientBusinessLimited(c, service.OpsClientBusinessLimitedReasonLocalFeatureGate)
		msg := "no available account for this model"
		if selErr != nil {
			msg = selErr.Error()
		}
		c.JSON(http.StatusServiceUnavailable, gin.H{"error": gin.H{
			"type": "upstream_unavailable", "message": msg,
		}})
		return
	}

	// 账号级模型映射：把客户端 model 改写成上游模型名（与其它平台同一套 mapping 语义）。
	upstreamModel := model
	if mapped, matched := account.ResolveMappedModel(model); matched && mapped != "" {
		upstreamModel = mapped
		if rewritten, rwErr := rewriteTypesafeModel(body, mapped); rwErr == nil {
			body = rewritten
		} else {
			logger.L().Warn("typesafe.model_rewrite_failed",
				zap.Int64("account_id", account.ID),
				zap.String("model", model),
				zap.String("mapped", mapped),
				zap.Error(rwErr),
			)
		}
	}

	result, fwdErr := h.typesafeService.ForwardSystemOne(c.Request.Context(), service.TypesafeForwardInput{
		Account:     account,
		Body:        body,
		LongContext: headerTruthy(c, "TypeSafe-Danger-Zone-Long-Context"),
		Images:      headerTruthy(c, "TypeSafe-Danger-Zone-Images"),
	})
	if fwdErr != nil {
		logger.L().Error("typesafe.systemone_forward_failed",
			zap.Int64("account_id", account.ID),
			zap.String("model", model),
			zap.Error(fwdErr),
		)
		c.JSON(http.StatusBadGateway, gin.H{"error": gin.H{
			"type": "upstream_error", "message": fwdErr.Error(),
		}})
		return
	}

	// 上游错误原样透传（400/422/429 的语义由 TypeSafe 定义，网关不翻译）。
	if result.StatusCode != http.StatusOK {
		if ra := c.Writer.Header().Get("Retry-After"); ra != "" {
			c.Header("Retry-After", ra)
		}
		c.Data(result.StatusCode, "application/json", result.Body)
		return
	}

	// 先回包，再异步计费（与现有网关一致：计费失败不阻断客户端）。
	c.Data(http.StatusOK, "application/json", result.Body)

	if result.InputTokens <= 0 && result.OutputTokens <= 0 {
		return // 无 usage 可计费（上游未返回），不写 0 元账单
	}

	billingModel := upstreamModel
	if result.Model != "" {
		billingModel = result.Model // 上游返回的真实模型优先（别名解析后）
	}
	usageResult := &service.ForwardResult{
		Model: billingModel,
		Usage: service.ClaudeUsage{
			InputTokens:  result.InputTokens,
			OutputTokens: result.OutputTokens,
		},
		ResponseModel: result.Model,
		Duration:      result.Duration,
	}

	h.submitUsage(c, apiKey, account, usageResult, result.UpstreamEndpoint)
}

// Models 处理 GET /v1/models 的 typesafe 分支。
//
// 清单来自上游 /v1/models 的实时同步结果，但**按上游标注过滤**：第三方兼容网关
// （如 api.b.ai）的该端点返回整站目录，只有带
// `supported_endpoint_types:["decisions"]` 的条目才真的能经 System One 调用。
// 原样透传会让接入方拿到一堆调不通的 minimax/kimi 模型。
func (h *TypesafeGatewayHandler) Models(c *gin.Context) {
	apiKey, ok := middleware2.GetAPIKeyFromContext(c)
	if !ok || apiKey == nil {
		c.JSON(http.StatusUnauthorized, gin.H{"error": gin.H{
			"type": "authentication_error", "message": "API key required",
		}})
		return
	}

	var groupID *int64
	if apiKey.Group != nil {
		groupID = &apiKey.Group.ID
	}
	account, err := h.gatewayService.SelectAccountForModelWithExclusions(c.Request.Context(), groupID, "", "", nil)
	if err != nil || account == nil {
		c.JSON(http.StatusServiceUnavailable, gin.H{"error": gin.H{
			"type": "upstream_unavailable", "message": "no available typesafe account",
		}})
		return
	}

	ids, err := h.typesafeService.ListServableModels(c.Request.Context(), account)
	if err != nil {
		c.JSON(http.StatusBadGateway, gin.H{"error": gin.H{
			"type": "upstream_error", "message": err.Error(),
		}})
		return
	}

	data := make([]gin.H, 0, len(ids))
	for _, id := range ids {
		data = append(data, gin.H{
			"id":       id,
			"object":   "model",
			"created":  1704067200,
			"owned_by": "typesafe",
		})
	}
	c.JSON(http.StatusOK, gin.H{"object": "list", "data": data})
}

// submitUsage 异步提交计费（复用现有 worker 池与 RecordUsage 路径）。
func (h *TypesafeGatewayHandler) submitUsage(
	c *gin.Context,
	apiKey *service.APIKey,
	account *service.Account,
	result *service.ForwardResult,
	upstreamEndpoint string,
) {
	if h.usageWorkerPool == nil || h.gatewayService == nil {
		return
	}
	quotaPlatform := service.QuotaPlatform(c.Request.Context(), apiKey)
	userAgent := c.Request.UserAgent()
	clientIP := c.ClientIP()
	user := apiKey.User

	h.usageWorkerPool.Submit(func(ctx context.Context) {
		if err := h.gatewayService.RecordUsage(ctx, &service.RecordUsageInput{
			Result:           result,
			QuotaPlatform:    quotaPlatform,
			APIKey:           apiKey,
			User:             user,
			Account:          account,
			InboundEndpoint:  "/v1/systemone",
			UpstreamEndpoint: upstreamEndpoint,
			UserAgent:        userAgent,
			IPAddress:        clientIP,
			APIKeyService:    h.apiKeyService,
		}); err != nil {
			logger.L().Error("typesafe.record_usage_failed",
				zap.Int64("api_key_id", apiKey.ID),
				zap.String("model", result.Model),
				zap.Error(err),
			)
		}
	})
}

// headerTruthy 判断「危险区」开关头是否显式开启。
func headerTruthy(c *gin.Context, name string) bool {
	return strings.EqualFold(strings.TrimSpace(c.GetHeader(name)), "true")
}

// rewriteTypesafeModel 把请求体里的 model 字段替换为映射后的上游模型名。
// 只改 model 一个字段，其余结构（state/questions/assets）保持原样。
func rewriteTypesafeModel(body []byte, model string) ([]byte, error) {
	var payload map[string]json.RawMessage
	if err := json.Unmarshal(body, &payload); err != nil {
		return nil, err
	}
	encoded, err := json.Marshal(model)
	if err != nil {
		return nil, err
	}
	payload["model"] = encoded
	return json.Marshal(payload)
}
