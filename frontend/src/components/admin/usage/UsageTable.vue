<template>
  <div :class="isDesktopViewport ? 'card overflow-hidden' : 'space-y-3'">
    <div
      v-if="showIpGeoToolbar"
      class="flex items-center justify-end gap-2 px-4 py-2"
      :class="isDesktopViewport
        ? 'border-b border-gray-200 dark:border-dark-700'
        : 'rounded-lg border border-black/[0.08] bg-[#fbfbf8] dark:border-white/[0.09] dark:bg-dark-900'"
    >
      <span v-if="pendingIpCount > 0" class="text-xs text-gray-500 dark:text-gray-400">
        {{ t('usage.ipGeo.pending', { count: pendingIpCount }) }}
      </span>
      <button
        type="button"
        class="inline-flex items-center gap-1 rounded px-2 py-1 text-xs font-medium text-primary-600 transition-colors hover:bg-primary-50 disabled:cursor-not-allowed disabled:opacity-50 dark:text-primary-400 dark:hover:bg-primary-900/30"
        :disabled="ipGeoBatchLoading || pendingIpCount === 0"
        @click="handleBatchFetchIpGeo"
      >
        {{ ipGeoBatchLoading ? t('usage.ipGeo.batchFetching') : t('usage.ipGeo.batchFetch') }}
      </button>
    </div>
    <div :class="isDesktopViewport ? 'overflow-auto' : ''">
      <DataTable
        :columns="columns"
        :data="data"
        :loading="loading"
        :server-side-sort="serverSideSort"
        :default-sort-key="defaultSortKey"
        :default-sort-order="defaultSortOrder"
        @sort="(key, order) => $emit('sort', key, order)"
      >
        <template #mobile-card="{ row }">
          <article class="min-w-0">
            <header class="border-b border-black/[0.07] p-4 dark:border-white/[0.08]">
              <div class="min-w-0">
                <div class="flex flex-wrap items-center gap-2">
                  <h3
                  class="inline-flex min-w-0 max-w-full items-center gap-1 break-all text-sm font-semibold text-gray-950 dark:text-white"
                  :title="row.upstream_model && row.upstream_model !== row.model ? `${row.model} → ${row.upstream_model}` : row.model"
                >
                  <span class="min-w-0 break-all">{{ row.model || '-' }}</span>
                  <Icon
                    v-if="isFastServiceTier(row.service_tier)"
                    name="bolt"
                    size="xs"
                    class="usage-fast-bolt shrink-0 text-yellow-500"
                    :stroke-width="2.5"
                  />
                </h3>
                  <span
                    v-if="isColumnVisible('stream')"
                    class="inline-flex shrink-0 items-center rounded px-2 py-0.5 text-[11px] font-medium"
                    :class="getRequestTypeBadgeClass(row)"
                  >
                    {{ getRequestTypeLabel(row) }}
                  </span>
                  <span
                    v-if="isColumnVisible('billing_mode')"
                    class="inline-flex shrink-0 items-center rounded px-2 py-0.5 text-[11px] font-medium"
                    :class="getBillingModeBadgeClass(getDisplayBillingMode(row))"
                  >
                    {{ getBillingModeLabel(getDisplayBillingMode(row), t) }}
                  </span>
                </div>
                <p
                  v-if="row.upstream_model && row.upstream_model !== row.model"
                  class="mt-1 break-all text-xs text-gray-500 dark:text-dark-400"
                >
                  ↳ {{ row.upstream_model }}
                </p>
                <p
                  v-else-if="row.model_mapping_chain && row.model_mapping_chain.includes('→')"
                  class="mt-1 break-all text-xs text-gray-500 dark:text-dark-400"
                >
                  {{ row.model_mapping_chain }}
                </p>
                <p
                  v-if="row.upstream_response_model &&
                  (row.upstream_model_mismatch ||
                    row.upstream_response_model !== (row.upstream_model || row.model))"
                  class="mt-1 flex flex-wrap items-center gap-1 break-all text-xs text-amber-600 dark:text-amber-400"
                >
                  <span class="mr-0.5">↳</span>
                  <span>{{ t('usage.upstreamResponseModel') }}: {{ row.upstream_response_model }}</span>
                  <span
                    class="inline-flex shrink-0 items-center rounded border border-amber-300 bg-amber-50 px-1 py-0.5 text-[10px] font-medium text-amber-700 dark:border-amber-700/60 dark:bg-amber-900/30 dark:text-amber-300"
                  >
                    {{ t('usage.modelMismatch') }}
                  </span>
                </p>
                <div class="mt-2 flex flex-wrap items-center gap-x-3 gap-y-1 text-xs text-gray-500 dark:text-dark-400">
                  <span v-if="isColumnVisible('created_at')">{{ formatDateTime(row.created_at) }}</span>
                  <span v-if="isColumnVisible('group') && row.group" class="inline-flex items-center rounded bg-indigo-100 px-1.5 py-0.5 text-[11px] font-medium text-indigo-800 dark:bg-indigo-900 dark:text-indigo-200">
                    {{ row.group.name }}
                  </span>
                  <span v-if="isColumnVisible('api_key')" class="truncate" :title="row.api_key?.name || '-'">
                    {{ row.api_key?.name || '-' }}
                  </span>
                </div>
              </div>
            </header>

            <div class="space-y-3 p-4">
              <section
                v-if="isColumnVisible('cost') || isColumnVisible('tokens') || isColumnVisible('latency')"
                class="grid grid-cols-2 gap-2"
              >
                <div
                  v-if="isColumnVisible('cost')"
                  class="rounded-lg bg-black/[0.03] px-3 py-2.5 dark:bg-white/[0.04]"
                >
                  <div class="text-[11px] font-medium text-gray-400 dark:text-dark-500">{{ t('usage.cost') }}</div>
                  <div class="mt-1.5 text-sm font-semibold tabular-nums text-emerald-600 dark:text-emerald-400">
                    {{ row.actual_cost?.toFixed(6) || '0.000000' }}
                  </div>
                  <div
                    v-if="showAccountBilling && row.account_rate_multiplier != null"
                    class="mt-0.5 text-[11px] tabular-nums text-orange-500 dark:text-orange-400"
                  >
                    A {{ accountBilled(row).toFixed(6) }}
                  </div>
                </div>

                <div
                  v-if="isColumnVisible('tokens')"
                  class="rounded-lg bg-black/[0.03] px-3 py-2.5 dark:bg-white/[0.04]"
                >
                  <div class="text-[11px] font-medium text-gray-400 dark:text-dark-500">{{ t('usage.tokens') }}</div>
                  <div v-if="isImageUsage(row)" class="mt-1.5 flex flex-wrap items-center gap-1.5 text-sm">
                    <span class="font-semibold text-gray-900 dark:text-white">{{ row.image_count }}{{ t('usage.imageUnit') }}</span>
                    <span class="text-xs text-gray-400">({{ formatImageBillingSize(row, t) }})</span>
                  </div>
                  <div v-else class="mt-1.5 space-y-1 text-sm">
                    <div class="flex flex-wrap items-center gap-x-3 gap-y-1">
                      <span class="inline-flex items-center gap-1">
                        <Icon name="arrowDown" size="sm" class="h-3.5 w-3.5 text-emerald-500" />
                        <span class="font-semibold tabular-nums text-gray-900 dark:text-white">{{ row.input_tokens?.toLocaleString() || 0 }}</span>
                      </span>
                      <span class="inline-flex items-center gap-1">
                        <Icon name="arrowUp" size="sm" class="h-3.5 w-3.5 text-violet-500" />
                        <span class="font-semibold tabular-nums text-gray-900 dark:text-white">{{ row.output_tokens?.toLocaleString() || 0 }}</span>
                      </span>
                    </div>
                    <div v-if="row.cache_read_tokens > 0 || row.cache_creation_tokens > 0" class="flex flex-wrap items-center gap-x-3 gap-y-1 text-xs">
                      <span v-if="row.cache_read_tokens > 0" class="font-medium tabular-nums text-sky-600 dark:text-sky-400">
                        R {{ formatCacheTokens(row.cache_read_tokens) }}
                      </span>
                      <span v-if="row.cache_creation_tokens > 0" class="font-medium tabular-nums text-amber-600 dark:text-amber-400">
                        W {{ formatCacheTokens(row.cache_creation_tokens) }}
                      </span>
                    </div>
                  </div>
                </div>

                <button
                  v-if="isColumnVisible('latency')"
                  type="button"
                  class="w-full cursor-pointer rounded-lg bg-black/[0.03] px-3 py-2.5 text-left transition-colors hover:bg-blue-50 dark:bg-white/[0.04] dark:hover:bg-blue-900/20"
                  :title="t('usage.timingDetail.open')"
                  @click="emit('timingClick', row)"
                >
                  <div class="text-[11px] font-medium text-gray-400 dark:text-dark-500">{{ t('usage.latencyAndRate') }}</div>
                  <div class="mt-1.5 flex items-stretch gap-2">
                    <span class="flex w-0.5 shrink-0 flex-col gap-px" aria-hidden="true">
                      <span class="flex-1 rounded-t-full" :class="getLatencyBarClass(row.first_token_ms, 'first_token')"></span>
                      <span class="flex-1 rounded-b-full" :class="getLatencyBarClass(row.duration_ms, 'duration')"></span>
                    </span>
                    <div class="grid min-w-0 gap-0.5 text-xs">
                      <div class="flex items-baseline justify-between gap-2">
                        <span class="whitespace-nowrap text-gray-400">{{ t('usage.latencyFirstToken') }}</span>
                        <span class="font-semibold tabular-nums" :class="getLatencyTextClass(row.first_token_ms, 'first_token')">
                          {{ formatDuration(row.first_token_ms) }}
                        </span>
                      </div>
                      <div class="flex items-baseline justify-between gap-2">
                        <span class="whitespace-nowrap text-gray-400">{{ t('usage.latencyTotal') }}</span>
                        <span class="font-semibold tabular-nums" :class="getLatencyTextClass(row.duration_ms, 'duration')">
                          {{ formatDuration(row.duration_ms) }}
                        </span>
                      </div>
                      <div class="flex items-baseline justify-between gap-2">
                        <span class="whitespace-nowrap text-gray-400">{{ t('usage.outputRateShort') }}</span>
                        <span class="font-semibold tabular-nums" :class="getOutputRateTextClass(row)" :title="t('usage.outputRateHint')">
                          {{ formatOutputRate(row) }}
                        </span>
                      </div>
                    </div>
                  </div>
                </button>
              </section>

              <section v-if="hasMobileMeta(row)" class="space-y-2 border-t border-black/[0.06] pt-3 dark:border-white/[0.07]">
                <div v-if="isColumnVisible('user')" class="flex items-start justify-between gap-3 text-sm">
                  <span class="shrink-0 text-xs text-gray-400 dark:text-dark-500">{{ t('admin.usage.user') }}</span>
                  <div class="min-w-0 text-right">
                    <button
                      v-if="row.user?.email"
                      type="button"
                      class="break-all font-medium text-primary-600 dark:text-primary-400"
                      @click="$emit('userClick', row.user_id, row.user?.email)"
                    >
                      {{ row.user.email }}
                    </button>
                    <span v-else class="text-gray-900 dark:text-white">-</span>
                    <span class="ml-1 text-xs text-gray-400">#{{ row.user_id }}</span>
                  </div>
                </div>
                <div v-if="isColumnVisible('account')" class="flex items-start justify-between gap-3 text-sm">
                  <span class="shrink-0 text-xs text-gray-400 dark:text-dark-500">{{ t('admin.usage.account') }}</span>
                  <span class="min-w-0 break-all text-right text-gray-900 dark:text-white">{{ row.account?.name || '-' }}</span>
                </div>
                <div v-if="isColumnVisible('reasoning_effort')" class="flex items-start justify-between gap-3 text-sm">
                  <span class="shrink-0 text-xs text-gray-400 dark:text-dark-500">{{ t('usage.reasoningEffort') }}</span>
                  <span class="min-w-0 break-all text-right text-gray-900 dark:text-white">{{ formatReasoningEffort(row.reasoning_effort) }}</span>
                </div>
                <div v-if="isColumnVisible('endpoint')" class="flex items-start justify-between gap-3 text-sm">
                  <span class="shrink-0 text-xs text-gray-400 dark:text-dark-500">{{ t('usage.endpoint') }}</span>
                  <div class="min-w-0 space-y-0.5 text-right text-xs text-gray-700 dark:text-gray-300">
                    <div class="break-all">{{ row.inbound_endpoint?.trim() || '-' }}</div>
                    <div v-if="showUpstreamEndpoint && row.upstream_endpoint?.trim()" class="break-all text-gray-400">
                      ↑ {{ row.upstream_endpoint.trim() }}
                    </div>
                  </div>
                </div>
                <div v-if="isColumnVisible('ip_address') && row.ip_address" class="flex items-start justify-between gap-3 text-sm">
                  <span class="shrink-0 text-xs text-gray-400 dark:text-dark-500">IP</span>
                  <div class="min-w-0 text-right">
                    <div class="font-mono text-xs text-gray-700 dark:text-gray-300">{{ row.ip_address }}</div>
                    <IpGeoCell :ip="row.ip_address" />
                  </div>
                </div>
                <div v-if="isColumnVisible('user_agent') && row.user_agent" class="flex items-start justify-between gap-3 text-sm">
                  <span class="shrink-0 text-xs text-gray-400 dark:text-dark-500">{{ t('usage.userAgent') }}</span>
                  <span class="min-w-0 break-all text-right text-xs text-gray-600 dark:text-gray-400" :title="row.user_agent">
                    {{ formatUserAgent(row.user_agent) }}
                  </span>
                </div>
                <div v-if="isColumnVisible('request_id') && row.request_id" class="flex items-start justify-between gap-3 text-sm">
                  <span class="shrink-0 text-xs text-gray-400 dark:text-dark-500">{{ t('admin.usage.requestId') }}</span>
                  <button type="button" class="min-w-0 break-all text-right font-mono text-xs text-primary-600 dark:text-primary-400" @click="copyToClipboard(row.request_id)">
                    {{ row.request_id }}
                  </button>
                </div>
              </section>
            </div>
          </article>
        </template>
        <template #cell-user="{ row }">
          <div class="text-sm">
            <button
              v-if="row.user?.email"
              class="font-medium text-primary-600 underline decoration-dashed underline-offset-2 transition-colors hover:text-primary-700 dark:text-primary-400 dark:hover:text-primary-300"
              @click="$emit('userClick', row.user_id, row.user?.email)"
              :title="t('admin.usage.clickToViewBalance')"
            >
              {{ row.user.email }}
            </button>
            <span v-else class="font-medium text-gray-900 dark:text-white">-</span>
            <span v-if="row.user?.deleted_at" class="ml-1 inline-flex items-center rounded px-1 py-px text-[10px] font-medium leading-tight bg-rose-100 text-rose-600 ring-1 ring-inset ring-rose-200 dark:bg-rose-500/20 dark:text-rose-400 dark:ring-rose-500/30">
              {{ t('admin.usage.userDeletedBadge') }}
            </span>
            <span class="ml-1 text-gray-500 dark:text-gray-400">#{{ row.user_id }}</span>
          </div>
        </template>

        <template #cell-api_key="{ row }">
          <span class="block max-w-40 truncate text-sm font-medium text-gray-900 dark:text-white" :title="row.api_key?.name || '-'">
            {{ row.api_key?.name || '-' }}
          </span>
        </template>

        <template #cell-account="{ row }">
          <span class="text-sm text-gray-900 dark:text-white">{{ row.account?.name || '-' }}</span>
        </template>

        <template #cell-model="{ row }">
          <div v-if="row.model_mapping_chain && row.model_mapping_chain.includes('→')" class="min-w-0 space-y-0.5 text-xs">
            <div
              v-for="(step, i) in row.model_mapping_chain.split('→')"
              :key="i"
              class="flex min-w-0 items-start gap-1"
              :class="i === 0 ? 'font-medium text-gray-900 dark:text-white' : 'text-gray-500 dark:text-gray-400'"
              :style="i > 0 ? `padding-left: ${i * 0.75}rem` : ''"
            >
              <span v-if="i > 0" class="shrink-0">↳</span>
              <span class="min-w-0 break-all">{{ step }}</span>
              <Icon
                v-if="i === 0 && isFastServiceTier(row.service_tier)"
                name="bolt"
                size="xs"
                class="usage-fast-bolt shrink-0 text-yellow-500"
                :stroke-width="2.5"
              />
            </div>
          </div>
          <div v-else-if="row.upstream_model && row.upstream_model !== row.model" class="min-w-0 space-y-0.5 text-xs">
            <div class="flex min-w-0 items-start gap-1 font-medium text-gray-900 dark:text-white">
              <span class="min-w-0 break-all">{{ row.model }}</span>
              <Icon
                v-if="isFastServiceTier(row.service_tier)"
                name="bolt"
                size="xs"
                class="usage-fast-bolt shrink-0 text-yellow-500"
                :stroke-width="2.5"
              />
            </div>
            <div class="break-all text-gray-500 dark:text-gray-400">
              <span class="mr-0.5">↳</span>{{ row.upstream_model }}
            </div>
          </div>
          <span
            v-else
            class="inline-flex max-w-52 items-center gap-1 truncate rounded border border-black/[0.08] bg-black/[0.035] px-2 py-1 font-mono text-xs font-medium text-gray-800 dark:border-white/[0.1] dark:bg-white/[0.06] dark:text-gray-100"
            :title="row.model"
          >
            <span class="truncate">{{ row.model }}</span>
            <Icon
              v-if="isFastServiceTier(row.service_tier)"
              name="bolt"
              size="xs"
              class="usage-fast-bolt shrink-0 text-yellow-500"
              :stroke-width="2.5"
            />
          </span>
          <p
            v-if="row.upstream_response_model &&
            (row.upstream_model_mismatch ||
              row.upstream_response_model !== (row.upstream_model || row.model))"
            class="mt-1 flex flex-wrap items-center gap-1 break-all text-xs text-amber-600 dark:text-amber-400"
          >
            <span class="mr-0.5">↳</span>
            <span>{{ t('usage.upstreamResponseModel') }}: {{ row.upstream_response_model }}</span>
            <span
              class="inline-flex shrink-0 items-center rounded border border-amber-300 bg-amber-50 px-1 py-0.5 text-[10px] font-medium text-amber-700 dark:border-amber-700/60 dark:bg-amber-900/30 dark:text-amber-300"
            >
              {{ t('usage.modelMismatch') }}
            </span>
          </p>
        </template>

        <template #cell-reasoning_effort="{ row }">
          <span class="text-sm text-gray-900 dark:text-white">
            {{ formatReasoningEffort(row.reasoning_effort) }}
          </span>
        </template>

        <template #cell-endpoint="{ row }">
          <div class="max-w-[320px] space-y-1 text-xs">
            <div class="break-all text-gray-700 dark:text-gray-300">
              <span class="font-medium text-gray-500 dark:text-gray-400">{{ t('usage.inbound') }}:</span>
              <span class="ml-1">{{ row.inbound_endpoint?.trim() || '-' }}</span>
            </div>
            <div v-if="showUpstreamEndpoint" class="break-all text-gray-700 dark:text-gray-300">
              <span class="font-medium text-gray-500 dark:text-gray-400">{{ t('usage.upstream') }}:</span>
              <span class="ml-1">{{ row.upstream_endpoint?.trim() || '-' }}</span>
            </div>
          </div>
        </template>

        <template #cell-group="{ row }">
          <span v-if="row.group" class="inline-flex items-center rounded px-2 py-0.5 text-xs font-medium bg-indigo-100 text-indigo-800 dark:bg-indigo-900 dark:text-indigo-200">
            {{ row.group.name }}
          </span>
          <span v-else class="text-sm text-gray-400 dark:text-gray-500">-</span>
        </template>

        <template #cell-stream="{ row }">
          <span class="inline-flex items-center rounded px-2 py-0.5 text-xs font-medium" :class="getRequestTypeBadgeClass(row)">
            {{ getRequestTypeLabel(row) }}
          </span>
        </template>

        <template #cell-billing_mode="{ row }">
          <span class="inline-flex items-center rounded px-2 py-0.5 text-xs font-medium" :class="getBillingModeBadgeClass(getDisplayBillingMode(row))">
            {{ getBillingModeLabel(getDisplayBillingMode(row), t) }}
          </span>
        </template>

        <template #cell-tokens="{ row }">
          <!-- 图片生成请求（仅按次计费时显示图片格式） -->
          <div v-if="isImageUsage(row)" class="flex items-center gap-1.5">
            <svg class="h-4 w-4 text-indigo-500" fill="none" stroke="currentColor" viewBox="0 0 24 24">
              <path stroke-linecap="round" stroke-linejoin="round" stroke-width="2" d="M4 16l4.586-4.586a2 2 0 012.828 0L16 16m-2-2l1.586-1.586a2 2 0 012.828 0L20 14m-6-6h.01M6 20h12a2 2 0 002-2V6a2 2 0 00-2-2H6a2 2 0 00-2 2v12a2 2 0 002 2z" />
            </svg>
            <span class="font-medium text-gray-900 dark:text-white">{{ row.image_count }}{{ t('usage.imageUnit') }}</span>
            <span class="text-gray-400">({{ formatImageBillingSize(row, t) }})</span>
          </div>
          <!-- Token 请求 -->
          <div v-else class="flex items-center gap-1.5">
            <div class="space-y-1 text-sm">
              <div class="flex items-center gap-2">
                <div class="inline-flex items-center gap-1">
                  <Icon name="arrowDown" size="sm" class="h-3.5 w-3.5 text-emerald-500" />
                  <span class="font-medium text-gray-900 dark:text-white">{{ row.input_tokens?.toLocaleString() || 0 }}</span>
                </div>
                <div class="inline-flex items-center gap-1">
                  <Icon name="arrowUp" size="sm" class="h-3.5 w-3.5 text-violet-500" />
                  <span class="font-medium text-gray-900 dark:text-white">{{ row.output_tokens?.toLocaleString() || 0 }}</span>
                </div>
              </div>
              <div v-if="row.cache_read_tokens > 0 || row.cache_creation_tokens > 0" class="flex items-center gap-2">
                <div v-if="row.cache_read_tokens > 0" class="inline-flex items-center gap-1">
                  <svg class="h-3.5 w-3.5 text-sky-500" fill="none" stroke="currentColor" viewBox="0 0 24 24"><path stroke-linecap="round" stroke-linejoin="round" stroke-width="2" d="M5 8h14M5 8a2 2 0 110-4h14a2 2 0 110 4M5 8v10a2 2 0 002 2h10a2 2 0 002-2V8m-9 4h4" /></svg>
                  <span class="font-medium text-sky-600 dark:text-sky-400">{{ formatCacheTokens(row.cache_read_tokens) }}</span>
                </div>
                <div v-if="row.cache_creation_tokens > 0" class="inline-flex items-center gap-1">
                  <svg class="h-3.5 w-3.5 text-amber-500" fill="none" stroke="currentColor" viewBox="0 0 24 24"><path stroke-linecap="round" stroke-linejoin="round" stroke-width="2" d="M11 5H6a2 2 0 00-2 2v11a2 2 0 002 2h11a2 2 0 002-2v-5m-1.414-9.414a2 2 0 112.828 2.828L11.828 15H9v-2.828l8.586-8.586z" /></svg>
                  <span class="font-medium text-amber-600 dark:text-amber-400">{{ formatCacheTokens(row.cache_creation_tokens) }}</span>
                  <span v-if="row.cache_creation_1h_tokens > 0" class="inline-flex items-center rounded px-1 py-px text-[10px] font-medium leading-tight bg-orange-100 text-orange-600 ring-1 ring-inset ring-orange-200 dark:bg-orange-500/20 dark:text-orange-400 dark:ring-orange-500/30">1h</span>
                  <span v-if="row.cache_ttl_overridden" :title="t('usage.cacheTtlOverriddenHint')" class="inline-flex items-center rounded px-1 py-px text-[10px] font-medium leading-tight bg-rose-100 text-rose-600 ring-1 ring-inset ring-rose-200 dark:bg-rose-500/20 dark:text-rose-400 dark:ring-rose-500/30 cursor-help">R</span>
                </div>
              </div>
              <div v-if="hasImageOutputTokens(row)" class="flex items-center gap-2">
                <div class="inline-flex items-center gap-1">
                  <svg class="h-3.5 w-3.5 text-pink-500" fill="none" stroke="currentColor" viewBox="0 0 24 24"><path stroke-linecap="round" stroke-linejoin="round" stroke-width="2" d="M4 16l4.586-4.586a2 2 0 012.828 0L16 16m-2-2l1.586-1.586a2 2 0 012.828 0L20 14m-6-6h.01M6 20h12a2 2 0 002-2V6a2 2 0 00-2-2H6a2 2 0 00-2 2v12a2 2 0 002 2z" /></svg>
                  <span class="font-medium text-pink-600 dark:text-pink-400">{{ row.image_output_tokens.toLocaleString() }}</span>
                </div>
              </div>
            </div>
            <!-- Token Detail Tooltip -->
            <div
              class="group relative"
              @mouseenter="showTokenTooltip($event, row)"
              @mouseleave="hideTokenTooltip"
            >
              <div class="flex h-4 w-4 cursor-help items-center justify-center rounded-full bg-gray-100 transition-colors group-hover:bg-blue-100 dark:bg-dark-700 dark:group-hover:bg-blue-900/50">
                <Icon name="infoCircle" size="xs" class="text-gray-400 group-hover:text-blue-500 dark:text-gray-500 dark:group-hover:text-blue-400" />
              </div>
            </div>
          </div>
        </template>

        <template #cell-cache_hit="{ row }">
          <div v-if="row.cache_hit_rate != null" class="text-sm">
            <div class="flex items-center gap-1.5">
              <span class="font-medium tabular-nums text-sky-600 dark:text-sky-400">{{ formatCacheTokens(row.cache_read_tokens) }}</span>
              <span class="inline-flex items-center rounded px-1.5 py-0.5 text-[11px] font-semibold tabular-nums bg-emerald-100 text-emerald-700 dark:bg-emerald-500/20 dark:text-emerald-400">
                {{ row.cache_hit_rate.toFixed(1) }}%
              </span>
            </div>
            <div v-if="row.cache_saved_cost != null" class="mt-0.5 text-[11px] tabular-nums text-emerald-600 dark:text-emerald-400">
              {{ t('usage.cacheSaved') }} {{ formatPricingAmount(row.cache_saved_cost, row.pricing_currency, 4) }}
            </div>
          </div>
          <span v-else class="text-sm text-gray-400 dark:text-gray-500">-</span>
        </template>

        <template #cell-cost="{ row }">
          <div class="text-sm">
            <div class="flex items-center gap-1.5">
              <span class="font-medium text-green-600 dark:text-green-400">{{ row.actual_cost?.toFixed(6) || '0.000000' }}</span>
              <!-- Cost Detail Tooltip -->
              <div
                class="group relative"
                @mouseenter="showTooltip($event, row)"
                @mouseleave="hideTooltip"
              >
                <div class="flex h-4 w-4 cursor-help items-center justify-center rounded-full bg-gray-100 transition-colors group-hover:bg-blue-100 dark:bg-dark-700 dark:group-hover:bg-blue-900/50">
                  <Icon name="infoCircle" size="xs" class="text-gray-400 group-hover:text-blue-500 dark:text-gray-500 dark:group-hover:text-blue-400" />
                </div>
              </div>
            </div>
            <div v-if="showAccountBilling && row.account_rate_multiplier != null" class="mt-0.5 text-[11px] text-orange-500 dark:text-orange-400">
              A {{ accountBilled(row).toFixed(6) }}
            </div>
          </div>
        </template>

        <template #cell-latency="{ row }">
          <button
            type="button"
            class="flex min-w-[9.5rem] items-center rounded-md text-left transition-colors hover:bg-blue-50 dark:hover:bg-blue-900/20"
            :title="t('usage.timingDetail.open')"
            @click="emit('timingClick', row)"
          >
            <!-- 三行竖排 + 左侧分段色条：上段首字等级、下段总耗时等级 -->
            <div class="flex min-w-0 items-stretch gap-2">
              <span class="flex w-0.5 shrink-0 flex-col gap-px" aria-hidden="true">
                <span class="flex-1 rounded-t-full" :class="getLatencyBarClass(row.first_token_ms, 'first_token')"></span>
                <span class="flex-1 rounded-b-full" :class="getLatencyBarClass(row.duration_ms, 'duration')"></span>
              </span>
              <div class="grid min-w-0 gap-0.5 text-sm tabular-nums">
                <div class="flex items-baseline gap-2">
                  <span class="whitespace-nowrap text-xs text-gray-400 dark:text-gray-500">{{ t('usage.latencyFirstToken') }}</span>
                  <span class="font-semibold" :class="getLatencyTextClass(row.first_token_ms, 'first_token')">
                    {{ formatDuration(row.first_token_ms) }}
                  </span>
                </div>
                <div class="flex items-baseline gap-2">
                  <span class="whitespace-nowrap text-xs text-gray-400 dark:text-gray-500">{{ t('usage.latencyTotal') }}</span>
                  <span class="font-semibold" :class="getLatencyTextClass(row.duration_ms, 'duration')">
                    {{ formatDuration(row.duration_ms) }}
                  </span>
                </div>
                <div class="flex items-baseline gap-2">
                  <span class="whitespace-nowrap text-xs text-gray-400 dark:text-gray-500">{{ t('usage.outputRateShort') }}</span>
                  <span class="font-semibold" :class="getOutputRateTextClass(row)" :title="t('usage.outputRateHint')">
                    {{ formatOutputRate(row) }}
                  </span>
                </div>
              </div>
            </div>
          </button>
        </template>

        <template #cell-created_at="{ value }">
          <span class="text-sm text-gray-600 dark:text-gray-400">{{ formatDateTime(value) }}</span>
        </template>

        <template #cell-user_agent="{ row }">
          <span v-if="row.user_agent" class="text-sm text-gray-600 dark:text-gray-400 block max-w-[320px] truncate" :title="row.user_agent">{{ formatUserAgent(row.user_agent) }}</span>
          <span v-else class="text-sm text-gray-400 dark:text-gray-500">-</span>
        </template>

        <template #cell-request_id="{ row }">
          <button
            v-if="row.request_id"
            type="button"
            class="block max-w-[180px] truncate font-mono text-xs text-primary-600 dark:text-primary-400"
            :title="row.request_id"
            @click="copyToClipboard(row.request_id)"
          >
            {{ row.request_id }}
          </button>
          <span v-else class="text-sm text-gray-400 dark:text-gray-500">-</span>
        </template>

        <template #cell-ip_address="{ row }">
          <div v-if="row.ip_address">
            <span class="text-sm font-mono text-gray-600 dark:text-gray-400">{{ row.ip_address }}</span>
            <IpGeoCell :ip="row.ip_address" />
          </div>
          <span v-else class="text-sm text-gray-400 dark:text-gray-500">-</span>
        </template>

        <template #empty><EmptyState :message="t('usage.noRecords')" /></template>
      </DataTable>
    </div>
  </div>

  <!-- Token Tooltip Portal -->
  <Teleport to="body">
    <div
      v-if="tokenTooltipVisible"
      class="fixed z-[9999] pointer-events-none -translate-y-1/2"
      :style="{
        left: tokenTooltipPosition.x + 'px',
        top: tokenTooltipPosition.y + 'px'
      }"
    >
      <div class="whitespace-nowrap rounded-lg border border-gray-700 bg-gray-900 px-3 py-2.5 text-xs text-white shadow-lg dark:border-dark-600 dark:bg-dark-800">
        <div class="space-y-1.5">
          <div>
            <div class="text-xs font-semibold text-gray-300 mb-1">{{ t('usage.tokenDetails') }}</div>
            <div v-if="tokenTooltipData && tokenTooltipData.input_tokens > 0" class="flex items-center justify-between gap-4">
              <span class="text-gray-400">{{ t('admin.usage.inputTokens') }}</span>
              <span class="font-medium text-white">{{ tokenTooltipData.input_tokens.toLocaleString() }}</span>
            </div>
            <div v-if="tokenTooltipData && tokenTooltipData.output_tokens > 0 && !hasImageOutputTokens(tokenTooltipData)" class="flex items-center justify-between gap-4">
              <span class="text-gray-400">{{ t('admin.usage.outputTokens') }}</span>
              <span class="font-medium text-white">{{ tokenTooltipData.output_tokens.toLocaleString() }}</span>
            </div>
            <div v-if="tokenTooltipData && hasImageOutputTokens(tokenTooltipData) && textOutputTokens(tokenTooltipData) > 0" class="flex items-center justify-between gap-4">
              <span class="text-gray-400">{{ t('admin.usage.outputTokens') }}</span>
              <span class="font-medium text-white">{{ textOutputTokens(tokenTooltipData).toLocaleString() }}</span>
            </div>
            <div v-if="tokenTooltipData && hasImageOutputTokens(tokenTooltipData)" class="flex items-center justify-between gap-4">
              <span class="text-gray-400">{{ t('usage.imageOutputTokens') }}</span>
              <span class="font-medium text-pink-300">{{ tokenTooltipData.image_output_tokens.toLocaleString() }}</span>
            </div>
            <div v-if="tokenTooltipData && tokenTooltipData.cache_creation_tokens > 0">
              <!-- 有 5m/1h 明细时，展开显示 -->
              <template v-if="tokenTooltipData.cache_creation_5m_tokens > 0 || tokenTooltipData.cache_creation_1h_tokens > 0">
                <div v-if="tokenTooltipData.cache_creation_5m_tokens > 0" class="flex items-center justify-between gap-4">
                  <span class="text-gray-400 flex items-center gap-1.5">
                    {{ t('admin.usage.cacheCreation5mTokens') }}
                    <span class="inline-flex items-center rounded px-1 py-px text-[10px] font-medium leading-tight bg-amber-500/20 text-amber-400 ring-1 ring-inset ring-amber-500/30">5m</span>
                  </span>
                  <span class="font-medium text-white">{{ tokenTooltipData.cache_creation_5m_tokens.toLocaleString() }}</span>
                </div>
                <div v-if="tokenTooltipData.cache_creation_1h_tokens > 0" class="flex items-center justify-between gap-4">
                  <span class="text-gray-400 flex items-center gap-1.5">
                    {{ t('admin.usage.cacheCreation1hTokens') }}
                    <span class="inline-flex items-center rounded px-1 py-px text-[10px] font-medium leading-tight bg-orange-500/20 text-orange-400 ring-1 ring-inset ring-orange-500/30">1h</span>
                  </span>
                  <span class="font-medium text-white">{{ tokenTooltipData.cache_creation_1h_tokens.toLocaleString() }}</span>
                </div>
              </template>
              <!-- 无明细时，只显示聚合值 -->
              <div v-else class="flex items-center justify-between gap-4">
                <span class="text-gray-400">{{ t('admin.usage.cacheCreationTokens') }}</span>
                <span class="font-medium text-white">{{ tokenTooltipData.cache_creation_tokens.toLocaleString() }}</span>
              </div>
            </div>
            <div v-if="tokenTooltipData && tokenTooltipData.cache_ttl_overridden" class="flex items-center justify-between gap-4">
              <span class="text-gray-400 flex items-center gap-1.5">
                {{ t('usage.cacheTtlOverriddenLabel') }}
                <span class="inline-flex items-center rounded px-1 py-px text-[10px] font-medium leading-tight bg-rose-500/20 text-rose-400 ring-1 ring-inset ring-rose-500/30">R-{{ tokenTooltipData.cache_creation_1h_tokens > 0 ? '5m' : '1H' }}</span>
              </span>
              <span class="font-medium text-rose-400">{{ tokenTooltipData.cache_creation_1h_tokens > 0 ? t('usage.cacheTtlOverridden1h') : t('usage.cacheTtlOverridden5m') }}</span>
            </div>
            <div v-if="tokenTooltipData && tokenTooltipData.cache_read_tokens > 0" class="flex items-center justify-between gap-4">
              <span class="text-gray-400">{{ t('admin.usage.cacheReadTokens') }}</span>
              <span class="font-medium text-white">{{ tokenTooltipData.cache_read_tokens.toLocaleString() }}</span>
            </div>
          </div>
          <div class="flex items-center justify-between gap-6 border-t border-gray-700 pt-1.5">
            <span class="text-gray-400">{{ t('usage.totalTokens') }}</span>
            <span class="font-semibold text-blue-400">{{ ((tokenTooltipData?.input_tokens || 0) + (tokenTooltipData?.output_tokens || 0) + (tokenTooltipData?.cache_creation_tokens || 0) + (tokenTooltipData?.cache_read_tokens || 0)).toLocaleString() }}</span>
          </div>
        </div>
        <div class="absolute right-full top-1/2 h-0 w-0 -translate-y-1/2 border-b-[6px] border-r-[6px] border-t-[6px] border-b-transparent border-r-gray-900 border-t-transparent dark:border-r-gray-800"></div>
      </div>
    </div>
  </Teleport>

  <!-- Cost Tooltip Portal -->
  <Teleport to="body">
    <div
      v-if="tooltipVisible"
      class="fixed z-[9999] pointer-events-none -translate-y-1/2"
      :style="{
        left: tooltipPosition.x + 'px',
        top: tooltipPosition.y + 'px'
      }"
    >
      <div class="whitespace-nowrap rounded-lg border border-gray-700 bg-gray-900 px-3 py-2.5 text-xs text-white shadow-lg dark:border-dark-600 dark:bg-dark-800">
        <div class="space-y-1.5">
          <!-- Cost Breakdown -->
          <div class="mb-2 border-b border-gray-700 pb-1.5">
            <div class="text-xs font-semibold text-gray-300 mb-1">{{ t('usage.costDetails') }}</div>
            <div v-if="tooltipData && tooltipData.input_cost > 0" class="flex items-center justify-between gap-4">
              <span class="text-gray-400">{{ t('admin.usage.inputCost') }}</span>
              <span class="font-medium text-white">{{ formatPricingAmount(tooltipData.input_cost, tooltipData.pricing_currency) }}</span>
            </div>
            <div v-if="tooltipData && tooltipData.output_cost > 0" class="flex items-center justify-between gap-4">
              <span class="text-gray-400">{{ t('admin.usage.outputCost') }}</span>
              <span class="font-medium text-white">{{ formatPricingAmount(tooltipData.output_cost, tooltipData.pricing_currency) }}</span>
            </div>
            <div v-if="tooltipData && hasImageOutputCost(tooltipData)" class="flex items-center justify-between gap-4">
              <span class="text-gray-400">{{ t('usage.imageOutputCost') }}</span>
              <span class="font-medium text-pink-300">{{ formatPricingAmount(tooltipData.image_output_cost, tooltipData.pricing_currency) }}</span>
            </div>
            <!-- Token billing: show unit prices per 1M tokens -->
            <template v-if="tooltipData && !isImageUsage(tooltipData) && (!tooltipData.billing_mode || tooltipData.billing_mode === BILLING_MODE_TOKEN)">
              <div v-if="tooltipData && tooltipData.input_tokens > 0" class="flex items-center justify-between gap-4">
                <span class="text-gray-400">{{ t('usage.inputTokenPrice') }}</span>
                <span class="font-medium text-sky-300">{{ formatTokenPricePerMillion(tooltipData.input_cost, tooltipData.input_tokens, { currency: tooltipData.pricing_currency }) }} {{ t('usage.perMillionTokens') }}</span>
              </div>
              <div v-if="tooltipData && tooltipData.output_cost > 0 && textOutputTokens(tooltipData) > 0" class="flex items-center justify-between gap-4">
                <span class="text-gray-400">{{ t('usage.outputTokenPrice') }}</span>
                <span class="font-medium text-violet-300">{{ formatTokenPricePerMillion(tooltipData.output_cost, textOutputTokens(tooltipData), { currency: tooltipData.pricing_currency }) }} {{ t('usage.perMillionTokens') }}</span>
              </div>
              <div v-if="tooltipData && hasImageOutputTokens(tooltipData)" class="flex items-center justify-between gap-4">
                <span class="text-gray-400">{{ t('usage.imageOutputTokenPrice') }}</span>
                <span class="font-medium text-pink-300">{{ formatTokenPricePerMillion(tooltipData.image_output_cost ?? 0, tooltipData.image_output_tokens, { currency: tooltipData.pricing_currency }) }} {{ t('usage.perMillionTokens') }}</span>
              </div>
              <div v-if="isLunaUsageModel(tooltipData)" class="mt-1.5">
                <span class="inline-flex items-center rounded px-1.5 py-0.5 text-[10px] font-medium leading-tight bg-amber-500/20 text-amber-300 ring-1 ring-inset ring-amber-500/30">
                  {{ t('usage.lunaPriceAdjustedNote') }}
                </span>
              </div>
            </template>
            <template v-else-if="tooltipData && isImageUsage(tooltipData)">
              <div class="flex items-center justify-between gap-4">
                <span class="text-gray-400">{{ t('usage.imageCount') }}</span>
                <span class="font-medium text-white">{{ tooltipData.image_count }}{{ t('usage.imageUnit') }}</span>
              </div>
              <div class="flex items-center justify-between gap-4">
                <span class="text-gray-400">{{ t('usage.imageBillingSize') }}</span>
                <span class="font-medium text-white">{{ formatImageBillingSize(tooltipData, t) }}</span>
              </div>
              <div class="flex items-center justify-between gap-4">
                <span class="text-gray-400">{{ t('usage.imageSizeSource') }}</span>
                <span class="font-medium text-white">{{ formatImageSizeSource(tooltipData, t) }}</span>
              </div>
              <div class="flex items-center justify-between gap-4">
                <span class="text-gray-400">{{ t('usage.imageInputSize') }}</span>
                <span class="font-medium text-white">{{ formatImageInputSize(tooltipData, t) }}</span>
              </div>
              <div class="flex items-center justify-between gap-4">
                <span class="text-gray-400">{{ t('usage.imageOutputSize') }}</span>
                <span class="font-medium text-white">{{ formatImageOutputSize(tooltipData, t) }}</span>
              </div>
              <div v-if="formatImageSizeBreakdown(tooltipData)" class="flex items-center justify-between gap-4">
                <span class="text-gray-400">{{ t('usage.imageSizeBreakdown') }}</span>
                <span class="font-medium text-white">{{ formatImageSizeBreakdown(tooltipData) }}</span>
              </div>
              <div class="flex items-center justify-between gap-4">
                <span class="text-gray-400">{{ t('usage.imageUnitPrice') }}</span>
                <span class="font-medium text-sky-300">{{ formatPricingAmount(imageUnitPrice(tooltipData), tooltipData.pricing_currency) }}</span>
              </div>
              <div class="flex items-center justify-between gap-4">
                <span class="text-gray-400">{{ t('usage.imageTotalPrice') }}</span>
                <span class="font-medium text-white">{{ formatPricingAmount(tooltipData.total_cost, tooltipData.pricing_currency) }}</span>
              </div>
            </template>
            <div v-else class="flex items-center justify-between gap-4">
              <span class="text-gray-400">{{ t('usage.unitPrice') }}</span>
              <span class="font-medium text-sky-300">{{ formatPricingAmount(tooltipData?.total_cost, tooltipData?.pricing_currency) }}</span>
            </div>
            <div v-if="tooltipData && tooltipData.cache_creation_cost > 0" class="flex items-center justify-between gap-4">
              <span class="text-gray-400">{{ t('admin.usage.cacheCreationCost') }}</span>
              <span class="font-medium text-white">{{ formatPricingAmount(tooltipData.cache_creation_cost, tooltipData.pricing_currency) }}</span>
            </div>
            <div v-if="tooltipData && tooltipData.cache_read_cost > 0" class="flex items-center justify-between gap-4">
              <span class="text-gray-400">{{ t('admin.usage.cacheReadCost') }}</span>
              <span class="font-medium text-white">{{ formatPricingAmount(tooltipData.cache_read_cost, tooltipData.pricing_currency) }}</span>
            </div>
          </div>
          <!-- Rate and Summary -->
          <div class="flex items-center justify-between gap-6">
            <span class="text-gray-400">{{ t('usage.serviceTier') }}</span>
            <span
              class="inline-flex items-center gap-1 font-semibold"
              :class="isFastServiceTier(tooltipData?.service_tier) ? 'text-yellow-300' : 'text-cyan-300'"
            >
              <Icon
                v-if="isFastServiceTier(tooltipData?.service_tier)"
                name="bolt"
                size="xs"
                class="usage-fast-bolt text-yellow-400"
                :stroke-width="2.5"
              />
              {{ getUsageServiceTierLabel(tooltipData?.service_tier, t) }}
            </span>
          </div>
          <div class="flex items-center justify-between gap-6">
            <span class="text-gray-400">{{ t('usage.rate') }}</span>
            <span class="font-semibold text-blue-400">{{ formatMultiplier(tooltipData?.rate_multiplier || 1) }}x</span>
          </div>
          <div class="flex items-center justify-between gap-6">
            <span class="text-gray-400">{{ t('usage.original') }}</span>
            <span class="font-medium text-white">{{ formatPricingAmount(tooltipData?.total_cost, tooltipData?.pricing_currency) }}</span>
          </div>
          <div class="flex items-center justify-between gap-6">
            <span class="text-gray-400">{{ t('usage.userBilled') }}</span>
            <span class="font-semibold text-green-400">{{ tooltipData?.actual_cost?.toFixed(6) || '0.000000' }}</span>
          </div>
          <!-- Account billing (separated from user billing) -->
          <template v-if="showAccountBilling">
            <div class="flex items-center justify-between gap-6 border-t border-gray-700 pt-1.5">
              <span class="text-gray-400">{{ t('usage.accountMultiplier') }}</span>
              <span class="font-semibold text-blue-400">{{ formatMultiplier(tooltipData?.account_rate_multiplier ?? 1) }}x</span>
            </div>
            <div class="flex items-center justify-between gap-6">
              <span class="text-gray-400">{{ t('usage.accountBilled') }}</span>
              <span class="font-semibold text-green-400">
                {{ accountBilled({
                  total_cost: tooltipData?.total_cost,
                  account_stats_cost: tooltipData?.account_stats_cost,
                  account_rate_multiplier: tooltipData?.account_rate_multiplier,
                  purchase_cost: tooltipData?.purchase_cost,
                  purchase_currency: tooltipData?.purchase_currency,
                  pricing_currency: tooltipData?.pricing_currency,
                  purchase_fx_rate: tooltipData?.purchase_fx_rate,
                }).toFixed(6) }}
              </span>
            </div>
          </template>
        </div>
        <div class="absolute right-full top-1/2 h-0 w-0 -translate-y-1/2 border-b-[6px] border-r-[6px] border-t-[6px] border-b-transparent border-r-gray-900 border-t-transparent dark:border-r-gray-800"></div>
      </div>
    </div>
  </Teleport>
