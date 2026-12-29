<template>
  <div class="min-h-screen bg-gray-50 text-gray-900 dark:bg-dark-950 dark:text-white">
    <header class="border-b border-gray-200/60 bg-white/70 px-6 py-4 backdrop-blur dark:border-dark-800 dark:bg-dark-900/70">
      <nav class="mx-auto flex max-w-3xl flex-wrap items-center justify-between">
        <router-link
          to="/"
          class="inline-flex items-center gap-1.5 text-sm text-gray-600 hover:text-primary-600 dark:text-dark-300 dark:hover:text-primary-400"
        >
          <Icon name="arrowLeft" size="sm" :stroke-width="2" />
          {{ t('home.products.backHome') }}
        </router-link>
        <PublicLinks :pages="pages" class="order-last w-full sm:order-none sm:w-auto" />
        <LocaleSwitcher />
      </nav>
    </header>

    <main class="mx-auto max-w-3xl px-6 py-12 [overflow-wrap:anywhere]">
      <p v-if="loading" role="status">{{ t('common.loading') }}</p>
      <div v-else-if="!data" role="status" class="flex flex-wrap items-center gap-3">
        <p>{{ t('home.resources.priceError') }}</p>
        <button type="button" class="btn btn-secondary" @click="reload">{{ t('home.resources.retry') }}</button>
      </div>
      <template v-else-if="product">
        <p class="mb-2 text-sm font-medium text-primary-600 dark:text-primary-400">
          {{ t('home.products.rulesDoc') }}
        </p>
        <h1 v-if="name" class="mb-3 text-3xl font-bold">
          {{ name }}
        </h1>
        <p v-if="tagline" class="text-gray-600 dark:text-dark-300">
          {{ tagline }}
        </p>

        <div v-if="showResources" class="my-8">
          <PlanPrices :product="product" detail />
          <p class="mt-2 text-xs text-gray-600 dark:text-dark-300">{{ t('home.resources.quotaNote') }}</p>
        </div>

        <section v-if="rules.length" class="mb-8 rounded-2xl border border-gray-200/70 bg-white p-6 dark:border-dark-700 dark:bg-dark-800">
          <h2 class="mb-4 text-lg font-semibold">{{ t('home.products.summary') }}</h2>
          <ul class="space-y-2.5">
            <li
              v-for="(rule, index) in rules"
              :key="index"
              class="flex items-start gap-2 text-sm text-gray-700 dark:text-dark-200"
            >
              <Icon name="check" size="sm" class="mt-0.5 shrink-0 text-primary-500" :stroke-width="2.5" />
              <span>{{ rule }}</span>
            </li>
          </ul>
        </section>

        <PlanRulesDocument
          v-if="product.rulesMarkdown?.trim()"
          :markdown="product.rulesMarkdown"
          class="rounded-2xl border border-gray-200/70 bg-white p-5 sm:p-8 dark:border-dark-700 dark:bg-dark-800"
        />
        <div
          v-else
          data-testid="plan-rules-pending"
          class="rounded-2xl border border-dashed border-gray-300 p-8 text-center text-sm text-gray-500 dark:border-dark-600 dark:text-dark-400"
        >
          <Icon name="document" size="lg" class="mx-auto mb-3 text-gray-400" />
          {{ t('home.products.docPending') }}
        </div>
        <RelatedPages v-if="showResources && page" :paths="page.related" :pages="pages" />
      </template>

      <div v-else class="py-20 text-center">
        <p class="mb-6 text-gray-600 dark:text-dark-300">{{ t('home.products.notFound') }}</p>
        <router-link to="/" class="btn btn-primary">{{ t('home.products.backHome') }}</router-link>
      </div>
    </main>
  </div>
</template>

<script setup lang="ts">
import { computed } from 'vue'
import { useRoute } from 'vue-router'
import { useI18n } from 'vue-i18n'
import Icon from '@/components/icons/Icon.vue'
import LocaleSwitcher from '@/components/common/LocaleSwitcher.vue'
import PlanRulesDocument from '@/components/home/PlanRulesDocument.vue'
import PlanPrices from '@/components/home/PlanPrices.vue'
import PublicLinks from '@/components/home/PublicLinks.vue'
import RelatedPages from '@/components/home/RelatedPages.vue'
import { isSeaTrainPublicSite, pageForPath } from '@/content/catalog'
import { useAppStore } from '@/stores/app'
import { carpoolProductRules, findCarpoolProduct } from '@/constants/carpoolProducts'
import { useHomeProducts } from '@/composables/useHomeProducts'
import { usePublicPages } from '@/composables/usePublicPages'

const { t } = useI18n()
const route = useRoute()
const app = useAppStore()
const showResources = computed(() => isSeaTrainPublicSite(app.cachedPublicSettings))
const { pages } = usePublicPages(showResources, () => route.path)

const { products, loading, data, reload } = useHomeProducts({ includeRules: true })
const product = computed(() => findCarpoolProduct(products.value, String(route.params.productId || '')))
const page = computed(() => product.value && pageForPath('/plans/' + product.value.id))
const name = computed(() => product.value && (product.value.copy?.name ?? t(`home.products.${product.value.i18nKey}.name`)))
const tagline = computed(() => product.value && (product.value.copy?.tagline ?? t(`home.products.${product.value.i18nKey}.tagline`)))
const rules = computed(() => (product.value ? carpoolProductRules(product.value, t) : []))
</script>
