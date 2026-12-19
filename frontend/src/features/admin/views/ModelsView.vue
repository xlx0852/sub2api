<template>
  <AppLayout>
    <TablePageLayout>
      <template #filters>
        <div class="flex flex-col justify-between gap-3 lg:flex-row lg:items-start">
          <div class="flex w-full flex-wrap items-center gap-2 lg:w-auto">
          <input v-model="search" class="input w-full sm:w-64" :placeholder="t('admin.models.searchPlaceholder')" @keyup.enter="load" />
          <Select v-model="scope" :options="scopeOptions" class="w-full sm:w-52" />
          <Select v-model="platform" :options="platformOptions" class="w-full sm:w-40" @update:modelValue="load" />
          <button type="button" class="btn btn-secondary" :disabled="loading" @click="load">
            {{ loading ? t('common.loading') : t('common.refresh') }}
          </button>
          <button type="button" class="btn btn-secondary" @click="modifiersOpen = true">
            {{ t('admin.models.globalModifiers') }}
          </button>
        </div>
        <div class="flex flex-shrink-0 flex-wrap items-center gap-2 lg:justify-end">
          <button type="button" class="btn btn-primary w-full sm:w-auto" @click="openCreate">
            + {{ t('admin.models.create') }}
          </button>
        </div>
        </div>
      </template>

      <template #table>

      <div class="hidden overflow-x-auto md:block">
        <table class="min-w-full text-sm">
          <thead class="table-header bg-[#f0f0ec] text-left text-xs font-medium uppercase tracking-wider text-gray-500 dark:bg-dark-800 dark:text-dark-400">
            <tr>
              <th class="px-3 py-3">{{ t('admin.models.colId') }}</th>
              <th class="px-3 py-3">{{ t('admin.models.colPlatform') }}</th>
              <th class="px-3 py-3">{{ t('admin.models.colDisplay') }}</th>
              <th class="px-3 py-2 text-right">{{ t('admin.models.colContextWindow') }}</th>
              <th class="px-3 py-2">{{ t('admin.models.colInputsCaps') }}</th>
              <th class="px-3 py-2">{{ t('admin.models.colReasoning') }}</th>
              <th class="px-3 py-2 text-right">{{ t('admin.models.colOfficial') }}</th>
              <th class="px-3 py-2 text-right">{{ t('admin.models.colPrices') }}</th>
              <th class="px-3 py-3">{{ t('admin.models.colStatus') }}</th>
              <th class="px-3 py-2" />
            </tr>
          </thead>
          <tbody class="divide-y divide-gray-200 text-gray-700 dark:divide-dark-700 dark:text-gray-200">
            <tr v-for="m in visibleModels" :key="m.id" class="transition-colors hover:bg-black/[0.02] dark:hover:bg-white/[0.03]">
              <td class="px-3 py-2.5 font-mono">{{ m.id }}</td>
              <td class="px-3 py-2.5">
                <span v-if="m.platform">{{ m.platform }}</span>
                <span v-else class="rounded bg-gray-100 px-1.5 py-0.5 text-[11px] text-gray-500 dark:bg-dark-700 dark:text-gray-400" :title="t('admin.models.legacyTagHint')">{{ t('admin.models.legacyTag') }}</span>
              </td>
              <td class="px-3 py-2.5">{{ m.display_name || '-' }}</td>
              <td class="px-3 py-2.5 text-right" :title="contextPairTitle(m)">
                <span class="font-mono">{{ contextPair(m) }}</span>
              </td>
              <td class="px-3 py-2.5">
                <div class="flex flex-wrap items-center gap-1.5" :title="inputsCapsTitle(m)">
                  <span
                    v-for="ic in inputsCapsIcons(m)"
                    :key="ic.key"
                    class="inline-flex h-6 w-6 items-center justify-center rounded-md bg-gray-100 text-gray-600 dark:bg-dark-700 dark:text-gray-300"
                    :class="ic.accent ? 'bg-sky-50 text-sky-700 dark:bg-sky-900/20 dark:text-sky-300' : ''"
                    :title="ic.label"
                  >
                    <Icon :name="ic.icon" size="xs" />
                  </span>
                  <span v-if="!inputsCapsIcons(m).length" class="text-xs text-gray-400">-</span>
                </div>
              </td>
              <td class="px-3 py-2.5">
                <div v-if="reasoningDisplay(m).kind === 'levels'" class="flex items-center gap-1.5" :title="reasoningTitle(m)">
                  <span class="inline-flex h-6 w-6 items-center justify-center rounded-md bg-amber-50 text-amber-700 ring-1 ring-inset ring-amber-200 dark:bg-amber-900/20 dark:text-amber-300 dark:ring-amber-800">
                    <Icon name="brain" size="xs" />
                  </span>
                  <span class="rounded bg-amber-50 px-1.5 py-0.5 text-[11px] font-medium text-amber-700 ring-1 ring-inset ring-amber-200 dark:bg-amber-900/20 dark:text-amber-300 dark:ring-amber-800">{{ m.default_reasoning_level || '-' }}</span>
                </div>
                <div v-else-if="reasoningDisplay(m).kind === 'fixed'" class="flex items-center gap-1.5" :title="reasoningTitle(m)">
                  <span class="inline-flex h-6 w-6 items-center justify-center rounded-md bg-gray-100 text-gray-500 dark:bg-dark-700 dark:text-gray-400">
                    <Icon name="brain" size="xs" />
                  </span>
                  <span class="text-xs text-gray-500 dark:text-gray-400">{{ t('admin.models.fixedReasoning', { level: m.default_reasoning_level }) }}</span>
                </div>
                <div v-else class="text-xs text-gray-400" :title="t('admin.models.noReasoning')"><Icon name="brain" size="xs" class="opacity-30" /></div>
              </td>
              <td class="px-3 py-2.5 text-right text-xs">
                <template v-if="m.official_price">
                  <span v-if="(m.official_price.billing_mode || 'token') === 'token'">
                    {{ perMillion(m.official_price.input_price) }} / {{ perMillion(m.official_price.output_price) }}
                    <span class="text-gray-400">{{ m.official_price.currency || 'USD' }}</span>
                  </span>
                  <span v-else>{{ m.official_price.per_request_price ?? '-' }} <span class="text-gray-400">{{ m.official_price.currency || 'USD' }}</span></span>
                </template>
                <span v-else class="text-gray-400">-</span>
              </td>
              <td class="px-3 py-2.5 text-right">
                <span v-if="m.price_row_count" class="text-gray-700 dark:text-gray-200">{{ m.price_row_count }}</span>
                <span v-else-if="!m.platform" class="text-gray-400" :title="t('admin.models.priceViaAliasHint')">{{ t('admin.models.priceViaAlias') }}</span>
                <span v-else class="text-amber-600 dark:text-amber-400" :title="t('admin.models.noPrices')">0</span>
              </td>
              <td class="px-3 py-2.5">
                <span v-if="m.retired" class="rounded bg-gray-100 px-1.5 py-0.5 text-[11px] dark:bg-dark-700">{{ t('admin.models.retired') }}</span>
                <span v-else-if="!m.enabled" class="rounded bg-gray-100 px-1.5 py-0.5 text-[11px] dark:bg-dark-700">{{ t('admin.models.disabled') }}</span>
                <span v-else class="rounded bg-emerald-100 px-1.5 py-0.5 text-[11px] text-emerald-700 dark:bg-emerald-900/30 dark:text-emerald-300">{{ t('admin.models.enabled') }}</span>
              </td>
              <td class="px-3 py-2.5 text-right">
                <button type="button" class="text-primary-600 hover:text-primary-700" @click="openEdit(m)">
                  {{ t('admin.models.edit') }}
                </button>
                <button type="button" class="ml-3 text-red-500 hover:text-red-600" @click="askDelete(m)">
                  {{ t('common.delete') }}
                </button>
              </td>
            </tr>
            <tr v-if="!visibleModels.length">
              <td colspan="10" class="px-3 py-6 text-center text-gray-400">{{ t('admin.models.empty') }}</td>
            </tr>
          </tbody>
        </table>
      </div>

      <!-- 移动端卡片视图：窄屏下表格的列太多，横向滚动不可用 -->
      <div class="space-y-2 md:hidden">
        <div
          v-for="m in visibleModels"
          :key="`card-${m.id}`"
          class="rounded-lg border border-gray-200 bg-white p-3 dark:border-dark-600 dark:bg-dark-800"
        >
          <div class="flex items-start justify-between gap-2">
            <span class="min-w-0 break-all font-mono text-sm font-medium text-gray-900 dark:text-gray-100">{{ m.id }}</span>
            <span
              v-if="m.retired"
              class="shrink-0 rounded bg-gray-100 px-1.5 py-0.5 text-[11px] dark:bg-dark-700"
            >{{ t('admin.models.retired') }}</span>
            <span
              v-else-if="!m.enabled"
              class="shrink-0 rounded bg-gray-100 px-1.5 py-0.5 text-[11px] dark:bg-dark-700"
            >{{ t('admin.models.disabled') }}</span>
            <span
              v-else
              class="shrink-0 rounded bg-emerald-100 px-1.5 py-0.5 text-[11px] text-emerald-700 dark:bg-emerald-900/30 dark:text-emerald-300"
            >{{ t('admin.models.enabled') }}</span>
          </div>

          <div class="mt-2 flex flex-wrap items-center gap-x-3 gap-y-1.5 text-xs text-gray-500 dark:text-gray-400">
            <span v-if="m.platform">{{ m.platform }}</span>
            <span v-else class="rounded bg-gray-100 px-1.5 py-0.5 text-[11px] dark:bg-dark-700" :title="t('admin.models.legacyTagHint')">{{ t('admin.models.legacyTag') }}</span>
            <span v-if="m.display_name" class="min-w-0 break-words">{{ m.display_name }}</span>
            <span v-if="m.context_window || m.max_output_tokens" class="font-mono" :title="contextPairTitle(m)">{{ contextPair(m) }}</span>
            <span v-if="inputsCapsIcons(m).length" class="inline-flex items-center gap-1" :title="inputsCapsTitle(m)">
              <span
                v-for="ic in inputsCapsIcons(m)"
                :key="ic.key"
                class="inline-flex h-5 w-5 items-center justify-center rounded bg-gray-100 text-gray-600 dark:bg-dark-700 dark:text-gray-300"
                :class="ic.accent ? 'bg-sky-50 text-sky-700 dark:bg-sky-900/20 dark:text-sky-300' : ''"
                :title="ic.label"
              ><Icon :name="ic.icon" size="xs" /></span>
            </span>
            <span v-if="reasoningDisplay(m).kind === 'levels'" class="inline-flex items-center gap-1" :title="reasoningTitle(m)">
              <Icon name="brain" size="xs" class="text-amber-600 dark:text-amber-400" />
              <span class="text-gray-700 dark:text-gray-200">{{ m.default_reasoning_level || '-' }}</span>
            </span>
            <span v-else-if="reasoningDisplay(m).kind === 'fixed'" :title="reasoningTitle(m)">{{ t('admin.models.fixedReasoning', { level: m.default_reasoning_level }) }}</span>
            <span v-else class="text-gray-400" :title="t('admin.models.noReasoning')"><Icon name="brain" size="xs" class="opacity-30" /></span>
            <span v-if="m.official_price" class="font-mono">
              {{ t('admin.models.colOfficial') }} {{ perMillion(m.official_price.input_price) }} / {{ perMillion(m.official_price.output_price) }}
            </span>
            <span v-if="m.price_row_count">{{ t('admin.models.colPrices') }} {{ m.price_row_count }}</span>
            <span v-else-if="!m.platform" class="text-gray-400">{{ t('admin.models.priceViaAlias') }}</span>
            <span v-else class="text-amber-600 dark:text-amber-400">0</span>
          </div>

          <div class="mt-3 flex items-center justify-end gap-4 border-t border-gray-100 pt-2 text-sm dark:border-dark-700">
            <button type="button" class="text-primary-600 hover:text-primary-700" @click="openEdit(m)">
              {{ t('admin.models.edit') }}
            </button>
            <button type="button" class="text-red-500 hover:text-red-600" @click="askDelete(m)">
              {{ t('common.delete') }}
            </button>
          </div>
        </div>
        <p v-if="!visibleModels.length" class="py-6 text-center text-gray-400">{{ t('admin.models.empty') }}</p>
      </div>
      </template>
    </TablePageLayout>

    <BaseDialog :show="editorOpen" :title="editing?.id || t('admin.models.create')" variant="drawer" width="full" :close-on-click-outside="true" @close="editorOpen = false">
      <div v-if="editing" class="space-y-5">
        <div class="flex flex-wrap items-center gap-x-3 gap-y-1 rounded-lg border border-gray-200 bg-gray-50/70 px-3 py-2 text-xs text-gray-500 dark:border-dark-600 dark:bg-dark-900/30 dark:text-gray-400">
          <span class="inline-flex items-center gap-1.5">
            <Icon name="cube" size="xs" />
            <span class="font-mono text-gray-700 dark:text-gray-200">{{ editing.id || t('admin.models.create') }}</span>
          </span>
          <span v-if="editing.platform" class="badge badge-gray">{{ editing.platform }}</span>
          <span v-if="editing.context_window" class="badge badge-gray">{{ t('admin.models.colContext') }} {{ formatContext(editing.context_window) }}</span>
          <span v-if="editing.max_context_window && editing.max_context_window !== editing.context_window" class="badge badge-gray" :title="t('admin.models.maxContext')">{{ t('admin.models.maxContext') }} {{ formatContext(editing.max_context_window) }}</span>
        </div>

        <!-- 身份与能力 -->
        <section class="rounded-lg border border-gray-200 bg-white p-4 dark:border-dark-600 dark:bg-dark-800">
          <div class="flex items-center justify-between gap-3">
            <div class="flex items-center gap-2">
              <span class="flex h-7 w-7 items-center justify-center rounded-lg bg-gray-100 text-gray-500 dark:bg-dark-700 dark:text-gray-300">
                <Icon name="cube" size="sm" />
              </span>
              <h3 class="text-sm font-semibold text-gray-900 dark:text-white">{{ t('admin.models.identity') }}</h3>
            </div>
            <span v-if="!isExisting" class="badge badge-primary">{{ t('admin.models.create') }}</span>
          </div>

          <div class="mt-4 grid grid-cols-1 gap-4 md:grid-cols-12">
            <label class="text-xs md:col-span-4">
              <span class="mb-1.5 block font-medium text-gray-600 dark:text-gray-300">{{ t('admin.models.colId') }}</span>
              <input v-model="editing.id" :disabled="isExisting" class="input text-sm font-mono disabled:opacity-60" />
            </label>
            <label class="text-xs md:col-span-3">
              <span class="mb-1.5 block font-medium text-gray-600 dark:text-gray-300">{{ t('admin.models.colPlatform') }}</span>
              <input v-model="editing.platform" class="input text-sm" placeholder="openai" />
            </label>
            <label class="text-xs md:col-span-5">
              <span class="mb-1.5 block font-medium text-gray-600 dark:text-gray-300">{{ t('admin.models.colDisplay') }}</span>
              <input v-model="editing.display_name" class="input text-sm" />
            </label>
            <label class="text-xs md:col-span-3">
              <span class="mb-1.5 block font-medium text-gray-600 dark:text-gray-300">{{ t('admin.models.colContextWindow') }}</span>
              <input v-model.number="editing.context_window" type="number" class="input text-sm" />
              <p v-if="editing.context_window && editing.max_context_window && editing.max_context_window !== editing.context_window" class="mt-1 text-[11px] text-gray-400">
                {{ t('admin.models.maxContext') }} {{ editing.max_context_window }}
              </p>
            </label>
            <label class="text-xs md:col-span-3">
              <span class="mb-1.5 block font-medium text-gray-600 dark:text-gray-300">{{ t('admin.models.colMaxOutput') }}</span>
              <input v-model.number="editing.max_output_tokens" type="number" min="0" class="input text-sm" :placeholder="t('admin.models.maxOutputPlaceholder')" />
            </label>
            <label class="text-xs md:col-span-6">
              <span class="mb-1.5 block font-medium text-gray-600 dark:text-gray-300">{{ t('admin.models.upstreamId') }}</span>
              <input v-model="editing.upstream_id" class="input text-sm font-mono" :placeholder="t('admin.models.upstreamHint')" />
            </label>
          </div>

          <div class="mt-4 grid grid-cols-1 gap-4 border-t border-gray-100 pt-4 dark:border-dark-700 md:grid-cols-12">
            <div class="text-xs md:col-span-4">
              <span class="mb-1.5 block font-medium text-gray-600 dark:text-gray-300">{{ t('admin.models.inputTypes') }}</span>
              <div class="flex flex-wrap gap-1.5">
                <button
                  v-for="option in inputTypeOptions"
                  :key="option.value"
                  type="button"
                  class="rounded-lg border px-2.5 py-1 text-[11px] font-medium transition-colors disabled:cursor-not-allowed"
                  :class="inputTypeSelected(option.value)
                    ? 'border-primary-500 bg-primary-600 text-white shadow-sm'
                    : option.locked
                      ? 'border-gray-200 bg-gray-100 text-gray-500 dark:border-dark-600 dark:bg-dark-700 dark:text-gray-400'
                      : 'border-gray-200 bg-gray-50 text-gray-600 hover:border-gray-300 hover:bg-white dark:border-dark-600 dark:bg-dark-700 dark:text-gray-300 dark:hover:border-dark-500'"
                  :disabled="option.locked"
                  @click="toggleInputType(option.value)"
                >{{ option.label }}</button>
              </div>
            </div>
            <div class="text-xs md:col-span-8">
              <span class="mb-1.5 block font-medium text-gray-600 dark:text-gray-300">{{ t('admin.models.capabilities') }}</span>
              <div class="grid grid-cols-1 gap-2 sm:grid-cols-3">
                <button
                  type="button"
                  class="flex items-center justify-between gap-2 rounded-lg border px-3 py-2 text-left text-[11px] font-medium transition-colors"
                  :class="editing.supports_structured_outputs
                    ? 'border-primary-500 bg-primary-50 text-primary-700 dark:border-primary-500 dark:bg-primary-900/20 dark:text-primary-300'
                    : 'border-gray-200 bg-gray-50 text-gray-600 dark:border-dark-600 dark:bg-dark-700 dark:text-gray-300'"
                  @click="editing.supports_structured_outputs = !editing.supports_structured_outputs"
                >
                  <span>{{ t('admin.models.capabilityStructured') }}</span>
                  <span>{{ editing.supports_structured_outputs ? '✓' : '' }}</span>
                </button>
                <button
                  type="button"
                  class="flex items-center justify-between gap-2 rounded-lg border px-3 py-2 text-left text-[11px] font-medium transition-colors"
                  :class="editing.supports_web_search
                    ? 'border-primary-500 bg-primary-50 text-primary-700 dark:border-primary-500 dark:bg-primary-900/20 dark:text-primary-300'
                    : 'border-gray-200 bg-gray-50 text-gray-600 dark:border-dark-600 dark:bg-dark-700 dark:text-gray-300'"
                  @click="editing.supports_web_search = !editing.supports_web_search"
                >
                  <span>{{ t('admin.models.capabilityWebSearch') }}</span>
                  <span>{{ editing.supports_web_search ? '✓' : '' }}</span>
                </button>
                <button
                  type="button"
                  class="flex items-center justify-between gap-2 rounded-lg border px-3 py-2 text-left text-[11px] font-medium transition-colors"
                  :class="editing.supports_system_messages
                    ? 'border-primary-500 bg-primary-50 text-primary-700 dark:border-primary-500 dark:bg-primary-900/20 dark:text-primary-300'
                    : 'border-gray-200 bg-gray-50 text-gray-600 dark:border-dark-600 dark:bg-dark-700 dark:text-gray-300'"
                  @click="editing.supports_system_messages = !editing.supports_system_messages"
                >
                  <span>{{ t('admin.models.capabilitySystemMessages') }}</span>
                  <span>{{ editing.supports_system_messages ? '✓' : '' }}</span>
                </button>
              </div>
            </div>
          </div>

          <div class="mt-4 grid grid-cols-1 gap-4 border-t border-gray-100 pt-4 dark:border-dark-700 md:grid-cols-12">
            <div class="text-xs md:col-span-4">
              <span class="mb-1.5 block font-medium text-gray-600 dark:text-gray-300">{{ t('admin.models.defaultReasoning') }}</span>
              <Select
                v-model="editing.default_reasoning_level"
                :options="reasoningLevelOptions"
                clearable
                :placeholder="t('admin.models.defaultReasoningPlaceholder')"
              />
            </div>
            <div class="text-xs md:col-span-8">
              <span class="mb-1.5 block font-medium text-gray-600 dark:text-gray-300">{{ t('admin.models.supportedReasoning') }}</span>
              <div class="flex flex-wrap items-center gap-1.5">
                <button
                  v-for="lv in reasoningLevelOptions"
                  :key="lv.value"
                  type="button"
                  class="rounded-lg border px-2.5 py-1 text-[11px] font-medium transition-colors"
                  :class="isReasoningLevelSelected(lv.value)
                    ? 'border-primary-500 bg-primary-600 text-white shadow-sm'
                    : 'border-gray-200 bg-gray-50 text-gray-600 hover:border-gray-300 hover:bg-white dark:border-dark-600 dark:bg-dark-700 dark:text-gray-300 dark:hover:border-dark-500'"
                  @click="toggleReasoningLevel(lv.value)"
                >{{ lv.label }}</button>
              </div>
              <p class="mt-2 text-[11px] text-gray-400">{{ reasoningConfigHint(editing) }}</p>
            </div>
          </div>

          <div class="mt-4 grid grid-cols-1 gap-2.5 border-t border-gray-100 pt-4 dark:border-dark-700 sm:grid-cols-3">
            <div class="flex items-center justify-between gap-3 rounded-lg border border-gray-200/80 bg-gray-50/60 px-3 py-2.5 dark:border-dark-600 dark:bg-dark-900/30">
              <span class="text-xs font-medium text-gray-700 dark:text-gray-200">{{ t('admin.models.enabled') }}</span>
              <Toggle v-model="editing.enabled" />
            </div>
            <div class="flex items-center justify-between gap-3 rounded-lg border border-gray-200/80 bg-gray-50/60 px-3 py-2.5 dark:border-dark-600 dark:bg-dark-900/30">
              <span class="text-xs font-medium text-gray-700 dark:text-gray-200">{{ t('admin.models.retired') }}</span>
              <Toggle v-model="editing.retired" />
            </div>
            <div class="flex items-center justify-between gap-3 rounded-lg border border-gray-200/80 bg-gray-50/60 px-3 py-2.5 dark:border-dark-600 dark:bg-dark-900/30">
              <span class="text-xs font-medium text-gray-700 dark:text-gray-200">{{ t('admin.models.reasoning') }}</span>
              <Toggle v-model="editing.is_reasoning" />
            </div>
          </div>
        </section>

        <!-- 别名 -->
        <section class="rounded-lg border border-gray-200 bg-white p-4 dark:border-dark-600 dark:bg-dark-800">
          <div class="flex items-center justify-between gap-3">
            <div class="flex items-center gap-2">
              <span class="flex h-7 w-7 items-center justify-center rounded-lg bg-gray-100 text-gray-500 dark:bg-dark-700 dark:text-gray-300">
                <Icon name="link" size="sm" />
              </span>
              <h3 class="text-sm font-semibold text-gray-900 dark:text-white">{{ t('admin.models.aliases') }}</h3>
              <span v-if="aliases.length" class="badge badge-gray">{{ aliases.length }}</span>
            </div>
            <button type="button" class="btn btn-secondary btn-sm" @click="addAlias">
              + {{ t('admin.models.addAlias') }}
            </button>
          </div>
          <div v-if="aliases.length" class="mt-3 space-y-2">
            <div
              v-for="(a, i) in aliases"
              :key="i"
              class="flex flex-col gap-2 rounded-lg border border-gray-100 bg-gray-50/60 p-2 dark:border-dark-700 dark:bg-dark-900/30 sm:flex-row sm:items-center"
            >
              <input v-model="a.alias" class="input min-w-0 flex-1 text-xs font-mono" :placeholder="t('admin.models.aliasPlaceholder')" />
              <input v-model="a.platform" class="input text-xs sm:w-36" :placeholder="t('admin.models.platformPlaceholder')" />
              <Select v-model="a.kind" :options="aliasKindOptions" class="sm:w-44" />
              <button
                type="button"
                class="shrink-0 rounded-md px-2 py-1 text-xs text-red-500 hover:bg-red-50 hover:text-red-600 dark:hover:bg-red-950/30"
                @click="aliases.splice(i, 1)"
              >{{ t('common.delete') }}</button>
            </div>
          </div>
          <div v-else class="mt-3 rounded-lg border border-dashed border-gray-200 px-3 py-4 text-center text-xs text-gray-400 dark:border-dark-600">
            {{ t('admin.models.noAliases') }}
          </div>
        </section>

        <!-- 厂商官方价 -->
        <section class="rounded-lg border border-gray-200 bg-white p-4 dark:border-dark-600 dark:bg-dark-800">
          <div class="flex flex-wrap items-start justify-between gap-3">
            <div class="flex items-start gap-2">
              <span class="mt-0.5 flex h-7 w-7 shrink-0 items-center justify-center rounded-lg bg-gray-100 text-gray-500 dark:bg-dark-700 dark:text-gray-300">
                <Icon name="dollar" size="sm" />
              </span>
              <div>
                <div class="flex flex-wrap items-center gap-2">
                  <h3 class="text-sm font-semibold text-gray-900 dark:text-white">{{ t('admin.models.officialPriceTitle') }}</h3>
                  <span :class="hasOfficialDraft ? 'badge badge-success' : 'badge badge-gray'">
                    {{ hasOfficialDraft ? t('admin.models.officialConfigured') : t('admin.models.officialUnconfigured') }}
                  </span>
                </div>
                <p class="mt-1 max-w-2xl text-[11px] leading-4 text-gray-400">{{ t('admin.models.officialPriceHint') }}</p>
              </div>
            </div>
            <button
              v-if="hasOfficialDraft"
              type="button"
              class="text-xs text-gray-500 hover:text-red-600 dark:text-gray-400"
              @click="clearOfficialDraft"
            >
              {{ t('admin.models.clearOfficialPrice') }}
            </button>
          </div>
          <div class="mt-4 grid grid-cols-1 gap-4 sm:grid-cols-2 lg:grid-cols-4">
            <label class="text-xs">
              <span class="mb-1.5 block font-medium text-gray-600 dark:text-gray-300">{{ t('admin.models.officialBillingMode') }}</span>
              <Select v-model="officialDraft.billing_mode" :options="billingModeOptions" />
            </label>
            <label class="text-xs">
              <span class="mb-1.5 block font-medium text-gray-600 dark:text-gray-300">{{ t('admin.models.officialCurrency') }}</span>
              <Select v-model="officialDraft.currency" :options="officialCurrencyOptions" />
            </label>
            <template v-if="officialDraft.billing_mode === 'token'">
              <label class="text-xs">
                <span class="mb-1.5 block font-medium text-gray-600 dark:text-gray-300">{{ t('admin.models.officialInput') }} <span class="font-normal text-gray-400">({{ officialUnit }})</span></span>
                <input v-model.number="officialDraft.input" type="number" step="any" min="0" class="input text-sm" />
              </label>
              <label class="text-xs">
                <span class="mb-1.5 block font-medium text-gray-600 dark:text-gray-300">{{ t('admin.models.officialOutput') }} <span class="font-normal text-gray-400">({{ officialUnit }})</span></span>
                <input v-model.number="officialDraft.output" type="number" step="any" min="0" class="input text-sm" />
              </label>
              <label class="text-xs">
                <span class="mb-1.5 block font-medium text-gray-600 dark:text-gray-300">{{ t('admin.models.officialCacheRead') }} <span class="font-normal text-gray-400">({{ officialUnit }})</span></span>
                <input v-model.number="officialDraft.cache_read" type="number" step="any" min="0" class="input text-sm" />
              </label>
              <label class="text-xs">
                <span class="mb-1.5 block font-medium text-gray-600 dark:text-gray-300">{{ t('admin.models.officialCacheWrite') }} <span class="font-normal text-gray-400">({{ officialUnit }})</span></span>
                <input v-model.number="officialDraft.cache_write" type="number" step="any" min="0" class="input text-sm" />
              </label>
            </template>
            <template v-else>
              <label class="text-xs">
                <span class="mb-1.5 block font-medium text-gray-600 dark:text-gray-300">{{ t('admin.models.officialPerRequest') }} <span class="font-normal text-gray-400">({{ officialDraft.currency }})</span></span>
                <input v-model.number="officialDraft.per_request" type="number" step="any" min="0" class="input text-sm" />
              </label>
              <template v-if="officialDraft.billing_mode === 'image'">
                <label class="text-xs">
                  <span class="mb-1.5 block font-medium text-gray-600 dark:text-gray-300">{{ t('admin.models.officialInput') }} <span class="font-normal text-gray-400">({{ officialUnit }})</span></span>
                  <input v-model.number="officialDraft.input" type="number" step="any" min="0" class="input text-sm" />
                </label>
                <label class="text-xs">
                  <span class="mb-1.5 block font-medium text-gray-600 dark:text-gray-300">{{ t('admin.models.officialImageOutput') }} <span class="font-normal text-gray-400">({{ officialUnit }})</span></span>
                  <input v-model.number="officialDraft.image_output" type="number" step="any" min="0" class="input text-sm" />
                </label>
              </template>
            </template>
          </div>
          <div v-if="officialDraft.billing_mode === 'token'" class="mt-3 border-t border-gray-100 pt-3 dark:border-dark-700">
            <button type="button" class="text-xs font-medium text-primary-600 hover:text-primary-700" @click="officialDraft.showAdvanced = !officialDraft.showAdvanced">
              {{ officialDraft.showAdvanced ? t('admin.pricing.form.hidePriority') : t('admin.pricing.form.showPriority') }}
            </button>
            <div v-if="officialDraft.showAdvanced" class="mt-3 grid grid-cols-1 gap-4 sm:grid-cols-3">
              <label class="text-xs">
                <span class="mb-1.5 block font-medium text-gray-600 dark:text-gray-300">{{ t('admin.models.officialPriorityInput') }} <span class="font-normal text-gray-400">({{ officialUnit }})</span></span>
                <input v-model.number="officialDraft.input_priority" type="number" step="any" min="0" class="input text-sm" />
              </label>
              <label class="text-xs">
                <span class="mb-1.5 block font-medium text-gray-600 dark:text-gray-300">{{ t('admin.models.officialPriorityOutput') }} <span class="font-normal text-gray-400">({{ officialUnit }})</span></span>
                <input v-model.number="officialDraft.output_priority" type="number" step="any" min="0" class="input text-sm" />
              </label>
              <label class="text-xs">
                <span class="mb-1.5 block font-medium text-gray-600 dark:text-gray-300">{{ t('admin.models.officialImageOutput') }} <span class="font-normal text-gray-400">({{ officialUnit }})</span></span>
                <input v-model.number="officialDraft.image_output" type="number" step="any" min="0" class="input text-sm" />
              </label>
            </div>
          </div>
          <p class="mt-3 text-[11px] text-gray-400">{{ t('admin.models.officialPriceRecomputeHint') }}</p>
        </section>

        <!-- 各组价格 -->
        <section class="rounded-lg border border-gray-200 bg-white p-4 dark:border-dark-600 dark:bg-dark-800">
          <div class="flex flex-wrap items-start justify-between gap-3">
            <div class="flex items-start gap-2">
              <span class="mt-0.5 flex h-7 w-7 shrink-0 items-center justify-center rounded-lg bg-gray-100 text-gray-500 dark:bg-dark-700 dark:text-gray-300">
                <Icon name="creditCard" size="sm" />
              </span>
              <div>
                <div class="flex flex-wrap items-center gap-2">
                  <h3 class="text-sm font-semibold text-gray-900 dark:text-white">{{ t('admin.models.prices') }}</h3>
                  <span class="badge badge-gray">{{ prices.length }}</span>
                </div>
                <p class="mt-1 max-w-2xl text-[11px] leading-4 text-gray-400">{{ t('admin.models.pricesHint') }}</p>
              </div>
            </div>
            <button
              type="button"
              class="btn btn-secondary btn-sm"
              :disabled="!isExisting"
              :title="!isExisting ? t('admin.models.saveModelFirst') : ''"
              @click="openPriceForm()"
            >
              + {{ t('admin.pricing.addPrice') }}
            </button>
          </div>

          <div v-if="prices.length" class="mt-3 overflow-x-auto rounded-lg border border-gray-200 dark:border-dark-600">
            <table class="min-w-[42rem] text-xs sm:min-w-full">
              <thead class="bg-gray-50 text-left text-gray-500 dark:bg-dark-900/40 dark:text-gray-400">
                <tr>
                  <th class="w-[20%] px-3 py-2 text-left font-medium">{{ t('admin.models.colGroup') }}</th>
                  <th class="w-[16%] px-3 py-2 text-left font-medium">{{ t('admin.models.colSource') }}</th>
                  <th class="w-[26%] px-3 py-2 text-right font-medium">{{ t('admin.pricing.colPrice') }}</th>
                  <th class="w-[10%] px-3 py-2 text-right font-medium">{{ t('admin.pricing.colCurrency') }}</th>
                  <th class="w-[20%] px-3 py-2 text-right font-medium" />
                </tr>
              </thead>
              <tbody class="divide-y divide-gray-100 dark:divide-dark-700">
                <tr v-for="row in prices" :key="row.id" class="transition-colors hover:bg-gray-50/60 dark:hover:bg-dark-900/20">
                  <td class="px-3 py-2">{{ row.group_id == null ? t('admin.models.defaultPrice') : groupLabel(row.group_id) }}</td>
                  <td class="px-3 py-2">
                    <span v-if="row.price_mode === 'official'" class="text-sky-700 dark:text-sky-300">
                      {{ t('admin.models.sourceOfficial', { m: row.price_multiplier || 1 }) }}
                    </span>
                    <span v-else class="text-gray-600 dark:text-gray-300">{{ t('admin.models.sourceManual') }}</span>
                  </td>
                  <td class="px-3 py-2 text-right font-mono">
                    <template v-if="row.billing_mode === 'token'">
                      {{ perMillion(row.input_price) }} / {{ perMillion(row.output_price) }}
                    </template>
                    <template v-else>
                      {{ row.per_request_price ?? '-' }}
                    </template>
                  </td>
                  <td class="px-3 py-2 text-right">{{ row.currency }}</td>
                  <td class="px-3 py-2 text-right whitespace-nowrap">
                    <button type="button" class="mr-3 text-primary-600 hover:text-primary-700" @click="editPrice(row)">
                      {{ t('common.edit') }}
                    </button>
                    <button type="button" class="text-red-500 hover:text-red-600" @click="removePrice(row)">{{ t('common.delete') }}</button>
                  </td>
                </tr>
              </tbody>
            </table>
          </div>
          <div v-else class="mt-3 rounded-lg border border-dashed border-amber-300/70 px-3 py-4 text-center text-xs text-amber-600 dark:border-amber-800/60 dark:text-amber-400">
            {{ t('admin.models.noPrices') }}
          </div>

          <div
            v-if="priceFormOpen"
            class="mt-4 border-t border-gray-200 pt-4 dark:border-dark-700"
          >
            <div class="mb-3">
              <p class="text-sm font-semibold text-gray-900 dark:text-white">
                {{ priceEditingRow ? t('admin.pricing.editPrice') : t('admin.pricing.addPrice') }}
              </p>
              <p class="mt-0.5 text-[11px] text-gray-400">{{ t('admin.models.priceFormHint') }}</p>
            </div>
            <ModelPriceForm
              :model-id="editing?.id || null"
              :initial="priceEditingRow"
              :groups="groups"
              :models="models"
              :official-price="editing?.official_price || null"
              :saving="saving"
              compact
              @submit="savePrice"
              @cancel="closePriceForm"
            />
          </div>
        </section>
      </div>

      <template #footer>
        <div class="flex justify-end gap-2">
          <button type="button" class="btn btn-secondary" @click="editorOpen = false">{{ t('common.cancel') }}</button>
          <button type="button" class="btn btn-primary" :disabled="saving" @click="saveModel">{{ t('admin.models.saveModel') }}</button>
        </div>
      </template>
    </BaseDialog>

    <ConfirmDialog
      :show="deleteDialogOpen"
      :title="t('admin.models.deleteModel')"
      :message="deleteDialogMessage"
      :confirm-text="t('common.delete')"
      :cancel-text="t('common.cancel')"
      :danger="true"
      @confirm="confirmDeleteModel"
      @cancel="cancelDeleteModel"
    />

    <GlobalModifiersDialog :show="modifiersOpen" @close="modifiersOpen = false" />

  </AppLayout>
