package service

import (
	"context"
	"fmt"
	"log"
	"log/slog"
	"math"
	"net/http"
	"sort"
	"strings"
	"sync"
	"time"

	"github.com/Wei-Shaw/sub2api/internal/pkg/timezone"
	"github.com/Wei-Shaw/sub2api/internal/pkg/usagestats"
	"github.com/Wei-Shaw/sub2api/internal/pkg/xai"
	"github.com/Wei-Shaw/sub2api/internal/ports"
	"golang.org/x/sync/errgroup"
)

type UsageLogRepository = ports.UsageLogRepository

type accountWindowStatsBatchReader interface {
	GetAccountWindowStatsBatch(ctx context.Context, accountIDs []int64, startTime time.Time) (map[int64]*usagestats.AccountStats, error)
}

type accountWindowStatsRangeReader interface {
	GetAccountWindowStatsRange(ctx context.Context, accountID int64, startTime, endTime time.Time) (*usagestats.AccountStats, error)
}

type accountPerformanceStatsBatchReader interface {
	GetAccountPerformanceStatsBatch(ctx context.Context, accountIDs []int64, startTime time.Time) (map[int64]*AccountPerformanceStats, error)
}

// windowStatsCache 缓存从本地数据库查询的窗口统计（requests, tokens, cost）
type windowStatsCache struct {
	stats     map[string]*WindowStats
	timestamp time.Time
}

const windowStatsCacheTTL = time.Minute

// UsageCache 封装账户使用量相关的缓存
type UsageCache struct {
	windowStatsCache sync.Map // accountID -> *windowStatsCache
	externalBridge   sync.Map // accountID -> *externalBridgeUsageCache
}

// NewUsageCache 创建 UsageCache 实例
func NewUsageCache() *UsageCache {
	return &UsageCache{}
}

// WindowStats 窗口期统计
//
// cost: 账号口径费用（total_cost * account_rate_multiplier）
// standard_cost: 标准费用（total_cost，不含倍率）
// user_cost: 用户/API Key 口径费用（actual_cost，受分组倍率影响）
// full_* : 按当前消耗结构外推至 100% 利用率的满额预估（后端统一计算，避免前端 100/util 抖动）
type WindowStats struct {
	Requests     int64   `json:"requests"`
	Tokens       int64   `json:"tokens"`
	Cost         float64 `json:"cost"`
	StandardCost float64 `json:"standard_cost"`
	UserCost     float64 `json:"user_cost"`

	FullRequests     *int64                  `json:"full_requests,omitempty"`
	FullTokens       *int64                  `json:"full_tokens,omitempty"`
	FullCost         *float64                `json:"full_cost,omitempty"`
	FullStandardCost *float64                `json:"full_standard_cost,omitempty"`
	FullUserCost     *float64                `json:"full_user_cost,omitempty"`
	FullEstimate     *FullWindowEstimateMeta `json:"full_estimate,omitempty"`
}

type FullWindowEstimateMeta struct {
	Method          string   `json:"method"`
	Confidence      string   `json:"confidence"`
	SampleCount     int      `json:"sample_count"`
	UsedPercentSpan float64  `json:"used_percent_span"`
	LowerCost       *float64 `json:"lower_cost,omitempty"`
	UpperCost       *float64 `json:"upper_cost,omitempty"`
}

// AccountRequestTypePerformanceStats is a per-account latency summary grouped by request type.
type AccountRequestTypePerformanceStats struct {
	RequestType              string   `json:"request_type"`
	RequestCount             int64    `json:"request_count"`
	AvgDurationMs            *float64 `json:"avg_duration_ms,omitempty"`
	P90DurationMs            *float64 `json:"p90_duration_ms,omitempty"`
	AvgFirstTokenMs          *float64 `json:"avg_first_token_ms,omitempty"`
	P90FirstTokenMs          *float64 `json:"p90_first_token_ms,omitempty"`
	RequestsWithFirstTokenMs int64    `json:"requests_with_first_token_ms"`
	AvgWSConnPickMs          *float64 `json:"avg_ws_conn_pick_ms,omitempty"`
	P90WSConnPickMs          *float64 `json:"p90_ws_conn_pick_ms,omitempty"`
	WSPreflightFailCount     int64    `json:"ws_preflight_fail_count"`
	WSConnReusedCount        int64    `json:"ws_conn_reused_count"`
	WSConnReusedRate         *float64 `json:"ws_conn_reused_rate,omitempty"`
	AvgWSPayloadBytes        *float64 `json:"avg_ws_payload_bytes,omitempty"`
	AvgWSEventCount          *float64 `json:"avg_ws_event_count,omitempty"`
	AvgWSQueueWaitMs         *float64 `json:"avg_ws_queue_wait_ms,omitempty"`
	AvgCompactPayloadBytes   *float64 `json:"avg_compact_payload_bytes,omitempty"`
	CompactRetryCount        int64    `json:"compact_retry_count"`
	CompactClientCanceled    int64    `json:"compact_client_canceled_count"`
}

// AccountPerformanceStats is the lightweight account-list latency snapshot.
type AccountPerformanceStats struct {
	AccountID   int64                                `json:"account_id"`
	WindowHours int                                  `json:"window_hours"`
	Stats       []AccountRequestTypePerformanceStats `json:"stats"`
}

// UsageProgress 使用量进度
type UsageProgress struct {
	Utilization      float64      `json:"utilization"`              // 使用率百分比 (0-100+，100表示100%)
	ResetsAt         *time.Time   `json:"resets_at"`                // 重置时间
	RemainingSeconds int          `json:"remaining_seconds"`        // 距重置剩余秒数
	WindowMinutes    *int         `json:"window_minutes,omitempty"` // 实际上游窗口长度（分钟）；Codex free 可能是 30 天
	WindowLabel      string       `json:"window_label,omitempty"`   // 展示标签，如 7d / 30d / 5h
	WindowStats      *WindowStats `json:"window_stats,omitempty"`   // 窗口期统计（从窗口开始到当前的使用量）
	UsedRequests     int64        `json:"used_requests,omitempty"`
	LimitRequests    int64        `json:"limit_requests,omitempty"`
}

// AntigravityModelQuota Antigravity 单个模型的配额信息
type AntigravityModelQuota struct {
	Utilization int    `json:"utilization"` // 使用率 0-100
	ResetTime   string `json:"reset_time"`  // 重置时间 ISO8601
}

type AntigravityQuotaBucket struct {
	ID                string       `json:"id"`
	Label             string       `json:"label"`
	Window            string       `json:"window,omitempty"`
	RemainingFraction float64      `json:"remaining_fraction"`
	ResetTime         string       `json:"reset_time,omitempty"`
	Description       string       `json:"description,omitempty"`
	WindowStats       *WindowStats `json:"window_stats,omitempty"`
}

