//go:build unit

package service

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"strings"
	"testing"

	"github.com/Wei-Shaw/sub2api/internal/domain"
	"github.com/stretchr/testify/require"
)

// 锁定第三方兼容网关的接入能力（openspec: add-typesafe-jev-platform）：
// base_url / systemone_path / models_path 均可由账号 credentials 覆盖，
// 鉴权固定 Bearer，usage 字段名固定 input_tokens/output_tokens。

func newTypesafeTestAccount(creds map[string]any) *Account {
	acc := &Account{
		ID:       1,
		Platform: domain.PlatformTypesafe,
		Type:     domain.AccountTypeAPIKey,
	}
	acc.Credentials = creds
	return acc
}

func TestTypesafeBaseURLOfficialDefault(t *testing.T) {
	acc := newTypesafeTestAccount(map[string]any{"api_key": "k"})
	require.Equal(t, "https://api.typesafe.ai", TypesafeBaseURL(acc))
}

func TestTypesafeBaseURLOverride(t *testing.T) {
	acc := newTypesafeTestAccount(map[string]any{
		"api_key":  "k",
		"base_url": "https://api.b.ai/",
	})
	require.Equal(t, "https://api.b.ai", TypesafeBaseURL(acc), "尾部斜杠应被去掉")
}

func TestTypesafeSystemOnePathDefault(t *testing.T) {
	acc := newTypesafeTestAccount(map[string]any{"api_key": "k"})
	require.Equal(t, "/v1/systemone", TypesafeSystemOnePath(acc))
}

func TestTypesafeSystemOnePathOverride(t *testing.T) {
	acc := newTypesafeTestAccount(map[string]any{
		"api_key":        "k",
		"systemone_path": "/v1/decisions",
	})
	require.Equal(t, "/v1/decisions", TypesafeSystemOnePath(acc))

	// 缺前导斜杠时自动补齐，避免拼出 https://hostv1/decisions。
	acc2 := newTypesafeTestAccount(map[string]any{
		"api_key":        "k",
		"systemone_path": "v1/decisions",
	})
	require.Equal(t, "/v1/decisions", TypesafeSystemOnePath(acc2))
}

func TestTypesafeModelsPathOverride(t *testing.T) {
	acc := newTypesafeTestAccount(map[string]any{
		"api_key":    "k",
		"models_path": "/custom/models",
	})
	require.Equal(t, "/custom/models", TypesafeModelsPath(acc))

	acc2 := newTypesafeTestAccount(map[string]any{"api_key": "k"})
	require.Equal(t, "/v1/models", TypesafeModelsPath(acc2))
}

// stubHTTPUpstream 记录请求并返回预置响应，用于验证转发契约。
type stubHTTPUpstream struct {
	gotURL    string
	gotAuth   string
	gotBody   []byte
	gotHeader http.Header
	respond   func() (*http.Response, error)
}

func (s *stubHTTPUpstream) Do(req *http.Request, _ string, _ int64, _ int) (*http.Response, error) {
	s.gotURL = req.URL.String()
	s.gotAuth = req.Header.Get("Authorization")
	s.gotHeader = req.Header.Clone()
	if req.Body != nil {
		s.gotBody, _ = io.ReadAll(req.Body)
	}
	return s.respond()
}

func (s *stubHTTPUpstream) DoWithTLS(req *http.Request, proxyURL string, accountID int64, concurrency int, _ *domain.TLSFingerprintRuntimeProfile) (*http.Response, error) {
	return s.Do(req, proxyURL, accountID, concurrency)
}

func typesafeJSONResponse(status int, body string) func() (*http.Response, error) {
	return func() (*http.Response, error) {
		return &http.Response{
			StatusCode: status,
			Body:       io.NopCloser(strings.NewReader(body)),
			Header:     http.Header{},
		}, nil
	}
}

