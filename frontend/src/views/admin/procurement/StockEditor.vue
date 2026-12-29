<template>
  <details class="sheet stock-panel">
    <summary>
      {{ tr('inventory') }}
      <span class="tag" :class="{ warn: held.missing }">{{ tr('unconfirmed', { n: held.missing }) }}</span>
    </summary>
    <div class="body">
      <p class="note">{{ tr('stockHelp') }}</p>
      <div class="scroll">
        <table>
          <thead><tr><th>{{ tr('type') }}</th><th v-for="k of cols" :key="k">{{ tr(k) }}</th></tr></thead>
          <tbody><tr v-for="o in offers" :key="o">
            <th>{{ tr(o) }}</th>
            <td v-for="k of cols" :key="k">
              <NumberField :id="o + '-' + k" :label="tr(o) + ' ' + tr(k)" compact
                :model-value="edits[o]?.[k]" :base="held.effective[o][k]" :whole="k === 'count' || k === 'concurrency'"
                :min="0" @update:model-value="edits[o] = { ...edits[o], [k]: $event }" />
            </td>
          </tr></tbody>
        </table>
      </div>
      <p v-if="held.errors.length" class="caution">{{ tr('invalidStock') }} {{ held.errors.map(o => tr(o)).join(' / ') }}</p>
      <template v-if="held.accounts.length">
        <h3>{{ group ? tr('group', { n: group }) : tr('allAccounts') }}</h3>
        <p class="note">{{ tr('liveAccountHelp') }}</p>
        <div class="scroll ledger">
          <table>
            <thead><tr>
              <th>{{ tr('account') }}</th><th>{{ tr('class') }}</th><th>{{ tr('sourceLabel') }}</th>
              <th>{{ tr('quota') }}</th><th>{{ tr('remaining') }}</th><th>{{ tr('left') }}</th>
              <th>{{ tr('slots') }}</th><th>{{ tr('plusRemaining') }}</th>
              <th>{{ tr('health') }}</th><th>{{ tr('seen') }}</th><th>{{ tr('expiry') }}</th>
            </tr></thead>
            <tbody><tr v-for="{ a, balance, days, status, quota, slots, plusRemaining, offer, provisional, estimated, editable, recoverAt, needsRecovery } in held.accounts" :key="a.id">
              <th>#{{ a.id }} <small>{{ a.kind }} · {{ a.plan }}</small></th>
              <td>
                <select :aria-label="tr('class') + ' #' + a.id" :value="choices[a.id]?.offer ?? ''"
                  @change="classify(a.id, $event)">
                  <option value="">{{ tr('auto') }} · {{ automaticOffer(a) ? tr(automaticOffer(a)!) : tr('classify') }}</option>
                  <option v-for="o in offers" :key="o" :value="o">{{ tr(o) }}</option>
                  <option value="skip">{{ tr('skip') }}</option>
                </select>
                <small v-if="provisional" class="caution">{{ tr('assumedCheap') }}</small>
              </td>
              <td>
                <input maxlength="48" class="channel" :value="choices[a.id]?.channel ?? ''"
                  :aria-label="tr('sourceLabel') + ' #' + a.id" :placeholder="tr('sourcePlaceholder')"
                  @change="setChannel(a.id, $event)" />
              </td>
              <td>
                <NumberField v-if="editable" :id="'quota-' + a.id" :label="tr('quota') + ' #' + a.id" compact
                  :model-value="choices[a.id]?.quota" :base="quota" :min="1"
                  @update:model-value="choices[a.id] = { ...choices[a.id], quota: $event }" />
                <span v-else>{{ a.weekly_quota?.toFixed(1) ?? '—' }}</span>
              </td>
              <td>
                <NumberField v-if="editable" :id="'balance-' + a.id" :label="tr('remaining') + ' #' + a.id" compact
                  :model-value="choices[a.id]?.remaining" :base="balance" :min="0"
                  @update:model-value="choices[a.id] = { ...choices[a.id], remaining: $event }" />
                <span v-else>—</span>
              </td>
              <td>
                <NumberField v-if="editable" :id="'life-' + a.id" :label="tr('left') + ' #' + a.id" compact
                  :model-value="choices[a.id]?.days" :base="days" :min="0"
                  @update:model-value="choices[a.id] = { ...choices[a.id], days: $event }" />
                <span v-else>—</span>
              </td>
              <td>
                <NumberField v-if="editable" :id="'slots-' + a.id" :label="tr('slots') + ' #' + a.id" compact
                  :model-value="choices[a.id]?.slots" :base="slots" :min="1" whole
                  @update:model-value="choices[a.id] = { ...choices[a.id], slots: $event }" />
                <span v-else>{{ a.concurrency }}</span>
              </td>
              <td>
                <NumberField v-if="offer === 'plus' && editable && a.reason !== 'quota_5h'"
                  :id="'five-' + a.id" :label="tr('plusRemaining') + ' #' + a.id" compact
                  :model-value="choices[a.id]?.five" :base="plusRemaining" :min="0"
                  @update:model-value="choices[a.id] = { ...choices[a.id], five: $event }" />
                <span v-else>{{ offer === 'plus' ? plusRemaining?.toFixed(2) ?? '—' : '—' }}</span>
              </td>
              <td :class="{ positive: status === 'ready' }">{{ tr('status.' + status) }}
                <small v-if="estimated">{{ tr('inferredWindow') }}</small>
                <template v-if="needsRecovery">
                  <small class="caution">{{ tr('manualRecovery') }}</small>
                  <input type="datetime-local" class="release-time" :value="localTime(choices[a.id]?.recoverAt)"
                    :data-testid="'recover-' + a.id" :aria-label="tr('manualRecovery') + ' #' + a.id"
                    :aria-invalid="!!choices[a.id]?.recoverAt && !recoverAt" @change="setRecovery(a.id, $event)" />
                </template>
                <small v-else-if="recoverAt">{{ tr('resumes', { date: date(recoverAt) }) }}</small>
              </td>
              <td>{{ date(a.last_used_at) }}<small>{{ date(a.observed_at) }}</small></td>
              <td>{{ date(a.expires_at) }}<small>{{ date(a.weekly_reset_at) }}</small></td>
            </tr></tbody>
          </table>
        </div>
      </template>
      <template v-if="held.lifecycle.length">
        <h3>{{ tr('lifeTitle') }}</h3>
        <p class="note">{{ tr('lifeHelp') }}</p>
        <div v-if="held.survival.length" class="scroll">
          <table>
            <thead><tr>
              <th>{{ tr('type') }}</th><th>{{ tr('sourceLabel') }}</th>
              <th>{{ tr('failures') }}</th><th>{{ tr('censored') }}</th><th>{{ tr('medianDays') }}</th>
            </tr></thead>
            <tbody><tr v-for="row in held.survival" :key="row.offer + '/' + row.channel">
              <th>{{ tr(row.offer) }}</th><td>{{ row.channel || tr('allSources') }}</td>
              <td>{{ row.failed }}</td><td>{{ row.censored }}</td>
              <td>{{ row.median == null ? tr('insufficient') : fmt(row.median) }}</td>
            </tr></tbody>
          </table>
        </div>
        <details>
          <summary>{{ tr('observations', { n: held.lifecycle.length }) }}</summary>
          <div class="scroll ledger">
            <table>
              <thead><tr>
                <th>{{ tr('account') }}</th><th>{{ tr('class') }}</th><th>{{ tr('sourceLabel') }}</th>
                <th>{{ tr('created') }}</th><th>{{ tr('firstUse') }}</th><th>{{ tr('lastUse') }}</th>
                <th>{{ tr('ended') }}</th><th>{{ tr('lifeState') }}</th>
              </tr></thead>
              <tbody><tr v-for="{ a, served, failed, channel } in held.lifecycle" :key="a.id">
                <th>#{{ a.id }} <small>{{ a.kind }}</small></th>
                <td>
                  <select :aria-label="tr('historyClass') + ' #' + a.id" :value="choices[a.id]?.offer ?? ''"
                    @change="classify(a.id, $event)">
                    <option value="">{{ tr('auto') }} · {{ automaticOffer(a) ? tr(automaticOffer(a)!) : tr('classify') }}</option>
                    <option v-for="o in offers" :key="o" :value="o">{{ tr(o) }}</option>
                    <option value="skip">{{ tr('skip') }}</option>
                  </select>
                </td>
                <td>
                  <input maxlength="48" class="channel" :value="channel" :aria-label="tr('historySource') + ' #' + a.id"
                    :placeholder="tr('sourcePlaceholder')" @change="setChannel(a.id, $event)" />
                </td>
                <td>{{ date(a.created_at) }}</td><td>{{ date(a.first_used_at) }}</td>
                <td>{{ date(a.last_used_at) }}</td><td>{{ date(a.ended_at) }}</td>
                <td>{{ tr(!served ? 'unserved' : failed ? 'observedFailure' : 'observedSurvivor') }}</td>
              </tr></tbody>
            </table>
          </div>
        </details>
      </template>
    </div>
  </details>