type AntigravityQuotaGroup struct {
	ID          string                   `json:"id"`
	Label       string                   `json:"label"`
	Description string                   `json:"description,omitempty"`
	Buckets     []AntigravityQuotaBucket `json:"buckets"`
}

// AntigravityModelDetail Antigravity 单个模型的详细能力信息
type AntigravityModelDetail struct {
	DisplayName        string          `json:"display_name,omitempty"`
	SupportsImages     *bool           `json:"supports_images,omitempty"`
	SupportsThinking   *bool           `json:"supports_thinking,omitempty"`
	ThinkingBudget     *int            `json:"thinking_budget,omitempty"`
	Recommended        *bool           `json:"recommended,omitempty"`
	MaxTokens          *int            `json:"max_tokens,omitempty"`
	MaxOutputTokens    *int            `json:"max_output_tokens,omitempty"`
	SupportedMimeTypes map[string]bool `json:"supported_mime_types,omitempty"`
}

// AICredit 表示 Antigravity 账号的 AI Credits 余额信息。
type AICredit struct {
	CreditType     string  `json:"credit_type,omitempty"`
	Amount         float64 `json:"amount,omitempty"`
	MinimumBalance float64 `json:"minimum_balance,omitempty"`
}

// UsageInfo 账号使用量信息
type UsageInfo struct {
	Source             string         `json:"source,omitempty"`               // "passive" or "active"
	UpdatedAt          *time.Time     `json:"updated_at,omitempty"`           // 更新时间
	FiveHour           *UsageProgress `json:"five_hour"`                      // 5小时窗口
	SevenDay           *UsageProgress `json:"seven_day,omitempty"`            // 7天窗口
	SevenDaySonnet     *UsageProgress `json:"seven_day_sonnet,omitempty"`     // 7天Sonnet窗口
	SevenDayFable      *UsageProgress `json:"seven_day_fable,omitempty"`      // 7天Fable窗口（响应头 7d_oi）
	GeminiSharedDaily  *UsageProgress `json:"gemini_shared_daily,omitempty"`  // Gemini shared pool RPD (Google One / Code Assist)
	GeminiProDaily     *UsageProgress `json:"gemini_pro_daily,omitempty"`     // Gemini Pro 日配额
	GeminiFlashDaily   *UsageProgress `json:"gemini_flash_daily,omitempty"`   // Gemini Flash 日配额
	GeminiSharedMinute *UsageProgress `json:"gemini_shared_minute,omitempty"` // Gemini shared pool RPM (Google One / Code Assist)
	GeminiProMinute    *UsageProgress `json:"gemini_pro_minute,omitempty"`    // Gemini Pro RPM
	GeminiFlashMinute  *UsageProgress `json:"gemini_flash_minute,omitempty"`  // Gemini Flash RPM

	// Antigravity 多模型配额
	AntigravityQuota       map[string]*AntigravityModelQuota `json:"antigravity_quota,omitempty"`
	AntigravityQuotaGroups []AntigravityQuotaGroup           `json:"antigravity_quota_groups,omitempty"`
	AntigravityServerTime  string                            `json:"antigravity_server_time,omitempty"`

	// Grok / xAI 被动额度快照（rate-limit 响应头）
	GrokRequestQuota       *xai.QuotaWindow `json:"grok_request_quota,omitempty"`
	GrokTokenQuota         *xai.QuotaWindow `json:"grok_token_quota,omitempty"`
	GrokRetryAfterSeconds  *int             `json:"grok_retry_after_seconds,omitempty"`
	GrokEntitlementStatus  string           `json:"grok_entitlement_status,omitempty"`
	GrokQuotaSnapshotState string           `json:"grok_quota_snapshot_state,omitempty"`
	GrokLastQuotaProbeAt   string           `json:"grok_last_quota_probe_at,omitempty"`
	GrokLastHeadersSeenAt  string           `json:"grok_last_headers_seen_at,omitempty"`
	GrokLastStatusCode     int              `json:"grok_last_status_code,omitempty"`
	GrokLocalUsage         *WindowStats     `json:"grok_local_usage,omitempty"`
	// GrokFreeTokenLimit is the current Free-tier rolling 24h policy constant
	// (UI/ops can show it even before the first probe returns headers).
	GrokFreeTokenLimit int64 `json:"grok_free_token_limit,omitempty"`
	// GrokBilling 来自 cli-chat-proxy /v1/billing（与 CPAMC 同源）
	GrokBilling *xai.BillingSnapshot `json:"grok_billing,omitempty"`

	ExternalBridge *ExternalBridgeUsage `json:"external_bridge,omitempty"`

	// Antigravity 账号级信息
	SubscriptionTier    string `json:"subscription_tier,omitempty"`     // 归一化订阅等级: FREE/PRO/ULTRA/UNKNOWN
	SubscriptionTierRaw string `json:"subscription_tier_raw,omitempty"` // 上游原始订阅等级名称
	SubscriptionKind    string `json:"subscription_kind,omitempty"`     // 上游订阅来源/购买类型

	// Antigravity 模型详细能力信息（与 antigravity_quota 同 key）
	AntigravityQuotaDetails map[string]*AntigravityModelDetail `json:"antigravity_quota_details,omitempty"`

	// Antigravity AI Credits 余额
	AICredits []AICredit `json:"ai_credits,omitempty"`

	// Antigravity 废弃模型转发规则 (old_model_id -> new_model_id)
	ModelForwardingRules map[string]string `json:"model_forwarding_rules,omitempty"`

	// Antigravity 账号是否被上游禁止 (HTTP 403)
	IsForbidden     bool   `json:"is_forbidden,omitempty"`
	ForbiddenReason string `json:"forbidden_reason,omitempty"`
	ForbiddenType   string `json:"forbidden_type,omitempty"` // "validation" / "violation" / "forbidden"
	ValidationURL   string `json:"validation_url,omitempty"` // 验证/申诉链接

	// 状态标记（从 ForbiddenType / HTTP 错误码推导）
	NeedsVerify bool `json:"needs_verify,omitempty"` // 需要人工验证（forbidden_type=validation）
	IsBanned    bool `json:"is_banned,omitempty"`    // 账号被封（forbidden_type=violation）
	NeedsReauth bool `json:"needs_reauth,omitempty"` // token 失效需重新授权（401）

	// 错误码（机器可读）：forbidden / unauthenticated / rate_limited / network_error
	ErrorCode string `json:"error_code,omitempty"`

	// Mirasim relay 只读额度窗口（GET /v1/limits）。
	// 关键约束（改动前请先读）：
	//   - `mirasim_windows` 是**全部**归一化窗口（含 model_scoped）；其中 `5h` / `7d`
	//     另外通过 WindowKey 映射到兼容字段 `five_hour` / `seven_day`；
	//   - `mirasim_paid` 为 nil 表示上游未给出布尔值（**不是** false）；
	//   - `mirasim_degraded` 只表示**上游显式声明**的降级；本地拉取失败不改该字段，
	//     而是写 `error`（固定类别串）并仍返回 HTTP 200，且不影响账号调度。
	MirasimWindows  []MirasimQuotaWindow `json:"mirasim_windows,omitempty"`
	MirasimPaid     *bool                `json:"mirasim_paid,omitempty"`
	MirasimDegraded bool                 `json:"mirasim_degraded,omitempty"`

	// 获取 usage 时的错误信息（降级返回，而非 500）
	Error string `json:"error,omitempty"`
}