</template>

<script setup lang="ts">
import { computed, onMounted, onUnmounted, ref } from 'vue'
import { useI18n } from 'vue-i18n'
import { formatDateTime, formatReasoningEffort } from '@/utils/format'
import { formatCacheTokens, formatMultiplier } from '@/utils/formatters'
import { formatPricingAmount, formatTokenPricePerMillion, resolveAccountCost } from '@/utils/usagePricing'
import { getUsageServiceTierLabel } from '@/utils/usageServiceTier'
import { isUsageWSHTTPBridgeReplay, resolveUsageRequestType } from '@/utils/usageRequestType'
import {
  BILLING_MODE_TOKEN,
  getBillingModeLabel,
  getBillingModeBadgeClass,
  isImageUsage,
  getDisplayBillingMode,
  imageUnitPrice,
} from '@/utils/billingMode'
import {
  formatImageBillingSize,
  formatImageInputSize,
  formatImageOutputSize,
  formatImageSizeBreakdown,
  formatImageSizeSource,
  hasImageOutputTokens,
  textOutputTokens,
  hasImageOutputCost,
} from '@/utils/imageUsage'

/** Compute the account-billed cost for display; prefer P0 purchase cost snapshot with legacy fallback. */
function accountBilled(row: {
  total_cost?: number | null
  account_stats_cost?: number | null
  account_rate_multiplier?: number | null
  purchase_cost?: number | null
  purchase_currency?: string | null
  pricing_currency?: string | null
  purchase_fx_rate?: number | null
}): number {
  return resolveAccountCost(row)
}

