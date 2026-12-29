<template>
  <AppLayout>
    <div class="procurement">
      <header class="proc-toolbar">
        <div>
          <div class="actions">
            <h2>{{ tr('headline') }}</h2>
            <select :value="group" :aria-label="tr('pool')" data-testid="pool-select" :disabled="loading" @change="selectGroup">
              <option :value="0">{{ tr('allPools') }}</option>
              <option v-for="item of groups" :key="item.id" :value="item.id">{{ item.name }}</option>
            </select>
          </div>
          <p class="note" data-testid="snapshot" aria-live="polite">
            <span v-if="loading">{{ tr('loading') }}</span>
            <span v-else-if="failed" class="caution">{{ tr('failed') }}</span>
            <span v-else-if="snapshot">{{ tr('asOf', { date: new Date(snapshot.as_of).toLocaleString(), n: snapshot.active_users }) }}</span>
          </p>
        </div>
        <div class="actions">
          <button class="btn btn-secondary btn-sm" @click="reset">{{ tr('reset') }}</button>
          <button class="btn btn-secondary btn-sm" :disabled="loading" data-testid="refresh" @click="refresh">
            <Icon name="refresh" size="sm" :class="{ 'animate-spin': loading }" /> {{ tr('refresh') }}
          </button>
        </div>
      </header>
      <PoolMonitorBar :snapshot="snapshot" :report="report" />

      <div class="sheet toolbar-settings">
        <div class="actions">
          <label for="proc-days"><strong>{{ tr('window') }}</strong></label>
          <select id="proc-days" v-model.number="days" data-testid="window">
            <option v-for="n of [1, 7, 14, 28, 30]" :key="n" :value="n">{{ tr('daysN', { n }) }}</option>
          </select>
        </div>
        <div class="actions">
          <strong>{{ tr('people') }}</strong>
          <div class="seg">
            <button v-for="n of [undefined, ...scales]" :key="n ?? 0" :aria-pressed="manual.users === n"
              :data-testid="'scale-' + (n ?? 0)" @click="manual.users = n">{{ n ?? tr('live') }}</button>
          </div>
          <NumberField id="users" v-model="manual.users" :label="tr('fields.users')" compact
            :base="settings.api.users" :invalid="invalid('users')" v-bind="limits('users')" />
        </div>
        <div class="actions">
          <strong>{{ tr('backup') }}</strong>
          <div class="seg">
            <button v-for="h in horizons" :key="h" :aria-pressed="horizon === h" :data-testid="'horizon-' + h"
              @click="horizon = h">{{ tr('hours', { h }) }}</button>
          </div>
        </div>
      </div>

      <PlanningControls v-model:roster-mode="rosterMode" v-model:percentile="percentile" v-model:edits="growthEdits"
        :model="settings.model" :growth="settings.growth" :groups="groups" />
      <TermSchedule v-if="settings.projection" :projection="settings.projection" :groups="groups" :days="days" />

      <div class="proc-grid">
        <section class="sheet inputs">
          <div class="body">
            <h3>{{ tr('offers') }}</h3>
            <div class="quote-grid">
              <span>{{ tr('type') }}</span><span>{{ tr('price') }}</span><span>{{ tr('life') }}</span><span>{{ tr('quota') }}</span>
              <template v-for="offer in offers" :key="offer">
                <strong>{{ tr(offer) }}</strong>
                <NumberField v-for="field in keysFor(offer)" :key="field" v-model="manual[field]" :id="field"
                  v-bind="fieldProps(field)" compact />
              </template>
            </div>
            <p class="note">{{ tr('quoteHelp') }}</p>
            <div class="sources"><span>{{ tr('assumption') }}</span><span class="read">{{ tr('source') }}</span><span class="manual">{{ tr('override') }}</span></div>
          </div>
          <div class="body bordered">
            <div class="section-head">
              <h3>{{ tr('usageModel') }}</h3>
              <select v-model="mode" :aria-label="tr('usageModel')" data-testid="scenario">
                <option v-for="m in modes" :key="m" :value="m">{{ tr(m) }}</option>
              </select>
            </div>
            <p v-if="snapshot" class="note">
              {{ tr('sample', { start: date(snapshot.sample_start), end: date(snapshot.sample_end), n: snapshot.sample_users,
                days: snapshot.sample_days, pd: fmt(snapshot.person_days), req: fmt(snapshot.requests) }) }}
            </p>
            <p v-if="!settings.observed && !loading && (!settings.roster || mode === 'history' || mode === 'peakWeek')" class="caution">{{ tr('noData') }}</p>
            <div class="field-grid">
              <NumberField v-for="f in usageFields" :key="f" v-model="manual[f]" :id="f" v-bind="fieldProps(f)" />
            </div>
            <p class="note">{{ tr(settings.roster ? 'rosterHelp' : 'usageHelp') }}</p>
          </div>
          <details v-for="block in blocks" :key="block.title" class="bordered">
            <summary>{{ tr(block.title) }}</summary>
            <div class="body">
              <div class="field-grid">
                <NumberField v-for="f in block.keys.filter(key => !settings.roster || key !== 'termDays')" :key="f" v-model="manual[f]" :id="f" v-bind="fieldProps(f)" />
              </div>
              <label v-if="block.title === 'quality'" class="check">
                <input v-model="considerConcurrency" type="checkbox" data-testid="parallel" />{{ tr('parallel') }}
              </label>
              <p class="note">{{ tr(block.title + 'Help') }}</p>
            </div>
          </details>
        </section>

        <section v-if="result && target && period" class="sheet results">
          <div class="totals" aria-live="polite">
            <div><span>{{ tr('gross', { days }) }}</span><b data-testid="profit" :class="{ loss: period.profit < 0 }">{{ money(period.profit) }}</b>
              <span>{{ tr('margin') }} {{ pct(period.margin) }}</span></div>
            <div><span>{{ tr('cost') }}</span><b>{{ money(period.cost) }}</b><span>{{ tr('income') }} {{ money(result.revenue) }}</span></div>
            <div><span>{{ tr('cash') }}</span><b data-testid="new-cash">{{ supply ? money(supply.firstDayCash) : '—' }}</b><span>{{ tr('cashHint') }}</span></div>
          </div>
          <div class="body">
            <div class="section-head">
              <h3>{{ tr('strategy') }}</h3>
              <span class="tag">{{ tr('coverageTag', { pct: settings.model ? 'P' + percentile : tr('assumption'), n: fmt(result.requiredConcurrency) }) }}</span>
            </div>
            <div class="scroll">
              <table data-testid="strategies">
                <thead><tr><th>{{ tr('objective') }}</th><th>{{ tr('mix') }}</th><th>{{ tr('paid') }}</th>
                  <th>{{ tr('carry') }}</th><th>{{ tr('profit') }}</th></tr></thead>
                <tbody>
                  <tr v-for="row in strategies" :key="row.key" :class="{ current: strategy === row.key }">
                    <th>
                      <button class="strategy" :data-testid="'strategy-' + row.key" :aria-pressed="strategy === row.key"
                        @click="strategy = row.key">{{ tr('strategies.' + row.key) }}</button>
                    </th>
                    <td>{{ row.plan.regular10 }} / {{ row.plan.regular20 }}</td>
                    <td>{{ row.plan.cheapGood }} / {{ row.plan.cheapPaid }}</td>
                    <td>{{ money(row.plan.cost) }}</td><td><b>{{ money(row.period.profit) }}</b><small>{{ pct(row.period.margin) }}</small></td>
                  </tr>
                </tbody>
              </table>
            </div>
            <p class="note">{{ tr('strategyHelp') }}</p>
            <p v-if="replay?.failedWindows" class="caution" data-testid="replay-warning">
              {{ tr('replayWarning', { n: replay.failedWindows, all: replay.windows,
                gap: fmt(replay.maxShortfall), slots: fmt(replay.maxSlotGap) }) }}
            </p>
            <p v-if="input.extra10 || input.fixed20 != null" class="caution">{{ tr('pinned') }}</p>
          </div>
          <div class="body bordered">
            <div class="section-head">
              <h3>{{ tr('buy') }}</h3>
              <span class="tag">{{ tr('planFor', { n: input.users, h: horizon }) }}</span>
            </div>
            <p v-if="settings.roster" class="note" data-testid="plan-basis">
              {{ tr('timeBasis', { days, pd: fmt(settings.roster.personDays * input.users / settings.denominator) }) }}
              {{ manual.users != null ? tr('scaled') : '' }}
            </p>
            <p v-if="(settings.roster?.groups.size ?? 0) > 1" class="caution">{{ tr('multiPool') }}</p>
            <p v-if="held.missing || !snapshot || (!snapshot.group_id && !snapshot.groups?.length)" class="caution">{{ tr('checkStock', { n: held.missing }) }}</p>
            <p v-if="held.expiresToday" class="caution">{{ tr('replaceToday') }}</p>
            <p v-if="!supply" class="caution">{{ tr('checkBalance') }}</p>
            <div class="scroll">
              <table class="plan">
                <thead><tr>
                  <th>{{ tr('type') }}</th><th>{{ tr('goal') }}</th><th>{{ tr('have') }}</th>
                  <th>{{ tr('remaining') }}</th><th>{{ tr('buyNow') }}</th>
                </tr></thead>
                <tbody>
                  <tr v-for="row of purchaseRows" :key="row.key" :data-testid="'purchase-' + row.key">
                    <th>{{ tr(row.key) }}<small>{{ tr(row.key === 'cheap' ? 'dayPeak' : row.key === 'plus' ? 'compareOnly' : 'online') }}</small></th>
                    <td>{{ row.goal }}</td><td>{{ held.stock[row.key].count }}</td><td>{{ fmt(held.stock[row.key].balance) }}</td>
                    <td><strong :class="{ positive: row.buy }">{{ row.buy == null ? '—' : row.buy > 0 ? '+' + row.buy : 0 }}</strong></td>
                  </tr>
                </tbody>
              </table>
            </div>
            <p v-if="supply" class="note">{{ tr('cashDetail', { cash: money(supply.cash), good: supply.good, paid: supply.paid }) }}</p>
            <p class="note">{{ tr('cashBasis', { cash: money(target.cost), net: money(target.profit) }) }}</p>
            <div class="reserve">
              <div class="section-head">
                <strong>{{ tr('reserve') }}</strong>
                <span>{{ fmt(supply?.current ?? 0) }} / {{ fmt(result.reserve) }} {{ tr('unit') }}</span>
              </div>
              <div class="track"><i :style="{ width: pct(result.reserve && supply ? Math.min(1, supply.current / result.reserve) : 0) }"></i></div>
              <p class="note">{{ tr('reserveDetail', { fresh: fmt(supply?.firstWeekQuota ?? 0), peak: fmt(result.peakDemand),
                required: result.minConcurrent, slots: fmt(result.peakConcurrency), held: supply?.slots ?? 0 }) }}</p>
              <p v-if="result.reserve < result.peakDemand" class="caution">{{ tr('below') }}</p>
            </div>
            <div class="section-head">
              <h3>{{ tr('pace') }}</h3>
              <strong>{{ tr('buyTotal', { n: target.cheapGood, paid: target.cheapPaid }) }}</strong>
            </div>
            <div class="weekly">
              <div v-for="(n, i) of target.weeks" :key="i">
                <small>{{ tr('week', { n: i + 1 }) }}</small><b>{{ n }}</b>
                <div class="track"><i :style="{ width: pct(n / Math.max(1, ...target.weeks)) }"></i></div>
              </div>
            </div>
            <p class="note">{{ tr('costSplit', { regular: money(period.regular), cheap: money(target.cheapCost),
              extra: money(input.extraCost), surplus: fmt(target.weeklySurplus), rate: pct(target.utilization) }) }}</p>
            <p class="note">{{ tr('accept', { n: target.cheapP95, cost: money(target.costP95), pass: pct(input.passRate) }) }}</p>
          </div>
        </section>
        <section v-else class="sheet body empty">
          <h3>{{ loading ? tr('loading') : tr('need') }}</h3>
          <p v-if="!loading" class="caution" data-testid="invalid">{{ settings.invalidGrowth ? tr('badGrowth') : settings.invalid.map(label).join(' · ') || tr('range') }}</p>
          <p class="note">{{ tr('empty') }}</p>
        </section>
      </div>

      <p v-if="labelsFailed" class="caution">{{ tr('localFailed') }}</p>
      <StockEditor v-model:choices="choices" v-model:edits="edits" :held="held" :group="snapshot?.group_id" />

      <template v-if="result && target">
        <section class="sheet body comparison">
          <div class="section-head">
            <h3>{{ tr('compare') }}</h3><span class="note">{{ tr('basis', { days }) }}</span>
          </div>
          <div class="scroll">
            <table data-testid="comparison">
              <thead><tr><th>{{ tr('people') }}</th>
                <th v-for="h of horizons" :key="h" colspan="3">{{ tr('hours', { h }) }}</th><th>{{ tr('delta') }}</th></tr>
                <tr><th></th><template v-for="h of horizons" :key="h">
                  <th>{{ tr('mix') }}</th><th>{{ tr('paid') }}</th><th>{{ tr('profit') }}</th>
                </template><th>{{ tr('gain') }}</th></tr>
              </thead>
              <tbody><tr v-for="r of comparison" :key="r.n" :class="{ current: r.n === input.users }">
                <th><button @click="manual.users = r.n">{{ r.n }}</button></th>
                <template v-for="(p, i) of r.plans" :key="i">
                  <td>{{ p.regular10 }} / {{ p.regular20 }}</td><td>{{ p.cheapGood }} / {{ p.cheapPaid }}</td>
                  <td><b>{{ money(p.profit) }}</b><small>{{ tr('expense') }} {{ money(p.cost) }} · {{ pct(p.margin) }}</small></td>
                </template>
                <td>{{ money(r.plans[0].profit - r.plans[1].profit) }}</td>
              </tr></tbody>
            </table>
          </div>
          <p class="note">{{ tr('compareHint') }}</p>
          <p v-if="result.approximate" class="caution">{{ tr('approx') }}</p>
        </section>
        <ScenarioDetails :input="input" :result="result" :unlimited="settings.roster?.unlimited"
          :full-slots="settings.roster ? Math.ceil(settings.roster.fullSlots * input.users / settings.denominator) : undefined" />
      </template>
    </div>
  </AppLayout>
