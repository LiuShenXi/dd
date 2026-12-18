<template>
  <AppLayout>
    <div class="dual-carpool space-y-5">
      <div class="flex flex-wrap items-start justify-between gap-3">
        <div>
          <h1 class="text-xl font-semibold text-gray-900 dark:text-white">
            <span class="text-indigo-500" aria-hidden="true">G+✦ </span>{{ t('nav.dualCarpoolManagement') }}
          </h1>
          <p class="mt-1 text-sm text-gray-500 dark:text-gray-400">{{ t('admin.carpool.dual.description') }}</p>
        </div>
        <div class="flex gap-2">
          <button type="button" class="btn btn-secondary" @click="loadActive">
            <Icon name="refresh" size="sm" />{{ t('carpool.refresh') }}
          </button>
          <button type="button" data-testid="dual-open-users" class="btn btn-primary" @click="router.push('/admin/users?carpool=dual')">
            <Icon name="plus" size="sm" />{{ t('admin.carpool.actions.open') }}
          </button>
        </div>
      </div>

      <div class="overflow-x-auto border-b border-gray-200 dark:border-dark-700">
        <div class="flex min-w-max gap-5" role="tablist">
          <button
            v-for="tab in tabs"
            :key="tab.key"
            type="button"
            role="tab"
            :aria-selected="activeTab === tab.key"
            class="border-b-2 px-1 py-3 text-sm font-medium"
            :class="activeTab === tab.key ? 'border-indigo-500 text-indigo-700 dark:text-indigo-300' : 'border-transparent text-gray-500 hover:text-gray-800 dark:text-gray-400 dark:hover:text-gray-200'"
            @click="switchTab(tab.key)"
          >
            {{ tab.label }}
          </button>
        </div>
      </div>

      <div v-if="activeTab === 'terms'" class="flex flex-wrap items-end gap-3">
        <div class="w-36">
          <label class="input-label">{{ t('admin.carpool.filters.searchUser') }}</label>
          <input v-model.number="filters.user_id" type="number" min="1" class="input" />
        </div>
        <div class="w-44">
          <label class="input-label">{{ t('admin.carpool.columns.status') }}</label>
          <Select v-model="filters.status" :options="statusOptions" />
        </div>
        <button type="button" class="btn btn-secondary" @click="applyFilters">{{ t('admin.carpool.filters.apply') }}</button>
        <button type="button" class="btn btn-ghost" @click="clearFilters">{{ t('admin.carpool.filters.clear') }}</button>
      </div>

      <div v-if="loading" class="flex min-h-56 items-center justify-center"><LoadingSpinner /></div>
      <div v-else-if="loadError" class="flex min-h-56 flex-col items-center justify-center border-y border-gray-200 dark:border-dark-700">
        <p class="text-sm text-red-600 dark:text-red-400">{{ t('admin.carpool.loadFailed') }}</p>
        <button type="button" class="btn btn-secondary mt-4" @click="loadActive">{{ t('carpool.retry') }}</button>
      </div>

      <div v-else-if="activeTab === 'terms'" class="overflow-x-auto">
        <table class="min-w-[1260px] w-full text-left text-sm">
          <thead class="table-head">
            <tr>
              <th>{{ t('admin.carpool.columns.user') }}</th>
              <th>{{ t('admin.carpool.columns.plan') }}</th>
              <th>{{ t('admin.carpool.columns.period') }}</th>
              <th>{{ t('admin.carpool.columns.status') }}</th>
              <th>{{ t('admin.carpool.dual.columns.gptQuota') }}</th>
              <th>{{ t('admin.carpool.dual.columns.geminiQuota') }}</th>
              <th>{{ t('admin.carpool.dual.columns.concurrency') }}</th>
              <th>{{ t('admin.carpool.columns.netPaidCny') }}</th>
              <th>{{ t('admin.carpool.columns.action') }}</th>
            </tr>
          </thead>
          <tbody class="table-body">
            <tr v-for="term in terms" :key="term.id" class="hover:bg-gray-50 dark:hover:bg-dark-800/60">
              <td>
                <p class="font-medium text-gray-900 dark:text-white">{{ userLabel(term) }}</p>
                <p v-if="term.user_email" class="text-xs text-gray-500">#{{ term.user_id }}</p>
              </td>
              <td>
                <p class="font-medium text-gray-900 dark:text-white">{{ term.plan_snapshot.name }}</p>
                <p class="text-xs text-gray-500 dark:text-gray-400">
                  {{ t('admin.carpool.dual.perSideSubtitle', { quota: money(term.plan_snapshot.weekly_quota_usd) }) }}
                </p>
              </td>
              <td class="whitespace-nowrap text-xs">{{ date(term.starts_at) }}<br>{{ date(term.expires_at) }}</td>
              <td><span class="status-pill">{{ status(term.status) }}</span></td>
              <td class="font-mono text-xs">
                <template v-if="term.gpt_term">
                  <p class="text-sm text-gray-900 dark:text-white">${{ money(term.gpt_term.current_cycle?.available_usd) }}</p>
                  <p class="text-gray-500">{{ term.gpt_term.boost_remaining }}/{{ adminBoostTotal(term.gpt_term) }}</p>
                </template>
                <span v-else>-</span>
              </td>
              <td class="font-mono text-xs">
                <template v-if="term.gemini_term">
                  <p class="text-sm text-gray-900 dark:text-white">${{ money(term.gemini_term.current_cycle?.available_usd) }}</p>
                  <p class="text-gray-500">{{ term.gemini_term.boost_remaining }}/{{ adminBoostTotal(term.gemini_term) }}</p>
                </template>
                <span v-else>-</span>
              </td>
              <td class="font-mono" data-testid="dual-term-concurrency">{{ term.user_concurrency }}</td>
              <td class="font-mono">¥{{ money(term.payment_net_cny) }}</td>
              <td>
                <div class="flex flex-wrap gap-1">
                  <button v-if="term.status === 'active'" type="button" data-testid="dual-renew-btn" class="table-action" @click="openRenew(term)">
                    {{ t('admin.carpool.actions.renew') }}
                  </button>
                  <button type="button" data-testid="dual-concurrency-btn" class="table-action" @click="openConcurrency(term)">
                    {{ t('admin.carpool.concurrency.action') }}
                  </button>
                  <button type="button" data-testid="dual-payment-btn" class="table-action" @click="openPayment(term)">
                    {{ t('admin.carpool.actions.payment') }}
                  </button>
                  <button v-if="term.status === 'active' || term.status === 'pending'" type="button" data-testid="dual-terminate-btn" class="table-action text-red-600 dark:text-red-400" @click="openTerminate(term)">
                    {{ t('admin.carpool.actions.terminate') }}
                  </button>
                  <button type="button" data-testid="dual-link-gpt" class="table-action text-emerald-700 dark:text-emerald-300" @click="goToSinglePool('gpt', term.user_id)">
                    {{ t('admin.carpool.dual.gptLink') }}
                  </button>
                  <button type="button" data-testid="dual-link-gemini" class="table-action text-blue-700 dark:text-blue-300" @click="goToSinglePool('gemini', term.user_id)">
                    {{ t('admin.carpool.dual.geminiLink') }}
                  </button>
                </div>
              </td>
            </tr>
          </tbody>
        </table>
        <EmptyState v-if="terms.length === 0" :title="t('admin.carpool.dual.empty')" />
      </div>

      <div v-else class="overflow-x-auto">
        <table class="min-w-[960px] w-full text-left text-sm">
          <thead class="table-head">
            <tr>
              <th>{{ t('admin.carpool.plans.code') }}</th>
              <th>{{ t('admin.carpool.plans.name') }}</th>
              <th>{{ t('admin.carpool.plans.priceCny') }}</th>
              <th>{{ t('admin.carpool.dual.plans.perSideWeeklyUsd') }}</th>
              <th>{{ t('admin.carpool.plans.duration') }}</th>
              <th>{{ t('admin.carpool.plans.boostUsd') }}</th>
              <th>{{ t('admin.carpool.plans.defaultConcurrency') }}</th>
              <th>{{ t('admin.carpool.plans.version') }}</th>
              <th>{{ t('admin.carpool.columns.action') }}</th>
            </tr>
          </thead>
          <tbody class="table-body">
            <tr v-for="plan in plans" :key="plan.plan_id">
              <td class="font-mono">{{ plan.code }}</td>
              <td>{{ plan.name }}</td>
              <td class="font-mono">¥{{ money(plan.list_price_cny) }}</td>
              <td class="font-mono">${{ money(plan.weekly_quota_usd) }} × 2</td>
              <td class="font-mono">{{ plan.duration_days }}</td>
              <td class="font-mono">${{ money(plan.boost_amount_usd) }} × {{ plan.boost_count }}</td>
              <td class="font-mono">{{ defaultDualConcurrency(plan) }}</td>
              <td>{{ plan.version }}</td>
              <td>
                <button type="button" data-testid="dual-edit-plan-btn" class="table-action" @click="openPlanVersion(plan)">
                  {{ t('admin.carpool.actions.editPlan') }}
                </button>
              </td>
            </tr>
          </tbody>
        </table>
      </div>

      <Pagination
        v-if="activeTab === 'terms' && pagination.total > 0"
        :page="pagination.page"
        :page-size="pagination.page_size"
        :total="pagination.total"
        @update:page="changePage"
      />
    </div>

    <BaseDialog :show="!!renewTarget" :title="t('admin.carpool.actions.renew')" @close="closeRenew">
      <form class="space-y-4" data-testid="dual-renew-form" @submit.prevent="submitRenew">
        <div>
          <label class="input-label">{{ t('admin.carpool.fields.plan') }}</label>
          <Select v-model="renewForm.plan_id" :options="planOptions" />
        </div>
        <div>
          <label class="input-label">{{ t('admin.carpool.fields.notes') }}</label>
          <input v-model.trim="renewForm.notes" class="input" />
        </div>
        <p v-if="modalError" role="alert" class="text-sm text-red-600 dark:text-red-400">{{ modalError }}</p>
        <div class="flex justify-end gap-2">
          <button type="button" class="btn btn-secondary" @click="closeRenew">{{ t('common.cancel') }}</button>
          <button type="submit" class="btn btn-primary" :disabled="submitting || renewForm.plan_id === null">
            {{ t('admin.carpool.actions.renew') }}
          </button>
        </div>
      </form>
    </BaseDialog>

    <BaseDialog
      :show="!!concurrencyTarget"
      :title="`${t('admin.carpool.dual.badge')} · ${t('admin.carpool.concurrency.title')}`"
      :show-close-button="!submitting"
      :close-on-escape="!submitting"
      @close="!submitting && closeConcurrency()"
    >
      <form v-if="concurrencyTarget" class="space-y-4" data-testid="dual-concurrency-form" @submit.prevent="submitConcurrency">
        <div class="rounded-lg bg-gray-50 p-3 text-sm text-gray-600 dark:bg-dark-800 dark:text-gray-300">
          <p class="break-all font-medium text-gray-900 dark:text-white">
            {{ userLabel(concurrencyTarget) }}<span v-if="concurrencyTarget.user_email"> · #{{ concurrencyTarget.user_id }}</span>
          </p>
        </div>
        <label class="block">
          <span class="input-label">{{ t('admin.carpool.concurrency.label') }}</span>
          <input
            v-model.number="concurrencyValue"
            data-testid="dual-concurrency-input"
            type="number"
            min="1"
            step="1"
            class="input"
            required
            :disabled="submitting"
          />
          <p class="input-hint">{{ t('admin.carpool.concurrency.dualHint') }}</p>
        </label>
        <p v-if="modalError" role="alert" class="text-sm text-red-600 dark:text-red-400">{{ modalError }}</p>
        <div class="flex justify-end gap-2">
          <button type="button" class="btn btn-secondary" :disabled="submitting" @click="closeConcurrency">{{ t('common.cancel') }}</button>
          <button type="submit" class="btn btn-primary" :disabled="submitting || !validConcurrency">
            {{ submitting ? t('common.submitting') : t('common.save') }}
          </button>
        </div>
      </form>
    </BaseDialog>

    <BaseDialog :show="!!paymentTarget" :title="t('admin.carpool.actions.payment')" width="wide" @close="closePayment">
      <div class="space-y-5">
        <div v-if="payments.length" class="max-h-48 overflow-auto">
          <table class="w-full text-left text-sm">
            <thead class="table-head">
              <tr>
                <th>{{ t('admin.carpool.payment.kind') }}</th>
                <th>{{ t('admin.carpool.payment.amountCny') }}</th>
                <th>{{ t('admin.carpool.payment.paidAt') }}</th>
                <th>{{ t('admin.carpool.payment.channel') }}</th>
              </tr>
            </thead>
            <tbody class="table-body">
              <tr v-for="item in payments" :key="item.id">
                <td>{{ t(`admin.carpool.payment.${item.payment_kind}`) }}</td>
                <td class="font-mono">¥{{ money(item.amount_cny) }}</td>
                <td>{{ date(item.paid_at) }}</td>
                <td>{{ item.channel }}</td>
              </tr>
            </tbody>
          </table>
        </div>
        <form class="grid gap-4 sm:grid-cols-2" data-testid="dual-payment-form" @submit.prevent="submitPayment">
          <div>
            <label class="input-label">{{ t('admin.carpool.payment.kind') }}</label>
            <Select v-model="paymentForm.payment_kind" :options="paymentKindOptions" />
          </div>
          <div>
            <label class="input-label">{{ t('admin.carpool.payment.amountCny') }}</label>
            <input v-model="paymentForm.amount_cny" type="number" min="0.01" step="0.01" class="input" required />
          </div>
          <div>
            <label class="input-label">{{ t('admin.carpool.payment.paidAt') }}</label>
            <input v-model="paymentForm.paid_at" type="datetime-local" class="input" required />
          </div>
          <div>
            <label class="input-label">{{ t('admin.carpool.payment.channel') }}</label>
            <input v-model.trim="paymentForm.channel" class="input" required />
          </div>
          <div>
            <label class="input-label">{{ t('admin.carpool.payment.orderNo') }}</label>
            <input v-model.trim="paymentForm.external_order_no" class="input" />
          </div>
          <div>
            <label class="input-label">{{ t('admin.carpool.payment.notes') }}</label>
            <input v-model.trim="paymentForm.notes" class="input" />
          </div>
          <p v-if="modalError" role="alert" class="text-sm text-red-600 dark:text-red-400 sm:col-span-2">{{ modalError }}</p>
          <div class="flex justify-end gap-2 sm:col-span-2">
            <button type="button" class="btn btn-secondary" @click="closePayment">{{ t('common.cancel') }}</button>
            <button type="submit" class="btn btn-primary" :disabled="submitting">{{ t('common.save') }}</button>
          </div>
        </form>
      </div>
    </BaseDialog>

    <BaseDialog :show="!!terminateTarget" :title="t('admin.carpool.terminate.title')" @close="closeTerminate">
      <form class="space-y-4" data-testid="dual-terminate-form" @submit.prevent="submitTerminate">
        <p class="text-sm text-amber-700 dark:text-amber-300">{{ t('admin.carpool.dual.terminateWarning') }}</p>
        <div>
          <label class="input-label">{{ t('admin.carpool.terminate.reason') }}</label>
          <textarea v-model.trim="terminateReason" class="input min-h-24" required />
        </div>
        <p v-if="modalError" role="alert" class="text-sm text-red-600 dark:text-red-400">{{ modalError }}</p>
        <div class="flex justify-end gap-2">
          <button type="button" class="btn btn-secondary" @click="closeTerminate">{{ t('common.cancel') }}</button>
          <button type="submit" class="btn btn-danger" :disabled="submitting">{{ t('admin.carpool.terminate.confirm') }}</button>
        </div>
      </form>
    </BaseDialog>

    <BaseDialog :show="!!planVersionTarget" :title="t('admin.carpool.actions.editPlan')" @close="closePlanVersion">
      <form class="grid gap-4 sm:grid-cols-2" data-testid="dual-plan-form" @submit.prevent="submitPlanVersion">
        <div>
          <label class="input-label">{{ t('admin.carpool.plans.name') }}</label>
          <input v-model.trim="planForm.name" class="input" required />
        </div>
        <div>
          <label class="input-label">{{ t('admin.carpool.plans.priceCny') }}</label>
          <input v-model="planForm.list_price_cny" type="number" step="0.01" min="0" class="input" required />
        </div>
        <div>
          <label class="input-label">{{ t('admin.carpool.dual.plans.perSideWeeklyUsd') }}</label>
          <input v-model="planForm.weekly_quota_usd" type="number" step="0.00000001" min="0" class="input" required />
          <p class="input-hint">{{ t('admin.carpool.dual.plans.perSideHint') }}</p>
        </div>
        <div>
          <label class="input-label">{{ t('admin.carpool.plans.ratio') }}</label>
          <input v-model="planForm.boost_ratio" type="number" step="0.00000001" class="input" disabled />
        </div>
        <div>
          <label class="input-label">{{ t('admin.carpool.plans.count') }}</label>
          <input v-model.number="planForm.boost_count" type="number" min="0" max="3" step="1" class="input" required />
        </div>
        <div>
          <label class="input-label">{{ t('admin.carpool.plans.defaultConcurrency') }}</label>
          <input v-model.number="planForm.default_concurrency" data-testid="dual-plan-default-concurrency" type="number" min="1" step="1" class="input" required /><p class="input-hint">{{ t('admin.productConfig.gptHint') }}</p>
        </div>
        <label class="flex items-center gap-2 self-end pb-2 text-sm sm:col-span-2">
          <input v-model="planForm.enabled" type="checkbox" />{{ t('admin.carpool.plans.enabled') }}
        </label>
        <p v-if="modalError" role="alert" class="text-sm text-red-600 dark:text-red-400 sm:col-span-2">{{ modalError }}</p>
        <div class="flex justify-end gap-2 sm:col-span-2">
          <button type="button" class="btn btn-secondary" @click="closePlanVersion">{{ t('common.cancel') }}</button>
          <button type="submit" class="btn btn-primary" :disabled="submitting">{{ t('common.save') }}</button>
        </div>
      </form>
    </BaseDialog>
  </AppLayout>
