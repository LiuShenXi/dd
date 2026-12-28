<template>
  <div class="flex min-h-screen flex-col bg-white text-gray-950 dark:bg-dark-950 dark:text-white">
    <header class="border-b border-gray-200 dark:border-dark-800">
      <nav class="mx-auto flex max-w-5xl flex-wrap items-center justify-between gap-x-3 gap-y-1 px-5 py-3 sm:px-8">
        <router-link to="/" class="flex min-w-0 items-center gap-2.5">
          <img :src="logo || '/water-train-icon.webp'" alt="" class="h-9 w-9 rounded-xl object-contain" />
          <span class="truncate font-semibold">{{ app.siteName }}</span>
        </router-link>
        <PublicLinks class="order-last w-full sm:order-none sm:w-auto" />
        <router-link
          :to="auth.isAuthenticated ? (auth.isAdmin ? '/admin/dashboard' : '/dashboard') : '/login'"
          class="rounded-full bg-gray-900 px-4 py-2 text-sm font-medium text-white hover:bg-primary-800 dark:bg-white dark:text-dark-900 dark:hover:bg-primary-100"
        >
          {{ auth.isAuthenticated ? t('home.dashboard') : t('home.login') }}
        </router-link>
      </nav>
    </header>

    <main class="mx-auto w-full max-w-[50rem] flex-1 px-5 py-9 [overflow-wrap:anywhere] sm:px-8 sm:py-14">
      <article v-if="page" :key="page.path">
        <header class="mb-8 border-b border-gray-200 pb-7 dark:border-dark-800">
          <div class="mb-4 flex flex-wrap items-center gap-x-3 gap-y-2 text-sm text-gray-500 dark:text-dark-400">
            <router-link v-if="page.kind === 'article'" to="/guides" class="inline-flex items-center gap-1.5 text-primary-700 hover:underline dark:text-primary-300">
              <Icon name="arrowLeft" size="sm" aria-hidden="true" />
              {{ t('home.resources.guides') }}
            </router-link>
            <time :datetime="page.updated">{{ t('home.resources.updated', { date: page.updated }) }}</time>
          </div>
          <h1 lang="zh-CN" class="text-balance text-[1.65rem] font-bold leading-snug sm:text-4xl sm:leading-snug">{{ page.title }}</h1>
          <p lang="zh-CN" class="mt-4 text-base leading-8 text-gray-600 dark:text-dark-300">{{ page.description }}</p>
        </header>

        <PlanComparison v-if="page.kind === 'pricing'" />

        <div lang="zh-CN">
          <section v-for="section in page.sections" :key="section.heading" class="mb-9 space-y-3">
            <h2 class="text-xl font-semibold leading-8">{{ section.heading }}</h2>
            <p v-for="paragraph in section.paragraphs" :key="paragraph" class="whitespace-pre-wrap leading-8 text-gray-700 dark:text-dark-200">
              {{ paragraph }}
            </p>
            <ol v-if="section.steps?.length" class="list-decimal space-y-3 pl-6 leading-8 text-gray-700 marker:font-semibold marker:text-primary-700 dark:text-dark-200 dark:marker:text-primary-300">
              <li v-for="step in section.steps" :key="step" class="whitespace-pre-wrap pl-1">{{ step }}</li>
            </ol>
          </section>

          <ol v-if="page.kind === 'index'" class="divide-y divide-gray-200 border-y border-gray-200 dark:divide-dark-800 dark:border-dark-800">
            <li v-for="(guide, index) in articles" :key="guide.path">
              <router-link :to="guide.path" class="group flex items-baseline gap-3 py-6 sm:gap-5">
                <span aria-hidden="true" class="font-mono text-sm text-primary-700 dark:text-primary-300">{{ String(index + 1).padStart(2, '0') }}</span>
                <div class="flex-1">
                  <h2 class="text-lg font-semibold leading-7 group-hover:text-primary-700 dark:group-hover:text-primary-300">{{ guide.title }}</h2>
                  <p class="mt-2 text-sm leading-6 text-gray-600 dark:text-dark-300">{{ guide.description }}</p>
                </div>
                <Icon name="arrowRight" size="sm" class="shrink-0 text-primary-700 transition-transform group-hover:translate-x-1 dark:text-primary-300" aria-hidden="true" />
              </router-link>
            </li>
          </ol>
        </div>
        <RelatedPages :paths="page.related" />
      </article>
      <div v-else class="py-16 text-center">
        <h1 class="mb-6 text-2xl font-semibold">404 · {{ t('home.resources.missing') }}</h1>
        <router-link to="/" class="btn btn-primary">{{ t('home.products.backHome') }}</router-link>
      </div>
    </main>

    <footer class="border-t border-gray-200 dark:border-dark-800">
      <div class="mx-auto flex max-w-5xl flex-wrap items-center justify-between gap-3 px-5 py-5 sm:px-8">
        <router-link to="/" class="text-sm text-gray-600 hover:underline dark:text-dark-300">{{ t('home.products.backHome') }}</router-link>
        <PublicLinks footer />
      </div>
    </footer>
  </div>
</template>

<script setup lang="ts">
import { computed } from 'vue'
import { useRoute } from 'vue-router'
import { useI18n } from 'vue-i18n'
import { useAppStore, useAuthStore } from '@/stores'
import { sanitizeUrl } from '@/utils/url'
import { pages } from '@/content/catalog'
import PublicLinks from '@/components/home/PublicLinks.vue'
import RelatedPages from '@/components/home/RelatedPages.vue'
import PlanComparison from '@/components/home/PlanComparison.vue'
import Icon from '@/components/icons/Icon.vue'

const { t } = useI18n()
const route = useRoute()
const app = useAppStore()
const auth = useAuthStore()
const logo = computed(() => sanitizeUrl(app.siteLogo || '', { allowRelative: true, allowDataUrl: true }))
const page = computed(() => pages.find(item => item.path === route.path.replace(/\/$/, '')))
const articles = pages.filter(item => item.kind === 'article')
</script>