</template>

<script setup lang="ts">
import { computed, onMounted, onUnmounted, ref, shallowRef, watch } from 'vue'
import { useI18n } from 'vue-i18n'
import AppLayout from '@/components/layout/AppLayout.vue'
import Icon from '@/components/icons/Icon.vue'
import { fetchProcurement } from '@/api/admin/procurement'
import { offers, type AccountChoices, type Offer, type ProcurementSnapshot, type StockOverrides, type RosterMode, type ProcurementStrategy } from '@/types/procurement'
import { monitorPool } from '@/utils/poolMonitor'
import { periodEconomics } from '@/utils/procurementEconomics'
import PoolMonitorBar from './procurement/PoolMonitorBar.vue'
import PlanningControls from './procurement/PlanningControls.vue'
import { readLabels, saveLabels } from '@/utils/procurementChoices'
import type { GrowthEdits } from '@/utils/procurementRoster'
import TermSchedule from './procurement/TermSchedule.vue'
import { calculateProcurement, replayValidation } from '@/utils/procurement'
import { inventory, purchases } from '@/utils/procurementStock'
import { business, capacity, defaults, limits, reserves, resolveSettings, usageFields, variableFields,
  type DemandMode, type Field, type Overrides } from '@/utils/procurementInputs'
import NumberField from './procurement/NumberField.vue'
import StockEditor from './procurement/StockEditor.vue'
import ScenarioDetails from './procurement/ScenarioDetails.vue'
import { fmt, money, pct } from './procurement/format'
import './procurement/planner.css'