</template>

<script setup lang="ts">
import { computed, reactive, ref, watch } from 'vue'
import { useI18n } from 'vue-i18n'
import { useRoute, useRouter } from 'vue-router'
import AppLayout from '@/components/layout/AppLayout.vue'
import BaseDialog from '@/components/common/BaseDialog.vue'
import EmptyState from '@/components/common/EmptyState.vue'
import LoadingSpinner from '@/components/common/LoadingSpinner.vue'
import Pagination from '@/components/common/Pagination.vue'
import Select from '@/components/common/Select.vue'
import Icon from '@/components/icons/Icon.vue'
import { adminAPI } from '@/api/admin'
import { useAppStore } from '@/stores/app'
import { adminBoostTotal, formatCarpoolAmount } from '@/utils/carpool'
import type { CarpoolDualAdminTerm, CarpoolPaymentKind, CarpoolPaymentRecord, CarpoolPlan } from '@/types/carpool'

type Tab = 'terms' | 'plans'

const { t } = useI18n()
const router = useRouter()
const route = useRoute()
const appStore = useAppStore()

function parseQueryUserId(raw: unknown): number | null {
  const value = Array.isArray(raw) ? raw[0] : raw
  if (typeof value !== 'string' && typeof value !== 'number') return null
  const parsed = Number(value)
  return Number.isInteger(parsed) && parsed >= 1 ? parsed : null
}