// AccountUsageService 账号使用量查询服务
type AccountUsageService struct {
	accountRepo            AccountRepository
	usageLogRepo           UsageLogRepository
	geminiQuotaService     *GeminiQuotaService
	grokQuotaFetcher       *GrokQuotaFetcher
	mirasimMetadataService MirasimMetadataQuerier
	quotaWindowLedger      *QuotaWindowLedger
	cache                  *UsageCache
}

func (s *AccountUsageService) SetQuotaWindowLedger(ledger *QuotaWindowLedger) {
	if s != nil {
		s.quotaWindowLedger = ledger
	}
}

// NewAccountUsageService 创建AccountUsageService实例
func NewAccountUsageService(
	accountRepo AccountRepository,
	usageLogRepo UsageLogRepository,
	geminiQuotaService *GeminiQuotaService,
	grokQuotaFetcher *GrokQuotaFetcher,
	cache *UsageCache,
) *AccountUsageService {
	return &AccountUsageService{
		accountRepo:        accountRepo,
		usageLogRepo:       usageLogRepo,
		geminiQuotaService: geminiQuotaService,
		grokQuotaFetcher:   grokQuotaFetcher,
		cache:              cache,
	}
}

// SetMirasimMetadataService 注入 mirasim 只读元数据客户端（roster / limits），
func (s *AccountUsageService) SetMirasimMetadataService(service MirasimMetadataQuerier) {
	if s != nil {
		s.mirasimMetadataService = service
	}
}

// GetUsage 获取账号使用量
// API Key / 外接上游账号：被动快照 + 本地统计；不支持官方主动用量查询。
func (s *AccountUsageService) GetUsage(ctx context.Context, accountID int64, force ...bool) (*UsageInfo, error) {
	forceProbe := len(force) > 0 && force[0]

	account, err := s.accountRepo.GetByID(ctx, accountID)
	if err != nil {
		return nil, fmt.Errorf("get account failed: %w", err)
	}
	if err := rejectRetiredSupplyAccount(account); err != nil {
		return nil, err
	}

	if account.Platform == PlatformOpenAI {
		// A passive snapshot is not evidence that upstream authentication recovered.
		return s.getOpenAIUsage(ctx, account)
	}

	if account.Platform == PlatformGemini {
		return s.getGeminiUsage(ctx, account)
	}

	if account.Platform == PlatformGrok {
		return s.getGrokUsage(ctx, account)
	}

	if account.IsExternalBridge() {
		usage, err := s.getExternalBridgeUsage(ctx, account, forceProbe)
		if err == nil {
			s.tryClearRecoverableAccountError(ctx, account)
		}
		return usage, err
	}

	if mirasimRelayAccountCandidate(account) {
		usage, err := s.getMirasimUsage(ctx, account, forceProbe)
		if err == nil && usage != nil && usage.Error == "" {
			s.tryClearRecoverableAccountError(ctx, account)
		}
		return usage, err
	}

	return nil, fmt.Errorf("account type %s does not support usage query", account.Type)
}

func (s *AccountUsageService) getOpenAIUsage(ctx context.Context, account *Account) (*UsageInfo, error) {
	now := time.Now()
	usage := &UsageInfo{UpdatedAt: &now}

	if account == nil {
		return usage, nil
	}

	applyExtraToUsage(usage, account.Extra, now)
	observedAt := codexUsageObservedAt(account.Extra, now)
	usage.UpdatedAt = &observedAt

	if s.usageLogRepo == nil {
		return usage, nil
	}

	s.attachOpenAIObservedWindowStats(ctx, account.ID, "5h", usage.FiveHour, 5*time.Hour, observedAt, now)
	s.attachOpenAIObservedWindowStats(ctx, account.ID, "7d", usage.SevenDay, 7*24*time.Hour, observedAt, now)

	return usage, nil
}

func codexUsageObservedAt(extra map[string]any, fallback time.Time) time.Time {
	if raw, ok := extra["codex_usage_updated_at"]; ok {
		if observedAt, err := parseTime(fmt.Sprint(raw)); err == nil && !observedAt.After(fallback) {
			return observedAt
		}
	}
	return fallback
}

func (s *AccountUsageService) attachOpenAIObservedWindowStats(ctx context.Context, accountID int64, kind string, progress *UsageProgress, fallbackWindow time.Duration, observedAt, now time.Time) {
	if s == nil || s.usageLogRepo == nil || progress == nil {
		return
	}
	start := codexWindowStatsStart(progress, fallbackWindow, now)
	end := observedAt
	if end.IsZero() || end.After(now) {
		end = now
	}
	if end.Before(start) {
		end = now
	}
	var (
		stats *usagestats.AccountStats
		err   error
	)
	if rangeReader, ok := s.usageLogRepo.(accountWindowStatsRangeReader); ok {
		stats, err = rangeReader.GetAccountWindowStatsRange(ctx, accountID, start, end)
	} else {
		stats, err = s.usageLogRepo.GetAccountWindowStats(ctx, accountID, start)
	}
	if err != nil {
		return
	}
	progress.WindowStats = windowStatsFromAccountStats(stats)
	if s.quotaWindowLedger == nil {
		attachFullWindowEstimate(progress.WindowStats, progress.Utilization)
		return
	}
	if err := s.quotaWindowLedger.RecordUsageObservation(ctx, accountID, kind, end, progress.Utilization, progress.WindowStats); err != nil {
		slog.Warn("quota_usage_observation_failed", "account_id", accountID, "kind", kind, "error", err)
	}
	observations, err := s.quotaWindowLedger.ListOpenWindowObservations(ctx, accountID, kind, 120)
	if err != nil {
		slog.Warn("quota_usage_observation_list_failed", "account_id", accountID, "kind", kind, "error", err)
		attachFullWindowEstimate(progress.WindowStats, progress.Utilization)
		return
	}
	attachFullWindowEstimateFromObservations(progress.WindowStats, progress.Utilization, observations)
}

