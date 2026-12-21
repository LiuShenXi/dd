<template>
  <p v-if="loading" class="text-xs text-gray-500">{{ t('common.loading') }}</p>
  <div v-else-if="failed" class="text-xs text-red-600 dark:text-red-400">
    {{ t('admin.carpool.loadFailed') }}
    <button type="button" class="ml-2 underline" @click="load">{{ t('carpool.retry') }}</button>
  </div>
  <p v-else-if="!cycles.length" class="text-xs text-gray-500">{{ t('admin.carpool.empty') }}</p>
  <div v-else class="grid gap-2 sm:grid-cols-2 lg:grid-cols-3 xl:grid-cols-4 2xl:grid-cols-5">
    <div
      v-for="cycle in cycles" :key="cycle.id" data-testid="carpool-term-cycle"
      class="rounded border border-gray-200 bg-white p-3 dark:border-dark-700 dark:bg-dark-800"
    >
      <div class="flex justify-between">
        <span class="font-medium">{{ t('admin.carpool.columns.cycle') }} {{ cycle.cycle_no }}</span>
        <span class="text-xs text-gray-500 dark:text-dark-400">{{ t(`admin.carpool.status.${cycle.state}`) }}</span>
      </div>
      <dl class="mt-2 space-y-1">
        <div v-for="row in amounts(cycle)" :key="row.label" class="flex items-center justify-between gap-2">
          <dt class="text-xs text-gray-500 dark:text-dark-400">{{ t(`admin.carpool.cycleAmounts.${row.label}`) }}</dt>
          <dd class="font-mono text-sm">{{ row.value == null ? '—' : '$' + formatCarpoolAmount(row.value) }}</dd>
        </div>
      </dl>
      <p class="mt-1 text-[11px] text-gray-500 dark:text-dark-400">{{ formatDate(cycle.starts_at) }} - {{ formatDate(cycle.ends_at) }}</p>
    </div>
  </div>
</template>

<script setup lang="ts">
import { onMounted, ref } from 'vue'
import { useI18n } from 'vue-i18n'
import type { CarpoolAdminCycle, CarpoolListParams, CarpoolListResponse } from '@/types/carpool'
import { formatCarpoolAmount } from '@/utils/carpool'

const props = defineProps<{
  termId: number
  listCycles: (params: CarpoolListParams) => Promise<CarpoolListResponse<CarpoolAdminCycle>>
  formatDate: (value: string) => string
}>()
const { t } = useI18n()
const loading = ref(true)
const failed = ref(false)
const cycles = ref<CarpoolAdminCycle[]>([])

function amounts(cycle: CarpoolAdminCycle) {
  const used = { label: 'used', value: cycle.used_usd }
  switch (cycle.state) {
    case 'closed':
      // Closing clears spendable balances. Only expiry entries describe unused funds, excluding reset transfers.
      return [{ label: 'expired', value: cycle.expired_usd }, used]
    case 'closing':
      return [{ label: 'closing', value: cycle.available_usd }, used]
    case 'active':
      return [{ label: 'available', value: cycle.available_usd }, used]
    case 'scheduled':
    case 'missed':
      return [{ label: 'planned', value: cycle.base_quota_usd }]
  }
}

async function load() {
  loading.value = true
  failed.value = false
  try {
    cycles.value = (await props.listCycles({ page: 1, page_size: 100, term_id: props.termId })).items
  } catch {
    failed.value = true
  } finally {
    loading.value = false
  }
}

onMounted(load)
</script>