const activeTab = ref<Tab>('terms')
const loading = ref(false)
const loadError = ref(false)
const submitting = ref(false)
const terms = ref<CarpoolDualAdminTerm[]>([])
const plans = ref<CarpoolPlan[]>([])
const filters = reactive<{ user_id: number | null; status: string }>({
  user_id: parseQueryUserId(route?.query?.user_id),
  status: '',
})
const pagination = reactive({ page: 1, page_size: 20, total: 0 })
let activeLoadGeneration = 0

const tabs = computed(() => (['terms', 'plans'] as Tab[]).map((key) => ({ key, label: t(`admin.carpool.tabs.${key}`) })))
const statusOptions = computed(() => [
  { value: '', label: t('admin.carpool.filters.allStatuses') },
  ...['pending', 'active', 'expired', 'terminated'].map((value) => ({ value, label: status(value) })),
])
const planOptions = computed(() =>
  plans.value
    .filter((plan) => plan.enabled)
    .map((plan) => ({
      value: plan.plan_id,
      label: t('admin.carpool.dual.planOption', {
        name: plan.name,
        price: money(plan.list_price_cny),
        quota: money(plan.weekly_quota_usd),
        concurrency: defaultDualConcurrency(plan),
      }),
    }))
)
const paymentKindOptions = computed(() =>
  (['payment', 'refund'] as CarpoolPaymentKind[]).map((value) => ({ value, label: t(`admin.carpool.payment.${value}`) }))
)

