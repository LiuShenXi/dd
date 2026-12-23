<template>
  <div>
    <div class="flex flex-wrap justify-center gap-3" :class="{ 'lg:justify-start': !compact }">
      <router-link
        v-if="label"
        :to="to"
        class="btn min-h-12 max-w-full whitespace-normal px-5 text-base sm:px-7"
        :class="showRedeem ? 'btn-secondary' : 'btn-primary'"
      >
        {{ label }}
        <Icon v-if="!showRedeem && !compact" name="arrowRight" size="md" aria-hidden="true" />
      </router-link>
      <router-link
        v-if="showRedeem"
        to="/redeem"
        aria-describedby="pass-activation-hint"
        class="btn btn-primary min-h-12 px-5 text-base shadow-lg shadow-primary-500/30 sm:px-7"
      >
        {{ t('home.activatePass') }}
        <Icon name="arrowRight" size="md" aria-hidden="true" :stroke-width="2" />
      </router-link>
    </div>
    <p v-if="showRedeem" id="pass-activation-hint" class="mt-3 text-balance text-sm leading-6 text-gray-600 dark:text-dark-300">
      {{ t('home.activatePassHint') }}
    </p>
  </div>
</template>

<script setup lang="ts">
import { useI18n } from 'vue-i18n'
import Icon from '@/components/icons/Icon.vue'

defineProps<{ to: string; label?: string; showRedeem: boolean; compact?: boolean }>()
const { t } = useI18n()
</script>
