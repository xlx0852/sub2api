<template>
  <div
    ref="rootRef"
    v-if="variant === 'summary'"
    :class="fullWidth ? 'w-full max-w-none' : 'w-[304px] max-w-full'"
  >
    <AccountUsageSummary
      :presentation="presentation"
      :loading="loading || todayStatsLoading"
      :error="error"
      :show-status="showStatus"
      @open="emit('open-details')"
    />
  </div>

  <div ref="rootRef" v-else-if="showUsageWindows" class="account-usage-detail min-w-0 w-full max-w-full">
    <!-- Mirasim relay API-key accounts: unlike ordinary API keys, usage comes from /v1/limits. -->
    <template v-if="isMirasimRelayAccount">
      <div v-if="loading" class="space-y-1.5">
        <div class="flex items-center gap-1">
          <div class="h-3 w-[32px] animate-pulse rounded bg-gray-200 dark:bg-gray-700"></div>
          <div class="h-1.5 w-8 animate-pulse rounded-full bg-gray-200 dark:bg-gray-700"></div>
          <div class="h-3 w-[32px] animate-pulse rounded bg-gray-200 dark:bg-gray-700"></div>
        </div>
      </div>
      <div v-else-if="error || usageInfo?.error" class="space-y-1">
        <span class="inline-block rounded px-1.5 py-0.5 text-[10px] font-medium bg-amber-100 text-amber-700 dark:bg-amber-900/40 dark:text-amber-300">
          {{ error || usageInfo?.error }}
        </span>
        <QuotaActionButton
          :loading="activeQueryLoading"
          :title="t('admin.accounts.usageWindow.activeQuery')"
          @click="loadActiveUsage"
        >
          {{ t('admin.accounts.usageWindow.activeQuery') }}
        </QuotaActionButton>
      </div>
      <div v-else-if="usageInfo" class="space-y-0.5">
        <div v-if="usageInfo.mirasim_paid != null || usageInfo.mirasim_degraded" class="mb-1 flex items-center gap-1.5">
          <span v-if="usageInfo.mirasim_paid != null" class="rounded bg-cyan-50 px-1.5 py-0.5 text-[9px] font-semibold text-cyan-700 dark:bg-cyan-950/40 dark:text-cyan-300">
            {{ usageInfo.mirasim_paid ? t('admin.accounts.usageWindow.mirasimPaid') : t('admin.accounts.usageWindow.mirasimFree') }}
          </span>
          <span v-if="usageInfo.mirasim_degraded" class="text-[9px] text-amber-600 dark:text-amber-400">
            {{ t('admin.accounts.usageWindow.mirasimDegradedHint') }}
          </span>
        </div>
        <UsageProgressBar
          v-for="(window, index) in mirasimUsageWindows"
          :key="`mirasim-${index}-${window.window_key || window.name}`"
          :label="mirasimWindowLabel(window)"
          :utilization="window.unlimited ? 0 : (window.utilization ?? 0)"
          :display-percent="window.unlimited ? t('admin.accounts.usageWindow.mirasimUnlimited') : null"
          :resets-at="window.reset_at || null"
          :extra-stats="mirasimWindowExtraStats(window)"
          :color="mirasimWindowColor(window)"
        />
        <div v-if="mirasimUsageWindows.length === 0" class="text-xs text-gray-400">-</div>
        <QuotaActionButton
          :loading="activeQueryLoading"
          :title="t('admin.accounts.usageWindow.activeQuery')"
          @click="loadActiveUsage"
        >
          {{ t('admin.accounts.usageWindow.activeQuery') }}
        </QuotaActionButton>
      </div>
      <div v-else class="space-y-1">
        <div class="text-xs text-gray-400">-</div>
        <QuotaActionButton
          :loading="activeQueryLoading"
          :title="t('admin.accounts.usageWindow.activeQuery')"
          @click="loadActiveUsage"
        >
          {{ t('admin.accounts.usageWindow.activeQuery') }}
        </QuotaActionButton>
      </div>
    </template>

    <!-- External Cursor/Devin bridge usage -->
    <template v-else-if="isExternalBridgeAccount">
      <div v-if="loading" class="space-y-1.5">
        <div class="h-3 w-20 animate-pulse rounded bg-gray-200 dark:bg-gray-700"></div>
      </div>
      <div v-else-if="error || usageInfo?.error" class="text-xs text-red-500">
        {{ error || usageInfo?.error }}
      </div>
      <div v-else-if="usageInfo" class="space-y-1">
        <div class="flex items-center gap-1.5">
          <span v-if="externalPlanLabel" class="inline-block rounded bg-cyan-100 px-1.5 py-0.5 text-[9px] font-semibold text-cyan-800 dark:bg-cyan-950/40 dark:text-cyan-300">
            {{ externalPlanLabel }}
          </span>
          <span class="text-[9px] text-gray-500 dark:text-gray-400">
            {{ externalBridgeKindLabel }} bridge
          </span>
        </div>
        <UsageProgressBar
          v-if="usageInfo.five_hour"
          :label="usageWindowLabel(usageInfo.five_hour, '24h')"
          :utilization="usageInfo.five_hour.utilization"
          :resets-at="usageInfo.five_hour.resets_at"
          :window-stats="usageInfo.five_hour.window_stats"
          :show-now-when-idle="true"
          color="indigo"
        />
        <UsageProgressBar
          v-if="usageInfo.seven_day"
          :label="usageWindowLabel(usageInfo.seven_day, '7d')"
          :utilization="usageInfo.seven_day.utilization"
          :resets-at="usageInfo.seven_day.resets_at"
          :window-stats="usageInfo.seven_day.window_stats"
          :show-now-when-idle="true"
          color="cyan"
        />
        <div v-if="externalCreditSummary" class="text-[10px] text-gray-500 dark:text-gray-400">
          {{ externalCreditSummary }}
        </div>
        <div class="flex items-center gap-1.5 mt-0.5">
          <QuotaActionButton
            :loading="activeQueryLoading"
            :title="t('admin.accounts.usageWindow.activeQuery')"
            @click="loadActiveUsage"
          >
            {{ t('admin.accounts.usageWindow.activeQuery') }}
          </QuotaActionButton>
        </div>
      </div>
    </template>

    <!-- Gemini API Key quota -->
    <template v-else-if="account.platform === 'gemini'">
      <!-- Auth Type + Tier Badge (first line) -->
      <div v-if="geminiAuthTypeLabel" class="mb-1 flex items-center gap-1">
        <span class="border-l-2 border-gray-300 pl-1 text-[10px] font-semibold text-gray-600 dark:border-gray-600 dark:text-gray-300">
          {{ geminiAuthTypeLabel }}
        </span>
        <!-- Help icon -->
        <span
          class="group relative cursor-help"
        >
          <svg
            class="h-3.5 w-3.5 text-gray-400 hover:text-gray-600 dark:text-gray-500 dark:hover:text-gray-300"
            fill="currentColor"
            viewBox="0 0 20 20"
          >
            <path
              fill-rule="evenodd"
              d="M18 10a8 8 0 11-16 0 8 8 0 0116 0zm-8-3a1 1 0 00-.867.5 1 1 0 11-1.731-1A3 3 0 0113 8a3.001 3.001 0 01-2 2.83V11a1 1 0 11-2 0v-1a1 1 0 011-1 1 1 0 100-2zm0 8a1 1 0 100-2 1 1 0 000 2z"
              clip-rule="evenodd"
            />
          </svg>
          <span
            class="pointer-events-none absolute left-0 top-full z-50 mt-1 w-80 whitespace-normal break-words rounded bg-gray-900 px-3 py-2 text-xs leading-relaxed text-white opacity-0 shadow-lg transition-opacity group-hover:opacity-100 dark:bg-gray-700"
          >
            <div class="font-semibold mb-1">{{ t('admin.accounts.gemini.quotaPolicy.title') }}</div>
            <div class="mb-2 text-gray-300">{{ t('admin.accounts.gemini.quotaPolicy.note') }}</div>
            <div class="space-y-1">
              <div><strong>{{ t('admin.accounts.gemini.quotaPolicy.rows.aiStudio.channel') }}:</strong></div>
              <div class="pl-2">• {{ geminiQuotaPolicyLimits }}</div>
              <div class="mt-2">
                <a href="https://ai.google.dev/pricing" target="_blank" rel="noopener noreferrer" class="text-blue-400 hover:text-blue-300 underline">
                  {{ t('admin.accounts.gemini.quotaPolicy.columns.docs') }} →
                </a>
              </div>
            </div>
          </span>
        </span>
      </div>

      <!-- Usage data or unlimited flow -->
      <div class="space-y-0.5">
        <div v-if="loading" class="space-y-1">
          <div class="flex items-center gap-1">
            <div class="h-3 w-[32px] animate-pulse rounded bg-gray-200 dark:bg-gray-700"></div>
            <div class="h-1.5 w-8 animate-pulse rounded-full bg-gray-200 dark:bg-gray-700"></div>
            <div class="h-3 w-[32px] animate-pulse rounded bg-gray-200 dark:bg-gray-700"></div>
          </div>
        </div>
        <div v-else-if="error" class="text-xs text-red-500">
          {{ error }}
        </div>
        <!-- Gemini: show daily usage bars when available -->
        <div v-else-if="geminiUsageAvailable" class="space-y-0.5">
          <UsageProgressBar
            v-for="bar in geminiUsageBars"
            :key="bar.key"
            :label="bar.label"
            :utilization="bar.utilization"
            :resets-at="bar.resetsAt"
            :window-stats="bar.windowStats"
            :color="bar.color"
          />
          <p class="mt-1 text-[9px] leading-tight text-gray-400 dark:text-gray-500 italic">
            * {{ t('admin.accounts.gemini.quotaPolicy.simulatedNote') || 'Simulated quota' }}
          </p>
        </div>
        <div v-else class="text-xs text-gray-400">
          {{ t('admin.accounts.gemini.rateLimit.unlimited') }}
        </div>
      </div>
    </template>

    <!-- Other accounts: no usage window -->
    <template v-else>
      <div class="text-xs text-gray-400">-</div>
    </template>
  </div>

  <div ref="rootRef" v-else class="w-full max-w-full">
    <!-- Gemini API Key accounts: show quota info -->
    <AccountQuotaInfo v-if="account.platform === 'gemini'" :account="account" />
    <!-- API-key accounts: show today stats + optional quota bars -->
    <div v-else class="space-y-0.5">
      <!-- Today stats row (requests, tokens, cost, user_cost) -->
      <UsageStatLine
        v-if="todayStats"
        class="mb-0.5"
        :requests="formatKeyRequests"
        :tokens="formatKeyTokens"
        :account-cost="formatKeyCost"
        :user-cost="todayStats.user_cost != null ? formatKeyUserCost : null"
      />
      <!-- Loading skeleton for today stats -->
      <div
        v-else-if="todayStatsLoading"
        class="mb-0.5 flex items-center gap-1"
      >
        <div class="h-3 w-10 animate-pulse rounded bg-gray-200 dark:bg-gray-700"></div>
        <div class="h-3 w-8 animate-pulse rounded bg-gray-200 dark:bg-gray-700"></div>
        <div class="h-3 w-12 animate-pulse rounded bg-gray-200 dark:bg-gray-700"></div>
      </div>

      <!-- API Key accounts with quota limits: show progress bars -->
      <UsageProgressBar
        v-if="quotaDailyBar"
        label="1d"
        :utilization="quotaDailyBar.utilization"
        :resets-at="quotaDailyBar.resetsAt"
        color="indigo"
      />
      <UsageProgressBar
        v-if="quotaWeeklyBar"
        label="7d"
        :utilization="quotaWeeklyBar.utilization"
        :resets-at="quotaWeeklyBar.resetsAt"
        color="emerald"
      />
      <UsageProgressBar
        v-if="quotaTotalBar"
        label="total"
        :utilization="quotaTotalBar.utilization"
        color="purple"
      />

      <!-- No data at all -->
      <div v-if="!todayStats && !todayStatsLoading && !hasApiKeyQuota" class="text-xs text-gray-400">-</div>
    </div>
  </div>
