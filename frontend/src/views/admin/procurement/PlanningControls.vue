<template>
  <section class="sheet body">
    <div class="section-head">
      <div class="actions">
        <strong>{{ tr('rosterLabel') }}</strong>
        <select v-model="rosterMode" :aria-label="tr('rosterLabel')" data-testid="roster-mode">
          <option v-for="m of modes" :key="m" :value="m">{{ tr('rosters.' + m) }}</option>
        </select>
      </div>
      <div class="actions">
        <strong>{{ tr('coverage') }}</strong>
        <div class="seg">
          <button v-for="p in levels" :key="p" :aria-pressed="percentile === p" :data-testid="'percentile-' + p"
            @click="percentile = p">P{{ p }}</button>
        </div>
      </div>
    </div>
    <p class="note">{{ tr('rosterHelpText.' + rosterMode) }}</p>
    <p v-if="model" class="note" data-testid="model">
      {{ tr('methodNote', { n: model.active, draws: model.draws, pct: percentile }) }}
    </p>
    <p v-else class="caution">{{ tr('noTraces') }}</p>
    <div v-if="rosterMode === 'business'" class="scroll">
      <table data-testid="growth">
        <thead><tr><th>{{ tr('tier') }}</th><th>{{ tr('pool') }}</th><th>{{ tr('renewed') }}</th>
          <th>{{ tr('renewalPct') }}</th><th>{{ tr('weeklyJoins') }}</th></tr></thead>
        <tbody>
          <tr v-for="(row, i) in growth" :key="row.key">
            <th>{{ row.plan.dual ? tr('dual') : '' }}{{ row.plan.name }}</th>
            <td>{{ groups?.find(g => g.id === row.plan.group_id)?.name || '—' }}</td>
            <td>{{ row.observed?.renewed ?? 0 }} / {{ row.observed?.expired ?? 0 }}</td>
            <td><NumberField compact :id="'renew-' + i" :label="row.plan.name + tr('renewalPct')" :min="0" :max="100"
              :base="row.autoRate ?? 0" :model-value="edits[row.key]?.renewal" :invalid="row.invalid"
              @update:model-value="change(row.key, 'renewal', $event)" /></td>
            <td><NumberField compact :id="'joins-' + i" :label="row.plan.name + tr('weeklyJoins')" :min="0" :max="10000"
              :base="row.autoJoins" :model-value="edits[row.key]?.joins" :invalid="row.invalid"
              @update:model-value="change(row.key, 'joins', $event)" /></td>
          </tr>
        </tbody>
      </table>
      <p class="note">{{ tr('renewalHelp') }}</p>
    </div>
  </section>
</template>

<script setup lang="ts">
import { useI18n } from 'vue-i18n'
import type { ProcurementSnapshot, RosterMode } from '@/types/procurement'
import type { GrowthEdits, growthRates } from '@/utils/procurementRoster'
import NumberField from './NumberField.vue'
defineProps<{
  model: { active: number; draws: number } | null
  groups: ProcurementSnapshot['groups']
  growth: ReturnType<typeof growthRates>
}>()
const rosterMode = defineModel<RosterMode>('rosterMode', { required: true })
const percentile = defineModel<90 | 95 | 99>('percentile', { required: true })
const edits = defineModel<GrowthEdits>('edits', { required: true })
const { t } = useI18n()
const tr = (key: string, params = {}) => t('procurement.' + key, params)
const modes = ['booked', 'business', 'steady'] as const
const levels = [90, 95, 99] as const
function change(key: string, field: 'renewal' | 'joins', value?: number) {
  edits.value = { ...edits.value, [key]: { ...edits.value[key], [field]: value } }
}
</script>

<style scoped>
td .proc-field { width: 96px; margin-left: auto; }
</style>