func TestForwardSystemOne_UsesConfiguredPathAndAuth(t *testing.T) {
	up := &stubHTTPUpstream{respond: typesafeJSONResponse(200,
		`{"model":"jev-1.14.0","answers":{"q":{"type":"noul","noul":0.9}},"usage":{"input_tokens":383,"output_tokens":70}}`)}
	svc := NewTypesafeGatewayService(up)

	acc := newTypesafeTestAccount(map[string]any{
		"api_key":        "sk-test",
		"base_url":       "https://api.b.ai",
		"systemone_path": "/v1/decisions",
	})
	reqBody := `{"model":"jev-latest","state":"x","questions":{"q":{"type":"noul","instructions":"ok?"}}}`
	result, err := svc.ForwardSystemOne(context.Background(), TypesafeForwardInput{
		Account: acc,
		Body:    []byte(reqBody),
	})
	require.NoError(t, err)

	require.Equal(t, "https://api.b.ai/v1/decisions", up.gotURL)
	require.Equal(t, "Bearer sk-test", up.gotAuth)
	require.Equal(t, reqBody, string(up.gotBody), "请求体必须原样透传，不得改写")

	require.Equal(t, 200, result.StatusCode)
	require.Equal(t, "jev-1.14.0", result.Model)
	require.Equal(t, 383, result.InputTokens)
	require.Equal(t, 70, result.OutputTokens)
}

func TestForwardSystemOne_PassesDangerZoneHeaders(t *testing.T) {
	up := &stubHTTPUpstream{respond: typesafeJSONResponse(200, `{"model":"jev-1.14.0","answers":{},"usage":{}}`)}
	svc := NewTypesafeGatewayService(up)

	_, err := svc.ForwardSystemOne(context.Background(), TypesafeForwardInput{
		Account:     newTypesafeTestAccount(map[string]any{"api_key": "k"}),
		Body:        []byte(`{"model":"jev-latest","questions":{"q":{"type":"noul"}}}`),
		LongContext: true,
		Images:      true,
	})
	require.NoError(t, err)
	require.Equal(t, "true", up.gotHeader.Get("TypeSafe-Danger-Zone-Long-Context"))
	require.Equal(t, "true", up.gotHeader.Get("TypeSafe-Danger-Zone-Images"))
}

func TestForwardSystemOne_UpstreamErrorPassthrough(t *testing.T) {
	up := &stubHTTPUpstream{respond: typesafeJSONResponse(422,
		`{"detail":[{"loc":["body","questions","q","type"],"msg":"unsupported","type":"value_error"}]}`)}
	svc := NewTypesafeGatewayService(up)

	result, err := svc.ForwardSystemOne(context.Background(), TypesafeForwardInput{
		Account: newTypesafeTestAccount(map[string]any{"api_key": "k"}),
		Body:    []byte(`{"model":"jev-1.13.0","questions":{"q":{"type":"box"}}}`),
	})
	require.NoError(t, err, "上游 4xx 不是传输错误，应原样返回")
	require.Equal(t, 422, result.StatusCode)
	require.Contains(t, string(result.Body), "unsupported")
	require.Zero(t, result.InputTokens, "错误响应不应解析出 usage")
}

func TestForwardSystemOne_MissingAPIKey(t *testing.T) {
	svc := NewTypesafeGatewayService(&stubHTTPUpstream{})
	_, err := svc.ForwardSystemOne(context.Background(), TypesafeForwardInput{
		Account: newTypesafeTestAccount(map[string]any{}),
		Body:    []byte(`{}`),
	})
	require.Error(t, err)
	require.Contains(t, err.Error(), "no api_key")
}

