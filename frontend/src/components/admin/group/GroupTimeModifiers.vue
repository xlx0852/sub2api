<template>
  <section class="rounded-lg border border-gray-200 bg-white p-3 dark:border-dark-600 dark:bg-dark-900">
    <div class="flex flex-wrap items-center justify-between gap-2">
      <div>
        <p class="text-sm font-medium text-gray-900 dark:text-white">
          {{ t('admin.pricing.groupModal.timeModifiersTitle') }}
        </p>
        <p class="mt-0.5 text-[11px] text-gray-400">
          {{ t('admin.pricing.groupModal.timeModifiersHint') }}
        </p>
      </div>
      <button
        type="button"
        class="btn btn-secondary btn-sm"
        @click="openDialog()"
      >
        + {{ t('admin.pricing.addModifier') }}
      </button>
    </div>

    <div v-if="loading" class="flex items-center justify-center py-6 text-sm text-gray-500">
      <Icon name="refresh" size="md" class="mr-2 animate-spin" />
      {{ t('common.loading') }}
    </div>

    <div v-else class="mt-3 overflow-x-auto">
      <table class="min-w-full text-xs">
        <thead class="text-left text-gray-500">
          <tr class="border-b border-gray-100 dark:border-dark-700">
            <th class="py-1.5 pr-2 font-medium">{{ t('admin.pricing.colWhen') }}</th>
            <th class="py-1.5 pr-2 text-right font-medium">{{ t('admin.pricing.colMultiplier') }}</th>
            <th class="py-1.5 pr-2 text-right font-medium">{{ t('admin.pricing.colPriority') }}</th>
            <th class="py-1.5 pr-2 font-medium">{{ t('admin.pricing.colEnabled') }}</th>
            <th class="py-1.5 pr-2 font-medium">{{ t('admin.pricing.colNotes') }}</th>
            <th class="py-1.5 pr-2 text-right font-medium" />
          </tr>
        </thead>
        <tbody>
          <tr v-for="mod in modifiers" :key="mod.id" class="border-t border-gray-100 dark:border-dark-700">
            <td class="py-1.5 pr-2">
              <template v-if="mod.window_start || mod.window_end">
                {{ mod.when_mode === 'outside' ? t('admin.pricing.whenOutside') : t('admin.pricing.whenInside') }}
                {{ mod.window_start }}–{{ mod.window_end }} {{ mod.tz }}
                <span v-if="mod.weekdays?.length" class="text-gray-400">· {{ weekdayLabels(mod.weekdays) }}</span>
              </template>
              <span v-else class="text-gray-400">-</span>
            </td>
            <td class="py-1.5 pr-2 text-right">×{{ mod.multiplier }}</td>
            <td class="py-1.5 pr-2 text-right">{{ mod.priority }}</td>
            <td class="py-1.5 pr-2">
              <span :class="mod.enabled ? 'text-emerald-600 dark:text-emerald-400' : 'text-gray-400'">
                {{ mod.enabled ? t('admin.pricing.yes') : t('admin.pricing.no') }}
              </span>
            </td>
            <td class="max-w-[14rem] truncate py-1.5 pr-2 text-gray-500" :title="mod.notes">{{ mod.notes || '-' }}</td>
            <td class="whitespace-nowrap py-1.5 pr-2 text-right">
              <button type="button" class="mr-3 text-primary-600 hover:text-primary-700" @click="openDialog(mod)">
                {{ t('common.edit') }}
              </button>
              <button type="button" class="text-red-500 hover:text-red-600" @click="removeModifier(mod)">
                {{ t('common.delete') }}
              </button>
            </td>
          </tr>
          <tr v-if="!modifiers.length">
            <td colspan="6" class="py-4 text-center text-gray-400">
              {{ t('admin.pricing.modifierEmpty') }}
            </td>
          </tr>
        </tbody>
      </table>
    </div>

    <BaseDialog
      :show="dialogOpen"
      :title="draft.id ? t('admin.pricing.editModifier') : t('admin.pricing.addModifier')"
      width="wide"
      @close="dialogOpen = false"
    >
      <div class="space-y-3">
        <div class="grid grid-cols-1 gap-3 sm:grid-cols-2">
          <label class="text-xs">
            <span class="text-gray-500 dark:text-gray-400">{{ t('admin.pricing.form.windowStart') }}</span>
            <input v-model="draft.window_start" class="input mt-1 text-sm" placeholder="22:00" />
          </label>
          <label class="text-xs">
            <span class="text-gray-500 dark:text-gray-400">{{ t('admin.pricing.form.windowEnd') }}</span>
            <input v-model="draft.window_end" class="input mt-1 text-sm" placeholder="02:00" />
          </label>
          <label class="text-xs">
            <span class="text-gray-500 dark:text-gray-400">{{ t('admin.pricing.form.tz') }}</span>
            <input v-model="draft.tz" class="input mt-1 text-sm" placeholder="UTC" />
          </label>
          <label class="text-xs">
            <span class="text-gray-500 dark:text-gray-400">{{ t('admin.pricing.form.whenMode') }}</span>
            <Select v-model="draft.when_mode" :options="whenModeOptions" class="mt-1" />
          </label>
          <label class="text-xs">
            <span class="text-gray-500 dark:text-gray-400">{{ t('admin.pricing.colMultiplier') }}</span>
            <input v-model.number="draft.multiplier" type="number" step="any" min="0" class="input mt-1 text-sm" />
          </label>
          <label class="text-xs">
            <span class="text-gray-500 dark:text-gray-400">{{ t('admin.pricing.colPriority') }}</span>
            <input v-model.number="draft.priority" type="number" step="1" class="input mt-1 text-sm" />
          </label>
        </div>
        <div>
          <span class="text-xs text-gray-500 dark:text-gray-400">{{ t('admin.pricing.form.weekdays') }}</span>
          <div class="mt-1 flex flex-wrap gap-2">
            <label v-for="(d, idx) in weekdayOptions" :key="idx" class="inline-flex items-center gap-1 text-xs">
              <input type="checkbox" :value="idx" v-model="draft.weekdays" />
              <span>{{ d }}</span>
            </label>
          </div>
        </div>
        <div class="grid grid-cols-1 gap-3 sm:grid-cols-2">
          <label class="text-xs">
            <span class="text-gray-500 dark:text-gray-400">{{ t('admin.pricing.colNotes') }}</span>
            <input v-model="draft.notes" class="input mt-1 text-sm" />
          </label>
          <label class="mt-5 inline-flex items-center gap-2 text-xs">
            <input v-model="draft.enabled" type="checkbox" />
            <span>{{ t('admin.pricing.colEnabled') }}</span>
          </label>
        </div>
        <div class="flex justify-end gap-2">
          <button type="button" class="btn btn-secondary btn-sm" :disabled="saving" @click="dialogOpen = false">
            {{ t('common.cancel') }}
          </button>
          <button type="button" class="btn btn-primary btn-sm" :disabled="saving" @click="saveModifier">
            {{ saving ? t('common.saving') : t('common.save') }}
          </button>
        </div>
      </div>
    </BaseDialog>
  </section>
