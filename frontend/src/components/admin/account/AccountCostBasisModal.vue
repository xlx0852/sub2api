<template>
  <BaseDialog :show="show" :title="t('admin.pricing.costBasisTitle')" width="wide" @close="emit('close')">
    <div class="space-y-3">
      <p class="text-xs text-gray-500 dark:text-gray-400">{{ t('admin.pricing.costBasisHint') }}</p>

      <div class="overflow-x-auto">
        <table class="min-w-full text-xs">
          <thead class="text-left text-gray-500">
            <tr class="border-b border-gray-100 dark:border-dark-700">
              <th class="py-1.5 pr-2 font-medium">{{ t('admin.pricing.colVendor') }}</th>
              <th class="py-1.5 pr-2 font-medium">{{ t('admin.pricing.colPattern') }}</th>
              <th class="py-1.5 pr-2 font-medium">{{ t('admin.pricing.colCurrency') }}</th>
              <th class="py-1.5 pr-2 text-right font-medium">{{ t('admin.pricing.colInput') }}</th>
              <th class="py-1.5 pr-2 text-right font-medium">{{ t('admin.pricing.colCached') }}</th>
              <th class="py-1.5 pr-2 text-right font-medium">{{ t('admin.pricing.colOutput') }}</th>
              <th class="py-1.5 pr-2 text-right font-medium">{{ t('admin.pricing.colCacheWrite') }}</th>
              <th class="py-1.5 pr-2 text-right font-medium">{{ t('admin.pricing.colDiscount') }}</th>
              <th class="py-1.5 pr-2 text-right font-medium" />
            </tr>
          </thead>
          <tbody>
            <tr v-for="cost in costs" :key="cost.id" class="border-t border-gray-100 dark:border-dark-700">
              <td class="py-1.5 pr-2">{{ cost.vendor }}</td>
              <td class="py-1.5 pr-2 font-mono">{{ cost.model_pattern }}</td>
              <td class="py-1.5 pr-2">{{ cost.currency }}</td>
              <td class="py-1.5 pr-2 text-right">{{ cost.input_per_mtok }}</td>
              <td class="py-1.5 pr-2 text-right">{{ cost.cached_per_mtok }}</td>
              <td class="py-1.5 pr-2 text-right">{{ cost.output_per_mtok }}</td>
              <td class="py-1.5 pr-2 text-right">{{ cost.cache_write_per_mtok || '-' }}</td>
              <td class="py-1.5 pr-2 text-right">{{ cost.discount_pct }}%</td>
              <td class="whitespace-nowrap py-1.5 pr-2 text-right">
                <button type="button" class="mr-3 text-primary-600 hover:text-primary-700" @click="edit(cost)">
                  {{ t('common.edit') }}
                </button>
                <button type="button" class="text-red-500 hover:text-red-600" @click="remove(cost)">
                  {{ t('common.delete') }}
                </button>
              </td>
            </tr>
            <tr v-if="!costs.length">
              <td colspan="9" class="py-4 text-center text-gray-400">{{ t('admin.pricing.costEmpty') }}</td>
            </tr>
          </tbody>
        </table>
      </div>

      <div class="rounded-lg border border-dashed border-gray-300 p-3 dark:border-dark-500">
        <div class="grid grid-cols-1 gap-3 sm:grid-cols-2">
          <label class="text-xs">
            <span class="text-gray-500 dark:text-gray-400">{{ t('admin.pricing.colVendor') }}</span>
            <input v-model="draft.vendor" class="input mt-1 text-sm" placeholder="venice / refuseless / hinoki" />
          </label>
          <label class="text-xs">
            <span class="text-gray-500 dark:text-gray-400">{{ t('admin.pricing.colPattern') }}</span>
            <input v-model="draft.model_pattern" class="input mt-1 font-mono text-sm" placeholder="deepseek-v4.1-*" />
          </label>
          <label class="text-xs">
            <span class="text-gray-500 dark:text-gray-400">{{ t('admin.pricing.colCurrency') }}</span>
            <Select v-model="draft.currency" :options="currencyOptions" class="mt-1" />
          </label>
          <label class="text-xs">
            <span class="text-gray-500 dark:text-gray-400">{{ t('admin.pricing.colDiscount') }}</span>
            <input v-model.number="draft.discount_pct" type="number" step="any" min="0" max="100" class="input mt-1 text-sm" />
          </label>
          <label class="text-xs">
            <span class="text-gray-500 dark:text-gray-400">{{ t('admin.pricing.colInput') }}</span>
            <input v-model.number="draft.input_per_mtok" type="number" step="any" min="0" class="input mt-1 text-sm" />
          </label>
          <label class="text-xs">
            <span class="text-gray-500 dark:text-gray-400">{{ t('admin.pricing.colCached') }}</span>
            <input v-model.number="draft.cached_per_mtok" type="number" step="any" min="0" class="input mt-1 text-sm" />
          </label>
          <label class="text-xs">
            <span class="text-gray-500 dark:text-gray-400">{{ t('admin.pricing.colOutput') }}</span>
            <input v-model.number="draft.output_per_mtok" type="number" step="any" min="0" class="input mt-1 text-sm" />
          </label>
          <label class="text-xs">
            <span class="text-gray-500 dark:text-gray-400">{{ t('admin.pricing.colCacheWrite') }}</span>
            <input v-model.number="draft.cache_write_per_mtok" type="number" step="any" min="0" class="input mt-1 text-sm" :placeholder="t('admin.pricing.cacheWriteHint')" />
          </label>
        </div>
        <div class="mt-3 flex justify-end gap-2">
          <button v-if="draft.id" type="button" class="btn btn-secondary btn-sm" :disabled="saving" @click="resetDraft">
            {{ t('common.cancel') }}
          </button>
          <button type="button" class="btn btn-primary btn-sm" :disabled="saving" @click="save">
            {{ saving ? t('common.saving') : t('common.save') }}
          </button>
        </div>
      </div>
    </div>

    <template #footer>
      <div class="flex justify-end">
        <button type="button" class="btn btn-secondary" @click="emit('close')">{{ t('common.close') }}</button>
      </div>
    </template>
  </BaseDialog>
