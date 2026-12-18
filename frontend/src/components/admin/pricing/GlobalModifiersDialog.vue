<template>
  <BaseDialog
    :show="show"
    :title="t('admin.pricing.globalModifiersTitle')"
    width="extra-wide"
    @close="emit('close')"
  >
    <div class="space-y-3">
      <div class="flex flex-wrap items-center justify-between gap-2">
        <p class="text-xs text-gray-500 dark:text-gray-400">{{ t('admin.pricing.globalModifiersHint') }}</p>
        <button type="button" class="btn btn-primary btn-sm" @click="openModifierDialog()">
          + {{ t('admin.pricing.addModifier') }}
        </button>
      </div>

      <div class="overflow-x-auto">
        <table class="min-w-full text-xs">
          <thead class="text-left text-gray-500">
            <tr class="border-b border-gray-100 dark:border-dark-700">
              <th class="py-1.5 pr-2 font-medium">{{ t('admin.pricing.colScope') }}</th>
              <th class="py-1.5 pr-2 font-medium">{{ t('admin.pricing.colTarget') }}</th>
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
              <td class="py-1.5 pr-2">{{ scopeLabel(mod.scope) }}</td>
              <td class="py-1.5 pr-2 font-mono">{{ mod.target || '-' }}<span v-if="mod.tier_value" class="ml-1 rounded bg-sky-100 px-1 text-[10px] text-sky-700 dark:bg-sky-950/40 dark:text-sky-200">{{ mod.tier_value }}</span></td>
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
                <button type="button" class="mr-3 text-primary-600 hover:text-primary-700" @click="openModifierDialog(mod)">
                  {{ t('common.edit') }}
                </button>
                <button type="button" class="text-red-500 hover:text-red-600" @click="removeModifier(mod)">
                  {{ t('common.delete') }}
                </button>
              </td>
            </tr>
            <tr v-if="!modifiers.length">
              <td colspan="8" class="py-4 text-center text-gray-400">{{ t('admin.pricing.modifierEmpty') }}</td>
            </tr>
          </tbody>
        </table>
      </div>
    </div>

    <BaseDialog
      :show="modifierDialogOpen"
      :title="modifierDraft.id ? t('admin.pricing.editModifier') : t('admin.pricing.addModifier')"
      width="wide"
      @close="modifierDialogOpen = false"
    >
      <div class="space-y-3">
        <div class="grid grid-cols-1 gap-3 sm:grid-cols-2">
          <label class="text-xs">
            <span class="text-gray-500 dark:text-gray-400">{{ t('admin.pricing.colScope') }}</span>
            <Select v-model="modifierDraft.scope" :options="scopeOptions" class="mt-1" @update:modelValue="onScopeChange" />
          </label>
          <label class="text-xs">
            <span class="text-gray-500 dark:text-gray-400">{{ t('admin.pricing.colTarget') }}</span>
            <input v-model="modifierDraft.target" class="input mt-1 font-mono text-sm" placeholder="deepseek-v4*" />
          </label>
          <label class="text-xs">
            <span class="text-gray-500 dark:text-gray-400">{{ t('admin.pricing.form.kind') }}</span>
            <Select v-model="modifierDraft.kind" :options="kindOptions" class="mt-1" />
          </label>
          <label v-if="modifierDraft.kind === 'tier'" class="text-xs">
            <span class="text-gray-500 dark:text-gray-400">{{ t('admin.pricing.form.tierValue') }}</span>
            <input v-model="modifierDraft.tier_value" class="input mt-1 text-sm" placeholder="flex / priority" />
          </label>
          <label class="text-xs">
            <span class="text-gray-500 dark:text-gray-400">{{ t('admin.pricing.form.windowStart') }}</span>
            <input v-model="modifierDraft.window_start" class="input mt-1 text-sm" placeholder="01:00" />
          </label>
          <label class="text-xs">
            <span class="text-gray-500 dark:text-gray-400">{{ t('admin.pricing.form.windowEnd') }}</span>
            <input v-model="modifierDraft.window_end" class="input mt-1 text-sm" placeholder="04:00" />
          </label>
          <label class="text-xs">
            <span class="text-gray-500 dark:text-gray-400">{{ t('admin.pricing.form.tz') }}</span>
            <input v-model="modifierDraft.tz" class="input mt-1 text-sm" placeholder="UTC" />
          </label>
          <label class="text-xs">
            <span class="text-gray-500 dark:text-gray-400">{{ t('admin.pricing.form.whenMode') }}</span>
            <Select v-model="modifierDraft.when_mode" :options="whenModeOptions" class="mt-1" />
          </label>
          <label class="text-xs">
            <span class="text-gray-500 dark:text-gray-400">{{ t('admin.pricing.colMultiplier') }}</span>
            <input v-model.number="modifierDraft.multiplier" type="number" step="any" min="0" class="input mt-1 text-sm" />
          </label>
          <label class="text-xs">
            <span class="text-gray-500 dark:text-gray-400">{{ t('admin.pricing.colPriority') }}</span>
            <input v-model.number="modifierDraft.priority" type="number" step="1" class="input mt-1 text-sm" />
          </label>
        </div>
        <div>
          <span class="text-xs text-gray-500 dark:text-gray-400">{{ t('admin.pricing.form.weekdays') }}</span>
          <div class="mt-1 flex flex-wrap gap-2">
            <label v-for="(d, idx) in weekdayOptions" :key="idx" class="inline-flex items-center gap-1 text-xs">
              <input type="checkbox" :value="idx" v-model="modifierDraft.weekdays" />
              <span>{{ d }}</span>
            </label>
          </div>
        </div>
        <div class="grid grid-cols-1 gap-3 sm:grid-cols-2">
          <label class="text-xs">
            <span class="text-gray-500 dark:text-gray-400">{{ t('admin.pricing.colNotes') }}</span>
            <input v-model="modifierDraft.notes" class="input mt-1 text-sm" />
          </label>
          <label class="mt-5 inline-flex items-center gap-2 text-xs">
            <input v-model="modifierDraft.enabled" type="checkbox" />
            <span>{{ t('admin.pricing.colEnabled') }}</span>
          </label>
        </div>
        <div class="flex justify-end gap-2">
          <button type="button" class="btn btn-secondary btn-sm" :disabled="saving" @click="modifierDialogOpen = false">{{ t('common.cancel') }}</button>
          <button type="button" class="btn btn-primary btn-sm" :disabled="saving" @click="saveModifier">
            {{ saving ? t('common.saving') : t('common.save') }}
          </button>
        </div>
      </div>
    </BaseDialog>

    <template #footer>
      <div class="flex justify-end">
        <button type="button" class="btn btn-secondary" @click="emit('close')">{{ t('common.close') }}</button>
      </div>
    </template>
  </BaseDialog>