</template>

<script setup lang="ts">
import { computed, reactive, ref, watch } from 'vue'
import { useI18n } from 'vue-i18n'
import { useAppStore } from '@/stores/app'
import { extractApiErrorMessage } from '@/utils/apiError'
import { adminAPI } from '@/api/admin'
import BaseDialog from '@/ui/BaseDialog.vue'
import Select from '@/ui/Select.vue'
import Icon from '@/components/icons/Icon.vue'
import type { PriceModifier } from '@/api/admin/settings'

const props = defineProps<{
  groupId: number | null
  active?: boolean
}>()

const { t } = useI18n()
const appStore = useAppStore()

const loading = ref(false)
const saving = ref(false)
const modifiers = ref<PriceModifier[]>([])
const dialogOpen = ref(false)

const weekdayOptions = computed(() => [
  t('admin.pricing.weekdays.sun'),
  t('admin.pricing.weekdays.mon'),
  t('admin.pricing.weekdays.tue'),
  t('admin.pricing.weekdays.wed'),
  t('admin.pricing.weekdays.thu'),
  t('admin.pricing.weekdays.fri'),
  t('admin.pricing.weekdays.sat'),
])

function emptyModifier() {
  return {
    id: 0,
    scope: 'group_time' as PriceModifier['scope'],
    target: '',
    kind: 'window' as PriceModifier['kind'],
    when_mode: 'inside' as PriceModifier['when_mode'],
    window_start: '',
    window_end: '',
    tz: 'UTC',
    weekdays: [] as number[],
    tier_value: '',
    multiplier: 1,
    enabled: true,
    priority: 100,
    notes: '',
  }
}
const draft = reactive(emptyModifier())

