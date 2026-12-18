<template>
  <div class="space-y-5">
    <div v-if="!group" class="py-10 text-center text-sm text-gray-500">
      {{ t('admin.groups.pricing.selectGroupPrompt') }}
    </div>

    <template v-else>
      <div class="flex flex-wrap items-end justify-between gap-3">
        <div class="min-w-0 space-y-1">
          <div class="flex flex-wrap items-center gap-2">
            <PlatformIcon
              :platform="group.platform"
              size="sm"
              :class="platformTextClass(group.platform)"
            />
            <span class="truncate text-base font-semibold text-gray-900 dark:text-white">
              {{ group.name }}
            </span>
            <span class="rounded-md bg-gray-100 px-2 py-0.5 text-xs font-medium text-gray-600 dark:bg-dark-700 dark:text-gray-300">
              {{ t('admin.groups.platforms.' + group.platform, group.platform) }}
            </span>
            <span class="rounded-md bg-sky-50 px-2 py-0.5 text-xs font-medium text-sky-700 dark:bg-sky-950/40 dark:text-sky-200">
              {{ t('admin.pricing.groupModal.rateLabel') }} {{ effectiveRate }}×
            </span>
          </div>
          <p class="text-xs text-gray-500 dark:text-gray-400">
            {{ t('admin.pricing.groupModal.subtitle') }}
          </p>
        </div>
        <button
          type="button"
          class="btn btn-secondary btn-sm"
          :disabled="loading"
          @click="reload"
        >
          <Icon name="refresh" size="sm" :class="loading ? 'animate-spin' : ''" />
          {{ t('common.refresh') }}
        </button>
      </div>

      <!-- 分组专属售价 -->
      <section class="rounded-lg border border-gray-200 bg-white p-3 dark:border-dark-600 dark:bg-dark-900">
        <div class="flex flex-wrap items-center justify-between gap-2">
          <div>
            <p class="text-sm font-medium text-gray-900 dark:text-white">
              {{ t('admin.pricing.groupModal.specificTitle') }}
            </p>
            <p class="mt-0.5 text-[11px] text-gray-400">
              {{ t('admin.pricing.groupModal.specificHint') }}
            </p>
          </div>
          <button
            type="button"
            class="btn btn-secondary btn-sm"
            @click="openNewPrice"
          >
            + {{ t('admin.pricing.addPrice') }}
          </button>
        </div>

        <div v-if="loading" class="flex items-center justify-center py-10 text-sm text-gray-500">
          <Icon name="refresh" size="md" class="mr-2 animate-spin" />
          {{ t('common.loading') }}
        </div>

        <template v-else>
          <div class="mt-3 overflow-x-auto">
            <table class="min-w-full text-xs">
              <thead class="text-left text-gray-500">
                <tr class="border-b border-gray-100 dark:border-dark-700">
                  <th class="py-1.5 pr-2 font-medium">{{ t('admin.pricing.colModel') }}</th>
                  <th class="py-1.5 pr-2 font-medium">{{ t('admin.pricing.colMode') }}</th>
                  <th class="py-1.5 pr-2 text-right font-medium">{{ t('admin.pricing.colPrice') }}</th>
                  <th class="py-1.5 pr-2 text-right font-medium">{{ t('admin.pricing.groupModal.effective') }}</th>
                  <th class="py-1.5 pr-2 font-medium">{{ t('admin.pricing.colSellSource') }}</th>
                  <th class="py-1.5 pr-2 text-right font-medium" />
                </tr>
              </thead>
              <tbody>
                <tr
                  v-for="row in groupPrices"
                  :key="row.id"
                  class="border-t border-gray-100 dark:border-dark-700"
                >
                  <td class="py-1.5 pr-2 font-mono">{{ row.model_id }}</td>
                  <td class="py-1.5 pr-2">{{ billingModeLabel(row.billing_mode) }}</td>
                  <td class="py-1.5 pr-2 text-right">
                    <template v-if="row.billing_mode === 'token'">
                      {{ perMillion(row.input_price) }} / {{ perMillion(row.output_price) }} {{ row.currency }}
                    </template>
                    <template v-else>
                      {{ row.per_request_price ?? '-' }} {{ row.currency }}
                    </template>
                  </td>
                  <td class="py-1.5 pr-2 text-right text-emerald-700 dark:text-emerald-300">
                    <template v-if="row.billing_mode === 'token'">
                      {{ formatPrice(row.input_price) }} / {{ formatPrice(row.output_price) }} {{ row.currency }}
                    </template>
                    <template v-else>
                      {{ formatPrice(row.per_request_price) }} {{ row.currency }}
                    </template>
                  </td>
                  <td class="py-1.5 pr-2">
                    <span v-if="row.price_mode === 'official'" class="text-sky-700 dark:text-sky-300">
                      {{ t('admin.models.sourceOfficial', { m: row.price_multiplier || 1 }) }}
                    </span>
                    <span v-else class="text-gray-600 dark:text-gray-300">{{ t('admin.models.sourceManual') }}</span>
                  </td>
                  <td class="whitespace-nowrap py-1.5 pr-2 text-right">
                    <button type="button" class="mr-3 text-primary-600 hover:text-primary-700" @click="openEditPrice(row)">
                      {{ t('common.edit') }}
                    </button>
                    <button type="button" class="text-red-500 hover:text-red-600" @click="removePrice(row)">
                      {{ t('common.delete') }}
                    </button>
                  </td>
                </tr>
                <tr v-if="!groupPrices.length">
                  <td colspan="6" class="py-4 text-center text-gray-400">
                    {{ t('admin.pricing.groupModal.noSpecific') }}
                  </td>
                </tr>
              </tbody>
            </table>
          </div>

          <!-- 新增 / 编辑分组专属价 -->
          <div v-if="formOpen" class="mt-3 rounded-lg border border-dashed border-gray-300 p-3 dark:border-dark-500">
            <p class="mb-2 text-xs font-medium text-gray-700 dark:text-gray-200">
              {{ editingPrice ? t('admin.pricing.editPrice') : t('admin.pricing.addPrice') }}
            </p>
            <ModelPriceForm
              :initial="editingPrice"
              :models="models"
              :groups="groups"
              :official-price="editingPrice?.model_official_price || findModelOfficial(editingPrice?.model_id || '')"
              :fixed-group-id="group.id"
              :saving="saving"
              @submit="savePrice"
              @cancel="closeForm"
            />
          </div>
        </template>
      </section>

      <!-- 平台默认价（兜底）：默认折叠，避免把编辑弹窗撑得很长 -->
      <section class="rounded-lg border border-gray-200 bg-white p-3 dark:border-dark-600 dark:bg-dark-900">
        <button
          type="button"
          class="flex w-full items-center justify-between gap-2 text-left"
          :aria-expanded="showDefaultPrices"
          @click="showDefaultPrices = !showDefaultPrices"
        >
          <span>
            <span class="text-sm font-medium text-gray-900 dark:text-white">
              {{ t('admin.pricing.groupModal.defaultTitle') }}
              <span class="ml-1 text-[11px] font-normal text-gray-400">{{ defaultPrices.length }}</span>
            </span>
            <span class="mt-0.5 block text-[11px] text-gray-400">
              {{ t('admin.pricing.groupModal.defaultHint') }}
            </span>
          </span>
          <Icon :name="showDefaultPrices ? 'chevronUp' : 'chevronDown'" size="sm" class="shrink-0 text-gray-400" />
        </button>
        <div v-show="showDefaultPrices" class="mt-2 overflow-x-auto">
          <table class="min-w-full text-xs">
            <thead class="text-left text-gray-500">
              <tr class="border-b border-gray-100 dark:border-dark-700">
                <th class="py-1.5 pr-2 font-medium">{{ t('admin.pricing.colModel') }}</th>
                <th class="py-1.5 pr-2 font-medium">{{ t('admin.pricing.colSellSource') }}</th>
                <th class="py-1.5 pr-2 text-right font-medium">{{ t('admin.pricing.groupModal.defaultPrice') }}</th>
                <th class="py-1.5 pr-2 text-right font-medium">{{ t('admin.pricing.groupModal.effective') }}</th>
              </tr>
            </thead>
            <tbody>
              <tr v-for="row in defaultPrices" :key="row.id" class="border-t border-gray-100 dark:border-dark-700">
                <td class="py-1.5 pr-2 font-mono">{{ row.model_id }}</td>
                <td class="py-1.5 pr-2">
                  <span v-if="row.price_mode === 'official'" class="text-sky-700 dark:text-sky-300">
                    {{ t('admin.models.sourceOfficial', { m: row.price_multiplier || 1 }) }}
                  </span>
                  <span v-else class="text-gray-600 dark:text-gray-300">{{ t('admin.models.sourceManual') }}</span>
                </td>
                <td class="py-1.5 pr-2 text-right">
                  <template v-if="row.billing_mode === 'token'">
                    {{ perMillion(row.input_price) }} / {{ perMillion(row.output_price) }} {{ row.currency }}
                  </template>
                  <template v-else>
                    {{ row.per_request_price ?? '-' }} {{ row.currency }}
                  </template>
                </td>
                <td class="py-1.5 pr-2 text-right text-gray-500">
                  <template v-if="row.billing_mode === 'token'">
                    {{ formatPrice(row.input_price) }} / {{ formatPrice(row.output_price) }} {{ row.currency }}
                  </template>
                  <template v-else>
                    {{ formatPrice(row.per_request_price) }} {{ row.currency }}
                  </template>
                </td>
              </tr>
              <tr v-if="!defaultPrices.length">
                <td colspan="4" class="py-3 text-center text-gray-400">{{ t('admin.pricing.noPrices') }}</td>
              </tr>
            </tbody>
          </table>
        </div>
      </section>

      <GroupTimeModifiers :group-id="group.id" :active="active !== false" />
    </template>
  </div>
