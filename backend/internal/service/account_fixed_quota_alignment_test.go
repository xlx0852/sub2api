//go:build unit

package service

import (
	"testing"
	"time"

	"github.com/Wei-Shaw/sub2api/internal/domain"
	"github.com/stretchr/testify/require"
)

// 本文件锁定 fixed 配额周期的 Go/SQL 单一判定（openspec: centralize-implicit-state-machines 批4）：
// Go 侧 isFixedDailyPeriodExpired / isFixedWeeklyPeriodExpired 以落库 reset_at 为唯一基准
// （与 SQL dailyExpiredExpr/weeklyExpiredExpr 同源），缺键回退现算。

func TestFixedDailyPeriodExpiredUsesPersistedResetAt(t *testing.T) {
	future := time.Now().Add(2 * time.Hour)
	past := time.Now().Add(-2 * time.Hour)
	start := time.Now().Add(-time.Hour)
	_ = start

	t.Run("reset_at_in_future_means_not_expired_even_if_start_is_old", func(t *testing.T) {
		acc := &domain.Account{}
		acc.Extra = map[string]any{
			"quota_daily_reset_mode": "fixed",
			"quota_daily_start":      start.Format(time.RFC3339),
			"quota_daily_reset_at":   future.Format(time.RFC3339),
		}
		require.False(t, acc.IsDailyQuotaPeriodExpired(),
			"落库 reset_at 未到 → 未过期（不能被现算路径翻成过期）")
	})

	t.Run("reset_at_passed_means_expired", func(t *testing.T) {
		acc := &domain.Account{}
		acc.Extra = map[string]any{
			"quota_daily_reset_mode": "fixed",
			"quota_daily_start":      start.Format(time.RFC3339),
			"quota_daily_reset_at":   past.Format(time.RFC3339),
		}
		require.True(t, acc.IsDailyQuotaPeriodExpired())
	})

	t.Run("missing_reset_at_falls_back_to_computed", func(t *testing.T) {
		now := time.Now().UTC()
		acc := &domain.Account{}
		acc.Extra = map[string]any{
			"quota_daily_reset_mode": "fixed",
			"quota_reset_timezone":   "UTC",
			"quota_daily_reset_hour": now.Hour(), // 最近重置点 = 今天 now.Hour():00
			"quota_daily_start":      now.Add(-2 * time.Hour).Format(time.RFC3339),
		}
		// 回退现算：start(2h 前) < 最近重置点(当前小时整点) → 过期。
		require.True(t, acc.IsDailyQuotaPeriodExpired(),
			"缺 reset_at 时回退现算，不改变存量行为")
	})
}

func TestFixedWeeklyPeriodExpiredUsesPersistedResetAt(t *testing.T) {
	future := time.Now().Add(48 * time.Hour)
	past := time.Now().Add(-48 * time.Hour)
	start := time.Now().Add(-24 * time.Hour)

	t.Run("reset_at_in_future_means_not_expired", func(t *testing.T) {
		acc := &domain.Account{}
		acc.Extra = map[string]any{
			"quota_weekly_reset_mode": "fixed",
			"quota_weekly_start":      start.Format(time.RFC3339),
			"quota_weekly_reset_at":   future.Format(time.RFC3339),
		}
		require.False(t, acc.IsWeeklyQuotaPeriodExpired())
	})

	t.Run("reset_at_passed_means_expired", func(t *testing.T) {
		acc := &domain.Account{}
		acc.Extra = map[string]any{
			"quota_weekly_reset_mode": "fixed",
			"quota_weekly_start":      start.Format(time.RFC3339),
			"quota_weekly_reset_at":   past.Format(time.RFC3339),
		}
		require.True(t, acc.IsWeeklyQuotaPeriodExpired())
	})
}

// TestComputeQuotaResetAtKeepsPersistedResetAtFresh 锁定保存路径的职责：
// ComputeQuotaResetAt 必须把 fixed 模式的 reset_at 写进 extra（SQL 与 Go 共同的判定源）。
func TestComputeQuotaResetAtKeepsPersistedResetAtFresh(t *testing.T) {
	extra := map[string]any{
		"quota_daily_reset_mode":  "fixed",
		"quota_daily_reset_hour":  3,
		"quota_reset_timezone":    "UTC",
		"quota_weekly_reset_mode": "fixed",
		"quota_weekly_reset_day":  1,
		"quota_weekly_reset_hour": 5,
	}
	domain.ComputeQuotaResetAt(extra)

	require.NotEmpty(t, extra["quota_daily_reset_at"], "fixed 日配额必须落 reset_at")
	require.NotEmpty(t, extra["quota_weekly_reset_at"], "fixed 周配额必须落 reset_at")

	dailyAt, err := time.Parse(time.RFC3339, extra["quota_daily_reset_at"].(string))
	require.NoError(t, err)
	require.True(t, dailyAt.After(time.Now().Add(-25*time.Hour)), "reset_at 应为可解析的最近重置点")
}
