<template>
  <section class="pool-bar" data-testid="pool-monitor" :aria-label="tr('monitor')" :data-risk="report?.risk"
    :data-confidence="report?.confidence">
    <div class="meters">
      <div v-for="(period, i) in periods" :key="period" class="meter">
        <span>{{ tr(period) }}</span>
        <b :data-testid="period">{{ dollars(totals[i]) }}</b>
        <svg v-if="series[i].length" viewBox="0 0 144 22" preserveAspectRatio="none" aria-hidden="true">
          <path :d="pathFor(series[i])" fill="none" stroke="currentColor" stroke-width="1.8" vector-effect="non-scaling-stroke" />
        </svg>
        <small v-else>{{ tr('unread') }}</small>
      </div>
      <div class="meter">
        <span>{{ tr('available') }}</span>
        <b data-testid="pool-remaining">{{ dollars(available) }}</b>
        <small v-if="report?.unconfirmedBalance">{{ tr('liveChecked', { n: dollars(report.balance), pending: report.uncertain }) }}</small>
        <small v-else-if="report">{{ tr('liveConfirmed', { n: report.count, pending: report.uncertain }) }}</small>
        <small v-else>{{ tr('unread') }}</small>
      </div>
      <div class="meter">
        <span>{{ tr('forecast24') }}</span>
        <b data-testid="forecast24">{{ dollars(report?.base.trend[0].need) }}</b>
        <small v-if="report">{{ tr('sevenNeed') }} {{ dollars(report.base.need) }}</small>
        <small v-else>{{ tr('unread') }}</small>
      </div>
      <button type="button" class="meter verdict" :aria-expanded="expanded" :disabled="!report"
        data-testid="risk-toggle" @click="expanded = !expanded">
        <span>{{ tr('noSupply') }}<i aria-hidden="true">{{ expanded ? '−' : '+' }}</i></span>
        <b>{{ tr('level.' + (report?.risk ?? 'unknown')) }}</b>
        <small>{{ detail }}</small>
      </button>
    </div>
    <div v-if="report" class="capacity">
      <span>{{ tr('usableNow') }} <b data-testid="pool-now">{{ dollars(report.risk === 'unknown' && !report.immediate ? undefined : report.immediate) }}</b></span>
      <span v-for="h in [5, 24] as const" :key="h">
        {{ tr('releaseBy', { h }) }} <b :data-testid="'release-' + h">+{{ dollars(report[`recover${h}`].amount) }}</b>
        {{ tr('releasedCount', { n: report[`recover${h}`].count }) }}
      </span>
      <span class="quality">{{ tr('dataQuality.' + report.confidence) }}</span>
    </div>
    <div v-if="expanded && report" class="monitor-detail" data-testid="risk-detail">
      <p v-if="firstTime" class="danger">{{ tr('firstTime', { time: firstTime }) }}</p>
      <div class="facts">
        <p>{{ tr('static', { left: report.runway == null ? '—' : fmt(report.runway), end: report.expiring, reset: report.resets }) }}</p>
        <p>{{ tr('slotsGap', { now: report.slots, peak: fmt(report.base.peakSlots), gap: fmt(report.base.slotGap) }) }}</p>
        <p>{{ tr('liveStressGap', { gap: dollars(report.stress.gap), pct: report.stressPct, slots: fmt(report.stress.slotGap),
          shared: report.shared, other: dollars(report.base.other) }) }}</p>
      </div>
      <div class="scroll">
        <table>
          <thead><tr>
            <th>{{ tr('noSupply') }}</th>
            <th v-for="(_, i) in report.base.trend" :key="i">{{ tr('afterHours', { n: 24 * (i + 1) }) }}</th>
          </tr></thead>
          <tbody>
            <tr v-for="key in trendFields" :key="key"><th>{{ tr('trend.' + key) }}</th>
              <td v-for="(item, i) in report.base.trend" :key="i" :class="{ danger: key === 'gap' && item.gap > 0 }">
                {{ dollars(item[key]) }}
              </td>
            </tr>
          </tbody>
        </table>
      </div>
      <p v-for="group in shortGroups" :key="group.id" class="danger">
        {{ tr('groupGap', { name: snapshot?.groups?.find(g => g.id === group.id)?.name ?? '#' + group.id,
          gap: dollars(group.gap), slots: fmt(group.busy) }) }}
      </p>
      <p v-if="report.incomplete || report.edited" class="danger">
        {{ tr('confidence', { n: report.projection.cold, balance: report.projection.unknown, stale: report.stale }) }}
        {{ report.edited ? tr('stockManual') : '' }}
      </p>
      <p>{{ tr('recoverNote', { held: report.blocked, estimated: report.estimated, provisional: report.provisional }) }}</p>
      <p v-if="report.unconfirmedBalance">{{ tr('liveExcluded', { n: dollars(report.unconfirmedBalance) }) }}</p>
      <p v-if="report.metered > 0">{{ tr('metered', { n: dollars(report.metered) }) }}</p>
      <p>{{ tr('liveMethod') }}</p>
    </div>
  </section>
</template>

<script setup lang="ts">
import { computed, ref } from 'vue'
import { useI18n } from 'vue-i18n'
import type { ProcurementSnapshot } from '@/types/procurement'
import type { PoolMonitor } from '@/utils/poolMonitor'
import { fmt } from './format'

