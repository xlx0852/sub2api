//go:build unit

package service

import (
	"context"
	"errors"
	"net/http"
	"testing"

	"github.com/stretchr/testify/require"
)

func newTypesafeSyncAccount(creds map[string]any) *Account {
	acc := &Account{
		ID:       71,
		Platform: PlatformTypesafe,
		Type:     AccountTypeAPIKey,
	}
	acc.Credentials = creds
	return acc
}

// 用真实 stub 上游驱动 AccountTestService 的 TypeSafe 同步分支：验证它复用
// ListServableModels 的 decisions 过滤，而不是把整站目录原样吐给管理端。
func TestFetchUpstreamSupportedModelsTypesafeFiltersDecisions(t *testing.T) {
	t.Parallel()

	up := &stubHTTPUpstream{respond: typesafeJSONResponse(200, `{"data":[
		{"id":"minimax-m3.1-flash","supported_endpoint_types":["openai","anthropic"]},
		{"id":"jev-1.14.0","supported_endpoint_types":["decisions"]},
		{"id":"jev-latest","supported_endpoint_types":["decisions"]},
		{"id":"kimi-k3","supported_endpoint_types":["openai"]}
	]}`)}
	svc := &AccountTestService{
		cfg:                    upstreamModelSyncTestConfig(),
		httpUpstream:           up,
		typesafeGatewayService: NewTypesafeGatewayService(up),
	}

	models, err := svc.FetchUpstreamSupportedModels(context.Background(), newTypesafeSyncAccount(map[string]any{"api_key": "sk-test"}))
	require.NoError(t, err)
	require.Equal(t, []string{"jev-1.14.0", "jev-latest"}, models)
}

// 账号级 base_url / models_path 覆盖必须对同步生效，凭据以 Bearer 发出。
func TestFetchUpstreamSupportedModelsTypesafeHonoursAccountOverrides(t *testing.T) {
	t.Parallel()

	up := &stubHTTPUpstream{respond: typesafeJSONResponse(200,
		`{"data":[{"id":"jev-1.14.0","supported_endpoint_types":["decisions"]}]}`)}
	svc := &AccountTestService{
		cfg:                    upstreamModelSyncTestConfig(),
		httpUpstream:           up,
		typesafeGatewayService: NewTypesafeGatewayService(up),
	}

	account := newTypesafeSyncAccount(map[string]any{
		"api_key":     "sk-override",
		"base_url":    "https://relay.example.com",
		"models_path": "/custom/models",
	})

	models, err := svc.FetchUpstreamSupportedModels(context.Background(), account)
	require.NoError(t, err)
	require.Equal(t, []string{"jev-1.14.0"}, models)
	require.Equal(t, "https://relay.example.com/custom/models", up.gotURL)
	require.Equal(t, "Bearer sk-override", up.gotAuth)
}

// 显式同步必须绕过 5 分钟发现缓存：上游新增模型后按钮不能返回旧清单，
// 且刷新结果要写回缓存。
func TestFetchUpstreamSupportedModelsTypesafeBypassesCache(t *testing.T) {
	t.Parallel()

	calls := 0
	up := &stubHTTPUpstream{respond: func() (*http.Response, error) {
		calls++
		if calls == 1 {
			return typesafeJSONResponse(200,
				`{"data":[{"id":"jev-1.13.0","supported_endpoint_types":["decisions"]}]}`)()
		}
		return typesafeJSONResponse(200,
			`{"data":[{"id":"jev-1.13.0","supported_endpoint_types":["decisions"]},{"id":"jev-1.14.0","supported_endpoint_types":["decisions"]}]}`)()
	}}
	typesafeSvc := NewTypesafeGatewayService(up)
	svc := &AccountTestService{
		cfg:                    upstreamModelSyncTestConfig(),
		httpUpstream:           up,
		typesafeGatewayService: typesafeSvc,
	}
	account := newTypesafeSyncAccount(map[string]any{"api_key": "sk-test"})

	// 先用客户端发现路径把旧清单写进缓存。
	cached, err := typesafeSvc.ListServableModels(context.Background(), account)
	require.NoError(t, err)
	require.Equal(t, []string{"jev-1.13.0"}, cached)

	// 同步必须看到上游的新模型，而不是缓存里的旧清单。
	synced, err := svc.FetchUpstreamSupportedModels(context.Background(), account)
	require.NoError(t, err)
	require.Equal(t, []string{"jev-1.13.0", "jev-1.14.0"}, synced)

	// 刷新结果已写回缓存：后续发现路径不需要再打上游。
	after, err := typesafeSvc.ListServableModels(context.Background(), account)
	require.NoError(t, err)
	require.Equal(t, []string{"jev-1.13.0", "jev-1.14.0"}, after)
	require.Equal(t, 2, calls, "同步应刷新缓存，之后的读取命中缓存")
}

// 缺 api_key 是运维可修的配置问题：必须在发请求前失败，且文案不回显凭据。
func TestFetchUpstreamSupportedModelsTypesafeMissingCredential(t *testing.T) {
	t.Parallel()

	up := &stubHTTPUpstream{respond: typesafeJSONResponse(200, `{"data":[{"id":"jev-1.14.0"}]}`)}
	svc := &AccountTestService{
		cfg:                    upstreamModelSyncTestConfig(),
		httpUpstream:           up,
		typesafeGatewayService: NewTypesafeGatewayService(up),
	}

	models, err := svc.FetchUpstreamSupportedModels(context.Background(), newTypesafeSyncAccount(map[string]any{}))
	require.Error(t, err)
	require.Empty(t, models)

	var syncErr *UpstreamModelSyncError
	require.True(t, errors.As(err, &syncErr))
	require.Equal(t, UpstreamModelSyncErrorConfiguration, syncErr.Kind)
	require.Empty(t, up.gotURL, "缺凭据时不应发请求")
	require.NotContains(t, syncErr.SafeMessage(), "sk-")
}

