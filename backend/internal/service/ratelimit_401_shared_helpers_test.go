//go:build unit

package service

import (
	"context"
	"net/http"
	"testing"
	"time"

	"github.com/stretchr/testify/require"
)

type rateLimitAccountRepoStub struct {
	mockAccountRepoForGemini
	setErrorCalls          int
	tempCalls              int
	updateCredentialsCalls int
	updateExtraCalls       int
	lastCredentials        map[string]any
	lastExtraUpdates       map[string]any
	lastErrorMsg           string
	lastTempReason         string
	lastErrorID            int64
	lastTempID             int64
	setRateLimitedCalls    int
	lastRateLimitedID      int64
	lastRateLimitResetAt   time.Time
}

func (r *rateLimitAccountRepoStub) SetRateLimited(_ context.Context, id int64, resetAt time.Time) error {
	r.setRateLimitedCalls++
	r.lastRateLimitedID = id
	r.lastRateLimitResetAt = resetAt
	return nil
}

func (r *rateLimitAccountRepoStub) SetError(ctx context.Context, id int64, errorMsg string) error {
	r.setErrorCalls++
	r.lastErrorID = id
	r.lastErrorMsg = errorMsg
	return nil
}

func (r *rateLimitAccountRepoStub) SetTempUnschedulable(ctx context.Context, id int64, until time.Time, reason string) error {
	r.tempCalls++
	r.lastTempID = id
	r.lastTempReason = reason
	return nil
}

func (r *rateLimitAccountRepoStub) UpdateCredentials(ctx context.Context, id int64, credentials map[string]any) error {
	r.updateCredentialsCalls++
	r.lastCredentials = shallowCopyMap(credentials)
	return nil
}

func (r *rateLimitAccountRepoStub) UpdateExtra(ctx context.Context, id int64, updates map[string]any) error {
	r.updateExtraCalls++
	r.lastExtraUpdates = shallowCopyMap(updates)
	return nil
}

type openAI403CounterCacheStub struct {
	counts     []int64
	resetCalls []int64
	err        error
}

func (s *openAI403CounterCacheStub) IncrementOpenAI403Count(_ context.Context, _ int64, _ int) (int64, error) {
	if s.err != nil {
		return 0, s.err
	}
	if len(s.counts) == 0 {
		return 1, nil
	}
	count := s.counts[0]
	s.counts = s.counts[1:]
	return count, nil
}

func (s *openAI403CounterCacheStub) ResetOpenAI403Count(_ context.Context, accountID int64) error {
	s.resetCalls = append(s.resetCalls, accountID)
	return nil
}

func TestRateLimitService_RetiredSupplyPrecheckAnd401(t *testing.T) {
	ctx := context.Background()
	parent := &Account{ID: 1, Platform: PlatformOpenAI, Type: AccountTypeAPIKey}
	accounts := []*Account{
		parent,
		{ID: 2, Platform: PlatformOpenAI, Type: AccountTypeOAuth},
		{ID: 3, Platform: PlatformAnthropic, Type: AccountTypeSetupToken},
		{ID: 4, Platform: PlatformOpenAI, Type: AccountTypeAPIKey, ParentAccountID: &parent.ID},
	}
	repo := &rateLimitAccountRepoStub{}
	repo.accountsByID = map[int64]*Account{parent.ID: parent}
	svc := &RateLimitService{accountRepo: repo}
	batch, err := svc.PreCheckUsageBatch(ctx, accounts, "gpt-5.4")
	require.NoError(t, err)
	require.Equal(t, map[int64]bool{1: true, 2: false, 3: false, 4: false}, batch)
	for _, account := range accounts[1:] {
		ok, err := svc.PreCheckUsage(ctx, account, "gpt-5.4")
		require.NoError(t, err)
		require.False(t, ok)
		require.False(t, svc.HandleUpstreamError(ctx, account, http.StatusUnauthorized, nil, nil))
	}
	require.Zero(t, repo.setErrorCalls)
	require.True(t, svc.HandleUpstreamError(ctx, parent, http.StatusUnauthorized, nil, nil))
	require.Equal(t, 1, repo.setErrorCalls)
	require.Equal(t, parent.ID, repo.lastErrorID)
	require.Zero(t, repo.tempCalls)
	require.Zero(t, repo.updateCredentialsCalls)
}