function key() {
  return typeof crypto !== 'undefined' && crypto.randomUUID
    ? crypto.randomUUID()
    : `dual-carpool-${Date.now()}-${Math.random().toString(36).slice(2)}`
}
function money(value?: string | null) {
  return formatCarpoolAmount(value)
}
function date(value: string) {
  return new Intl.DateTimeFormat(undefined, {
    timeZone: 'Asia/Shanghai',
    month: '2-digit',
    day: '2-digit',
    hour: '2-digit',
    minute: '2-digit',
    hour12: false,
  }).format(new Date(value))
}
function userLabel(record: { user_id: number; user_email?: string }) {
  return record.user_email || `#${record.user_id}`
}
function shanghai(value: string) {
  return new Date(`${value}:00+08:00`).toISOString()
}
function status(value: string) {
  const i18nKey = `admin.carpool.status.${value}`
  const translated = t(i18nKey)
  return translated === i18nKey ? value : translated
}
function errorMessage(error: unknown) {
  return typeof error === 'object' && error !== null && 'message' in error
    ? String(error.message)
    : t('admin.carpool.saveFailed')
}
function defaultDualConcurrency(plan: CarpoolPlan): number {
  if (typeof plan.default_concurrency === 'number' && Number.isInteger(plan.default_concurrency) && plan.default_concurrency >= 1) {
    return plan.default_concurrency
  }
  return plan.code === 'four_seat' ? 3 : 4
}
function goToSinglePool(pool: 'gpt' | 'gemini', userId: number) {
  void router.push({
    path: pool === 'gemini' ? '/admin/gemini-carpool' : '/admin/carpool',
    query: { user_id: String(userId) },
  })
}