function isLunaUsageModel(row: {
  model?: string | null
  requested_model?: string | null
  upstream_model?: string | null
} | null | undefined): boolean {
  if (!row) return false
  const parts = [row.model, row.requested_model, row.upstream_model]
  return parts.some((name) => typeof name === 'string' && name.toLowerCase().includes('luna'))
}


import DataTable from '@/components/common/DataTable.vue'
import EmptyState from '@/ui/EmptyState.vue'
import IpGeoCell from '@/components/common/IpGeoCell.vue'
import Icon from '@/components/icons/Icon.vue'
import { fetchBatch, getEntry } from '@/utils/ipGeoLookup'
import { useClipboard } from '@/composables/useClipboard'
import type { AdminUsageLog } from '@/types'
import type { Column } from '@/components/common/types'

interface Props {
  data: AdminUsageLog[]
  loading?: boolean
  columns: Column[]
  serverSideSort?: boolean
  defaultSortKey?: string
  defaultSortOrder?: 'asc' | 'desc'
  showAccountBilling?: boolean
  showUpstreamEndpoint?: boolean
}

const props = withDefaults(defineProps<Props>(), {
  loading: false,
  serverSideSort: false,
  defaultSortKey: '',
  defaultSortOrder: 'asc',
  showAccountBilling: true,
  showUpstreamEndpoint: true
})
const emit = defineEmits<{
  userClick: [userID: number, email?: string]
  timingClick: [row: AdminUsageLog]
  sort: [key: string, order: 'asc' | 'desc']
  ipGeoBatchFailed: []
}>()
const { t } = useI18n()
const { copyToClipboard } = useClipboard()
const showAccountBilling = props.showAccountBilling
const showUpstreamEndpoint = props.showUpstreamEndpoint
const ipGeoBatchLoading = ref(false)

