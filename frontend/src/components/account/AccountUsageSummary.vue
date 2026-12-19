<template>
  <button
    type="button"
    class="group flex w-full min-w-0 max-w-full items-center gap-2 rounded-md border border-transparent px-2 py-1 text-left transition-colors hover:border-gray-200 hover:bg-gray-50 focus:outline-none focus:ring-2 focus:ring-primary-500/40 dark:hover:border-dark-600 dark:hover:bg-white/[0.03]"
    :aria-label="t('admin.accounts.usageDetails.viewDetails')"
    :title="summaryTitle"
    @click="emit('open')"
  >
    <div v-if="loading" class="flex h-8 min-w-0 flex-1 items-center gap-2" aria-busy="true">
      <div class="h-5 w-14 animate-pulse rounded bg-gray-200 dark:bg-dark-700" />
      <div class="h-2 min-w-0 flex-1 animate-pulse rounded bg-gray-200 dark:bg-dark-700" />
      <div class="h-5 w-12 animate-pulse rounded bg-gray-200 dark:bg-dark-700" />
    </div>

    <div v-else class="min-w-0 flex-1 space-y-1">
      <div v-if="hasPrimaryWindows" class="grid gap-1">
        <span v-if="presentation.plan" class="min-w-0 truncate text-[9px] text-gray-500 dark:text-gray-400" :title="presentation.plan">
          {{ presentation.plan }}
        </span>

        <div
          v-for="window in primaryWindows"
          :key="window.key"
          class="flex min-w-0 items-center gap-1.5 text-[10px] leading-4 tabular-nums"
          :title="windowTitle(window)"
        >
          <span class="w-7 shrink-0 truncate font-medium text-gray-600 dark:text-gray-300">{{ window.label }}</span>
          <span class="h-1.5 min-w-5 flex-1 overflow-hidden rounded-full bg-gray-200 dark:bg-dark-700">
            <span :class="['block h-full rounded-full', windowBarClass(window.utilization)]" :style="{ width: `${Math.min(window.utilization, 100)}%` }" />
          </span>
          <span :class="['w-[38px] shrink-0 text-right', windowValueClass(window.utilization)]">{{ window.displayPercent || formatUsagePercent(window.utilization) }}</span>
        </div>
      </div>

      <div v-else-if="presentation.today" class="min-w-0">
        <div v-if="presentation.plan" class="mb-1 max-w-[120px] truncate text-[9px] leading-3 text-gray-400 dark:text-gray-500" :title="presentation.plan">
          {{ presentation.plan }}
        </div>
        <div class="grid min-w-0 grid-cols-3 gap-2 text-[10px] leading-4">
          <span class="min-w-0">
            <span class="block truncate text-[9px] text-gray-400 dark:text-gray-500">{{ t('usage.totalRequests') }}</span>
            <span class="block whitespace-nowrap tabular-nums text-gray-700 dark:text-gray-200">{{ formatCompactNumber(presentation.today.requests, { allowBillions: false }) }}</span>
          </span>
          <span class="min-w-0">
            <span class="block truncate text-[9px] text-gray-400 dark:text-gray-500">{{ t('usage.totalTokens') }}</span>
            <span class="block whitespace-nowrap tabular-nums text-gray-700 dark:text-gray-200">{{ formatCompactNumber(presentation.today.tokens) }}</span>
          </span>
          <span class="min-w-0">
            <span class="block truncate text-[9px] text-gray-400 dark:text-gray-500">{{ t('usage.accountCost') }}</span>
            <span class="block whitespace-nowrap tabular-nums text-gray-700 dark:text-gray-200">${{ presentation.today.cost.toFixed(2) }}</span>
          </span>
        </div>
      </div>

      <div v-else class="flex min-w-0 items-center gap-1.5 text-[10px] text-gray-400 dark:text-gray-500">
        <span v-if="presentation.plan" class="max-w-[72px] shrink-0 truncate text-gray-500 dark:text-gray-400" :title="presentation.plan">
          {{ presentation.plan }}
        </span>
        <Icon name="infoCircle" size="xs" />
        <span class="truncate">{{ error || t('admin.accounts.usageDetails.noUsageData') }}</span>
      </div>

      <div v-if="presentation.today && primaryWindows.length" class="flex min-w-0 items-center gap-2 text-[9px] leading-3 text-gray-400 dark:text-gray-500 tabular-nums">
        <span class="truncate">{{ formatCompactNumber(presentation.today.requests, { allowBillions: false }) }} req</span>
        <span class="truncate">{{ formatCompactNumber(presentation.today.tokens) }}</span>
        <span class="truncate">${{ presentation.today.cost.toFixed(2) }}</span>
      </div>
    </div>

    <Icon
      name="chevronRight"
      size="xs"
      class="shrink-0 text-gray-400 opacity-60 transition-opacity group-hover:text-primary-600 group-hover:opacity-100 dark:text-gray-500 dark:group-hover:text-primary-400"
    />
    <span class="sr-only">{{ t('admin.accounts.usageDetails.viewDetails') }}</span>
  </button>