// 非 api-key 的 typesafe 账号属未支持组合，同样在发请求前失败。
func TestFetchUpstreamSupportedModelsTypesafeRejectsUnknownType(t *testing.T) {
	t.Parallel()

	up := &stubHTTPUpstream{respond: typesafeJSONResponse(200, `{"data":[{"id":"jev-1.14.0"}]}`)}
	svc := &AccountTestService{
		cfg:                    upstreamModelSyncTestConfig(),
		httpUpstream:           up,
		typesafeGatewayService: NewTypesafeGatewayService(up),
	}
	account := newTypesafeSyncAccount(map[string]any{"api_key": "sk-test"})
	account.Type = AccountTypeOAuth

	_, err := svc.FetchUpstreamSupportedModels(context.Background(), account)
	require.Error(t, err)

	var syncErr *UpstreamModelSyncError
	require.True(t, errors.As(err, &syncErr))
	require.Equal(t, UpstreamModelSyncErrorUnsupported, syncErr.Kind)
	require.Empty(t, up.gotURL)
}

// 上游 200 但清单为空不能当成功：返回 upstream 错误，客户端文案不含响应正文。
func TestFetchUpstreamSupportedModelsTypesafeEmptyListIsUpstreamError(t *testing.T) {
	t.Parallel()

	up := &stubHTTPUpstream{respond: typesafeJSONResponse(200,
		`{"data":[{"id":"minimax-m3.1-flash","supported_endpoint_types":["openai"]}]}`)}
	svc := &AccountTestService{
		cfg:                    upstreamModelSyncTestConfig(),
		httpUpstream:           up,
		typesafeGatewayService: NewTypesafeGatewayService(up),
	}

	models, err := svc.FetchUpstreamSupportedModels(context.Background(), newTypesafeSyncAccount(map[string]any{"api_key": "sk-test"}))
	require.Error(t, err)
	require.Empty(t, models)

	var syncErr *UpstreamModelSyncError
	require.True(t, errors.As(err, &syncErr))
	require.Equal(t, UpstreamModelSyncErrorUpstream, syncErr.Kind)
	require.NotContains(t, syncErr.SafeMessage(), "minimax")
}

// 上游非 2xx 映射为 upstream，内部错误保留状态码，客户端文案不带正文。
func TestFetchUpstreamSupportedModelsTypesafeUpstreamFailure(t *testing.T) {
	t.Parallel()

	up := &stubHTTPUpstream{respond: typesafeJSONResponse(503, `{"error":"boom"}`)}
	svc := &AccountTestService{
		cfg:                    upstreamModelSyncTestConfig(),
		httpUpstream:           up,
		typesafeGatewayService: NewTypesafeGatewayService(up),
	}

	_, err := svc.FetchUpstreamSupportedModels(context.Background(), newTypesafeSyncAccount(map[string]any{"api_key": "sk-test"}))
	require.Error(t, err)

	var syncErr *UpstreamModelSyncError
	require.True(t, errors.As(err, &syncErr))
	require.Equal(t, UpstreamModelSyncErrorUpstream, syncErr.Kind)
	require.NotContains(t, syncErr.SafeMessage(), "boom")
	require.Contains(t, err.Error(), "503")
}

// 未注入 typesafe 网关服务时是配置错误，不是 panic 也不是空清单。
func TestFetchUpstreamSupportedModelsTypesafeServiceMissing(t *testing.T) {
	t.Parallel()

	svc := &AccountTestService{cfg: upstreamModelSyncTestConfig(), httpUpstream: &stubHTTPUpstream{}}

	_, err := svc.FetchUpstreamSupportedModels(context.Background(), newTypesafeSyncAccount(map[string]any{"api_key": "sk-test"}))
	require.Error(t, err)

	var syncErr *UpstreamModelSyncError
	require.True(t, errors.As(err, &syncErr))
	require.Equal(t, UpstreamModelSyncErrorConfiguration, syncErr.Kind)
}

// 无 decisions 标注时保留全部条目，避免因上游未发布该字段而返回空清单。
func TestFetchUpstreamSupportedModelsTypesafeUnannotatedKeepsAll(t *testing.T) {
	t.Parallel()

	up := &stubHTTPUpstream{respond: typesafeJSONResponse(200,
		`{"data":[{"id":"jev-1.13.0"},{"id":"jev-1.14.0"},{"id":"jev-1.13.0"}]}`)}
	svc := &AccountTestService{
		cfg:                    upstreamModelSyncTestConfig(),
		httpUpstream:           up,
		typesafeGatewayService: NewTypesafeGatewayService(up),
	}

	models, err := svc.FetchUpstreamSupportedModels(context.Background(), newTypesafeSyncAccount(map[string]any{"api_key": "sk-test"}))
	require.NoError(t, err)
	require.Equal(t, []string{"jev-1.13.0", "jev-1.14.0"}, models, "应去重且不丢模型")
}
