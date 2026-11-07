//go:build unit

package service

import (
	"context"
	"testing"

	"github.com/Wei-Shaw/sub2api/internal/domain"
	"github.com/stretchr/testify/require"
)

// 锁定 API key 状态更新白名单（openspec: centralize-implicit-state-machines 批3）：
// 更新接口只接受 active/inactive/disabled/quota_exhausted；未知字符串一律 400。

func TestAPIKeyUpdate_StatusWhitelist(t *testing.T) {
	svc := &APIKeyService{apiKeyRepo: &stubAPIKeyStatusRepo{}}

	active := true
	bad := "frobnicated"
	_, err := svc.Update(context.Background(), 1, 7, UpdateAPIKeyRequest{Status: &bad})
	require.Error(t, err)
	require.Contains(t, err.Error(), "API_KEY_STATUS_INVALID")

	good := string(domain.StatusAPIKeyInactive)
	_, err = svc.Update(context.Background(), 1, 7, UpdateAPIKeyRequest{Status: &good})
	require.NoError(t, err, "inactive 是用户开关的合法值")

	_ = active
}

type stubAPIKeyStatusRepo struct {
	APIKeyRepository
}

func (s *stubAPIKeyStatusRepo) GetByID(_ context.Context, id int64) (*domain.APIKey, error) {
	return &domain.APIKey{ID: id, UserID: 7, Status: domain.StatusAPIKeyActive}, nil
}

func (s *stubAPIKeyStatusRepo) Update(_ context.Context, _ *domain.APIKey) error { return nil }
