<template>
  <AppLayout>
    <div class="mx-auto max-w-2xl space-y-6">
      <section
        v-if="trial.available && trial.offer"
        class="relative overflow-hidden rounded-2xl bg-gradient-to-br from-violet-700 via-purple-700 to-fuchsia-700 p-5 text-white shadow-lg shadow-violet-500/15 sm:p-6"
        data-testid="free-trial-card"
        aria-labelledby="free-trial-title"
      >
        <div aria-hidden="true" class="pointer-events-none absolute -right-16 -top-24 h-56 w-56 rounded-full border-[32px] border-white/10"></div>
        <div class="relative flex flex-wrap items-center gap-x-4 gap-y-2 sm:gap-x-6">
          <span class="shrink-0 border-r border-dashed border-white/40 py-2 pr-4 text-3xl font-bold tracking-tight sm:pr-6 sm:text-4xl">
            {{ trial.quota }}
          </span>
          <div class="flex-1 basis-40">
            <h2 id="free-trial-title" class="text-lg font-bold">{{ t('redeem.freeTrialTitle') }}</h2>
            <p class="mt-1 text-sm text-violet-100">
              {{ t('redeem.freeTrialDescription', { days: trial.offer.validity_days }) }}
            </p>
          </div>
        </div>
        <div v-if="trialConfirming" class="relative mt-4 rounded-xl bg-white/15 p-4">
          <p class="text-sm font-medium" aria-live="polite">
            {{ t('redeem.freeTrialConfirm', { quota: trial.quota, days: trial.offer.validity_days }) }}
          </p>
          <div class="mt-3 flex flex-wrap gap-2">
            <button
              type="button" class="btn bg-white text-violet-700 hover:bg-violet-50"
              data-testid="free-trial-confirm" :disabled="claimingTrial || submitting" @click="handleClaimTrial"
            >
              {{ claimingTrial ? t('common.loading') : t('redeem.freeTrialConfirmButton') }}
            </button>
            <button
              type="button" class="btn border border-white/40 text-white hover:bg-white/10"
              data-testid="free-trial-cancel" :disabled="claimingTrial" @click="trialConfirming = false"
            >
              {{ t('common.cancel') }}
            </button>
          </div>
        </div>
        <button
          v-else type="button" class="relative mt-4 inline-flex items-center gap-2 rounded-xl bg-white px-4 py-2.5 text-sm font-bold text-violet-700 shadow-md transition hover:bg-fuchsia-50"
          data-testid="free-trial-claim" :disabled="submitting" @click="trialConfirming = true"
        >
          <Icon name="gift" size="sm" />
          {{ t('redeem.freeTrialClaim') }}
        </button>
      </section>
      <section v-else-if="trialReceipt" role="status" class="card p-5 sm:p-6" data-testid="free-trial-receipt">
        <h2 class="text-lg font-semibold text-primary-700 dark:text-primary-300">{{ t('redeem.freeTrialSuccess') }}</h2>
        <p class="mt-1 text-sm">
          {{ t('redeem.freeTrialClaimed', {
            group: trialReceipt.group_name || '#' + trialReceipt.group_id,
            quota: '$' + trialReceipt.amount_usd,
            expires: formatDateTime(trialReceipt.expires_at)
          }) }}
        </p>
        <router-link to="/keys" class="btn btn-primary mt-4">{{ t('redeem.freeTrialKeys') }}</router-link>
      </section>

      <CarpoolShop :key="`${user?.id}-${shopRevision}`" :contact="contactInfo" @focus-code="codeInput?.focus()" />

      <!-- Redeem Form -->
      <div class="card">
        <div class="p-6">
          <form @submit.prevent="handleRedeem" class="space-y-5">
            <div>
              <label for="code" class="input-label">
                {{ t('carpool.shop.codeLabel') }}
              </label>
              <div class="relative mt-1">
                <div class="pointer-events-none absolute inset-y-0 left-0 flex items-center pl-4">
                  <Icon name="gift" size="md" class="text-gray-400 dark:text-dark-500" />
                </div>
                <input
                  id="code"
                  ref="codeInput"
                  v-model="redeemCode"
                  type="text"
                  autocomplete="off"
                  autocapitalize="off"
                  spellcheck="false"
                  required
                  :placeholder="t('redeem.redeemCodePlaceholder')"
                  :disabled="submitting"
                  class="input py-3 pl-12 text-lg"
                />
              </div>
              <p class="input-hint">
                {{ t('carpool.shop.codeHint') }}
              </p>
            </div>

            <button
              type="submit"
              :disabled="!redeemCode.trim() || submitting || claimingTrial"
              class="btn btn-primary w-full py-3"
            >
              <svg
                v-if="submitting"
                class="-ml-1 mr-2 h-5 w-5 animate-spin"
                fill="none"
                viewBox="0 0 24 24"
              >
                <circle
                  class="opacity-25"
                  cx="12"
                  cy="12"
                  r="10"
                  stroke="currentColor"
                  stroke-width="4"
                ></circle>
                <path
                  class="opacity-75"
                  fill="currentColor"
                  d="M4 12a8 8 0 018-8V0C5.373 0 0 5.373 0 12h4zm2 5.291A7.962 7.962 0 014 12H0c0 3.042 1.135 5.824 3 7.938l3-2.647z"
                ></path>
              </svg>
              <Icon v-else name="checkCircle" size="md" class="mr-2" />
              {{ submitting ? t('redeem.redeeming') : isVoucher ? t('carpool.shop.redeem') : t('redeem.redeemButton') }}
            </button>
          </form>
        </div>
      </div>

      <section v-if="receipt" role="status"
        class="card space-y-3 border-emerald-200 bg-emerald-50 p-5 text-sm text-emerald-900 dark:border-emerald-800 dark:bg-emerald-900/20 dark:text-emerald-200">
        <div class="flex flex-wrap items-center justify-between gap-2">
          <h2 class="flex items-center gap-2 font-semibold">
            <Icon name="checkCircle" size="md" />
            {{ receipt.renewed ? t('carpool.shop.renewed') : t('carpool.shop.opened') }}
          </h2>
          <router-link to="/carpool" class="inline-flex items-center gap-1 font-medium underline underline-offset-4">
            {{ t('carpool.title') }} <Icon name="arrowRight" size="sm" />
          </router-link>
        </div>
        <p class="font-medium [overflow-wrap:anywhere]">
          {{ t(scopeNames[receipt.scope_id]) }} · {{ localizedTierName(receipt.plan_name, locale) }}
        </p>
        <dl class="grid gap-2 tabular-nums sm:grid-cols-2">
          <div>
            <dt class="text-xs">{{ t('carpool.shop.starts') }}</dt>
            <dd><time :datetime="receipt.starts_at">{{ formatReceiptTime(receipt.starts_at, locale) }}</time></dd>
          </div>
          <div>
            <dt class="text-xs">{{ t('carpool.shop.ends') }}</dt>
            <dd><time :datetime="receipt.expires_at">{{ formatReceiptTime(receipt.expires_at, locale) }}</time></dd>
          </div>
        </dl>
      </section>

      <!-- Success Message -->
      <transition name="fade">
        <div
          v-if="redeemResult"
          class="card border-emerald-200 bg-emerald-50 dark:border-emerald-800/50 dark:bg-emerald-900/20"
        >
          <div class="p-6">
            <div class="flex items-start gap-4">
              <div
                class="flex h-10 w-10 flex-shrink-0 items-center justify-center rounded-xl bg-emerald-100 dark:bg-emerald-900/30"
              >
                <Icon name="checkCircle" size="md" class="text-emerald-600 dark:text-emerald-400" />
              </div>
              <div class="flex-1">
                <h3 class="text-sm font-semibold text-emerald-800 dark:text-emerald-300">
                  {{ t('redeem.redeemSuccess') }}
                </h3>
                <div class="mt-2 text-sm text-emerald-700 dark:text-emerald-400">
                  <p>{{ redeemResult.message }}</p>
                  <div class="mt-3 space-y-1">
                    <p v-if="redeemResult.type === 'balance'" class="font-medium">
                      {{ t('redeem.added') }}: ${{ redeemResult.value.toFixed(2) }}
                    </p>
                    <p v-else-if="redeemResult.type === 'concurrency'" class="font-medium">
                      {{ t('redeem.added') }}: {{ redeemResult.value }}
                      {{ t('redeem.concurrentRequests') }}
                    </p>
                    <p v-else-if="redeemResult.type === 'subscription'" class="font-medium">
                      {{ t('redeem.subscriptionAssigned') }}
                      <span v-if="redeemResult.group_name"> - {{ redeemResult.group_name }}</span>
                      <span v-if="redeemResult.validity_days">
                        ({{
                          t('redeem.subscriptionDays', { days: redeemResult.validity_days })
                        }})</span
                      >
                    </p>
                    <p v-if="redeemResult.new_balance !== undefined">
                      {{ t('redeem.newBalance') }}:
                      <span class="font-semibold">${{ redeemResult.new_balance.toFixed(2) }}</span>
                    </p>
                    <p v-if="redeemResult.new_concurrency !== undefined">
                      {{ t('redeem.newConcurrency') }}:
                      <span class="font-semibold"
                        >{{ redeemResult.new_concurrency }} {{ t('redeem.requests') }}</span
                      >
                    </p>
                  </div>
                </div>
              </div>
            </div>
          </div>
        </div>
      </transition>

      <!-- Error Message -->
      <transition name="fade">
        <div
          v-if="errorMessage" role="alert"
          class="card border-red-200 bg-red-50 dark:border-red-800/50 dark:bg-red-900/20"
        >
          <div class="p-6">
            <div class="flex items-start gap-4">
              <div
                class="flex h-10 w-10 flex-shrink-0 items-center justify-center rounded-xl bg-red-100 dark:bg-red-900/30"
              >
                <Icon
                  name="exclamationCircle"
                  size="md"
                  class="text-red-600 dark:text-red-400"
                />
              </div>
              <div class="flex-1">
                <h3 class="text-sm font-semibold text-red-800 dark:text-red-300">
                  {{ failureTitle }}
                </h3>
                <p class="mt-2 text-sm text-red-700 dark:text-red-400">
                  {{ errorMessage }}
                </p>
              </div>
            </div>
          </div>
        </div>
      </transition>

      <!-- Current Balance Card -->
      <div class="card overflow-hidden">
        <div class="bg-gradient-to-br from-primary-500 to-primary-600 px-6 py-8 text-center">
          <div
            class="mb-4 inline-flex h-16 w-16 items-center justify-center rounded-2xl bg-white/20 backdrop-blur-sm"
          >
            <Icon name="creditCard" size="xl" class="text-white" />
          </div>
          <p class="text-sm font-medium text-primary-100">{{ t('carpool.ordinaryBalance') }}</p>
          <p class="mt-2 text-4xl font-bold text-white">
            ${{ user?.balance?.toFixed(2) || '0.00' }}
          </p>
          <p class="mt-2 text-sm text-primary-100">
            {{ t('redeem.concurrency') }}: {{ user?.concurrency || 0 }} {{ t('redeem.requests') }}
          </p>
        </div>
      </div>

      <!-- Information Card -->
      <div
        class="card border-primary-200 bg-primary-50 dark:border-primary-800/50 dark:bg-primary-900/20"
      >
        <div class="p-6">
          <div class="flex items-start gap-4">
            <div
              class="flex h-10 w-10 flex-shrink-0 items-center justify-center rounded-xl bg-primary-100 dark:bg-primary-900/30"
            >
              <Icon name="infoCircle" size="md" class="text-primary-600 dark:text-primary-400" />
            </div>
            <div class="flex-1">
              <h3 class="text-sm font-semibold text-primary-800 dark:text-primary-300">
                {{ t('redeem.aboutCodes') }}
              </h3>
              <ul
                class="mt-2 list-inside list-disc space-y-1 text-sm text-primary-700 dark:text-primary-400"
              >
                <li>{{ t('redeem.codeRule1') }}</li>
                <li>{{ t('redeem.codeRule2') }}</li>
                <li>
                  {{ t('redeem.codeRule3') }}
                  <span
                    v-if="contactInfo"
                    class="ml-1.5 inline-flex items-center rounded-md bg-primary-200/50 px-2 py-0.5 text-xs font-medium text-primary-800 dark:bg-primary-800/40 dark:text-primary-200"
                  >
                    {{ contactInfo }}
                  </span>
                </li>
                <li>{{ t('redeem.codeRule4') }}</li>
              </ul>
            </div>
          </div>
        </div>
      </div>

      <!-- Recent Activity -->
      <div class="card">
        <div class="border-b border-gray-100 px-6 py-4 dark:border-dark-700">
          <h2 class="text-lg font-semibold text-gray-900 dark:text-white">
            {{ t('redeem.recentActivity') }}
          </h2>
        </div>
        <div class="p-6">
          <!-- Loading State -->
          <div v-if="loadingHistory" class="flex items-center justify-center py-8">
            <svg class="h-6 w-6 animate-spin text-primary-500" fill="none" viewBox="0 0 24 24">
              <circle
                class="opacity-25"
                cx="12"
                cy="12"
                r="10"
                stroke="currentColor"
                stroke-width="4"
              ></circle>
              <path
                class="opacity-75"
                fill="currentColor"
                d="M4 12a8 8 0 018-8V0C5.373 0 0 5.373 0 12h4zm2 5.291A7.962 7.962 0 014 12H0c0 3.042 1.135 5.824 3 7.938l3-2.647z"
              ></path>
            </svg>
          </div>

          <!-- History List -->
          <div v-else-if="history.length > 0" class="space-y-3">
            <div
              v-for="item in history"
              :key="item.id"
              class="flex items-center justify-between rounded-xl bg-gray-50 p-4 dark:bg-dark-800"
            >
              <div class="flex items-center gap-4">
                <div
                  :class="[
                    'flex h-10 w-10 items-center justify-center rounded-xl',
                    isBalanceType(item.type)
                      ? item.value >= 0
                        ? 'bg-emerald-100 dark:bg-emerald-900/30'
                        : 'bg-red-100 dark:bg-red-900/30'
                      : isSubscriptionType(item.type)
                        ? 'bg-purple-100 dark:bg-purple-900/30'
                        : item.value >= 0
                          ? 'bg-blue-100 dark:bg-blue-900/30'
                          : 'bg-orange-100 dark:bg-orange-900/30'
                  ]"
                >
                  <!-- 余额类型图标 -->
                  <Icon
                    v-if="isBalanceType(item.type)"
                    name="dollar"
                    size="md"
                    :class="
                      item.value >= 0
                        ? 'text-emerald-600 dark:text-emerald-400'
                        : 'text-red-600 dark:text-red-400'
                    "
                  />
                  <!-- 订阅类型图标 -->
                  <Icon
                    v-else-if="isSubscriptionType(item.type)"
                    name="badge"
                    size="md"
                    class="text-purple-600 dark:text-purple-400"
                  />
                  <!-- 并发类型图标 -->
                  <Icon
                    v-else
                    name="bolt"
                    size="md"
                    :class="
                      item.value >= 0
                        ? 'text-blue-600 dark:text-blue-400'
                        : 'text-orange-600 dark:text-orange-400'
                    "
                  />
                </div>
                <div>
                  <p class="text-sm font-medium text-gray-900 dark:text-white">
                    {{ getHistoryItemTitle(item) }}
                  </p>
                  <p class="text-xs text-gray-500 dark:text-dark-400">
                    {{ formatDateTime(item.used_at) }}
                  </p>
                </div>
              </div>
              <div class="text-right">
                <p
                  :class="[
                    'text-sm font-semibold',
                    isBalanceType(item.type)
                      ? item.value >= 0
                        ? 'text-emerald-600 dark:text-emerald-400'
                        : 'text-red-600 dark:text-red-400'
                      : isSubscriptionType(item.type)
                        ? 'text-purple-600 dark:text-purple-400'
                        : item.value >= 0
                          ? 'text-blue-600 dark:text-blue-400'
                          : 'text-orange-600 dark:text-orange-400'
                  ]"
                >
                  {{ formatHistoryValue(item) }}
                </p>
                <p
                  v-if="!isAdminAdjustment(item.type)"
                  class="font-mono text-xs text-gray-400 dark:text-dark-500"
                >
                  {{ item.code.slice(0, 8) }}...
                </p>
                <p v-else class="text-xs text-gray-400 dark:text-dark-500">
                  {{ t('redeem.adminAdjustment') }}
                </p>
                <!-- Display notes for admin adjustments -->
                <p
                  v-if="item.notes"
                  class="mt-1 text-xs text-gray-500 dark:text-dark-400 italic max-w-[200px] truncate"
                  :title="item.notes"
                >
                  {{ item.notes }}
                </p>
              </div>
            </div>
          </div>

          <!-- Empty State -->
          <div v-else class="empty-state py-8">
            <div
              class="mb-4 flex h-16 w-16 items-center justify-center rounded-2xl bg-gray-100 dark:bg-dark-800"
            >
              <Icon name="clock" size="xl" class="text-gray-400 dark:text-dark-500" />
            </div>
            <p class="text-sm text-gray-500 dark:text-dark-400">
              {{ t('redeem.historyWillAppear') }}
            </p>
          </div>
          <div class="mt-4 flex flex-wrap items-center justify-between gap-3 text-sm">
            <span>{{ t('common.total') }}: {{ historyTotal }} {{ t('pagination.results') }}</span>
            <label>
              {{ t('pagination.perPage') }}
              <select
                v-model="historyPageSize"
                class="input w-20"
                :disabled="loadingHistory || submitting"
                @change="fetchHistory(1)"
              >
                <option v-for="size in [20, 50, 100]" :key="size" :value="size">{{ size }}</option>
              </select>
            </label>
            <button
              class="btn btn-secondary"
              :disabled="loadingHistory || submitting || historyPage <= 1"
              @click="fetchHistory(historyPage - 1)"
            >{{ t('pagination.previous') }}</button>
            <button
              class="btn btn-secondary"
              :disabled="loadingHistory || submitting || historyPage * historyPageSize >= historyTotal"
              @click="fetchHistory(historyPage + 1)"
            >{{ t('pagination.next') }}</button>
          </div>
        </div>
      </div>
    </div>
  </AppLayout>
