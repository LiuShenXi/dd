<template>
  <AppLayout>
    <div class="space-y-6">
      <div v-if="loading" class="flex justify-center py-12">
        <div
          class="h-8 w-8 animate-spin rounded-full border-2 border-primary-500 border-t-transparent"
        ></div>
      </div>

      <div v-else-if="canInvite && !detail" role="alert" class="card p-5 text-sm">
        {{ t('affiliate.loadFailed') }}
        <button class="ml-2 underline" type="button" @click="loadAffiliateDetail()">{{ t('common.refresh') }}</button>
      </div>
      <template v-else-if="canInvite && detail">
        <div v-if="rebatesEnabled" class="grid gap-4 sm:grid-cols-2 lg:grid-cols-4">
          <div class="card p-5">
            <p class="flex items-center gap-1.5 text-sm text-gray-500 dark:text-dark-400">
              <Icon name="dollar" size="sm" class="text-primary-500" />
              {{ t('affiliate.stats.rebateRate') }}
            </p>
            <p class="mt-2 text-2xl font-semibold text-primary-600 dark:text-primary-400">
              {{ formattedRebateRate }}<span class="ml-0.5 text-base font-medium">%</span>
            </p>
            <p class="mt-1 text-xs text-gray-400 dark:text-dark-500">
              {{ t('affiliate.stats.rebateRateHint') }}
            </p>
          </div>
          <div class="card p-5">
            <p class="text-sm text-gray-500 dark:text-dark-400">{{ t('affiliate.stats.invitedUsers') }}</p>
            <p class="mt-2 text-2xl font-semibold text-gray-900 dark:text-white">
              {{ formatCount(detail.aff_count) }}
            </p>
          </div>
          <div class="card p-5">
            <p class="text-sm text-gray-500 dark:text-dark-400">{{ t('affiliate.stats.availableQuota') }}</p>
            <p class="mt-2 text-2xl font-semibold text-emerald-600 dark:text-emerald-400">
              {{ formatCurrency(detail.aff_quota) }}
            </p>
          </div>
          <div class="card p-5">
            <p class="text-sm text-gray-500 dark:text-dark-400">{{ t('affiliate.stats.totalQuota') }}</p>
            <p class="mt-2 text-2xl font-semibold text-gray-900 dark:text-white">
              {{ formatCurrency(detail.aff_history_quota) }}
            </p>
            <p v-if="detail.aff_frozen_quota > 0" class="mt-1 text-xs text-amber-600 dark:text-amber-400">
              {{ t('affiliate.stats.frozenQuota') }}: {{ formatCurrency(detail.aff_frozen_quota) }}
            </p>
          </div>
        </div>

        <div class="card p-6">
          <h2 class="text-lg font-semibold text-gray-900 dark:text-white">
            {{ t(boosts?.enabled ? 'nav.inviteBoost' : 'affiliate.share') }}
          </h2>
          <div v-if="boosts?.enabled" class="mt-2 space-y-1 text-sm leading-relaxed text-gray-600 dark:text-dark-300">
            <p class="font-medium text-primary-700 dark:text-primary-300">
              {{ t('affiliate.boost.reward', { count: boosts.card_count }) }}
            </p>
            <p>{{ t('affiliate.boost.eligible', {
              monthly: formatCurrency(boosts.min_amount_usd), trial: formatCurrency(boosts.trial_amount_usd)
            }) }}</p>
            <p>{{ t('affiliate.boost.excluded') }}</p>
          </div>

          <div class="mt-5 grid gap-4 md:grid-cols-2">
            <div class="space-y-2">
              <p class="text-sm font-medium text-gray-700 dark:text-gray-300">{{ t('affiliate.yourCode') }}</p>
              <div class="flex flex-col items-stretch gap-2 rounded-xl border border-gray-200 bg-gray-50 px-3 py-2 dark:border-dark-700 dark:bg-dark-900 sm:flex-row sm:items-center">
                <code class="min-w-0 break-all text-sm font-semibold text-gray-900 dark:text-white sm:flex-1 sm:truncate">{{ detail.aff_code }}</code>
                <button class="btn btn-secondary btn-sm w-full sm:w-auto sm:shrink-0" @click="copyCode">
                  <Icon name="copy" size="sm" />
                  <span>{{ t('affiliate.copyCode') }}</span>
                </button>
              </div>
            </div>

            <div class="space-y-2">
              <p class="text-sm font-medium text-gray-700 dark:text-gray-300">{{ t('affiliate.inviteLink') }}</p>
              <div class="flex flex-col items-stretch gap-2 rounded-xl border border-gray-200 bg-gray-50 px-3 py-2 dark:border-dark-700 dark:bg-dark-900 sm:flex-row sm:items-center">
                <code class="min-w-0 break-all text-sm text-gray-700 dark:text-gray-300 sm:flex-1 sm:truncate">{{ inviteLink }}</code>
                <button class="btn btn-secondary btn-sm w-full sm:w-auto sm:shrink-0" @click="copyInviteLink">
                  <Icon name="copy" size="sm" />
                  <span>{{ t('affiliate.copyLink') }}</span>
                </button>
              </div>
            </div>
          </div>

          <div v-if="rebatesEnabled" class="mt-5 rounded-xl border border-primary-200 bg-primary-50 p-4 dark:border-primary-900/40 dark:bg-primary-900/20">
            <p class="text-sm font-medium text-primary-800 dark:text-primary-200">{{ t('affiliate.tips.title') }}</p>
            <ul class="mt-2 space-y-1 text-sm text-primary-700 dark:text-primary-300">
              <li>1. {{ t('affiliate.tips.line1') }}</li>
              <li>2. {{ t('affiliate.tips.line2', { rate: `${formattedRebateRate}%` }) }}</li>
              <li>3. {{ t('affiliate.tips.line3') }}</li>
              <li v-if="detail.aff_frozen_quota > 0">4. {{ t('affiliate.tips.line4') }}</li>
            </ul>
          </div>
        </div>
      </template>

      <section
        v-if="boosts?.enabled || boosts?.cards.length || !rebatesEnabled || boostLoadFailed"
        class="card p-5 sm:p-6" aria-labelledby="boost-cards-title"
      >
        <header class="flex items-center justify-between gap-3">
          <h2 id="boost-cards-title" class="text-lg font-semibold text-gray-900 dark:text-white">
            {{ t('affiliate.boost.title') }}
          </h2>
          <button type="button" class="btn btn-secondary btn-sm" :disabled="loadingBoosts || claimingId !== null" @click="loadBoosts">
            <Icon name="refresh" size="sm" :class="{ 'animate-spin': loadingBoosts }" />
            {{ t('common.refresh') }}
          </button>
        </header>
        <p v-if="boostLoadFailed" role="alert" class="mt-3 text-sm text-red-600">{{ t('affiliate.boost.loadFailed') }}</p>
        <p v-else-if="!boosts" role="status" class="mt-3 text-sm">{{ t('common.loading') }}</p>
        <template v-else>
          <p v-if="!boosts.enabled" class="mt-2 text-sm text-gray-500 dark:text-dark-400">{{ t('affiliate.boost.closed') }}</p>
          <p v-if="boosts.enabled || boosts.cards.length" class="mt-2 text-sm text-gray-500 dark:text-dark-400">
            {{ t('affiliate.boost.validity') }}
          </p>
          <p v-if="boosts.enabled && !boosts.cards.length" class="mt-5 text-sm text-gray-500 dark:text-dark-400">
            {{ t('affiliate.boost.empty') }}
          </p>
          <ul v-if="boosts.cards.length" class="mt-4 divide-y divide-gray-100 dark:divide-dark-700" aria-live="polite">
            <li
              v-for="card in boosts.cards" :key="card.id" :data-testid="`boost-card-${card.id}`"
              class="flex flex-wrap items-center gap-x-5 gap-y-3 py-4 last:pb-0"
            >
              <div class="min-w-0 flex-1 basis-48">
                <div class="flex flex-wrap items-baseline gap-x-3 gap-y-1">
                  <strong class="text-xl tabular-nums text-gray-900 dark:text-white">{{ formatCurrency(card.amount_usd) }}</strong>
                  <span class="break-all text-sm text-gray-600 dark:text-dark-300">{{ card.group_name }}</span>
                </div>
                <p v-if="card.status === 'active'" class="mt-1 text-sm font-medium text-primary-700 dark:text-primary-300">
                  {{ t('affiliate.boost.remaining', { amount: formatCurrency(card.remaining_usd) }) }}
                </p>
                <p class="mt-1 text-xs text-gray-500 dark:text-dark-400">
                  {{ t('affiliate.boost.expires', { date: formatDateTimeToMinute(card.expires_at) }) }}
                </p>
              </div>
              <button
                v-if="card.status === 'available'" type="button" class="btn btn-primary btn-sm"
                :disabled="claimingId !== null || loadingBoosts" @click="claimBoost(card.id)"
              >
                {{ t(claimingId === card.id ? 'common.loading' : 'affiliate.boost.claim') }}
              </button>
              <span v-else class="text-sm font-medium text-gray-600 dark:text-dark-300">
                {{ t(`affiliate.boost.${card.status}`) }}
              </span>
            </li>
          </ul>
        </template>
      </section>

      <template v-if="detail && canInvite">
        <div v-if="rebatesEnabled" class="card p-6">
          <div class="flex flex-col gap-3 sm:flex-row sm:items-center sm:justify-between">
            <div>
              <h3 class="text-base font-semibold text-gray-900 dark:text-white">{{ t('affiliate.transfer.title') }}</h3>
              <p class="mt-1 text-sm text-gray-500 dark:text-dark-400">{{ t('affiliate.transfer.description') }}</p>
            </div>
            <button
              class="btn btn-primary"
              :disabled="transferring || detail.aff_quota <= 0"
              @click="transferQuota"
            >
              <Icon v-if="transferring" name="refresh" size="sm" class="animate-spin" />
              <Icon v-else name="dollar" size="sm" />
              <span>{{ transferring ? t('affiliate.transfer.transferring') : t('affiliate.transfer.button') }}</span>
            </button>
          </div>
          <p v-if="detail.aff_quota <= 0" class="mt-3 text-sm text-amber-600 dark:text-amber-400">
            {{ t('affiliate.transfer.empty') }}
          </p>
        </div>

        <div class="card p-6">
          <h3 class="text-base font-semibold text-gray-900 dark:text-white">{{ t('affiliate.invitees.title') }}</h3>
          <div v-if="detail.invitees.length === 0" class="mt-4 rounded-xl border border-dashed border-gray-300 p-6 text-center text-sm text-gray-500 dark:border-dark-700 dark:text-dark-400">
            {{ t('affiliate.invitees.empty') }}
          </div>
          <div v-else class="mt-4 overflow-x-auto">
            <table class="w-full min-w-[560px] text-left text-sm">
              <thead>
                <tr class="border-b border-gray-200 text-gray-500 dark:border-dark-700 dark:text-dark-400">
                  <th class="px-3 py-2 font-medium">{{ t('affiliate.invitees.columns.email') }}</th>
                  <th class="px-3 py-2 font-medium">{{ t('affiliate.invitees.columns.username') }}</th>
                  <th v-if="rebatesEnabled" class="px-3 py-2 font-medium text-right">{{ t('affiliate.invitees.columns.rebate') }}</th>
                  <th class="px-3 py-2 font-medium">{{ t('affiliate.invitees.columns.joinedAt') }}</th>
                </tr>
              </thead>
              <tbody>
                <tr
                  v-for="item in detail.invitees"
                  :key="item.user_id"
                  class="border-b border-gray-100 last:border-b-0 dark:border-dark-800"
                >
                  <td class="px-3 py-3 text-gray-900 dark:text-white">{{ item.email || '-' }}</td>
                  <td class="px-3 py-3 text-gray-700 dark:text-gray-300">{{ item.username || '-' }}</td>
                  <td v-if="rebatesEnabled" class="px-3 py-3 text-right font-medium text-emerald-600 dark:text-emerald-400">{{ formatCurrency(item.total_rebate) }}</td>
                  <td class="px-3 py-3 text-gray-700 dark:text-gray-300">{{ formatDateTime(item.created_at) || '-' }}</td>
                </tr>
              </tbody>
            </table>
          </div>
        </div>
      </template>
    </div>
  </AppLayout>