func TestListModels_UsesConfiguredPath(t *testing.T) {
	up := &stubHTTPUpstream{respond: typesafeJSONResponse(200,
		`{"data":[{"id":"jev-1.13.0"},{"id":"jev-latest"}]}`)}
	svc := NewTypesafeGatewayService(up)

	acc := newTypesafeTestAccount(map[string]any{
		"api_key":     "sk-test",
		"base_url":    "https://api.b.ai",
		"models_path": "/v1/models",
	})
	body, status, err := svc.ListModels(context.Background(), acc)
	require.NoError(t, err)
	require.Equal(t, 200, status)
	require.Equal(t, "https://api.b.ai/v1/models", up.gotURL)

	var parsed struct {
		Data []struct {
			ID string `json:"id"`
		} `json:"data"`
	}
	require.NoError(t, json.Unmarshal(body, &parsed))
	require.Len(t, parsed.Data, 2)
	require.Equal(t, "jev-1.13.0", parsed.Data[0].ID)
}

// 上游 /v1/models 返回整站目录时，只保留带 decisions 标注的条目。
// 非 jev 模型打到 decisions 端点会被上游 400 拒绝（实测 api.b.ai）。
func TestListServableModels_FiltersByDecisionsEndpointType(t *testing.T) {
	up := &stubHTTPUpstream{respond: typesafeJSONResponse(200, `{"data":[
		{"id":"minimax-m3.1-flash","object":"model","supported_endpoint_types":["openai","anthropic","openai-response"]},
		{"id":"jev-1.13.0","object":"model","supported_endpoint_types":["decisions"]},
		{"id":"kimi-k3","object":"model","supported_endpoint_types":["openai"]},
		{"id":"jev-latest","object":"model","supported_endpoint_types":["decisions"]}
	]}`)}
	svc := NewTypesafeGatewayService(up)

	ids, err := svc.ListServableModels(context.Background(), newTypesafeTestAccount(map[string]any{"api_key": "k"}))
	require.NoError(t, err)
	require.Equal(t, []string{"jev-1.13.0", "jev-latest"}, ids,
		"只应保留 supported_endpoint_types 含 decisions 的模型")
}

// 上游未发布 supported_endpoint_types 时无法区分，保留全部（宁多列不空列）。
func TestListServableModels_NoAnnotationKeepsAll(t *testing.T) {
	up := &stubHTTPUpstream{respond: typesafeJSONResponse(200,
		`{"data":[{"id":"jev-1.13.0"},{"id":"jev-latest"},{"id":"model-x"}]}`)}
	svc := NewTypesafeGatewayService(up)

	ids, err := svc.ListServableModels(context.Background(), newTypesafeTestAccount(map[string]any{"api_key": "k"}))
	require.NoError(t, err)
	require.Equal(t, []string{"jev-1.13.0", "jev-latest", "model-x"}, ids)
}

// 缓存命中后不再打上游；InvalidateModelsCache 后重新拉取。
func TestListServableModels_CachesAndInvalidates(t *testing.T) {
	calls := 0
	up := &stubHTTPUpstream{respond: func() (*http.Response, error) {
		calls++
		return typesafeJSONResponse(200,
			`{"data":[{"id":"jev-latest","supported_endpoint_types":["decisions"]}]}`)()
	}}
	svc := NewTypesafeGatewayService(up)
	acc := newTypesafeTestAccount(map[string]any{"api_key": "k"})

	_, err := svc.ListServableModels(context.Background(), acc)
	require.NoError(t, err)
	_, err = svc.ListServableModels(context.Background(), acc)
	require.NoError(t, err)
	require.Equal(t, 1, calls, "第二次应命中缓存")

	svc.InvalidateModelsCache()
	_, err = svc.ListServableModels(context.Background(), acc)
	require.NoError(t, err)
	require.Equal(t, 2, calls, "失效后应重新请求上游")
}

// 上游非 2xx 时返回错误，不得静默返回空清单。
func TestListServableModels_UpstreamError(t *testing.T) {
	up := &stubHTTPUpstream{respond: typesafeJSONResponse(500, `{"error":"boom"}`)}
	svc := NewTypesafeGatewayService(up)

	_, err := svc.ListServableModels(context.Background(), newTypesafeTestAccount(map[string]any{"api_key": "k"}))
	require.Error(t, err)
	require.Contains(t, err.Error(), "HTTP 500")
}
