<template>
  <section
    aria-labelledby="model-estimates-title"
    :aria-busy="loading"
    class="w-full min-w-0 max-w-[34rem] rounded-2xl border border-accent-200/80 bg-white px-4 py-5 shadow-[0_16px_50px_-22px_rgba(15,70,75,0.26)] sm:px-6 dark:border-dark-700 dark:bg-dark-800"
  >
    <i18n-t
      id="model-estimates-title" keypath="home.estimates.title" tag="h2" scope="global"
      class="mb-3 text-balance text-base font-semibold text-accent-900 sm:text-xl dark:text-white"
    >
      <template #budget>
        <strong class="text-xl font-bold tracking-tight text-primary-700 sm:text-2xl dark:text-primary-300">${{ data?.budget_usd ?? 500 }}</strong>
      </template>
    </i18n-t>

    <div v-if="loading" role="status" class="motion-safe:animate-pulse">
      <span class="sr-only">{{ t('common.loading') }}</span>
      <div v-for="n in 5" :key="n" class="flex h-12 items-center justify-between" aria-hidden="true">
        <div class="h-3 w-2/5 rounded bg-accent-100 dark:bg-dark-700"></div>
        <div class="h-4 w-16 rounded bg-primary-50 dark:bg-dark-700"></div>
      </div>
    </div>
    <div v-else-if="failed || !data?.models.length" role="status" class="py-10 text-center text-sm text-accent-500 dark:text-dark-300">
      {{ t(failed ? 'home.estimates.failed' : 'home.estimates.empty') }}
      <button
        type="button"
        class="ml-2 rounded p-1 font-medium text-primary-700 hover:underline focus-visible:outline-primary-600 dark:text-primary-300"
        @click="load"
      >
        {{ t('common.refresh') }}
      </button>
    </div>
    <ol v-else class="divide-y divide-accent-100 dark:divide-dark-700">
      <li
        v-for="(row, index) in data.models" :key="index"
        class="grid min-h-12 grid-cols-[1fr_auto] items-center gap-x-3 gap-y-2 py-3 sm:grid-cols-[minmax(0,1.4fr)_1fr_5rem] sm:py-2.5"
      >
        <div class="flex min-w-0 items-center gap-2 sm:gap-3">
          <span aria-hidden="true" class="font-mono text-xs tabular-nums text-accent-500 dark:text-dark-400">0{{ index + 1 }}</span>
          <ModelIcon :model="row.model" size="18px" aria-hidden="true" class="dark:brightness-0 dark:invert" />
          <bdi class="min-w-0 text-sm font-medium text-accent-800 [overflow-wrap:anywhere] dark:text-dark-100">{{ row.model }}</bdi>
        </div>
        <template v-if="row.estimated_tokens">
          <div aria-hidden="true" class="col-span-2 row-start-2 h-1.5 overflow-hidden rounded-full bg-accent-100 sm:col-span-1 sm:row-auto sm:h-2 dark:bg-dark-700">
            <div class="h-full rounded-full bg-primary-500 dark:bg-primary-400" :style="{ width: (row.estimated_tokens / maxTokens) * 100 + '%' }"></div>
          </div>
          <span class="text-right text-lg font-semibold tabular-nums text-primary-700 dark:text-primary-300">
            {{ formatNumber(row.estimated_tokens) }}
          </span>
        </template>
        <span v-else class="text-right text-xs text-accent-500 sm:col-span-2 dark:text-dark-400">
          {{ t('home.estimates.insufficient') }}
        </span>
      </li>
    </ol>
    <p v-if="data?.models.length" class="mt-2 flex items-start gap-1.5 border-t border-accent-100 pt-3 text-xs leading-5 text-accent-500 dark:border-dark-700 dark:text-dark-400">
      <Icon name="infoCircle" size="sm" class="mt-0.5 shrink-0" aria-hidden="true" />
      {{ t(data.manual ? 'home.estimates.manualNote' : 'home.estimates.note') }}
    </p>
  </section>
</template>

<script setup lang="ts">
import { computed, onMounted, ref } from 'vue'
import { useI18n } from 'vue-i18n'
import { getHomeModelEstimates, type HomeModelEstimates } from '@/api/homeProducts'
import ModelIcon from '@/components/common/ModelIcon.vue'
import Icon from '@/components/icons/Icon.vue'
import { formatNumber } from '@/utils/format'

const { t } = useI18n()
const data = ref<HomeModelEstimates | null>(null)
const loading = ref(true)
const failed = ref(false)
const maxTokens = computed(() => Math.max(1, ...(data.value?.models.map(row => row.estimated_tokens ?? 0) ?? [])))

async function load() {
  loading.value = true
  failed.value = false
  try {
    data.value = await getHomeModelEstimates()
  } catch {
    failed.value = true
  } finally {
    loading.value = false
  }
}

onMounted(load)
</script>
