<template>
  <aside
    aria-labelledby="home-gpt-title" data-testid="home-gpt-resets"
    class="note mx-auto mt-4 max-w-xs text-left text-sm text-amber-950 dark:text-amber-50"
  >
    <div class="paper relative flex items-center gap-2 bg-amber-50 p-3 sm:gap-3 sm:px-4 dark:bg-amber-950">
      <h2 id="home-gpt-title" class="flex shrink-0 flex-col items-center gap-1.5 font-semibold min-[375px]:flex-row">
        <ModelIcon model="ChatGPT" size="20px" aria-hidden="true" class="dark:invert" />
        ChatGPT
      </h2>
      <dl class="grid flex-1 grid-cols-[1fr_auto] items-baseline gap-x-1 gap-y-1 border-l border-amber-900/15 pl-3 pr-1 dark:border-amber-100/25">
        <dt>{{ t('home.resets.previousMonth') }}</dt>
        <dd>{{ t('home.resets.count', { count: counts.previous_month }) }}</dd>
        <dt>{{ t('home.resets.currentMonth') }}</dt>
        <dd>{{ t('home.resets.count', { count: counts.current_month }) }}</dd>
      </dl>
    </div>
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
.note {
  filter: drop-shadow(0 4px 8px rgb(110 83 20 / 10%));
}
.paper {
  border-radius: 8px 8px 0 8px;
  clip-path: polygon(0 0, 100% 0, 100% calc(100% - 18px), calc(100% - 18px) 100%, 0 100%);
  box-shadow: inset 0 0 0 1px rgb(202 138 4 / 18%);
}
.paper::after {
  content: '';
  @apply absolute bottom-0 right-0 rounded-tl bg-amber-200 dark:bg-amber-700;
  width: 18px;
  height: 18px;
}
dd {
  @apply whitespace-nowrap text-right text-base font-bold tabular-nums text-amber-800 dark:text-amber-300;
}
</style>