</template>

<script setup lang="ts">
import { computed, onMounted, reactive, ref } from 'vue'
import { useI18n } from 'vue-i18n'
import AppLayout from '@/components/layout/AppLayout.vue'
import TablePageLayout from '@/components/layout/TablePageLayout.vue'
import BaseDialog from '@/ui/BaseDialog.vue'
import ConfirmDialog from '@/ui/ConfirmDialog.vue'
import Select from '@/ui/Select.vue'
import Toggle from '@/ui/Toggle.vue'
import Icon from '@/components/icons/Icon.vue'
import type { IconName } from '@/components/icons/Icon.vue'
import ModelPriceForm from '@/components/admin/pricing/ModelPriceForm.vue'
import GlobalModifiersDialog from '@/components/admin/pricing/GlobalModifiersDialog.vue'
import adminAPI from '@/api/admin'
import { useAppStore } from '@/stores/app'
import { apiErrorMessage } from '@/api/client'
import type { ModelPriceRow, ModelRegistryEntry, ModelPriceUpsertPayload, ModelOfficialPrice } from '@/api/admin/modelRegistry'
import type { AdminGroup } from '@/types'

const { t } = useI18n()
const appStore = useAppStore()

const models = ref<ModelRegistryEntry[]>([])
const modifiersOpen = ref(false)
const loading = ref(false)
const search = ref('')
const platform = ref('')
// 范围：model = 有平台的真实模型（默认）；legacy = 只有兜底价的兼容 id；all = 全部
const scope = ref<'model' | 'legacy' | 'all'>('model')
const scopeOptions = computed(() => [
  { value: 'model', label: t('admin.models.scopeModel') },
  { value: 'legacy', label: t('admin.models.scopeLegacy') },
  { value: 'all', label: t('admin.models.scopeAll') }
])
const visibleModels = computed(() => {
  const list = models.value
  if (scope.value === 'all') return list
  if (scope.value === 'legacy') return list.filter((m) => !m.platform)
  return list.filter((m) => !!m.platform)
})
const platformOptions = computed(() => [
  { value: '', label: t('admin.models.allPlatforms') },
  { value: 'openai', label: 'openai' },
  { value: 'anthropic', label: 'anthropic' },
  { value: 'grok', label: 'grok' },
  { value: 'kimi', label: 'kimi' },
  { value: 'deepseek', label: 'deepseek' },
  { value: 'gemini', label: 'gemini' },
  { value: 'antigravity', label: 'antigravity' }
])

