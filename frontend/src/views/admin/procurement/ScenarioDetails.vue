<template>
  <details class="sheet" @toggle="expanded = ($event.target as HTMLDetailsElement).open">
    <summary>{{ tr('risk') }}</summary>
    <div v-if="expanded" class="body">
      <p>{{ tr('cheapest', { a: result.cheapest.regular10, b: result.cheapest.regular20,
        cost: money(result.cheapest.cost), delta: money(p.cost - result.cheapest.cost) }) }}</p>
      <p class="note">{{ label('objective') }}</p>
      <div class="scroll">
        <table>
          <thead><tr><th>{{ tr('type') }}</th><th>{{ tr('plan') }}</th><th>{{ tr('goal') }}</th>
            <th>{{ tr('carry') }}</th><th>{{ tr('thousand') }}</th></tr></thead>
          <tbody>
            <tr v-for="item in alternatives" :key="item.key">
              <th>{{ tr(item.key) }}</th><td>{{ tr(item.use) }}</td><td>{{ item.n }}</td>
              <td>{{ money(item.cash) }}</td><td>{{ item.rate != null ? money(item.rate) : '—' }}</td>
            </tr>
          </tbody>
        </table>
      </div>
      <p class="note">{{ tr('plusDetail', { h: input.horizon, five: result.plus5hCount, volume: result.plusVolumeCount,
        total: result.plusCount, cap: input.plus5h, full: unlimited ? tr('unlimited') : Math.ceil((fullSlots ?? 2 * input.users) / input.concurrency) }) }}</p>
      <div class="section-head">
        <h3>{{ label('header', { h: input.horizon }) }}</h3>
      </div>
      <div class="scroll">
        <table data-testid="outage-scenarios">
          <thead><tr>
            <th v-for="key in ['scenario', 'failed', 'shortfall', 'slots', 'lost', 'cash']" :key="key">{{ label(key) }}</th>
          </tr></thead>
          <tbody>
            <tr v-for="row in scenarios" :key="row.key">
              <th>{{ label(row.key, { more: pct(stress.surge - 1) }) }}</th>
              <template v-if="row.data?.windows">
                <td :class="{ caution: row.data.failedWindows }">{{ row.data.failedWindows }} / {{ row.data.windows }}</td>
                <td>{{ fmt(row.data.maxShortfall) }}</td>
                <td>{{ fmt(row.data.maxSlotGap) }}</td>
                <td>{{ row.data.maxLost }}</td>
                <td>{{ row.key === 'holdout' ? '—' : money(row.data.maxExtraCost) }}</td>
              </template>
              <td v-else colspan="5">{{ label(row.key === 'holdout' ? 'missing' : 'tooShort') }}</td>
            </tr>
          </tbody>
        </table>
      </div>
      <p class="note">{{ label('method') }}</p>
      <p v-if="stress.holdout" class="note">{{ label('history') }}</p>
      <template v-if="p.cheapGood">
        <div class="section-head"><h3>{{ label('shopping') }}</h3></div>
        <div class="scroll">
          <table data-testid="purchasing-scenarios">
            <thead><tr>
              <th>{{ label('terms') }}</th><th>{{ label('good') }}</th><th>{{ label('paid') }}</th>
              <th>{{ tr('carry') }}</th><th>{{ label('increase') }}</th>
            </tr></thead>
            <tbody>
              <tr>
                <th>{{ label('base') }}</th><td>{{ p.cheapGood }}</td><td>{{ p.cheapPaid }}</td><td>{{ money(p.cost) }}</td><td>—</td>
              </tr>
              <tr v-for="row in budgets" :key="row.title">
                <th>{{ row.title }}</th><td>{{ row.data.good }}</td><td>{{ row.data.paid }}</td>
                <td>{{ money(row.data.cost) }}</td><td>{{ money(row.data.delta) }}</td>
              </tr>
            </tbody>
          </table>
        </div>
      </template>
      <p v-else class="note">{{ label('stable') }}</p>
      <p class="note">{{ tr('burst', { day: p.maxDay, hour: p.maxHour, peak: p.cheapPeak, trials: p.cheapPeakP95,
        volume: fmt(result.demand), per: fmt(result.demand / input.users) }) }}</p>
      <p class="caution">{{ tr('limitations') }}</p>
    </div>
  </details>
</template>
<script setup lang="ts">
import { computed, ref } from 'vue'
import { useI18n } from 'vue-i18n'
import type { ProcurementInput } from '@/types/procurement'
import { stressProcurement, type ProcurementResult } from '@/utils/procurement'
import { fmt, money, pct } from './format'
const props = defineProps<{ input: ProcurementInput; result: ProcurementResult; fullSlots?: number; unlimited?: boolean }>()
const { t } = useI18n()
const tr = (key: string, params = {}) => t('procurement.' + key, params)
const label = (key: string, params = {}) => tr('stress.' + key, params)
const expanded = ref(false)
const p = computed(() => props.result.recommended)
const stress = computed(() => stressProcurement(props.input, p.value))
const scenarios = computed(() => [
  { key: 'single', data: stress.value },
  { key: 'repeated', data: stress.value.repeated },
  { key: 'spike', data: stress.value.spike },
  { key: 'holdout', data: stress.value.holdout }
])
const budgets = computed(() => [
  { title: label('screening', { rate: pct(stress.value.passRate) }), data: stress.value.screening },
  { title: label('shorter', { days: fmt(stress.value.cheapDays) }), data: stress.value.earlyLoss }
])
const alternatives = computed(() => {
  const { input: i, result: r } = props
  const rate = (price: number, days: number, quota: number) => price * 1000 / (quota * Math.ceil(Math.min(days, i.days ?? 28) / 7))
  return [
    { key: 'regular', use: 'allRegular', n: r.only10Count, cash: r.only10Cost, rate: rate(i.regularPrice, i.regularDays, i.regularQuota) },
    { key: 'max', use: 'allRegular', n: r.only20Count, cash: r.only20Cost, rate: rate(i.maxPrice, i.maxDays, i.maxQuota) },
    { key: 'plus', use: 'backupOnly', n: r.plusCount, cash: r.plusCost, rate: rate(i.plusPrice, i.plusDays, i.plusQuota) },
    { key: 'cheap', use: 'dailyOnly', n: p.value.cheapGood, cash: p.value.cheapCost,
      rate: i.passRate ? rate((i.cheapPrice + (i.inspectionCost ?? 0)) / i.passRate, i.cheapDays, i.cheapQuota * i.usableRate) : null }
  ]
})
</script>
