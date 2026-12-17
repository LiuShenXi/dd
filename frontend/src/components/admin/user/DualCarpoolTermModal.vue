<template>
  <BaseDialog :show="show" :title="t('admin.carpool.dual.userDialogTitle', { user: user?.email ?? '' })" width="wide" @close="emit('close')">
    <div v-if="loading" class="flex min-h-48 items-center justify-center"><LoadingSpinner /></div>
    <div v-else-if="loadError" class="py-10 text-center">
      <p class="text-sm text-red-600 dark:text-red-400">{{ t('admin.carpool.loadFailed') }}</p>
      <button type="button" class="btn btn-secondary mt-4" @click="load">{{ t('carpool.retry') }}</button>
    </div>
    <div v-else class="space-y-5">
      <section v-if="relevantTerm" class="border-b border-gray-200 pb-5 dark:border-dark-700" data-testid="dual-current-term">
        <div class="flex flex-wrap items-start justify-between gap-3">
          <div>
            <p class="text-xs font-medium uppercase text-gray-500 dark:text-gray-400">{{ t('admin.carpool.dual.currentTerm') }}</p>
            <p class="mt-1 text-base font-semibold text-gray-900 dark:text-white">{{ relevantTerm.plan_snapshot.name }}</p>
            <p class="mt-1 text-xs text-gray-500 dark:text-gray-400">{{ formatDate(relevantTerm.starts_at) }} - {{ formatDate(relevantTerm.expires_at) }}</p>
          </div>
          <span class="rounded-full bg-indigo-100 px-2.5 py-1 text-xs font-medium text-indigo-700 dark:bg-indigo-900/40 dark:text-indigo-300">
            {{ termStatus(relevantTerm.status) }}
          </span>
        </div>
        <div class="mt-4 grid grid-cols-2 gap-3 text-sm sm:grid-cols-4">
          <div>
            <p class="text-xs text-gray-500">{{ t('admin.carpool.dual.columns.gptQuota') }}</p>
            <p class="mt-1 font-mono text-gray-900 dark:text-white">
              <template v-if="relevantTerm.gpt_term">
                ${{ money(relevantTerm.gpt_term.current_cycle?.available_usd) }} · {{ relevantTerm.gpt_term.boost_remaining }}/{{ adminBoostTotal(relevantTerm.gpt_term) }}
              </template>
              <span v-else>-</span>
            </p>
          </div>
          <div>
            <p class="text-xs text-gray-500">{{ t('admin.carpool.dual.columns.geminiQuota') }}</p>
            <p class="mt-1 font-mono text-gray-900 dark:text-white">
              <template v-if="relevantTerm.gemini_term">
                ${{ money(relevantTerm.gemini_term.current_cycle?.available_usd) }} · {{ relevantTerm.gemini_term.boost_remaining }}/{{ adminBoostTotal(relevantTerm.gemini_term) }}
              </template>
              <span v-else>-</span>
            </p>
          </div>
          <div>
            <p class="text-xs text-gray-500">{{ t('admin.carpool.dual.columns.concurrency') }}</p>
            <p class="mt-1 font-mono text-gray-900 dark:text-white">{{ relevantTerm.user_concurrency }}</p>
          </div>
          <div>
            <p class="text-xs text-gray-500">{{ t('admin.carpool.columns.netPaidCny') }}</p>
            <p class="mt-1 font-mono text-gray-900 dark:text-white">¥{{ money(relevantTerm.payment_net_cny) }}</p>
          </div>
        </div>
        <div class="mt-4 flex flex-wrap gap-2">
          <button v-if="relevantTerm.status === 'active'" type="button" class="btn btn-secondary" @click="startRenew">{{ t('admin.carpool.actions.renew') }}</button>
          <button v-if="relevantTerm.status === 'expired' || relevantTerm.status === 'terminated'" type="button" class="btn btn-secondary" @click="startOpen">{{ t('admin.carpool.actions.open') }}</button>
          <button type="button" class="btn btn-secondary" @click="router.push('/admin/dual-carpool'); emit('close')">{{ t('admin.carpool.dual.openManagement') }}</button>
        </div>
      </section>

      <form v-if="!relevantTerm || formMode === 'renew' || formMode === 'open'" class="space-y-5" @submit.prevent="submit">
        <div class="grid gap-4 sm:grid-cols-2">
          <div class="sm:col-span-2">
            <label class="input-label">{{ t('admin.carpool.fields.plan') }}</label>
            <Select v-model="selectedPlanId" :options="planOptions" />
          </div>
          <div v-if="formMode === 'open'">
            <label class="input-label">{{ t('admin.carpool.dual.fields.gptGroup') }}</label>
            <Select v-model="selectedGptGroupId" :options="gptGroupOptions" />
          </div>
          <div v-if="formMode === 'open'">
            <label class="input-label">{{ t('admin.carpool.dual.fields.geminiGroup') }}</label>
            <Select v-model="selectedGeminiGroupId" :options="geminiGroupOptions" />
          </div>
          <div v-if="formMode === 'open'">
            <label class="input-label">{{ t('admin.carpool.fields.startsAt') }}</label>
            <input v-model="startsAtLocal" type="datetime-local" class="input" />
            <p class="input-hint">{{ t('admin.carpool.fields.startsAtHint') }}</p>
          </div>
          <div :class="formMode === 'renew' ? 'sm:col-span-2' : ''">
            <label class="input-label">{{ t('admin.carpool.fields.notes') }}</label>
            <input v-model.trim="notes" type="text" class="input" />
          </div>
        </div>

        <label class="flex items-center gap-2 text-sm font-medium text-gray-700 dark:text-gray-200">
          <input v-model="recordPayment" type="checkbox" class="h-4 w-4 rounded border-gray-300 text-primary-600" />
          {{ t('admin.carpool.payment.recordNow') }}
        </label>
        <div v-if="recordPayment" class="grid gap-4 border-l-2 border-emerald-300 pl-4 sm:grid-cols-2 lg:grid-cols-3 dark:border-emerald-700">
          <div>
            <label class="input-label">{{ t('admin.carpool.payment.amountCny') }}</label>
            <input v-model="payment.amount_cny" type="number" min="0.01" step="0.01" class="input" required @input="paymentAmountDirty = true" />
          </div>
          <div>
            <label class="input-label">{{ t('admin.carpool.payment.paidAt') }}</label>
            <input v-model="payment.paid_at" type="datetime-local" class="input" required />
          </div>
          <div>
            <label class="input-label">{{ t('admin.carpool.payment.channel') }}</label>
            <input v-model.trim="payment.channel" type="text" class="input" required />
          </div>
          <div>
            <label class="input-label">{{ t('admin.carpool.payment.orderNo') }}</label>
            <input v-model.trim="payment.external_order_no" type="text" class="input" />
          </div>
          <div class="sm:col-span-2">
            <label class="input-label">{{ t('admin.carpool.payment.notes') }}</label>
            <input v-model.trim="payment.notes" type="text" class="input" />
          </div>
        </div>

        <div class="flex flex-wrap gap-2">
          <button type="button" class="btn btn-secondary" :disabled="previewing || !canPreview" @click="requestPreview">
            <Icon name="eye" size="sm" />{{ previewing ? t('admin.carpool.preview.loading') : t('admin.carpool.preview.action') }}
          </button>
        </div>

        <section v-if="preview" class="border-y border-gray-200 py-4 dark:border-dark-700" data-testid="dual-preview-panel">
          <div class="flex flex-wrap items-center justify-between gap-2">
            <h4 class="text-sm font-semibold text-gray-900 dark:text-white">{{ t('admin.carpool.preview.title') }}</h4>
            <span class="text-xs text-gray-500">{{ t('admin.carpool.preview.serverCalculated', { date: formatDate(preview.calculated_at) }) }}</span>
          </div>
          <dl class="mt-3 grid gap-3 border-y border-gray-100 py-3 text-xs sm:grid-cols-2 lg:grid-cols-4 dark:border-dark-700">
            <div>
              <dt class="text-gray-500">{{ t('admin.carpool.preview.membershipPeriod') }}</dt>
              <dd class="mt-1 font-medium text-gray-900 dark:text-white">{{ formatDate(preview.starts_at) }} - {{ formatDate(preview.expires_at) }}</dd>
            </div>
            <div>
              <dt class="text-gray-500">{{ t('admin.carpool.dual.preview.gptWeeklyQuota') }}</dt>
              <dd class="mt-1 font-mono font-medium text-gray-900 dark:text-white">${{ money(preview.gpt_preview.plan.weekly_quota_usd) }}</dd>
            </div>
            <div>
              <dt class="text-gray-500">{{ t('admin.carpool.dual.preview.geminiWeeklyQuota') }}</dt>
              <dd class="mt-1 font-mono font-medium text-gray-900 dark:text-white">${{ money(preview.gemini_preview.plan.weekly_quota_usd) }}</dd>
            </div>
            <div data-testid="dual-preview-concurrency">
              <dt class="text-gray-500">{{ t('admin.carpool.dual.preview.autoConcurrency') }}</dt>
              <dd class="mt-1 font-mono font-semibold text-indigo-700 dark:text-indigo-300">{{ preview.default_concurrency }}</dd>
            </div>
          </dl>

          <div class="mt-3 grid gap-4 lg:grid-cols-2">
            <div v-if="preview.gpt_preview.cycles.length" class="overflow-x-auto">
              <p class="mb-1 text-xs font-medium text-gray-700 dark:text-gray-200">{{ t('admin.carpool.dual.preview.gptCycles') }}</p>
              <table class="min-w-full text-left text-xs">
                <thead class="text-gray-500">
                  <tr>
                    <th class="px-2 py-1.5">{{ t('admin.carpool.columns.cycle') }}</th>
                    <th class="px-2 py-1.5">{{ t('admin.carpool.columns.period') }}</th>
                    <th class="px-2 py-1.5">{{ t('admin.carpool.columns.baseQuotaUsd') }}</th>
                    <th class="px-2 py-1.5">{{ t('admin.carpool.columns.action') }}</th>
                  </tr>
                </thead>
                <tbody class="divide-y divide-gray-100 dark:divide-dark-700">
                  <tr v-for="cycle in preview.gpt_preview.cycles" :key="`gpt-${cycle.cycle_no}`">
                    <td class="px-2 py-1.5 font-medium">{{ cycle.cycle_no }}</td>
                    <td class="whitespace-nowrap px-2 py-1.5">{{ formatDate(cycle.starts_at) }} - {{ formatDate(cycle.ends_at) }}</td>
                    <td class="px-2 py-1.5 font-mono">${{ money(cycle.base_quota_usd) }}</td>
                    <td class="px-2 py-1.5">{{ previewAction(cycle.initial_action) }}</td>
                  </tr>
                </tbody>
              </table>
            </div>
            <div v-if="preview.gemini_preview.cycles.length" class="overflow-x-auto">
              <p class="mb-1 text-xs font-medium text-gray-700 dark:text-gray-200">{{ t('admin.carpool.dual.preview.geminiCycles') }}</p>
              <table class="min-w-full text-left text-xs">
                <thead class="text-gray-500">
                  <tr>
                    <th class="px-2 py-1.5">{{ t('admin.carpool.columns.cycle') }}</th>
                    <th class="px-2 py-1.5">{{ t('admin.carpool.columns.period') }}</th>
                    <th class="px-2 py-1.5">{{ t('admin.carpool.columns.baseQuotaUsd') }}</th>
                    <th class="px-2 py-1.5">{{ t('admin.carpool.columns.action') }}</th>
                  </tr>
                </thead>
                <tbody class="divide-y divide-gray-100 dark:divide-dark-700">
                  <tr v-for="cycle in preview.gemini_preview.cycles" :key="`gemini-${cycle.cycle_no}`">
                    <td class="px-2 py-1.5 font-medium">{{ cycle.cycle_no }}</td>
                    <td class="whitespace-nowrap px-2 py-1.5">{{ formatDate(cycle.starts_at) }} - {{ formatDate(cycle.ends_at) }}</td>
                    <td class="px-2 py-1.5 font-mono">${{ money(cycle.base_quota_usd) }}</td>
                    <td class="px-2 py-1.5">{{ previewAction(cycle.initial_action) }}</td>
                  </tr>
                </tbody>
              </table>
            </div>
          </div>

          <p v-for="warning in previewWarnings" :key="warning" class="mt-2 text-xs text-amber-700 dark:text-amber-300">{{ warning }}</p>
        </section>

        <p v-if="submitError" role="alert" class="text-sm text-red-600 dark:text-red-400">{{ submitError }}</p>
        <div class="flex justify-end gap-2 border-t border-gray-200 pt-4 dark:border-dark-700">
          <button v-if="formMode === 'renew' || (formMode === 'open' && relevantTerm)" type="button" class="btn btn-secondary" @click="formMode = 'view'">
            {{ t('common.cancel') }}
          </button>
          <button type="submit" class="btn btn-primary" :disabled="submitting || !canSubmit">
            {{ submitting ? t('common.saving') : formMode === 'renew' ? t('admin.carpool.actions.renew') : t('admin.carpool.actions.open') }}
          </button>
        </div>
      </form>
    </div>
  </BaseDialog>
