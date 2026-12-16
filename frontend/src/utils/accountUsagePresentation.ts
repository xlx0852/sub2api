import type { Account, AccountUsageInfo, MirasimQuotaWindow, WindowStats } from '@/types'

export type AccountUsageTone = 'neutral' | 'success' | 'warning' | 'danger'

export interface AccountUsageWindowPresentation {
  key: string
  label: string
  utilization: number
  resetsAt: string | null
  detail?: string | null
  displayPercent?: string | null
  clockOffsetMs?: number
  stats?: WindowStats | null
  color: 'indigo' | 'emerald' | 'purple' | 'amber' | 'cyan'
}

export interface AccountUsageDiagnostic {
  label: string
  value: string
  tone?: AccountUsageTone
}

export interface AccountUsagePresentation {
  windows: AccountUsageWindowPresentation[]
  today: WindowStats | null
  plan: string | null
  statusLabel: string
  statusTone: AccountUsageTone
  sourceLabel: string
  updatedAt: string | null
  diagnostics: AccountUsageDiagnostic[]
  error: string | null
}

type Translator = (key: string, params?: Record<string, unknown>) => string

interface BuildOptions {
  account: Account
  usageInfo: AccountUsageInfo | null
  todayStats: WindowStats | null
  t: Translator
}

const clampPercent = (value: number): number => Math.max(0, Math.min(100, Math.round(value * 100) / 100))

const makeQuotaWindow = (
  key: string,
  label: string,
  utilization: number,
  resetsAt: string | null | undefined,
  color: AccountUsageWindowPresentation['color'],
  stats?: WindowStats | null,
  detail?: string | null,
  displayPercent?: string | null,
  clockOffsetMs = 0
): AccountUsageWindowPresentation => ({
  key,
  label,
  utilization: clampPercent(utilization),
  resetsAt: resetsAt || null,
  color,
  stats: stats || null,
  detail: detail || null,
  displayPercent: displayPercent || null,
  clockOffsetMs
})

const quotaResetAt = (account: Account, kind: 'daily' | 'weekly'): string | null => {
  const extra = account.extra as Record<string, unknown> | undefined
  const resetAt = extra?.[`quota_${kind}_reset_at`]
  if (typeof resetAt === 'string' && resetAt) return resetAt

  const start = extra?.[`quota_${kind}_start`]
  if (typeof start !== 'string' || !start) return null
  const startedAt = new Date(start).getTime()
  if (!Number.isFinite(startedAt)) return null
  const duration = kind === 'daily' ? 24 * 60 * 60 * 1000 : 7 * 24 * 60 * 60 * 1000
  return new Date(startedAt + duration).toISOString()
}




const formatWindowMinutesLabel = (minutes?: number | null, fallback = 'quota'): string => {
  if (typeof minutes !== 'number' || minutes <= 0) return fallback
  if (minutes >= 20 * 24 * 60) return `${Math.round(minutes / (24 * 60))}d`
  if (minutes >= 36 * 60) {
    const days = minutes / (24 * 60)
    return Number.isInteger(days) ? `${days}d` : `${days.toFixed(1)}d`
  }
  if (minutes >= 90) {
    const hours = minutes / 60
    return Number.isInteger(hours) ? `${hours}h` : `${hours.toFixed(1)}h`
  }
  return `${minutes}m`
}

const resolveUsageProgressLabel = (
  progress: NonNullable<AccountUsageInfo['five_hour']>,
  fallback: string
): string => {
  if (progress.window_label) return progress.window_label
  return formatWindowMinutesLabel(progress.window_minutes, fallback)
}

const addUsageProgress = (
  windows: AccountUsageWindowPresentation[],
  key: string,
  label: string,
  progress: AccountUsageInfo['five_hour'],
  color: AccountUsageWindowPresentation['color']
) => {
  if (!progress) return
  windows.push(makeQuotaWindow(
    key,
    resolveUsageProgressLabel(progress, label),
    progress.utilization,
    progress.resets_at,
    color,
    progress.window_stats
  ))
}

const formatCompactNumber = (value: number): string => {
  if (!Number.isFinite(value)) return '0'
  const abs = Math.abs(value)
  if (abs >= 1_000_000) return `${(value / 1_000_000).toFixed(abs % 1_000_000 === 0 ? 0 : 1)}M`
  if (abs >= 1_000) return `${(value / 1_000).toFixed(abs % 1_000 === 0 ? 0 : 1)}K`
  return String(Math.round(value * 100) / 100)
}

