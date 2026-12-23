<template>
  <section class="space-y-3">
    <div class="flex items-center gap-2">
      <select v-model="filter" :aria-label="shopT('tier')" :disabled="revoking || !!target"
        class="input min-w-0" data-test="shop-filter">
        <option :value="0">{{ shopT('all') }}</option>
        <option v-for="plan in plans" :key="plan.plan_id" :value="plan.plan_id">
          {{ scopeName(plan.scope_id) }} · {{ plan.name }} · #{{ plan.plan_id }}
        </option>
      </select>
      <button type="button" class="btn btn-secondary shrink-0" data-test="shop-refresh"
        :disabled="loading || revoking || !!target" @click="load()">
        <Icon name="refresh" size="sm" :class="{ 'animate-spin': loading }" />
        {{ shopT('refresh') }}
      </button>
    </div>
    <p class="input-hint">{{ shopT('recent') }}</p>
    <p v-if="loading && !rows.length" role="status" class="py-6 text-center text-sm">{{ shopT('loading') }}</p>
    <p v-if="failed" role="alert" class="py-6 text-center text-sm text-red-600 dark:text-red-400">
      {{ shopT('historyError') }}
    </p>
    <p v-if="!loading && !failed && !rows.length" class="py-6 text-center text-sm text-gray-500 dark:text-dark-300">
      {{ shopT('noCodes') }}
    </p>
    <ul v-else class="divide-y divide-gray-100 dark:divide-dark-700">
      <li v-for="row in rows" :key="row.id" :data-test="'shop-record-' + row.id"
        class="flex flex-wrap items-center gap-2 py-3 text-sm text-gray-800 dark:text-gray-100">
        <div class="min-w-0 flex-auto space-y-1 [overflow-wrap:anywhere]">
          <div class="flex flex-wrap items-center gap-2">
            <code class="font-semibold">{{ row.code_hint }}</code>
            <span class="rounded-md bg-gray-100 px-2 py-1 text-xs dark:bg-dark-700">
              {{ statusName(row.status) }}
            </span>
            <span class="text-xs text-gray-500 dark:text-dark-300">
              {{ scopeName(row.scope_id) }} · {{ row.plan_name }} · #{{ row.plan_id }}
            </span>
          </div>
          <div class="flex flex-wrap gap-x-3 gap-y-1 text-xs text-gray-500 dark:text-dark-300">
            <span>{{ shopT('created', { time: date(row.created_at) }) }}</span>
            <span v-if="row.status === 'used'">
              {{ shopT('redeemed', { user: row.used_by ?? '—', time: date(row.used_at) }) }}
            </span>
            <span v-else>{{ row.expires_at ? shopT('expiryTime', { time: date(row.expires_at) }) : shopT('never') }}</span>
          </div>
        </div>
        <button v-if="row.status === 'unused'" type="button"
          class="btn btn-ghost ml-auto text-red-600 dark:text-red-400"
          :disabled="loading || revoking || !!target" :aria-label="shopT('revoke') + ' ' + row.code_hint"
          @click="target = row">{{ shopT('revoke') }}</button>
      </li>
    </ul>
    <button v-if="hasMore" type="button" class="btn btn-secondary w-full" data-test="shop-more"
      :disabled="loading || revoking || !!target" @click="load(rows[rows.length - 1]?.id)">
      {{ shopT(loading ? 'loading' : 'more') }}
    </button>
    <ConfirmDialog v-if="target" :show="true" :title="shopT('revokeTitle')" danger
      :message="shopT('revokeText', { name: target.plan_name, hint: target.code_hint })"
      :confirm-text="shopT('revoke')" :cancel-text="shopT('cancel')" @cancel="target = null" @confirm="revoke" />
  </section>
</template>

<script setup lang="ts">
import { onBeforeUnmount, ref, watch } from 'vue'
import { useI18n } from 'vue-i18n'
import { carpoolShopAPI, type ShopPlan, type ShopCode } from '@/api/admin/carpoolShop'
import ConfirmDialog from '@/components/common/ConfirmDialog.vue'
import Icon from '@/components/icons/Icon.vue'
import { useAppStore } from '@/stores/app'
import { formatDateTimeToMinute } from '@/utils/format'
import { carpoolShopMessages } from './carpoolShopMessages'

defineProps<{ plans: ShopPlan[] }>()
const { t: shopT, te, locale } = useI18n({ useScope: 'local', messages: carpoolShopMessages })
const app = useAppStore()
const filter = ref(0)
const rows = ref<ShopCode[]>([])
const target = ref<ShopCode | null>(null)
const loading = ref(false)
const failed = ref(false)
const hasMore = ref(false)
const revoking = ref(false)
const date = (value: string | null) => formatDateTimeToMinute(value, locale.value)
const statusName = (value: string) => te('status.' + value) ? shopT('status.' + value) : value
const scopeName = (id: number) => te('scopes.' + id) ? shopT('scopes.' + id) : String(id)

let generation = 0
async function load(beforeId?: number) {
  const request = ++generation
  loading.value = true
  failed.value = false
  if (!beforeId) {
    rows.value = []
    hasMore.value = false
  }
  target.value = null
  try {
    const records = await carpoolShopAPI.listCodes(filter.value || undefined, beforeId)
    if (request !== generation) return
    rows.value = beforeId ? [...rows.value, ...records] : records
    hasMore.value = records.length === 100
  } catch {
    if (request === generation) failed.value = true
  } finally {
    if (request === generation) loading.value = false
  }
}

async function revoke() {
  const row = target.value
  if (!row || row.status !== 'unused' || revoking.value || !rows.value.includes(row)) return
  const request = generation
  target.value = null
  revoking.value = true
  try {
    await carpoolShopAPI.revoke(row.id)
    if (request === generation) app.showSuccess(shopT('revoked'))
  } catch {
    if (request === generation) app.showError(shopT('revokeError'))
  } finally {
    if (request === generation) {
      revoking.value = false
      void load()
    }
  }
}

watch(filter, () => load(), { immediate: true, flush: 'sync' })
onBeforeUnmount(() => { generation++ })
</script>