const desktopViewportQuery = '(min-width: 768px)'
const isDesktopViewport = ref(
  typeof window === 'undefined' ? true : window.matchMedia(desktopViewportQuery).matches
)
let desktopMediaQuery: MediaQueryList | null = null
const handleDesktopViewportChange = (event: MediaQueryListEvent) => {
  isDesktopViewport.value = event.matches
}
onMounted(() => {
  if (typeof window === 'undefined') return
  desktopMediaQuery = window.matchMedia(desktopViewportQuery)
  isDesktopViewport.value = desktopMediaQuery.matches
  desktopMediaQuery.addEventListener('change', handleDesktopViewportChange)
})
onUnmounted(() => {
  desktopMediaQuery?.removeEventListener('change', handleDesktopViewportChange)
  desktopMediaQuery = null
})

const showIpGeoToolbar = computed(() => props.columns.some((col) => col.key === 'ip_address'))
const visibleColumnKeys = computed(() => new Set(props.columns.map((col) => col.key)))
const isColumnVisible = (key: string) => visibleColumnKeys.value.has(key)
const hasMobileMeta = (row: AdminUsageLog) => {
  return (
    isColumnVisible('user') ||
    isColumnVisible('account') ||
    isColumnVisible('reasoning_effort') ||
    isColumnVisible('endpoint') ||
		(isColumnVisible('request_id') && Boolean(row.request_id)) ||
    (isColumnVisible('ip_address') && Boolean(row.ip_address)) ||
    (isColumnVisible('user_agent') && Boolean(row.user_agent))
  )
}