const { t } = useI18n()
const tr = (key: string, params = {}) => t('procurement.' + key, params)
const label = (f: Field) => tr('fields.' + f, { days: days.value })
const date = (iso: string) => new Date(iso).toLocaleDateString(undefined, { timeZone: 'Asia/Shanghai' })
const scales = [10, 20, 50, 100]
const horizons = [5, 24] as const
const modes: DemandMode[] = ['recent', 'history', 'peakWeek', 'standard', 'manual']
const blocks = [{ title: 'quality', keys: capacity }, { title: 'mixSettings', keys: reserves }, { title: 'business', keys: business }]
const horizon = ref<5 | 24>(5)
const days = ref(7)
const group = ref(0)
const groups = ref<ProcurementSnapshot['groups']>([])
const snapshot = shallowRef<ProcurementSnapshot>()
const manual = ref<Overrides>({})
const choices = ref<AccountChoices>(readLabels())
const labelsFailed = ref(false)
watch(choices, value => { labelsFailed.value = !saveLabels(value) }, { deep: true })
const percentile = ref<90 | 95 | 99>(95)
const strategy = ref<ProcurementStrategy>('profit')
const rosterMode = ref<RosterMode>('booked')
const growthEdits = ref<GrowthEdits>({})
const stockByGroup = ref<Record<number, StockOverrides>>({ 0: {} })
const edits = computed({
  get: () => stockByGroup.value[group.value],
  set: (stock: StockOverrides) => { stockByGroup.value[group.value] = stock }
})
const mode = ref<DemandMode>('recent')
const considerConcurrency = ref(true)
const loading = ref(false)
const failed = ref(false)