</template>

<script setup lang="ts">
import { computed, ref, watch } from 'vue'
import { useI18n } from 'vue-i18n'
import AppLayout from '@/components/layout/AppLayout.vue'
import Icon from '@/components/icons/Icon.vue'
import userAPI from '@/api/user'
import { inviteBoostAPI, type InviteBoostOverview } from '@/api/inviteBoost'
import type { UserAffiliateDetail } from '@/types'
import { useAppStore } from '@/stores/app'
import { useAuthStore } from '@/stores/auth'
import { useSubscriptionStore } from '@/stores/subscriptions'
import { useCarpoolStore } from '@/stores/carpool'
import { useClipboard } from '@/composables/useClipboard'
import { useQuotaRequestIdentity } from '@/composables/useQuotaRequestIdentity'
import { formatCurrency, formatDateTime, formatDateTimeToMinute } from '@/utils/format'
import { extractApiErrorMessage } from '@/utils/apiError'
import { FeatureFlags, resolveFeatureFlag } from '@/utils/featureFlags'

const { t } = useI18n()
const appStore = useAppStore()
const authStore = useAuthStore()
const subscriptions = useSubscriptionStore()
const carpool = useCarpoolStore()
const identity = useQuotaRequestIdentity(() => String(authStore.user?.id))
const { copyToClipboard } = useClipboard()

