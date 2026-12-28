<template>
  <div class="overflow-hidden rounded-xl border border-gray-200 bg-white dark:border-dark-700 dark:bg-dark-900">
    <div class="flex flex-wrap items-center gap-x-3 gap-y-1 px-4 py-3 sm:px-5">
      <h2 v-if="heading" class="font-semibold text-gray-950 dark:text-white">{{ heading }}</h2>
      <span v-if="status" class="text-xs text-gray-600 dark:text-dark-300">{{ status }}</span>
      <router-link
        v-if="!detail && rulesLabel"
        :to="'/plans/' + product.id"
        class="ml-auto inline-flex items-center gap-1 py-1 text-sm font-medium text-primary-700 hover:underline dark:text-primary-300"
      >
        {{ rulesLabel }}
        <Icon name="arrowRight" size="sm" aria-hidden="true" />
      </router-link>
    </div>

    <table v-if="product.tiers?.length" class="w-full table-fixed text-right text-sm tabular-nums max-[360px]:text-[13px]">
      <caption class="sr-only">{{ name }} {{ t('home.resources.priceTable') }}</caption>
      <colgroup>
        <col class="w-[34%] sm:w-[42%]" />
        <col class="w-[19%] sm:w-[17%]" />
        <col class="w-[25%] sm:w-[22%]" />
        <col class="w-[22%] sm:w-[19%]" />
      </colgroup>
      <thead class="bg-gray-50 text-balance text-xs text-gray-600 dark:bg-dark-800 dark:text-dark-300">
        <tr>
          <th scope="col" class="py-2 pl-3 text-left font-medium sm:pl-5">{{ product.pageCopy?.tier_seats ?? t('home.products.tierSeats') }}</th>
          <th scope="col" class="px-1 py-2 font-medium">{{ product.pageCopy?.tier_price ?? t('home.products.tierPrice') }}</th>
          <th scope="col" class="px-1 py-2 font-medium">{{ t('home.resources.amount') }}</th>
          <th scope="col" class="py-2 pr-3 font-medium sm:pr-5">{{ product.pageCopy?.tier_concurrency ?? t(dual ? 'home.resources.dualConcurrency' : 'home.resources.concurrency') }}</th>
        </tr>
      </thead>
      <tbody class="divide-y divide-gray-100 dark:divide-dark-800">
        <tr v-for="tier in product.tiers" :key="tier.key">
          <th scope="row" class="py-3 pl-3 text-left font-medium [text-wrap:pretty] sm:pl-5">{{ localizedTierName(tier.name, locale) }}</th>
          <td class="px-1 py-3">
            <strong class="whitespace-nowrap font-semibold">¥{{ tier.priceCny }}</strong>
            <span v-if="tier.durationDays" class="mt-1 block text-xs text-gray-500 dark:text-dark-400">{{ t('home.resources.term', { days: tier.durationDays }) }}</span>
          </td>
          <td class="px-1 py-3">
            <span class="whitespace-nowrap text-primary-700 dark:text-primary-300">${{ tier.weeklyQuotaUsd }}<template v-if="dual"> × 2</template></span>
            <span v-if="tier.cycleDays" class="mt-1 block text-xs text-gray-500 dark:text-dark-400">{{ t('home.resources.cycle', { days: tier.cycleDays }) }}</span>
          </td>
          <td class="py-3 pr-3 sm:pr-5">{{ tier.defaultConcurrency ?? '—' }}</td>
        </tr>
      </tbody>
    </table>
    <p v-else class="flex flex-wrap items-baseline gap-x-3 gap-y-1 bg-gray-50 px-4 py-3 text-sm tabular-nums sm:px-5 dark:bg-dark-800">
      <template v-if="product.priceCny !== null">
        <strong class="text-base">¥{{ product.priceCny }}</strong>
        <span v-if="product.durationDays">{{ t('home.resources.term', { days: product.durationDays }) }}</span>
        <span v-if="product.highlight?.quota != null" class="text-primary-700 dark:text-primary-300">
          {{ t('home.resources.amount') }} ${{ product.highlight.quota }}
        </span>
      </template>
      <template v-else>{{ product.pageCopy?.price_tbd ?? t('home.products.priceTbd') }}</template>
    </p>
    <p v-if="dual" class="px-4 pb-3 text-xs text-gray-600 sm:px-5 dark:text-dark-300">{{ t('home.resources.dualNote') }}</p>
  </div>
</template>

<script setup lang="ts">
import { computed } from 'vue'
import { useI18n } from 'vue-i18n'
import Icon from '@/components/icons/Icon.vue'
import { localizedTierName } from '@/i18n/homeCopy'
import type { CarpoolProduct } from '@/constants/carpoolProducts'

const props = defineProps<{ product: CarpoolProduct; detail?: boolean }>()
const { t, locale } = useI18n()
const dual = computed(() => props.product.quotaFormat === 'dual')
const name = computed(() => props.product.copy?.name ?? t(`home.products.${props.product.i18nKey}.name`))
const heading = computed(() => props.detail ? t('home.resources.priceTable') : name.value)
const status = computed(() => props.product.copy?.status_label ?? t(`home.products.status.${props.product.status}`))
const rulesLabel = computed(() => props.product.copy?.view_rules ?? t('home.products.viewRules'))
</script>