// Mirasim relay 额度窗口：上游窗口名不可预测（5h/7d/model_scoped 都可能出现），
// 因此标签优先用后端归一化出的 window_key，其余按上游原样展示。
const mirasimWindowLabel = (window: MirasimQuotaWindow): string => {
  if (window.window_key === 'five_hour') return '5h'
  if (window.window_key === 'seven_day') return '7d'
  return window.name || window.label || 'quota'
}

const mirasimWindowColor = (window: MirasimQuotaWindow): AccountUsageWindowPresentation['color'] => {
  if (window.window_key === 'five_hour') return 'indigo'
  if (window.window_key === 'seven_day') return 'emerald'
  if (window.model_scoped) return 'cyan'
  return 'purple'
}

const mirasimWindowDetail = (window: MirasimQuotaWindow, t: Translator): string => {
  const amount = window.unlimited
    ? t('admin.accounts.usageWindow.mirasimUnlimited')
    : `${formatCompactNumber(window.used)} / ${formatCompactNumber(window.budget)}`
  return window.model_scoped ? `${amount} · ${t('admin.accounts.usageWindow.mirasimModelScoped')}` : amount
}

const addMirasimWindows = (
  windows: AccountUsageWindowPresentation[],
  quotaWindows: MirasimQuotaWindow[],
  t: Translator
) => {
  quotaWindows.forEach((window, index) => {
    windows.push(makeQuotaWindow(
      // 上游同名窗口可能重复（尤其 model_scoped），用下标保证 key 唯一。
      `mirasim-${index}-${window.window_key || window.name}`,
      mirasimWindowLabel(window),
      // 不限量窗口没有百分比语义，固定 0 而不是伪造成满额。
      window.unlimited ? 0 : window.utilization ?? 0,
      window.reset_at || null,
      mirasimWindowColor(window),
      null,
      mirasimWindowDetail(window, t)
    ))
  })
}

const readPlan = (account: Account, usageInfo: AccountUsageInfo | null): string | null => {
  const extra = account.extra as Record<string, unknown> | undefined
  const credentials = account.credentials as Record<string, unknown> | undefined
  const grokBilling = usageInfo?.grok_billing
  const candidates = [
    grokBilling?.plan,
    usageInfo?.subscription_tier,
    extra?.subscription_tier,
    credentials?.subscription_tier,
    credentials?.plan_type,
    extra?.plan_type
  ]
  const plan = candidates.find(value => typeof value === 'string' && value.trim())
  if (typeof plan !== 'string') return null
  const normalized = plan.trim()
  if (account.platform === 'kimi' && normalized.startsWith('LEVEL_')) {
    return normalized
      .slice('LEVEL_'.length)
      .toLowerCase()
      .replace(/(^|_)([a-z])/g, (_, prefix: string, letter: string) => `${prefix ? ' ' : ''}${letter.toUpperCase()}`)
  }
  return normalized
}