</template>

<script setup lang="ts">
import { computed, reactive, ref, watch } from 'vue'
import { useI18n } from 'vue-i18n'
import { useAppStore } from '@/stores/app'
import { extractApiErrorMessage } from '@/utils/apiError'
import { adminAPI } from '@/api/admin'
import BaseDialog from '@/ui/BaseDialog.vue'
import Select from '@/ui/Select.vue'
import type { PriceModifier } from '@/api/admin/settings'

const props = defineProps<{
  show: boolean
}>()

const emit = defineEmits<{
  close: []
}>()

const { t } = useI18n()
const appStore = useAppStore()

const saving = ref(false)
const modifiers = ref<PriceModifier[]>([])
const modifierDialogOpen = ref(false)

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
    scope: 'vendor_time' as PriceModifier['scope'],
    target: '*',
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
const modifierDraft = reactive(emptyModifier())

const scopeOptions = computed(() => [
  { value: 'vendor_time', label: t('admin.pricing.scopes.vendor_time') },
  { value: 'request_tier', label: t('admin.pricing.scopes.request_tier') },
])
const kindOptions = computed(() => [
  { value: 'window', label: t('admin.pricing.kinds.window') },
  { value: 'tier', label: t('admin.pricing.kinds.tier') },
])
const whenModeOptions = computed(() => [
  { value: 'inside', label: t('admin.pricing.whenInside') },
  { value: 'outside', label: t('admin.pricing.whenOutside') },
])

function scopeLabel(scope: string) {
  const found = scopeOptions.value.find((s) => s.value === scope)
  return found ? found.label : scope
}

function weekdayLabels(days: number[]) {
  return days.map((d) => weekdayOptions.value[d] || String(d)).join(',')
}

function onScopeChange() {
  if (modifierDraft.target === '') modifierDraft.target = '*'
  if (modifierDraft.scope === 'request_tier') modifierDraft.kind = 'tier'
}

function openModifierDialog(mod?: PriceModifier) {
  Object.assign(modifierDraft, emptyModifier())
  if (mod) {
    Object.assign(modifierDraft, {
      id: mod.id,
      scope: mod.scope,
      target: mod.target,
      kind: mod.kind,
      when_mode: mod.when_mode,
      window_start: mod.window_start,
      window_end: mod.window_end,
      tz: mod.tz || 'UTC',
      weekdays: [...(mod.weekdays || [])],
      tier_value: mod.tier_value,
      multiplier: mod.multiplier,
      enabled: mod.enabled,
      priority: mod.priority,
      notes: mod.notes,
    })
  }
  modifierDialogOpen.value = true
}

async function saveModifier() {
  saving.value = true
  try {
    await adminAPI.settings.upsertPriceModifier({
      id: modifierDraft.id || undefined,
      scope: modifierDraft.scope,
      target: modifierDraft.target,
      kind: modifierDraft.kind,
      when_mode: modifierDraft.when_mode,
      window_start: modifierDraft.window_start,
      window_end: modifierDraft.window_end,
      tz: modifierDraft.tz,
      weekdays: modifierDraft.weekdays,
      tier_value: modifierDraft.tier_value,
      multiplier: Number(modifierDraft.multiplier),
      enabled: modifierDraft.enabled,
      priority: Number(modifierDraft.priority || 100),
      notes: modifierDraft.notes,
    })
    appStore.showSuccess(t('admin.pricing.modifierSaved'))
    modifierDialogOpen.value = false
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
  try {
    const all = await adminAPI.settings.listPriceModifiers()
    modifiers.value = all.filter((m) => m.scope !== 'group_time')
  } catch (error) {
    appStore.showError(extractApiErrorMessage(error, t('admin.pricing.modifierSaved')))
  }
}

watch(
  () => props.show,
  (show) => {
    if (show) void loadModifiers()
  },
)
</script>