</template>

<script setup lang="ts">
import { computed, reactive, ref, watch } from 'vue'
import { useI18n } from 'vue-i18n'
import { useRouter } from 'vue-router'
import BaseDialog from '@/components/common/BaseDialog.vue'
import LoadingSpinner from '@/components/common/LoadingSpinner.vue'
import Select from '@/components/common/Select.vue'
import Icon from '@/components/icons/Icon.vue'
import { adminAPI } from '@/api/admin'
import { adminBoostTotal, formatCarpoolAmount } from '@/utils/carpool'
import type { AdminUser, Group } from '@/types'
import type {
  CarpoolDualAdminTerm,
  CarpoolDualOpenTermRequest,
  CarpoolDualPreview,
  CarpoolDualPreviewRequest,
  CarpoolDualRenewTermRequest,
  CarpoolPaymentInput,
  CarpoolPlan,
} from '@/types/carpool'

const props = defineProps<{ show: boolean; user: AdminUser | null }>()
const emit = defineEmits<{ (event: 'close'): void; (event: 'success'): void }>()

const { t } = useI18n()
const router = useRouter()

const loading = ref(false)
const loadError = ref(false)
const submitting = ref(false)
const previewing = ref(false)
const submitError = ref('')
const plans = ref<CarpoolPlan[]>([])
const groups = ref<Group[]>([])
const terms = ref<CarpoolDualAdminTerm[]>([])
const preview = ref<CarpoolDualPreview | null>(null)
const formMode = ref<'view' | 'open' | 'renew'>('open')
const selectedPlanId = ref<number | null>(null)
const selectedGptGroupId = ref<number | null>(null)
const selectedGeminiGroupId = ref<number | null>(null)
const startsAtLocal = ref('')
const notes = ref('')
const recordPayment = ref(false)
const paymentAmountDirty = ref(false)

