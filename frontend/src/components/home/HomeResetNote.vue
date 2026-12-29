<template>
  <aside
    aria-labelledby="home-gpt-title" data-testid="home-gpt-resets"
    class="mx-auto mt-4 flex max-w-xs items-center gap-2 rounded-2xl bg-white p-3 text-left text-sm shadow-[0_16px_50px_-22px_rgba(15,70,75,0.26)] ring-1 ring-inset ring-accent-200/80 sm:gap-3 sm:px-4 dark:bg-dark-800 dark:ring-dark-700"
  >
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
  </aside>
</template>

<script setup lang="ts">
import { useI18n } from 'vue-i18n'
import type { HomeProducts } from '@/api/homeProducts'
import ModelIcon from '@/components/common/ModelIcon.vue'

defineProps<{ counts: NonNullable<HomeProducts['gpt_reset_counts']> }>()
const { t } = useI18n()
</script>

<style scoped>
dd {
  @apply whitespace-nowrap text-right text-base font-semibold tabular-nums text-primary-700 dark:text-primary-300;
}
</style>
