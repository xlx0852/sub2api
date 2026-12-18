<template>
  <div :class="compact ? 'space-y-3' : 'space-y-4'">
    <!-- 基本信息 -->
    <div class="grid grid-cols-1 gap-3 sm:grid-cols-2 lg:grid-cols-4">
      <label class="text-xs">
        <span class="mb-1.5 block font-medium text-gray-600 dark:text-gray-300">{{ t('admin.pricing.form.model') }}</span>
        <Select
          v-if="!modelId"
          :modelValue="draft.model_id"
          :options="modelOptions"
          :placeholder="t('admin.pricing.form.selectModel')"
          @update:modelValue="draft.model_id = String($event || '')"
        />
        <input v-else :value="modelId" disabled class="input font-mono text-xs opacity-70" />
      </label>
      <label class="text-xs">
        <span class="mb-1.5 block font-medium text-gray-600 dark:text-gray-300">{{ t('admin.pricing.form.group') }}</span>
        <div v-if="fixedGroupId !== undefined" class="input flex items-center text-xs opacity-70">
          {{ groupLabel(fixedGroupId) }}
        </div>
        <Select
          v-else
          :modelValue="draft.group_id"
          :options="groupOptions"
          @update:modelValue="draft.group_id = $event == null ? null : Number($event)"
        />
      </label>
      <label v-if="draft.price_mode === 'manual'" class="text-xs">
        <span class="mb-1.5 block font-medium text-gray-600 dark:text-gray-300">{{ t('admin.pricing.form.billingMode') }}</span>
        <Select
          :modelValue="draft.billing_mode"
          :options="billingModeOptions"
          @update:modelValue="setBillingMode(String($event))"
        />
      </label>
      <label v-if="draft.price_mode === 'manual'" class="text-xs">
        <span class="mb-1.5 block font-medium text-gray-600 dark:text-gray-300">{{ t('admin.pricing.form.currency') }}</span>
        <Select
          :modelValue="draft.currency"
          :options="currencyOptions"
          @update:modelValue="draft.currency = ($event as 'USD' | 'CNY') || 'USD'"
        />
      </label>
    </div>

    <!-- 卖价来源 -->
    <div class="rounded-lg border border-gray-200 p-3 dark:border-dark-600">
      <div class="flex flex-wrap items-center justify-between gap-2">
        <span class="text-xs font-medium text-gray-600 dark:text-gray-300">{{ t('admin.pricing.form.pricingMode') }}</span>
        <div class="flex rounded-lg border border-gray-200 bg-gray-50 p-0.5 dark:border-dark-600 dark:bg-dark-900/40">
          <button
            type="button"
            class="rounded-md px-3 py-1 text-xs font-medium transition-colors"
            :class="draft.price_mode === 'official'
              ? 'bg-primary-600 text-white shadow-sm'
              : 'text-gray-600 hover:text-gray-900 dark:text-gray-300'"
            :disabled="!hasOfficialPrice"
            :title="hasOfficialPrice ? '' : t('admin.pricing.form.officialPriceMissing')"
            @click="draft.price_mode = 'official'"
          >
            {{ t('admin.pricing.form.modeOfficial') }}
          </button>
          <button
            type="button"
            class="rounded-md px-3 py-1 text-xs font-medium transition-colors"
            :class="draft.price_mode === 'manual'
              ? 'bg-primary-600 text-white shadow-sm'
              : 'text-gray-600 hover:text-gray-900 dark:text-gray-300'"
            @click="draft.price_mode = 'manual'"
          >
            {{ t('admin.pricing.form.modeManual') }}
          </button>
        </div>
      </div>

      <template v-if="draft.price_mode === 'official'">
        <div v-if="hasOfficialPrice" class="mt-3 flex flex-wrap items-end gap-4">
          <label class="text-xs">
            <span class="mb-1.5 block font-medium text-gray-600 dark:text-gray-300">{{ t('admin.pricing.form.priceMultiplier') }}</span>
            <input
              v-model.number="draft.price_multiplier"
              type="number"
              step="0.001"
              min="0.001"
              class="input w-28 text-sm"
            />
          </label>
          <div class="rounded-lg bg-gray-50 px-3 py-2 text-xs text-gray-500 dark:bg-dark-900/40 dark:text-gray-400">
            <div>{{ t('admin.pricing.form.officialPrice') }}：{{ officialSummary }}</div>
            <div class="mt-0.5 font-medium text-emerald-700 dark:text-emerald-300">
              {{ t('admin.pricing.form.derivedPrice') }}：{{ derivedSummary }}
            </div>
          </div>
        </div>
        <p v-else class="mt-2 text-xs text-amber-600 dark:text-amber-400">
          {{ t('admin.pricing.form.officialPriceMissing') }}
        </p>
        <p class="mt-2 text-[11px] text-gray-400">{{ t('admin.pricing.form.officialHint') }}</p>
      </template>
      <p v-else class="mt-2 text-[11px] text-gray-400">{{ t('admin.pricing.form.manualHint') }}</p>
    </div>

    <!-- 手动固定价 -->
    <template v-if="draft.price_mode === 'manual'">
      <div v-if="draft.billing_mode === 'token'" class="rounded-lg border border-gray-200 p-3 dark:border-dark-600">
        <div class="flex items-center justify-between gap-2">
          <p class="text-xs font-medium text-gray-700 dark:text-gray-200">
            {{ t('admin.pricing.form.tokenPrices', { unit: currencyUnit }) }}
          </p>
          <button
            type="button"
            class="text-xs font-medium text-primary-600 hover:text-primary-700"
            @click="draft.showPriority = !draft.showPriority"
          >
            {{ draft.showPriority ? t('admin.pricing.form.hidePriority') : t('admin.pricing.form.showPriority') }}
          </button>
        </div>
        <div class="mt-3 grid grid-cols-2 gap-3 sm:grid-cols-4">
          <label class="text-xs">
            <span class="mb-1.5 block font-medium text-gray-600 dark:text-gray-300">{{ t('admin.pricing.form.inputPrice') }}</span>
            <input v-model.number="draft.input_price" type="number" step="any" class="input text-sm" />
          </label>
          <label class="text-xs">
            <span class="mb-1.5 block font-medium text-gray-600 dark:text-gray-300">{{ t('admin.pricing.form.outputPrice') }}</span>
            <input v-model.number="draft.output_price" type="number" step="any" class="input text-sm" />
          </label>
          <label class="text-xs">
            <span class="mb-1.5 block font-medium text-gray-600 dark:text-gray-300">{{ t('admin.pricing.form.cacheReadPrice') }}</span>
            <input v-model.number="draft.cache_read_price" type="number" step="any" class="input text-sm" />
          </label>
          <label class="text-xs">
            <span class="mb-1.5 block font-medium text-gray-600 dark:text-gray-300">{{ t('admin.pricing.form.cacheWritePrice') }}</span>
            <input v-model.number="draft.cache_write_price" type="number" step="any" class="input text-sm" />
          </label>
        </div>
        <div v-if="draft.showPriority" class="mt-3 grid grid-cols-2 gap-3 border-t border-gray-100 pt-3 dark:border-dark-700 sm:grid-cols-4">
          <label class="text-xs">
            <span class="mb-1.5 block font-medium text-gray-600 dark:text-gray-300">{{ t('admin.pricing.form.priorityInput') }}</span>
            <input v-model.number="draft.input_price_priority" type="number" step="any" class="input text-sm" />
          </label>
          <label class="text-xs">
            <span class="mb-1.5 block font-medium text-gray-600 dark:text-gray-300">{{ t('admin.pricing.form.priorityOutput') }}</span>
            <input v-model.number="draft.output_price_priority" type="number" step="any" class="input text-sm" />
          </label>
          <label class="text-xs">
            <span class="mb-1.5 block font-medium text-gray-600 dark:text-gray-300">{{ t('admin.pricing.form.imageOutputPrice') }}</span>
            <input v-model.number="draft.image_output_price" type="number" step="any" class="input text-sm" />
          </label>
        </div>
        <div v-else-if="draft.image_output_price != null" class="mt-2 text-[11px] text-gray-400">
          {{ t('admin.pricing.form.imageOutputPrice') }}: {{ formatPerMillion(draft.image_output_price) }}
        </div>
      </div>

      <!-- 按次 / 按图 -->
      <div v-else class="rounded-lg border border-gray-200 p-3 dark:border-dark-600">
        <div class="grid grid-cols-1 gap-3 sm:grid-cols-2">
          <label class="text-xs">
            <span class="mb-1.5 block font-medium text-gray-600 dark:text-gray-300">{{ t('admin.pricing.form.defaultRequestPrice') }} ({{ draft.currency }})</span>
            <input v-model.number="draft.per_request_price" type="number" step="any" class="input text-sm" />
          </label>
        </div>
        <div class="mt-3 border-t border-gray-100 pt-3 dark:border-dark-700">
          <div class="flex items-center justify-between gap-2">
            <p class="text-xs font-medium text-gray-700 dark:text-gray-200">
              {{ draft.billing_mode === 'image' ? t('admin.pricing.form.imageTiers') : t('admin.pricing.form.requestTiers') }}
            </p>
            <button type="button" class="text-xs font-medium text-primary-600 hover:text-primary-700" @click="addTier">
              + {{ t('common.add') }}
            </button>
          </div>
          <div v-if="draft.tiers.length" class="mt-2 space-y-2">
            <div
              v-for="(tier, idx) in draft.tiers"
              :key="idx"
              class="flex flex-wrap items-center gap-2 rounded-lg border border-gray-100 bg-gray-50/60 p-2 dark:border-dark-700 dark:bg-dark-900/30"
            >
              <template v-if="draft.billing_mode === 'image'">
                <input v-model="tier.tier" type="text" class="input w-28 text-xs" :placeholder="t('admin.pricing.form.tierLabel')" />
              </template>
              <template v-else>
                <input v-model.number="tier.min" type="number" step="1" class="input w-28 text-xs" :placeholder="t('admin.pricing.form.tierMin')" />
                <span class="text-xs text-gray-400">~</span>
                <input v-model.number="tier.max" type="number" step="1" class="input w-28 text-xs" :placeholder="t('admin.pricing.form.tierMaxUnbounded')" />
              </template>
              <input v-model.number="tier.price" type="number" step="any" class="input w-32 text-xs" :placeholder="t('admin.pricing.form.tierPrice')" />
              <button type="button" class="ml-auto rounded-md px-2 py-1 text-xs text-red-500 hover:bg-red-50 hover:text-red-600 dark:hover:bg-red-950/30" @click="draft.tiers.splice(idx, 1)">
                {{ t('common.delete') }}
              </button>
            </div>
          </div>
        </div>
        <div v-if="draft.billing_mode === 'image'" class="mt-3 grid grid-cols-1 gap-3 border-t border-gray-100 pt-3 dark:border-dark-700 sm:grid-cols-2">
          <label class="text-xs">
            <span class="mb-1.5 block font-medium text-gray-600 dark:text-gray-300">{{ t('admin.pricing.form.imageInputPrice') }} ({{ currencyUnit }})</span>
            <input v-model.number="draft.input_price" type="number" step="any" class="input text-sm" />
          </label>
          <label class="text-xs">
            <span class="mb-1.5 block font-medium text-gray-600 dark:text-gray-300">{{ t('admin.pricing.form.imageOutputTokenPrice') }} ({{ currencyUnit }})</span>
            <input v-model.number="draft.image_output_price" type="number" step="any" class="input text-sm" />
          </label>
        </div>
      </div>
    </template>

    <!-- 长上下文分档（两种来源都可叠加） -->
    <div v-if="effectiveBillingMode === 'token'" class="rounded-lg border border-gray-200 p-3 dark:border-dark-600">
      <div class="flex items-center justify-between gap-2">
        <p class="text-xs font-medium text-gray-700 dark:text-gray-200">
          {{ t('admin.pricing.form.contextTiers') }}
          <span class="ml-1 font-normal text-gray-400">{{ t('admin.pricing.form.contextTiersRange') }}</span>
        </p>
        <button type="button" class="shrink-0 text-xs font-medium text-primary-600 hover:text-primary-700" @click="addContextTier">
          + {{ t('common.add') }}
        </button>
      </div>
      <div v-if="draft.context_tiers.length" class="mt-2 space-y-2">
        <div
          v-for="(tier, idx) in draft.context_tiers"
          :key="idx"
          class="flex flex-wrap items-center gap-2 rounded-lg border border-gray-100 bg-gray-50/60 p-2 dark:border-dark-700 dark:bg-dark-900/30"
        >
          <input v-model.number="tier.min" type="number" step="1" class="input w-28 text-xs" :placeholder="t('admin.pricing.form.tierMin')" />
          <span class="text-xs text-gray-400">~</span>
          <input v-model.number="tier.max" type="number" step="1" class="input w-28 text-xs" :placeholder="t('admin.pricing.form.tierMaxUnbounded')" />
          <span class="text-xs text-gray-400">×</span>
          <input v-model.number="tier.multiplier" type="number" step="any" class="input w-20 text-xs" :placeholder="t('admin.pricing.form.tierMultiplier')" />
          <button type="button" class="ml-auto rounded-md px-2 py-1 text-xs text-red-500 hover:bg-red-50 hover:text-red-600 dark:hover:bg-red-950/30" @click="draft.context_tiers.splice(idx, 1)">
            {{ t('common.delete') }}
          </button>
        </div>
      </div>
      <p v-else class="mt-2 text-[11px] text-gray-400">{{ t('admin.pricing.form.contextTiersEmpty') }}</p>
    </div>

    <div class="flex justify-end gap-2 border-t border-gray-200 pt-3 dark:border-dark-700">
      <button type="button" class="btn btn-secondary btn-sm" :disabled="saving" @click="emit('cancel')">
        {{ t('common.cancel') }}
      </button>
      <button type="button" class="btn btn-primary btn-sm" :disabled="saving || (draft.price_mode === 'official' && !hasOfficialPrice)" @click="submit">
        {{ saving ? t('common.saving') : t('admin.models.savePrice') }}
      </button>
    </div>
  </div>