let operationKey = ''
let operationFingerprint = ''
let loadGeneration = 0
let previewGeneration = 0
let submitGeneration = 0

const payment = reactive({
  amount_cny: '',
  paid_at: '',
  channel: 'manual',
  external_order_no: '',
  notes: '',
})

const relevantTerm = computed(
  () => terms.value.find((term) => term.status === 'active' || term.status === 'pending') ?? terms.value[0] ?? null
)
const enabledPlans = computed(() => plans.value.filter((plan) => plan.enabled))
const planOptions = computed(() =>
  enabledPlans.value.map((plan) => ({
    value: plan.plan_id,
    label: t('admin.carpool.dual.planOption', {
      name: plan.name,
      price: money(plan.list_price_cny),
      quota: money(plan.weekly_quota_usd),
      concurrency: defaultDualConcurrency(plan),
    }),
  }))
)
const gptGroupOptions = computed(() =>
  groups.value
    .filter(
      (group) =>
        (group.subscription_type === 'carpool' || group.subscription_type === 'standard') &&
        group.platform === 'openai' &&
        group.status === 'active'
    )
    .map((group) => ({ value: group.id, label: group.name }))
)
const geminiGroupOptions = computed(() =>
  groups.value
    .filter(
      (group) =>
        (group.subscription_type === 'carpool' || group.subscription_type === 'standard') &&
        group.platform === 'gemini' &&
        group.status === 'active'
    )
    .map((group) => ({ value: group.id, label: group.name }))
)
const selectedPlan = computed(() => plans.value.find((plan) => plan.plan_id === selectedPlanId.value) ?? null)
const previewWarnings = computed(() => {
  if (!preview.value) return []
  return Array.from(new Set([...(preview.value.gpt_preview.warnings ?? []), ...(preview.value.gemini_preview.warnings ?? [])]))
})
const canPreview = computed(() => !!props.user && selectedPlanId.value !== null)
const canSubmit = computed(
  () =>
    canPreview.value &&
    (formMode.value === 'renew' || (selectedGptGroupId.value !== null && selectedGeminiGroupId.value !== null))
)

