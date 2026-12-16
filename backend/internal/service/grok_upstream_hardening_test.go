package service

import (
	"bytes"
	"context"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/Wei-Shaw/sub2api/internal/pkg/ctxkey"
	"github.com/Wei-Shaw/sub2api/internal/pkg/xai"
	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/require"
)

func TestGrokUpstreamExplicitlyDisablesRetry(t *testing.T) {
	require.True(t, grokUpstreamExplicitlyDisablesRetry(http.Header{"X-Should-Retry": []string{" false "}}))
	require.True(t, grokUpstreamExplicitlyDisablesRetry(http.Header{"X-Should-Retry": []string{"FALSE"}}))
	require.False(t, grokUpstreamExplicitlyDisablesRetry(http.Header{"X-Should-Retry": []string{"true"}}))
	require.False(t, grokUpstreamExplicitlyDisablesRetry(http.Header{"X-Should-Retry": []string{"0"}}))
	require.False(t, grokUpstreamExplicitlyDisablesRetry(nil))
}

func TestForwardGrokResponsesExplicitNoRetrySuppressesFailoverAndPenalty(t *testing.T) {
	gin.SetMode(gin.TestMode)
	body := []byte(`{"model":"grok","input":"hi","stream":false}`)
	recorder := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(recorder)
	c.Request = httptest.NewRequest(http.MethodPost, "/v1/responses", bytes.NewReader(body))
	c.Set("api_key", &APIKey{ID: 7001})

	account := grokHardeningAPIKeyAccount(71)
	repo := &grokHardeningAccountRepo{
		accounts: map[int64]*Account{account.ID: account},
	}
	upstream := &httpUpstreamRecorder{resp: &http.Response{
		StatusCode: http.StatusServiceUnavailable,
		Header: http.Header{
			"Content-Type":   []string{"application/json"},
			"X-Should-Retry": []string{"false"},
		},
		Body: io.NopCloser(strings.NewReader(`{"error":{"message":"do not retry"}}`)),
	}}
	svc := &OpenAIGatewayService{
		httpUpstream: upstream,
		accountRepo:  repo,
	}

	result, err := svc.forwardGrokResponses(context.Background(), c, account, body, "grok", false, time.Now())
	require.Nil(t, result)
	require.Error(t, err)
	var failoverErr *UpstreamFailoverError
	require.False(t, errors.As(err, &failoverErr))
	require.Zero(t, repo.tempUnschedCalls)
	require.False(t, svc.isOpenAIAccountRuntimeBlocked(account))
	eventsValue, ok := c.Get(OpsUpstreamErrorsKey)
	require.True(t, ok)
	events, ok := eventsValue.([]*OpsUpstreamErrorEvent)
	require.True(t, ok)
	require.Len(t, events, 1)
}

func TestForwardGrokChatExplicitNoRetrySuppressesFailoverAndPenalty(t *testing.T) {
	tests := []struct {
		name string
		body []byte
	}{
		{
			name: "native chat",
			body: []byte(`{"model":"grok","messages":[{"role":"user","content":"hi"}],"reasoning_effort":"high","stream":false}`),
		},
		{
			name: "plain chat",
			body: []byte(`{"model":"grok","messages":[{"role":"user","content":"hi"}],"stream":false}`),
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			gin.SetMode(gin.TestMode)
			recorder := httptest.NewRecorder()
			c, _ := gin.CreateTestContext(recorder)
			c.Request = httptest.NewRequest(http.MethodPost, "/v1/chat/completions", bytes.NewReader(tt.body))
			c.Set("api_key", &APIKey{ID: 7003})

			account := grokHardeningAPIKeyAccount(74)
			repo := &grokHardeningAccountRepo{accounts: map[int64]*Account{account.ID: account}}
			upstream := &httpUpstreamRecorder{resp: &http.Response{
				StatusCode: http.StatusServiceUnavailable,
				Header: http.Header{
					"Content-Type":   []string{"application/json"},
					"X-Should-Retry": []string{"false"},
				},
				Body: io.NopCloser(strings.NewReader(`{"error":{"message":"do not retry"}}`)),
			}}
			svc := &OpenAIGatewayService{
				httpUpstream: upstream,
				accountRepo:  repo,
			}

			result, err := svc.ForwardAsChatCompletions(context.Background(), c, account, tt.body, "", "")
			require.Nil(t, result)
			require.Error(t, err)
			var failoverErr *UpstreamFailoverError
			require.False(t, errors.As(err, &failoverErr))
			require.NotNil(t, upstream.lastReq)
			require.Equal(t, "/v1/chat/completions", upstream.lastReq.URL.Path)
			require.Zero(t, repo.tempUnschedCalls)
			require.False(t, svc.isOpenAIAccountRuntimeBlocked(account))
			eventsValue, ok := c.Get(OpsUpstreamErrorsKey)
			require.True(t, ok)
			events, ok := eventsValue.([]*OpsUpstreamErrorEvent)
			require.True(t, ok)
			require.Len(t, events, 1)
		})
	}
}

func TestApplyGrokRequestIdentityHeaders(t *testing.T) {
	gin.SetMode(gin.TestMode)
	recorder := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(recorder)
	ctx := context.WithValue(context.Background(), ctxkey.ClientRequestID, "server-client-request")
	c.Request = httptest.NewRequest(http.MethodPost, "/v1/responses", nil).WithContext(ctx)
	SetGrokUpstreamAttempt(c, 3)

	headers := http.Header{
		grokRequestIDHeader:     []string{"client-request"},
		grokSessionIDHeader:     []string{"client-session"},
		grokTurnIndexHeader:     []string{"999"},
		grokAgentIDHeader:       []string{"client-agent"},
		grokModelOverrideHeader: []string{"client-model"},
	}
	applyGrokRequestIdentityHeaders(headers, c, "isolated-session", "grok-4.3")

	require.Equal(t, generateSessionUUID("grok-request:v1:server-client-request"), headers.Get(grokRequestIDHeader))
	require.Equal(t, "isolated-session", headers.Get(grokSessionIDHeader))
	require.Equal(t, "3", headers.Get(grokTurnIndexHeader))
	require.Equal(t, grokGatewayAgentID, headers.Get(grokAgentIDHeader))
	require.Equal(t, "grok-4.3", headers.Get(grokModelOverrideHeader))
	require.NotContains(t, strings.Join(headers.Values(grokRequestIDHeader), ","), "client-request")
}

type grokHardeningAccountRepo struct {
	AccountRepository
	accounts           map[int64]*Account
	tempUnschedCalls   int
	tempUnschedAccount int64
}

func (r *grokHardeningAccountRepo) GetByID(_ context.Context, id int64) (*Account, error) {
	return r.accounts[id], nil
}

func (r *grokHardeningAccountRepo) SetTempUnschedulable(_ context.Context, id int64, _ time.Time, _ string) error {
	r.tempUnschedCalls++
	r.tempUnschedAccount = id
	return nil
}

func grokHardeningAPIKeyAccount(id int64) *Account {
	return &Account{
		ID:          id,
		Name:        "grok-hardening",
		Platform:    PlatformGrok,
		Type:        AccountTypeAPIKey,
		Concurrency: 1,
		Credentials: map[string]any{
			"api_key":       "test-key",
			"base_url":      xai.DefaultBaseURL,
			"model_mapping": map[string]any{"grok": "grok-4.3"},
		},
	}
}
