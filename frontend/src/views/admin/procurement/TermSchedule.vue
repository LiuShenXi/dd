<template>
  <details class="sheet schedule" data-testid="schedule">
    <summary>
      {{ tr('schedule') }}
      <span v-for="(n, name) in breakdown" :key="name" class="tag">{{ name }} × {{ n }}</span>
      <span class="note">{{ tr('flow', { days, starts: sum('starts'), ends: sum('ends'), time: fmt(projection.personDays) }) }}</span>
    </summary>
    <div class="body">
      <div class="scroll">
        <table>
          <thead><tr>
            <th>{{ tr('tier') }}</th><th>{{ tr('pool') }}</th><th>{{ tr('active') }}</th>
            <th>{{ tr('starts') }}</th><th>{{ tr('ends') }}</th><th>{{ tr('time') }}</th>
            <th>{{ tr('priceTerm') }}</th><th>{{ tr('quota') }}</th><th>{{ tr('projected') }}</th><th>{{ tr('allocated') }}</th>
          </tr></thead>
          <tbody>
            <tr v-for="row in projection.rows" :key="[row.plan.plan_id, row.plan.group_id, row.plan.dual].join('-')">
              <th>{{ tier(row.plan) }}<small>{{ row.plan.name }} · #{{ row.plan.plan_id }}</small></th>
              <td>{{ groups?.find(g => g.id === row.plan.group_id)?.name ?? '—' }}</td>
              <td>{{ row.active }}</td><td>{{ row.starts }}</td><td>{{ row.ends }}</td>
              <td>{{ fmt(row.personDays) }}</td>
              <td>{{ money(row.plan.price_cny) }} / {{ tr('daysN', { n: row.plan.duration_days }) }}</td>
              <td>{{ fmt(row.plan.weekly_quota) }}</td>
              <td>{{ fmt(row.usage) }}</td><td>{{ money(row.revenue) }}</td>
            </tr>
          </tbody>
        </table>
      </div>
      <p class="note">{{ tr('scheduleNote') }}</p>
    </div>
  </details>
</template>
<script setup lang="ts">
import { computed } from 'vue'
import { useI18n } from 'vue-i18n'
import type { PoolPlan, ProcurementSnapshot } from '@/types/procurement'
import type { PoolProjection } from '@/utils/poolForecast'
import { fmt, money } from './format'
const props = defineProps<{ projection: PoolProjection; groups: ProcurementSnapshot['groups']; days: number }>()
const { t } = useI18n()
const tr = (key: string, params = {}) => t('procurement.' + key, params)
function tier(plan: PoolPlan) {
  const name = ['two_seat', 'three_seat', 'four_seat'].includes(plan.code) ? tr(plan.code) : plan.name
  return (plan.dual ? tr('dual') : '') + name
}
const breakdown = computed(() => {
  const counts: Record<string, number> = {}
  for (const { plan, active } of props.projection.rows) {
    const name = tier(plan)
    counts[name] = (counts[name] ?? 0) + active
  }
  return counts
})
const sum = (key: 'starts' | 'ends') => props.projection.rows.reduce((n, row) => n + row[key], 0)
</script>