async function loadActive() {
  const requestGeneration = ++activeLoadGeneration
  const requestedTab = activeTab.value
  const requestedUserID = filters.user_id ?? undefined
  const requestedStatus = filters.status || undefined
  const requestedPagination = { page: pagination.page, page_size: pagination.page_size }
  loading.value = true
  loadError.value = false
  try {
    const planData = plans.value.length === 0 || requestedTab === 'plans'
      ? await adminAPI.dualCarpool.listPlans()
      : null
    const termsData = requestedTab === 'terms'
      ? await adminAPI.dualCarpool.listDualTerms({
          ...requestedPagination,
          user_id: requestedUserID,
          status: requestedStatus,
        })
      : null
    if (requestGeneration !== activeLoadGeneration || activeTab.value !== requestedTab) return
    if (planData) plans.value = planData
    if (termsData) {
      terms.value = termsData.items
      pagination.total = termsData.total
    }
  } catch (error) {
    if (requestGeneration === activeLoadGeneration) {
      loadError.value = true
      console.error('Failed to load dual carpool admin data:', error)
    }
  } finally {
    if (requestGeneration === activeLoadGeneration) loading.value = false
  }
}

function switchTab(tab: Tab) {
  activeTab.value = tab
  void loadActive()
}
function applyFilters() {
  pagination.page = 1
  void loadActive()
}
function clearFilters() {
  filters.user_id = null
  filters.status = ''
  applyFilters()
}
function changePage(page: number) {
  pagination.page = page
  void loadActive()
}