</template>

<script setup lang="ts">
import { ref, computed, onMounted, onBeforeUnmount, watch } from 'vue'
import { useI18n } from 'vue-i18n'
import { useAuthStore } from '@/stores/auth'
import { useAppStore } from '@/stores/app'
import { useSubscriptionStore } from '@/stores/subscriptions'
import { redeemAPI, authAPI, type RedeemHistoryItem } from '@/api'
import type { FreeTrialClaimResult } from '@/api/redeem'
import { useFreeTrial } from '@/stores/freeTrial'
import AppLayout from '@/components/layout/AppLayout.vue'
import Icon from '@/components/icons/Icon.vue'
import { formatDateTime } from '@/utils/format'
import { formatReceiptTime } from '@/utils/carpoolShop'
import { extractApiErrorCode } from '@/utils/apiError'
import { redeemCarpoolVoucher, type CarpoolShopReceipt } from '@/api/carpoolShop'
import { scopeNames } from '@/constants/carpoolShop'
import { localizedTierName } from '@/i18n/homeCopy'
import { useCarpoolStore } from '@/stores/carpool'
import CarpoolShop from '@/components/user/CarpoolShop.vue'

const { t, locale, te } = useI18n()
const carpool = useCarpoolStore()
const authStore = useAuthStore()
const appStore = useAppStore()
const subscriptionStore = useSubscriptionStore()

