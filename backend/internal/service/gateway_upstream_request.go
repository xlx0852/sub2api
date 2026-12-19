package service

import (
	"bytes"
	"context"
	"net/http"
	"net/url"
	"strings"

	"github.com/Wei-Shaw/sub2api/internal/pkg/claude"
	"github.com/Wei-Shaw/sub2api/internal/util/logredact"
	"github.com/tidwall/gjson"

	"github.com/gin-gonic/gin"
)

func (s *GatewayService) buildUpstreamRequest(ctx context.Context, c *gin.Context, account *Account, body []byte, token, tokenType, modelID string, reqStream bool) (*http.Request, []byte, error) {
	if account.Type == AccountTypeServiceAccount {
		return nil, nil, ErrRetiredVertexServiceAccount
	}

	// 确定目标URL
	targetURL := claudeAPIURL
	if account.Type == AccountTypeAPIKey {
		baseURL := account.GetBaseURL()
		if baseURL != "" {
			validatedURL, err := s.validateUpstreamBaseURL(baseURL)
			if err != nil {
				return nil, nil, err
			}
			targetURL = validatedURL + "/v1/messages?beta=true"
		}
	}

	clientHeaders := http.Header{}
	if c != nil && c.Request != nil {
		clientHeaders = c.Request.Header
	}

	// === 计算最终 anthropic-beta header（先于 body sanitize）===
	// Beta 策略机制已整体下线：客户端 anthropic-beta 原样透传，仅保留
	// claude.DroppedBetas（当前为空）静态丢弃口径与能力维度 body sanitize。
	effectiveDropSet := mergeDropSets()
	finalBetaHeader, finalBetaShouldSet := s.computeFinalAnthropicBeta(
		tokenType, clientHeaders, effectiveDropSet,
	)

	// 能力维度 body sanitize：与最终 anthropic-beta header 对称
	if sanitized, changed := sanitizeAnthropicBodyForBetaTokens(body, finalBetaHeader); changed {
		body = sanitized
	}

	req, err := http.NewRequestWithContext(ctx, "POST", targetURL, bytes.NewReader(body))
	if err != nil {
		return nil, nil, err
	}

	// 设置认证头（保持原始大小写）
	setAnthropicAPIKeyAuthHeader(req.Header, account, token)

	// 白名单透传 headers
	for key, values := range clientHeaders {
		lowerKey := strings.ToLower(key)
		if allowedHeaders[lowerKey] {
			for _, v := range values {
				req.Header.Add(key, v)
			}
		}
	}

	// 确保必要的headers存在（保持原始大小写）
	if req.Header.Get("content-type") == "" {
		req.Header.Set("content-type", "application/json")
	}
	if req.Header.Get("anthropic-version") == "" {
		req.Header.Set("anthropic-version", "2023-06-01")
	}

	// 写入最终 anthropic-beta header
	// 注：透传分支白名单可能写入了客户端 anthropic-beta，无条件 Del 一次再按 finalBeta
	// 决定是否 set，确保 dropSet 过滤后的结果一定覆盖客户端原始值。
	req.Header.Del("anthropic-beta")
	if finalBetaShouldSet {
		req.Header.Set("anthropic-beta", finalBetaHeader)
	}

	// 同步 X-Claude-Code-Session-Id 头：取 body 中已处理的 metadata.user_id 的 session_id 覆盖
	if sessionHeader := req.Header.Get("X-Claude-Code-Session-Id"); sessionHeader != "" {
		if uid := gjson.GetBytes(body, "metadata.user_id").String(); uid != "" {
			if parsed := ParseMetadataUserID(uid); parsed != nil {
				req.Header.Set("X-Claude-Code-Session-Id", parsed.SessionID)
			}
		}
	}

	// Mirasim relay 账号：改成 relay 鉴权（ticket + 签名密封头）。非 mirasim 账号 no-op。
	// 必须在此处调用：用最终 body 完成签名。
	if err := s.applyMirasimRelayAuth(ctx, account, req, body); err != nil {
		return nil, nil, err
	}

	// === DEBUG: 打印上游转发请求（headers + body 摘要），与 CLIENT_ORIGINAL 对比 ===
	s.debugLogGatewaySnapshot("UPSTREAM_FORWARD", req.Header, body, map[string]string{
		"url":        req.URL.String(),
		"token_type": tokenType,
	})

	return req, body, nil
}

func (s *GatewayService) computeFinalAnthropicBeta(
	tokenType string,
	clientHeaders http.Header,
	effectiveDropSet map[string]struct{},
) (string, bool) {
	clientBeta := ""
	if clientHeaders != nil {
		clientBeta = clientHeaders.Get("anthropic-beta")
	}
	if clientBeta == "" {
		return "", false
	}
	return stripBetaTokensWithSet(clientBeta, effectiveDropSet), true
}

