<template>
  <section aria-labelledby="monthly-shop" class="card space-y-4 p-4 sm:p-6">
    <div>
      <div class="flex flex-wrap items-center justify-between gap-x-2">
        <h2 id="monthly-shop" class="text-lg font-semibold text-gray-900 dark:text-white">
          {{ t('carpool.shop.title') }}
        </h2>
        <button v-if="plans.length" type="button"
          class="min-h-10 text-sm font-medium text-primary-700 hover:underline dark:text-primary-300"
          @click="$emit('focusCode')">
          {{ t('carpool.shop.haveCode') }}
        </button>
      </div>
      <p v-if="plans.some(plan => !plan.blocked_reason)" class="mt-1 text-sm leading-relaxed text-gray-600 dark:text-dark-300">
        {{ t('carpool.shop.instructions') }}
      </p>
    </div>
    <p v-if="loading" role="status" class="text-sm text-gray-500">{{ t('carpool.shop.loading') }}</p>
    <div v-else-if="failed" role="alert" class="flex flex-wrap items-center justify-between gap-2 text-sm">
      <span class="text-amber-700 dark:text-amber-300">{{ t('carpool.shop.loadFailed') }}</span>
      <button type="button" class="btn btn-secondary btn-sm" @click="load">{{ t('carpool.retry') }}</button>
    </div>
    <template v-else>
      <div v-if="items.length" role="group" :aria-label="t('carpool.shop.title')"
        class="flex flex-wrap gap-1 rounded-xl bg-gray-100 p-1 dark:bg-dark-900">
        <button v-for="scope in scopes" :key="scope" type="button"
          :aria-pressed="scope === selected"
          class="min-h-10 flex-auto rounded-lg px-3 py-2 text-sm font-medium transition-colors"
          :class="scope === selected
            ? 'bg-white text-primary-700 shadow-sm dark:bg-dark-700 dark:text-primary-300'
            : 'text-gray-600 hover:text-primary-700 dark:text-dark-300 dark:hover:text-primary-400'"
          @click="selected = scope">
          {{ t(scopeNames[scope]) }}
        </button>
      </div>
      <ul v-if="plans.length" class="divide-y divide-gray-100 dark:divide-dark-700">
        <li v-for="plan in plans" :key="plan.plan_id"
          class="flex flex-wrap items-center justify-between gap-3 py-3 first:pt-0 last:pb-0">
          <div class="min-w-0 flex-1 sm:min-w-[min(100%,13rem)]">
            <h3 class="font-medium text-gray-900 [overflow-wrap:anywhere] dark:text-white">
              {{ localizedTierName(plan.name, locale) }}
            </h3>
            <p class="mt-1 text-xs leading-5 text-gray-500 dark:text-dark-300">
              {{ t('carpool.shop.terms', {
                days: plan.duration_days,
                quota: formatCarpoolTargetAmount(plan.weekly_quota_usd) + (plan.scope_id === 3 ? ' × 2' : ''),
                boosts: plan.boost_count
              }) }}
            </p>
          </div>
          <div class="flex w-full flex-wrap items-center justify-between gap-3 sm:ml-auto sm:w-auto">
            <span class="text-lg font-semibold tabular-nums text-gray-900 dark:text-white">
              ¥{{ formatCarpoolTargetAmount(plan.price_cny) }}
            </span>
            <span v-if="plan.blocked_reason"
              class="max-w-48 text-right text-xs leading-5 text-amber-700 dark:text-amber-300">
              {{ t(`carpool.shop.blocked.${plan.blocked_reason}`) }}
            </span>
            <a v-else :href="plan.buy_url" target="_blank" rel="noopener noreferrer"
              :aria-label="t('carpool.shop.buyPlan', { plan: localizedTierName(plan.name, locale) })"
              class="btn btn-secondary min-h-10 gap-1 text-sm">
              {{ t('carpool.shop.buy') }}
              <Icon name="externalLink" size="sm" />
            </a>
          </div>
        </li>
      </ul>
      <p v-else class="text-sm text-gray-500 dark:text-dark-300">
        {{ t('carpool.shop.empty') }}
        <span v-if="contact" class="font-medium [overflow-wrap:anywhere]">{{ contact }}</span>
      </p>
      <p v-if="contact && plans.some(plan => plan.blocked_reason)" class="text-sm text-gray-500 [overflow-wrap:anywhere] dark:text-dark-300">
        {{ t('carpool.shop.support') }} {{ contact }}
      </p>
      <details v-if="recent.length" class="border-t border-gray-100 pt-2 text-sm dark:border-dark-700">
        <summary class="cursor-pointer py-3 font-medium text-primary-700 dark:text-primary-300">
          {{ t('carpool.shop.history.title') }}
        </summary>
        <p class="text-xs leading-5 text-gray-500 dark:text-dark-300">{{ t('carpool.shop.history.note') }}</p>
        <ol class="divide-y divide-gray-100 dark:divide-dark-700">
          <li v-for="entry in recent" :key="`${entry.scope_id}-${entry.term_id}`" class="space-y-2 py-3 last:pb-0">
            <div class="flex flex-wrap items-center justify-between gap-x-3 gap-y-1">
              <span class="font-medium text-gray-900 [overflow-wrap:anywhere] dark:text-white">
                {{ t(entry.renewed ? 'carpool.shop.history.renew' : 'carpool.shop.history.open') }}
                · {{ t(scopeNames[entry.scope_id]) }} · {{ localizedTierName(entry.plan_name, locale) }}
              </span>
              <span class="text-xs text-gray-500 dark:text-dark-300">
                {{ t('carpool.shop.history.hint', { hint: entry.code_hint.slice(-8) }) }}
              </span>
            </div>
            <dl class="grid gap-x-3 gap-y-1 text-xs leading-5 tabular-nums sm:grid-cols-3">
              <div v-for="field in receiptFields" :key="field" class="flex flex-wrap justify-between gap-x-2 sm:block">
                <dt class="text-gray-500 dark:text-dark-300">{{ t(`carpool.shop.history.${field}`) }}</dt>
                <dd class="text-gray-800 dark:text-dark-100">
                  <time :datetime="entry[field]">{{ formatReceiptTime(entry[field], locale) }}</time>
                </dd>
              </div>
            </dl>
          </li>
        </ol>
      </details>
    </template>
  </section>
