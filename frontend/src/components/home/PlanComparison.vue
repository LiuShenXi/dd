<template>
  <div class="my-8 space-y-5" :aria-busy="loading">
    <p v-if="loading" role="status">{{ t('common.loading') }}</p>
    <div v-else-if="!data" role="status" class="flex flex-wrap items-center gap-3">
      <p>{{ t('home.resources.priceError') }}</p>
      <button type="button" class="btn btn-secondary" @click="reload">{{ t('home.resources.retry') }}</button>
    </div>
    <p v-else-if="!products.length">{{ t('home.resources.noPlans') }}</p>
    <template v-else>
      <p class="text-sm text-gray-600 dark:text-dark-300">{{ t('home.resources.quotaNote') }}</p>
      <PlanPrices v-for="product in products" :key="product.id" :product="product" />
    </template>
  </div>
</template>

<script setup lang="ts">
import { useI18n } from 'vue-i18n'
import { useHomeProducts } from '@/composables/useHomeProducts'
import PlanPrices from '@/components/home/PlanPrices.vue'

const { t } = useI18n()
const { products, data, loading, reload } = useHomeProducts()
</script>
