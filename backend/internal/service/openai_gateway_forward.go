package service

import (
	"bytes"
	"context"
	"fmt"
	"net/http"
	"strings"
	"time"

	"github.com/Wei-Shaw/sub2api/internal/app/gateway/pipeline"
	"github.com/Wei-Shaw/sub2api/internal/domain"
	"github.com/Wei-Shaw/sub2api/internal/pkg/logger"
	"github.com/Wei-Shaw/sub2api/internal/pkg/openai"
	"github.com/Wei-Shaw/sub2api/internal/pkg/openai_compat"
	"github.com/Wei-Shaw/sub2api/internal/pkg/requesttiming"
	"github.com/gin-gonic/gin"
	"github.com/tidwall/sjson"
)

// Forward forwards request to OpenAI API.
// Grok/Kimi and the main OpenAI/Codex HTTP path run dedicated pipelines.
// Passthrough is handled before the standard HTTP pipeline.
func (s *OpenAIGatewayService) Forward(ctx context.Context, c *gin.Context, account *Account, body []byte) (*OpenAIForwardResult, error) {
	startTime := time.Now()

	if shouldFlattenOpenAIResponsesNamespaces(account) {
		flattened, err := flattenOpenAIResponsesNamespaces(c, body)
		if err == nil {
			body = flattened
		}
		if err != nil {
			setOpsUpstreamError(c, http.StatusBadRequest, err.Error(), "")
			c.JSON(http.StatusBadRequest, gin.H{"error": gin.H{
				"type": "invalid_request_error", "message": err.Error(), "param": "tools",
			}})
			return nil, err
		}
	}

	originalBody := body
	requestView := newOpenAIRequestView(body)
	reqModel, reqStream, promptCacheKey := requestView.Model, requestView.Stream, requestView.PromptCacheKey
	originalModel := reqModel

	if account.Platform == PlatformGrok {
		return s.forwardGrokResponses(ctx, c, account, body, originalModel, reqStream, startTime)
	}
	if account.Platform == PlatformKimi {
		return s.forwardResponsesViaRawChatCompletions(ctx, c, account, body)
	}
	// OpenCode Go 的 DeepSeek 等默认模型是原生 Chat Completions；
	// 不能把 Responses 体直接打到 /responses，否则可能返回空响应或协议错误。
	if IsOpenCodeGoAccount(account) && openCodeGoUsesChatCompletions(reqModel) {
		return s.forwardResponsesViaRawChatCompletions(ctx, c, account, body)
	}
	// External bridge：仅在 extra 明确 force_responses / 探测支持=true 时走原生 Responses。
	// Unknown 不能默认透传：Cursor 等 sidecar 往往只有 /v1/chat/completions，
	// 误走 /v1/responses 会 404；Devin 需显式 force_responses。
	externalBridgeResponses := account.IsExternalBridge() &&
		openai_compat.ResolveResponsesSupport(account.Extra) == openai_compat.ResponsesSupportYes
	if account.IsExternalBridge() && !externalBridgeResponses {
		return s.forwardResponsesViaRawChatCompletions(ctx, c, account, body)
	}
	if account.Type == AccountTypeAPIKey && !account.IsExternalBridge() && !openai_compat.ShouldUseResponsesAPI(account.Extra) {
		return s.forwardResponsesViaRawChatCompletions(ctx, c, account, body)
	}
	if account.Platform == PlatformOpenAI && account.Type == AccountTypeAPIKey {
		sanitizedBody, changed, sanitizeErr := sanitizeOpenAIResponsesInputItemIDs(body)
		if sanitizeErr != nil {
			return nil, fmt.Errorf("sanitize OpenAI Responses input item IDs: %w", sanitizeErr)
		}
		// 仅为原生 Responses 补齐显式会话，避免覆盖客户端缓存键或污染 compact 请求。
		if promptCacheKey == "" && !isOpenAICompactUpstreamRequest(c) && c != nil && c.Request != nil && c.Request.URL != nil && strings.HasSuffix(strings.TrimRight(c.Request.URL.Path, "/"), "/responses") {
			session := firstNonEmptyHeader(c.Request.Header, "session-id", "session_id", "conversation-id", "conversation_id")
			if keyID := getAPIKeyIDFromContext(c); keyID > 0 && session != "" {
				key := isolateOpenAISessionID(keyID, session)
				updated, err := sjson.SetBytes(sanitizedBody, "prompt_cache_key", key)
				if err != nil {
					return nil, fmt.Errorf("set Responses prompt cache key: %w", err)
				}
				sanitizedBody, changed = updated, true
			}
		}
		if changed {
			body = sanitizedBody
			originalBody = sanitizedBody
			requestView = newOpenAIRequestView(sanitizedBody)
			reqModel, reqStream, promptCacheKey = requestView.Model, requestView.Stream, requestView.PromptCacheKey
			originalModel = reqModel
		}
	}

	compatMessagesBridge := isOpenAICompatMessagesBridgeBody(body)
	setOpenAICompatMessagesBridgeContext(c, compatMessagesBridge)

	isCodexCLI := openai.IsCodexOfficialClientByHeaders(c.GetHeader("User-Agent"), c.GetHeader("originator"))
	codexImageGenerationExplicitToolPolicy := codexImageGenerationExplicitToolPolicyAllow
	if isCodexCLI {
		codexImageGenerationExplicitToolPolicy = account.CodexImageGenerationExplicitToolPolicy()
	}
	bodySignalCompactV2 := IsOpenAIBodySignalCompactV2(c)
	// External bridge 仅在明确支持 Responses 时强制透传：bridge 本身就是 OpenAI 兼容上游，
	// 再走 普通 pipeline 既无收益，也会因 private host / 协议改写丢掉 usage。
	passthroughEnabled := account.IsOpenAIPassthroughEnabled() || externalBridgeResponses
	// Body-signal v2 needs the compact SSE bridge; skip generic passthrough.
	if passthroughEnabled && !bodySignalCompactV2 {
		if isCodexCLI && codexImageGenerationExplicitToolPolicy == codexImageGenerationExplicitToolPolicyStrip {
			strippedBody, changed, stripErr := stripOpenAIImageGenerationToolsFromRawPayload(body)
			if stripErr != nil {
				return nil, stripErr
			}
			if changed {
				body = strippedBody
				originalBody = strippedBody
				logger.LegacyPrintf("service.openai_gateway", "[OpenAI] Stripped /responses image_generation tool for Codex client by account policy")
			}
		}
		// 透传分支只需要轻量提取字段，避免热路径全量 Unmarshal。
		mappedModel := account.GetMappedModel(reqModel)
		// 客户端显式传了推理强度时校验是否属于模型支持的档位；不支持则本地报错并列出正确档位。
		if s.channelService != nil {
			if rawEffort := explicitOpenAIResponsesEffort(body); rawEffort != "" {
				if err := s.channelService.validateExplicitReasoningEffort(ctx, mappedModel, rawEffort); err != nil {
					return nil, err
				}
			}
		}
		// 客户端未指定推理强度时，按模型注册表注入默认档（显式传值不动）。
		if s.channelService != nil {
			if injected := s.channelService.applyDefaultReasoningEffortToOpenAIResponsesBody(ctx, body, mappedModel); len(injected) > 0 {
				body = injected
				originalBody = injected
			}
		}
		reasoningEffort := extractOpenAIReasoningEffortFromBody(body, mappedModel)
		// 国产模型默认 effort 补充：也要用 mappedModel 判定是否是 passback-required 上游。
		reasoningEffort = ApplyThinkingEnabledFallback(reasoningEffort, body, mappedModel)
		return s.forwardOpenAIPassthrough(ctx, c, account, originalBody, reqModel, reasoningEffort, reqStream, startTime)
	}

	st := &openaiForwardState{
		c:                                      c,
		startTime:                              startTime,
		body:                                   body,
		originalBody:                           originalBody,
		requestView:                            requestView,
		reqModel:                               reqModel,
		reqStream:                              reqStream,
		promptCacheKey:                         promptCacheKey,
		originalModel:                          originalModel,
		isCodexCLI:                             isCodexCLI,
		codexImageGenerationExplicitToolPolicy: codexImageGenerationExplicitToolPolicy,

		bodySignalCompactV2:  bodySignalCompactV2,
		compatMessagesBridge: compatMessagesBridge,
	}
	ex := &pipeline.Exchange{
		Ctx:            ctx,
		Platform:       account.Platform,
		RequestedModel: originalModel,
		Inbound:        body,
		Account:        account,
	}
	ex.Set(openaiForwardStateKey, st)
	return s.finishOpenAIForward(st, s.openaiForwardPipeline().Run(ex))
}

