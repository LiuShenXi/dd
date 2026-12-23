<template>
  <article
    :data-testid="`carpool-product-${product.id}`"
    class="group relative flex h-full min-w-0 flex-col gap-5 overflow-hidden rounded-2xl border bg-white/80 p-6 max-[360px]:px-4 [overflow-wrap:anywhere] backdrop-blur-sm transition-all duration-300 hover:-translate-y-1 dark:bg-dark-800/70"
    :class="theme.card"
  >
    <!-- Accent strip -->
    <div class="absolute inset-x-0 top-0 h-1" :class="theme.strip"></div>

    <!-- Title row -->
    <div v-if="copy.mark || copy.name || copy.tagline || copy.status" class="flex items-start gap-3">
      <div v-if="copy.mark || copy.name || copy.tagline" class="flex min-w-0 items-center gap-3">
        <div
          v-if="copy.mark"
          class="flex min-h-11 min-w-11 max-w-24 shrink-0 items-center justify-center rounded-xl px-1 text-center text-base font-bold text-white shadow-lg"
          :class="theme.icon"
        >
          <span v-if="product.copy?.mark">{{ copy.mark }}</span>
          <svg v-else-if="product.accent === 'gemini'" aria-hidden="true" viewBox="0 0 24 24" class="h-6 w-6 fill-current">
            <path d="M12 0C13.2 7.3 16.7 10.8 24 12c-7.3 1.2-10.8 4.7-12 12C10.8 16.7 7.3 13.2 0 12 7.3 10.8 10.8 7.3 12 0Z" />
          </svg>
          <span v-else-if="product.accent === 'dual'" aria-hidden="true" class="inline-flex items-center gap-0.5 text-sm font-bold leading-none">
            <span>G</span>
            <svg viewBox="0 0 24 24" class="h-3.5 w-3.5 fill-current">
              <path d="M12 0C13.2 7.3 16.7 10.8 24 12c-7.3 1.2-10.8 4.7-12 12C10.8 16.7 7.3 13.2 0 12 7.3 10.8 10.8 7.3 12 0Z" />
            </svg>
          </span>
          <span v-else>{{ copy.mark }}</span>
        </div>
        <div v-if="copy.name || copy.tagline" class="min-w-0">
          <h3 v-if="copy.name" class="text-lg font-semibold text-gray-900 dark:text-white">
            {{ copy.name }}
          </h3>
          <p v-if="copy.tagline" class="text-xs text-gray-500 dark:text-dark-400">
            {{ copy.tagline }}
          </p>
        </div>
      </div>
      <span v-if="copy.status" class="ml-auto max-w-[40%] shrink-0 rounded-2xl px-2.5 py-1 text-xs font-medium" :class="theme.badge">
        {{ copy.status }}
      </span>
    </div>

    <!-- Price -->
    <div v-if="showPrice || copy.highlight" class="space-y-1">
      <div v-if="showPrice" class="flex flex-wrap items-baseline gap-1.5">
        <template v-if="product.priceCny !== null">
          <span v-if="pricePrefix" class="text-sm text-gray-500 dark:text-dark-400">{{ pricePrefix }}</span>
          <span class="text-sm font-medium text-gray-500 dark:text-dark-400">¥</span>
          <span class="text-4xl font-bold tracking-tight text-gray-900 dark:text-white">
            {{ product.priceCny }}
          </span>
        </template>
        <span v-else class="text-3xl font-bold tracking-tight text-gray-400 dark:text-dark-500">
          {{ copy.priceTbd }}
        </span>
        <span v-if="copy.priceUnit" class="text-sm text-gray-500 dark:text-dark-400">
          {{ copy.priceUnit }}
        </span>
      </div>
      <p v-if="copy.highlight" class="text-sm font-medium" :class="theme.text">
        {{ copy.highlight }}
      </p>
    </div>

    <!-- Tier table -->
    <div
      v-if="product.tiers?.length"
      class="tier-table overflow-x-auto rounded-xl border border-gray-100 dark:border-dark-700"
    >
      <table class="w-full text-sm">
        <thead
          v-if="copy.tierSeats || copy.tierPrice || copy.tierQuota"
          class="bg-gray-50 text-xs text-gray-500 dark:bg-dark-900/60 dark:text-dark-400"
        >
          <tr>
            <th scope="col" class="px-1.5 py-2 text-left font-medium">{{ copy.tierSeats }}</th>
            <th scope="col" class="px-1.5 py-2 text-right font-medium">{{ copy.tierPrice }}</th>
            <th scope="col" class="px-1.5 py-2 text-right font-medium">{{ copy.tierQuota }}</th>
          </tr>
        </thead>
        <tbody class="divide-y divide-gray-100 dark:divide-dark-700">
          <tr v-for="tier in product.tiers" :key="tier.key" class="text-gray-700 dark:text-dark-200">
            <td class="px-1.5 py-2 font-medium [text-wrap:pretty]">{{ localizedTierName(tier.name, locale) }}</td>
            <td class="whitespace-nowrap px-1.5 py-2 text-right tabular-nums">¥{{ tier.priceCny }}</td>
            <td class="whitespace-nowrap px-1.5 py-2 text-right font-medium tabular-nums" :class="theme.text">
              ${{ tier.weeklyQuotaUsd }}<template v-if="product.quotaFormat === 'dual' || product.id === 'dual-carpool'"> × 2</template>
            </td>
          </tr>
        </tbody>
      </table>
    </div>

    <!-- Rules -->
    <ul v-if="rules.length" class="space-y-2.5">
      <li
        v-for="(rule, index) in rules"
        :key="index"
        class="flex items-start gap-2 text-sm text-gray-600 dark:text-dark-300"
      >
        <Icon name="check" size="sm" class="mt-0.5 shrink-0" :class="theme.text" :stroke-width="2.5" />
        <span>{{ rule }}</span>
      </li>
    </ul>

    <!-- Details -->
    <div v-if="copy.viewRules" class="mt-auto flex flex-wrap items-center gap-2">
      <router-link
        :to="`/plans/${product.id}`"
        class="inline-flex min-h-10 flex-auto items-center justify-center gap-1.5 rounded-xl px-3 py-2.5 text-center text-sm font-medium transition-colors focus-visible:ring-2"
        :class="shopPath ? theme.text : theme.button"
      >
        {{ copy.viewRules }}
        <Icon v-if="!shopPath" name="arrowRight" class="shrink-0" size="sm" :stroke-width="2" />
      </router-link>
      <router-link v-if="shopPath" :to="shopPath"
        class="inline-flex min-h-10 flex-auto items-center justify-center gap-1.5 rounded-xl px-3 py-2.5 text-center text-sm font-medium transition-colors focus-visible:ring-2"
        :class="theme.button">
        {{ t('carpool.shop.entry') }}
        <Icon name="arrowRight" class="shrink-0" size="sm" />
      </router-link>
    </div>
  </article>