</template>
<script setup lang="ts">
import { computed, reactive, watch } from 'vue'
import { useI18n } from 'vue-i18n'
import Select from '@/ui/Select.vue'
import type { AdminGroup } from '@/types'
import type {
  ModelContextTier,
  ModelImageTier,
  ModelOfficialPrice,
  ModelPriceRow,
  ModelPriceUpsertPayload,
  ModelRegistryEntry,
} from '@/api/admin/modelRegistry'

interface TierDraft {
  tier: string
  min: number | null
  max: number | null
  price: number | null
}

interface ContextTierDraft {
  min: number | null
  max: number | null
  multiplier: number | null
}

interface Draft {
  model_id: string
  group_id: number | null
  price_mode: 'official' | 'manual'
  price_multiplier: number
  billing_mode: 'token' | 'per_request' | 'image'
  currency: 'USD' | 'CNY'
  input_price: number | null
  output_price: number | null
  cache_read_price: number | null
  cache_write_price: number | null
  input_price_priority: number | null
  output_price_priority: number | null
  image_output_price: number | null
  per_request_price: number | null
  showPriority: boolean
  context_tiers: ContextTierDraft[]
  tiers: TierDraft[]
}

const props = withDefaults(defineProps<{
  modelId?: string | null
  initial?: Partial<ModelPriceRow> & { model_official_price?: ModelOfficialPrice | null } | null
  models?: ModelRegistryEntry[]
  groups?: AdminGroup[]
  officialPrice?: ModelOfficialPrice | null
  fixedGroupId?: number | null
  saving?: boolean
  compact?: boolean
}>(), {
  modelId: null,
  initial: null,
  models: () => [],
  groups: () => [],
  officialPrice: null,
  fixedGroupId: undefined,
  saving: false,
  compact: false,
})

