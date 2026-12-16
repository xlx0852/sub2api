package service

// 本文件承载 /v1/responses 直通（passthrough）转发路径及其流式/非流式
// 响应处理和错误处理。

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/http/httptrace"
	"sort"
	"strings"
	"time"

	"github.com/Wei-Shaw/sub2api/internal/domain"
	"github.com/Wei-Shaw/sub2api/internal/pkg/logger"
	"github.com/Wei-Shaw/sub2api/internal/util/responseheaders"
	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
	"github.com/tidwall/gjson"
	"github.com/tidwall/sjson"
	"go.uber.org/zap"
)

func (s *OpenAIGatewayService) forwardOpenAIPassthrough(
	ctx context.Context,
	c *gin.Context,
	account *Account,
	body []byte,
	reqModel string,
	reasoningEffort *string,
	reqStream bool,
	startTime time.Time,
) (*OpenAIForwardResult, error) {
	originalReqModel := strings.TrimSpace(reqModel)
	upstreamPassthroughModel := ""
	billingModel := originalReqModel

	// Account-level model mapping (same contract as the rewrite pipeline).
	if account != nil {
		mappedModel := strings.TrimSpace(account.GetMappedModel(originalReqModel))
		if mappedModel == "" {
			mappedModel = originalReqModel
		}
		billingModel = mappedModel
		upstreamModel := normalizeOpenAIModelForUpstream(account, mappedModel)
		if upstreamModel != "" && upstreamModel != originalReqModel {
			nextBody, setErr := sjson.SetBytes(body, "model", upstreamModel)
			if setErr != nil {
				return nil, fmt.Errorf("set passthrough mapped model: %w", setErr)
			}
			body = nextBody
			upstreamPassthroughModel = upstreamModel
			logger.LegacyPrintf("service.openai_gateway", "[OpenAI] Passthrough model mapping applied: %s -> %s (account: %s)", originalReqModel, upstreamModel, account.Name)
		}
	}

	if isOpenAIResponsesCompactPath(c) {
		compactBase := upstreamPassthroughModel
		if compactBase == "" {
			compactBase = billingModel
		}
		if compactBase == "" {
			compactBase = originalReqModel
		}
		compactMappedModel := resolveOpenAICompactForwardModel(account, compactBase)
		if compactMappedModel != "" && compactMappedModel != compactBase {
			nextBody, setErr := sjson.SetBytes(body, "model", compactMappedModel)
			if setErr != nil {
				return nil, fmt.Errorf("set compact passthrough model: %w", setErr)
			}
			body = nextBody
			upstreamPassthroughModel = compactMappedModel
		}
	}

	liteUpstreamModel := upstreamPassthroughModel
	if liteUpstreamModel == "" {
		liteUpstreamModel = strings.TrimSpace(gjson.GetBytes(body, "model").String())
	}
	if liteUpstreamModel == "" {
		liteUpstreamModel = billingModel
	}
	forceStandardLite := account != nil && account.IsExternalBridge()
	if demotedBody, demoted, demoteErr := applyOpenAIResponsesLiteForUpstream(c, body, liteUpstreamModel, forceStandardLite); demoteErr != nil {
		return nil, fmt.Errorf("demote passthrough responses lite body: %w", demoteErr)
	} else if demoted {
		body = demotedBody
		if forceStandardLite {
			logger.LegacyPrintf("service.openai_gateway", "[OpenAI] Passthrough force-demoted Responses-Lite for external bridge model=%s (account: %s)", liteUpstreamModel, account.Name)
		} else {
			logger.LegacyPrintf("service.openai_gateway", "[OpenAI] Passthrough demoted Responses-Lite request for non-lite upstream model=%s (account: %s)", liteUpstreamModel, account.Name)
		}
	}

	if isGLMOrDeepSeekV4Model(liteUpstreamModel) {
		for _, path := range []string{"reasoning.effort", "reasoning_effort"} {
			raw := strings.TrimSpace(gjson.GetBytes(body, path).String())
			mapped := GLMDeepSeekV4ReasoningEffort(raw, liteUpstreamModel)
			if mapped == "" {
				continue
			}
			nextBody, setErr := sjson.SetBytes(body, path, mapped)
			if setErr != nil {
				return nil, fmt.Errorf("normalize passthrough reasoning effort: %w", setErr)
			}
			body = nextBody
			logger.LegacyPrintf("service.openai_gateway", "[OpenAI] Passthrough normalized %s: %s -> %s for upstream model=%s (account: %s)", path, raw, mapped, liteUpstreamModel, account.Name)
		}
	}

	if account != nil && account.IsExternalBridge() {
		downgradedBody, downgradeErr := downgradeExternalBridgeResponsesTools(c, body, account.ExternalBridgeKind() == "devin")
		if downgradeErr != nil {
			return nil, fmt.Errorf("downgrade external bridge responses tools: %w", downgradeErr)
		}
		body = downgradedBody
	}

	if account != nil && account.Type == AccountTypeOAuth {
		if rejectReason := detectOpenAIPassthroughInstructionsRejectReason(reqModel, body); rejectReason != "" {
			rejectMsg := "OpenAI codex passthrough requires a non-empty instructions field"
			MarkOpsClientBusinessLimited(c, OpsClientBusinessLimitedReasonLocalPolicyDenied)
			logOpenAIPassthroughInstructionsRejected(ctx, c, account, reqModel, rejectReason, body)
			c.JSON(http.StatusForbidden, gin.H{
				"error": gin.H{
					"type":    "forbidden_error",
					"message": rejectMsg,
				},
			})
			return nil, fmt.Errorf("openai passthrough rejected before upstream: %s", rejectReason)
		}

		normalizedBody, normalized, err := normalizeOpenAIPassthroughOAuthBody(body, isOpenAIResponsesCompactPath(c))
		if err != nil {
			return nil, err
		}
		if normalized {
			body = normalizedBody
		}
		reqStream = gjson.GetBytes(body, "stream").Bool()
	}

	sanitizedBody, sanitized, err := sanitizeEmptyBase64InputImagesInOpenAIBody(body)
	if err != nil {
		return nil, err
	}
	if sanitized {
		body = sanitizedBody
	}

	// Apply OpenAI fast policy to the passthrough body (filter/block by service_tier).
	// 统一使用 upstream 视角的 model：透传路径下 body 已经过 compact 映射 +
	// OAuth normalize，body 中的 model 字段即上游真正会看到的 slug。
	// 这样可以与 chat-completions / messages / native /responses 入口的
	// upstreamModel 保持一致，避免 whitelist 命中差异。当 body 中没有
	// model 字段时退回 reqModel。
	policyModel := strings.TrimSpace(gjson.GetBytes(body, "model").String())
	if policyModel == "" {
		policyModel = reqModel
	}
	updatedBody, policyErr := s.applyOpenAIFastPolicyToBody(ctx, account, policyModel, body, forceOpenAIFastFromContext(c))
	if policyErr != nil {
		var blocked *OpenAIFastBlockedError
		if errors.As(policyErr, &blocked) {
			writeOpenAIFastPolicyBlockedResponse(c, blocked)
		}
		return nil, policyErr
	}
	body = updatedBody

	apiKey := getAPIKeyFromContext(c)
	if IsImageGenerationIntent(openAIResponsesEndpoint, reqModel, body) && !GroupAllowsImageGeneration(apiKeyGroup(apiKey)) {
		MarkOpsClientBusinessLimited(c, OpsClientBusinessLimitedReasonLocalFeatureGate)
		c.JSON(http.StatusForbidden, gin.H{
			"error": gin.H{
				"type":    "permission_error",
				"message": ImageGenerationPermissionMessage(),
			},
		})
		return nil, errors.New("image generation disabled for group")
	}
	imageBillingModel := ""
	imageSizeTier := ""
	imageInputSize := ""
	if IsImageGenerationIntent(openAIResponsesEndpoint, reqModel, body) {
		var imageCfgErr error
		imageCfg, imageCfgErr := resolveOpenAIResponsesImageBillingConfigDetailedFromBody(body, reqModel)
		if imageCfgErr != nil {
			setOpsUpstreamError(c, http.StatusBadRequest, imageCfgErr.Error(), "")
			c.JSON(http.StatusBadRequest, gin.H{
				"error": gin.H{
					"type":    "invalid_request_error",
					"message": imageCfgErr.Error(),
					"param":   "size",
				},
			})
			return nil, imageCfgErr
		}
		imageBillingModel = imageCfg.Model
		imageSizeTier = imageCfg.SizeTier
		imageInputSize = imageCfg.InputSize
	}

	logger.LegacyPrintf("service.openai_gateway",
		"[OpenAI 自动透传] 命中自动透传分支: account=%d name=%s type=%s model=%s stream=%v",
		account.ID,
		account.Name,
		account.Type,
		reqModel,
		reqStream,
	)
	if reqStream && c != nil && c.Request != nil {
		if timeoutHeaders := collectOpenAIPassthroughTimeoutHeaders(c.Request.Header); len(timeoutHeaders) > 0 {
			streamWarnLogger := logger.FromContext(ctx).With(
				zap.String("component", "service.openai_gateway"),
				zap.Int64("account_id", account.ID),
				zap.Strings("timeout_headers", timeoutHeaders),
			)
			if s.isOpenAIPassthroughTimeoutHeadersAllowed() {
				streamWarnLogger.Warn("OpenAI passthrough 透传请求包含超时相关请求头，且当前配置为放行，可能导致上游提前断流")
			} else {
				streamWarnLogger.Warn("OpenAI passthrough 检测到超时相关请求头，将按配置过滤以降低断流风险")
			}
		}
	}

	// Get access token
	token, _, err := s.GetAccessToken(ctx, account)
	if err != nil {
		return nil, err
	}

	proxyURL := ""
	if account.ProxyID != nil && account.Proxy != nil {
		proxyURL = account.Proxy.URL()
	}

	if c != nil {
		c.Set("openai_passthrough", true)
	}

	agentTaskRecoveryTried := false
	var resp *http.Response
	for {
		upstreamCtx, releaseUpstreamCtx := detachUpstreamContext(ctx)
		upstreamReq, buildErr := s.buildUpstreamRequestOpenAIPassthrough(upstreamCtx, c, account, body, token)
		releaseUpstreamCtx()
		if buildErr != nil {
			return nil, buildErr
		}

		upstreamStart := time.Now()
		markFirstOutputConnectionStart(ctx)
		upstreamReq = upstreamReq.WithContext(httptrace.WithClientTrace(upstreamReq.Context(), &httptrace.ClientTrace{
			WroteRequest: func(info httptrace.WroteRequestInfo) {
				if info.Err == nil {
					markFirstOutputRequestWritten(ctx)
				}
			},
		}))
		resp, err = s.httpUpstream.Do(upstreamReq, proxyURL, account.ID, account.Concurrency)
		SetOpsLatencyMs(c, OpsUpstreamLatencyMsKey, time.Since(upstreamStart).Milliseconds())
		if err != nil {
			markFirstOutputAttemptFailed(ctx)
			// Transport-level failure (proxy/DNS/TCP/TLS — no HTTP response). Convert to
			// a failover so the handler switches to a healthy account.
			return nil, s.handleOpenAIUpstreamTransportError(ctx, c, account, err, true)
		}
		// 312 降智信号（HTTP 状态码形态）：票被服务端撤销。
		// 312 < 400 会落进正常分支，必须在 break 前拦截——
		// 收到 312 说明当前 turn-state 已失效，废弃票 + failover 换号重试。
		if resp.StatusCode == openAICodexTurnStateRevokedHTTPStatus {
			markFirstOutputAttemptFailed(ctx)
			s.invalidateOpenAICodexTurnState(account)
			s.scheduleOpenAICodexTurnStateRefresh(account)
			_ = resp.Body.Close()
			return nil, &UpstreamFailoverError{
				StatusCode:             http.StatusBadGateway,
				ResponseBody:           []byte(`{"error":{"type":"upstream_error","message":"turn-state revoked by upstream (312)"}}`),
				RetryableOnSameAccount: false,
				RequestScopedTransient: true,
			}
		}
		if resp.StatusCode < 400 {
			break
		}

		// Peek only to identify an invalid task. Restore the body so the existing
		// passthrough error handling sees the same response after recovery fails.
		probeBody := s.readUpstreamErrorBody(resp)
		_ = resp.Body.Close()
		resp.Body = io.NopCloser(bytes.NewReader(probeBody))
		if !agentTaskRecoveryTried && s.isAgentIdentityAccount(ctx, account) && isAgentIdentityTaskInvalidHTTPResponse(resp.StatusCode, probeBody) {
			markFirstOutputAttemptFailed(ctx)
			agentTaskRecoveryTried = true
			expectedTaskID := account.GetCredential("task_id")
			if recoveryErr := s.recoverAgentIdentityTask(ctx, account, expectedTaskID); recoveryErr != nil {
				return nil, fmt.Errorf("agent identity task recovery failed: %w", recoveryErr)
			}
			continue
		}

		// 透传模式默认保持原样代理；容量错误、API-key 瞬时 5xx、账号级 body limit、
		// Cloudflare HTML 504/524 应先触发多账号 failover，且此时尚未写入下游响应。
		// probeBody already restored into resp.Body above.
		errBody := probeBody
		if shouldFailoverOpenAIPassthroughResponse(account, resp.StatusCode, errBody) ||
			shouldFailoverOpenAIPassthroughHTMLGatewayError(resp.StatusCode, errBody) {
			markFirstOutputAttemptFailed(ctx)
			return nil, s.handleFailoverErrorResponsePassthrough(ctx, resp, c, account, body, errBody)
		}
		return nil, s.handleErrorResponsePassthrough(ctx, resp, c, account, body, errBody)
	}
	defer func() { _ = resp.Body.Close() }()

	serviceTier := extractOpenAIServiceTierFromBody(body)

	var usage *OpenAIUsage
	var firstTokenMs *int
	var upstreamServiceTier *string
	responseID := ""
	imageCount := 0
	var imageOutputSizes []string
	if reqStream {
		result, err := s.handleStreamingResponsePassthrough(ctx, resp, c, account, startTime, reqModel, upstreamPassthroughModel)
		if err != nil {
			return nil, err
		}
		usage = result.usage
		firstTokenMs = result.firstTokenMs
		responseID = strings.TrimSpace(result.responseID)
		imageCount = result.imageCount
		imageOutputSizes = result.imageOutputSizes
		upstreamServiceTier = result.serviceTier
	} else {
		result, err := s.handleNonStreamingResponsePassthrough(ctx, resp, c, account, reqModel, upstreamPassthroughModel)
		if err != nil {
			return nil, err
		}
		usage = result.usage
		responseID = strings.TrimSpace(result.responseID)
		imageCount = result.imageCount
		imageOutputSizes = result.imageOutputSizes
		upstreamServiceTier = result.serviceTier
	}
	s.bindHTTPResponseAccount(ctx, c, account, responseID)

	// 排除 spark 影子:其 codex_* 仅由 QueryUsage(/wham/usage bengalfox)更新(外审第7轮 P1)。
	if !account.IsShadow() {
		if snapshot := ParseCodexRateLimitHeaders(resp.Header); snapshot != nil {
			s.updateCodexUsageSnapshot(ctx, account.ID, snapshot)
		}
	}
	s.dumpOpenAICapacityABHTTP(c, account, resp, "http_passthrough", firstNonEmpty(originalReqModel, reqModel), "", nil, true)

	if usage == nil {
		usage = &OpenAIUsage{}
	}

	forwardResult := &OpenAIForwardResult{
		RequestID:       resp.Header.Get("x-request-id"),
		ResponseID:      responseID,
		Usage:           *usage,
		Model:           originalReqModel,
		BillingModel:    billingModel,
		UpstreamModel:   upstreamPassthroughModel,
		ServiceTier:     billedServiceTier(serviceTier, upstreamServiceTier),
		ReasoningEffort: reasoningEffort,
		Stream:          reqStream,
		OpenAIWSMode:    false,
		Duration:        time.Since(startTime),
		FirstTokenMs:    firstTokenMs,
	}
	if imageCount > 0 {
		forwardResult.ImageCount = imageCount
		forwardResult.ImageSize = imageSizeTier
		forwardResult.ImageInputSize = imageInputSize
		forwardResult.ImageOutputSizes = imageOutputSizes
		forwardResult.BillingModel = imageBillingModel
	}
	return forwardResult, nil
}