const loading = ref(false)
const transferring = ref(false)
const detail = ref<UserAffiliateDetail | null>(null)
const boosts = ref<InviteBoostOverview | null>(null)
const loadingBoosts = ref(false)
const boostLoadFailed = ref(false)
const claimingId = ref<number | null>(null)
const rebatesEnabled = computed(() => resolveFeatureFlag(appStore.cachedPublicSettings, FeatureFlags.affiliate))
const canInvite = computed(() => rebatesEnabled.value ||
  (boosts.value?.enabled ?? resolveFeatureFlag(appStore.cachedPublicSettings, FeatureFlags.inviteBoost)))

const inviteLink = computed(() => {
  if (!detail.value) return ''
  if (typeof window === 'undefined') return `/register?aff=${encodeURIComponent(detail.value.aff_code)}`
  return `${window.location.origin}/register?aff=${encodeURIComponent(detail.value.aff_code)}`
})

// Rebate rate is a percentage in the range [0, 100]; backend already clamps it.
// We trim trailing zeros (e.g. 20.00 → "20", 12.50 → "12.5") for a cleaner UI.
const formattedRebateRate = computed(() => {
  const v = detail.value?.effective_rebate_rate_percent ?? 0
  const rounded = Math.round(v * 100) / 100
  return Number.isInteger(rounded) ? String(rounded) : rounded.toString()
})