const emit = defineEmits<{
  (e: 'submit', payload: { modelId: string; row: ModelPriceUpsertPayload }): void
  (e: 'cancel'): void
}>()

const { t } = useI18n()

const draft = reactive<Draft>(emptyDraft())

function emptyDraft(): Draft {
  return {
    model_id: props.modelId || '',
    group_id: props.fixedGroupId ?? null,
    price_mode: 'manual',
    price_multiplier: 1,
    billing_mode: 'token',
    currency: 'USD',
    input_price: null,
    output_price: null,
    cache_read_price: null,
    cache_write_price: null,
    input_price_priority: null,
    output_price_priority: null,
    image_output_price: null,
    per_request_price: null,
    showPriority: false,
    context_tiers: [],
    tiers: [],
  }
}

function perMillion(v: number | null | undefined): number | null {
  if (v == null) return null
  return parseFloat((v * 1_000_000).toPrecision(10))
}

function perToken(v: number | null | undefined): number | null {
  if (v == null || Number.isNaN(Number(v))) return null
  return parseFloat((Number(v) / 1_000_000).toPrecision(10))
}

function numOrNull(v: unknown): number | null {
  if (v === '' || v == null) return null
  const n = Number(v)
  return Number.isFinite(n) ? n : null
}

function currentModelOfficial(): ModelOfficialPrice | null {
  if (props.officialPrice) return props.officialPrice
  if (props.initial?.model_official_price) return props.initial.model_official_price
  const id = props.modelId || draft.model_id
  const m = props.models.find((x) => x.id === id)
  return m?.official_price || null
}

