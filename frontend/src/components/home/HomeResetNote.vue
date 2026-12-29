<template>
  <aside
    aria-labelledby="home-gpt-title" data-testid="home-gpt-resets"
    class="mx-auto mt-4 max-w-xs overflow-hidden rounded-2xl bg-white text-left text-sm shadow-[0_16px_50px_-22px_rgba(15,70,75,0.26)] ring-1 ring-inset ring-accent-200/80 dark:bg-dark-800 dark:ring-dark-700"
  >
    <div class="flex items-center gap-2 p-3 sm:gap-3 sm:px-4">
      <h2 id="home-gpt-title" class="flex shrink-0 flex-col items-center gap-1.5 font-semibold text-accent-900 min-[375px]:flex-row dark:text-white">
        <ModelIcon model="ChatGPT" size="20px" aria-hidden="true" class="dark:invert" />
        ChatGPT
      </h2>
      <dl class="grid flex-1 grid-cols-[1fr_auto] items-baseline gap-x-1 gap-y-1 border-l border-accent-100 pl-3 pr-1 text-accent-600 dark:border-dark-700 dark:text-dark-300">
        <dt>{{ t('home.resets.previousMonth') }}</dt>
        <dd>{{ t('home.resets.count', { count: counts.previous_month }) }}</dd>
        <dt>{{ t('home.resets.currentMonth') }}</dt>
        <dd>{{ t('home.resets.count', { count: counts.current_month }) }}</dd>
      </dl>
    </div>
    <details v-if="showRateExample" class="group bg-primary-900 text-white">
      <summary class="cursor-pointer list-none px-3 py-3 hover:bg-primary-800 focus-visible:outline focus-visible:outline-2 focus-visible:-outline-offset-4 focus-visible:outline-primary-300 sm:px-4 [&::-webkit-details-marker]:hidden">
        <span class="flex items-center justify-between gap-1">
          <span class="text-balance font-semibold min-[375px]:text-base">{{ t('home.resets.rateLabel') }}</span>
          <strong class="text-2xl font-extrabold tracking-tight text-primary-200 min-[375px]:text-[1.75rem]">0.075</strong>
          <Icon name="chevronDown" size="sm" aria-hidden="true" class="shrink-0 text-primary-100 group-open:rotate-180" />
        </span>
        <span class="mt-1 block text-xs leading-5 text-primary-100">{{ t('home.resets.rateScenario') }}</span>
      </summary>
      <div class="mx-3 border-t border-white/20 py-3 text-xs leading-5 sm:mx-4">
        <p class="mb-1 text-base font-bold tabular-nums text-primary-200">¥690 ÷ $9,200 = 0.075</p>
        <p>{{ t('home.resets.rateBasis') }}</p>
        <p class="mt-1 text-primary-100">{{ t('home.resets.rateTiming') }}</p>
      </div>
    </details>
  </aside>
</template>

<script setup lang="ts">
import { computed } from 'vue'
import { useI18n } from 'vue-i18n'
import type { HomeProducts } from '@/api/homeProducts'
import ModelIcon from '@/components/common/ModelIcon.vue'
import Icon from '@/components/icons/Icon.vue'

const props = defineProps<{
  counts: NonNullable<HomeProducts['gpt_reset_counts']>
  product?: HomeProducts['gpt_carpool']
}>()
const { t } = useI18n()

// The illustration assumes a specific offer. Monthly site-wide reset counts
// do not determine how many resets an individual pass will receive.
const showRateExample = computed(() =>
  props.product?.enabled && props.product.status === 'available' &&
  props.product.tiers?.some(tier =>
    tier.seats === 2 && tier.duration_days === 28 && tier.cycle_days === 7 &&
    Number(tier.price_cny) === 690 && Number(tier.weekly_quota_usd) === 1000 &&
    tier.boost_count === 2 && Number(tier.boost_ratio) === 0.1
  )
)
</script>

<style scoped>
dd {
  @apply whitespace-nowrap text-right text-base font-semibold tabular-nums text-primary-700 dark:text-primary-300;
}
</style>