function createKey() {
  return typeof crypto !== 'undefined' && crypto.randomUUID
    ? crypto.randomUUID()
    : `dual-carpool-admin-${Date.now()}-${Math.random().toString(36).slice(2)}`
}
function money(value?: string | null) {
  return formatCarpoolAmount(value)
}
function formatDate(value: string) {
  return new Intl.DateTimeFormat(undefined, {
    timeZone: 'Asia/Shanghai',
    year: 'numeric',
    month: '2-digit',
    day: '2-digit',
    hour: '2-digit',
    minute: '2-digit',
    hour12: false,
  }).format(new Date(value))
}
function defaultDualConcurrency(plan: CarpoolPlan): number {
  if (typeof plan.default_concurrency === 'number' && Number.isInteger(plan.default_concurrency) && plan.default_concurrency >= 1) {
    return plan.default_concurrency
  }
  return plan.code === 'four_seat' ? 3 : 4
}
function localizedValue(namespace: string, value: string) {
  const key = `admin.carpool.${namespace}.${value}`
  const translated = t(key)
  return translated === key ? value : translated
}
function termStatus(status: string) {
  return localizedValue('status', status)
}
function previewAction(action: string) {
  return localizedValue('preview.initialAction', action)
}
function shanghaiInstant(value: string): string | null {
  return value ? new Date(`${value}:00+08:00`).toISOString() : null
}
function paymentInput(): CarpoolPaymentInput | null {
  if (!recordPayment.value) return null
  return {
    amount_cny: String(payment.amount_cny),
    payment_kind: 'payment',
    paid_at: shanghaiInstant(payment.paid_at)!,
    channel: payment.channel,
    external_order_no: payment.external_order_no || null,
    notes: payment.notes || null,
  }
}
function errorMessage(error: unknown): string {
  return typeof error === 'object' && error !== null && 'message' in error
    ? String(error.message)
    : t('admin.carpool.saveFailed')
}