const currentPageIps = computed(() =>
  Array.from(new Set(props.data.map((row) => row.ip_address).filter((ip): ip is string => Boolean(ip))))
)

const pendingIpCount = computed(() => {
  if (!showIpGeoToolbar.value) return 0
  return currentPageIps.value.filter((ip) => {
    const status = getEntry(ip).status
    return status === 'idle' || status === 'error'
  }).length
})

const handleBatchFetchIpGeo = async () => {
  ipGeoBatchLoading.value = true
  try {
    const ok = await fetchBatch(currentPageIps.value)
    if (!ok) emit('ipGeoBatchFailed')
  } finally {
    ipGeoBatchLoading.value = false
  }
}

// Tooltip state - cost
const tooltipVisible = ref(false)
const tooltipPosition = ref({ x: 0, y: 0 })
const tooltipData = ref<AdminUsageLog | null>(null)

// Tooltip state - token
const tokenTooltipVisible = ref(false)
const tokenTooltipPosition = ref({ x: 0, y: 0 })
const tokenTooltipData = ref<AdminUsageLog | null>(null)

const getRequestTypeLabel = (row: AdminUsageLog): string => {
  if (isUsageWSHTTPBridgeReplay(row)) return t('usage.wsBridgeReplay')
  const requestType = resolveUsageRequestType(row)
  if (requestType === 'cyber') return t('usage.cyber')
  if (requestType === 'compact') return t('usage.compact')
  if (requestType === 'ws_v2') return t('usage.ws')
  if (requestType === 'stream') return t('usage.stream')
  if (requestType === 'sync') return t('usage.sync')
  return t('usage.unknown')
}