</template>

<script setup lang="ts">
import { ref, computed, onMounted, onBeforeUnmount, onUnmounted, watch } from 'vue'
import { useI18n } from 'vue-i18n'
import { adminAPI } from '@/api/admin'
import type { Account, AccountUsageInfo, GeminiCredentials, MirasimQuotaWindow, WindowStats } from '@/types'
import { enqueueUsageRequest } from '@/utils/usageLoadQueue'
import { formatCompactNumber } from '@/utils/format'
import { roundUsagePercent } from '@/utils/usagePercent'
import UsageProgressBar from './UsageProgressBar.vue'
import UsageStatLine from './UsageStatLine.vue'
import AccountQuotaInfo from './AccountQuotaInfo.vue'
import QuotaActionButton from './QuotaActionButton.vue'
import AccountUsageSummary from './AccountUsageSummary.vue'
import {
  buildAccountUsagePresentation,
  type AccountUsagePresentation
} from '@/utils/accountUsagePresentation'

// Module-level cache shared across all AccountUsageCell instances
const _usageCache = new Map<number, { data: AccountUsageInfo; ts: number }>()
const USAGE_CACHE_TTL = 5 * 60 * 1000 // 5 minutes

const props = withDefaults(
  defineProps<{
    account: Account
    todayStats?: WindowStats | null
    todayStatsLoading?: boolean
    manualRefreshToken?: number
    variant?: 'summary' | 'detail'
    fullWidth?: boolean
    showStatus?: boolean
  }>(),
  {
    todayStats: null,
    todayStatsLoading: false,
    manualRefreshToken: 0,
    variant: 'detail',
    fullWidth: false,
    showStatus: true
  }
)

