package service

import (
	"bytes"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/Wei-Shaw/sub2api/internal/config"
	"github.com/Wei-Shaw/sub2api/internal/domain"
	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/require"
)

// opencode.ai 的推理请求必须带 x-opencode-session，且 UA 必须是 opencode 客户端形态
// （否则被 Cloudflare 1010 拦成 403，还会被误判成账号凭据故障）。
//
// 这些规则此前只挂在 OAuth 分支里，而 deepseek 账号是 openai + apikey +
// base_url=https://opencode.ai/inference/go —— 结果 apikey 路径从未注入过 session 头，
// 上游直接 400 MissingSessionID。以下测试按真实构建函数断言，避免以后再漏。

func openCodeAPIKeyAccount(baseURL string) *Account {
	return &Account{
		ID:       153,
		Name:     "opencode",
		Platform: PlatformOpenAI,
		Type:     AccountTypeAPIKey,
		Status:   StatusActive,
		Credentials: map[string]any{
			"api_key":  "sk-opencode-test",
			"base_url": baseURL,
		},
	}
}

func newOpenCodeBuildContext(t *testing.T, body string) *gin.Context {
	t.Helper()
	gin.SetMode(gin.TestMode)
	rec := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(rec)
	c.Request = httptest.NewRequest(http.MethodPost, "/responses", bytes.NewReader([]byte(body)))
	c.Request.Header.Set("Content-Type", "application/json")
	return c
}

func openCodeTestGatewayService() *OpenAIGatewayService {
	return &OpenAIGatewayService{cfg: &config.Config{
		Security: config.SecurityConfig{
			URLAllowlist: config.URLAllowlistConfig{Enabled: false},
		},
	}}
}

// /responses 主路径（buildUpstreamRequest）—— deepseek 走的就是这条。
func TestBuildUpstreamRequestAPIKeyOpenCodeGetsSessionHeader(t *testing.T) {
	c := newOpenCodeBuildContext(t, `{"model":"deepseek-v4.1-flash","prompt_cache_key":"sess-abc"}`)
	account := openCodeAPIKeyAccount("https://opencode.ai/inference/go")
	svc := openCodeTestGatewayService()

	req, err := svc.buildUpstreamRequest(c.Request.Context(), c, account, []byte(`{"model":"deepseek-v4.1-flash","prompt_cache_key":"sess-abc"}`), "sk-opencode-test", true, "sess-abc", false)
	require.NoError(t, err)
	require.Equal(t, "https://opencode.ai/inference/go/openai/v1/responses", req.URL.String())

	require.NotEmpty(t, req.Header.Get(openCodeSessionHeader),
		"apikey 账号打 opencode 官方主机也必须带 x-opencode-session")
	require.Equal(t, openCodeUpstreamUserAgent, req.Header.Get("user-agent"),
		"UA 必须是 opencode 客户端形态，否则 Cloudflare 1010 拦成 403")
}

// /responses 透传路径（buildUpstreamRequestOpenAIPassthrough）。
func TestBuildUpstreamRequestOpenAIPassthroughAPIKeyOpenCodeGetsSessionHeader(t *testing.T) {
	c := newOpenCodeBuildContext(t, `{"model":"deepseek-v4.1-flash","prompt_cache_key":"sess-pass"}`)
	account := openCodeAPIKeyAccount("https://opencode.ai/inference/go")
	svc := openCodeTestGatewayService()

	req, err := svc.buildUpstreamRequestOpenAIPassthrough(c.Request.Context(), c, account, []byte(`{"model":"deepseek-v4.1-flash","prompt_cache_key":"sess-pass"}`), "sk-opencode-test")
	require.NoError(t, err)
	require.Equal(t, "https://opencode.ai/inference/go/openai/v1/responses", req.URL.String())
	require.NotEmpty(t, req.Header.Get(openCodeSessionHeader))
	require.Equal(t, openCodeUpstreamUserAgent, req.Header.Get("user-agent"))
}

// headerValueFold 按大小写不敏感读取头值。
// ApplyHeaderOverrides 按 headerOverrideWireCasing 写入（默认保留小写 key），
// 而 http.Header.Get 会先把查询键规范成 CanonicalMIMEHeaderKey，查不到小写 key。
func headerValueFold(h http.Header, name string) string {
	for k, v := range h {
		if strings.EqualFold(k, name) && len(v) > 0 {
			return v[0]
		}
	}
	return ""
}

