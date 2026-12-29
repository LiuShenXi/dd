<template>
  <aside v-if="links.length" class="mt-12 border-t border-gray-200 pt-6 dark:border-dark-700">
    <h2 class="mb-2 text-base font-semibold">{{ t('home.resources.related') }}</h2>
    <router-link
      v-for="link in links"
      :key="link.path"
      :to="link.path"
      class="group flex w-fit items-center gap-2 py-2 text-sm font-medium leading-6 text-primary-700 hover:underline hover:underline-offset-4 dark:text-primary-300"
    >
      <span lang="zh-CN">{{ link.title }}</span>
      <Icon name="arrowRight" size="sm" class="shrink-0 transition-transform group-hover:translate-x-1" aria-hidden="true" />
    </router-link>
  </aside>
</template>

<script setup lang="ts">
import { computed } from 'vue'
import { useI18n } from 'vue-i18n'
import Icon from '@/components/icons/Icon.vue'
import { pageForPath, type PublicPage } from '@/content/catalog'

const { t } = useI18n()
const props = defineProps<{ paths: string[]; pages: PublicPage[] }>()
const links = computed(() => props.paths.map(path => pageForPath(path, props.pages)).filter(link => link !== undefined))
</script>