const official = computed<ModelOfficialPrice | null>(() => currentModelOfficial())

function officialIsEmpty(p: ModelOfficialPrice | null): boolean {
  if (!p) return true
  return p.input_price == null && p.output_price == null && p.cache_read_price == null &&
    p.cache_write_price == null && p.input_price_priority == null && p.output_price_priority == null &&
    p.image_output_price == null && p.per_request_price == null
}

const hasOfficialPrice = computed(() => !officialIsEmpty(official.value))

function loadInitial() {
  const init = props.initial
  Object.assign(draft, emptyDraft())
  draft.model_id = props.modelId || init?.model_id || ''
  draft.group_id = props.fixedGroupId !== undefined ? props.fixedGroupId : (init?.group_id ?? null)
  const hasOfficial = !officialIsEmpty(currentModelOfficial())
  if (init?.price_mode) {
    draft.price_mode = init.price_mode
  } else {
    draft.price_mode = hasOfficial ? 'official' : 'manual'
  }
  draft.price_multiplier = init?.price_multiplier && init.price_multiplier > 0 ? init.price_multiplier : 1
  const officialMode = official.value?.billing_mode as Draft['billing_mode'] | undefined
  draft.billing_mode = (init?.billing_mode as Draft['billing_mode']) || officialMode || 'token'
  draft.currency = init?.currency === 'CNY' || official.value?.currency === 'CNY' ? 'CNY' : 'USD'
  draft.input_price = perMillion(init?.input_price)
  draft.output_price = perMillion(init?.output_price)
  draft.cache_read_price = perMillion(init?.cache_read_price)
  draft.cache_write_price = perMillion(init?.cache_write_price)
  draft.input_price_priority = perMillion(init?.input_price_priority)
  draft.output_price_priority = perMillion(init?.output_price_priority)
  draft.image_output_price = perMillion(init?.image_output_price)
  draft.per_request_price = init?.per_request_price ?? null
  draft.showPriority = !!(
    init?.input_price_priority != null ||
    init?.output_price_priority != null ||
    init?.image_output_price != null
  )
  draft.context_tiers = (init?.context_tiers || []).map((c) => ({
    min: c.min ?? 0,
    max: c.max ?? null,
    multiplier: c.multiplier ?? 1,
  }))
  draft.tiers = (init?.image_tiers || []).map((raw) => {
    const item = raw as unknown as {
      tier?: string
      min?: number | null
      max?: number | null
      price?: number | null
      per_request_price?: number | null
    }
    return {
      tier: item.tier || '',
      min: item.min ?? null,
      max: item.max ?? null,
      price: item.price ?? item.per_request_price ?? null,
    }
  })
  if (!hasOfficial) draft.price_mode = 'manual'
}

