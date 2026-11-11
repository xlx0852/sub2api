//go:build unit

package service

import (
	"context"
	"io"
	"net/http"
	"strings"
	"testing"

	"github.com/Wei-Shaw/sub2api/internal/domain"
	"github.com/stretchr/testify/require"
)

// 锁定 gemini 供给的 OpenAI 兼容路径（供 ZCode 等只会说 chat/completions 的客户端）：
// 请求体转 Gemini、响应转回 OpenAI、流式逐帧转换、上游错误翻译。

func newGeminiCCTestAccount(creds map[string]any) *Account {
	return &Account{
		ID:          9,
		Platform:    domain.PlatformGemini,
		Type:        domain.AccountTypeAPIKey,
		Credentials: creds,
	}
}

func TestGeminiForwardAsChatCompletions_NonStreaming(t *testing.T) {
	up := &stubHTTPUpstream{respond: typesafeJSONResponse(200, `{
		"candidates":[{"content":{"role":"model","parts":[{"text":"Hello!"}]},"finishReason":"STOP"}],
		"usageMetadata":{"promptTokenCount":18,"candidatesTokenCount":4,"totalTokenCount":22},
		"modelVersion":"gemini-4-argon"
	}`)}
	svc := NewGeminiGatewayService(up)
	c, w := newTestGinContext()

	result, err := svc.ForwardAsChatCompletions(context.Background(), c,
		newGeminiCCTestAccount(map[string]any{"api_key": "k", "base_url": "https://o10.top"}),
		"gemini-4-argon", []byte(`{"messages":[{"role":"user","content":"hi"}]}`), false)
	require.NoError(t, err)

	// 请求被转换成 Gemini 原生形态，命中 generateContent（非流式）。
	require.Equal(t, "https://o10.top/v1beta/models/gemini-4-argon:generateContent", up.gotURL)
	require.Equal(t, "k", up.gotHeader.Get("x-goog-api-key"))
	require.Contains(t, string(up.gotBody), `"contents"`, "请求体必须是 Gemini 形态")
	require.Contains(t, string(up.gotBody), `"text":"hi"`)

	require.Equal(t, 18, result.InputTokens)
	require.Equal(t, 4, result.OutputTokens)
	require.Equal(t, 200, w.Code)
	require.Contains(t, w.Body.String(), `"object":"chat.completion"`)
	require.Contains(t, w.Body.String(), `"content":"Hello!"`)
}

func TestGeminiForwardAsChatCompletions_Streaming(t *testing.T) {
	stream := strings.Join([]string{
		`data: {"candidates":[{"content":{"role":"model","parts":[{"text":"Hel"}]}}]}`,
		``,
		`data: {"candidates":[{"content":{"role":"model","parts":[{"text":"lo"}]},"finishReason":"STOP"}],"usageMetadata":{"promptTokenCount":11,"candidatesTokenCount":2,"totalTokenCount":13}}`,
		``,
	}, "\n")
	up := &stubHTTPUpstream{respond: func() (*http.Response, error) {
		return &http.Response{
			StatusCode: 200,
			Body:       io.NopCloser(strings.NewReader(stream)),
			Header:     http.Header{"Content-Type": []string{"text/event-stream"}},
		}, nil
	}}
	svc := NewGeminiGatewayService(up)
	c, w := newTestGinContext()

	result, err := svc.ForwardAsChatCompletions(context.Background(), c,
		newGeminiCCTestAccount(map[string]any{"api_key": "k"}),
		"gemini-4-argon", []byte(`{"messages":[{"role":"user","content":"hi"}]}`), true)
	require.NoError(t, err)

	// 流式必须带 alt=sse，否则上游返回 JSON 数组。
	require.Contains(t, up.gotURL, ":streamGenerateContent")
	require.Contains(t, up.gotURL, "alt=sse")

	out := w.Body.String()
	require.Contains(t, out, `"object":"chat.completion.chunk"`)
	require.Contains(t, out, `"role":"assistant"`, "首帧必须带 role")
	require.Contains(t, out, `"content":"Hel"`)
	require.Contains(t, out, `"content":"lo"`)
	require.Contains(t, out, `"finish_reason":"stop"`)
	require.Contains(t, out, "data: [DONE]", "必须用 OpenAI 的 [DONE] 收尾")

	require.Equal(t, 11, result.InputTokens)
	require.Equal(t, 2, result.OutputTokens)
}

