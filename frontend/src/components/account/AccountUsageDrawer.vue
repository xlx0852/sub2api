<template>
  <Teleport to="body">
    <Transition
      enter-active-class="transition-opacity duration-200"
      enter-from-class="opacity-0"
      leave-active-class="transition-opacity duration-150"
      leave-to-class="opacity-0"
    >
      <div v-if="show && account" class="pointer-events-none fixed inset-0 z-[90]" role="presentation">
        <Transition
          appear
          enter-active-class="transition-transform duration-200 ease-out"
          enter-from-class="translate-x-full"
          leave-active-class="transition-transform duration-150 ease-in"
          leave-to-class="translate-x-full"
        >
          <aside
            v-if="show && account"
            ref="drawerRef"
            class="pointer-events-auto absolute inset-y-0 right-0 flex min-w-0 w-full flex-col overflow-hidden border-l border-gray-200 bg-white sm:w-[560px] dark:border-dark-600 dark:bg-dark-900"
            role="dialog"
            aria-modal="false"
            :aria-labelledby="drawerTitleId"
          >
            <header class="min-w-0 shrink-0 border-b border-gray-200 px-4 py-4 sm:px-5 dark:border-dark-600">
              <div class="min-w-0 flex-1">
                <div class="flex items-center justify-between gap-3">
                  <div class="flex min-w-0 flex-wrap items-center gap-2">
                    <h2 :id="drawerTitleId" class="text-base font-semibold text-gray-900 dark:text-white">
                      {{ t('admin.accounts.usageDetails.title') }}
                    </h2>
                  </div>
                  <button
                    ref="closeButtonRef"
                    type="button"
                    class="inline-flex h-9 w-9 shrink-0 items-center justify-center rounded-md text-gray-500 transition-colors hover:bg-gray-100 hover:text-gray-900 focus:outline-none focus:ring-2 focus:ring-primary-500/40 dark:text-gray-400 dark:hover:bg-dark-700 dark:hover:text-white"
                    :aria-label="t('common.close')"
                    @click="emit('close')"
                  >
                    <Icon name="x" size="sm" />
                  </button>
                </div>
                <div class="mt-3 grid min-w-0 grid-cols-[minmax(0,0.85fr)_minmax(0,1.15fr)] items-start gap-4">
                  <div class="min-w-0 py-1">
                    <div class="flex min-w-0 items-center gap-2">
                      <span class="min-w-0 truncate text-sm font-semibold text-gray-900 dark:text-white" :title="account.name">
                        {{ account.name }}
                      </span>
                      <span class="shrink-0 font-mono text-xs text-gray-400">#{{ account.id }}</span>
                    </div>
                  </div>
                  <div class="min-w-0 border-l border-gray-200 pl-4 dark:border-dark-600">
                    <PlatformTypeBadge
                      :platform="account.platform"
                      :type="account.type"
                      :plan-type="usageState.presentation.plan || ''"
                      :subscription-expires-at="accountSubscriptionExpiresAt"
                    />
                  </div>
                </div>
              </div>
            </header>

            <nav class="grid shrink-0 grid-cols-5 gap-1 border-b border-gray-200 px-4 py-2 dark:border-dark-600" role="tablist">
              <button
                v-for="tab in tabs"
                :key="tab.key"
                type="button"
                role="tab"
                :aria-selected="activeTab === tab.key"
                :class="[
                  'inline-flex h-9 min-w-0 items-center justify-center gap-1.5 rounded-md px-2 text-xs font-medium transition-colors focus:outline-none focus:ring-2 focus:ring-primary-500/40',
                  activeTab === tab.key
                    ? 'bg-primary-600 text-white dark:bg-primary-500'
                    : 'text-gray-500 hover:bg-gray-100 hover:text-gray-900 dark:text-gray-400 dark:hover:bg-dark-700 dark:hover:text-white'
                ]"
                @click="activeTab = tab.key"
              >
                <Icon :name="tab.icon" size="xs" />
                <span class="truncate">{{ tab.label }}</span>
              </button>
            </nav>

            <div class="flex min-h-0 min-w-0 flex-1 flex-col overflow-y-auto overflow-x-hidden px-4 py-5 sm:px-5">
              <section v-show="activeTab === 'quota'" role="tabpanel" class="space-y-5">
                <div>
                  <div class="mb-4 flex items-start justify-between gap-4">
                    <div class="min-w-0">
                      <h3 class="text-sm font-semibold text-gray-900 dark:text-white">{{ t('admin.accounts.usageDetails.officialQuota') }}</h3>
                      <p class="mt-1 text-xs text-gray-500 dark:text-gray-400">{{ t('admin.accounts.usageDetails.officialQuotaHint') }}</p>
                    </div>
                  </div>
                  <AccountUsageCell
                    :key="`detail-${account.id}`"
                    :account="account"
                    :today-stats="todayStats"
                    :today-stats-loading="todayStatsLoading"
                    :manual-refresh-token="manualRefreshToken"
                    variant="detail"
                    @state-change="handleUsageState"
                  />
                </div>
                <!-- OpenCode Go 官方用量窗口：非该类账号时组件自身不渲染 -->
                <OpenCodeGoUsagePanel :account="account" :active="activeTab === 'quota'" />
              </section>

              <section v-if="activeTab === 'statistics'" role="tabpanel">
                <AccountStatsPanel :account="account" />
              </section>

              <section v-show="activeTab === 'performance'" role="tabpanel" class="space-y-5">
                <div>
                  <h3 class="text-sm font-semibold text-gray-900 dark:text-white">{{ t('admin.accounts.usageDetails.performance24h') }}</h3>
                  <p class="mt-1 text-xs text-gray-500 dark:text-gray-400">{{ t('admin.accounts.usageDetails.performanceHint') }}</p>
                </div>
                <div v-if="performanceLoading" class="grid grid-cols-2 gap-3" aria-busy="true">
                  <div v-for="index in 6" :key="index" class="h-16 animate-pulse rounded-md bg-gray-100 dark:bg-dark-700" />
                </div>
                <div v-else-if="performanceStats?.stats?.length" class="space-y-5">
                  <div v-for="stat in performanceStats.stats" :key="stat.request_type">
                    <div class="mb-3 flex items-center justify-between gap-3 border-b border-gray-200 pb-2 dark:border-dark-600">
                      <div>
                        <span class="text-sm font-semibold text-gray-900 dark:text-white">{{ requestTypeLabel(stat.request_type) }}</span>
                        <span class="ml-2 text-xs text-gray-400 dark:text-gray-500">{{ stat.request_count }} {{ t('admin.accounts.usageDetails.requestsUnit') }}</span>
                      </div>
                      <span v-if="(stat.ws_preflight_fail_count || 0) > 0" class="rounded bg-amber-100 px-2 py-0.5 text-xs font-medium text-amber-700 dark:bg-amber-950/60 dark:text-amber-300">
                        {{ t('admin.accounts.usageDetails.preflightFailures', { count: stat.ws_preflight_fail_count || 0 }) }}
                      </span>
                    </div>
                    <div class="grid grid-cols-2 gap-x-5 gap-y-4 sm:grid-cols-3">
                      <MetricItem :label="t('admin.accounts.usageDetails.avgLatency')" :value="formatDuration(stat.avg_duration_ms)" />
                      <MetricItem :label="t('admin.accounts.usageDetails.p90Latency')" :value="formatDuration(stat.p90_duration_ms)" />
                      <MetricItem :label="t('admin.accounts.usageDetails.avgFirstToken')" :value="formatDuration(stat.avg_first_token_ms)" />
                      <MetricItem :label="t('admin.accounts.usageDetails.connectionReuse')" :value="formatPercent(stat.ws_conn_reused_rate)" />
                      <MetricItem :label="t('admin.accounts.usageDetails.queueWait')" :value="formatDuration(stat.avg_ws_queue_wait_ms)" />
                      <MetricItem :label="t('admin.accounts.usageDetails.payload')" :value="formatBytes(stat.avg_ws_payload_bytes)" />
                    </div>
                  </div>
                </div>
                <div v-else class="rounded-md border border-dashed border-gray-200 py-10 text-center text-sm text-gray-500 dark:border-dark-600 dark:text-gray-400">
                  {{ t('admin.accounts.usageDetails.noPerformanceData') }}
                </div>
              </section>
            </div>

          </aside>
        </Transition>
      </div>
    </Transition>
  </Teleport>