const user = computed(() => authStore.user)

const codeInput = ref<HTMLInputElement>()
const shopRevision = ref(0)
const redeemCode = ref('')
const submitting = ref(false)
const receipt = ref<CarpoolShopReceipt | null>(null)
const isVoucher = computed(() => /^ST-/i.test(redeemCode.value.trim()))

const redeemResult = ref<{
  message: string
  type: string
  value: number
  new_balance?: number
  new_concurrency?: number
  group_name?: string
  validity_days?: number
} | null>(null)
const errorMessage = ref('')
const unconfirmed = ref(false)
const failureTitle = computed(() => unconfirmed.value ? t('carpool.shop.checkResult') : t('redeem.redeemFailed'))

// History data
const history = ref<RedeemHistoryItem[]>([])
const loadingHistory = ref(false)
const historyPage = ref(1)
const historyPageSize = ref(20)
const historyTotal = ref(0)
let historyRequest = 0
let loadedHistoryPageSize = 20
const contactInfo = ref('')
const trial = useFreeTrial(authStore)
const trialReceipt = ref<FreeTrialClaimResult | null>(null)
const trialConfirming = ref(false)
const claimingTrial = ref(false)
watch(() => trial.offer, () => { trialConfirming.value = false })

// Helper functions for history display
const isBalanceType = (type: string) => {
  return type === 'balance' || type === 'admin_balance'
}

