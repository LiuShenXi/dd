<template>
  <div class="flex flex-wrap items-center justify-center gap-x-5 text-sm font-medium text-gray-600 dark:text-dark-300">
    <router-link
      v-for="item in links"
      :key="item"
      :to="'/' + item"
      class="py-2 hover:text-primary-700 hover:underline hover:underline-offset-4 dark:hover:text-primary-300"
      exact-active-class="text-primary-700 dark:text-primary-300 underline underline-offset-4"
    >
      {{ t('home.resources.' + item) }}
    </router-link>
  </div>
</template>

<script setup lang="ts">
import { useI18n } from 'vue-i18n'

const { t } = useI18n()
const props = defineProps<{ footer?: boolean }>()
const links = props.footer ? ['updates', 'about'] : ['pricing', 'guides', 'faq']
</script>
