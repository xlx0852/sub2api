<template>
  <div class="card p-4">
    <!-- Toolbar: filters + actions in one wrapping row (labels folded into placeholders / inline prefixes) -->
    <div class="flex flex-wrap items-center gap-2.5">
      <!-- User Search -->
      <div ref="userSearchRef" class="usage-filter-dropdown relative min-w-[170px] basis-[200px] flex-1 max-w-[260px]">
        <input
          v-model="userKeyword"
          type="text"
          class="input pr-8"
          :aria-label="t('admin.usage.userFilter')"
          :placeholder="t('admin.usage.searchUserPlaceholder')"
          @input="debounceUserSearch"
          @focus="showUserDropdown = true"
        />
        <button
          v-if="filters.user_id"
          type="button"
          @click="clearUser"
          class="absolute right-2 top-1/2 -translate-y-1/2 text-gray-400"
          aria-label="Clear user filter"
        >
          ✕
        </button>
        <div
          v-if="showUserDropdown && (userResults.length > 0 || userKeyword)"
          class="absolute left-0 right-0 top-full z-50 mt-1 max-h-60 overflow-auto rounded-lg border bg-white shadow-lg dark:bg-gray-800"
        >
          <button
            v-for="u in userResults"
            :key="u.id"
            type="button"
            @click="selectUser(u)"
            class="w-full px-4 py-2 text-left hover:bg-gray-100 dark:hover:bg-gray-700"
          >
            <span>{{ u.email }}<span v-if="u.deleted" class="ml-1 text-xs text-gray-400">（{{ t('admin.usage.userDeletedBadge') }}）</span></span>
            <span class="ml-2 text-xs text-gray-400">#{{ u.id }}</span>
          </button>
        </div>
      </div>

      <!-- API Key Search -->
      <div ref="apiKeySearchRef" class="usage-filter-dropdown relative min-w-[170px] basis-[200px] flex-1 max-w-[260px]">
        <input
          v-model="apiKeyKeyword"
          type="text"
          class="input pr-8"
          :aria-label="t('usage.apiKeyFilter')"
          :placeholder="t('admin.usage.searchApiKeyPlaceholder')"
          @input="debounceApiKeySearch"
          @focus="onApiKeyFocus"
        />
        <button
          v-if="filters.api_key_id"
          type="button"
          @click="onClearApiKey"
          class="absolute right-2 top-1/2 -translate-y-1/2 text-gray-400"
          aria-label="Clear API key filter"
        >
          ✕
        </button>
        <div
          v-if="showApiKeyDropdown && apiKeyResults.length > 0"
          class="absolute left-0 right-0 top-full z-50 mt-1 max-h-60 overflow-auto rounded-lg border bg-white shadow-lg dark:bg-gray-800"
        >
          <button
            v-for="k in apiKeyResults"
            :key="k.id"
            type="button"
            @click="selectApiKey(k)"
            class="w-full px-4 py-2 text-left hover:bg-gray-100 dark:hover:bg-gray-700"
          >
            <span class="truncate">{{ k.name || `#${k.id}` }}</span>
            <span class="ml-2 text-xs text-gray-400">#{{ k.id }}</span>
          </button>
        </div>
      </div>

      <!-- Model Filter -->
      <div class="usage-filter-select relative min-w-[160px] basis-[175px] flex-1 max-w-[235px]">
        <span class="pointer-events-none absolute left-3 top-1/2 z-10 max-w-[4.25rem] -translate-y-1/2 truncate text-xs font-medium text-gray-500 dark:text-gray-400" :title="t('usage.model')">{{ t('usage.model') }}</span>
        <Select v-model="filters.model" :options="modelOptions" searchable @change="emitChange" />
      </div>

      <!-- Account Filter -->
      <div ref="accountSearchRef" class="usage-filter-dropdown relative min-w-[170px] basis-[200px] flex-1 max-w-[260px]">
        <input
          v-model="accountKeyword"
          type="text"
          class="input pr-8"
          :aria-label="t('admin.usage.account')"
          :placeholder="t('admin.usage.searchAccountPlaceholder')"
          @input="debounceAccountSearch"
          @focus="showAccountDropdown = true"
        />
        <button
          v-if="filters.account_id"
          type="button"
          @click="clearAccount"
          class="absolute right-2 top-1/2 -translate-y-1/2 text-gray-400"
          aria-label="Clear account filter"
        >
          ✕
        </button>
        <div
          v-if="showAccountDropdown && (accountResults.length > 0 || accountKeyword)"
          class="absolute left-0 right-0 top-full z-50 mt-1 max-h-60 overflow-auto rounded-lg border bg-white shadow-lg dark:bg-gray-800"
        >
          <button
            v-for="a in accountResults"
            :key="a.id"
            type="button"
            @click="selectAccount(a)"
            class="w-full px-4 py-2 text-left hover:bg-gray-100 dark:hover:bg-gray-700"
          >
            <span class="truncate">{{ a.name }}</span>
            <span class="ml-2 text-xs text-gray-400">#{{ a.id }}</span>
          </button>
        </div>
      </div>

      <!-- Request Type Filter (usage only) -->
      <div v-if="mode !== 'errors'" class="usage-filter-select relative min-w-[160px] basis-[175px] flex-1 max-w-[235px]">
        <span class="pointer-events-none absolute left-3 top-1/2 z-10 max-w-[4.25rem] -translate-y-1/2 truncate text-xs font-medium text-gray-500 dark:text-gray-400" :title="t('usage.type')">{{ t('usage.type') }}</span>
        <Select v-model="filters.request_type" :options="requestTypeOptions" @change="emitChange" />
      </div>

      <!-- Billing Type Filter (usage only) -->
      <div v-if="mode !== 'errors'" class="usage-filter-select relative min-w-[160px] basis-[175px] flex-1 max-w-[235px]">
        <span class="pointer-events-none absolute left-3 top-1/2 z-10 max-w-[4.25rem] -translate-y-1/2 truncate text-xs font-medium text-gray-500 dark:text-gray-400" :title="t('admin.usage.billingType')">{{ t('admin.usage.billingType') }}</span>
        <Select v-model="filters.billing_type" :options="billingTypeOptions" @change="emitChange" />
      </div>

      <!-- Billing Mode Filter (usage only) -->
      <div v-if="mode !== 'errors'" class="usage-filter-select relative min-w-[160px] basis-[175px] flex-1 max-w-[235px]">
        <span class="pointer-events-none absolute left-3 top-1/2 z-10 max-w-[4.25rem] -translate-y-1/2 truncate text-xs font-medium text-gray-500 dark:text-gray-400" :title="t('admin.usage.billingMode')">{{ t('admin.usage.billingMode') }}</span>
        <Select v-model="filters.billing_mode" :options="billingModeOptions" @change="emitChange" />
      </div>

      <!-- Error Phase Filter (errors only) -->
      <div v-if="mode === 'errors'" class="usage-filter-select relative min-w-[160px] basis-[175px] flex-1 max-w-[235px]">
        <span class="pointer-events-none absolute left-3 top-1/2 z-10 max-w-[4.25rem] -translate-y-1/2 truncate text-xs font-medium text-gray-500 dark:text-gray-400" :title="t('admin.ops.errorLog.type')">{{ t('admin.ops.errorLog.type') }}</span>
        <Select v-model="filters.error_phase" :options="errorPhaseOptions" @change="emitChange" />
      </div>

      <!-- Error Category Filter (errors only) -->
      <div v-if="mode === 'errors'" class="usage-filter-select relative min-w-[160px] basis-[175px] flex-1 max-w-[235px]">
        <span class="pointer-events-none absolute left-3 top-1/2 z-10 max-w-[4.25rem] -translate-y-1/2 truncate text-xs font-medium text-gray-500 dark:text-gray-400" :title="t('usage.errors.category')">{{ t('usage.errors.category') }}</span>
        <Select v-model="filters.error_category" :options="errorCategoryOptions" @change="emitChange" />
      </div>

      <!-- Status Code Filter (errors only) -->
      <div v-if="mode === 'errors'" class="usage-filter-select relative min-w-[160px] basis-[175px] flex-1 max-w-[235px]">
        <span class="pointer-events-none absolute left-3 top-1/2 z-10 max-w-[4.25rem] -translate-y-1/2 truncate text-xs font-medium text-gray-500 dark:text-gray-400" :title="t('admin.ops.errorLog.status')">{{ t('admin.ops.errorLog.status') }}</span>
        <Select v-model="filters.status_code" :options="statusCodeOptions" @change="emitChange" />
      </div>

      <!-- Group Filter -->
      <div class="usage-filter-select relative min-w-[160px] basis-[175px] flex-1 max-w-[235px]">
        <span class="pointer-events-none absolute left-3 top-1/2 z-10 max-w-[4.25rem] -translate-y-1/2 truncate text-xs font-medium text-gray-500 dark:text-gray-400" :title="t('admin.usage.group')">{{ t('admin.usage.group') }}</span>
        <Select v-model="filters.group_id" :options="groupOptions" searchable @change="emitChange" />
      </div>

      <!-- Actions -->
      <div v-if="showActions" class="ml-auto flex shrink-0 flex-wrap items-center gap-2.5">
        <button type="button" @click="$emit('refresh')" class="btn btn-secondary">
          {{ t('common.refresh') }}
        </button>
        <button type="button" @click="$emit('reset')" class="btn btn-secondary">
          {{ t('common.reset') }}
        </button>
        <slot name="after-reset" />
        <template v-if="mode !== 'errors'">
          <button type="button" @click="$emit('cleanup')" class="btn btn-danger">
            {{ t('admin.usage.cleanup.button') }}
          </button>
          <button type="button" @click="$emit('export')" :disabled="exporting" class="btn btn-primary">
            {{ t('usage.exportExcel') }}
          </button>
        </template>
      </div>
    </div>
  </div>