const getRequestTypeBadgeClass = (row: AdminUsageLog): string => {
  if (isUsageWSHTTPBridgeReplay(row)) return 'bg-fuchsia-100 text-fuchsia-800 dark:bg-fuchsia-900 dark:text-fuchsia-200'
  const requestType = resolveUsageRequestType(row)
  if (requestType === 'cyber') return 'bg-red-100 text-red-800 dark:bg-red-900 dark:text-red-200'
  if (requestType === 'compact') return 'bg-emerald-100 text-emerald-800 dark:bg-emerald-900 dark:text-emerald-200'
  if (requestType === 'ws_v2') return 'bg-violet-100 text-violet-800 dark:bg-violet-900 dark:text-violet-200'
  if (requestType === 'stream') return 'bg-blue-100 text-blue-800 dark:bg-blue-900 dark:text-blue-200'
  if (requestType === 'sync') return 'bg-gray-100 text-gray-800 dark:bg-dark-700 dark:text-gray-200'
  return 'bg-amber-100 text-amber-800 dark:bg-amber-900 dark:text-amber-200'
}


const isFastServiceTier = (serviceTier: string | null | undefined): boolean => {
  const tier = serviceTier?.trim().toLowerCase()
  return tier === 'fast' || tier === 'priority'
}


const formatUserAgent = (ua: string): string => {
  return ua
}