export const buildAccountUsagePresentation = ({
  account,
  usageInfo,
  todayStats,
  t
}: BuildOptions): AccountUsagePresentation => {
  const windows: AccountUsageWindowPresentation[] = []
  const diagnostics: AccountUsageDiagnostic[] = []
  const mirasimWindows = account.platform === 'anthropic' ? usageInfo?.mirasim_windows || [] : []

  if (account.platform === 'anthropic') {
    if (mirasimWindows.length > 0) addMirasimWindows(windows, mirasimWindows, t)
  } else if (account.platform === 'gemini') {
    addUsageProgress(windows, 'gemini-shared', '1d', usageInfo?.gemini_shared_daily || null, 'indigo')
    addUsageProgress(windows, 'gemini-pro', t('admin.accounts.usageWindow.geminiProDaily'), usageInfo?.gemini_pro_daily || null, 'indigo')
    addUsageProgress(windows, 'gemini-flash', t('admin.accounts.usageWindow.geminiFlashDaily'), usageInfo?.gemini_flash_daily || null, 'emerald')
  }

  if (account.type === 'apikey' && windows.length === 0) {
    const quotaRows = [
      {
        key: 'quota-daily',
        label: '1d',
        used: account.quota_daily_used ?? 0,
        limit: account.quota_daily_limit ?? 0,
        resetAt: quotaResetAt(account, 'daily'),
        color: 'indigo' as const
      },
      {
        key: 'quota-weekly',
        label: '7d',
        used: account.quota_weekly_used ?? 0,
        limit: account.quota_weekly_limit ?? 0,
        resetAt: quotaResetAt(account, 'weekly'),
        color: 'emerald' as const
      },
      {
        key: 'quota-total',
        label: 'total',
        used: account.quota_used ?? 0,
        limit: account.quota_limit ?? 0,
        resetAt: null,
        color: 'purple' as const
      }
    ]
    for (const quota of quotaRows) {
      if (quota.limit <= 0) continue
      windows.push(makeQuotaWindow(
        quota.key,
        quota.label,
        (quota.used / quota.limit) * 100,
        quota.resetAt,
        quota.color,
        null,
		`${quota.used.toFixed(2)} / ${quota.limit.toFixed(2)}`
      ))
    }
  }

  // Mirasim model-scoped windows are useful rows but MUST NOT make the account
  // look exhausted when the account-level window is healthy. This mirrors the
  // backend top-level status rule: prefer non-model-scoped windows and only
  // fall back to all windows when the upstream returned scoped windows only.
  let statusWindows = windows
  if (account.platform === 'anthropic' && mirasimWindows.length > 0) {
    const accountWindows = windows.filter((_, index) => !mirasimWindows[index]?.model_scoped)
    if (accountWindows.length > 0) statusWindows = accountWindows
  }
  const maxUsage = statusWindows.length > 0 ? Math.max(...statusWindows.map(window => window.utilization)) : null
  let statusTone: AccountUsageTone = 'success'
  let statusLabel = t('admin.accounts.usageDetails.statusNormal')
  if (usageInfo?.is_forbidden || usageInfo?.error_code === 'unauthenticated') {
    statusTone = 'danger'
    statusLabel = t('admin.accounts.usageDetails.statusUnavailable')
  } else if (usageInfo?.error) {
    statusTone = 'warning'
    statusLabel = t('admin.accounts.usageDetails.statusRefreshFailed')
  } else if (maxUsage != null && maxUsage >= 100) {
    statusTone = 'danger'
    statusLabel = t('admin.accounts.usageDetails.statusExhausted')
  } else if (maxUsage != null && maxUsage >= 80) {
    statusTone = 'warning'
    statusLabel = t('admin.accounts.usageDetails.statusNearLimit')
  } else if (windows.length === 0 && !todayStats) {
    statusTone = 'neutral'
    statusLabel = t('admin.accounts.usageDetails.statusNoData')
  }

  const sourceLabel = usageInfo?.source === 'active'
    ? t('admin.accounts.usageDetails.sourceActive')
    : usageInfo?.source === 'passive'
      ? t('admin.accounts.usageDetails.sourcePassive')
      : t('admin.accounts.usageDetails.sourceLocal')

  diagnostics.push({ label: t('admin.accounts.usageDetails.dataSource'), value: sourceLabel })
  diagnostics.push({
    label: t('admin.accounts.usageDetails.lastUpdated'),
    value: usageInfo?.updated_at || '-'
  })
  if (usageInfo?.error) {
    diagnostics.push({ label: t('admin.accounts.usageDetails.lastError'), value: usageInfo.error, tone: 'warning' })
  }
  // Mirasim 只读元数据：paid/degraded 由上游显式给出时透出，缺失就不猜。
  if (mirasimWindows.length > 0 || usageInfo?.mirasim_paid != null || usageInfo?.mirasim_degraded) {
    if (usageInfo?.mirasim_paid != null) {
      diagnostics.push({
        label: t('admin.accounts.usageDetails.mirasimPlan'),
        value: usageInfo.mirasim_paid
          ? t('admin.accounts.usageWindow.mirasimPaid')
          : t('admin.accounts.usageWindow.mirasimFree')
      })
    }
    if (usageInfo?.mirasim_degraded) {
      diagnostics.push({
        label: t('admin.accounts.usageDetails.mirasimDegraded'),
        value: t('admin.accounts.usageWindow.mirasimDegradedHint'),
        tone: 'warning'
      })
    }
  }

  return {
    windows,
    today: todayStats || null,
    plan: readPlan(account, usageInfo),
    statusLabel,
    statusTone,
    sourceLabel,
    updatedAt: usageInfo?.updated_at || null,
    diagnostics,
    error: usageInfo?.error || null
  }
}