</template>

<script setup lang="ts">
import { computed, ref } from 'vue'
import { useIntervalFn } from '@vueuse/core'
import { useI18n } from 'vue-i18n'
import Icon from '@/components/icons/Icon.vue'
import { formatCompactNumber } from '@/utils/format'
import { formatUsagePercent } from '@/utils/usagePercent'
import type { AccountUsagePresentation } from '@/utils/accountUsagePresentation'

const props = withDefaults(defineProps<{
  presentation: AccountUsagePresentation
  loading?: boolean
  error?: string | null
}>(), {
  loading: false,
  error: null
})

const emit = defineEmits<{
  open: []
}>()

const { t } = useI18n()
const now = ref(Date.now())
useIntervalFn(() => { now.value = Date.now() }, 60_000)

const primaryWindows = computed(() => props.presentation.windows.slice(0, 2))
const hasPrimaryWindows = computed(() => primaryWindows.value.length > 0)

const summaryTitle = computed(() => {
  const parts: string[] = []
  if (props.presentation.plan) parts.push(props.presentation.plan)
  for (const window of primaryWindows.value) {
    const reset = formatResetTime(window.resetsAt, window.clockOffsetMs)
    parts.push(`${window.label}: ${window.displayPercent || formatUsagePercent(window.utilization)}${reset !== '-' ? ` · ${reset}` : ''}`)
  }
  if (props.presentation.today) {
    parts.push(`${formatCompactNumber(props.presentation.today.requests, { allowBillions: false })} req · ${formatCompactNumber(props.presentation.today.tokens)} · $${props.presentation.today.cost.toFixed(2)}`)
  }
  if (parts.length === 0) parts.push(props.error || t('admin.accounts.usageDetails.noUsageData'))
  return parts.join('\n')
})

const windowTitle = (window: NonNullable<AccountUsagePresentation['windows']>[number]) => {
  const reset = formatResetTime(window.resetsAt, window.clockOffsetMs)
  return reset === '-' ? `${window.label}: ${window.displayPercent || formatUsagePercent(window.utilization)}` : `${window.label}: ${window.displayPercent || formatUsagePercent(window.utilization)} · ${reset}`
}

const windowBarClass = (utilization: number) => {
  if (utilization >= 100) return 'bg-red-500 dark:bg-red-400'
  if (utilization >= 80) return 'bg-amber-500 dark:bg-amber-400'
  return 'bg-emerald-500 dark:bg-emerald-400'
}

const windowValueClass = (utilization: number) => {
  if (utilization >= 100) return 'font-semibold text-red-600 dark:text-red-300'
  if (utilization >= 80) return 'font-semibold text-amber-600 dark:text-amber-300'
  return 'text-gray-600 dark:text-gray-300'
}

const formatResetTime = (value: string | null, clockOffsetMs = 0): string => {
  if (!value) return '-'
  const resetAt = new Date(value).getTime()
  if (!Number.isFinite(resetAt)) return '-'
  const diffMinutes = Math.max(0, Math.floor((resetAt - (now.value + clockOffsetMs)) / 60_000))
  if (diffMinutes <= 0) return t('usage.resetNow')
  const hours = Math.floor(diffMinutes / 60)
  if (hours >= 24) return `${Math.floor(hours / 24)}d ${hours % 24}h`
  if (hours > 0) return `${hours}h ${diffMinutes % 60}m`
  return `${diffMinutes}m`
}
</script>