</template>

<script setup lang="ts">
import { computed, ref, watch } from 'vue'
import { useI18n } from 'vue-i18n'
import { useAppStore } from '@/stores/app'
import { extractApiErrorMessage } from '@/utils/apiError'
import { adminAPI } from '@/api/admin'
import type { AdminGroup } from '@/types'
import type {
  AllModelPriceRow,
  ModelPriceUpsertPayload,
  ModelRegistryEntry,
} from '@/api/admin/modelRegistry'
import { platformTextClass } from '@/utils/platformColors'
import Icon from '@/components/icons/Icon.vue'
import PlatformIcon from '@/components/common/PlatformIcon.vue'
import ModelPriceForm from '@/components/admin/pricing/ModelPriceForm.vue'
import GroupTimeModifiers from '@/components/admin/group/GroupTimeModifiers.vue'

const props = defineProps<{
  group: AdminGroup | null
  active?: boolean
}>()

const emit = defineEmits<{
  success: []
}>()

const { t } = useI18n()
const appStore = useAppStore()

const loading = ref(false)
const saving = ref(false)

const groupPrices = ref<AllModelPriceRow[]>([])
const defaultPrices = ref<AllModelPriceRow[]>([])
const showDefaultPrices = ref(false)
const models = ref<ModelRegistryEntry[]>([])
const groups = ref<AdminGroup[]>([])

