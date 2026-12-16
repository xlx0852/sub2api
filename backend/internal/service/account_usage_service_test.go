package service

import (
	"context"
	"net/http"
	"testing"
	"time"

	"github.com/Wei-Shaw/sub2api/internal/pkg/xai"
	"github.com/stretchr/testify/require"
)

type accountUsageCodexProbeRepo struct {
	stubOpenAIAccountRepo
	updateExtraCh chan map[string]any
	rateLimitCh   chan time.Time
}

func (r *accountUsageCodexProbeRepo) UpdateExtra(_ context.Context, _ int64, updates map[string]any) error {
	if r.updateExtraCh != nil {
		copied := make(map[string]any, len(updates))
		for k, v := range updates {
			copied[k] = v
		}
		r.updateExtraCh <- copied
	}
	return nil
}

func (r *accountUsageCodexProbeRepo) SetRateLimited(_ context.Context, _ int64, resetAt time.Time) error {
	if r.rateLimitCh != nil {
		r.rateLimitCh <- resetAt
	}
	return nil
}

func TestGrokBillingWindowStart(t *testing.T) {
	t.Parallel()

	now := time.Date(2026, 7, 30, 12, 0, 0, 0, time.UTC)
	start, ok := grokBillingWindowStart(&xai.BillingSnapshot{
		PeriodType:  "weekly",
		PeriodStart: "2026-07-27T02:33:56Z",
	}, now)
	require.True(t, ok)
	require.Equal(t, time.Date(2026, 7, 27, 2, 33, 56, 0, time.UTC), start)

	for _, snapshot := range []*xai.BillingSnapshot{
		nil,
		{PeriodType: "monthly", PeriodStart: "2026-07-01T00:00:00Z"},
		{PeriodType: "weekly", PeriodStart: "invalid"},
		{PeriodType: "weekly", PeriodStart: "2026-07-31T00:00:00Z"},
	} {
		_, valid := grokBillingWindowStart(snapshot, now)
		require.False(t, valid)
	}
}

func TestAccountUsageService_PassiveUsageDoesNotClearAuthenticationError(t *testing.T) {
	for _, platform := range []string{PlatformOpenAI, PlatformGemini, PlatformGrok} {
		t.Run(platform, func(t *testing.T) {
			account := Account{ID: 1, Platform: platform, Type: AccountTypeAPIKey, Status: StatusError, ErrorMessage: "unauthenticated"}
			repo := &stubOpenAIAccountRepo{accounts: []Account{account}}
			svc := &AccountUsageService{accountRepo: repo}
			usage, err := svc.GetUsage(context.Background(), account.ID, true)
			require.NoError(t, err)
			require.NotNil(t, usage)
			require.Equal(t, StatusError, repo.accounts[0].Status)
			require.Equal(t, account.ErrorMessage, repo.accounts[0].ErrorMessage)
		})
	}
}

func TestAccountUsageService_RejectsRetiredSupply(t *testing.T) {
	for _, typ := range []string{AccountTypeOAuth, AccountTypeSetupToken} {
		for _, platform := range []string{PlatformOpenAI, PlatformGrok, PlatformGemini, PlatformAnthropic, PlatformKimi} {
			t.Run(platform+"/"+typ, func(t *testing.T) {
				account := Account{ID: 1, Platform: platform, Type: typ, Status: StatusError}
				repo := &stubOpenAIAccountRepo{accounts: []Account{account}}
				svc := &AccountUsageService{accountRepo: repo}
				usage, err := svc.GetUsage(context.Background(), account.ID, true)
				require.Error(t, err)
				require.ErrorIs(t, err, rejectRetiredSupplyAccount(&account))
				require.Nil(t, usage)
			})
		}
	}
}

func TestExtractOpenAICodexProbeUpdatesAccepts429WithCodexHeaders(t *testing.T) {
	t.Parallel()

	headers := make(http.Header)
	headers.Set("x-codex-primary-used-percent", "100")
	headers.Set("x-codex-primary-reset-after-seconds", "604800")
	headers.Set("x-codex-primary-window-minutes", "10080")
	headers.Set("x-codex-secondary-used-percent", "100")
	headers.Set("x-codex-secondary-reset-after-seconds", "18000")
	headers.Set("x-codex-secondary-window-minutes", "300")

	updates, err := extractOpenAICodexProbeUpdates(&http.Response{StatusCode: http.StatusTooManyRequests, Header: headers})
	if err != nil {
		t.Fatalf("extractOpenAICodexProbeUpdates() error = %v", err)
	}
	if len(updates) == 0 {
		t.Fatal("expected codex probe updates from 429 headers")
	}
	if got := updates["codex_5h_used_percent"]; got != 100.0 {
		t.Fatalf("codex_5h_used_percent = %v, want 100", got)
	}
	if got := updates["codex_7d_used_percent"]; got != 100.0 {
		t.Fatalf("codex_7d_used_percent = %v, want 100", got)
	}
}