const editorOpen = ref(false)
const isExisting = ref(false)
const editing = ref<MutableModel | null>(null)
const aliases = ref<{ alias: string; platform: string; kind: string }[]>([])
const prices = ref<ModelPriceRow[]>([])
const groups = ref<AdminGroup[]>([])
const saving = ref(false)
const priceEditingRow = ref<ModelPriceRow | null>(null)
const priceFormOpen = ref(false)
const deleteDialogOpen = ref(false)
const deletingModel = ref<ModelRegistryEntry | null>(null)
const deletingModelBusy = ref(false)
const deleteDialogMessage = computed(() =>
  t('admin.models.deleteConfirm', { model: deletingModel.value?.id || '' })
)

type MutableModel = Omit<ModelRegistryEntry, 'media' | 'price_row_count'> & {
  media?: Record<string, boolean>
  input_types: string[]
}

const aliasKindOptions = computed(() =>
  ['alias', 'id_override', 'id_reverse'].map((kind) => ({
    value: kind,
    label: t('admin.models.aliasKinds.' + kind)
  }))
)
const billingModeOptions = computed(() => [
  { value: 'token', label: t('admin.pricing.form.modeToken') },
  { value: 'per_request', label: t('admin.pricing.form.modePerRequest') },
  { value: 'image', label: t('admin.pricing.form.modeImage') },
])
const officialCurrencyOptions = [
  { value: 'USD', label: 'USD ($)' },
  { value: 'CNY', label: 'CNY (¥)' },
]
const reasoningLevelOptions = ['none', 'minimal', 'low', 'medium', 'high', 'xhigh', 'max', 'ultra'].map((lv) => ({ value: lv, label: lv }))