</template>

<script setup lang="ts">
import { computed } from 'vue'
import { useI18n } from 'vue-i18n'
import Icon from '@/components/icons/Icon.vue'
import { carpoolShopPath } from '@/constants/carpoolShop'
import { localizedTierName } from '@/i18n/homeCopy'
import { carpoolProductRules, formatProductText, type CarpoolProduct } from '@/constants/carpoolProducts'

const props = defineProps<{
  product: CarpoolProduct
  hideShop?: boolean
}>()

const { t, locale } = useI18n()

// The authenticated /redeem route preserves the selected scope through sign-in.
const shopPath = computed(() => {
  if (props.hideShop || !['available', 'pilot'].includes(props.product.status)) return
  return carpoolShopPath(props.product.id)
})

const copy = computed(() => {
  const { copy: card, pageCopy, i18nKey, status, highlight, ruleParams } = props.product
  const prefix = `home.products.${i18nKey}`
  const params = { ...ruleParams, ...highlight }
  return {
    mark: card?.mark ?? t(`${prefix}.mark`),
    name: card?.name ?? t(`${prefix}.name`),
    tagline: card?.tagline ?? t(`${prefix}.tagline`),
    status: card?.status_label ?? t(`home.products.status.${status}`),
    priceUnit: formatProductText(card?.price_unit ?? t(`${prefix}.priceUnit`), params),
    highlight: highlight
      ? formatProductText(card?.highlight ?? t(`${prefix}.highlight`, highlight), params)
      : card?.highlight_pending ?? t(`${prefix}.highlightPending`),
    viewRules: card?.view_rules ?? t('home.products.viewRules'),
    priceTbd: pageCopy?.price_tbd ?? t('home.products.priceTbd'),
    tierSeats: pageCopy?.tier_seats ?? t('home.products.tierSeats'),
    tierPrice: pageCopy?.tier_price ?? t('home.products.tierPrice'),
    tierQuota: pageCopy?.tier_quota ?? t('home.products.tierQuota')
  }
})
const pricePrefix = computed(() =>
  locale.value === 'en' && props.product.tiers?.length && props.product.copy?.price_unit == null
    ? t('home.products.fromPrice')
    : ''
)
const showPrice = computed(() => props.product.priceCny !== null || !!copy.value.priceTbd)