const isSubscriptionType = (type: string) => {
  return type === 'subscription'
}

const isAdminAdjustment = (type: string) => {
  return type === 'admin_balance' || type === 'admin_concurrency'
}

const getHistoryItemTitle = (item: RedeemHistoryItem) => {
  if (item.type === 'balance') {
    return t('redeem.balanceAddedRedeem')
  } else if (item.type === 'admin_balance') {
    return item.value >= 0 ? t('redeem.balanceAddedAdmin') : t('redeem.balanceDeductedAdmin')
  } else if (item.type === 'concurrency') {
    return t('redeem.concurrencyAddedRedeem')
  } else if (item.type === 'admin_concurrency') {
    return item.value >= 0 ? t('redeem.concurrencyAddedAdmin') : t('redeem.concurrencyReducedAdmin')
  } else if (item.type === 'subscription') {
    return t('redeem.subscriptionAssigned')
  }
  return t('common.unknown')
}

const formatHistoryValue = (item: RedeemHistoryItem) => {
  if (isBalanceType(item.type)) {
    const sign = item.value >= 0 ? '+' : ''
    return `${sign}$${item.value.toFixed(2)}`
  } else if (isSubscriptionType(item.type)) {
    // 订阅类型显示有效天数和分组名称
    const days = item.validity_days || Math.round(item.value)
    const groupName = item.group?.name || ''
    return groupName ? `${days}${t('redeem.days')} - ${groupName}` : `${days}${t('redeem.days')}`
  } else {
    const sign = item.value >= 0 ? '+' : ''
    return `${sign}${item.value} ${t('redeem.requests')}`
  }
}