const inputTypeOptions = computed(() => [
  { value: 'text', label: t('admin.models.inputTypeText'), locked: true },
  { value: 'image', label: t('admin.models.inputTypeImage'), locked: false },
  { value: 'video', label: t('admin.models.inputTypeVideo'), locked: false },
  { value: 'pdf', label: t('admin.models.inputTypePdf'), locked: false },
])

function inputTypesOf(m: Pick<ModelRegistryEntry, 'input_types'>): string[] {
  const list = m.input_types || []
  return list.includes('text') ? list : ['text', ...list]
}

function inputTypeLabel(type: string): string {
  return t(`admin.models.inputType${type.charAt(0).toUpperCase()}${type.slice(1)}`) || type
}

function inputTypeSelected(type: string): boolean {
  return inputTypesOf(editing.value || { input_types: [] }).includes(type)
}

function toggleInputType(type: string) {
  if (!editing.value || type === 'text') return
  const current = inputTypesOf(editing.value)
  if (current.includes(type)) {
    editing.value.input_types = current.filter((v) => v !== type)
  } else {
    const order = ['text', 'image', 'video', 'pdf']
    editing.value.input_types = order.filter((v) => v === type || current.includes(v))
  }
}

const INPUT_TYPE_ICONS: Record<string, IconName> = {
  text: 'chat',
  image: 'image',
  video: 'video',
  pdf: 'document',
}

