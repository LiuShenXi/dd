<template>
  <router-link
    to="/redeem"
    :title="t('redeem.freeTrialTitle')"
    :aria-label="t('redeem.freeTrialNav', { quota })"
    class="btn-reward gap-1 px-2.5 py-1.5 text-xs sm:gap-1.5 sm:px-3 sm:text-sm"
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