const fetchHistory = async (page = 1) => {
  const request = ++historyRequest
  const pageSize = historyPageSize.value
  loadingHistory.value = true
  try {
    const result = await redeemAPI.getHistory(page, pageSize)
    if (request !== historyRequest) return
    history.value = result.items
    historyTotal.value = result.total
    historyPage.value = page
    historyPageSize.value = pageSize
    loadedHistoryPageSize = pageSize
  } catch (error) {
    if (request !== historyRequest) return
    historyPageSize.value = loadedHistoryPageSize
    appStore.showError(t('redeem.historyLoadFailed'))
    console.error('Failed to fetch history:', error)
  } finally {
    if (request === historyRequest) loadingHistory.value = false
  }
}

let generation = 0
watch(() => user.value?.id, () => {
  generation++
  receipt.value = null
  redeemCode.value = ''
  submitting.value = false
  errorMessage.value = ''
  redeemResult.value = null
  history.value = []
  historyTotal.value = 0
  historyRequest++
  trialReceipt.value = null
  trialConfirming.value = false
  claimingTrial.value = false
  if (user.value) void fetchHistory()
}, { flush: 'sync' })
onBeforeUnmount(() => {
  generation++
  historyRequest++
})

const handleRedeem = async () => {
  if (submitting.value || claimingTrial.value) return
  const code = redeemCode.value.trim()
  if (!code) {
    appStore.showError(t('redeem.pleaseEnterCode'))
    return
  }

  const request = generation
  const monthly = isVoucher.value
  unconfirmed.value = false
  submitting.value = true
  receipt.value = null
  errorMessage.value = ''
  redeemResult.value = null

  try {
    if (monthly) {
      const result = await redeemCarpoolVoucher(code.toUpperCase())
      if (request !== generation) return
      trial.dismiss()
      receipt.value = result
      shopRevision.value++
      redeemCode.value = ''
      appStore.showSuccess(result.renewed ? t('carpool.shop.renewed') : t('carpool.shop.opened'))
      // A delayed profile or quota refresh must not turn a paid term into a failed redemption.
      const [profile, details] = await Promise.allSettled([authStore.refreshUser(), carpool.fetchDetails()])
      if (request !== generation) return
      if (profile.status === 'rejected' ||
          (details.status === 'rejected' && carpool.isCurrentDetailsError(details.reason))) {
        appStore.showWarning(t('carpool.shop.refreshFailed'))
      }
      return
    }

    const result = await redeemAPI.redeem(code)
    if (request !== generation) return
    if (result.type === 'subscription') trial.dismiss()
    redeemResult.value = result
    if (result.type === 'balance') shopRevision.value++

    // Refresh user data to get updated balance/concurrency
    try {
      await authStore.refreshUser()
    } catch (error) {
      if (request !== generation) return
      console.error('Failed to refresh user after redeem:', error)
      appStore.showWarning(t('redeem.userRefreshFailed'))
    }

    if (request !== generation) return
    // If subscription type, immediately refresh subscription status
    if (result.type === 'subscription') {
      try {
        await subscriptionStore.fetchActiveSubscriptions(true) // force refresh
      } catch (error) {
        if (request !== generation) return
        console.error('Failed to refresh subscriptions after redeem:', error)
        appStore.showWarning(t('redeem.subscriptionRefreshFailed'))
      }
    }

    if (request !== generation) return
    // Clear the input
    redeemCode.value = ''

    // Refresh history
    await fetchHistory()

    if (request !== generation) return
    // Show success toast
    appStore.showSuccess(t('redeem.codeRedeemSuccess'))
  } catch (error) {
    if (request !== generation) return
    if (monthly) {
      const key = `carpool.shop.errors.${extractApiErrorCode(error)}`
      unconfirmed.value = !te(key)
      errorMessage.value = unconfirmed.value ? t('carpool.shop.unconfirmed') : t(key)
    } else {
      const detail = (error as { response?: { data?: { detail?: string } } })?.response?.data?.detail
      errorMessage.value = detail || t('redeem.failedToRedeem')
    }
    appStore.showError(failureTitle.value)
  } finally {
    if (request === generation) submitting.value = false
  }
}