const modalError = ref('')
let modalGeneration = 0
let paymentGeneration = 0
function beginModalAction() {
  modalGeneration += 1
  paymentGeneration += 1
  submitting.value = false
  modalError.value = ''
}
function invalidateModalAction() {
  modalGeneration += 1
  paymentGeneration += 1
  submitting.value = false
  modalError.value = ''
}

const renewTarget = ref<CarpoolDualAdminTerm | null>(null)
const renewForm = reactive<{ plan_id: number | null; notes: string }>({ plan_id: null, notes: '' })
let renewKey = ''
let renewRequestFingerprint = ''
function openRenew(term: CarpoolDualAdminTerm) {
  beginModalAction()
  renewTarget.value = term
  renewForm.plan_id = plans.value.find((plan) => plan.enabled && plan.code === term.plan_snapshot.code)?.plan_id ?? null
  renewForm.notes = ''
  renewKey = key()
  renewRequestFingerprint = ''
}
function closeRenew() {
  invalidateModalAction()
  renewTarget.value = null
}
async function submitRenew() {
  const target = renewTarget.value
  const planID = renewForm.plan_id
  if (!target || planID === null || submitting.value) return
  const requestGeneration = modalGeneration
  const request = { plan_id: planID, notes: renewForm.notes || null, payment: null }
  const fingerprint = JSON.stringify([target.id, request])
  if (renewRequestFingerprint && renewRequestFingerprint !== fingerprint) renewKey = key()
  renewRequestFingerprint = fingerprint
  const requestKey = renewKey
  submitting.value = true
  modalError.value = ''
  try {
    await adminAPI.dualCarpool.renewDualTerm(target.id, request, requestKey)
    if (requestGeneration === modalGeneration && renewTarget.value?.id === target.id) {
      closeRenew()
      appStore.showSuccess(t('admin.carpool.actions.renew'))
      await loadActive()
    }
  } catch (error) {
    if (requestGeneration === modalGeneration && renewTarget.value?.id === target.id) {
      modalError.value = errorMessage(error)
    }
  } finally {
    if (requestGeneration === modalGeneration) submitting.value = false
  }
}