</template>

<style scoped>
.usage-filter-select :deep(.select-trigger) {
  padding-left: 5.25rem;
}
</style>

<script setup lang="ts">
import { ref, onMounted, onUnmounted, toRef, watch, computed } from 'vue'
import { useI18n } from 'vue-i18n'
import { adminAPI } from '@/api/admin'
import Select, { type SelectOption } from '@/ui/Select.vue'
import { COMMON_ERROR_STATUS_CODES } from '@/utils/errorBadges'
import type { SimpleApiKey, SimpleUser } from '@/api/admin/usage'

type ModelValue = Record<string, any>

interface Props {
  modelValue: ModelValue
  exporting: boolean
  startDate: string
  endDate: string
  showActions?: boolean
  modelOptions?: string[]
  /** errors 模式:隐藏用量专属字段/按钮,显示错误类型+状态码(错误请求 tab 用) */
  mode?: 'usage' | 'errors'
}

const props = withDefaults(defineProps<Props>(), {
  showActions: true,
  mode: 'usage'
})
const emit = defineEmits([
  'update:modelValue',
  'change',
  'refresh',
  'reset',
  'export',
  'cleanup'
])

const { t } = useI18n()
const filters = toRef(props, 'modelValue')

const userSearchRef = ref<HTMLElement | null>(null)
const apiKeySearchRef = ref<HTMLElement | null>(null)
const accountSearchRef = ref<HTMLElement | null>(null)