interface InputsCapsIcon {
  key: string
  icon: IconName
  label: string
  accent?: boolean
}

function inputsCapsIcons(m: ModelRegistryEntry): InputsCapsIcon[] {
  const out: InputsCapsIcon[] = inputTypesOf(m).map((type) => ({
    key: `in-${type}`,
    icon: INPUT_TYPE_ICONS[type] || 'chat',
    label: inputTypeLabel(type),
  }))
  if (m.supports_structured_outputs) out.push({ key: 'cap-structured', icon: 'bolt', label: t('admin.models.capabilityStructured'), accent: true })
  if (m.supports_web_search) out.push({ key: 'cap-web', icon: 'globe', label: t('admin.models.capabilityWebSearch'), accent: true })
  if (m.supports_system_messages) out.push({ key: 'cap-system', icon: 'shield', label: t('admin.models.capabilitySystemMessages'), accent: true })
  return out
}

function inputsCapsTitle(m: ModelRegistryEntry): string {
  return inputsCapsIcons(m).map((ic) => ic.label).join(' · ')
}

function contextPair(m: Pick<ModelRegistryEntry, 'context_window' | 'max_output_tokens'>): string {
  const left = m.context_window ? formatContext(m.context_window) : '-'
  const right = m.max_output_tokens ? formatContext(m.max_output_tokens) : '-'
  return `${left} / ${right}`
}