func (s *GatewayService) computeFinalCountTokensAnthropicBeta(
	tokenType string,
	clientHeaders http.Header,
	effectiveDropSet map[string]struct{},
) (string, bool) {
	clientBeta := ""
	if clientHeaders != nil {
		clientBeta = clientHeaders.Get("anthropic-beta")
	}
	if clientBeta == "" {
		return "", false
	}
	return stripBetaTokensWithSet(clientBeta, effectiveDropSet), true
}

// stripBetaTokens removes the given beta tokens from a comma-separated header value.
func stripBetaTokens(header string, tokens []string) string {
	if header == "" || len(tokens) == 0 {
		return header
	}
	return stripBetaTokensWithSet(header, buildBetaTokenSet(tokens))
}

func stripBetaTokensWithSet(header string, drop map[string]struct{}) string {
	if header == "" || len(drop) == 0 {
		return header
	}
	parts := strings.Split(header, ",")
	out := make([]string, 0, len(parts))
	for _, p := range parts {
		p = strings.TrimSpace(p)
		if p == "" {
			continue
		}
		if _, ok := drop[p]; ok {
			continue
		}
		out = append(out, p)
	}
	if len(out) == len(parts) {
		return header // no change, avoid allocation
	}
	return strings.Join(out, ",")
}

// mergeDropSets 合并静态 DroppedBetas 集合与额外 token（策略过滤下线后仅静态口径；保留签名供 count_tokens 复用）。
func mergeDropSets(extra ...string) map[string]struct{} {
	if len(extra) == 0 {
		return defaultDroppedBetasSet
	}
	m := make(map[string]struct{}, len(defaultDroppedBetasSet)+len(extra))
	for t := range defaultDroppedBetasSet {
		m[t] = struct{}{}
	}
	for _, tok := range extra {
		m[tok] = struct{}{}
	}
	return m
}

// droppedBetaSet returns claude.DroppedBetas as a set, with optional extra tokens.
func droppedBetaSet(extra ...string) map[string]struct{} {
	m := make(map[string]struct{}, len(defaultDroppedBetasSet)+len(extra))
	for t := range defaultDroppedBetasSet {
		m[t] = struct{}{}
	}
	for _, t := range extra {
		m[t] = struct{}{}
	}
	return m
}

// containsBetaToken checks if a comma-separated header value contains the given token.
func containsBetaToken(header, token string) bool {
	if header == "" || token == "" {
		return false
	}
	for _, p := range strings.Split(header, ",") {
		if strings.TrimSpace(p) == token {
			return true
		}
	}
	return false
}

func buildBetaTokenSet(tokens []string) map[string]struct{} {
	m := make(map[string]struct{}, len(tokens))
	for _, t := range tokens {
		if t == "" {
			continue
		}
		m[t] = struct{}{}
	}
	return m
}

var defaultDroppedBetasSet = buildBetaTokenSet(claude.DroppedBetas)

func truncateForLog(b []byte, maxBytes int) string {
	return redactUpstreamErrorDetail(b, maxBytes)
}

func redactUpstreamErrorDetail(body []byte, maxBytes int) string {
	return redactAndTruncateUpstreamDetail(string(body), maxBytes)
}

func redactAndTruncateUpstreamDetail(s string, maxBytes int) string {
	if maxBytes <= 0 {
		maxBytes = 2048
	}
	if s == "" {
		return ""
	}
	redacted := logredact.RedactText(s, "authorization", "api_key", "token")
	if len(redacted) > maxBytes {
		redacted = redacted[:maxBytes]
	}
	redacted = strings.ReplaceAll(redacted, "\n", "\\n")
	redacted = strings.ReplaceAll(redacted, "\r", "\\r")
	return redacted
}

// buildCustomRelayURL 构建自定义中继转发 URL
// 在 path 后附加 beta=true 和可选的 proxy 查询参数
func (s *GatewayService) buildCustomRelayURL(baseURL, path string, account *Account) string {
	u := strings.TrimRight(baseURL, "/") + path + "?beta=true"
	if account.ProxyID != nil && account.Proxy != nil {
		proxyURL := account.Proxy.URL()
		if proxyURL != "" {
			u += "&proxy=" + url.QueryEscape(proxyURL)
		}
	}
	return u
}

func (s *GatewayService) validateUpstreamBaseURL(raw string) (string, error) {
	return validateUpstreamBaseURLWithConfig(s.cfg, raw)
}