watch(() => [props.initial, props.modelId, props.fixedGroupId] as const, loadInitial, { immediate: true })

const modelOptions = computed(() =>
  props.models.map((m) => ({
    value: m.id,
    label: m.display_name ? `${m.id} · ${m.display_name}` : m.id,
  })),
)

const groupOptions = computed(() => [
  { value: null as number | null, label: t('admin.pricing.form.defaultGroup') },
  ...props.groups.map((g) => ({ value: g.id as number | null, label: `${g.name} (${g.rate_multiplier}x)` })),
])

function groupLabel(id: number | null) {
  if (id == null) return t('admin.pricing.form.defaultGroup')
  const g = props.groups.find((x) => x.id === id)
  return g ? `${g.name} (${g.rate_multiplier}x)` : `#${id}`
}

const billingModeOptions = computed(() => [
  { value: 'token', label: t('admin.pricing.form.modeToken') },
  { value: 'per_request', label: t('admin.pricing.form.modePerRequest') },
  { value: 'image', label: t('admin.pricing.form.modeImage') },
])

const currencyOptions = [
  { value: 'USD', label: 'USD ($)' },
  { value: 'CNY', label: 'CNY (¥)' },
]

const currencyUnit = computed(() => (draft.currency === 'CNY' ? '¥ / 1M' : '$ / 1M'))