const userKeyword = ref('')
const userResults = ref<SimpleUser[]>([])
const showUserDropdown = ref(false)
let userSearchTimeout: ReturnType<typeof setTimeout> | null = null

const apiKeyKeyword = ref('')
const apiKeyResults = ref<SimpleApiKey[]>([])
const showApiKeyDropdown = ref(false)
let apiKeySearchTimeout: ReturnType<typeof setTimeout> | null = null

interface SimpleAccount {
  id: number
  name: string
}
const accountKeyword = ref('')
const accountResults = ref<SimpleAccount[]>([])
const showAccountDropdown = ref(false)
let accountSearchTimeout: ReturnType<typeof setTimeout> | null = null

const modelOptions = computed<SelectOption[]>(() => [
  { value: null, label: t('admin.usage.allModels') },
  ...(props.modelOptions ?? []).map((m) => ({ value: m, label: m })),
])
const groupOptions = ref<SelectOption[]>([{ value: null, label: t('admin.usage.allGroups') }])

const requestTypeOptions = ref<SelectOption[]>([
  { value: null, label: t('admin.usage.allTypes') },
  { value: 'ws_v2', label: t('usage.ws') },
  { value: 'stream', label: t('usage.stream') },
  { value: 'sync', label: t('usage.sync') },
  { value: 'cyber', label: t('usage.cyber') },
  { value: 'compact', label: t('usage.compact') }
])

