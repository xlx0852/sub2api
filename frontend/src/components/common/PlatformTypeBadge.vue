<template>
  <div v-if="compact" class="inline-flex max-w-full items-center gap-1 text-[10px] font-medium leading-4">
    <div class="inline-flex shrink-0 items-center overflow-hidden rounded">
      <span :class="['inline-flex items-center gap-0.5 px-1.5 py-0.5', platformClass]">
        <PlatformIcon :platform="platform" size="xs" />
        <span>{{ platformLabel }}</span>
      </span>
      <span :class="['inline-flex items-center gap-0.5 px-1 py-0.5', typeClass]">
        <Icon v-if="type === 'service_account'" name="cloud" size="xs" />
        <Icon v-else name="key" size="xs" />
        <span>{{ typeLabel }}</span>
      </span>
    </div>
    <span
      v-if="compactDetails.length"
      class="inline-flex h-5 shrink-0 items-center rounded bg-gray-100 px-1.5 text-[10px] text-gray-500 dark:bg-dark-700 dark:text-dark-300"
      :title="compactDetails.join(' · ')"
    >
      +{{ compactDetails.length }}
    </span>
  </div>

  <div v-else class="inline-flex max-w-full flex-wrap items-center gap-1 text-xs font-medium">
    <!-- Keep related badges together while allowing each group to wrap as a unit. -->
    <div class="inline-flex shrink-0 items-center overflow-hidden rounded-md">
      <span :class="['inline-flex items-center gap-1 px-2 py-1', platformClass]">
        <PlatformIcon :platform="platform" size="xs" />
        <span>{{ platformLabel }}</span>
      </span>
      <span :class="['inline-flex items-center gap-1 px-1.5 py-1', typeClass]">
        <!-- Vertex icon -->
        <Icon v-if="type === 'service_account'" name="cloud" size="xs" />
        <Icon v-else name="key" size="xs" />
        <span>{{ typeLabel }}</span>
      </span>
    </div>
    <div v-if="planLabel" class="inline-flex shrink-0 items-center overflow-hidden rounded-md">
      <span v-if="planLabel" :class="['inline-flex items-center gap-1 px-1.5 py-1', planBadgeClass]">
        <span>{{ planLabel }}</span>
      </span>
    </div>
    <div
      v-if="expiresLabel"
      class="inline-flex h-6 shrink-0 items-center whitespace-nowrap px-0.5 text-[10px] leading-tight text-gray-400 dark:text-gray-500"
      :title="subscriptionExpiresAt"
    >
      {{ expiresLabel }}
    </div>
  </div>
</template>

<script setup lang="ts">
import { computed } from 'vue'
import { useI18n } from 'vue-i18n'
import type { AccountPlatform, AccountType } from '@/types'
import PlatformIcon from './PlatformIcon.vue'
import Icon from '@/components/icons/Icon.vue'

const { t } = useI18n()

interface Props {
  platform: AccountPlatform
  type: AccountType
  planType?: string
  subscriptionExpiresAt?: string
  compact?: boolean
}

const props = defineProps<Props>()

const platformLabel = computed(() => {
  if (props.platform === 'anthropic') return 'Anthropic'
  if (props.platform === 'openai') return 'OpenAI'
  if (props.platform === 'antigravity') return 'Antigravity'
  if (props.platform === 'grok') return 'Grok'
  if (props.platform === 'kimi') return 'Kimi'
  if (props.platform === 'typesafe') return 'TypeSafe'
  if (props.platform === 'gemini') return 'Gemini'
  // 未知平台回退显示原始值，而不是伪装成 Gemini。
  return props.platform || 'Unknown'
})

const typeLabel = computed(() => {
  switch (props.type) {
    case 'apikey':
      return 'Key'
    case 'service_account':
      return 'Vertex'
    default:
      return props.type
  }
})

const planLabel = computed(() => {
  if (!props.planType) return ''
  const lower = props.planType.toLowerCase()
  if (props.platform === 'openai' && lower !== 'abnormal') {
    return props.planType.toUpperCase()
  }
  switch (lower) {
    case 'plus':
      return 'Plus'
    case 'team':
      return 'Team'
    case 'chatgptpro':
    case 'pro':
      return 'Pro'
    case 'free':
      return 'Free'
    case 'abnormal':
      return t('admin.accounts.subscriptionAbnormal')
    default:
      return props.planType
  }
})

const platformClass = computed(() => {
  if (props.platform === 'anthropic') {
    return 'bg-orange-100 text-orange-700 dark:bg-orange-900/30 dark:text-orange-400'
  }
  if (props.platform === 'openai') {
    return 'bg-emerald-100 text-emerald-700 dark:bg-emerald-900/30 dark:text-emerald-400'
  }
  if (props.platform === 'antigravity') {
    return 'bg-purple-100 text-purple-700 dark:bg-purple-900/30 dark:text-purple-400'
  }
  if (props.platform === 'grok') {
    return 'bg-zinc-100 text-zinc-700 dark:bg-zinc-800 dark:text-zinc-300'
  }
  if (props.platform === 'typesafe') {
    return 'bg-teal-100 text-teal-700 dark:bg-teal-900/30 dark:text-teal-400'
  }
  if (props.platform === 'gemini') {
    return 'bg-blue-100 text-blue-700 dark:bg-blue-900/30 dark:text-blue-400'
  }
  return 'bg-gray-100 text-gray-700 dark:bg-dark-700 dark:text-dark-300'
})

const typeClass = computed(() => {
  if (props.platform === 'anthropic') {
    return 'bg-orange-100 text-orange-600 dark:bg-orange-900/30 dark:text-orange-400'
  }
  if (props.platform === 'openai') {
    return 'bg-emerald-100 text-emerald-600 dark:bg-emerald-900/30 dark:text-emerald-400'
  }
  if (props.platform === 'antigravity') {
    return 'bg-purple-100 text-purple-600 dark:bg-purple-900/30 dark:text-purple-400'
  }
  if (props.platform === 'grok') {
    return 'bg-zinc-100 text-zinc-600 dark:bg-zinc-800 dark:text-zinc-300'
  }
  if (props.platform === 'typesafe') {
    return 'bg-teal-100 text-teal-600 dark:bg-teal-900/30 dark:text-teal-400'
  }
  return 'bg-blue-100 text-blue-600 dark:bg-blue-900/30 dark:text-blue-400'
})

const planBadgeClass = computed(() => {
  if (props.planType && props.planType.toLowerCase() === 'abnormal') {
    return 'bg-red-100 text-red-600 dark:bg-red-900/30 dark:text-red-400'
  }
  return typeClass.value
})

// Subscription expiration label (non-free only)
const expiresLabel = computed(() => {
  if (!props.subscriptionExpiresAt || !props.planType) return ''
  if (props.planType.toLowerCase() === 'free') return ''
  try {
    const d = new Date(props.subscriptionExpiresAt)
    if (isNaN(d.getTime())) return ''
    const yyyy = d.getFullYear()
    const mm = String(d.getMonth() + 1).padStart(2, '0')
    const dd = String(d.getDate()).padStart(2, '0')
    return `${t('admin.accounts.subscriptionExpires')} ${yyyy}-${mm}-${dd}`
  } catch {
    return ''
  }
})

const compactDetails = computed(() => {
  const details: string[] = []
  if (planLabel.value) details.push(planLabel.value)
  if (expiresLabel.value) details.push(expiresLabel.value)
  return details
})
</script>