</template>

<script setup lang="ts">
import { useI18n } from 'vue-i18n'
import { offers, type AccountChoices, type StockOverrides } from '@/types/procurement'
import { automaticOffer } from '@/utils/procurementLife'
import { fmt } from './format'
import type { Inventory } from '@/utils/procurementStock'
import NumberField from './NumberField.vue'

defineProps<{ held: Inventory; group?: number }>()
const edits = defineModel<StockOverrides>('edits', { required: true })
const choices = defineModel<AccountChoices>('choices', { required: true })
const { t: translate } = useI18n()
const tr = (key: string, params = {}) => translate('procurement.' + key, params)
const date = (value: string | null) => value ? new Date(value).toLocaleString() : '—'
const cols = ['count', 'balance', 'days', 'concurrency'] as const
function classify(id: number, event: Event) {
  const offer = (event.target as HTMLSelectElement).value as AccountChoices[number]['offer'] | ''
  choices.value[id] = { ...choices.value[id], offer: offer || undefined }
}
function localTime(iso?: string) {
  if (!iso) return ''
  const d = new Date(iso)
  if (!Number.isFinite(d.getTime())) return ''
  return new Date(d.getTime() - d.getTimezoneOffset() * 60_000).toISOString().slice(0, 16)
}
function setRecovery(id: number, event: Event) {
  const stamp = Date.parse((event.target as HTMLInputElement).value)
  const recoverAt = Number.isFinite(stamp) ? new Date(stamp).toISOString() : undefined
  choices.value[id] = { ...choices.value[id], recoverAt }
}
function setChannel(id: number, event: Event) {
  const channel = (event.target as HTMLInputElement).value.trim()
  choices.value[id] = { ...choices.value[id], channel: channel || undefined }
}
</script>

<style scoped>
.channel { width: 9em; }
.release-time[aria-invalid=true] { border-color: var(--gold); }
.channel, .release-time { background: var(--wash); color: var(--ink); border: 1px solid var(--line);
  padding: 6px 8px; border-radius: 6px; }
</style>
