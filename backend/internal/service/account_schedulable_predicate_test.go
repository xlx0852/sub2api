//go:build unit

package service

import (
	"context"
	"os"
	"testing"
	"time"

	"github.com/Wei-Shaw/sub2api/internal/config"
	"github.com/Wei-Shaw/sub2api/internal/domain"
	"github.com/stretchr/testify/require"
)

// 本文件锁定「账号可调度性」的唯一事实源语义：
// Account.IsSchedulable（internal/domain/account_entity.go）是唯一判定；
// ops 看板可用性统计与 BulkUpdate SQL 谓词必须与它同口径。

// stubOpsAccountRepo 只实现 ops 统计需要的取数方法；其余方法由嵌入接口占位（不会被调用）。
type stubOpsAccountRepo struct {
	AccountRepository
	accounts []domain.Account
}

func (s *stubOpsAccountRepo) ListOpsAccountsForStats(_ context.Context, _ string, _ *int64) ([]domain.Account, error) {
	return s.accounts, nil
}

func TestIsSchedulable_Matrix(t *testing.T) {
	past := time.Now().Add(-time.Hour)
	future := time.Now().Add(time.Hour)

	t.Run("status_and_flag", func(t *testing.T) {
		active := &domain.Account{Status: domain.StatusActive, Schedulable: true}
		require.True(t, active.IsSchedulable())

		unsched := &domain.Account{Status: domain.StatusActive, Schedulable: false}
		require.False(t, unsched.IsSchedulable())

		errored := &domain.Account{Status: domain.StatusError, Schedulable: true}
		require.False(t, errored.IsSchedulable())

		disabled := &domain.Account{Status: domain.StatusDisabled, Schedulable: true}
		require.False(t, disabled.IsSchedulable())
	})

	t.Run("cooldown_windows", func(t *testing.T) {
		limited := &domain.Account{Status: domain.StatusActive, Schedulable: true, RateLimitResetAt: &future}
		require.False(t, limited.IsSchedulable(), "限流冷却中不可调度")

		overloaded := &domain.Account{Status: domain.StatusActive, Schedulable: true, OverloadUntil: &future}
		require.False(t, overloaded.IsSchedulable(), "过载冷却中不可调度")

		tempUnsched := &domain.Account{Status: domain.StatusActive, Schedulable: true, TempUnschedulableUntil: &future}
		require.False(t, tempUnsched.IsSchedulable(), "临时冷却中不可调度")

		// 已过期的冷却窗口不影响调度。
		expired := &domain.Account{Status: domain.StatusActive, Schedulable: true, RateLimitResetAt: &past}
		require.True(t, expired.IsSchedulable())
	})

	t.Run("api_key_quota_dimension", func(t *testing.T) {
		// API Key 型账号配额打穿 → 不可调度（ops 看板曾漏掉这一维度的口径）。
		exhausted := &domain.Account{
			Status:      domain.StatusActive,
			Schedulable: true,
			Type:        domain.AccountTypeAPIKey,
		}
		exhausted.Extra = map[string]any{"quota_limit": 10.0, "quota_used": 10.0}
		require.False(t, exhausted.IsSchedulable(), "配额打穿的 API Key 型账号不可调度")

		under := &domain.Account{
			Status:      domain.StatusActive,
			Schedulable: true,
			Type:        domain.AccountTypeAPIKey,
		}
		under.Extra = map[string]any{"quota_limit": 10.0, "quota_used": 9.0}
		require.True(t, under.IsSchedulable())

		// 非 API Key 型账号不受该维度影响。
		upstream := &domain.Account{Type: domain.AccountTypeUpstream, Status: domain.StatusActive, Schedulable: true}
		upstream.Extra = map[string]any{"quota_limit": 10.0, "quota_used": 10.0}
		require.True(t, upstream.IsSchedulable(), "配额维度只作用于 API Key 型账号")
	})

	t.Run("retired_supply", func(t *testing.T) {
		for _, typ := range []string{AccountTypeOAuth, AccountTypeSetupToken} {
			account := &domain.Account{Type: typ, Platform: PlatformOpenAI, Status: StatusActive, Schedulable: true}
			require.False(t, account.IsSchedulable())
		}
	})
}

// TestOpsAvailabilityMatchesSchedulablePredicate 锁定 ops 看板可用性口径：
// 配额打穿的 API Key 型账号必须计为不可用（曾因内联四谓词漏掉配额维度而显示"可用"）。
func TestOpsAvailabilityMatchesSchedulablePredicate(t *testing.T) {
	exhausted := domain.Account{
		ID:          1,
		Name:        "apikey-quota-exhausted",
		Platform:    "openai",
		Status:      domain.StatusActive,
		Schedulable: true,
		Type:        domain.AccountTypeAPIKey,
		Groups:      []*domain.Group{{ID: 34, Name: "g34"}},
	}
	exhausted.Extra = map[string]any{"quota_limit": 10.0, "quota_used": 10.0}

	healthy := domain.Account{
		ID:          2,
		Name:        "healthy-apikey",
		Type:        domain.AccountTypeAPIKey,
		Platform:    "openai",
		Status:      domain.StatusActive,
		Schedulable: true,
		Groups:      []*domain.Group{{ID: 34, Name: "g34"}},
	}

	svc := &OpsService{
		cfg:         &config.Config{Ops: config.OpsConfig{Enabled: true}},
		accountRepo: &stubOpsAccountRepo{accounts: []domain.Account{exhausted, healthy}},
	}

	platforms, groups, accounts, _, err := svc.GetAccountAvailabilityStats(context.Background(), "", nil)
	require.NoError(t, err)

	require.False(t, accounts[1].IsAvailable, "配额打穿的 API Key 型账号在看板上必须不可用")
	require.True(t, accounts[2].IsAvailable)
	require.Equal(t, int64(1), platforms["openai"].AvailableCount, "平台可用计数只含 IsSchedulable 为真的账号")
	require.Equal(t, int64(1), groups[34].AvailableCount)
	require.Equal(t, int64(2), groups[34].TotalAccounts)
}

// TestBulkUpdateSQLKeepsSchedulablePredicate 锁定 BulkUpdate SQL 中的调度开关守卫：
// SQL 是 IsSchedulable 的持久化侧镜像，删掉任一子句都会让两套口径漂移。
func TestBulkUpdateSQLKeepsSchedulablePredicate(t *testing.T) {
	src, err := readFileString("../repository/account_repo.go")
	require.NoError(t, err)

	require.Contains(t, src, `WHEN status = 'active'`,
		"BulkUpdate 打开调度时必须只允许 active 账号（与 IsSchedulable 对齐）")
	require.Contains(t, src, "schedulable = FALSE",
		"BulkUpdate 进入 error/disabled 时必须强制关闭调度")
}

func readFileString(path string) (string, error) {
	b, err := os.ReadFile(path)
	return string(b), err
}
