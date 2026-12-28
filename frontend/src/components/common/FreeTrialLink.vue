<template>
  <router-link
    to="/redeem"
    :title="t('redeem.freeTrialTitle')"
    :aria-label="t('redeem.freeTrialNav', { quota })"
    class="free-trial-pulse inline-flex shrink-0 items-center gap-1 whitespace-nowrap rounded-xl bg-gradient-to-r from-pink-600 via-fuchsia-600 to-violet-700 px-2.5 py-1.5 text-xs font-bold text-white shadow-md shadow-fuchsia-500/30 transition hover:from-fuchsia-700 hover:to-violet-800 sm:gap-1.5 sm:px-3 sm:text-sm"
  >
    <Icon name="gift" size="sm" />
    <span class="hidden min-[420px]:inline">{{ t('redeem.freeTrialNav', { quota }) }}</span>
    <span v-if="quota.length <= 6" class="hidden min-[355px]:inline min-[420px]:hidden">{{ quota }}</span>
  </router-link>
</template>

<script setup lang="ts">
import { useI18n } from 'vue-i18n'
import Icon from '@/components/icons/Icon.vue'

defineProps<{ quota: string }>()
const { t } = useI18n()
</script>

<style scoped>
.free-trial-pulse {
  background-size: 165% 100%;
  animation: free-trial-pulse 2.2s ease-in-out infinite;
}

@keyframes free-trial-pulse {
  0%, 100% { background-position: left center; box-shadow: 0 4px 12px rgb(217 70 239 / 0.25); }
  50% { background-position: right center; box-shadow: 0 6px 18px rgb(217 70 239 / 0.45); }
}

@media (prefers-reduced-motion: reduce) {
  .free-trial-pulse { animation: none; }
}
</style>