</template>

<script setup lang="ts">
import { computed, nextTick, onBeforeUnmount, ref, watch } from 'vue'
import { useI18n } from 'vue-i18n'
import type { Account, AccountUsageInfo, WindowStats } from '@/types'
import type { AccountPerformanceStats } from '@/api/admin/accounts'
import type { AccountUsagePresentation } from '@/utils/accountUsagePresentation'
import { buildAccountUsagePresentation } from '@/utils/accountUsagePresentation'
import Icon from '@/components/icons/Icon.vue'
import PlatformTypeBadge from '@/components/common/PlatformTypeBadge.vue'
import AccountUsageCell from './AccountUsageCell.vue'
import OpenCodeGoUsagePanel from './OpenCodeGoUsagePanel.vue'
import MetricItem from './MetricItem.vue'
import AccountStatsPanel from '@/components/admin/account/AccountStatsModal.vue'

type UsageTab = 'quota' | 'statistics' | 'performance'
type IconName = InstanceType<typeof Icon>['$props']['name']

const props = withDefaults(defineProps<{
  show: boolean
  account: Account | null
  todayStats?: WindowStats | null
  todayStatsLoading?: boolean
  performanceStats?: AccountPerformanceStats | null
  performanceLoading?: boolean
  manualRefreshToken?: number
  initialTab?: UsageTab
}>(), {
  todayStats: null,
  todayStatsLoading: false,
  performanceStats: null,
  performanceLoading: false,
  manualRefreshToken: 0,
  initialTab: 'quota'
})