function contextPairTitle(m: ModelRegistryEntry): string {
  const parts: string[] = []
  if (m.context_window) parts.push(`${t('admin.models.colContext')} ${m.context_window}`)
  if (m.max_context_window && m.max_context_window !== m.context_window) {
    parts.push(`${t('admin.models.maxContext')} ${m.max_context_window}`)
  }
  if (m.max_output_tokens) parts.push(`${t('admin.models.colMaxOutput')} ${m.max_output_tokens}`)
  return parts.join(' · ')
}

function reasoningTitle(m: ModelRegistryEntry): string {
  const rd = reasoningDisplay(m)
  if (rd.kind === 'levels') {
    return t('admin.models.reasoningLevelsTitle', {
      levels: rd.levels.join(' / '),
      level: m.default_reasoning_level || '-',
    }) + ' — ' + t('admin.models.defaultReasoningTitle')
  }
  if (rd.kind === 'fixed') return t('admin.models.reasoningHintFixed', { level: m.default_reasoning_level })
  return t('admin.models.noReasoning')
}

function reasoningDisplay(m: ModelRegistryEntry): { kind: 'levels' | 'fixed' | 'none'; levels: string[] } {
  const levels = m.supported_reasoning_levels || []
  if (levels.length > 0) return { kind: 'levels', levels }
  if ((m.default_reasoning_level || '').trim()) return { kind: 'fixed', levels: [] }
  return { kind: 'none', levels: [] }
}