async function refresh() {
  if (loading.value) return
  loading.value = true
  lastRead = Date.now()
  failed.value = false
  try {
    const data = await fetchProcurement(group.value)
    if (data.group_id !== group.value && group.value) throw new Error('Pool mismatch')
    snapshot.value = data
    if (!group.value || data.groups?.length) groups.value = data.groups
  } catch {
    snapshot.value = undefined
    failed.value = true
  } finally {
    loading.value = false
  }
}
let timer: ReturnType<typeof setInterval>
let lastRead = 0
function refreshIfDue() {
  if (document.visibilityState === 'visible' && Date.now() - lastRead >= 295000) void refresh()
}
onMounted(() => {
  void refresh()
  timer = setInterval(refreshIfDue, 30000)
  document.addEventListener('visibilitychange', refreshIfDue)
})
onUnmounted(() => {
  clearInterval(timer)
  document.removeEventListener('visibilitychange', refreshIfDue)
})

function selectGroup(event: Event) {
  if (loading.value) return
  const id = Number((event.target as HTMLSelectElement).value)
  stockByGroup.value[id] ??= {}
  group.value = id
  snapshot.value = undefined
  delete manual.value.users
  void refresh()
}
function reset() {
  manual.value = {}
  choices.value = {}
  edits.value = {}
  mode.value = 'recent'
  percentile.value = 95
  strategy.value = 'profit'
  rosterMode.value = 'booked'
  growthEdits.value = {}
  days.value = 7
  horizon.value = 5
  considerConcurrency.value = true
}
const settings = computed(() => resolveSettings(snapshot.value, manual.value, choices.value, mode.value, considerConcurrency.value, days.value, {
  rosterMode: rosterMode.value, growthEdits: growthEdits.value, percentile: percentile.value, strategy: strategy.value
}))
const invalid = (f: Field) => settings.value.invalid.includes(f)
const keysFor = (o: Offer) => [`${o}Price`, `${o}Days`, `${o}Quota`] as const
function fieldProps(f: Field) {
  const { api, derived } = settings.value
  const hint = api[f] != null ? 'source' : derived[f] != null ? 'derived' : 'assumption'
  return {
    label: label(f), hint: tr(hint), class: { read: api[f] != null },
    base: api[f] ?? derived[f] ?? defaults[f],
    placeholder: variableFields.includes(f) ? tr('auto') : undefined,
    invalid: invalid(f), ...limits(f)
  }
}
const input = computed(() => settings.value.input(horizon.value))
const held = computed(() => inventory(snapshot.value, input.value, manual.value, choices.value, edits.value))
const report = computed(() => snapshot.value ? monitorPool(snapshot.value, held.value, input.value, edits.value, {
  forecast: { trendWeight: settings.value.forecastOptions.trendWeight }, stressPct: settings.value.values.surgePct
}) : null)
const result = computed(() => settings.value.invalid.length || settings.value.invalidGrowth ? null : calculateProcurement(input.value))
const strategies = computed(() => {
  const resultNow = result.value
  if (!resultNow) return []
  return (['profit', 'cash', 'stability'] as const).map(key => {
    const plan = resultNow.strategies[key]
    return { key, plan, period: periodEconomics(input.value, resultNow, plan) }
  })
})
const target = computed(() => result.value?.recommended)
const replay = computed(() => target.value && replayValidation(input.value, target.value))
const period = computed(() => result.value && periodEconomics(input.value, result.value))
const supply = computed(() => result.value && purchases(input.value, result.value, held.value))
const purchaseRows = computed(() => [
  { key: 'regular', goal: target.value?.regular10, buy: supply.value?.buy10 },
  { key: 'max', goal: target.value?.regular20, buy: supply.value?.buy20 },
  { key: 'cheap', goal: target.value?.firstDayCheapPeak, buy: supply.value?.paid },
  { key: 'plus', goal: 0, buy: 0 }
] as const)
const comparison = computed(() => [...new Set([...scales, input.value.users])].sort((a, b) => a - b)
  .map(n => ({ n, plans: horizons.map(h => {
    const config = settings.value.input(h, n)
    const plan = n === input.value.users && h === horizon.value && result.value
      ? result.value : calculateProcurement(config)
    return periodEconomics(config, plan)
  }) })))
</script>