const emit = defineEmits<{
  close: []
}>()

const { t } = useI18n()
const drawerRef = ref<HTMLElement | null>(null)
const closeButtonRef = ref<HTMLButtonElement | null>(null)
const activeTab = ref<UsageTab>('quota')
const previousActiveElement = ref<HTMLElement | null>(null)
const drawerTitleId = `account-usage-drawer-title-${Math.random().toString(36).slice(2)}`

const emptyPresentation = computed(() => buildAccountUsagePresentation({
  account: props.account || ({ id: 0, platform: 'openai', type: 'apikey' } as Account),
  usageInfo: null,
  todayStats: props.todayStats,
  t
}))

const usageState = ref<{
  usageInfo: AccountUsageInfo | null
  loading: boolean
  error: string | null
  presentation: AccountUsagePresentation
}>({
  usageInfo: null,
  loading: false,
  error: null,
  presentation: emptyPresentation.value
})

const tabs = computed<Array<{ key: UsageTab; label: string; icon: IconName }>>(() => [
  { key: 'quota', label: t('admin.accounts.usageDetails.tabs.quota'), icon: 'chart' },
  { key: 'statistics', label: t('admin.accounts.usageDetails.tabs.statistics'), icon: 'bolt' },
  { key: 'performance', label: t('admin.accounts.usageDetails.tabs.performance'), icon: 'clock' }
])

const accountSubscriptionExpiresAt = computed(() => {
  if (props.account?.expires_at) {
    return new Date(props.account.expires_at * 1000).toISOString()
  }
  return undefined
})

const handleUsageState = (state: typeof usageState.value) => {
  usageState.value = state
}

const handleKeydown = (event: KeyboardEvent) => {
  if (!props.show) return
  if (event.key === 'Escape') emit('close')
}

const syncActiveTabFromProps = () => {
  activeTab.value = (props.initialTab as UsageTab) || 'quota'
}

watch(
  () => props.show,
  async (show) => {
    if (show) {
      syncActiveTabFromProps()
      previousActiveElement.value = document.activeElement as HTMLElement | null
      await nextTick()
      closeButtonRef.value?.focus()
      window.addEventListener('keydown', handleKeydown)
      return
    }
    window.removeEventListener('keydown', handleKeydown)
    previousActiveElement.value?.focus()
  },
  { immediate: true }
)

watch(
  () => props.account?.id,
  () => {
    if (!props.show) {
      syncActiveTabFromProps()
    } else if (props.initialTab) {
      activeTab.value = props.initialTab as UsageTab
    }
    usageState.value = {
      usageInfo: null,
      loading: false,
      error: null,
      presentation: emptyPresentation.value
    }
    }
)

watch(
  () => props.initialTab,
  (tab) => {
    if (!props.show || !tab) return
    activeTab.value = tab as UsageTab
  }
)

onBeforeUnmount(() => {
  window.removeEventListener('keydown', handleKeydown)
})

const formatDuration = (value?: number | null) => {
  if (value == null || !Number.isFinite(value)) return '-'
  if (value >= 1000) return `${(value / 1000).toFixed(1)}s`
  return `${Math.round(value)}ms`
}

const formatPercent = (value?: number | null) => {
  if (value == null || !Number.isFinite(value)) return '-'
  return `${Math.round(value * 100)}%`
}

const formatBytes = (value?: number | null) => {
  if (value == null || !Number.isFinite(value)) return '-'
  if (value >= 1024 * 1024) return `${(value / 1024 / 1024).toFixed(1)}MB`
  if (value >= 1024) return `${(value / 1024).toFixed(1)}KB`
  return `${Math.round(value)}B`
}

const requestTypeLabel = (requestType: string) => {
  if (requestType === 'ws_v2') return 'WS'
  if (requestType === 'stream') return t('admin.accounts.usageDetails.requestTypeStream')
  if (requestType === 'compact') return 'Compact'
  return requestType || '-'
}
</script>