</template>

<script setup lang="ts">
import { reactive, ref, watch } from 'vue'
import { useI18n } from 'vue-i18n'
import BaseDialog from '@/ui/BaseDialog.vue'
import Select from '@/ui/Select.vue'
import { adminAPI } from '@/api/admin'
import { useAppStore } from '@/stores/app'
import { extractApiErrorMessage } from '@/utils/apiError'
import type { PriceCost } from '@/api/admin/settings'

const props = defineProps<{ show: boolean }>()
const emit = defineEmits<{ close: [] }>()

const { t } = useI18n()
const appStore = useAppStore()

const costs = ref<PriceCost[]>([])
const saving = ref(false)

const currencyOptions = [
  { value: 'USD', label: 'USD' },
  { value: 'CNY', label: 'CNY' },
]

function emptyDraft() {
  return {
    id: 0,
    vendor: '',
    model_pattern: '',
    currency: 'USD' as 'USD' | 'CNY',
    input_per_mtok: 0,
    cached_per_mtok: 0,
    output_per_mtok: 0,
    cache_write_per_mtok: 0,
    discount_pct: 0,
  }
}
const draft = reactive(emptyDraft())

function resetDraft() {
  Object.assign(draft, emptyDraft())
}

function edit(cost: PriceCost) {
  Object.assign(draft, {
    id: cost.id,
    vendor: cost.vendor,
    model_pattern: cost.model_pattern,
    currency: cost.currency,
    input_per_mtok: cost.input_per_mtok,
    cached_per_mtok: cost.cached_per_mtok,
    output_per_mtok: cost.output_per_mtok,
    cache_write_per_mtok: cost.cache_write_per_mtok || 0,
    discount_pct: cost.discount_pct,
  })
}

async function load() {
  try {
    costs.value = await adminAPI.settings.listPriceCosts()
  } catch (error) {
    appStore.showError(extractApiErrorMessage(error, t('admin.pricing.costEmpty')))
  }
}

async function save() {
  if (!draft.vendor.trim() || !draft.model_pattern.trim()) {
    appStore.showError(t('admin.pricing.vendorRequired'))
    return
  }
  saving.value = true
  try {
    await adminAPI.settings.upsertPriceCost({
      vendor: draft.vendor.trim(),
      model_pattern: draft.model_pattern.trim(),
      currency: draft.currency,
      input_per_mtok: Number(draft.input_per_mtok || 0),
      cached_per_mtok: Number(draft.cached_per_mtok || 0),
      output_per_mtok: Number(draft.output_per_mtok || 0),
      discount_pct: Number(draft.discount_pct || 0),
      source_url: '',
      notes: '',
      ...(Number(draft.cache_write_per_mtok) > 0
        ? { cache_write_per_mtok: Number(draft.cache_write_per_mtok) }
        : {}),
    })
    appStore.showSuccess(t('admin.pricing.costSaved'))
    resetDraft()
    await load()
  } catch (error) {
    appStore.showError(extractApiErrorMessage(error, t('admin.pricing.costSaved')))
  } finally {
    saving.value = false
  }
}

async function remove(cost: PriceCost) {
  if (!window.confirm(t('admin.pricing.deleteCostConfirm', { vendor: cost.vendor, model: cost.model_pattern }))) return
  try {
    await adminAPI.settings.deletePriceCost(cost.id)
    await load()
  } catch (error) {
    appStore.showError(extractApiErrorMessage(error, t('admin.pricing.costSaved')))
  }
}

watch(
  () => props.show,
  (open) => {
    if (open) {
      resetDraft()
      void load()
    }
  },
)
</script>