function formatCount(value: number): string {
  return value.toLocaleString()
}

async function loadAffiliateDetail(silent = false): Promise<void> {
  if (!canInvite.value) return
  const current = identity.capture('detail')
  if (!silent) {
    loading.value = true
  }
  try {
    const result = await userAPI.getAffiliateDetail()
    if (current()) detail.value = result
  } catch (error) {
    if (current() && silent) appStore.showError(extractApiErrorMessage(error, t('affiliate.loadFailed')))
  } finally {
    if (current() && !silent) {
      loading.value = false
    }
  }
}

async function loadBoosts() {
  if (loadingBoosts.value || claimingId.value !== null) return
  const current = identity.capture('boosts')
  loadingBoosts.value = true
  boostLoadFailed.value = false
  try {
    const result = await inviteBoostAPI.getCards()
    if (current()) boosts.value = result
  } catch {
    if (current()) boostLoadFailed.value = true
  } finally {
    if (current()) loadingBoosts.value = false
  }
}

async function claimBoost(id: number) {
  const card = boosts.value?.cards.find(item => item.id === id)
  if (card?.status !== 'available' || claimingId.value !== null || loadingBoosts.value) return
  const current = identity.capture('claim')
  claimingId.value = id
  try {
    const result = await inviteBoostAPI.claim(id)
    if (!current()) return
    Object.assign(card, result)
    appStore.showSuccess(t('affiliate.boost.success', { amount: formatCurrency(result.amount_usd) }))
    void Promise.allSettled([subscriptions.fetchActiveSubscriptions(true), carpool.fetchDetails()])
  } catch {
    if (!current()) return
    appStore.showError(t('affiliate.boost.claimFailed'))
    claimingId.value = null
    void loadBoosts()
  } finally {
    if (current()) claimingId.value = null
  }
}

async function copyCode(): Promise<void> {
  if (!detail.value?.aff_code) return
  await copyToClipboard(detail.value.aff_code, t('affiliate.codeCopied'))
}

async function copyInviteLink(): Promise<void> {
  if (!inviteLink.value) return
  await copyToClipboard(inviteLink.value, t('affiliate.linkCopied'))
}

async function transferQuota(): Promise<void> {
  if (!rebatesEnabled.value || !detail.value || detail.value.aff_quota <= 0 || transferring.value) return
  const current = identity.capture('transfer')
  transferring.value = true
  try {
    const resp = await userAPI.transferAffiliateQuota()
    if (!current()) return
    appStore.showSuccess(t('affiliate.transfer.success', { amount: formatCurrency(resp.transferred_quota) }))
    await Promise.all([
      loadAffiliateDetail(true),
      authStore.refreshUser().catch(() => undefined),
    ])
  } catch (error) {
    if (current()) appStore.showError(extractApiErrorMessage(error, t('affiliate.transferFailed')))
  } finally {
    if (current()) transferring.value = false
  }
}

watch(() => authStore.user?.id, id => {
  boosts.value = null
  loadingBoosts.value = false
  claimingId.value = null
  transferring.value = false
  if (id) void loadBoosts()
}, { immediate: true, flush: 'sync' })

watch([() => authStore.user?.id, canInvite], ([id, enabled]) => {
  detail.value = null
  loading.value = false
  if (id && enabled) void loadAffiliateDetail()
}, { immediate: true })
</script>