function isReasoningLevelSelected(level: string): boolean {
  return (editing.value?.supported_reasoning_levels || []).includes(level)
}

function toggleReasoningLevel(level: string) {
  if (!editing.value) return
  const current = editing.value.supported_reasoning_levels || []
  if (current.includes(level)) {
    editing.value.supported_reasoning_levels = current.filter((v) => v !== level)
    if (editing.value.default_reasoning_level === level) {
      editing.value.default_reasoning_level = editing.value.supported_reasoning_levels[0] || ''
    }
  } else {
    editing.value.supported_reasoning_levels = [...current, level]
  }
}

function reasoningConfigHint(m: Pick<ModelRegistryEntry, 'supported_reasoning_levels' | 'default_reasoning_level'>): string {
  const levels = m.supported_reasoning_levels || []
  const def = (m.default_reasoning_level || '').trim()
  if (levels.length > 0) {
    return def ? t('admin.models.reasoningHintSelectable', { level: def }) : t('admin.models.reasoningHintSelectableNoDefault')
  }
  if (def) return t('admin.models.reasoningHintFixed', { level: def })
  return t('admin.models.noReasoning')
}

interface OfficialDraft {
  billing_mode: 'token' | 'per_request' | 'image'
  currency: 'USD' | 'CNY'
  input: number | null
  output: number | null
  cache_read: number | null
  cache_write: number | null
  input_priority: number | null
  output_priority: number | null
  image_output: number | null
  per_request: number | null
  showAdvanced: boolean
}

function emptyOfficialDraft(): OfficialDraft {
  return {
    billing_mode: 'token', currency: 'USD',
    input: null, output: null, cache_read: null, cache_write: null,
    input_priority: null, output_priority: null, image_output: null, per_request: null,
    showAdvanced: false,
  }
}

const officialDraft = reactive<OfficialDraft>(emptyOfficialDraft())

const officialUnit = computed(() => (officialDraft.currency === 'CNY' ? '¥ / 1M' : '$ / 1M'))

function officialDraftFrom(p: ModelOfficialPrice | null | undefined) {
  Object.assign(officialDraft, emptyOfficialDraft())
  if (!p) return
  officialDraft.billing_mode = (p.billing_mode as OfficialDraft['billing_mode']) || 'token'
  officialDraft.currency = p.currency === 'CNY' ? 'CNY' : 'USD'
  officialDraft.input = perMil(p.input_price)
  officialDraft.output = perMil(p.output_price)
  officialDraft.cache_read = perMil(p.cache_read_price)
  officialDraft.cache_write = perMil(p.cache_write_price)
  officialDraft.input_priority = perMil(p.input_price_priority)
  officialDraft.output_priority = perMil(p.output_price_priority)
  officialDraft.image_output = perMil(p.image_output_price)
  officialDraft.per_request = p.per_request_price ?? null
  officialDraft.showAdvanced = !!(p.input_price_priority != null || p.output_price_priority != null || p.image_output_price != null)
}

function perMil(v: number | null | undefined): number | null {
  if (v == null) return null
  return parseFloat((v * 1_000_000).toPrecision(10))
}

function toToken(v: number | null | undefined): number | null {
  if (v == null || v === ('' as unknown as number)) return null
  const n = Number(v)
  return Number.isFinite(n) ? n / 1_000_000 : null
}

const hasOfficialDraft = computed(() =>
  [officialDraft.input, officialDraft.output, officialDraft.cache_read, officialDraft.cache_write,
    officialDraft.input_priority, officialDraft.output_priority, officialDraft.image_output, officialDraft.per_request]
    .some((v) => v != null)
)

function clearOfficialDraft() {
  officialDraftFrom(null)
}