func extractOpenAICodexProbeUpdates(resp *http.Response) (map[string]any, error) {
	if resp == nil {
		return nil, nil
	}
	if snapshot := ParseCodexRateLimitHeaders(resp.Header); snapshot != nil {
		return buildCodexUsageExtraUpdates(snapshot, time.Now()), nil
	}
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return nil, fmt.Errorf("openai codex probe returned status %d", resp.StatusCode)
	}
	return nil, nil
}

func mergeAccountExtra(account *Account, updates map[string]any) {
	if account == nil || len(updates) == 0 {
		return
	}
	if account.Extra == nil {
		account.Extra = make(map[string]any, len(updates))
	}
	for k, v := range updates {
		account.Extra[k] = v
	}
}

// applyExtraToUsage rebuilds the codex 5h/7d windows in usage from the
// account's Extra map.
func applyExtraToUsage(usage *UsageInfo, extra map[string]any, now time.Time) {
	if usage == nil {
		return
	}
	usage.FiveHour = buildCodexUsageProgressFromExtra(extra, "5h", now)
	usage.SevenDay = buildCodexUsageProgressFromExtra(extra, "7d", now)
}

func (s *AccountUsageService) getGeminiUsage(ctx context.Context, account *Account) (*UsageInfo, error) {
	now := time.Now()
	usage := &UsageInfo{
		UpdatedAt: &now,
	}

	if s.geminiQuotaService == nil || s.usageLogRepo == nil {
		return usage, nil
	}

	quota, ok := s.geminiQuotaService.QuotaForAccount(ctx, account)
	if !ok {
		return usage, nil
	}

	dayStart := geminiDailyWindowStart(now)
	stats, err := s.usageLogRepo.GetModelStatsWithFilters(ctx, dayStart, now, 0, 0, account.ID, 0, nil, nil, nil)
	if err != nil {
		return nil, fmt.Errorf("get gemini usage stats failed: %w", err)
	}

	dayTotals := geminiAggregateUsage(stats)
	dailyResetAt := geminiDailyResetTime(now)

	// Daily window (RPD)
	if quota.SharedRPD > 0 {
		totalReq := dayTotals.ProRequests + dayTotals.FlashRequests
		totalTokens := dayTotals.ProTokens + dayTotals.FlashTokens
		totalCost := dayTotals.ProCost + dayTotals.FlashCost
		usage.GeminiSharedDaily = buildGeminiUsageProgress(totalReq, quota.SharedRPD, dailyResetAt, totalTokens, totalCost, now)
	} else {
		usage.GeminiProDaily = buildGeminiUsageProgress(dayTotals.ProRequests, quota.ProRPD, dailyResetAt, dayTotals.ProTokens, dayTotals.ProCost, now)
		usage.GeminiFlashDaily = buildGeminiUsageProgress(dayTotals.FlashRequests, quota.FlashRPD, dailyResetAt, dayTotals.FlashTokens, dayTotals.FlashCost, now)
	}

	// Minute window (RPM) - fixed-window approximation: current minute [truncate(now), truncate(now)+1m)
	minuteStart := now.Truncate(time.Minute)
	minuteResetAt := minuteStart.Add(time.Minute)
	minuteStats, err := s.usageLogRepo.GetModelStatsWithFilters(ctx, minuteStart, now, 0, 0, account.ID, 0, nil, nil, nil)
	if err != nil {
		return nil, fmt.Errorf("get gemini minute usage stats failed: %w", err)
	}
	minuteTotals := geminiAggregateUsage(minuteStats)

	if quota.SharedRPM > 0 {
		totalReq := minuteTotals.ProRequests + minuteTotals.FlashRequests
		totalTokens := minuteTotals.ProTokens + minuteTotals.FlashTokens
		totalCost := minuteTotals.ProCost + minuteTotals.FlashCost
		usage.GeminiSharedMinute = buildGeminiUsageProgress(totalReq, quota.SharedRPM, minuteResetAt, totalTokens, totalCost, now)
	} else {
		usage.GeminiProMinute = buildGeminiUsageProgress(minuteTotals.ProRequests, quota.ProRPM, minuteResetAt, minuteTotals.ProTokens, minuteTotals.ProCost, now)
		usage.GeminiFlashMinute = buildGeminiUsageProgress(minuteTotals.FlashRequests, quota.FlashRPM, minuteResetAt, minuteTotals.FlashTokens, minuteTotals.FlashCost, now)
	}
	attachFullWindowEstimates(usage)

	return usage, nil
}

func (s *AccountUsageService) getGrokUsage(ctx context.Context, account *Account) (*UsageInfo, error) {
	if s.grokQuotaFetcher == nil {
		now := time.Now()
		return &UsageInfo{UpdatedAt: &now}, nil
	}
	usage := s.grokQuotaFetcher.BuildUsageInfo(account)
	if usage.GrokQuotaSnapshotState == "" {
		switch {
		case usage.GrokBilling != nil && usage.GrokBilling.HasData():
			usage.GrokQuotaSnapshotState = "billing"
		case usage.ErrorCode == "quota_unknown":
			usage.GrokQuotaSnapshotState = "unknown_until_first_response"
		default:
			usage.GrokQuotaSnapshotState = "observed"
		}
	}

	if s.usageLogRepo != nil && account != nil {
		var stats *usagestats.AccountStats
		var err error
		if startTime, ok := grokBillingWindowStart(usage.GrokBilling, time.Now()); ok {
			stats, err = s.usageLogRepo.GetAccountWindowStats(ctx, account.ID, startTime)
		} else {
			stats, err = s.usageLogRepo.GetAccountTodayStats(ctx, account.ID)
		}
		if err == nil && stats != nil {
			usage.GrokLocalUsage = windowStatsFromAccountStats(stats)
			if usage.GrokBilling != nil && usage.GrokBilling.UsagePercent != nil {
				attachFullWindowEstimate(usage.GrokLocalUsage, *usage.GrokBilling.UsagePercent)
			}
		}
	}

	enrichUsageWithAccountError(usage, account)
	return usage, nil
}

// grokBillingWindowStart returns the start of the official weekly billing
// window so local usage and the upstream utilization percentage describe the
// same period. Invalid or future timestamps deliberately fall back to the
// existing today-stat behavior instead of producing a misleading projection.
func grokBillingWindowStart(billing *xai.BillingSnapshot, now time.Time) (time.Time, bool) {
	if billing == nil || !strings.EqualFold(strings.TrimSpace(billing.PeriodType), "weekly") {
		return time.Time{}, false
	}
	start, err := time.Parse(time.RFC3339, strings.TrimSpace(billing.PeriodStart))
	if err != nil || start.After(now) {
		return time.Time{}, false
	}
	return start, true
}

