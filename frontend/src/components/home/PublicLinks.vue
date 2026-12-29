<template>
  <div v-if="links.length" class="flex flex-wrap items-center justify-center gap-x-5 text-sm font-medium text-gray-600 dark:text-dark-300">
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
import { computed } from 'vue'
import { useI18n } from 'vue-i18n'
import { footerLinks, mainLinks, type PublicPage } from '@/content/catalog'

const { t } = useI18n()
const props = defineProps<{ footer?: boolean; pages: PublicPage[] }>()
const links = computed(() => (props.footer ? footerLinks : mainLinks)
  .filter(item => props.pages.some(page => page.path === '/' + item)))
</script>