function buildOfficialPrice(): ModelOfficialPrice {
  // 空对象 {} 表示明确清空官方价（后端会把该模型 official 卖价行降级为 manual）；
  // 传 null/缺省会被后端视为“未携带”，保留原官方价。
  if (!hasOfficialDraft.value) return {}
  const p: ModelOfficialPrice = {
    billing_mode: officialDraft.billing_mode,
    currency: officialDraft.currency,
  }
  if (officialDraft.billing_mode === 'token') {
    p.input_price = toToken(officialDraft.input)
    p.output_price = toToken(officialDraft.output)
    p.cache_read_price = toToken(officialDraft.cache_read)
    p.cache_write_price = toToken(officialDraft.cache_write)
    p.input_price_priority = officialDraft.showAdvanced ? toToken(officialDraft.input_priority) : null
    p.output_price_priority = officialDraft.showAdvanced ? toToken(officialDraft.output_priority) : null
    p.image_output_price = toToken(officialDraft.image_output)
  } else {
    p.per_request_price = officialDraft.per_request
    p.input_price = officialDraft.billing_mode === 'image' ? toToken(officialDraft.input) : null
    p.image_output_price = officialDraft.billing_mode === 'image' ? toToken(officialDraft.image_output) : null
  }
  return p
}

function perMillion(v: number | null | undefined) {
  return v == null ? '-' : (v * 1_000_000).toFixed(4).replace(/\.?0+$/, '')
}

function formatContext(v: number | null | undefined) {
  if (v == null) return '-'
  if (v >= 1_000_000) return `${(v / 1_000_000).toFixed(2).replace(/\.?0+$/, '')}M`
  if (v >= 1_000) return `${(v / 1_000).toFixed(0)}K`
  return String(v)
}

function groupLabel(id: number) {
  return groups.value.find((g) => g.id === id)?.name || `#${id}`
}

function openPriceForm(row: ModelPriceRow | null = null) {
  priceEditingRow.value = row
  priceFormOpen.value = true
}

function editPrice(row: ModelPriceRow) {
  openPriceForm(row)
}

function closePriceForm() {
  priceFormOpen.value = false
  priceEditingRow.value = null
}

async function load() {
  loading.value = true
  try {
    models.value = await adminAPI.models.listModels({ platform: platform.value || undefined, search: search.value || undefined })
  } catch (error) {
    appStore.showError(apiErrorMessage(error))
  } finally {
    loading.value = false
  }
}

async function loadGroups() {
  try {
    const res = await adminAPI.groups.list(1, 200)
    groups.value = res.items as AdminGroup[]
  } catch {
    groups.value = []
  }
}

function openCreate() {
  isExisting.value = false
  editing.value = {
    id: '', platform: 'openai', display_name: '', family: '', owned_by: '',
    context_window: null, max_context_window: null, max_output_tokens: null, media: {},
    input_types: ['text'],
    supports_structured_outputs: false, supports_web_search: false, supports_system_messages: true,
    is_reasoning: false,
    supported_reasoning_levels: [],
    default_reasoning_level: '',
    enabled: true, retired: false,
    is_default_chat: false, is_default_test: false, upstream_id: '', version: 0, notes: '',
    official_price: null
  } as MutableModel
  officialDraftFrom(null)
  aliases.value = []
  prices.value = []
  priceFormOpen.value = false
  editorOpen.value = true
}

async function openEdit(m: ModelRegistryEntry) {
  isExisting.value = true
  editing.value = {
    ...m,
    max_output_tokens: m.max_output_tokens ?? null,
    input_types: [...inputTypesOf(m)],
    supports_structured_outputs: !!m.supports_structured_outputs,
    supports_web_search: !!m.supports_web_search,
    supports_system_messages: m.supports_system_messages !== false,
    supported_reasoning_levels: [...(m.supported_reasoning_levels || [])],
    default_reasoning_level: m.default_reasoning_level || '',
    official_price: m.official_price ? { ...m.official_price } : null
  }
  officialDraftFrom(m.official_price)
  priceFormOpen.value = false
  priceEditingRow.value = null
  editorOpen.value = true
  try {
    aliases.value = (await adminAPI.models.listModelAliases(m.id)).map((a) => ({
      alias: a.alias, platform: a.platform,
      // 历史 retired 行已无实际作用（下线看 models.retired），回显归并为 alias 避免选不中
      kind: a.kind === 'retired' ? 'alias' : a.kind
    }))
    prices.value = await adminAPI.models.listModelPrices(m.id)
  } catch (error) {
    appStore.showError(apiErrorMessage(error))
  }
}

function addAlias() {
  aliases.value.push({ alias: '', platform: editing.value?.platform || '', kind: 'alias' })
}

async function saveModel() {
  if (!editing.value) return
  saving.value = true
  try {
    editing.value.official_price = buildOfficialPrice()
    // 上下文与最大上下文合并编辑：未单独放大时保持相等（后端按 PUT 全量字段保存）
    if (!editing.value.max_context_window || editing.value.max_context_window < (editing.value.context_window || 0)) {
      editing.value.max_context_window = editing.value.context_window
    }
    await adminAPI.models.upsertModel(editing.value)
    if (isExisting.value) {
      await adminAPI.models.replaceModelAliases(editing.value.id, aliases.value.filter((a) => a.alias.trim()))
    }
    appStore.showSuccess(t('admin.models.saved'))
    await load()
    if (isExisting.value) {
      prices.value = await adminAPI.models.listModelPrices(editing.value.id)
    }
  } catch (error) {
    appStore.showError(apiErrorMessage(error))
  } finally {
    saving.value = false
  }
}

async function savePrice(payload: { modelId: string; row: ModelPriceUpsertPayload }) {
  if (!payload.modelId || !isExisting.value) {
    appStore.showError(t('admin.models.saveModelFirst'))
    return
  }
  saving.value = true
  try {
    await adminAPI.models.upsertModelPrice(payload.modelId, payload.row)
    prices.value = await adminAPI.models.listModelPrices(payload.modelId)
    priceFormOpen.value = false
    priceEditingRow.value = null
    await load()
  } catch (error) {
    appStore.showError(apiErrorMessage(error))
  } finally {
    saving.value = false
  }
}

async function removePrice(row: ModelPriceRow) {
  if (!editing.value) return
  try {
    await adminAPI.models.deleteModelPrice(editing.value.id, row.group_id)
    prices.value = await adminAPI.models.listModelPrices(editing.value.id)
    if (priceEditingRow.value?.id === row.id) closePriceForm()
    await load()
  } catch (error) {
    appStore.showError(apiErrorMessage(error))
  }
}

function askDelete(m: ModelRegistryEntry) {
  deletingModel.value = m
  deleteDialogOpen.value = true
}

function cancelDeleteModel() {
  deleteDialogOpen.value = false
  deletingModel.value = null
}

async function confirmDeleteModel() {
  const target = deletingModel.value
  if (!target || deletingModelBusy.value) return
  deletingModelBusy.value = true
  try {
    await adminAPI.models.deleteModel(target.id)
    deleteDialogOpen.value = false
    deletingModel.value = null
    if (editing.value?.id === target.id) editorOpen.value = false
    appStore.showSuccess(t('admin.models.deleted'))
    await load()
  } catch (error) {
    appStore.showError(apiErrorMessage(error))
  } finally {
    deletingModelBusy.value = false
  }
}

onMounted(() => {
  void load()
  void loadGroups()
})

</script>