function resetForm() {
  preview.value = null
  submitError.value = ''
  formMode.value = relevantTerm.value ? 'view' : 'open'
  startsAtLocal.value = ''
  notes.value = ''
  recordPayment.value = false
  operationKey = createKey()
  operationFingerprint = ''
  Object.assign(payment, { amount_cny: '', paid_at: '', channel: 'manual', external_order_no: '', notes: '' })
  paymentAmountDirty.value = false
  const defaultPlan = enabledPlans.value[0]
  selectedPlanId.value = defaultPlan?.plan_id ?? null
  payment.amount_cny = defaultPlan?.list_price_cny ?? ''
  selectedGptGroupId.value = gptGroupOptions.value[0]?.value ?? null
  selectedGeminiGroupId.value = geminiGroupOptions.value[0]?.value ?? null
}

async function load() {
  if (!props.user) return
  const userId = props.user.id
  const requestGeneration = ++loadGeneration
  terms.value = []
  resetForm()
  loading.value = true
  loadError.value = false
  try {
    const [planData, groupData, termData] = await Promise.all([
      adminAPI.dualCarpool.listPlans(),
      adminAPI.groups.getAll(),
      adminAPI.dualCarpool.listDualTerms({ page: 1, page_size: 20, user_id: userId }),
    ])
    if (requestGeneration !== loadGeneration || !props.show || props.user?.id !== userId) return
    plans.value = planData
    groups.value = groupData
    terms.value = termData.items.sort((a, b) => Date.parse(b.starts_at) - Date.parse(a.starts_at))
    resetForm()
  } catch (error) {
    if (requestGeneration === loadGeneration) {
      loadError.value = true
      console.error('Failed to load user dual carpool:', error)
    }
  } finally {
    if (requestGeneration === loadGeneration) loading.value = false
  }
}

function startRenew() {
  formMode.value = 'renew'
  const planCode = relevantTerm.value?.plan_snapshot.code
  selectedPlanId.value = enabledPlans.value.find((plan) => plan.code === planCode)?.plan_id ?? null
  preview.value = null
  submitError.value = ''
  operationKey = createKey()
  operationFingerprint = ''
}