const formatDuration = (ms: number | null | undefined): string => {
  if (ms == null) return '-'
  if (ms < 1000) return `${ms}ms`
  if (ms >= 60_000) {
    const minutes = Math.floor(ms / 60_000)
    const seconds = Math.floor((ms % 60_000) / 1000)
    return `${minutes}m ${seconds}s`
  }
  return `${(ms / 1000).toFixed(2)}s`
}

/** (output_tokens - 1) / (duration_ms - first_token_ms) → tok/s；首个 token 在首字时刻产生，之后每个 token 对应一个解码间隔；忽略连接/首字等待，仅按生成阶段时长 */
const calcOutputRate = (row: AdminUsageLog): number | null => {
  if (isImageUsage(row)) return null
  const durationMs = row.duration_ms
  const firstTokenMs = row.first_token_ms
  const outputTokens = row.output_tokens
  if (
    durationMs == null ||
    durationMs <= 0 ||
    firstTokenMs == null ||
    firstTokenMs < 0 ||
    outputTokens == null ||
    outputTokens <= 1
  ) {
    return null
  }
  // 生成时长 = 总耗时 - 首字延迟（连接/排队/预填充等待）；解码间隔数 = output_tokens - 1
  const generationMs = durationMs - firstTokenMs
  if (generationMs <= 0) return null
  return ((outputTokens - 1) * 1000) / generationMs
}