func (s *OpenAIGatewayService) buildUpstreamRequest(ctx context.Context, c *gin.Context, account *Account, body []byte, token string, isStream bool, promptCacheKey string, isCodexCLI bool) (*http.Request, error) {
	// 请求耗时详情：构造上游请求耗时（含请求体改写与压缩）。
	buildStarted := time.Now()
	defer func() {
		if collector := requesttiming.FromContext(ctx); collector != nil {
			collector.ObserveUpstreamBuild(time.Since(buildStarted))
		}
	}()
	// 上游严格 schema 编译器不接受工具参数中的 uniqueItems；Responses 主链路
	// 所有出站请求在这里统一清洗一次。
	if sanitizedBody, changed, err := sanitizeOpenAIResponsesToolSchemas(body); err != nil {
		return nil, fmt.Errorf("sanitize tool schemas: %w", err)
	} else if changed {
		body = sanitizedBody
	}
	// Determine target URL based on account type
	var targetURL string
	if account.Type == AccountTypeAPIKey {
		// API Key accounts use Platform API or custom base URL
		baseURL := account.GetOpenAIBaseURL()
		if baseURL == "" {
			targetURL = openaiPlatformAPIURL
		} else {
			var validatedURL string
			var err error
			if account.IsExternalBridge() {
				validatedURL, err = validateExternalBridgeBaseURL(baseURL)
			} else {
				validatedURL, err = s.validateUpstreamBaseURL(baseURL)
			}
			if err != nil {
				return nil, err
			}
			targetURL = buildOpenAIResponsesURL(validatedURL)
		}
	}
	suffix, suffixErr := openAIResponsesRequestPathSuffix(c)
	if suffixErr != nil {
		return nil, fmt.Errorf("invalid responses path: %w", suffixErr)
	}
	targetURL, suffixErr = appendOpenAIResponsesRequestPathSuffix(targetURL, suffix)
	if suffixErr != nil {
		return nil, fmt.Errorf("invalid responses path: %w", suffixErr)
	}

	req, err := http.NewRequestWithContext(ctx, "POST", targetURL, bytes.NewReader(body))
	if err != nil {
		return nil, err
	}
	req = req.WithContext(WithHTTPUpstreamProfile(req.Context(), HTTPUpstreamProfileOpenAI))
	if account.IsExternalBridge() {
		req = req.WithContext(domain.WithHTTPUpstreamPrivateHostsAllowed(req.Context()))
	}

	req.Header.Set("Authorization", "Bearer "+token)

	// Whitelist passthrough headers
	for key, values := range c.Request.Header {
		lowerKey := strings.ToLower(key)
		if openaiAllowedHeaders[lowerKey] {
			for _, v := range values {
				req.Header.Add(key, v)
			}
		}
	}
	// 账号走标准 API Key 上游，不透传客户端设备证明头。
	req.Header.Del(openaiAttestationHeader)
	// Lite demotion rewrites body shape for non-lite upstream models; the matching
	// internal header must not ride along or ChatGPT rejects the model.
	if isOpenAIResponsesLiteDemoted(c) {
		stripOpenAIResponsesLiteHeader(req.Header)
	}
	if isOpenAIResponsesCompactPath(c) {
		// compact 上游是 unary JSON 协议：API-key 账号也显式声明 Accept，
		// 避免 OpenAI 兼容网关按 SSE 返回（#3777 期望行为 4）。
		req.Header.Set("accept", "application/json")
	}

	// Apply custom User-Agent if configured
	customUA := account.GetOpenAIUserAgent()
	if customUA != "" {
		req.Header.Set("user-agent", customUA)
	}

	// APIKey 账号（第三方 OpenAI 兼容中转）大请求体走 gzip：白名单 + 阈值见
	// maybeGzipOpenAIUpstreamBody。
	maybeCompressOpenAIUpstreamBody(req, body, account, s.cfg)

	// OpenCode 官方主机：UA 强制收敛为 opencode 客户端形态（CF 按 UA 拦，
	// 403 会被计成凭据类故障），并带上官方要求的会话头。seed 取客户端会话标识，
	// 保证同一会话每轮同值（否则上游 prompt cache 持续 miss）。
	//
	// opencode.ai 由 api-key 账号承载（base_url=https://opencode.ai/inference/go）。
	// 是否真的写头由 openCodeRequiresSessionHeader 按「账号是 OpenCode Go 或
	// 目标主机是官方 opencode.ai」判定，其它主机是 no-op。
	applyOpenCodeUpstreamHeaders(req.Header, account, targetURL, openCodeSessionSeedForClientRequest(c, body))

	// Ensure required headers exist
	if req.Header.Get("content-type") == "" {
		req.Header.Set("content-type", "application/json")
	}

	return req, nil
}
