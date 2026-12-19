<template>
  <div class="card relative flex h-full flex-col overflow-hidden p-4">
    <div v-if="loading" class="absolute inset-0 z-10 flex items-center justify-center bg-white/50 backdrop-blur-sm dark:bg-dark-800/50">
      <LoadingSpinner size="md" />
    </div>
    <h3 class="mb-3 text-sm font-semibold text-gray-900 dark:text-white">{{ t('dashboard.modelDistribution') }}</h3>
    <div v-if="!models.length" class="flex min-h-24 flex-1 items-center justify-center text-sm text-gray-500 dark:text-gray-400">
      {{ t('dashboard.noDataAvailable') }}
    </div>
    <div v-else class="min-h-0 flex-1 overflow-y-auto">
        <table class="w-full text-xs">
          <thead>
            <tr class="text-gray-500 dark:text-gray-400">
              <th class="pb-2 text-left">{{ t('dashboard.model') }}</th>
              <th class="pb-2 text-right">{{ t('dashboard.requests') }}</th>
              <th class="pb-2 text-right">{{ t('dashboard.tokens') }}</th>
              <th class="pb-2 text-right">{{ t('dashboard.actual') }}</th>
              <th class="pb-2 text-right">{{ t('dashboard.standard') }}</th>
            </tr>
          </thead>
          <tbody>
            <tr v-for="model in models" :key="model.model" class="border-t border-gray-100 dark:border-dark-700">
              <td class="max-w-[120px] truncate py-1.5 font-medium text-gray-900 dark:text-white" :title="model.model">{{ model.model }}</td>
              <td class="py-1.5 text-right text-gray-600 dark:text-gray-400">{{ formatNumber(model.requests) }}</td>
              <td class="py-1.5 text-right text-gray-600 dark:text-gray-400">{{ formatTokens(model.total_tokens) }}</td>
              <td class="py-1.5 text-right text-green-600 dark:text-green-400">{{ formatCost(model.actual_cost) }}</td>
              <td class="py-1.5 text-right text-gray-400 dark:text-gray-500">{{ formatCost(model.cost) }}</td>
            </tr>
          </tbody>
        </table>
    </div>
  </div>
</template>

<script setup lang="ts">
import { useI18n } from 'vue-i18n'
import LoadingSpinner from '@/ui/LoadingSpinner.vue'
import type { ModelStat } from '@/types'
import { formatCostFixed as formatCost, formatNumberLocaleString as formatNumber, formatTokensK as formatTokens } from '@/utils/format'
defineProps<{ loading: boolean, models: ModelStat[] }>()
const { t } = useI18n()

</script>