func logOpenAIPassthroughInstructionsRejected(
	ctx context.Context,
	c *gin.Context,
	account *Account,
	reqModel string,
	rejectReason string,
	body []byte,
) {
	if ctx == nil {
		ctx = context.Background()
	}
	accountID := int64(0)
	accountName := ""
	accountType := ""
	if account != nil {
		accountID = account.ID
		accountName = strings.TrimSpace(account.Name)
		accountType = strings.TrimSpace(string(account.Type))
	}
	fields := []zap.Field{
		zap.String("component", "service.openai_gateway"),
		zap.Int64("account_id", accountID),
		zap.String("account_name", accountName),
		zap.String("account_type", accountType),
		zap.String("request_model", strings.TrimSpace(reqModel)),
		zap.String("reject_reason", strings.TrimSpace(rejectReason)),
	}
	logger.FromContext(ctx).With(fields...).Warn("OpenAI passthrough 本地拦截：Codex 请求缺少有效 instructions")
}

func (s *OpenAIGatewayService) buildUpstreamRequestOpenAIPassthrough(
	ctx context.Context,
	c *gin.Context,
	account *Account,
	body []byte,
	token string,
) (*http.Request, error) {
	if account.Type == AccountTypeOAuth && !isOpenAIResponsesCompactPath(c) && !isOpenAIAlphaSearchRequest(c) {
		body = applyCodexFingerprintJSONBytes(body, resolveCodexFingerprintIDsFromContext(c, account))
	}
	targetURL := openaiPlatformAPIURL
	switch account.Type {
	case AccountTypeOAuth:
		targetURL = chatgptCodexURL
	case AccountTypeAPIKey:
		baseURL := account.GetOpenAIBaseURL()
		if baseURL != "" {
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

	req, err := http.NewRequestWithContext(ctx, http.MethodPost, targetURL, bytes.NewReader(body))
	if err != nil {
		return nil, err
	}
	req = req.WithContext(WithHTTPUpstreamProfile(req.Context(), HTTPUpstreamProfileOpenAI))
	if account.IsExternalBridge() {
		req = req.WithContext(domain.WithHTTPUpstreamPrivateHostsAllowed(req.Context()))
	}

	// 透传客户端请求头（安全白名单）。
	allowTimeoutHeaders := s.isOpenAIPassthroughTimeoutHeadersAllowed()
	if c != nil && c.Request != nil {
		for key, values := range c.Request.Header {
			lower := strings.ToLower(strings.TrimSpace(key))
			if !isOpenAIPassthroughAllowedRequestHeader(lower, allowTimeoutHeaders) {
				continue
			}
			for _, v := range values {
				req.Header.Add(key, v)
			}
		}
	}
	if isOpenAIResponsesLiteDemoted(c) {
		stripOpenAIResponsesLiteHeader(req.Header)
	}

	// 覆盖入站鉴权残留，并注入上游认证
	req.Header.Del("authorization")
	req.Header.Del("x-api-key")
	req.Header.Del("x-goog-api-key")
	authHeaders, err := s.buildOpenAIAuthenticationHeaders(ctx, account, token)
	if err != nil {
		return nil, fmt.Errorf("build openai authentication headers: %w", err)
	}
	for key, values := range authHeaders {
		for _, value := range values {
			req.Header.Add(key, value)
		}
	}

	// OAuth 透传到 ChatGPT internal API 时补齐必要头。
	if account.Type == AccountTypeOAuth {
		promptCacheKey := strings.TrimSpace(gjson.GetBytes(body, "prompt_cache_key").String())
		req.Host = "chatgpt.com"
		if err := resolveAndSetOpenAIChatGPTAccountHeaders(ctx, s.accountRepo, req.Header, account); err != nil {
			return nil, fmt.Errorf("resolve chatgpt account headers: %w", err)
		}
		apiKeyID := getAPIKeyIDFromContext(c)
		// 先保存客户端原始值，再做 compact 补充，避免后续统一隔离时读到已处理的值。
		// 兼容旧 session_id/conversation_id 与官方 0.144 session-id/thread-id。
		clientSessionID := firstNonEmptyHeader(req.Header, "session_id", "session-id")
		clientConversationID := firstNonEmptyHeader(req.Header, "conversation_id", "thread-id", "thread_id")
		req.Header.Del("session_id")
		req.Header.Del("session-id")
		req.Header.Del("conversation_id")
		req.Header.Del("thread-id")
		req.Header.Del("thread_id")
		// 官方 openai provider 固定带 version=CARGO_PKG_VERSION；客户端未带时补默认伪装版本。
		// 同上：真实客户端不发 version 头，网关也不补。
		if isOpenAIResponsesCompactPath(c) {
			req.Header.Set("accept", "application/json")
			if clientSessionID == "" {
				clientSessionID = resolveOpenAICompactSessionID(c)
			}
		} else if req.Header.Get("accept") == "" {
			req.Header.Set("accept", "text/event-stream")
		}
		// Codex 官方 HTTP 路径不再强制 OpenAI-Beta=responses=experimental。
		// 透传模式：客户端带了就放行，没带不补（WS 仍走 responses_websockets=2026-02-06）。
		if req.Header.Get("originator") == "" {
			req.Header.Set("originator", "codex_cli_rs")
		}
		// 用隔离后的 session 标识符覆盖客户端透传值，防止跨用户会话碰撞。
		if clientSessionID == "" {
			clientSessionID = promptCacheKey
		}
		if clientConversationID == "" {
			clientConversationID = promptCacheKey
		}
		if clientSessionID != "" {
			isolatedSession := isolateOpenAISessionID(apiKeyID, clientSessionID)
			setOpenAIIsolatedSessionHeaders(req.Header, isolatedSession, false)
			alignCodexTurnMetadataWithIsolatedSession(req.Header, isolatedSession, "",
				func(raw string) string { return isolateOpenAISessionID(apiKeyID, raw) })
		}
		if clientConversationID != "" {
			// conversation/thread 与 session 可能不同；隔离后写官方 thread-id。
			isolatedConversation := isolateOpenAISessionID(apiKeyID, clientConversationID)
			req.Header.Set("thread-id", isolatedConversation)
			if req.Header.Get("x-client-request-id") == "" {
				req.Header.Set("x-client-request-id", isolatedConversation)
			}
			alignCodexTurnMetadataWithIsolatedSession(req.Header, "", isolatedConversation,
				func(raw string) string { return isolateOpenAISessionID(apiKeyID, raw) })
		}
	} else if isOpenAIResponsesCompactPath(c) {
		// 透传白名单会放行客户端的 Accept: text/event-stream；compact 上游是
		// unary JSON 协议，API-key 账号同样强制 Accept，避免上游按 SSE 返回
		// （#3777 期望行为 4）。
		req.Header.Set("accept", "application/json")
	}

	// 透传模式也支持账户自定义 User-Agent 与 ForceCodexCLI 兜底。
	customUA := account.GetOpenAIUserAgent()
	if customUA != "" {
		req.Header.Set("user-agent", customUA)
	}
	if s.cfg != nil && s.cfg.Gateway.ForceCodexCLI {
		req.Header.Set("user-agent", codexCLIUserAgent)
	}
	// 浏览器型 UA 兜底：仅 OAuth（ChatGPT 内部接口）账号生效，若最终 user-agent 仍为浏览器
	// （Chrome/Firefox/Safari/Edge 等），替换为后台配置的 Codex UA，避免 Cloudflare 触发 JS 质询。
	s.overrideBrowserUserAgent(ctx, account, req)
	if account.Type == AccountTypeOAuth && !isOpenAIResponsesCompactPath(c) {
		applyCodexFingerprintHeaders(req.Header, resolveCodexFingerprintIDsFromContext(c, account))
	}

	// 请求体压缩：与 forward 路径一致（官方客户端走 Codex 后端一律 zstd 压缩 /responses 体）。
	if account.Type == AccountTypeOAuth && !isOpenAIResponsesCompactPath(c) && !isOpenAIAlphaSearchRequest(c) {
		if compressed, enc := compressOpenAIUpstreamBodyZstd(body); enc != "" {
			req.Body = io.NopCloser(bytes.NewReader(compressed))
			req.ContentLength = int64(len(compressed))
			req.GetBody = func() (io.ReadCloser, error) {
				return io.NopCloser(bytes.NewReader(compressed)), nil
			}
			req.Header.Set(openAIRequestCompressionHeader, enc)
		}
	}
	// APIKey 账号大请求体 gzip（白名单 + 阈值）。
	if account.Type != AccountTypeOAuth {
		maybeCompressOpenAIUpstreamBody(req, body, account, s.cfg)
	}

	// 终态收口：originator 必须与最终 User-Agent 首段配套且为官方身份，非官方 UA 整体回退为
	// 默认 Codex CLI 身份（承接原「非 Codex UA 安全兜底」，并修复其把 codex-tui 等官方 UA 改写为
	// codex_cli_rs 造成的 originator 错配 404），详见 issue #3901。
	if account.Type == AccountTypeOAuth {
		s.codexIdentity.enforceHeadersWithUA(req.Header, s.codexIdentityCandidateUA(c, account))
		s.applyOpenAICodexTurnStateReuseForModel(req.Header, account, strings.TrimSpace(gjson.GetBytes(body, "model").String()))
	}

	// OpenCode 官方主机同样可能由 api-key 账号承载（base_url=https://opencode.ai/inference/go），
	// 因此不能只在 OAuth 分支里写会话头与 UA；是否生效由 openCodeRequiresSessionHeader
	// 按目标主机判定，其它主机 no-op。
	applyOpenCodeUpstreamHeaders(req.Header, account, targetURL, openCodeSessionSeedForClientRequest(c, body))

	if req.Header.Get("content-type") == "" {
		req.Header.Set("content-type", "application/json")
	}

	// 账号级请求头覆写（仅 openai api_key 账号启用时生效；OAuth 路径 no-op）
	account.ApplyHeaderOverrides(req.Header)

	return req, nil
}

func shouldFailoverOpenAIPassthroughResponse(account *Account, statusCode int, responseBody []byte) bool {
	if isOpenAIContextWindowError("", responseBody) {
		return false
	}
	if isOpenAIRequestBodyTooLargeError(statusCode, "", responseBody) {
		return true
	}
	if account != nil && account.IsPoolMode() && account.IsPoolModeRetryableStatus(statusCode) {
		return true
	}
	switch statusCode {
	case http.StatusTooManyRequests, 529:
		// Capacity/rate-limit classes: switch accounts to keep SLA.
		return true
	}
	// API-key 上游的瞬时 5xx 也允许换号；OAuth 透传保持更保守，仅容量类 + HTML gateway。
	if account == nil || account.Type != AccountTypeAPIKey {
		return false
	}
	switch statusCode {
	case http.StatusInternalServerError,
		http.StatusBadGateway,
		http.StatusServiceUnavailable,
		http.StatusGatewayTimeout,
		520, 521, 522, 523, 524:
		return true
	default:
		return false
	}
}

// shouldFailoverOpenAIPassthroughHTMLGatewayError reports Cloudflare/proxy HTML
// 5xx pages that must not be raw-proxied to API clients.
func shouldFailoverOpenAIPassthroughHTMLGatewayError(statusCode int, body []byte) bool {
	// Cloudflare origin timeout may arrive with empty/truncated body snippets.
	if statusCode == 524 {
		return true
	}
	if statusCode < 500 {
		return false
	}
	return looksLikeHTMLUpstreamErrorBody(body)
}

func (s *OpenAIGatewayService) handleFailoverErrorResponsePassthrough(
	ctx context.Context,
	resp *http.Response,
	c *gin.Context,
	account *Account,
	requestBody []byte,
	responseBody []byte,
) error {
	body := responseBody
	if len(body) == 0 {
		body = s.readUpstreamErrorBody(resp)
	}
	body = s.redactAgentIdentitySensitiveBody(ctx, account, body)

	upstreamMsg := strings.TrimSpace(extractUpstreamErrorMessage(body))
	upstreamMsg = sanitizeUpstreamErrorMessage(upstreamMsg)
	upstreamDetail := ""
	if s.cfg != nil && s.cfg.Gateway.LogUpstreamErrorBody {
		maxBytes := s.cfg.Gateway.LogUpstreamErrorBodyMaxBytes
		if maxBytes <= 0 {
			maxBytes = 2048
		}
		upstreamDetail = redactAndTruncateUpstreamDetail(string(body), maxBytes)
	}
	setOpsUpstreamError(c, resp.StatusCode, upstreamMsg, upstreamDetail)
	logOpenAIInstructionsRequiredDebug(ctx, c, account, resp.StatusCode, upstreamMsg, requestBody, body)
	reqModel, _, _ := extractOpenAIRequestMetaFromBody(requestBody)
	s.dumpOpenAICapacityABHTTP(c, account, resp, "http_passthrough", reqModel, upstreamMsg, body, false)
	_ = s.handleOpenAIAccountUpstreamError(ctx, account, resp.StatusCode, resp.Header, body, reqModel)
	appendOpsUpstreamError(c, OpsUpstreamErrorEvent{
		Platform:             account.Platform,
		AccountID:            account.ID,
		AccountName:          account.Name,
		UpstreamStatusCode:   resp.StatusCode,
		UpstreamRequestID:    resp.Header.Get("x-request-id"),
		Passthrough:          true,
		Kind:                 "failover",
		Message:              upstreamMsg,
		Detail:               upstreamDetail,
		UpstreamResponseBody: upstreamDetail,
	})
	return newOpenAIUpstreamFailoverError(
		resp.StatusCode,
		resp.Header,
		body,
		upstreamMsg,
		account.IsPoolMode() && account.IsPoolModeRetryableStatus(resp.StatusCode),
	)
}

func (s *OpenAIGatewayService) handleErrorResponsePassthrough(
	ctx context.Context,
	resp *http.Response,
	c *gin.Context,
	account *Account,
	requestBody []byte,
	responseBody []byte,
) error {
	MarkResponseCommitted(c)
	body := responseBody
	if len(body) == 0 {
		body = s.readUpstreamErrorBody(resp)
	}
	body = s.redactAgentIdentitySensitiveBody(ctx, account, body)

	// cyber_policy：透传账号本就把原始 body 回给客户端（下方 c.Data），此处仅打标记，
	// 供 handler 事后写风控/邮件。cyber 是上游网络安全策略拦截，不冷却账号，
	// 故下方跳过 handleOpenAIAccountUpstreamError（避免自定义 temp-unschedulable 规则误冷却）。
	cyberHit, cyberCode, cyberMsg := detectOpenAICyberPolicy(body)
	if cyberHit {
		MarkOpsCyberPolicy(c, CyberPolicyMark{
			Code:           cyberCode,
			Message:        cyberMsg,
			Body:           truncateString(string(body), 4096),
			UpstreamStatus: resp.StatusCode,
		})
	}

	upstreamMsg := strings.TrimSpace(extractUpstreamErrorMessage(body))
	upstreamMsg = sanitizeUpstreamErrorMessage(upstreamMsg)
	upstreamDetail := ""
	if s.cfg != nil && s.cfg.Gateway.LogUpstreamErrorBody {
		maxBytes := s.cfg.Gateway.LogUpstreamErrorBodyMaxBytes
		if maxBytes <= 0 {
			maxBytes = 2048
		}
		upstreamDetail = redactAndTruncateUpstreamDetail(string(body), maxBytes)
	}
	setOpsUpstreamError(c, resp.StatusCode, upstreamMsg, upstreamDetail)
	logOpenAIInstructionsRequiredDebug(ctx, c, account, resp.StatusCode, upstreamMsg, requestBody, body)
	reqModelForDump, _, _ := extractOpenAIRequestMetaFromBody(requestBody)
	s.dumpOpenAICapacityABHTTP(c, account, resp, "http_passthrough", reqModelForDump, upstreamMsg, body, false)
	// 透传模式保留原始上游错误响应，但运行态账号状态仍需更新，
	// 避免粘性路由继续复用刚被限流的账号。cyber 例外：不冷却账号。
	if !cyberHit {
		reqModel, _, _ := extractOpenAIRequestMetaFromBody(requestBody)
		_ = s.handleOpenAIAccountUpstreamError(ctx, account, resp.StatusCode, resp.Header, body, reqModel)
	}
	appendOpsUpstreamError(c, OpsUpstreamErrorEvent{
		Platform:             account.Platform,
		AccountID:            account.ID,
		AccountName:          account.Name,
		UpstreamStatusCode:   resp.StatusCode,
		UpstreamRequestID:    resp.Header.Get("x-request-id"),
		Passthrough:          true,
		Kind:                 "http_error",
		Message:              upstreamMsg,
		Detail:               upstreamDetail,
		UpstreamResponseBody: upstreamDetail,
	})

	// Never raw-proxy Cloudflare/proxy HTML gateway pages even if a future path
	// reaches here without failover (defense in depth). JSON 5xx stay raw for
	// Codex-like clients.
	if shouldFailoverOpenAIPassthroughHTMLGatewayError(resp.StatusCode, body) {
		status, errType, errMsg := MapOpenAIUpstreamErrorStatus(resp.StatusCode)
		if summarized := summarizeNonJSONUpstreamErrorBody(body); summarized != "" {
			errMsg = summarized
		} else if upstreamMsg != "" && !looksLikeHTMLUpstreamErrorBody([]byte(upstreamMsg)) {
			errMsg = upstreamMsg
		}
		c.JSON(status, gin.H{
			"error": gin.H{
				"type":    errType,
				"message": errMsg,
			},
		})
		return fmt.Errorf("upstream error: %d message=%s", resp.StatusCode, errMsg)
	}

	writeOpenAIPassthroughResponseHeaders(c.Writer.Header(), resp.Header, s.responseHeaderFilter)
	contentType := resp.Header.Get("Content-Type")
	if contentType == "" {
		contentType = "application/json"
	}
	c.Data(resp.StatusCode, contentType, body)

	if upstreamMsg == "" {
		return fmt.Errorf("upstream error: %d", resp.StatusCode)
	}
	return fmt.Errorf("upstream error: %d message=%s", resp.StatusCode, upstreamMsg)
}

func isOpenAIPassthroughAllowedRequestHeader(lowerKey string, allowTimeoutHeaders bool) bool {
	if lowerKey == "" {
		return false
	}
	if isOpenAIPassthroughTimeoutHeader(lowerKey) {
		return allowTimeoutHeaders
	}
	return openaiPassthroughAllowedHeaders[lowerKey]
}

func isOpenAIPassthroughTimeoutHeader(lowerKey string) bool {
	switch lowerKey {
	case "x-stainless-timeout", "x-stainless-read-timeout", "x-stainless-connect-timeout", "x-request-timeout", "request-timeout", "grpc-timeout":
		return true
	default:
		return false
	}
}

func (s *OpenAIGatewayService) isOpenAIPassthroughTimeoutHeadersAllowed() bool {
	return s != nil && s.cfg != nil && s.cfg.Gateway.OpenAIPassthroughAllowTimeoutHeaders
}

func collectOpenAIPassthroughTimeoutHeaders(h http.Header) []string {
	if h == nil {
		return nil
	}
	var matched []string
	for key, values := range h {
		lowerKey := strings.ToLower(strings.TrimSpace(key))
		if isOpenAIPassthroughTimeoutHeader(lowerKey) {
			entry := lowerKey
			if len(values) > 0 {
				entry = fmt.Sprintf("%s=%s", lowerKey, strings.Join(values, "|"))
			}
			matched = append(matched, entry)
		}
	}
	sort.Strings(matched)
	return matched
}

type openaiStreamingResultPassthrough struct {
	usage            *OpenAIUsage
	firstTokenMs     *int
	responseID       string
	imageCount       int
	imageOutputSizes []string
	// serviceTier 是上游在终止事件里报告的实际档位（Fast mode 降级时为 default）。
	serviceTier *string
}

type openaiNonStreamingResultPassthrough struct {
	*OpenAIUsage
	usage            *OpenAIUsage
	responseID       string
	imageCount       int
	imageOutputSizes []string
	// serviceTier 是上游响应体报告的实际档位（Fast mode 降级时为 default）。
	serviceTier *string
}

func openAIStreamClientOutputStarted(c *gin.Context, localStarted bool) bool {
	if localStarted {
		return true
	}
	return c != nil && c.Writer != nil && c.Writer.Written()
}

func openAIStreamEventIsPreamble(eventType string) bool {
	switch strings.TrimSpace(eventType) {
	case "response.created", "response.in_progress":
		return true
	default:
		return false
	}
}

func openAIStreamDataStartsClientOutput(data, eventType string) bool {
	trimmed := strings.TrimSpace(data)
	if trimmed == "" {
		return false
	}
	if strings.TrimSpace(eventType) == "response.failed" {
		return false
	}
	return !openAIStreamEventIsPreamble(eventType)
}

func openAIStreamItemHasVisibleOutput(item gjson.Result) bool {
	if item.Get("arguments").String() != "" || item.Get("input").String() != "" || item.Get("result").String() != "" {
		return true
	}
	for _, path := range []string{"content", "summary"} {
		for _, part := range item.Get(path).Array() {
			if part.Get("text").String() != "" || part.Get("transcript").String() != "" {
				return true
			}
		}
	}
	return false
}

// Structural progress may start downstream delivery, but TTFT begins only
// when the stream contains content a client can actually consume.
func openAIStreamDataStartsVisibleOutput(data, eventType string) bool {
	trimmed := strings.TrimSpace(data)
	if trimmed == "" || trimmed == "[DONE]" || !gjson.Valid(trimmed) {
		return false
	}
	eventType = strings.TrimSpace(eventType)
	if eventType == "" {
		eventType = strings.TrimSpace(gjson.Get(trimmed, "type").String())
	}
	if strings.HasSuffix(eventType, ".delta") {
		delta := gjson.Get(trimmed, "delta")
		return delta.Exists() && delta.String() != ""
	}
	switch eventType {
	case "response.output_text.done", "response.reasoning_summary_text.done", "response.reasoning_text.done", "response.audio_transcript.done":
		return gjson.Get(trimmed, "text").String() != ""
	case "response.function_call_arguments.done":
		return gjson.Get(trimmed, "arguments").String() != ""
	case "response.custom_tool_call_input.done":
		return gjson.Get(trimmed, "input").String() != ""
	case "response.image_generation_call.partial_image":
		return gjson.Get(trimmed, "partial_image_b64").String() != ""
	case "response.content_part.added", "response.content_part.done", "response.reasoning_summary_part.added", "response.reasoning_summary_part.done":
		part := gjson.Get(trimmed, "part")
		return part.Get("text").String() != "" || part.Get("transcript").String() != ""
	case "response.output_item.added", "response.output_item.done":
		return openAIStreamItemHasVisibleOutput(gjson.Get(trimmed, "item"))
	case "response.completed", "response.done":
		for _, item := range gjson.Get(trimmed, "response.output").Array() {
			if openAIStreamItemHasVisibleOutput(item) {
				return true
			}
		}
	}
	return false
}

// openAIStreamFailedEventErrorCode 提取流内 failed 事件的错误码（小写），
// 兼容 response.failed 的嵌套形态与裸 error 形态。
func openAIStreamFailedEventErrorCode(payload []byte) string {
	code := strings.ToLower(strings.TrimSpace(gjson.GetBytes(payload, "response.error.code").String()))
	if code == "" {
		code = strings.ToLower(strings.TrimSpace(gjson.GetBytes(payload, "error.code").String()))
	}
	return code
}

// isOpenAIUpstreamCapacityShedEvent 判断流内 failed 事件是否为上游容量降载信号。
// 上游在容量紧张时会把请求丢进降载路径：HTTP 200 之后立刻推 event: error
// （code=server_is_overloaded / slow_down）并以 response.failed 收尾。
func isOpenAIUpstreamCapacityShedEvent(payload []byte) bool {
	switch openAIStreamFailedEventErrorCode(payload) {
	case "server_is_overloaded", "slow_down":
		return true
	default:
		return false
	}
}

func openAIStreamFailedEventSemanticStatus(payload []byte, message string) int {
	if isOpenAIContextWindowError(message, payload) {
		return http.StatusBadRequest
	}

	code := strings.ToLower(strings.TrimSpace(gjson.GetBytes(payload, "response.error.code").String()))
	if code == "" {
		code = strings.ToLower(strings.TrimSpace(gjson.GetBytes(payload, "error.code").String()))
	}
	errType := strings.ToLower(strings.TrimSpace(gjson.GetBytes(payload, "response.error.type").String()))
	if errType == "" {
		errType = strings.ToLower(strings.TrimSpace(gjson.GetBytes(payload, "error.type").String()))
	}
	combined := strings.TrimSpace(errType + " " + code + " " + strings.ToLower(strings.TrimSpace(message)))
	switch {
	case strings.Contains(errType, "invalid_request"),
		strings.Contains(errType, "invalid_prompt"),
		strings.Contains(code, "invalid_request"),
		strings.Contains(code, "invalid_prompt"):
		return http.StatusBadRequest
	case strings.Contains(combined, "rate_limit"):
		return http.StatusTooManyRequests
	case strings.Contains(combined, "authentication") || strings.Contains(combined, "unauthorized") || strings.Contains(combined, "invalid_api_key"):
		return http.StatusUnauthorized
	case strings.Contains(combined, "permission") || strings.Contains(combined, "forbidden") || strings.Contains(combined, "access denied"):
		return http.StatusForbidden
	case code == "server_is_overloaded" || code == "slow_down":
		return http.StatusServiceUnavailable
	default:
		return http.StatusBadGateway
	}
}

func openAIStreamFailedEventPassthroughBody(payload []byte, failedMessage string) []byte {
	if len(payload) == 0 || !gjson.ValidBytes(payload) {
		return payload
	}
	if gjson.GetBytes(payload, "error").Exists() {
		return payload
	}
	responseError := gjson.GetBytes(payload, "response.error")
	if !responseError.Exists() {
		if strings.TrimSpace(failedMessage) == "" {
			return payload
		}
		body, err := marshalOpenAIUpstreamJSON(gin.H{
			"error": gin.H{
				"message": failedMessage,
			},
		})
		if err != nil {
			return payload
		}
		return body
	}

	errorPayload := gin.H{}
	if errType := strings.TrimSpace(gjson.Get(responseError.Raw, "type").String()); errType != "" {
		errorPayload["type"] = errType
	}
	if code := strings.TrimSpace(gjson.Get(responseError.Raw, "code").String()); code != "" {
		errorPayload["code"] = code
	}
	if param := strings.TrimSpace(gjson.Get(responseError.Raw, "param").String()); param != "" {
		errorPayload["param"] = param
	}
	message := strings.TrimSpace(gjson.Get(responseError.Raw, "message").String())
	if message == "" {
		message = strings.TrimSpace(failedMessage)
	}
	if message != "" {
		errorPayload["message"] = message
	}
	if len(errorPayload) == 0 {
		return payload
	}
	body, err := marshalOpenAIUpstreamJSON(gin.H{"error": errorPayload})
	if err != nil {
		return payload
	}
	return body
}

func applyOpenAIStreamFailedErrorPassthroughRule(
	c *gin.Context,
	payload []byte,
	failedMessage string,
) (status int, errType string, errMsg string, matched bool) {
	ruleBody := openAIStreamFailedEventPassthroughBody(payload, failedMessage)
	upstreamStatus := openAIStreamFailedEventSemanticStatus(payload, failedMessage)
	return applyErrorPassthroughRule(
		c,
		PlatformOpenAI,
		upstreamStatus,
		ruleBody,
		http.StatusBadGateway,
		"upstream_error",
		"Upstream request failed",
	)
}

func openAIStreamFailedEventShouldFailover(payload []byte, message string) bool {
	if isOpenAIContextWindowError(message, payload) {
		return false
	}
	if isOpenAITransientProcessingError(http.StatusBadRequest, message, payload) {
		return true
	}
	code := strings.ToLower(strings.TrimSpace(gjson.GetBytes(payload, "response.error.code").String()))
	if code == "" {
		code = strings.ToLower(strings.TrimSpace(gjson.GetBytes(payload, "error.code").String()))
	}
	errType := strings.ToLower(strings.TrimSpace(gjson.GetBytes(payload, "response.error.type").String()))
	if errType == "" {
		errType = strings.ToLower(strings.TrimSpace(gjson.GetBytes(payload, "error.type").String()))
	}
	combined := strings.ToLower(strings.TrimSpace(message + " " + code + " " + errType))
	if combined == "" {
		return true
	}
	nonRetryableMarkers := []string{
		"invalid_request",
		"content_policy",
		"policy",
		"safety",
		"high-risk cyber",
		"not allowed",
		"violat",
	}
	for _, marker := range nonRetryableMarkers {
		if strings.Contains(combined, marker) {
			return false
		}
	}
	return true
}

func (s *OpenAIGatewayService) recordOpenAIStreamUpstreamError(
	c *gin.Context,
	account *Account,
	passthrough bool,
	upstreamRequestID string,
	kind string,
	payload []byte,
	message string,
) string {
	message = sanitizeUpstreamErrorMessage(strings.TrimSpace(message))
	if message == "" {
		message = "OpenAI upstream response failed"
	}
	detail := ""
	if len(payload) > 0 && s != nil && s.cfg != nil && s.cfg.Gateway.LogUpstreamErrorBody {
		maxBytes := s.cfg.Gateway.LogUpstreamErrorBodyMaxBytes
		if maxBytes <= 0 {
			maxBytes = 2048
		}
		detail = truncateString(openAIStreamTerminalErrorDetail(
			payload,
			message,
			openAIStreamFailedEventSemanticStatus(payload, message),
		), maxBytes)
	}
	if c != nil {
		setOpsUpstreamError(c, http.StatusBadGateway, message, detail)
		event := OpsUpstreamErrorEvent{
			Platform:           PlatformOpenAI,
			UpstreamStatusCode: http.StatusBadGateway,
			UpstreamRequestID:  strings.TrimSpace(upstreamRequestID),
			Passthrough:        passthrough,
			Kind:               kind,
			Message:            message,
			Detail:             detail,
		}
		if account != nil {
			event.Platform = account.Platform
			event.AccountID = account.ID
			event.AccountName = account.Name
		}
		appendOpsUpstreamError(c, event)
	}
	return message
}

func openAIStreamFailedEventRetryableOnSameAccount(account *Account, payload []byte, message string) bool {
	if account == nil {
		return false
	}
	// 容量降载是请求级信号，不是账号级故障：先在同一账号上做有界重试。
	if isOpenAIUpstreamCapacityShedEvent(payload) {
		return true
	}
	if !account.IsPoolMode() {
		return false
	}
	semanticStatus := openAIStreamFailedEventSemanticStatus(payload, message)
	return account.IsPoolModeRetryableStatus(semanticStatus) ||
		isOpenAITransientProcessingError(http.StatusBadRequest, message, payload)
}

func (s *OpenAIGatewayService) newOpenAIStreamFailoverError(
	c *gin.Context,
	account *Account,
	passthrough bool,
	upstreamRequestID string,
	payload []byte,
	message string,
) *UpstreamFailoverError {
	message = sanitizeUpstreamErrorMessage(strings.TrimSpace(message))
	if message == "" {
		message = "OpenAI stream disconnected before completion"
	}
	message = s.recordOpenAIStreamUpstreamError(c, account, passthrough, upstreamRequestID, "failover", payload, message)
	entry := "http_stream"
	if passthrough {
		entry = "http_passthrough_stream"
	}
	s.dumpOpenAICapacityABStream(c, account, entry, http.StatusOK, nil, payload, message, "")
	body, _ := json.Marshal(gin.H{
		"error": gin.H{
			"type":    "upstream_error",
			"message": message,
		},
	})
	capacityShed := isOpenAIUpstreamCapacityShedEvent(payload)
	failoverErr := &UpstreamFailoverError{
		StatusCode:             http.StatusBadGateway,
		ResponseBody:           body,
		RetryableOnSameAccount: openAIStreamFailedEventRetryableOnSameAccount(account, payload, message),
		RequestScopedTransient: capacityShed,
	}
	// 流内降载与 HTTP 503 是同一上游错误的两个通道（同一错误码 server_is_overloaded）。
	// 标出通道供恢复决策使用：立即丢弃被钉住的票 + 轮换会话身份。
	// 注意：此处仅是分类，是否重放仍由调用方的「已输出可见内容不重放」边界决定。
	if capacityShed {
		failoverErr.ServerOverloaded = true
		failoverErr.OverloadPath = OverloadPathStreamFailed
	}
	return failoverErr
}

func (s *OpenAIGatewayService) handleStreamingResponsePassthrough(
	ctx context.Context,
	resp *http.Response,
	c *gin.Context,
	account *Account,
	startTime time.Time,
	originalModel string,
	mappedModel string,
) (*openaiStreamingResultPassthrough, error) {
	writeOpenAIPassthroughResponseHeaders(c.Writer.Header(), resp.Header, s.responseHeaderFilter)

	// SSE headers
	c.Header("Content-Type", "text/event-stream")
	c.Header("Cache-Control", "no-cache")
	c.Header("Connection", "keep-alive")
	c.Header("X-Accel-Buffering", "no")
	if v := resp.Header.Get("x-request-id"); v != "" {
		c.Header("x-request-id", v)
	}

	w := c.Writer
	flusher, ok := w.(http.Flusher)
	if !ok {
		return nil, errors.New("streaming not supported")
	}

	usage := &OpenAIUsage{}
	imageCounter := newOpenAIImageOutputCounter()
	var firstTokenMs *int
	var upstreamServiceTier *string
	responseID := ""
	clientDisconnected := false
	sawDone := false
	sawTerminalEvent := false
	sawFailedEvent := false
	semanticOutputSeen := false
	failedMessage := ""
	clientOutputStarted := false
	suppressDownstream := false
	upstreamRequestID := strings.TrimSpace(resp.Header.Get("x-request-id"))
	pendingLines := make([]string, 0, 8)
	writePendingLines := func() bool {
		for _, pending := range pendingLines {
			if _, err := fmt.Fprintln(w, pending); err != nil {
				clientDisconnected = true
				logger.LegacyPrintf("service.openai_gateway", "[OpenAI passthrough] Client disconnected during streaming, continue draining upstream for usage: account=%d", account.ID)
				return false
			}
		}
		pendingLines = pendingLines[:0]
		return true
	}

	scanner := bufio.NewScanner(resp.Body)
	maxLineSize := defaultMaxLineSize
	if s.cfg != nil && s.cfg.Gateway.MaxLineSize > 0 {
		maxLineSize = s.cfg.Gateway.MaxLineSize
	}
	scanBuf := getSSEScannerBuf64K()
	scanner.Buffer(scanBuf[:0], maxLineSize)
	defer putSSEScannerBuf64K(scanBuf)

	needModelReplace := strings.TrimSpace(originalModel) != "" && strings.TrimSpace(mappedModel) != "" && strings.TrimSpace(originalModel) != strings.TrimSpace(mappedModel)
	resultWithUsage := func() *openaiStreamingResultPassthrough {
		return &openaiStreamingResultPassthrough{
			usage:            usage,
			firstTokenMs:     firstTokenMs,
			responseID:       responseID,
			imageCount:       imageCounter.Count(),
			imageOutputSizes: imageCounter.Sizes(),
			serviceTier:      upstreamServiceTier,
		}
	}

	var frameParser openAICompatSSEFrameParser
	frameLines := make([]string, 0, 8)
	writeLines := func(lines []string) bool {
		for _, outputLine := range lines {
			if _, err := fmt.Fprintln(w, outputLine); err != nil {
				clientDisconnected = true
				logger.LegacyPrintf("service.openai_gateway", "[OpenAI passthrough] Client disconnected during streaming, continue draining upstream for usage: account=%d", account.ID)
				return false
			}
		}
		return true
	}
	replaceFrameDataLines := func(lines []string, data string) []string {
		rewritten := make([]string, 0, len(lines))
		replaced := false
		for _, frameLine := range lines {
			if _, ok := extractOpenAISSEDataLine(frameLine); ok {
				if !replaced {
					for _, dataLine := range strings.Split(data, "\n") {
						rewritten = append(rewritten, "data: "+dataLine)
					}
					replaced = true
				}
				continue
			}
			rewritten = append(rewritten, frameLine)
		}
		return rewritten
	}
	invalidFrameError := func(payload []byte) error {
		const message = "OpenAI upstream returned an invalid SSE payload"
		if !openAIStreamClientOutputStarted(c, clientOutputStarted) {
			return s.newOpenAIStreamFailoverError(c, account, true, upstreamRequestID, nil, message)
		}
		if suppressDownstream {
			return nil
		}
		s.recordOpenAIStreamUpstreamError(c, account, true, upstreamRequestID, "invalid_sse", nil, message)
		if !clientDisconnected {
			failedPayload, _ := json.Marshal(gin.H{
				"type": "response.failed",
				"response": gin.H{
					"id":     "resp_" + strings.ReplaceAll(uuid.NewString(), "-", ""),
					"object": "response",
					"status": "failed",
					"output": []any{},
					"error": gin.H{
						"code":    "invalid_upstream_sse",
						"message": "The upstream stream ended with an invalid event.",
					},
				},
			})
			if writeLines([]string{
				"event: response.failed",
				"data: " + string(failedPayload),
				"",
			}) {
				flusher.Flush()
			}
		}
		sawFailedEvent = true
		failedMessage = "invalid upstream SSE JSON payload"
		suppressDownstream = true
		return nil
	}
	processFrame := func(frame openAICompatSSEFrame, rawLines []string) error {
		payload := openAICompatPayloadWithEventType(frame.Data, frame.EventType)
		dataBytes := []byte(payload)
		trimmedData := strings.TrimSpace(payload)
		if trimmedData != "[DONE]" && !json.Valid(dataBytes) {
			return invalidFrameError(dataBytes)
		}

		outputLines := rawLines
		dataChanged := payload != frame.Data
		if needModelReplace && strings.Contains(payload, mappedModel) {
			replacedLine := s.replaceModelInSSELine("data: "+payload, mappedModel, originalModel)
			if replacedData, replaced := extractOpenAISSEDataLine(replacedLine); replaced && replacedData != payload {
				dataBytes = []byte(replacedData)
				trimmedData = strings.TrimSpace(replacedData)
				dataChanged = true
			}
		}
		if normalizedData, normalized := normalizeOpenAIResponsesFunctionCallArguments(dataBytes); normalized {
			dataBytes = normalizedData
			trimmedData = strings.TrimSpace(string(normalizedData))
			dataChanged = true
		}
		if trimmedData != "[DONE]" {
			restoredData, restoreErr := restoreOpenAIResponsesNamespacePayload(c, dataBytes)
			if restoreErr != nil {
				return fmt.Errorf("restore OpenAI passthrough namespace response: %w", restoreErr)
			}
			if !bytes.Equal(restoredData, dataBytes) {
				dataBytes = restoredData
				trimmedData = strings.TrimSpace(string(restoredData))
				dataChanged = true
			}
		}

		eventType := strings.TrimSpace(gjson.GetBytes(dataBytes, "type").String())
		// 312 降智信号：服务端主动撤销 turn-state（文章实测 2026-09）。
		// 在任何事件中检测到都立即废弃票 + 触发重采，不依赖 dump 开关。
		if isOpenAICodexTurnStateRevokedResponse(0, dataBytes) {
			s.invalidateOpenAICodexTurnState(account)
			s.scheduleOpenAICodexTurnStateRefresh(account)
		}
		forceFlushFailedEvent := false
		if eventType == "response.failed" || eventType == "error" {
			failedMessage = extractOpenAISSEErrorMessage(dataBytes)
			// response.failed 可能自带上游已消耗的 usage（input token 通常已扣）；必须先解析
			// 再打 cyber 标记，否则 mark 记到的是解析前的 0，导致流式 cyber 按 0 token 计费。
			s.parseSSEUsageBytes(dataBytes, usage)
			if tier := captureOpenAIUpstreamServiceTier(dataBytes); tier != nil {
				upstreamServiceTier = tier
			}
			if hit, code, msg := detectOpenAICyberPolicy(dataBytes); hit {
				MarkOpsCyberPolicy(c, CyberPolicyMark{
					Code:           code,
					Message:        msg,
					Body:           truncateString(string(dataBytes), 4096),
					UpstreamStatus: http.StatusOK,
					UpstreamInTok:  usage.InputTokens,
					UpstreamOutTok: usage.OutputTokens,
				})
			}
			if !openAIStreamClientOutputStarted(c, clientOutputStarted) {
				if status, errType, errMsg, matched := applyOpenAIStreamFailedErrorPassthroughRule(c, dataBytes, failedMessage); matched {
					MarkResponseCommitted(c)
					c.Writer.Header().Set("Content-Type", "application/json; charset=utf-8")
					c.JSON(status, gin.H{
						"error": gin.H{
							"type":    errType,
							"message": errMsg,
						},
					})
					return fmt.Errorf("upstream response failed: passthrough rule matched message=%s", errMsg)
				}
				if openAIStreamFailedEventShouldFailover(dataBytes, failedMessage) {
					return s.newOpenAIStreamFailoverError(c, account, true, upstreamRequestID, dataBytes, failedMessage)
				}
			}
			// 容量降载但无法重放（已向客户端输出可见内容，或闸门判定不可重试）：
			// 本次按既有边界原样终态，但过载必须让「下一次请求」重抽——立即丢弃被
			// 钉住的票 + 记入爆发窗口。
			if isOpenAIUpstreamCapacityShedEvent(dataBytes) {
				s.HandleOpenAICodexOverload(account, OverloadPathStreamFailed, extractClientSessionID(c.Request.Header))
			}
			s.markOpenAIStreamTerminalError(c, account, true, upstreamRequestID, dataBytes, failedMessage)
			forceFlushFailedEvent = true
			sawFailedEvent = true
		}
		if trimmedData == "[DONE]" {
			sawDone = true
		}
		if openAIStreamEventIsTerminal(trimmedData) {
			sawTerminalEvent = true
		}
		if responseID == "" {
			responseID = extractOpenAIResponseIDFromJSONBytes(dataBytes)
		}
		imageCounter.AddSSEData(dataBytes)
		if sanitizedData, sanitized := sanitizeOpenAIResponseFailedEventForClient(
			dataBytes,
			eventType,
			openAIStreamClientOutputStarted(c, clientOutputStarted),
		); sanitized {
			dataBytes = sanitizedData
			trimmedData = strings.TrimSpace(string(sanitizedData))
			dataChanged = true
		}
		lineStartsClientOutput := forceFlushFailedEvent || openAIStreamDataStartsClientOutput(trimmedData, eventType)
		if lineStartsClientOutput && trimmedData != "[DONE]" && !openAIStreamEventTypeIsTerminal(eventType) {
			semanticOutputSeen = true
		}
		if (eventType == "response.completed" || eventType == "response.done") &&
			!sawFailedEvent && !semanticOutputSeen && !clientOutputStarted &&
			openAIResponsesCompletedEventIsEmpty(dataBytes, usage) {
			return newOpenAIResponsesEmptyCompletedFailoverError(c, account, upstreamRequestID)
		}
		startsVisibleOutput := firstTokenMs == nil && openAIStreamDataStartsVisibleOutput(trimmedData, eventType)
		if startsVisibleOutput {
			markFirstOutputObserved(ctx)
			ms := int(time.Since(startTime).Milliseconds())
			firstTokenMs = &ms
		}
		s.parseSSEUsageBytes(dataBytes, usage)
		if tier := captureOpenAIUpstreamServiceTier(dataBytes); tier != nil {
			upstreamServiceTier = tier
		}
		if dataChanged {
			outputLines = replaceFrameDataLines(rawLines, string(dataBytes))
		}

		if !clientDisconnected && !suppressDownstream {
			if !clientOutputStarted && !lineStartsClientOutput {
				pendingLines = append(pendingLines, outputLines...)
				return nil
			}
			if !clientOutputStarted && len(pendingLines) > 0 {
				if !writePendingLines() {
					return nil
				}
			}
			if writeLines(outputLines) {
				clientOutputStarted = true
				flusher.Flush()
				if startsVisibleOutput {
					markFirstOutputFlushed(ctx)
				}
			}
		}
		return nil
	}

	var frameErr error
	for scanner.Scan() {
		line := scanner.Text()
		frameLines = append(frameLines, line)
		if frame, ok := frameParser.AddLine(line); ok {
			frameErr = processFrame(frame, frameLines)
			frameLines = frameLines[:0]
			if frameErr != nil {
				break
			}
		} else if line == "" {
			if !clientDisconnected && !suppressDownstream {
				if clientOutputStarted {
					if writeLines(frameLines) {
						flusher.Flush()
					}
				} else {
					pendingLines = append(pendingLines, frameLines...)
				}
			}
			frameLines = frameLines[:0]
		}
	}
	if frameErr != nil {
		return resultWithUsage(), frameErr
	}
	if scanner.Err() == nil {
		if frame, ok := frameParser.Finish(); ok {
			if err := processFrame(frame, frameLines); err != nil {
				return resultWithUsage(), err
			}
		} else if len(frameLines) > 0 && clientOutputStarted && !clientDisconnected && !suppressDownstream {
			if writeLines(frameLines) {
				flusher.Flush()
			}
		}
	}
	if err := scanner.Err(); err != nil {
		if sawTerminalEvent && !sawFailedEvent {
			return resultWithUsage(), nil
		}
		if sawFailedEvent {
			return resultWithUsage(), fmt.Errorf("upstream response failed: %s", failedMessage)
		}
		if errors.Is(err, context.Canceled) || errors.Is(err, context.DeadlineExceeded) {
			return resultWithUsage(), fmt.Errorf("stream usage incomplete: %w", err)
		}
		if errors.Is(err, bufio.ErrTooLong) {
			logger.LegacyPrintf("service.openai_gateway", "[OpenAI passthrough] SSE line too long: account=%d max_size=%d error=%v", account.ID, maxLineSize, err)
			return resultWithUsage(), err
		}
		if !openAIStreamClientOutputStarted(c, clientOutputStarted) {
			msg := "OpenAI stream disconnected before completion"
			if errText := strings.TrimSpace(err.Error()); errText != "" {
				msg += ": " + errText
			}
			return resultWithUsage(),
				s.newOpenAIStreamFailoverError(c, account, true, upstreamRequestID, nil, msg)
		}
		if clientDisconnected {
			return resultWithUsage(), fmt.Errorf("stream usage incomplete after disconnect: %w", err)
		}
		logger.LegacyPrintf("service.openai_gateway",
			"[OpenAI passthrough] 流读取异常中断: account=%d request_id=%s err=%v",
			account.ID,
			upstreamRequestID,
			err,
		)
		return resultWithUsage(), fmt.Errorf("stream read error: %w", err)
	}
	if sawFailedEvent {
		return resultWithUsage(), fmt.Errorf("upstream response failed: %s", failedMessage)
	}
	if !clientDisconnected && !sawDone && !sawTerminalEvent && ctx.Err() == nil {
		logger.FromContext(ctx).With(
			zap.String("component", "service.openai_gateway"),
			zap.Int64("account_id", account.ID),
			zap.String("upstream_request_id", upstreamRequestID),
		).Info("OpenAI passthrough 上游流在未收到 [DONE] 时结束，疑似断流")
		if !openAIStreamClientOutputStarted(c, clientOutputStarted) {
			return resultWithUsage(),
				s.newOpenAIStreamFailoverError(c, account, true, upstreamRequestID, nil, "OpenAI stream ended before a terminal event")
		}
		return resultWithUsage(), errors.New("stream usage incomplete: missing terminal event")
	}

	return resultWithUsage(), nil
}

func (s *OpenAIGatewayService) handleNonStreamingResponsePassthrough(
	ctx context.Context,
	resp *http.Response,
	c *gin.Context,
	account *Account,
	originalModel string,
	mappedModel string,
) (*openaiNonStreamingResultPassthrough, error) {
	body, err := ReadUpstreamResponseBody(resp.Body, s.cfg, c, openAITooLargeError)
	if err != nil {
		return nil, err
	}

	// 312 降智信号：非流式 body 里也可能携带降级 marker（少见，防御性检测）。
	if isOpenAICodexTurnStateRevokedResponse(resp.StatusCode, body) {
		s.invalidateOpenAICodexTurnState(account)
		s.scheduleOpenAICodexTurnStateRefresh(account)
	}

	// Detect SSE responses from upstream and convert to JSON.
	// Some upstreams (e.g. other sub2api instances) may return SSE even when
	// stream=false was requested. Without this conversion the client would
	// receive raw SSE text or a terminal event with empty output.
	if isEventStreamResponse(resp.Header) {
		return s.handlePassthroughSSEToJSON(resp, c, body, originalModel, mappedModel)
	}

	usage := &OpenAIUsage{}
	usageParsed := false
	if len(body) > 0 {
		if parsedUsage, ok := extractOpenAIUsageFromJSONBytes(body); ok {
			*usage = parsedUsage
			usageParsed = true
		}
	}
	if !usageParsed {
		// 兜底：尝试从 SSE 文本中解析 usage
		usage = s.parseSSEUsageFromBody(string(body))
	}

	writeOpenAIPassthroughResponseHeaders(c.Writer.Header(), resp.Header, s.responseHeaderFilter)

	contentType := resp.Header.Get("Content-Type")
	if contentType == "" {
		contentType = "application/json"
	}
	if originalModel != "" && mappedModel != "" && originalModel != mappedModel {
		body = s.replaceModelInResponseBody(body, mappedModel, originalModel)
	}
	body, err = restoreOpenAIResponsesNamespacePayload(c, body)
	if err != nil {
		return nil, fmt.Errorf("restore OpenAI passthrough namespace response: %w", err)
	}
	if !writeOpenAICompactSSEBridge(c, resp.StatusCode, body) {
		c.Data(resp.StatusCode, contentType, body)
	}
	return &openaiNonStreamingResultPassthrough{
		OpenAIUsage:      usage,
		usage:            usage,
		responseID:       extractOpenAIResponseIDFromJSONBytes(body),
		imageCount:       countOpenAIResponseImageOutputsFromJSONBytes(body),
		imageOutputSizes: collectOpenAIResponseImageOutputSizesFromJSONBytes(body),
		serviceTier:      extractOpenAIUpstreamServiceTier(body),
	}, nil
}

// handlePassthroughSSEToJSON converts an SSE response body into a JSON
// response for the passthrough path. It mirrors handleSSEToJSON while
// preserving passthrough payloads, except compact-only model remapping may
// rewrite model fields back to the original requested model.
func (s *OpenAIGatewayService) handlePassthroughSSEToJSON(resp *http.Response, c *gin.Context, body []byte, originalModel string, mappedModel string) (*openaiNonStreamingResultPassthrough, error) {
	bodyText := string(body)
	finalResponse, ok := extractCodexFinalResponse(bodyText)

	usage := &OpenAIUsage{}
	if ok {
		if parsedUsage, parsed := extractOpenAIUsageFromJSONBytes(finalResponse); parsed {
			*usage = parsedUsage
		}
		// When the terminal event has an empty output array, reconstruct
		// output from accumulated delta events so the client gets full content.
		if len(gjson.GetBytes(finalResponse, "output").Array()) == 0 {
			if outputJSON, reconstructed := reconstructResponseOutputFromSSE(bodyText); reconstructed {
				if patched, err := sjson.SetRawBytes(finalResponse, "output", outputJSON); err == nil {
					finalResponse = patched
				}
			}
		}
		finalResponse = supplementCompactionItemFromSSE(c, finalResponse, bodyText)
		body = finalResponse
		if originalModel != "" && mappedModel != "" && originalModel != mappedModel {
			body = s.replaceModelInResponseBody(body, mappedModel, originalModel)
		}
		// Correct tool calls in final response
		body = s.correctToolCallsInResponseBody(body)
		restoredBody, restoreErr := restoreOpenAIResponsesNamespacePayload(c, body)
		if restoreErr != nil {
			return nil, fmt.Errorf("restore OpenAI passthrough namespace response: %w", restoreErr)
		}
		body = restoredBody
	} else {
		terminalType, terminalPayload, terminalOK := extractOpenAISSETerminalEvent(bodyText)
		if terminalOK && terminalType == "response.failed" {
			msg := extractOpenAISSEErrorMessage(terminalPayload)
			if msg == "" {
				msg = "Upstream compact response failed"
			}
			return nil, s.writeOpenAINonStreamingProtocolError(resp, c, msg)
		}
		usage = s.parseSSEUsageFromBody(bodyText)
		if originalModel != "" && mappedModel != "" && originalModel != mappedModel {
			bodyText = s.replaceModelInSSEBody(bodyText, mappedModel, originalModel)
		}
		body = []byte(bodyText)
	}

	writeOpenAIPassthroughResponseHeaders(c.Writer.Header(), resp.Header, s.responseHeaderFilter)

	contentType := "application/json; charset=utf-8"
	if !ok {
		contentType = resp.Header.Get("Content-Type")
		if contentType == "" {
			contentType = "text/event-stream"
		}
	}
	if !writeOpenAICompactSSEBridge(c, resp.StatusCode, body) {
		c.Data(resp.StatusCode, contentType, body)
	}

	return &openaiNonStreamingResultPassthrough{
		OpenAIUsage:      usage,
		usage:            usage,
		responseID:       extractOpenAIResponseIDFromJSONBytes(body),
		imageCount:       countOpenAIImageOutputsFromSSEBody(bodyText),
		imageOutputSizes: collectOpenAIImageOutputSizesFromSSEBody(bodyText),
		serviceTier:      extractOpenAIUpstreamServiceTier(body),
	}, nil
}

func writeOpenAIPassthroughResponseHeaders(dst http.Header, src http.Header, filter *responseheaders.CompiledHeaderFilter) {
	if dst == nil || src == nil {
		return
	}
	if filter != nil {
		responseheaders.WriteFilteredHeaders(dst, src, filter)
	} else {
		// 兜底：尽量保留最基础的 content-type
		if v := strings.TrimSpace(src.Get("Content-Type")); v != "" {
			dst.Set("Content-Type", v)
		}
	}
	// 透传模式强制放行 x-codex-* 响应头（若上游返回）。
	// 注意：真实 http.Response.Header 的 key 一般会被 canonicalize；但为了兼容测试/自建响应，
	// 这里用 EqualFold 做一次大小写不敏感的查找。
	getCaseInsensitiveValues := func(h http.Header, want string) []string {
		if h == nil {
			return nil
		}
		for k, vals := range h {
			if strings.EqualFold(k, want) {
				return vals
			}
		}
		return nil
	}

	for _, rawKey := range []string{
		"x-codex-primary-used-percent",
		"x-codex-primary-reset-after-seconds",
		"x-codex-primary-window-minutes",
		"x-codex-secondary-used-percent",
		"x-codex-secondary-reset-after-seconds",
		"x-codex-secondary-window-minutes",
		"x-codex-primary-over-secondary-limit-percent",
	} {
		vals := getCaseInsensitiveValues(src, rawKey)
		if len(vals) == 0 {
			continue
		}
		key := http.CanonicalHeaderKey(rawKey)
		dst.Del(key)
		for _, v := range vals {
			dst.Add(key, v)
		}
	}
}
