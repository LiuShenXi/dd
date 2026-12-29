<template>
  <section class="card p-4 sm:p-6" aria-labelledby="pc-pages-title">
    <h2 id="pc-pages-title" class="text-lg font-semibold text-gray-900 dark:text-white">{{ label('title') }}</h2>
    <p class="mb-4 mt-1 text-sm leading-relaxed text-gray-500 dark:text-dark-400">{{ label('hint') }}</p>

    <p v-if="loading" role="status" class="text-sm">{{ t('common.loading') }}</p>
    <p v-else-if="!pages.length" role="alert" class="text-sm text-red-600 dark:text-red-400">
      {{ label('loadFailed') }}
      <button type="button" class="ml-2 underline" @click="load">{{ t('common.refresh') }}</button>
    </p>
    <template v-else>
      <details v-for="group in groups" :key="group.key" class="group border-t border-gray-100 dark:border-dark-700">
        <summary class="flex cursor-pointer list-none items-center gap-2 py-3 text-sm font-semibold text-gray-900 dark:text-white">
          <Icon name="chevronRight" size="sm" class="shrink-0 transition-transform group-open:rotate-90" />
          {{ label(group.key) }}
          <span class="ml-auto text-xs font-normal tabular-nums text-gray-500 dark:text-dark-400">
            {{ t('admin.productConfig.pages.count', { count: group.items.filter(item => item.visible).length, total: group.items.length }) }}
          </span>
        </summary>
        <p class="mb-2 text-sm text-gray-600 dark:text-dark-300">{{ label(group.key + 'Hint') }}</p>
        <ul class="mb-4 divide-y divide-gray-100 rounded-xl bg-gray-50 px-3 dark:divide-dark-700 dark:bg-dark-900/60">
          <li
            v-for="page in group.items" :key="page.path" :data-page="page.path"
            class="flex flex-wrap items-center gap-x-4 gap-y-2 py-3 text-sm"
          >
            <div class="min-w-0 basis-full sm:flex-1">
              <p class="break-words font-medium text-gray-900 dark:text-white">{{ name(page) }}</p>
              <p class="mt-0.5 break-all text-xs text-gray-500 dark:text-dark-400">{{ page.path }}</p>
            </div>
            <span
              class="mr-auto inline-flex items-center gap-1 text-xs"
              :class="page.visible ? 'text-primary-700 dark:text-primary-300' : 'text-gray-600 dark:text-dark-300'"
            >
              <Icon :name="page.visible ? 'globe' : 'lock'" size="xs" />
              {{ label(page.visible ? 'published' : 'private') }}
            </span>
            <router-link
              :to="page.path" target="_blank" rel="noopener" :aria-label="label('preview') + ' · ' + name(page)"
              class="inline-flex items-center gap-1 text-xs font-medium text-primary-700 hover:underline dark:text-primary-300"
            >
              {{ label('preview') }} <Icon name="externalLink" size="xs" />
            </router-link>
            <button
              type="button" class="btn btn-secondary btn-sm" :aria-label="label('edit') + ' · ' + name(page)"
              @click="editing = page"
            >
              {{ label('edit') }}
            </button>
          </li>
        </ul>
      </details>
    </template>

    <PublicPageDialog
      v-if="editing" :page="editing"
      @close="editing = undefined" @saved="onSaved"
    />
  </section>
</template>

<script setup lang="ts">
import { computed, onMounted, ref } from 'vue'
import { useI18n } from 'vue-i18n'
import { getAdminPublicPages, type ManagedPage } from '@/api/publicPages'
import Icon from '@/components/icons/Icon.vue'
import { footerLinks, mainLinks } from '@/content/catalog'
import { useAppStore } from '@/stores/app'
import PublicPageDialog from './PublicPageDialog.vue'

const { t } = useI18n()
const label = (key: string) => t('admin.productConfig.pages.' + key)
const app = useAppStore()
const loading = ref(true)
const editing = ref<ManagedPage>()
const pages = ref<ManagedPage[]>([])
const linkPaths = [...mainLinks, ...footerLinks].map(key => '/' + key)
const groups = computed(() => [
  { key: 'links', items: pages.value.filter(page => page.kind !== 'article')
    .sort((a, b) => linkPaths.indexOf(a.path) - linkPaths.indexOf(b.path)) },
  { key: 'articles', items: pages.value.filter(page => page.kind === 'article') }
])

function name(page: ManagedPage) {
  return page.kind === 'article' ? page.title : t('home.resources.' + page.path.slice(1))
}

async function load() {
  loading.value = true
  try {
    pages.value = await getAdminPublicPages()
  } catch {
    pages.value = []
  } finally {
    loading.value = false
  }
}

function onSaved(updated: ManagedPage[]) {
  pages.value = updated
  editing.value = undefined
  app.showSuccess(t('common.saved'))
}

onMounted(load)
</script>