func enrichUsageWithAccountError(info *UsageInfo, account *Account) {
	if info == nil || account == nil || account.Status != StatusError {
		return
	}
	msg := strings.ToLower(account.ErrorMessage)
	if !strings.Contains(msg, "403") && !strings.Contains(msg, "forbidden") &&
		!strings.Contains(msg, "violation") && !strings.Contains(msg, "validation") {
		return
	}
	fbType := classifyForbiddenType(account.ErrorMessage)
	info.IsForbidden = true
	info.ForbiddenType = fbType
	info.ForbiddenReason = account.ErrorMessage
	info.NeedsVerify = fbType == forbiddenTypeValidation
	info.IsBanned = fbType == forbiddenTypeViolation
	info.ValidationURL = extractValidationURL(account.ErrorMessage)
	info.ErrorCode = errorCodeForbidden
	info.NeedsReauth = false
}

// addWindowStats 为 usage 数据添加窗口期统计
// 使用独立缓存（1 分钟），与 API 缓存分离
func (s *AccountUsageService) addWindowStats(ctx context.Context, account *Account, usage *UsageInfo) {
	// 修复：即使 FiveHour 为 nil，也要尝试获取统计数据
	// 因为 SevenDay/SevenDaySonnet/SevenDayFable 可能需要
	if usage.FiveHour == nil && usage.SevenDay == nil && usage.SevenDaySonnet == nil && usage.SevenDayFable == nil {
		return
	}

	// 检查窗口统计缓存（1 分钟）
	var statsByWindow map[string]*WindowStats
	if cached, ok := s.cache.windowStatsCache.Load(account.ID); ok {
		if cache, ok := cached.(*windowStatsCache); ok && time.Since(cache.timestamp) < windowStatsCacheTTL {
			statsByWindow = cache.stats
		}
	}

	if statsByWindow == nil {
		statsByWindow = make(map[string]*WindowStats)
		now := time.Now()
		windows := []struct {
			key      string
			progress *UsageProgress
			fallback time.Duration
		}{
			{"5h", usage.FiveHour, 5 * time.Hour},
			{"7d", usage.SevenDay, 7 * 24 * time.Hour},
			{"7d-sonnet", usage.SevenDaySonnet, 7 * 24 * time.Hour},
			{"7d-fable", usage.SevenDayFable, 7 * 24 * time.Hour},
		}
		for _, window := range windows {
			if window.progress == nil {
				continue
			}
			start := codexWindowStatsStart(window.progress, window.fallback, now)
			stats, err := s.usageLogRepo.GetAccountWindowStats(ctx, account.ID, start)
			if err != nil {
				log.Printf("Failed to get %s window stats for account %d: %v", window.key, account.ID, err)
				continue
			}
			statsByWindow[window.key] = windowStatsFromAccountStats(stats)
		}
		s.cache.windowStatsCache.Store(account.ID, &windowStatsCache{
			stats:     statsByWindow,
			timestamp: time.Now(),
		})
	}

	assignments := []struct {
		key      string
		progress *UsageProgress
	}{{"5h", usage.FiveHour}, {"7d", usage.SevenDay}, {"7d-sonnet", usage.SevenDaySonnet}, {"7d-fable", usage.SevenDayFable}}
	for _, assignment := range assignments {
		if assignment.progress != nil && statsByWindow[assignment.key] != nil {
			copied := *statsByWindow[assignment.key]
			assignment.progress.WindowStats = &copied
		}
	}
	attachFullWindowEstimates(usage)
}

// GetTodayStats 获取账号今日统计
func (s *AccountUsageService) GetTodayStats(ctx context.Context, accountID int64) (*WindowStats, error) {
	stats, err := s.usageLogRepo.GetAccountTodayStats(ctx, accountID)
	if err != nil {
		return nil, fmt.Errorf("get today stats failed: %w", err)
	}

	return &WindowStats{
		Requests:     stats.Requests,
		Tokens:       stats.Tokens,
		Cost:         stats.Cost,
		StandardCost: stats.StandardCost,
		UserCost:     stats.UserCost,
	}, nil
}

// GetTodayStatsBatch 批量获取账号今日统计，优先走批量 SQL，失败时回退单账号查询。
func (s *AccountUsageService) GetTodayStatsBatch(ctx context.Context, accountIDs []int64) (map[int64]*WindowStats, error) {
	uniqueIDs := make([]int64, 0, len(accountIDs))
	seen := make(map[int64]struct{}, len(accountIDs))
	for _, accountID := range accountIDs {
		if accountID <= 0 {
			continue
		}
		if _, exists := seen[accountID]; exists {
			continue
		}
		seen[accountID] = struct{}{}
		uniqueIDs = append(uniqueIDs, accountID)
	}

	result := make(map[int64]*WindowStats, len(uniqueIDs))
	if len(uniqueIDs) == 0 {
		return result, nil
	}

	startTime := timezone.Today()
	if batchReader, ok := s.usageLogRepo.(accountWindowStatsBatchReader); ok {
		statsByAccount, err := batchReader.GetAccountWindowStatsBatch(ctx, uniqueIDs, startTime)
		if err == nil {
			for _, accountID := range uniqueIDs {
				result[accountID] = windowStatsFromAccountStats(statsByAccount[accountID])
			}
			return result, nil
		}
	}

	var mu sync.Mutex
	g, gctx := errgroup.WithContext(ctx)
	g.SetLimit(8)

	for _, accountID := range uniqueIDs {
		id := accountID
		g.Go(func() error {
			stats, err := s.usageLogRepo.GetAccountWindowStats(gctx, id, startTime)
			if err != nil {
				return nil
			}
			mu.Lock()
			result[id] = windowStatsFromAccountStats(stats)
			mu.Unlock()
			return nil
		})
	}

	_ = g.Wait()

	for _, accountID := range uniqueIDs {
		if _, ok := result[accountID]; !ok {
			result[accountID] = &WindowStats{}
		}
	}
	return result, nil
}