const billingTypeOptions = ref<SelectOption[]>([
  { value: null, label: t('admin.usage.allBillingTypes') },
  { value: 0, label: t('admin.usage.billingTypeBalance') },
  { value: 1, label: t('admin.usage.billingTypeSubscription') }
])

// 错误类型对应后端 phase 参数(与错误表"类型"徽章同语义)
const errorPhaseOptions = computed<SelectOption[]>(() => [
  { value: null, label: t('admin.usage.allTypes') },
  { value: 'upstream', label: t('admin.ops.errorLog.typeUpstream') },
  { value: 'request', label: t('admin.ops.errorLog.typeRequest') },
  { value: 'auth', label: t('admin.ops.errorLog.typeAuth') },
  { value: 'routing', label: t('admin.ops.errorLog.typeRouting') },
  { value: 'internal', label: t('admin.ops.errorLog.typeInternal') },
])

// 分类码同用户端 /usage 错误筛选;"other" 无法反查为过滤条件,刻意不列
const errorCategoryCodes = ['auth', 'rate_limit', 'quota', 'invalid_request', 'service_unavailable', 'upstream', 'internal', 'cyber']

const errorCategoryOptions = computed<SelectOption[]>(() => [
  { value: null, label: t('usage.errors.allCategories') },
  ...errorCategoryCodes.map((c) => ({ value: c, label: t('usage.errors.categories.' + c) })),
])

const statusCodeOptions = computed<SelectOption[]>(() => [
  { value: null, label: t('usage.errors.allStatuses') },
  ...COMMON_ERROR_STATUS_CODES.map((c) => ({ value: c, label: String(c) })),
])

const billingModeOptions = ref<SelectOption[]>([
  { value: null, label: t('admin.usage.allBillingModes') },
  { value: 'token', label: t('admin.usage.billingModeToken') },
  { value: 'per_request', label: t('admin.usage.billingModePerRequest') },
  { value: 'image', label: t('admin.usage.billingModeImage') }
])

const emitChange = () => emit('change')

const debounceUserSearch = () => {
  if (userSearchTimeout) clearTimeout(userSearchTimeout)
  userSearchTimeout = setTimeout(async () => {
    if (!userKeyword.value) {
      userResults.value = []
      return
    }
    try {
      const results = await adminAPI.usage.searchUsers(userKeyword.value)
      userResults.value = results.sort((a, b) => Number(a.deleted) - Number(b.deleted))
    } catch {
      userResults.value = []
    }
  }, 300)
}

const debounceApiKeySearch = () => {
  if (apiKeySearchTimeout) clearTimeout(apiKeySearchTimeout)
  apiKeySearchTimeout = setTimeout(async () => {
    try {
      apiKeyResults.value = await adminAPI.usage.searchApiKeys(
        filters.value.user_id,
        apiKeyKeyword.value || ''
      )
    } catch {
      apiKeyResults.value = []
    }
  }, 300)
}