const whenModeOptions = computed(() => [
  { value: 'inside', label: t('admin.pricing.whenInside') },
  { value: 'outside', label: t('admin.pricing.whenOutside') },
])

function weekdayLabels(days: number[]) {
  return days.map((d) => weekdayOptions.value[d] || String(d)).join(',')
}

function openDialog(mod?: PriceModifier) {
  Object.assign(draft, emptyModifier())
  if (mod) {
    Object.assign(draft, {
      id: mod.id,
      scope: 'group_time',
      target: String(props.groupId ?? mod.target),
      kind: 'window',
      when_mode: mod.when_mode,
      window_start: mod.window_start,
      window_end: mod.window_end,
      tz: mod.tz || 'UTC',
      weekdays: [...(mod.weekdays || [])],
      tier_value: '',
      multiplier: mod.multiplier,
      enabled: mod.enabled,
      priority: mod.priority,
      notes: mod.notes,
    })
  } else {
    draft.target = props.groupId != null ? String(props.groupId) : ''
  }
  dialogOpen.value = true
}

async function saveModifier() {
  if (props.groupId == null) return
  saving.value = true
  try {
    await adminAPI.settings.upsertPriceModifier({
      id: draft.id || undefined,
      scope: 'group_time',
      target: String(props.groupId),
      kind: 'window',
      when_mode: draft.when_mode,
      window_start: draft.window_start,
      window_end: draft.window_end,
      tz: draft.tz,
      weekdays: draft.weekdays,
      tier_value: '',
      multiplier: Number(draft.multiplier),
      enabled: draft.enabled,
      priority: Number(draft.priority || 100),
      notes: draft.notes,
    })
    appStore.showSuccess(t('admin.pricing.modifierSaved'))
    dialogOpen.value = false
    await loadModifiers()
  } catch (error) {
    appStore.showError(extractApiErrorMessage(error, t('admin.pricing.modifierSaved')))
  } finally {
    saving.value = false
  }
}

async function removeModifier(mod: PriceModifier) {
  if (!window.confirm(t('admin.pricing.deleteModifierConfirm'))) return
  try {
    await adminAPI.settings.deletePriceModifier(mod.id)
    await loadModifiers()
  } catch (error) {
    appStore.showError(extractApiErrorMessage(error, t('admin.pricing.modifierSaved')))
  }
}

async function loadModifiers() {
  if (props.groupId == null) {
    modifiers.value = []
    return
  }
  loading.value = true
  try {
    const all = await adminAPI.settings.listPriceModifiers()
    modifiers.value = all.filter((m) => m.scope === 'group_time' && m.target === String(props.groupId))
  } catch (error) {
    appStore.showError(extractApiErrorMessage(error, t('admin.groups.pricing.loadError')))
  } finally {
    loading.value = false
  }
}

watch(
  () => [props.active !== false, props.groupId] as const,
  ([active, id]) => {
    if (active && id != null) {
      void loadModifiers()
    } else if (!active) {
      dialogOpen.value = false
    }
  },
  { immediate: true },
)

defineExpose({ reload: loadModifiers })
</script>