function startOpen() {
  resetForm()
  formMode.value = 'open'
  selectedGptGroupId.value =
    gptGroupOptions.value.find((group) => group.value === relevantTerm.value?.gpt_group_id)?.value ??
    gptGroupOptions.value[0]?.value ??
    null
  selectedGeminiGroupId.value =
    geminiGroupOptions.value.find((group) => group.value === relevantTerm.value?.gemini_group_id)?.value ??
    geminiGroupOptions.value[0]?.value ??
    null
}

function buildPreviewRequest(): CarpoolDualPreviewRequest | null {
  if (selectedPlanId.value === null) return null
  if (formMode.value === 'renew' && relevantTerm.value) {
    return {
      plan_id: selectedPlanId.value,
      renew_from_dual_term_id: relevantTerm.value.id,
      starts_at: relevantTerm.value.expires_at,
    }
  }
  return {
    plan_id: selectedPlanId.value,
    starts_at: shanghaiInstant(startsAtLocal.value),
  }
}

async function requestPreview() {
  if (!props.user || selectedPlanId.value === null) return
  const requestGeneration = ++previewGeneration
  const userId = props.user.id
  const request = buildPreviewRequest()
  if (!request) return
  const fingerprint = JSON.stringify(request)
  previewing.value = true
  submitError.value = ''
  try {
    const result = await adminAPI.dualCarpool.previewDualTerm(userId, request)
    const current = buildPreviewRequest()
    if (
      requestGeneration !== previewGeneration ||
      !props.show ||
      props.user?.id !== userId ||
      !current ||
      JSON.stringify(current) !== fingerprint
    ) {
      return
    }
    preview.value = result
  } catch (error) {
    if (requestGeneration === previewGeneration && props.show && props.user?.id === userId) {
      submitError.value = errorMessage(error)
      preview.value = null
    }
  } finally {
    if (requestGeneration === previewGeneration) previewing.value = false
  }
}

async function submit() {
  if (!props.user || selectedPlanId.value === null || !canSubmit.value || submitting.value) return
  const requestGeneration = ++submitGeneration
  const userId = props.user.id
  const renewalTermId = formMode.value === 'renew' ? relevantTerm.value?.id ?? null : null
  const renewalRequest: CarpoolDualRenewTermRequest | null = renewalTermId
    ? {
        plan_id: selectedPlanId.value,
        notes: notes.value || null,
        payment: paymentInput(),
      }
    : null
  const openingRequest: CarpoolDualOpenTermRequest | null = !renewalTermId
    ? {
        plan_id: selectedPlanId.value,
        gpt_group_id: selectedGptGroupId.value!,
        gemini_group_id: selectedGeminiGroupId.value!,
        starts_at: shanghaiInstant(startsAtLocal.value),
        notes: notes.value || null,
        payment: paymentInput(),
      }
    : null

  const fingerprint = JSON.stringify([userId, renewalTermId, renewalRequest ?? openingRequest])
  if (operationFingerprint && operationFingerprint !== fingerprint) {
    operationKey = createKey()
  }
  operationFingerprint = fingerprint
  const requestKey = operationKey

  submitting.value = true
  submitError.value = ''
  try {
    if (renewalTermId && renewalRequest) {
      await adminAPI.dualCarpool.renewDualTerm(renewalTermId, renewalRequest, requestKey)
    } else if (openingRequest) {
      await adminAPI.dualCarpool.openDualTerm(userId, openingRequest, requestKey)
    }
    if (requestGeneration !== submitGeneration || !props.show || props.user?.id !== userId) return
    emit('success')
    await load()
  } catch (error) {
    if (requestGeneration === submitGeneration && props.show && props.user?.id === userId) {
      submitError.value = errorMessage(error)
    }
  } finally {
    if (requestGeneration === submitGeneration) submitting.value = false
  }
}

watch(selectedPlan, (plan) => {
  if (plan && !paymentAmountDirty.value) {
    payment.amount_cny = plan.list_price_cny
  }
})

watch(
  [() => props.show, () => props.user?.id],
  ([visible]) => {
    previewGeneration += 1
    submitGeneration += 1
    previewing.value = false
    submitting.value = false
    preview.value = null
    if (visible) {
      void load()
    } else {
      loadGeneration += 1
    }
  },
  { immediate: true }
)
</script>