const formatOutputRate = (row: AdminUsageLog): string => {
  const rate = calcOutputRate(row)
  if (rate == null) return '-'
  if (rate >= 100) return `${Math.round(rate)} tok/s`
  if (rate >= 10) return `${rate.toFixed(1)} tok/s`
  return `${rate.toFixed(2)} tok/s`
}

const getOutputRateTextClass = (row: AdminUsageLog): string => {
  const rate = calcOutputRate(row)
  if (rate == null) return 'text-gray-400 dark:text-gray-500'
  // 仅作可读性着色：越高越绿（不代表 SLA）
  if (rate >= 40) return 'text-emerald-600 dark:text-emerald-400'
  if (rate >= 15) return 'text-amber-600 dark:text-amber-400'
  return 'text-rose-600 dark:text-rose-400'
}

type LatencyMetric = 'first_token' | 'duration'
type LatencyTone = 'good' | 'warning' | 'slow' | 'missing'

const getLatencyTone = (ms: number | null | undefined, metric: LatencyMetric): LatencyTone => {
  if (ms == null) return 'missing'
  const warningThreshold = metric === 'first_token' ? 10_000 : 60_000
  const slowThreshold = metric === 'first_token' ? 20_000 : 180_000
  if (ms < warningThreshold) return 'good'
  if (ms < slowThreshold) return 'warning'
  return 'slow'
}

const getLatencyBarClass = (ms: number | null | undefined, metric: LatencyMetric): string => {
  const tone = getLatencyTone(ms, metric)
  if (tone === 'good') return 'bg-emerald-500'
  if (tone === 'warning') return 'bg-amber-400'
  if (tone === 'slow') return 'bg-rose-500'
  return 'bg-gray-300 dark:bg-gray-600'
}

const getLatencyTextClass = (ms: number | null | undefined, metric: LatencyMetric): string => {
  const tone = getLatencyTone(ms, metric)
  if (tone === 'good') return 'text-emerald-600 dark:text-emerald-400'
  if (tone === 'warning') return 'text-amber-600 dark:text-amber-400'
  if (tone === 'slow') return 'text-rose-600 dark:text-rose-400'
  return 'text-gray-400 dark:text-gray-500'
}

// Cost tooltip functions
const showTooltip = (event: MouseEvent, row: AdminUsageLog) => {
  const target = event.currentTarget as HTMLElement
  const rect = target.getBoundingClientRect()
  tooltipData.value = row
  tooltipPosition.value.x = rect.right + 8
  tooltipPosition.value.y = rect.top + rect.height / 2
  tooltipVisible.value = true
}

const hideTooltip = () => {
  tooltipVisible.value = false
  tooltipData.value = null
}

// Token tooltip functions
const showTokenTooltip = (event: MouseEvent, row: AdminUsageLog) => {
  const target = event.currentTarget as HTMLElement
  const rect = target.getBoundingClientRect()
  tokenTooltipData.value = row
  tokenTooltipPosition.value.x = rect.right + 8
  tokenTooltipPosition.value.y = rect.top + rect.height / 2
  tokenTooltipVisible.value = true
}

const hideTokenTooltip = () => {
  tokenTooltipVisible.value = false
  tokenTooltipData.value = null
}
</script>

<style scoped>
.usage-fast-bolt {
  color: #eab308;
}
</style>