func TestAccountUsageService_GetOpenAIUsage_DoesNotPromoteCodexExtraToRateLimit(t *testing.T) {
	t.Parallel()

	resetAt := time.Now().Add(6 * 24 * time.Hour).UTC().Truncate(time.Second)
	repo := &accountUsageCodexProbeRepo{
		rateLimitCh: make(chan time.Time, 1),
	}
	svc := &AccountUsageService{accountRepo: repo}
	account := &Account{
		Platform: PlatformOpenAI,
		Type:     AccountTypeAPIKey,
		Extra: map[string]any{
			"codex_5h_used_percent": 1.0,
			"codex_5h_reset_at":     time.Now().Add(2 * time.Hour).UTC().Truncate(time.Second).Format(time.RFC3339),
			"codex_7d_used_percent": 100.0,
			"codex_7d_reset_at":     resetAt.Format(time.RFC3339),
		},
	}

	repo.accounts = []Account{*account}
	usage, err := svc.GetUsage(context.Background(), account.ID, true)
	if err != nil {
		t.Fatalf("getOpenAIUsage() error = %v", err)
	}
	if usage.SevenDay == nil || usage.SevenDay.Utilization != 100.0 {
		t.Fatalf("预期 7 天用量仍然可见，实际为 %#v", usage.SevenDay)
	}
	if repo.accounts[0].RateLimitResetAt != nil {
		t.Fatalf("不应让已耗尽的 codex extra 改写运行时限流状态: %v", repo.accounts[0].RateLimitResetAt)
	}
	select {
	case got := <-repo.rateLimitCh:
		t.Fatalf("不应将已耗尽的 codex extra 持久化为运行时限流状态: %v", got)
	case <-time.After(200 * time.Millisecond):
	}
}

func TestBuildCodexUsageProgressFromExtra_ZerosExpiredWindow(t *testing.T) {
	t.Parallel()
	now := time.Date(2026, 3, 16, 12, 0, 0, 0, time.UTC)

	t.Run("expired 5h window zeroes utilization", func(t *testing.T) {
		extra := map[string]any{
			"codex_5h_used_percent": 42.0,
			"codex_5h_reset_at":     "2026-03-16T10:00:00Z", // 2h ago
		}
		progress := buildCodexUsageProgressFromExtra(extra, "5h", now)
		if progress == nil {
			t.Fatal("expected non-nil progress")
		}
		if progress.Utilization != 0 {
			t.Fatalf("expected Utilization=0 for expired window, got %v", progress.Utilization)
		}
		if progress.RemainingSeconds != 0 {
			t.Fatalf("expected RemainingSeconds=0, got %v", progress.RemainingSeconds)
		}
	})

	t.Run("active 5h window keeps utilization", func(t *testing.T) {
		resetAt := now.Add(2 * time.Hour).Format(time.RFC3339)
		extra := map[string]any{
			"codex_5h_used_percent": 42.0,
			"codex_5h_reset_at":     resetAt,
		}
		progress := buildCodexUsageProgressFromExtra(extra, "5h", now)
		if progress == nil {
			t.Fatal("expected non-nil progress")
		}
		if progress.Utilization != 42.0 {
			t.Fatalf("expected Utilization=42, got %v", progress.Utilization)
		}
	})

	t.Run("explicitly cleared 5h window stays absent", func(t *testing.T) {
		extra := map[string]any{
			"codex_5h_used_percent": nil,
			"codex_7d_used_percent": 3.0,
		}
		if progress := buildCodexUsageProgressFromExtra(extra, "5h", now); progress != nil {
			t.Fatalf("expected nil 5h progress, got %#v", progress)
		}
	})

	t.Run("expired 7d window zeroes utilization", func(t *testing.T) {
		extra := map[string]any{
			"codex_7d_used_percent": 88.0,
			"codex_7d_reset_at":     "2026-03-15T00:00:00Z", // yesterday
		}
		progress := buildCodexUsageProgressFromExtra(extra, "7d", now)
		if progress == nil {
			t.Fatal("expected non-nil progress")
		}
		if progress.Utilization != 0 {
			t.Fatalf("expected Utilization=0 for expired 7d window, got %v", progress.Utilization)
		}
	})
}

func TestApplyExtraToUsage_RemovesStaleFiveHourWindow(t *testing.T) {
	t.Parallel()
	now := time.Date(2026, 7, 13, 3, 5, 0, 0, time.UTC)
	usage := &UsageInfo{
		FiveHour: &UsageProgress{Utilization: 75},
		SevenDay: &UsageProgress{Utilization: 20},
	}
	extra := map[string]any{
		"codex_5h_used_percent": nil,
		"codex_7d_used_percent": 3.0,
		"codex_7d_reset_at":     "2026-07-20T03:05:00Z",
	}

	applyExtraToUsage(usage, extra, now)

	if usage.FiveHour != nil {
		t.Fatalf("expected stale 5h window to be removed, got %#v", usage.FiveHour)
	}
	if usage.SevenDay == nil || usage.SevenDay.Utilization != 3.0 {
		t.Fatalf("expected weekly window utilization 3, got %#v", usage.SevenDay)
	}
}