// GetPerformanceStatsBatch 批量获取账号最近 windowHours 小时的请求耗时统计。
func (s *AccountUsageService) GetPerformanceStatsBatch(ctx context.Context, accountIDs []int64, windowHours int) (map[int64]*AccountPerformanceStats, error) {
	uniqueIDs := make([]int64, 0, len(accountIDs))
	seen := make(map[int64]struct{}, len(accountIDs))
	for _, accountID := range accountIDs {
		if accountID <= 0 {
			continue
		}
		if _, exists := seen[accountID]; exists {
			continue
		}
		seen[accountID] = struct{}{}
		uniqueIDs = append(uniqueIDs, accountID)
	}

	if windowHours <= 0 {
		windowHours = 24
	}
	if windowHours > 168 {
		windowHours = 168
	}

	result := make(map[int64]*AccountPerformanceStats, len(uniqueIDs))
	for _, accountID := range uniqueIDs {
		result[accountID] = &AccountPerformanceStats{
			AccountID:   accountID,
			WindowHours: windowHours,
			Stats:       []AccountRequestTypePerformanceStats{},
		}
	}
	if len(uniqueIDs) == 0 {
		return result, nil
	}

	startTime := time.Now().Add(-time.Duration(windowHours) * time.Hour)
	if batchReader, ok := s.usageLogRepo.(accountPerformanceStatsBatchReader); ok {
		statsByAccount, err := batchReader.GetAccountPerformanceStatsBatch(ctx, uniqueIDs, startTime)
		if err == nil {
			for _, accountID := range uniqueIDs {
				if stats := statsByAccount[accountID]; stats != nil {
					stats.AccountID = accountID
					stats.WindowHours = windowHours
					result[accountID] = stats
				}
			}
			return result, nil
		}
	}

	var mu sync.Mutex
	g, gctx := errgroup.WithContext(ctx)
	g.SetLimit(8)

	for _, accountID := range uniqueIDs {
		id := accountID
		g.Go(func() error {
			logs, _, err := s.usageLogRepo.ListByAccountAndTimeRange(gctx, id, startTime, time.Now())
			if err != nil {
				return nil
			}
			stats := buildAccountPerformanceStatsFromLogs(id, windowHours, logs)
			mu.Lock()
			result[id] = stats
			mu.Unlock()
			return nil
		})
	}

	_ = g.Wait()
	return result, nil
}

func buildAccountPerformanceStatsFromLogs(accountID int64, windowHours int, logs []UsageLog) *AccountPerformanceStats {
	type requestTypeBucket struct {
		durations             []int
		firstTokens           []int
		wsConnPickMs          []int
		wsPayloadBytes        []int64
		wsEventCounts         []int
		wsQueueWaitMs         []int
		wsPreflightFailCount  int64
		wsConnReusedCount     int64
		wsConnReusedMetricCnt int64
		compactPayloadBytes   []int64
		compactRetryCount     int64
		compactClientCanceled int64
	}

	buckets := map[RequestType]*requestTypeBucket{
		RequestTypeStream:  {},
		RequestTypeWSV2:    {},
		RequestTypeCompact: {},
	}
	for _, usageLog := range logs {
		requestType := usageLog.EffectiveRequestType()
		if requestType != RequestTypeStream && requestType != RequestTypeWSV2 && requestType != RequestTypeCompact {
			continue
		}
		if usageLog.DurationMs == nil {
			continue
		}
		bucket := buckets[requestType]
		bucket.durations = append(bucket.durations, *usageLog.DurationMs)
		if usageLog.FirstTokenMs != nil {
			bucket.firstTokens = append(bucket.firstTokens, *usageLog.FirstTokenMs)
		}
		if usageLog.WSConnPickMs != nil {
			bucket.wsConnPickMs = append(bucket.wsConnPickMs, *usageLog.WSConnPickMs)
		}
		if usageLog.WSPayloadBytes != nil {
			bucket.wsPayloadBytes = append(bucket.wsPayloadBytes, *usageLog.WSPayloadBytes)
		}
		if usageLog.WSEventCount != nil {
			bucket.wsEventCounts = append(bucket.wsEventCounts, *usageLog.WSEventCount)
		}
		if usageLog.WSQueueWaitMs != nil {
			bucket.wsQueueWaitMs = append(bucket.wsQueueWaitMs, *usageLog.WSQueueWaitMs)
		}
		if usageLog.WSPreflightFailCount != nil {
			bucket.wsPreflightFailCount += int64(*usageLog.WSPreflightFailCount)
		}
		if usageLog.WSConnReused != nil {
			bucket.wsConnReusedMetricCnt++
			if *usageLog.WSConnReused {
				bucket.wsConnReusedCount++
			}
		}
		if usageLog.CompactPayloadBytes != nil {
			bucket.compactPayloadBytes = append(bucket.compactPayloadBytes, *usageLog.CompactPayloadBytes)
		}
		if usageLog.CompactRetryCount != nil {
			bucket.compactRetryCount += int64(*usageLog.CompactRetryCount)
		}
		if usageLog.CompactClientCanceled != nil && *usageLog.CompactClientCanceled {
			bucket.compactClientCanceled++
		}
	}

	stats := make([]AccountRequestTypePerformanceStats, 0, len(buckets))
	for _, requestType := range []RequestType{RequestTypeWSV2, RequestTypeStream, RequestTypeCompact} {
		bucket := buckets[requestType]
		if len(bucket.durations) == 0 {
			continue
		}
		stat := AccountRequestTypePerformanceStats{
			RequestType:              requestType.String(),
			RequestCount:             int64(len(bucket.durations)),
			AvgDurationMs:            float64PtrFromIntAverage(bucket.durations),
			P90DurationMs:            float64PtrFromIntP90(bucket.durations),
			AvgFirstTokenMs:          float64PtrFromIntAverage(bucket.firstTokens),
			P90FirstTokenMs:          float64PtrFromIntP90(bucket.firstTokens),
			RequestsWithFirstTokenMs: int64(len(bucket.firstTokens)),
			AvgWSConnPickMs:          float64PtrFromIntAverage(bucket.wsConnPickMs),
			P90WSConnPickMs:          float64PtrFromIntP90(bucket.wsConnPickMs),
			WSPreflightFailCount:     bucket.wsPreflightFailCount,
			WSConnReusedCount:        bucket.wsConnReusedCount,
			WSConnReusedRate:         float64PtrFromRatio(bucket.wsConnReusedCount, bucket.wsConnReusedMetricCnt),
			AvgWSPayloadBytes:        float64PtrFromInt64Average(bucket.wsPayloadBytes),
			AvgWSEventCount:          float64PtrFromIntAverage(bucket.wsEventCounts),
			AvgWSQueueWaitMs:         float64PtrFromIntAverage(bucket.wsQueueWaitMs),
			AvgCompactPayloadBytes:   float64PtrFromInt64Average(bucket.compactPayloadBytes),
			CompactRetryCount:        bucket.compactRetryCount,
			CompactClientCanceled:    bucket.compactClientCanceled,
		}
		stats = append(stats, stat)
	}

	return &AccountPerformanceStats{
		AccountID:   accountID,
		WindowHours: windowHours,
		Stats:       stats,
	}
}

func float64PtrFromIntAverage(values []int) *float64 {
	if len(values) == 0 {
		return nil
	}
	var total int64
	for _, value := range values {
		total += int64(value)
	}
	avg := float64(total) / float64(len(values))
	return &avg
}

func float64PtrFromInt64Average(values []int64) *float64 {
	if len(values) == 0 {
		return nil
	}
	var total int64
	for _, value := range values {
		total += value
	}
	avg := float64(total) / float64(len(values))
	return &avg
}

func float64PtrFromRatio(numerator, denominator int64) *float64 {
	if denominator <= 0 {
		return nil
	}
	ratio := float64(numerator) / float64(denominator)
	return &ratio
}