const selectUser = async (u: SimpleUser) => {
  userKeyword.value = u.email
  showUserDropdown.value = false
  filters.value.user_id = u.id
  clearApiKey()

  // Auto-load API keys for this user
  try {
    apiKeyResults.value = await adminAPI.usage.searchApiKeys(u.id, '')
  } catch {
    apiKeyResults.value = []
  }

  emitChange()
}

const clearUser = () => {
  userKeyword.value = ''
  userResults.value = []
  showUserDropdown.value = false
  filters.value.user_id = undefined
  clearApiKey()
  emitChange()
}

const selectApiKey = (k: SimpleApiKey) => {
  apiKeyKeyword.value = k.name || String(k.id)
  showApiKeyDropdown.value = false
  filters.value.api_key_id = k.id
  emitChange()
}

const clearApiKey = () => {
  apiKeyKeyword.value = ''
  apiKeyResults.value = []
  showApiKeyDropdown.value = false
  filters.value.api_key_id = undefined
}

const onClearApiKey = () => {
  clearApiKey()
  emitChange()
}

const debounceAccountSearch = () => {
  if (accountSearchTimeout) clearTimeout(accountSearchTimeout)
  accountSearchTimeout = setTimeout(async () => {
    if (!accountKeyword.value) {
      accountResults.value = []
      return
    }
    try {
      const res = await adminAPI.accounts.list(1, 20, { search: accountKeyword.value })
      accountResults.value = res.items.map((a) => ({ id: a.id, name: a.name }))
    } catch {
      accountResults.value = []
    }
  }, 300)
}

const selectAccount = (a: SimpleAccount) => {
  accountKeyword.value = a.name
  showAccountDropdown.value = false
  filters.value.account_id = a.id
  emitChange()
}

const clearAccount = () => {
  accountKeyword.value = ''
  accountResults.value = []
  showAccountDropdown.value = false
  filters.value.account_id = undefined
  emitChange()
}

const onApiKeyFocus = () => {
  showApiKeyDropdown.value = true
  // Trigger search if no results yet
  if (apiKeyResults.value.length === 0) {
    debounceApiKeySearch()
  }
}

const onDocumentClick = (e: MouseEvent) => {
  const target = e.target as Node | null
  if (!target) return

  const clickedInsideUser = userSearchRef.value?.contains(target) ?? false
  const clickedInsideApiKey = apiKeySearchRef.value?.contains(target) ?? false
  const clickedInsideAccount = accountSearchRef.value?.contains(target) ?? false

  if (!clickedInsideUser) showUserDropdown.value = false
  if (!clickedInsideApiKey) showApiKeyDropdown.value = false
  if (!clickedInsideAccount) showAccountDropdown.value = false
}

watch(
  () => props.startDate,
  (value) => {
    filters.value.start_date = value
  },
  { immediate: true }
)

watch(
  () => props.endDate,
  (value) => {
    filters.value.end_date = value
  },
  { immediate: true }
)

watch(
  () => filters.value.user_id,
  (userId) => {
    if (!userId) {
      userKeyword.value = ''
      userResults.value = []
    }
  }
)

watch(
  () => filters.value.api_key_id,
  (apiKeyId) => {
    if (!apiKeyId) {
      apiKeyKeyword.value = ''
      apiKeyResults.value = []
    }
  }
)

watch(
  () => filters.value.account_id,
  (accountId) => {
    if (!accountId) {
      accountKeyword.value = ''
      accountResults.value = []
    }
  }
)

onMounted(async () => {
  document.addEventListener('click', onDocumentClick)
  try {
    const gs = await adminAPI.groups.list(1, 1000)
    groupOptions.value.push(...gs.items.map((g: any) => ({ value: g.id, label: g.name })))
  } catch {
    // Ignore filter option loading errors (page still usable)
  }
})

onUnmounted(() => {
  document.removeEventListener('click', onDocumentClick)
})
</script>