const formOpen = ref(false)
const editingPrice = ref<AllModelPriceRow | null>(null)

const effectiveRate = computed(() => {
  const r = Number(props.group?.rate_multiplier ?? 1)
  return r > 0 ? r : 1
})

function perMillion(v: number | null | undefined) {
  if (v == null) return '-'
  return (v * 1_000_000).toFixed(4).replace(/\.?0+$/, '')
}

function formatPrice(v: number | null | undefined) {
  if (v == null) return '-'
  return (v * 1_000_000 * effectiveRate.value).toFixed(4).replace(/\.?0+$/, '')
}

function billingModeLabel(mode: string) {
  if (mode === 'per_request') return t('admin.pricing.form.modePerRequest')
  if (mode === 'image') return t('admin.pricing.form.modeImage')
  return t('admin.pricing.form.modeToken')
}

function findModelOfficial(modelID: string) {
  return models.value.find((m) => m.id === modelID)?.official_price || null
}

function openNewPrice() {
  editingPrice.value = null
  formOpen.value = true
}

function openEditPrice(row: AllModelPriceRow) {
  editingPrice.value = row
  formOpen.value = true
}

function closeForm() {
  formOpen.value = false
  editingPrice.value = null
}

async function savePrice(payload: { modelId: string; row: ModelPriceUpsertPayload }) {
  saving.value = true
  try {
    await adminAPI.models.upsertModelPrice(payload.modelId, payload.row)
    appStore.showSuccess(t('admin.pricing.priceSaved'))
    closeForm()
    await loadPrices()
    emit('success')
  } catch (error) {
    appStore.showError(extractApiErrorMessage(error, t('admin.pricing.priceSaved')))
  } finally {
    saving.value = false
  }
}

async function removePrice(row: AllModelPriceRow) {
  if (!window.confirm(t('admin.pricing.deletePriceConfirm', { model: row.model_id }))) return
  try {
    await adminAPI.models.deleteModelPrice(row.model_id, row.group_id)
    appStore.showSuccess(t('admin.pricing.priceDeleted'))
    await loadPrices()
    emit('success')
  } catch (error) {
    appStore.showError(extractApiErrorMessage(error, t('admin.pricing.priceDeleted')))
  }
}

async function loadPrices() {
  if (!props.group) return
  const [groupRows, allRows] = await Promise.all([
    adminAPI.models.listAllModelPrices({ group_id: props.group.id }),
    adminAPI.models.listAllModelPrices(),
  ])
  groupPrices.value = groupRows
  defaultPrices.value = allRows.filter((r) => r.group_id == null)
}

async function loadAux() {
  try {
    models.value = await adminAPI.models.listModels()
  } catch {
    models.value = []
  }
  try {
    const res = await adminAPI.groups.list(1, 500)
    groups.value = res.items as AdminGroup[]
  } catch {
    groups.value = []
  }
}

async function reload() {
  if (!props.group) return
  loading.value = true
  closeForm()
  try {
    await Promise.all([loadPrices(), loadAux()])
  } catch (error) {
    appStore.showError(extractApiErrorMessage(error, t('admin.groups.pricing.loadError')))
  } finally {
    loading.value = false
  }
}

watch(
  () => [props.active !== false, props.group?.id] as const,
  ([active, id]) => {
    if (active && id) {
      void reload()
    } else if (!active) {
      closeForm()
    }
  },
  { immediate: true },
)

defineExpose({ reload })
</script>