func float64PtrFromIntP90(values []int) *float64 {
	if len(values) == 0 {
		return nil
	}
	sorted := append([]int(nil), values...)
	sort.Ints(sorted)
	index := int(float64(len(sorted))*0.9 + 0.5)
	if index < 1 {
		index = 1
	}
	if index > len(sorted) {
		index = len(sorted)
	}
	p90 := float64(sorted[index-1])
	return &p90
}

func windowStatsFromAccountStats(stats *usagestats.AccountStats) *WindowStats {
	if stats == nil {
		return &WindowStats{}
	}
	return &WindowStats{
		Requests:     stats.Requests,
		Tokens:       stats.Tokens,
		Cost:         stats.Cost,
		StandardCost: stats.StandardCost,
		UserCost:     stats.UserCost,
	}
}

// attachFullWindowEstimate is the low-confidence compatibility fallback used
// until enough window-aligned observations exist.
func attachFullWindowEstimate(stats *WindowStats, utilization float64) {
	if stats == nil {
		return
	}
	// 清空旧预估，防止缓存复用脏字段
	stats.FullRequests = nil
	stats.FullTokens = nil
	stats.FullCost = nil
	stats.FullStandardCost = nil
	stats.FullUserCost = nil
	stats.FullEstimate = nil

	utilization = roundUsagePercent2(utilization)
	if utilization < 5 || utilization > 100 {
		stats.FullEstimate = &FullWindowEstimateMeta{Method: "insufficient", Confidence: "insufficient"}
		return
	}
	if stats.Requests <= 0 && stats.Tokens <= 0 {
		return
	}
	factor := 100.0 / utilization
	req := int64(math.Round(float64(stats.Requests) * factor))
	tok := int64(math.Round(float64(stats.Tokens) * factor))
	cost := math.Round(stats.Cost*factor*100) / 100
	std := math.Round(stats.StandardCost*factor*100) / 100
	user := math.Round(stats.UserCost*factor*100) / 100
	stats.FullRequests = &req
	stats.FullTokens = &tok
	stats.FullCost = &cost
	stats.FullStandardCost = &std
	stats.FullUserCost = &user
	lower, upper := estimateCostBounds(stats.Cost, utilization, 0.5)
	stats.FullEstimate = &FullWindowEstimateMeta{
		Method:          "cumulative",
		Confidence:      "low",
		SampleCount:     1,
		UsedPercentSpan: utilization,
		LowerCost:       &lower,
		UpperCost:       &upper,
	}
}

func attachFullWindowEstimateFromObservations(stats *WindowStats, utilization float64, observations []*AccountQuotaUsageObservation) {
	utilization = roundUsagePercent2(utilization)
	attachFullWindowEstimate(stats, utilization)
	if stats == nil || utilization < 5 || len(observations) < 2 {
		if stats != nil && stats.FullEstimate != nil {
			stats.FullEstimate.SampleCount = len(observations)
		}
		return
	}
	latest := observations[len(observations)-1]
	if latest == nil {
		return
	}
	// Rolling windows may decrease while their reset timestamp remains stable as
	// old usage ages out. Samples before the latest decrease describe a different
	// consumption segment and must not be projected together with the new one.
	segmentStart := 0
	for i := 1; i < len(observations); i++ {
		previous, current := observations[i-1], observations[i]
		if previous != nil && current != nil && current.UsedPercent < previous.UsedPercent {
			segmentStart = i
		}
	}
	observations = observations[segmentStart:]
	latest = observations[len(observations)-1]
	if len(observations) < 2 {
		stats.FullRequests = nil
		stats.FullTokens = nil
		stats.FullCost = nil
		stats.FullStandardCost = nil
		stats.FullUserCost = nil
		stats.FullEstimate = &FullWindowEstimateMeta{Method: "insufficient", Confidence: "insufficient", SampleCount: len(observations)}
		return
	}
	var baseline *AccountQuotaUsageObservation
	for _, candidate := range observations[:len(observations)-1] {
		if candidate == nil || !candidate.ObservedAt.Before(latest.ObservedAt) {
			continue
		}
		span := latest.UsedPercent - candidate.UsedPercent
		if span < 5 || latest.AccountCost < candidate.AccountCost || latest.StandardCost < candidate.StandardCost || latest.UserCost < candidate.UserCost || latest.Requests < candidate.Requests || latest.Tokens < candidate.Tokens {
			continue
		}
		if baseline == nil || candidate.UsedPercent < baseline.UsedPercent {
			baseline = candidate
		}
	}
	if baseline == nil {
		if stats.FullEstimate != nil {
			stats.FullEstimate.SampleCount = len(observations)
		}
		return
	}
	span := latest.UsedPercent - baseline.UsedPercent
	factor := 100 / span
	req := int64(math.Round(float64(latest.Requests-baseline.Requests) * factor))
	tok := int64(math.Round(float64(latest.Tokens-baseline.Tokens) * factor))
	costDelta := latest.AccountCost - baseline.AccountCost
	cost := math.Round(costDelta*factor*100) / 100
	std := math.Round((latest.StandardCost-baseline.StandardCost)*factor*100) / 100
	user := math.Round((latest.UserCost-baseline.UserCost)*factor*100) / 100
	stats.FullRequests = &req
	stats.FullTokens = &tok
	stats.FullCost = &cost
	stats.FullStandardCost = &std
	stats.FullUserCost = &user
	confidence := "medium"
	if span >= 20 {
		confidence = "high"
	}
	lower, upper := estimateCostBounds(costDelta, span, 1)
	stats.FullEstimate = &FullWindowEstimateMeta{
		Method:          "incremental",
		Confidence:      confidence,
		SampleCount:     len(observations),
		UsedPercentSpan: span,
		LowerCost:       &lower,
		UpperCost:       &upper,
	}
}

func estimateCostBounds(costDelta, usedSpan, quantizationError float64) (float64, float64) {
	if costDelta < 0 || usedSpan <= 0 {
		return 0, 0
	}
	lowerDenominator := usedSpan + quantizationError
	upperDenominator := usedSpan - quantizationError
	if upperDenominator <= 0 {
		upperDenominator = usedSpan
	}
	lower := math.Round(costDelta*100/lowerDenominator*100) / 100
	upper := math.Round(costDelta*100/upperDenominator*100) / 100
	return lower, upper
}

// attachFullWindowEstimates 给 UsageInfo 各进度条的 window_stats 填满额预估。
func attachFullWindowEstimates(usage *UsageInfo) {
	if usage == nil {
		return
	}
	progresses := []*UsageProgress{
		usage.FiveHour, usage.SevenDay, usage.SevenDaySonnet, usage.SevenDayFable,
		usage.GeminiSharedDaily, usage.GeminiProDaily, usage.GeminiFlashDaily,
		usage.GeminiSharedMinute, usage.GeminiProMinute, usage.GeminiFlashMinute,
	}
	for _, progress := range progresses {
		if progress != nil && progress.WindowStats != nil {
			attachFullWindowEstimate(progress.WindowStats, progress.Utilization)
		}
	}
}