</template>

<script setup lang="ts">
import { computed, onMounted, ref, watch } from 'vue'
import { useI18n } from 'vue-i18n'
import { useRoute } from 'vue-router'
import { getCarpoolShop, type CarpoolShopHistoryItem, type CarpoolShopItem, type CarpoolShopScope } from '@/api/carpoolShop'
import { scopeNames } from '@/constants/carpoolShop'
import Icon from '@/components/icons/Icon.vue'
import { localizedTierName } from '@/i18n/homeCopy'
import { formatCarpoolTargetAmount } from '@/utils/carpool'
import { formatReceiptTime } from '@/utils/carpoolShop'

defineProps<{ contact: string }>()
defineEmits<{ focusCode: [] }>()
const { t, locale } = useI18n()
const route = useRoute()
const allScopes = [1, 2, 3] as const
const requested = computed(() => allScopes.find(id => String(id) === route.query.scope_id))
const items = ref<CarpoolShopItem[]>([])
const recent = ref<CarpoolShopHistoryItem[]>([])
const receiptFields = ['used_at', 'starts_at', 'expires_at'] as const
const selected = ref<CarpoolShopScope>()
const loading = ref(false)
const failed = ref(false)
const scopes = computed(() => allScopes.filter(scope =>
  scope === requested.value || items.value.some(item => item.scope_id === scope)
))
const plans = computed(() => items.value.filter(item => item.scope_id === selected.value)
  .sort((a, b) => Number(a.price_cny) - Number(b.price_cny)))

watch(requested, scope => { selected.value = scope ?? scopes.value[0] })

async function load() {
  if (loading.value) return
  loading.value = true
  failed.value = false
  try {
    const shop = await getCarpoolShop()
    items.value = shop.items
    recent.value = shop.recent
    selected.value = requested.value ?? scopes.value[0]
  } catch {
    failed.value = true
  } finally {
    loading.value = false
  }
}

onMounted(load)
</script>