const concurrencyTarget = ref<CarpoolDualAdminTerm | null>(null)
const concurrencyValue = ref<number>(3)
const validConcurrency = computed(() => Number.isInteger(concurrencyValue.value) && concurrencyValue.value >= 1)
function openConcurrency(term: CarpoolDualAdminTerm) {
  beginModalAction()
  concurrencyTarget.value = term
  const fallback = defaultDualConcurrency(term.plan_snapshot)
  concurrencyValue.value = Number.isInteger(term.user_concurrency) && term.user_concurrency >= 1
    ? term.user_concurrency
    : fallback
}
function closeConcurrency() {
  invalidateModalAction()
  concurrencyTarget.value = null
}
async function submitConcurrency() {
  const target = concurrencyTarget.value
  if (!target || submitting.value || !validConcurrency.value) return
  const requestGeneration = modalGeneration
  const value = concurrencyValue.value
  const isCurrent = () => requestGeneration === modalGeneration && concurrencyTarget.value?.id === target.id
  submitting.value = true
  modalError.value = ''
  try {
    await adminAPI.dualCarpool.updateUserConcurrency(target.user_id, value)
    if (!isCurrent()) return
    closeConcurrency()
    appStore.showSuccess(t('admin.carpool.concurrency.saved', { user: target.user_id, value: String(value) }))
    await loadActive()
  } catch (error) {
    if (isCurrent()) modalError.value = errorMessage(error)
  } finally {
    if (requestGeneration === modalGeneration) submitting.value = false
  }
}

const paymentTarget = ref<CarpoolDualAdminTerm | null>(null)
const payments = ref<CarpoolPaymentRecord[]>([])
const paymentForm = reactive({
  payment_kind: 'payment' as CarpoolPaymentKind,
  amount_cny: '',
  paid_at: '',
  channel: 'manual',
  external_order_no: '',
  notes: '',
})
let paymentKey = ''
let paymentRequestFingerprint = ''
async function openPayment(term: CarpoolDualAdminTerm) {
  beginModalAction()
  const requestGeneration = paymentGeneration
  paymentTarget.value = term
  paymentKey = key()
  paymentRequestFingerprint = ''
  payments.value = []
  Object.assign(paymentForm, {
    payment_kind: 'payment',
    amount_cny: '',
    paid_at: '',
    channel: 'manual',
    external_order_no: '',
    notes: '',
  })
  try {
    const items = (await adminAPI.dualCarpool.listDualPayments(term.id, { page: 1, page_size: 50 })).items
    if (requestGeneration === paymentGeneration && paymentTarget.value?.id === term.id) {
      payments.value = items
    }
  } catch (error) {
    if (requestGeneration === paymentGeneration && paymentTarget.value?.id === term.id) {
      modalError.value = errorMessage(error)
    }
  }
}
function closePayment() {
  invalidateModalAction()
  paymentTarget.value = null
  payments.value = []
  Object.assign(paymentForm, {
    payment_kind: 'payment',
    amount_cny: '',
    paid_at: '',
    channel: 'manual',
    external_order_no: '',
    notes: '',
  })
}
async function submitPayment() {
  const target = paymentTarget.value
  if (!target || submitting.value) return
  const requestGeneration = paymentGeneration
  const request = {
    amount_cny: String(paymentForm.amount_cny),
    payment_kind: paymentForm.payment_kind,
    paid_at: shanghai(paymentForm.paid_at),
    channel: paymentForm.channel,
    external_order_no: paymentForm.external_order_no || null,
    notes: paymentForm.notes || null,
  }
  const fingerprint = JSON.stringify([target.id, request])
  if (paymentRequestFingerprint && paymentRequestFingerprint !== fingerprint) paymentKey = key()
  paymentRequestFingerprint = fingerprint
  const requestKey = paymentKey
  submitting.value = true
  modalError.value = ''
  try {
    await adminAPI.dualCarpool.addDualPayment(target.id, request, requestKey)
    if (requestGeneration === paymentGeneration && paymentTarget.value?.id === target.id) {
      closePayment()
      appStore.showSuccess(t('admin.carpool.payment.saved'))
      await loadActive()
    }
  } catch (error) {
    if (requestGeneration === paymentGeneration && paymentTarget.value?.id === target.id) {
      modalError.value = errorMessage(error)
    }
  } finally {
    if (requestGeneration === paymentGeneration) submitting.value = false
  }
}