// ccRecordingUpstream 记录 Do 调用（openCodeTestUpstream 只记录 DoWithTLS）。
type ccRecordingUpstream struct {
	requests []*http.Request
	resp     *http.Response
}

func (u *ccRecordingUpstream) Do(req *http.Request, _ string, _ int64, _ int) (*http.Response, error) {
	u.requests = append(u.requests, req)
	return u.resp, nil
}

func (u *ccRecordingUpstream) DoWithTLS(req *http.Request, _ string, _ int64, _ int, _ *domain.TLSFingerprintRuntimeProfile) (*http.Response, error) {
	u.requests = append(u.requests, req)
	return u.resp, nil
}

// /chat/completions 路径（sendCCUpstreamRequest）—— 此前完全没有注入。
func TestSendCCUpstreamRequestAPIKeyOpenCodeGetsSessionHeader(t *testing.T) {
	gin.SetMode(gin.TestMode)
	rec := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(rec)
	c.Request = httptest.NewRequest(http.MethodPost, "/v1/chat/completions", bytes.NewReader([]byte(`{}`)))
	c.Request.Header.Set("Content-Type", "application/json")

	account := openCodeAPIKeyAccount("https://opencode.ai/inference/go")
	upstream := &ccRecordingUpstream{resp: &http.Response{StatusCode: 200, Header: http.Header{}, Body: http.NoBody}}
	svc := &OpenAIGatewayService{
		cfg:          &config.Config{Security: config.SecurityConfig{URLAllowlist: config.URLAllowlistConfig{Enabled: false}}},
		httpUpstream: upstream,
	}

	_, err := svc.sendCCUpstreamRequest(c.Request.Context(), c, account, "https://opencode.ai/inference/go/openai/v1/chat/completions", []byte(`{"model":"deepseek-v4.1-flash"}`), false, "sk-opencode-test", "", "")
	require.NoError(t, err)
	require.NotEmpty(t, upstream.requests)
	sent := upstream.requests[0]
	require.NotEmpty(t, sent.Header.Get(openCodeSessionHeader),
		"chat/completions 路径同样必须带 x-opencode-session")
	require.Equal(t, openCodeUpstreamUserAgent, sent.Header.Get("user-agent"))
}

// 非 opencode 主机：api-key 账号不得被塞入会话头，也不得改写 UA。
func TestBuildUpstreamRequestAPIKeyOtherHostDoesNotGetOpenCodeHeaders(t *testing.T) {
	c := newOpenCodeBuildContext(t, `{"model":"deepseek-v4.1-flash"}`)
	account := openCodeAPIKeyAccount("https://relay.example.com/v1")
	svc := openCodeTestGatewayService()

	req, err := svc.buildUpstreamRequest(c.Request.Context(), c, account, []byte(`{"model":"deepseek-v4.1-flash"}`), "sk-test", true, "", false)
	require.NoError(t, err)
	require.Empty(t, req.Header.Get(openCodeSessionHeader),
		"非官方 opencode 主机不得带 opencode 会话头")
	require.NotEqual(t, openCodeUpstreamUserAgent, req.Header.Get("user-agent"))
}

// 显式配置的 header_overrides 仍然生效（139 那种手工绕过方案应继续可用）。
func TestBuildUpstreamRequestOpenCodeHeaderOverridesStillApply(t *testing.T) {
	c := newOpenCodeBuildContext(t, `{"model":"deepseek-v4.1-flash"}`)
	account := openCodeAPIKeyAccount("https://opencode.ai/inference/go")
	account.Credentials["header_overrides"] = map[string]any{
		"user-agent":         "opencode/1.0.0",
		"x-opencode-session": "sub2api-oc-anthropic",
	}
	account.Credentials["header_override_enabled"] = true
	svc := openCodeTestGatewayService()

	req, err := svc.buildUpstreamRequest(c.Request.Context(), c, account, []byte(`{"model":"deepseek-v4.1-flash"}`), "sk-test", true, "", false)
	require.NoError(t, err)
	require.Equal(t, "sub2api-oc-anthropic", headerValueFold(req.Header, openCodeSessionHeader))
}