const effectiveBillingMode = computed(() =>
  draft.price_mode === 'official'
    ? ((official.value?.billing_mode as Draft['billing_mode']) || 'token')
    : draft.billing_mode,
)

function fmt(v: number | null | undefined) {
  if (v == null) return '-'
  return Number(v).toFixed(4).replace(/\.?0+$/, '')
}

function scale(v: number | null | undefined): number | null {
  if (v == null) return null
  return v * (Number(draft.price_multiplier) > 0 ? Number(draft.price_multiplier) : 1)
}

const officialSummary = computed(() => {
  const o = official.value
  if (!o) return '-'
  const cur = o.currency || 'USD'
  if ((o.billing_mode || 'token') === 'token') {
    return `${t('admin.pricing.form.inputPrice')} ${fmt(perMillion(o.input_price))} / ${t('admin.pricing.form.outputPrice')} ${fmt(perMillion(o.output_price))} (${cur} / 1M)`
  }
  return `${t('admin.pricing.form.defaultRequestPrice')} ${o.per_request_price ?? '-'} (${cur})`
})

const derivedSummary = computed(() => {
  const o = official.value
  if (!o) return '-'
  const cur = o.currency || 'USD'
  if ((o.billing_mode || 'token') === 'token') {
    return `${t('admin.pricing.form.inputPrice')} ${fmt(perMillion(scale(o.input_price)))} / ${t('admin.pricing.form.outputPrice')} ${fmt(perMillion(scale(o.output_price)))} (${cur} / 1M)`
  }
  return `${t('admin.pricing.form.defaultRequestPrice')} ${fmt(scale(o.per_request_price))} (${cur})`
})