const props = defineProps<{ snapshot?: ProcurementSnapshot; report: PoolMonitor | null }>()
const { t } = useI18n()
const tr = (key: string, params = {}) => t('procurement.' + key, params)
const periods = ['last24', 'last7']
const trendFields = ['need', 'balance', 'gap'] as const
const expanded = ref(false)
const totals = computed(() => [props.snapshot?.usage_24h, props.snapshot?.usage_7d])
const dollars = (value?: number) => value == null ? '—' : '$' + fmt(value)
const available = computed(() => {
  const r = props.report
  if (!r || (!r.balance && !r.unconfirmedBalance && r.uncertain)) return undefined
  return r.balance + r.unconfirmedBalance
})
const shortGroups = computed(() => props.report?.base.groups.filter(g => g.gap || g.busy) ?? [])
const series = computed(() => {
  const hours = props.snapshot?.recent_hours ?? []
  if (hours.length !== 168) return [[], []]
  const bins = Array.from({ length: 42 }, (_, i) =>
    hours.slice(i * 4, i * 4 + 4).reduce((v, h) => v + h.demand, 0))
  return [hours.slice(-24).map(h => h.demand), bins]
})
function pathFor(values: number[]) {
  const max = Math.max(0.01, ...values)
  return values.map((v, i) => (i ? 'L' : 'M') + i * 144 / (values.length - 1) + ' ' + (21 - 19 * v / max)).join(' ')
}
const firstTime = computed(() => {
  const r = props.report
  return r && r.risk !== 'unknown' && Number.isFinite(r.first) && props.snapshot
    ? new Date(Date.parse(props.snapshot.as_of) + r.first * 3_600_000).toLocaleString()
    : undefined
})
const detail = computed(() => {
  const r = props.report
  if (!r || r.risk === 'unknown') return tr('needData')
  if (r.risk === 'idle') return tr('noRoster')
  if (Number.isFinite(r.first)) {
    return tr(r.first !== r.base.first ? 'firstSlots' : 'firstGap', {
      h: r.first + 1, gap: dollars(r.base.gap), slots: fmt(r.base.slotGap)
    })
  }
  if (r.stress.gap || r.stress.slotGap) return tr('liveStressOnly', { pct: r.stressPct })
  return tr('headroom', { n: dollars(r.base.trend[6].balance) })
})
</script>

<style scoped>
.pool-bar {
  --signal: #79f5cf;
  border-radius: 15px;
  background: #123b41;
  color: #f7fffb;
  font-variant-numeric: tabular-nums;
  overflow: hidden;
}
.pool-bar:is([data-risk=short],[data-risk=unknown]) { --signal: #ffda90; }
.pool-bar[data-risk=critical] { --signal: #ffab93; }
.meters { display: grid; grid-template-columns: 1fr 1fr 1.12fr 1.12fr 1.35fr; padding: 19px 4px; }
.meter { padding: 0 clamp(12px, 1.6cqw, 24px); min-width: 0; text-align: left; }
.meter + .meter { border-left: 1px solid #ffffff29; }
.meter span, .meter small { display: block; color: #c3dbdc; font-size: 12px; line-height: 1.6; }
.meter b { display: block; line-height: 1.3; font-size: clamp(19px, 2.05cqw, 30px); font-weight: 650; letter-spacing: -.025em; margin: 5px 0; overflow-wrap: anywhere; }
.meter svg { width: 100%; height: 19px; color: #71d6bc; }
.verdict i { float: right; font-style: normal; font-size: 18px; line-height: 1; }
.verdict b { color: var(--signal); }
.verdict:hover span { color: white; }
.procurement button.verdict:focus-visible { outline-color: white; }
.capacity { display: flex; gap: 5px 24px; flex-wrap: wrap; align-items: baseline; border-top: 1px solid #ffffff24;
  background: #092a2d4d; padding: 10px clamp(16px, 2cqw, 28px); font-size: 12px; color: #c3dbdc; }
.capacity b { margin: 0 3px; color: #9cf3d6; font-size: 14px; font-weight: 600; }
.quality { margin-left: auto; }
.pool-bar:not([data-confidence=normal]) .quality { color: #ffda90; }
.monitor-detail { font-size: 12px; border-top: 1px solid #ffffff29; padding: 16px 22px; color: #d0e6e7; line-height: 1.7; }
.monitor-detail p + p { margin-top: 5px; }
.facts { display: grid; grid-template-columns: repeat(3, 1fr); gap: 18px; }
.facts p + p { margin: 0; }
.procurement .pool-bar :is(td,th) { color: #dcf4f1; border-bottom-color: #ffffff24; padding-block: 7px; }
.procurement .pool-bar thead th { background-color: #ffffff0b; }
.procurement .pool-bar .danger { color: #ffca94; }
@container (max-width: 850px) {
  .meters { grid-template-columns: repeat(2, minmax(0, 1fr)); row-gap: 18px; }
  .meter:nth-child(odd) { border-left: 0; }
  .verdict { grid-column: 1 / -1; border-top: 1px solid #ffffff29; padding-top: 12px; }
  .meter svg { height: 17px; }
  .facts { grid-template-columns: 1fr; gap: 6px; }
  .monitor-detail { padding: 14px; }
  .capacity { display: grid; grid-template-columns: 1fr 1fr; gap: 4px 12px; }
  .quality { margin: 0; }
}
</style>