// OpenCode Go 的 GPT 模型走 Responses 原生路径。客户端会话头 x-session-id
// 不在 openaiAllowedHeaders 白名单里，出站 req.Header 看不到；此前种子为空
// → 每个请求随机 UUID → prompt cache 每轮换桶（2026-12-15 线上事故）。
// 回归：同一对话两轮必须发同一个 x-opencode-session。
func TestForwardOpenCodeResponsesPathKeepsSessionStableAcrossTurns(t *testing.T) {
	gin.SetMode(gin.TestMode)

	account := openCodeAPIKeyAccount("https://opencode.ai/inference/go")
	svc := &OpenAIGatewayService{
		cfg: &config.Config{Security: config.SecurityConfig{
			URLAllowlist: config.URLAllowlistConfig{Enabled: false, AllowInsecureHTTP: true},
		}},
	}

	makeResp := func() *http.Response {
		return &http.Response{
			StatusCode: http.StatusOK,
			Header:     http.Header{"Content-Type": []string{"application/json"}, "x-request-id": []string{"rid_oc"}},
			Body: io.NopCloser(strings.NewReader(
				`{"id":"resp_oc","object":"response","model":"gpt-5.6-luna","status":"completed","output":[{"type":"message","role":"assistant","content":[{"type":"output_text","text":"ok"}],"status":"completed"}],"usage":{"input_tokens":3,"output_tokens":2,"total_tokens":5}}`,
			)),
		}
	}

	runTurn := func(upstream *httpUpstreamRecorder, body string, sessionHeader string) {
		t.Helper()
		upstream.resp = makeResp()
		rec := httptest.NewRecorder()
		c, _ := gin.CreateTestContext(rec)
		c.Request = httptest.NewRequest(http.MethodPost, "/v1/responses", bytes.NewReader([]byte(body)))
		c.Request.Header.Set("Content-Type", "application/json")
		if sessionHeader != "" {
			c.Request.Header.Set("x-session-id", sessionHeader)
		}
		_, err := svc.Forward(httptest.NewRequest(http.MethodPost, "/v1/responses", bytes.NewReader([]byte(body))).Context(), c, account, []byte(body))
		require.NoError(t, err)
	}

	// 带 ZCode 会话头：两轮同一会话，x-opencode-session 必须一致。
	upstream := &httpUpstreamRecorder{}
	svc.httpUpstream = upstream
	runTurn(upstream, `{"model":"gpt-5.6-luna","input":"hello","stream":false}`, "sess_zcode_conv_1")
	runTurn(upstream, `{"model":"gpt-5.6-luna","input":[{"role":"user","content":"hello"},{"role":"assistant","content":"ok"},{"role":"user","content":"next"}],"stream":false}`, "sess_zcode_conv_1")
	require.Len(t, upstream.requests, 2)
	firstSession := headerValueFold(upstream.requests[0].Header, openCodeSessionHeader)
	secondSession := headerValueFold(upstream.requests[1].Header, openCodeSessionHeader)
	require.NotEmpty(t, firstSession)
	require.Equal(t, "sess_zcode_conv_1", firstSession, "ZCode x-session-id 应作为上游会话标识")
	require.Equal(t, firstSession, secondSession, "同一会话两轮必须复用同一个 x-opencode-session")
	require.Equal(t, "https://opencode.ai/inference/go/openai/v1/responses", upstream.requests[0].URL.String())
	require.Equal(t, openCodeUpstreamUserAgent, headerValueFold(upstream.requests[0].Header, "user-agent"))

	// 没有显式会话头时，靠请求内容派生稳定种子，也不能退化成随机 UUID。
	upstreamNoHeader := &httpUpstreamRecorder{}
	svc.httpUpstream = upstreamNoHeader
	runTurn(upstreamNoHeader, `{"model":"gpt-5.6-luna","input":[{"role":"user","content":"same conversation"}],"stream":false}`, "")
	runTurn(upstreamNoHeader, `{"model":"gpt-5.6-luna","input":[{"role":"user","content":"same conversation"},{"role":"assistant","content":"ok"},{"role":"user","content":"follow up"}],"stream":false}`, "")
	require.Len(t, upstreamNoHeader.requests, 2)
	s1 := headerValueFold(upstreamNoHeader.requests[0].Header, openCodeSessionHeader)
	s2 := headerValueFold(upstreamNoHeader.requests[1].Header, openCodeSessionHeader)
	require.NotEmpty(t, s1)
	require.Equal(t, s1, s2, "无会话头时内容种子也必须跨轮稳定")
	require.NotEqual(t, firstSession, s1)
}