function formatPerMillion(v: number | null | undefined) {
  if (v == null) return '-'
  return Number(v).toFixed(4).replace(/\.?0+$/, '')
}

function setBillingMode(mode: string) {
  draft.billing_mode = (mode as Draft['billing_mode']) || 'token'
}

function addContextTier() {
  draft.context_tiers.push({ min: 0, max: null, multiplier: 1 })
}

function addTier() {
  draft.tiers.push({ tier: '', min: 0, max: null, price: null })
}

function buildTiers(): { context_tiers: ModelContextTier[]; image_tiers: ModelImageTier[] } {
  const mode = effectiveBillingMode.value
  if (mode !== 'token') {
    const tiers: ModelImageTier[] = []
    for (const tier of draft.tiers) {
      const price = numOrNull(tier.price)
      if (price == null) continue
      if (mode === 'image') {
        const label = tier.tier.trim()
        if (!label) continue
        tiers.push({ tier: label, price })
      } else {
        const hasRange = tier.min != null || tier.max != null
        if (!hasRange) continue
        tiers.push({ min: Number(tier.min || 0), max: numOrNull(tier.max), price })
      }
    }
    return { context_tiers: [], image_tiers: tiers }
  }
  return {
    context_tiers: draft.context_tiers
      .filter((c) => c.multiplier != null && Number(c.multiplier) > 0)
      .map((c) => ({ min: Number(c.min || 0), max: numOrNull(c.max), multiplier: Number(c.multiplier) })) as ModelContextTier[],
    image_tiers: [],
  }
}

function submit() {
  const modelId = (props.modelId || draft.model_id || '').trim()
  if (!modelId) return
  const tiers = buildTiers()
  const groupID = props.fixedGroupId !== undefined ? props.fixedGroupId : draft.group_id

  if (draft.price_mode === 'official') {
    const o = official.value
    if (!o) return
    const row: ModelPriceUpsertPayload = {
      group_id: groupID,
      price_mode: 'official',
      price_multiplier: Number(draft.price_multiplier) > 0 ? Number(draft.price_multiplier) : 1,
      billing_mode: (o.billing_mode as Draft['billing_mode']) || 'token',
      currency: (o.currency === 'CNY' ? 'CNY' : 'USD'),
      fx_mode: 'manual',
      context_tiers: tiers.context_tiers,
      image_tiers: tiers.image_tiers,
    }
    emit('submit', { modelId, row })
    return
  }

  const row: ModelPriceUpsertPayload = {
    group_id: groupID,
    price_mode: 'manual',
    price_multiplier: 1,
    billing_mode: draft.billing_mode,
    currency: draft.currency,
    fx_mode: 'manual',
  }
  if (draft.billing_mode === 'token') {
    row.input_price = perToken(draft.input_price)
    row.output_price = perToken(draft.output_price)
    row.cache_read_price = perToken(draft.cache_read_price)
    row.cache_write_price = perToken(draft.cache_write_price)
    row.input_price_priority = draft.showPriority ? perToken(draft.input_price_priority) : null
    row.output_price_priority = draft.showPriority ? perToken(draft.output_price_priority) : null
    row.image_output_price = perToken(draft.image_output_price)
    row.per_request_price = null
  } else {
    row.input_price = draft.billing_mode === 'image' ? perToken(draft.input_price) : null
    row.output_price = null
    row.cache_read_price = null
    row.cache_write_price = null
    row.input_price_priority = null
    row.output_price_priority = null
    row.image_output_price = draft.billing_mode === 'image' ? perToken(draft.image_output_price) : null
    row.per_request_price = numOrNull(draft.per_request_price)
  }
  row.context_tiers = tiers.context_tiers
  row.image_tiers = tiers.image_tiers
  emit('submit', { modelId, row })
}
</script>