func TestGeminiForwardAsChatCompletions_UpstreamErrorTranslated(t *testing.T) {
	up := &stubHTTPUpstream{respond: typesafeJSONResponse(400,
		`{"error":{"code":400,"message":"API key not valid","status":"INVALID_ARGUMENT"}}`)}
	svc := NewGeminiGatewayService(up)
	c, w := newTestGinContext()

	result, err := svc.ForwardAsChatCompletions(context.Background(), c,
		newGeminiCCTestAccount(map[string]any{"api_key": "k"}),
		"m", []byte(`{"messages":[{"role":"user","content":"hi"}]}`), false)
	require.NoError(t, err, "上游 4xx 不是传输错误")

	require.Equal(t, 400, result.StatusCode)
	require.Equal(t, 400, w.Code)
	// 错误形状必须是 OpenAI 风格，不能把 Google 格式漏给客户端。
	require.Contains(t, w.Body.String(), `"error"`)
	require.Contains(t, w.Body.String(), "API key not valid")
	require.Contains(t, w.Body.String(), "invalid_argument")
	require.Zero(t, result.InputTokens, "错误响应不解析 usage")
}

func TestGeminiForwardAsChatCompletions_InvalidRequestRejectedLocally(t *testing.T) {
	up := &stubHTTPUpstream{}
	svc := NewGeminiGatewayService(up)
	c, _ := newTestGinContext()

	_, err := svc.ForwardAsChatCompletions(context.Background(), c,
		newGeminiCCTestAccount(map[string]any{"api_key": "k"}),
		"m", []byte(`{"messages":[]}`), false)
	require.Error(t, err, "空 messages 必须本地拒绝，不打上游")
	require.Empty(t, up.gotURL, "不应发出上游请求")
}

func TestGeminiForwardAsChatCompletions_MissingAPIKey(t *testing.T) {
	svc := NewGeminiGatewayService(&stubHTTPUpstream{})
	c, _ := newTestGinContext()

	_, err := svc.ForwardAsChatCompletions(context.Background(), c,
		newGeminiCCTestAccount(map[string]any{}),
		"m", []byte(`{"messages":[{"role":"user","content":"hi"}]}`), false)
	require.Error(t, err)
	require.Contains(t, err.Error(), "no api_key")
}

// 账号级模型映射必须作用到上游 URL（converter 只读 messages，不看 body 的 model）。
func TestGeminiForwardAsChatCompletions_AccountMappingRewritesURL(t *testing.T) {
	up := &stubHTTPUpstream{respond: typesafeJSONResponse(200, `{
		"candidates":[{"content":{"role":"model","parts":[{"text":"ok"}]},"finishReason":"STOP"}],
		"usageMetadata":{"promptTokenCount":5,"candidatesTokenCount":1},
		"modelVersion":"gemini-4-argon-high"
	}`)}
	svc := NewGeminiGatewayService(up)
	c, _ := newTestGinContext()

	acc := newGeminiCCTestAccount(map[string]any{
		"api_key":       "k",
		"model_mapping": map[string]any{"gemini-4-argon": "gemini-4-argon-high"},
	})
	_, err := svc.ForwardAsChatCompletions(context.Background(), c, acc,
		"gemini-4-argon", []byte(`{"messages":[{"role":"user","content":"hi"}]}`), false)
	require.NoError(t, err)
	require.Equal(t, "https://generativelanguage.googleapis.com/v1beta/models/gemini-4-argon-high:generateContent", up.gotURL)
}