const terminateTarget = ref<CarpoolDualAdminTerm | null>(null)
const terminateReason = ref('')
let terminateKey = ''
let terminateRequestFingerprint = ''
function openTerminate(term: CarpoolDualAdminTerm) {
  beginModalAction()
  terminateTarget.value = term
  terminateReason.value = ''
  terminateKey = key()
  terminateRequestFingerprint = ''
}
function closeTerminate() {
  invalidateModalAction()
  terminateTarget.value = null
}
async function submitTerminate() {
  const target = terminateTarget.value
  const reason = terminateReason.value
  if (!target || !reason || submitting.value) return
  const requestGeneration = modalGeneration
  const fingerprint = JSON.stringify([target.id, reason])
  if (terminateRequestFingerprint && terminateRequestFingerprint !== fingerprint) terminateKey = key()
  terminateRequestFingerprint = fingerprint
  const requestKey = terminateKey
  submitting.value = true
  modalError.value = ''
  try {
    await adminAPI.dualCarpool.terminateDualTerm(target.id, reason, requestKey)
    if (requestGeneration === modalGeneration && terminateTarget.value?.id === target.id) {
      closeTerminate()
      await loadActive()
    }
  } catch (error) {
    if (requestGeneration === modalGeneration && terminateTarget.value?.id === target.id) {
      modalError.value = errorMessage(error)
    }
  } finally {
    if (requestGeneration === modalGeneration) submitting.value = false
  }
}

const planVersionTarget = ref<CarpoolPlan | null>(null)
const planForm = reactive({
  name: '',
  list_price_cny: '',
  weekly_quota_usd: '',
  boost_ratio: '0.10000000',
  boost_count: 2,
  default_concurrency: 3,
  enabled: true,
})
let planKey = ''
let planRequestFingerprint = ''
function openPlanVersion(plan: CarpoolPlan) {
  beginModalAction()
  planVersionTarget.value = plan
  Object.assign(planForm, {
    name: plan.name,
    list_price_cny: plan.list_price_cny,
    weekly_quota_usd: plan.weekly_quota_usd,
    boost_ratio: plan.boost_ratio || '0.10000000',
    boost_count: plan.boost_count,
    default_concurrency: defaultDualConcurrency(plan),
    enabled: plan.enabled,
  })
  planKey = key()
  planRequestFingerprint = ''
}
function closePlanVersion() {
  invalidateModalAction()
  planVersionTarget.value = null
}
async function submitPlanVersion() {
  const target = planVersionTarget.value
  if (!target || submitting.value || !Number.isInteger(planForm.default_concurrency) || planForm.default_concurrency < 1) return
  const requestGeneration = modalGeneration
  const request = {
    name: planForm.name,
    list_price_cny: String(planForm.list_price_cny),
    weekly_quota_usd: String(planForm.weekly_quota_usd),
    boost_ratio: String(planForm.boost_ratio),
    boost_count: planForm.boost_count,
    default_concurrency: planForm.default_concurrency,
    enabled: planForm.enabled,
  }
  const fingerprint = JSON.stringify([target.plan_id, request])
  if (planRequestFingerprint && planRequestFingerprint !== fingerprint) planKey = key()
  planRequestFingerprint = fingerprint
  const requestKey = planKey
  submitting.value = true
  modalError.value = ''
  try {
    await adminAPI.dualCarpool.createPlanVersion(target.plan_id, request, requestKey)
    if (requestGeneration === modalGeneration && planVersionTarget.value?.plan_id === target.plan_id) {
      closePlanVersion()
      appStore.showSuccess(t('admin.carpool.plans.saved'))
      await loadActive()
    }
  } catch (error) {
    if (requestGeneration === modalGeneration && planVersionTarget.value?.plan_id === target.plan_id) {
      modalError.value = errorMessage(error)
    }
  } finally {
    if (requestGeneration === modalGeneration) submitting.value = false
  }
}

watch(() => route?.query?.user_id, (raw) => {
  const nextUserId = parseQueryUserId(raw)
  if (nextUserId !== filters.user_id) {
    filters.user_id = nextUserId
    applyFilters()
  }
})

void loadActive()
</script>

<style scoped>
.table-head { @apply border-y border-gray-200 bg-gray-50 text-xs text-gray-500 dark:border-dark-700 dark:bg-dark-800; }
.table-head th { @apply whitespace-nowrap px-3 py-3 font-medium; }
.table-body { @apply divide-y divide-gray-100 dark:divide-dark-700; }
.table-body td { @apply px-3 py-3 text-gray-700 dark:text-gray-200; }
.status-pill { @apply inline-flex whitespace-nowrap rounded-full bg-gray-100 px-2 py-1 text-xs font-medium text-gray-700 dark:bg-dark-700 dark:text-gray-200; }
.table-action { @apply whitespace-nowrap rounded px-2 py-1 text-xs font-medium text-primary-700 hover:bg-primary-50 focus:outline-none focus-visible:ring-2 focus-visible:ring-primary-500 dark:text-primary-300 dark:hover:bg-primary-900/20; }
.dual-carpool .btn-primary {
  @apply bg-gradient-to-r from-indigo-600 to-blue-600 text-white hover:brightness-110;
}
</style>