const emit = defineEmits<{
  'open-details': []
  'state-change': [state: {
    usageInfo: AccountUsageInfo | null
    loading: boolean
    error: string | null
    presentation: AccountUsagePresentation
  }]
}>()

const { t } = useI18n()
const desktopViewportQuery = '(min-width: 768px)'

/** Codex free 等账号可能是 30 天滚动窗；优先用后端 window_label / window_minutes。 */
function usageWindowLabel(
  progress?: { window_label?: string | null; window_minutes?: number | null } | null,
  fallback = '7d',
): string {
  if (!progress) return fallback
  if (progress.window_label) return progress.window_label
  const minutes = progress.window_minutes
  if (typeof minutes === 'number' && minutes > 0) {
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
  return fallback
}

const unmounted = ref(false)
onBeforeUnmount(() => { unmounted.value = true })

const loading = ref(false)
const activeQueryLoading = ref(false)
const error = ref<string | null>(null)
const usageInfo = ref<AccountUsageInfo | null>(null)
const rootRef = ref<HTMLElement | null>(null)
const isDesktopViewport = ref(
  typeof window === 'undefined' ? true : window.matchMedia(desktopViewportQuery).matches
)
const hasEnteredViewport = ref(false)
const pendingAutoLoad = ref(false)
const pendingAutoLoadSource = ref<'passive' | 'active' | undefined>(undefined)

const isExternalBridgeAccount = computed(() => {
  const extra = props.account.extra as Record<string, unknown> | undefined
  return extra?.external_bridge === true || extra?.external_bridge === 'true'
})

const externalBridgeKindLabel = computed(() => {
  const extra = props.account.extra as Record<string, unknown> | undefined
  return String(extra?.external_bridge_kind || props.account.platform || 'external').toUpperCase()
})

const externalPlanLabel = computed(() => {
  return String(
    usageInfo.value?.external_bridge?.plan_name || usageInfo.value?.subscription_tier || ''
  ).trim().toUpperCase()
})

const externalCreditSummary = computed(() => {
  const bridge = usageInfo.value?.external_bridge
  if (!bridge || (bridge.available_prompt_credits == null && bridge.available_flow_credits == null)) return ''
  const prompt = bridge.available_prompt_credits ?? 0
  const flow = bridge.available_flow_credits ?? 0
  return `Prompt ${formatCompactNumber(prompt)} | Flow ${formatCompactNumber(flow)}`
})

let desktopViewportMediaQuery: MediaQueryList | null = null
let desktopViewportListener: ((event: MediaQueryListEvent) => void) | null = null
let visibilityObserver: IntersectionObserver | null = null

// Mirasim relay accounts keep platform=anthropic and type=apikey, but have a real
// upstream quota endpoint. Do not classify them as ordinary API keys (which only
// show local statistics and never call the usage endpoint).
const isMirasimRelayAccount = computed(() => {
  if (props.account.platform !== 'anthropic' || props.account.type !== 'apikey') return false
  const extra = props.account.extra as Record<string, unknown> | undefined
  if (extra && Object.prototype.hasOwnProperty.call(extra, 'mirasim_relay_enabled')) {
    if (extra.mirasim_relay_enabled !== true) return false
  }
  return extra?.mirasim_relay_enabled === true || props.account.credentials_status?.has_mirasim_refresh_token === true
})

const mirasimUsageWindows = computed(() => usageInfo.value?.mirasim_windows || [])

const mirasimWindowLabel = (window: MirasimQuotaWindow): string => {
  if (window.window_key === 'five_hour') return '5h'
  if (window.window_key === 'seven_day') return '7d'
  return window.name || window.label || 'quota'
}

const mirasimWindowColor = (window: MirasimQuotaWindow): 'indigo' | 'emerald' | 'purple' | 'amber' | 'cyan' => {
  if (window.window_key === 'five_hour') return 'indigo'
  if (window.window_key === 'seven_day') return 'emerald'
  if (window.model_scoped) return 'cyan'
  return 'purple'
}

const mirasimWindowExtraStats = (window: MirasimQuotaWindow) => {
  const stats = [{
    label: window.unlimited
      ? t('admin.accounts.usageWindow.mirasimUnlimited')
      : `${formatCompactNumber(window.used)} / ${formatCompactNumber(window.budget)}`
  }]
  if (window.model_scoped) {
    stats.push({ label: t('admin.accounts.usageWindow.mirasimModelScoped') })
  }
  return stats
}

// Show usage windows for Mirasim relay API-key and Gemini accounts.
const showUsageWindows = computed(() => {
  if (props.account.platform === 'gemini') return true
  if (isMirasimRelayAccount.value) return true
  return false
})

const shouldFetchUsage = computed(() => {
  if (isMirasimRelayAccount.value) return true
  if (isExternalBridgeAccount.value) return true
  if (props.account.platform === 'gemini') {
    return true
  }
  return false
})

const geminiUsageAvailable = computed(() => {
  return (
    !!usageInfo.value?.gemini_shared_daily ||
    !!usageInfo.value?.gemini_pro_daily ||
    !!usageInfo.value?.gemini_flash_daily ||
    !!usageInfo.value?.gemini_shared_minute ||
    !!usageInfo.value?.gemini_pro_minute ||
    !!usageInfo.value?.gemini_flash_minute
  )
})



const shouldAutoLoadUsageOnMount = computed(() => {
  return shouldFetchUsage.value
})

const shouldLazyLoadOnMobile = computed(() => {
  return shouldFetchUsage.value && !isDesktopViewport.value
})

const geminiPaidTier = computed(() => {
  const creds = props.account.credentials as GeminiCredentials | undefined
  return /paid|pay/i.test(creds?.tier_id || '')
})

const geminiAuthTypeLabel = computed(() => {
  if (props.account.type !== 'apikey') return null
  return geminiPaidTier.value ? 'ai studio paid' : 'ai studio free'
})

const geminiQuotaPolicyLimits = computed(() => geminiPaidTier.value
  ? t('admin.accounts.gemini.quotaPolicy.rows.aiStudio.limitsPaid')
  : t('admin.accounts.gemini.quotaPolicy.rows.aiStudio.limitsFree')
)

const geminiUsageBars = computed(() => {
  if (props.account.platform !== 'gemini') return []
  if (!usageInfo.value) return []

  const bars: Array<{
    key: string
    label: string
    utilization: number
    resetsAt: string | null
    windowStats?: WindowStats | null
    color: 'indigo' | 'emerald'
  }> = []

  if (usageInfo.value.gemini_shared_daily) {
    const sharedDaily = usageInfo.value.gemini_shared_daily
    bars.push({
      key: 'shared_daily',
      label: '1d',
      utilization: sharedDaily.utilization,
      resetsAt: sharedDaily.resets_at,
      windowStats: sharedDaily.window_stats,
      color: 'indigo'
    })
    return bars
  }

  const pro = usageInfo.value.gemini_pro_daily
  if (pro) {
    bars.push({
      key: 'pro_daily',
      label: 'pro',
      utilization: pro.utilization,
      resetsAt: pro.resets_at,
      windowStats: pro.window_stats,
      color: 'indigo'
      })
  }

  const flash = usageInfo.value.gemini_flash_daily
  if (flash) {
    bars.push({
      key: 'flash_daily',
      label: 'flash',
      utilization: flash.utilization,
      resetsAt: flash.resets_at,
      windowStats: flash.window_stats,
      color: 'emerald'
    })
  }

  return bars
})

const presentationUsageInfo = computed<AccountUsageInfo | null>(() => usageInfo.value)

const presentation = computed(() => buildAccountUsagePresentation({
  account: props.account,
  usageInfo: presentationUsageInfo.value,
  todayStats: props.todayStats,
  t
}))

// usageReqSeq 单调递增，用于丢弃过期响应：虚拟列表复用组件或连点刷新时，
// 旧请求可能晚于新请求返回，若不校验会用旧账号的数据覆盖当前账号。
let usageReqSeq = 0

const loadUsage = async (options?: { source?: 'passive' | 'active'; bypassCache?: boolean }) => {
  if (!shouldFetchUsage.value) return

  // Check cache
  if (!options?.bypassCache) {
    const cached = _usageCache.get(props.account.id)
    if (cached && Date.now() - cached.ts < USAGE_CACHE_TTL) {
      usageInfo.value = cached.data
      loading.value = false
      return
    }
  }

  loading.value = true
  error.value = null
  const seq = ++usageReqSeq
  const requestedId = props.account.id

  // 响应是否仍然有效：组件未卸载、无更新的请求、且账号未切换。
  const isStale = () => unmounted.value || seq !== usageReqSeq || requestedId !== props.account.id

  try {
    const fetchFn = () => options?.source
      ? adminAPI.accounts.getUsage(requestedId, options.source)
      : adminAPI.accounts.getUsage(requestedId)
    const result = await enqueueUsageRequest(props.account, fetchFn)
    if (!isStale()) {
      usageInfo.value = result
      _usageCache.set(requestedId, { data: result, ts: Date.now() })
    }
  } catch (e: any) {
    if (!isStale()) {
      error.value = t('common.error')
      console.error('Failed to load usage:', e)
    }
  } finally {
    if (!unmounted.value && seq === usageReqSeq) loading.value = false
  }
}

const flushPendingAutoLoad = () => {
  if (!pendingAutoLoad.value) return
  const source = pendingAutoLoadSource.value
  pendingAutoLoad.value = false
  pendingAutoLoadSource.value = undefined
  loadUsage({ source }).catch((e) => {
    console.error('Failed to load deferred usage:', e)
  })
}

const requestAutoLoad = (source?: 'passive' | 'active') => {
  if (!shouldFetchUsage.value) return
  if (shouldLazyLoadOnMobile.value && !hasEnteredViewport.value) {
    pendingAutoLoad.value = true
    pendingAutoLoadSource.value = source
    return
  }
  loadUsage({ source }).catch((e) => {
    console.error('Failed to auto load usage:', e)
  })
}

const detachVisibilityObserver = () => {
  visibilityObserver?.disconnect()
  visibilityObserver = null
}

const attachVisibilityObserver = () => {
  detachVisibilityObserver()
  if (!shouldLazyLoadOnMobile.value || hasEnteredViewport.value) return
  if (typeof window === 'undefined' || typeof IntersectionObserver === 'undefined') {
    hasEnteredViewport.value = true
    flushPendingAutoLoad()
    return
  }
  if (!rootRef.value) return

  visibilityObserver = new IntersectionObserver((entries) => {
    if (!entries.some((entry) => entry.isIntersecting)) return
    hasEnteredViewport.value = true
    detachVisibilityObserver()
    flushPendingAutoLoad()
  }, {
    root: null,
    rootMargin: '200px 0px',
    threshold: 0.01
  })
  visibilityObserver.observe(rootRef.value)
}

const loadActiveUsage = async () => {
  activeQueryLoading.value = true
  try {
    const result = await adminAPI.accounts.getUsage(props.account.id, 'active', true)
    usageInfo.value = result
    _usageCache.set(props.account.id, { data: result, ts: Date.now() })
  } catch (e: any) {
    console.error('Failed to load active usage:', e)
  } finally {
    activeQueryLoading.value = false
  }
}

// ===== API Key quota progress bars =====

interface QuotaBarInfo {
  utilization: number
  resetsAt: string | null
}

const makeQuotaBar = (
  used: number,
  limit: number,
  startKey?: string
): QuotaBarInfo => {
  const utilization = limit > 0 ? roundUsagePercent((used / limit) * 100) : 0
  let resetsAt: string | null = null
  if (startKey) {
    const extra = props.account.extra as Record<string, unknown> | undefined
    const isDaily = startKey.includes('daily')
    const mode = isDaily
      ? (extra?.quota_daily_reset_mode as string) || 'rolling'
      : (extra?.quota_weekly_reset_mode as string) || 'rolling'

    if (mode === 'fixed') {
      // Use pre-computed next reset time for fixed mode
      const resetAtKey = isDaily ? 'quota_daily_reset_at' : 'quota_weekly_reset_at'
      resetsAt = (extra?.[resetAtKey] as string) || null
    } else {
      // Rolling mode: compute from start + period
      const startStr = extra?.[startKey] as string | undefined
      if (startStr) {
        const startDate = new Date(startStr)
        const periodMs = isDaily ? 24 * 60 * 60 * 1000 : 7 * 24 * 60 * 60 * 1000
        resetsAt = new Date(startDate.getTime() + periodMs).toISOString()
      }
    }
  }
  return { utilization, resetsAt }
}

const hasApiKeyQuota = computed(() => {
  if (props.account.type !== 'apikey') return false
  return (
    (props.account.quota_daily_limit ?? 0) > 0 ||
    (props.account.quota_weekly_limit ?? 0) > 0 ||
    (props.account.quota_limit ?? 0) > 0
  )
})

const quotaDailyBar = computed((): QuotaBarInfo | null => {
  const limit = props.account.quota_daily_limit ?? 0
  if (limit <= 0) return null
  return makeQuotaBar(props.account.quota_daily_used ?? 0, limit, 'quota_daily_start')
})

const quotaWeeklyBar = computed((): QuotaBarInfo | null => {
  const limit = props.account.quota_weekly_limit ?? 0
  if (limit <= 0) return null
  return makeQuotaBar(props.account.quota_weekly_used ?? 0, limit, 'quota_weekly_start')
})

const quotaTotalBar = computed((): QuotaBarInfo | null => {
  const limit = props.account.quota_limit ?? 0
  if (limit <= 0) return null
  return makeQuotaBar(props.account.quota_used ?? 0, limit)
})

// ===== Key account today stats formatters =====

const formatKeyRequests = computed(() => {
  if (!props.todayStats) return ''
  return formatCompactNumber(props.todayStats.requests, { allowBillions: false })
})

const formatKeyTokens = computed(() => {
  if (!props.todayStats) return ''
  return formatCompactNumber(props.todayStats.tokens)
})

const formatKeyCost = computed(() => {
  if (!props.todayStats) return '0.00'
  return props.todayStats.cost.toFixed(2)
})

const formatKeyUserCost = computed(() => {
  if (!props.todayStats || props.todayStats.user_cost == null) return '0.00'
  return props.todayStats.user_cost.toFixed(2)
})

onMounted(() => {
  if (typeof window !== 'undefined') {
    desktopViewportMediaQuery = window.matchMedia(desktopViewportQuery)
    isDesktopViewport.value = desktopViewportMediaQuery.matches
    desktopViewportListener = (event: MediaQueryListEvent) => {
      isDesktopViewport.value = event.matches
    }
    if (typeof desktopViewportMediaQuery.addEventListener === 'function') {
      desktopViewportMediaQuery.addEventListener('change', desktopViewportListener)
    } else {
      desktopViewportMediaQuery.addListener(desktopViewportListener)
    }
  }

  if (!shouldAutoLoadUsageOnMount.value) return
  requestAutoLoad()
})

watch(
  () => props.manualRefreshToken,
  (nextToken, prevToken) => {
    if (nextToken === prevToken) return
    if (!shouldFetchUsage.value) return

    _usageCache.delete(props.account.id)
    loadUsage({ bypassCache: true }).catch((e) => {
      console.error('Failed to refresh usage after manual refresh:', e)
    })
  }
)

watch(
  [presentationUsageInfo, loading, error, presentation],
  () => {
    emit('state-change', {
      usageInfo: presentationUsageInfo.value,
      loading: loading.value,
      error: error.value,
      presentation: presentation.value
    })
  },
  { immediate: true }
)

watch(
  [rootRef, shouldLazyLoadOnMobile],
  () => {
    if (shouldLazyLoadOnMobile.value) {
      attachVisibilityObserver()
      return
    }
    detachVisibilityObserver()
  },
  { immediate: true, flush: 'post' }
)

watch(isDesktopViewport, (isDesktop) => {
  if (isDesktop) {
    detachVisibilityObserver()
    hasEnteredViewport.value = true
    flushPendingAutoLoad()
    return
  }
  hasEnteredViewport.value = false
  attachVisibilityObserver()
})

onUnmounted(() => {
  detachVisibilityObserver()
  if (desktopViewportMediaQuery && desktopViewportListener) {
    if (typeof desktopViewportMediaQuery.removeEventListener === 'function') {
      desktopViewportMediaQuery.removeEventListener('change', desktopViewportListener)
    } else {
      desktopViewportMediaQuery.removeListener(desktopViewportListener)
    }
  }
  desktopViewportListener = null
  desktopViewportMediaQuery = null
})
</script>

<style scoped>
.account-usage-detail :deep([data-testid='usage-window-row']) {
  grid-template-columns: minmax(0, 1fr);
  gap: 0.5rem;
}

</style>
