//go:build unit

package service

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/Wei-Shaw/sub2api/internal/domain"
	"github.com/stretchr/testify/require"

	"github.com/gin-gonic/gin"
)

// newTestGinContext 返回一个可断言响应的 gin 上下文。
func newTestGinContext() (*gin.Context, *httptest.ResponseRecorder) {
	gin.SetMode(gin.TestMode)
	w := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(w)
	c.Request = httptest.NewRequest(http.MethodPost, "/", nil)
	return c, w
}

// 锁定标准 Gemini 原生协议转发（openspec: restore-gemini-native-supply）：
// 请求透传、x-goog-api-key 鉴权、usageMetadata 映射、错误透传、base_url 可配。

func newGeminiTestAccount(creds map[string]any) *Account {
	return &Account{
		ID:          2,
		Platform:    domain.PlatformGemini,
		Type:        domain.AccountTypeAPIKey,
		Credentials: creds,
	}
}

func TestGeminiBaseURLDefaultAndOverride(t *testing.T) {
	acc := newGeminiTestAccount(map[string]any{"api_key": "k"})
	require.Equal(t, "https://generativelanguage.googleapis.com", GeminiBaseURL(acc))

	acc2 := newGeminiTestAccount(map[string]any{"api_key": "k", "base_url": "https://o10.top/"})
	require.Equal(t, "https://o10.top", GeminiBaseURL(acc2), "尾部斜杠应被去掉")
}

func TestGeminiForward_NonStreaming(t *testing.T) {
	up := &stubHTTPUpstream{respond: typesafeJSONResponse(200, `{
		"candidates":[{"content":{"parts":[{"text":"Hello there!"}],"role":"model"},"finishReason":"STOP"}],
		"modelVersion":"gemini-4-argon",
		"usageMetadata":{"promptTokenCount":295,"candidatesTokenCount":9,"totalTokenCount":304}
	}`)}
	svc := NewGeminiGatewayService(up)
	c, w := newTestGinContext()

	acc := newGeminiTestAccount(map[string]any{"api_key": "sk-g", "base_url": "https://o10.top"})
	result, err := svc.Forward(context.Background(), c, GeminiForwardInput{
		Account: acc,
		Model:   "gemini-4-argon",
		Action:  "generateContent",
		Body:    []byte(`{"contents":[{"role":"user","parts":[{"text":"hi"}]}]}`),
	})
	require.NoError(t, err)

	require.Equal(t, "https://o10.top/v1beta/models/gemini-4-argon:generateContent", up.gotURL)
	require.Equal(t, "sk-g", up.gotHeader.Get("x-goog-api-key"))
	require.Equal(t, 295, result.InputTokens)
	require.Equal(t, 9, result.OutputTokens)
	require.Equal(t, "gemini-4-argon", result.Model)
	require.Equal(t, 200, w.Code)
	require.Contains(t, w.Body.String(), "Hello there!")
}

func TestGeminiForward_UpstreamErrorPassthrough(t *testing.T) {
	up := &stubHTTPUpstream{respond: typesafeJSONResponse(404,
		`{"error":{"code":404,"message":"model not found","status":"NOT_FOUND"}}`)}
	svc := NewGeminiGatewayService(up)
	c, w := newTestGinContext()

	result, err := svc.Forward(context.Background(), c, GeminiForwardInput{
		Account: newGeminiTestAccount(map[string]any{"api_key": "k"}),
		Model:   "nope",
		Action:  "generateContent",
		Body:    []byte(`{}`),
	})
	require.NoError(t, err, "上游 4xx 不是传输错误")
	require.Equal(t, 404, result.StatusCode)
	require.Equal(t, 404, w.Code)
	require.Contains(t, w.Body.String(), "model not found")
	require.Zero(t, result.InputTokens, "错误响应不解析 usage")
}

func TestGeminiForward_MissingAPIKey(t *testing.T) {
	svc := NewGeminiGatewayService(&stubHTTPUpstream{})
	c, _ := newTestGinContext()
	_, err := svc.Forward(context.Background(), c, GeminiForwardInput{
		Account: newGeminiTestAccount(map[string]any{}),
		Model:   "m", Action: "generateContent", Body: []byte(`{}`),
	})
	require.Error(t, err)
	require.Contains(t, err.Error(), "no api_key")
}

func TestGeminiForward_StreamUsageExtraction(t *testing.T) {
	// 流式：两个 SSE 帧，最后一帧带 usageMetadata。
	stream := strings.Join([]string{
		`data: {"candidates":[{"content":{"parts":[{"text":"Hel"}]}}]}`,
		``,
		`data: {"candidates":[{"content":{"parts":[{"text":"lo"}]},"finishReason":"STOP"}],"usageMetadata":{"promptTokenCount":12,"candidatesTokenCount":3}}`,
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

	result, err := svc.Forward(context.Background(), c, GeminiForwardInput{
		Account: newGeminiTestAccount(map[string]any{"api_key": "k"}),
		Model:   "gemini-4-argon",
		Action:  "streamGenerateContent",
		Body:    []byte(`{}`),
		Stream:  true,
	})
	require.NoError(t, err)
	require.Equal(t, 12, result.InputTokens)
	require.Equal(t, 3, result.OutputTokens)
	require.Contains(t, w.Body.String(), "data:", "SSE 帧必须原样透传")
}

func TestGeminiListModels(t *testing.T) {
	up := &stubHTTPUpstream{respond: typesafeJSONResponse(200,
		`{"models":[{"name":"models/gemini-4-argon"},{"name":"models/gemini-4-argon-high"}]}`)}
	svc := NewGeminiGatewayService(up)

	body, status, err := svc.ListModels(context.Background(), newGeminiTestAccount(map[string]any{
		"api_key": "k", "base_url": "https://o10.top",
	}))
	require.NoError(t, err)
	require.Equal(t, 200, status)
	require.Equal(t, "https://o10.top/v1beta/models", up.gotURL)

	var parsed struct {
		Models []struct {
			Name string `json:"name"`
		} `json:"models"`
	}
	require.NoError(t, json.Unmarshal(body, &parsed))
	require.Len(t, parsed.Models, 2)
}