func buildCodexUsageProgressFromExtra(extra map[string]any, window string, now time.Time) *UsageProgress {
	if len(extra) == 0 {
		return nil
	}

	var (
		usedPercentKey   string
		resetAfterKey    string
		resetAtKey       string
		windowMinutesKey string
		defaultMinutes   int
	)

	switch window {
	case "5h":
		usedPercentKey = "codex_5h_used_percent"
		resetAfterKey = "codex_5h_reset_after_seconds"
		resetAtKey = "codex_5h_reset_at"
		windowMinutesKey = "codex_5h_window_minutes"
		defaultMinutes = 300
	case "7d":
		// 字段名历史叫 7d，但上游可能下发 30 天滚动窗（free 等）
		usedPercentKey = "codex_7d_used_percent"
		resetAfterKey = "codex_7d_reset_after_seconds"
		resetAtKey = "codex_7d_reset_at"
		windowMinutesKey = "codex_7d_window_minutes"
		defaultMinutes = 10080
	default:
		return nil
	}

	usedRaw, ok := extra[usedPercentKey]
	if !ok || usedRaw == nil {
		return nil
	}

	progress := &UsageProgress{Utilization: roundUsagePercent2(parseExtraFloat64(usedRaw))}
	mins := defaultMinutes
	if windowMinutesKey != "" {
		if m := parseExtraInt(extra[windowMinutesKey]); m > 0 {
			mins = m
		} else if primary := parseExtraInt(extra["codex_primary_window_minutes"]); primary > 0 && window == "7d" {
			mins = primary
		}
	}
	if mins > 0 {
		m := mins
		progress.WindowMinutes = &m
		_, progress.WindowLabel = classifyQuotaWindow(window, mins)
	} else {
		progress.WindowLabel = window
	}
	if resetAtRaw, ok := extra[resetAtKey]; ok {
		if resetAt, err := parseTime(fmt.Sprint(resetAtRaw)); err == nil {
			progress.ResetsAt = &resetAt
			progress.RemainingSeconds = int(time.Until(resetAt).Seconds())
			if progress.RemainingSeconds < 0 {
				progress.RemainingSeconds = 0
			}
		}
	}
	if progress.ResetsAt == nil {
		if resetAfterSeconds := parseExtraInt(extra[resetAfterKey]); resetAfterSeconds > 0 {
			base := now
			if updatedAtRaw, ok := extra["codex_usage_updated_at"]; ok {
				if updatedAt, err := parseTime(fmt.Sprint(updatedAtRaw)); err == nil {
					base = updatedAt
				}
			}
			resetAt := base.Add(time.Duration(resetAfterSeconds) * time.Second)
			progress.ResetsAt = &resetAt
			progress.RemainingSeconds = int(time.Until(resetAt).Seconds())
			if progress.RemainingSeconds < 0 {
				progress.RemainingSeconds = 0
			}
		}
	}

	// 窗口已过期（resetAt 在 now 之前）→ 额度已重置，归零
	if progress.ResetsAt != nil && !now.Before(*progress.ResetsAt) {
		progress.Utilization = 0
	}

	return progress
}

func codexWindowStatsStart(progress *UsageProgress, fallbackWindow time.Duration, now time.Time) time.Time {
	window := fallbackWindow
	// Prefer upstream-reported window length (e.g. Devin daily=24h mapped into five_hour).
	if progress != nil && progress.WindowMinutes != nil && *progress.WindowMinutes > 0 {
		window = time.Duration(*progress.WindowMinutes) * time.Minute
	}
	if progress != nil && progress.ResetsAt != nil && now.Before(*progress.ResetsAt) {
		return progress.ResetsAt.Add(-window)
	}
	return now.Add(-window)
}

func (s *AccountUsageService) GetAccountUsageStats(ctx context.Context, accountID int64, startTime, endTime time.Time) (*usagestats.AccountUsageStatsResponse, error) {
	stats, err := s.usageLogRepo.GetAccountUsageStats(ctx, accountID, startTime, endTime)
	if err != nil {
		return nil, fmt.Errorf("get account usage stats failed: %w", err)
	}
	return stats, nil
}

// parseTime 尝试多种格式解析时间
func parseTime(s string) (time.Time, error) {
	formats := []string{
		time.RFC3339,
		time.RFC3339Nano,
		"2006-01-02T15:04:05Z",
		"2006-01-02T15:04:05.000Z",
	}
	for _, format := range formats {
		if t, err := time.Parse(format, s); err == nil {
			return t, nil
		}
	}
	return time.Time{}, fmt.Errorf("unable to parse time: %s", s)
}

func (s *AccountUsageService) tryClearRecoverableAccountError(ctx context.Context, account *Account) {
	if account == nil || account.Status != StatusError {
		return
	}

	msg := strings.ToLower(strings.TrimSpace(account.ErrorMessage))
	if msg == "" {
		return
	}

	if !strings.Contains(msg, "token refresh failed") &&
		!strings.Contains(msg, "invalid_client") &&
		!strings.Contains(msg, "missing_project_id") &&
		!strings.Contains(msg, "unauthenticated") {
		return
	}

	if err := s.accountRepo.ClearError(ctx, account.ID); err != nil {
		log.Printf("[usage] failed to clear recoverable account error for account %d: %v", account.ID, err)
		return
	}

	account.Status = StatusActive
	account.ErrorMessage = ""
}

func buildGeminiUsageProgress(used, limit int64, resetAt time.Time, tokens int64, cost float64, now time.Time) *UsageProgress {
	// limit <= 0 means "no local quota window" (unknown or unlimited).
	if limit <= 0 {
		return nil
	}
	utilization := roundUsagePercent2((float64(used) / float64(limit)) * 100)
	remainingSeconds := int(resetAt.Sub(now).Seconds())
	if remainingSeconds < 0 {
		remainingSeconds = 0
	}
	resetCopy := resetAt
	return &UsageProgress{
		Utilization:      utilization,
		ResetsAt:         &resetCopy,
		RemainingSeconds: remainingSeconds,
		UsedRequests:     used,
		LimitRequests:    limit,
		WindowStats: &WindowStats{
			Requests: used,
			Tokens:   tokens,
			Cost:     cost,
		},
	}
}

// GetAccountWindowStats 获取账号在指定时间窗口内的使用统计
// 用于账号列表页面显示当前窗口费用
func (s *AccountUsageService) GetAccountWindowStats(ctx context.Context, accountID int64, startTime time.Time) (*usagestats.AccountStats, error) {
	return s.usageLogRepo.GetAccountWindowStats(ctx, accountID, startTime)
}