async function handleClaimTrial() {
  if (!trialConfirming.value || claimingTrial.value || submitting.value) return
  const request = generation
  claimingTrial.value = true
  try {
    const result = await trial.claim()
    if (!result || request !== generation) return
    trialReceipt.value = result
    appStore.showSuccess(t('redeem.freeTrialSuccess'))
    const [profile, subscriptions] = await Promise.allSettled([
      authStore.refreshUser(),
      subscriptionStore.fetchActiveSubscriptions(true),
      fetchHistory()
    ])
    if (request !== generation) return
    if (profile.status === 'rejected') appStore.showWarning(t('redeem.userRefreshFailed'))
    if (subscriptions.status === 'rejected') appStore.showWarning(t('redeem.subscriptionRefreshFailed'))
  } catch (error) {
    if (request !== generation) return
    const code = extractApiErrorCode(error)
    if (code === 'FREE_TRIAL_CHANGED') appStore.showWarning(t('redeem.freeTrialChanged'))
    else if (code === 'FREE_TRIAL_ALREADY_CLAIMED' || code === 'FREE_TRIAL_INELIGIBLE' ||
             code === 'FREE_TRIAL_DISABLED' || code === 'FREE_TRIAL_MISCONFIGURED') {
      appStore.showWarning(t('redeem.freeTrialUnavailable'))
    } else appStore.showError(t('redeem.freeTrialFailed'))
  } finally {
    if (request === generation) claimingTrial.value = false
  }
}

onMounted(async () => {
  fetchHistory()
  try {
    const settings = await authAPI.getPublicSettings()
    contactInfo.value = settings.contact_info || ''
  } catch (error) {
    console.error('Failed to load contact info:', error)
  }
})
</script>

<style scoped>
.fade-enter-active,
.fade-leave-active {
  transition: all 0.3s ease;
}

.fade-enter-from,
.fade-leave-to {
  opacity: 0;
  transform: translateY(-8px);
}
</style>