// Tailwind 需要完整类名，按强调色静态映射
const THEMES = {
  teal: {
    card: 'border-primary-200/70 hover:shadow-xl hover:shadow-primary-500/10 dark:border-primary-500/20',
    strip: 'bg-gradient-to-r from-primary-400 to-primary-600',
    icon: 'bg-gradient-to-br from-primary-500 to-primary-600 shadow-primary-500/30',
    badge: 'bg-primary-50 text-primary-700 dark:bg-primary-500/15 dark:text-primary-300',
    text: 'text-primary-600 dark:text-primary-400',
    button:
      'bg-primary-600 text-white hover:bg-primary-700 focus-visible:ring-primary-500 dark:bg-primary-500 dark:hover:bg-primary-600'
  },
  gemini: {
    card: 'border-blue-200/80 hover:shadow-xl hover:shadow-blue-500/10 dark:border-blue-500/30',
    strip: 'bg-gradient-to-r from-[#4285f4] via-[#9b72cb] to-[#d96570]',
    icon: 'bg-gradient-to-br from-[#4285f4] via-[#6467e2] to-[#b76bba] shadow-blue-500/25',
    badge: 'bg-blue-50 text-blue-700 dark:bg-blue-500/15 dark:text-blue-200',
    text: 'text-blue-700 dark:text-blue-300',
    button: 'bg-gradient-to-r from-blue-600 to-indigo-600 text-white hover:brightness-110 focus-visible:ring-blue-500'
  },
  dual: {
    card: 'border-teal-200/80 hover:shadow-xl hover:shadow-indigo-500/10 dark:border-indigo-500/30',
    strip: 'bg-gradient-to-r from-primary-500 via-cyan-500 to-indigo-500',
    icon: 'bg-gradient-to-br from-primary-500 via-blue-500 to-indigo-600 shadow-indigo-500/25',
    badge: 'bg-gradient-to-r from-primary-50 to-indigo-50 text-indigo-700 dark:from-primary-500/15 dark:to-indigo-500/20 dark:text-indigo-200',
    text: 'text-indigo-700 dark:text-indigo-300',
    button:
      'bg-gradient-to-r from-primary-600 via-blue-600 to-indigo-600 text-white hover:brightness-110 focus-visible:ring-indigo-500'
  },
  orange: {
    card: 'border-orange-200/70 hover:shadow-xl hover:shadow-orange-500/10 dark:border-orange-500/20',
    strip: 'bg-gradient-to-r from-orange-400 to-orange-600',
    icon: 'bg-gradient-to-br from-orange-400 to-orange-600 shadow-orange-500/30',
    badge: 'bg-orange-50 text-orange-700 dark:bg-orange-500/15 dark:text-orange-300',
    text: 'text-orange-600 dark:text-orange-400',
    button:
      'bg-orange-500 text-white hover:bg-orange-600 focus-visible:ring-orange-500 dark:bg-orange-500 dark:hover:bg-orange-600'
  },
  violet: {
    card: 'border-dashed border-violet-200 hover:shadow-xl hover:shadow-violet-500/10 dark:border-violet-500/30',
    strip: 'bg-gradient-to-r from-violet-300 to-violet-500',
    icon: 'bg-gradient-to-br from-violet-400 to-violet-600 shadow-violet-500/30',
    badge: 'bg-violet-50 text-violet-700 dark:bg-violet-500/15 dark:text-violet-300',
    text: 'text-violet-600 dark:text-violet-400',
    button:
      'border border-violet-200 bg-white text-violet-700 hover:bg-violet-50 focus-visible:ring-violet-500 dark:border-violet-500/30 dark:bg-transparent dark:text-violet-300 dark:hover:bg-violet-500/10'
  }
} as const

const theme = computed(() => THEMES[props.product.accent])
const rules = computed(() => carpoolProductRules(props.product, t))
</script>

<style scoped>
.tier-table { container-type: inline-size; }
@container (max-width: 17rem) {
  .tier-table table { font-size: 0.75rem; line-height: 1.125rem; }
  .tier-table th, .tier-table td { padding-inline: 0.1875rem; }
}
</style>
