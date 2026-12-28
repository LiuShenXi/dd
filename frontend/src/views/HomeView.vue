<template>
  <!-- Custom Home Content: Full Page Mode -->
  <div v-if="hasHomeContent" class="min-h-screen">
    <!-- iframe mode -->
    <iframe
      v-if="isHomeContentUrl"
      :src="homeContent.trim()"
      class="h-screen w-full border-0"
      allowfullscreen
    ></iframe>
    <!-- HTML mode - SECURITY: homeContent is admin-only setting, XSS risk is acceptable -->
    <div v-else v-html="homeContent"></div>
  </div>

  <!-- Compact Home Page -->
  <div
    v-else-if="compactHomeEnabled"
    data-testid="compact-home"
    class="flex min-h-screen flex-col bg-gray-50 text-gray-900 dark:bg-dark-950 dark:text-white"
  >
    <header class="border-b border-gray-200 px-4 py-4 sm:px-6 dark:border-dark-800">
      <nav class="mx-auto flex max-w-5xl flex-wrap items-center justify-between gap-3 sm:gap-4">
        <div class="flex min-w-0 flex-1 items-center gap-3">
          <img
            :src="siteLogo || '/water-train-logo.png'"
            alt="Logo"
            class="h-9 w-9 shrink-0 rounded-lg object-contain"
          />
          <span class="min-w-0 truncate text-base font-semibold">{{ siteName }}</span>
        </div>
        <div class="flex max-w-full shrink-0 flex-wrap items-center justify-end gap-2">
          <LocaleSwitcher />
          <a
            v-if="docUrl"
            :href="docUrl"
            target="_blank"
            rel="noopener noreferrer"
            class="flex h-10 w-10 shrink-0 items-center justify-center rounded-lg text-gray-500 hover:bg-gray-100 dark:text-dark-400 dark:hover:bg-dark-800"
            :title="t('home.viewDocs')"
          >
            <Icon name="book" size="md" />
          </a>
          <router-link
            v-if="showModelPlazaEntry"
            to="/model-plaza"
            class="flex h-10 shrink-0 items-center gap-1.5 rounded-lg px-2.5 text-sm font-medium text-gray-500 hover:bg-gray-100 hover:text-gray-700 dark:text-dark-400 dark:hover:bg-dark-800 dark:hover:text-white"
            :title="t('nav.modelPlaza')"
          >
            <Icon name="grid" size="md" />
            <span class="hidden sm:inline">{{ t('nav.modelPlaza') }}</span>
          </router-link>
          <button
            class="flex h-10 w-10 shrink-0 items-center justify-center rounded-lg text-gray-500 hover:bg-gray-100 dark:text-dark-400 dark:hover:bg-dark-800"
            :title="isDark ? t('home.switchToLight') : t('home.switchToDark')"
            @click="toggleTheme"
          >
            <Icon v-if="isDark" name="sun" size="md" />
            <Icon v-else name="moon" size="md" />
          </button>
          <FreeTrialLink v-if="trial.available" :quota="trial.quota" data-testid="home-free-trial" />
          <router-link
            :to="isAuthenticated ? dashboardPath : '/login'"
            class="inline-flex min-h-10 shrink-0 items-center justify-center rounded-lg bg-gray-900 px-4 py-2 text-sm font-medium text-white hover:bg-gray-800 dark:bg-white dark:text-gray-900 dark:hover:bg-gray-200"
          >
            {{ isAuthenticated ? t('home.dashboard') : t('home.login') }}
          </router-link>
        </div>
      </nav>
    </header>

    <main class="flex min-w-0 flex-1 items-center justify-center px-4 py-16 sm:px-6">
      <div class="min-w-0 max-w-2xl text-center">
        <img
          :src="siteLogo || '/water-train-logo.png'"
          alt="Logo"
          class="mx-auto mb-6 h-20 w-20 rounded-2xl object-contain"
        />
        <h1 class="[overflow-wrap:anywhere] text-3xl font-bold md:text-4xl">{{ siteName }}</h1>
        <p class="mt-4 whitespace-pre-wrap [overflow-wrap:anywhere] text-base text-gray-600 dark:text-dark-300">{{ siteSubtitle }}</p>
        <HomeActions
          compact
          class="mt-8"
          :to="isAuthenticated ? dashboardPath : '/login'"
          :label="isAuthenticated ? t('home.goToDashboard') : t('home.login')"
          :show-redeem="showRedeem"
        />
      </div>
    </main>

    <footer class="min-w-0 border-t border-gray-200 px-4 py-5 text-center text-sm text-gray-500 [overflow-wrap:anywhere] sm:px-6 dark:border-dark-800 dark:text-dark-400">
      &copy; {{ currentYear }} {{ siteName }}
    </footer>
  </div>

  <!-- Default Home Page -->
  <div
    v-else
    class="relative flex min-h-screen flex-col overflow-hidden bg-gradient-to-br from-gray-50 via-primary-50/30 to-gray-100 dark:from-dark-950 dark:via-dark-900 dark:to-dark-950"
  >
    <!-- Background Decorations -->
    <div v-if="!christmas" class="pointer-events-none absolute inset-0 overflow-hidden">
      <div
        class="absolute -right-40 -top-40 h-96 w-96 rounded-full bg-primary-400/20 blur-3xl"
      ></div>
      <div
        class="absolute -bottom-40 -left-40 h-96 w-96 rounded-full bg-primary-500/15 blur-3xl"
      ></div>
      <div
        class="absolute left-1/3 top-1/4 h-72 w-72 rounded-full bg-primary-300/10 blur-3xl"
      ></div>
      <div
        class="absolute bottom-1/4 right-1/4 h-64 w-64 rounded-full bg-primary-400/10 blur-3xl"
      ></div>
      <div
        class="absolute inset-0 bg-[linear-gradient(rgba(20,184,166,0.03)_1px,transparent_1px),linear-gradient(90deg,rgba(20,184,166,0.03)_1px,transparent_1px)] bg-[size:64px_64px]"
      ></div>
    </div>

    <!-- Header -->
    <header class="relative z-20 py-4" :class="trial.available ? 'px-3 sm:px-6' : 'px-6'">
      <nav class="mx-auto flex max-w-6xl items-center justify-between">
        <!-- Logo -->
        <div class="flex shrink-0 items-center">
          <div class="h-10 w-10 overflow-hidden rounded-xl shadow-md">
            <img :src="siteLogo || '/water-train-icon.webp'" alt="Logo" class="h-full w-full object-contain" />
          </div>
        </div>

        <!-- Nav Actions -->
        <div class="flex min-w-0 flex-wrap items-center justify-end" :class="christmas || trial.available ? 'gap-1 sm:gap-3' : 'gap-3'">
          <!-- Language Switcher -->
          <LocaleSwitcher />

          <!-- Doc Link -->
          <a
            v-if="docUrl"
            :href="docUrl"
            target="_blank"
            rel="noopener noreferrer"
            class="rounded-lg p-2 text-gray-500 transition-colors hover:bg-gray-100 hover:text-gray-700 dark:text-dark-400 dark:hover:bg-dark-800 dark:hover:text-white"
            :title="t('home.viewDocs')"
          >
            <Icon name="book" size="md" />
          </a>

          <!-- Model Plaza Link -->
          <router-link
            v-if="showModelPlazaEntry"
            to="/model-plaza"
            class="inline-flex items-center gap-1.5 rounded-lg p-2 text-sm text-gray-500 transition-colors hover:bg-gray-100 hover:text-gray-700 dark:text-dark-400 dark:hover:bg-dark-800 dark:hover:text-white"
            :title="t('nav.modelPlaza')"
          >
            <Icon name="grid" size="md" />
            <span class="hidden sm:inline">{{ t('nav.modelPlaza') }}</span>
          </router-link>

          <button
            v-if="christmas"
            type="button"
            class="rounded-lg p-2 text-teal-800 hover:bg-white/60 focus-visible:outline-teal-700 motion-reduce:hidden dark:text-teal-100 dark:hover:bg-white/10"
            :title="paused ? t('home.resumeWinter') : t('home.pauseWinter')"
            :aria-label="paused ? t('home.resumeWinter') : t('home.pauseWinter')"
            @click="toggleChristmas"
          >
            <svg aria-hidden="true" width="20" height="20" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.7" stroke-linecap="round" stroke-linejoin="round">
              <path v-for="angle in [0, 60, 120]" :key="angle" :transform="`rotate(${angle} 12 12)`" d="M12 1v22M9 3l3 3 3-3M9 21l3-3 3 3" />
              <path v-if="paused" d="M2 2l20 20" stroke-width="2.5" />
            </svg>
          </button>

          <!-- Theme Toggle -->
          <button
            @click="toggleTheme"
            class="rounded-lg p-2 text-gray-500 transition-colors hover:bg-gray-100 hover:text-gray-700 dark:text-dark-400 dark:hover:bg-dark-800 dark:hover:text-white"
            :title="isDark ? t('home.switchToLight') : t('home.switchToDark')"
          >
            <Icon v-if="isDark" name="sun" size="md" />
            <Icon v-else name="moon" size="md" />
          </button>

          <FreeTrialLink v-if="trial.available" :quota="trial.quota" data-testid="home-free-trial" />
          <!-- Login / Dashboard Button -->
          <router-link
            v-if="isAuthenticated"
            :to="dashboardPath"
            class="inline-flex items-center gap-1.5 rounded-full bg-gray-900 py-1 pl-1 pr-2.5 transition-colors hover:bg-gray-800 dark:bg-gray-800 dark:hover:bg-gray-700"
          >
            <span
              class="flex h-5 w-5 items-center justify-center rounded-full bg-gradient-to-br from-primary-400 to-primary-600 text-[10px] font-semibold text-white"
            >
              {{ userInitial }}
            </span>
            <span class="text-xs font-medium text-white">{{ t('home.dashboard') }}</span>
            <svg
              class="h-3 w-3 text-gray-400"
              :class="{ 'hidden min-[420px]:block': trial.available }"
              fill="none"
              viewBox="0 0 24 24"
              stroke="currentColor"
              stroke-width="2"
            >
              <path
                stroke-linecap="round"
                stroke-linejoin="round"
                d="M4.5 19.5l15-15m0 0H8.25m11.25 0v11.25"
              />
            </svg>
          </router-link>
          <router-link
            v-else
            to="/login"
            class="inline-flex items-center rounded-full bg-gray-900 px-3 py-1 text-xs font-medium text-white transition-colors hover:bg-gray-800 dark:bg-gray-800 dark:hover:bg-gray-700"
          >
            {{ t('home.login') }}
          </router-link>
        </div>
      </nav>
    </header>

    <!-- Main Content -->
    <main class="relative z-10 flex-1 px-6 pb-16" :class="christmas ? 'pt-6' : 'pt-16'">
      <div class="mx-auto max-w-6xl">
        <!-- Hero Section - Left/Right Layout -->
        <div
          class="mb-12 flex flex-col items-center gap-10 lg:flex-row lg:gap-16"
          :class="{ 'justify-center': !showHero, 'winter-hero lg:mb-16': christmas }"
        >
          <!-- Left: Text Content -->
          <div
            v-if="showHero || showRedeem"
            class="min-w-0 max-w-full flex-1 text-center [overflow-wrap:anywhere] lg:text-left"
            :class="{ 'winter-copy': christmas }"
          >
            <ChristmasScene v-if="christmas" :paused="paused" />
            <h1
              v-if="copy.hero_title"
              class="text-4xl font-bold text-gray-900 dark:text-white md:text-5xl lg:text-6xl"
            >
              {{ copy.hero_title }}
            </h1>
            <p v-if="copy.hero_subtitle" class="text-lg text-gray-600 dark:text-dark-300 md:text-xl" :class="{ 'mt-4': copy.hero_title }">
              {{ copy.hero_subtitle }}
            </p>
            <HomeActions
              v-if="heroButton || showRedeem"
              :class="{ 'mt-8': copy.hero_title || copy.hero_subtitle }"
              :to="isAuthenticated ? dashboardPath : '/login'"
              :label="heroButton"
              :show-redeem="showRedeem"
            />
          </div>

          <HomeModelEstimates />
        </div>
      </div>

      <div v-if="carpoolProducts.length" class="mx-auto max-w-[96rem]">
        <section id="plans" :aria-labelledby="copy.title ? 'plans-title' : undefined" class="mb-16">
          <div v-if="copy.title || promotion" class="mb-10 space-y-3 text-center [overflow-wrap:anywhere]" :class="{ 'winter-plans': christmas }">
            <h2 v-if="copy.title" id="plans-title" class="text-2xl font-bold text-gray-900 dark:text-white md:text-3xl">
              {{ copy.title }}
            </h2>
            <p v-if="promotion" class="text-sm text-gray-600 dark:text-dark-400 md:text-base">
              {{ promotion }}
            </p>
          </div>

          <div
            class="mx-auto grid gap-6 sm:grid-cols-2"
            :class="carpoolProducts.length >= 4 ? 'max-w-3xl lg:max-w-6xl lg:grid-cols-3 xl:max-w-none xl:grid-cols-4' : 'max-w-6xl lg:grid-cols-3'"
          >
            <CarpoolProductCard
              v-for="product in carpoolProducts"
              :key="product.id"
              :product="product"
              :hide-shop="!showRedeem"
            />
          </div>

          <p v-if="contact" class="mt-8 text-center text-sm text-gray-500 [overflow-wrap:anywhere] dark:text-dark-400">
            {{ contact }}
          </p>
        </section>
      </div>
    </main>

    <!-- Footer -->
    <footer class="relative z-10 border-t border-gray-200/50 px-6 py-8 dark:border-dark-800/50">
      <div
        class="mx-auto flex max-w-6xl flex-col items-center justify-center gap-4 text-center sm:flex-row sm:text-left"
      >
        <p class="text-sm text-gray-500 dark:text-dark-400">
          &copy; {{ currentYear }} {{ siteName }}. {{ t('home.footer.allRightsReserved') }}
        </p>
        <div class="flex items-center gap-4">
          <a
            v-if="docUrl"
            :href="docUrl"
            target="_blank"
            rel="noopener noreferrer"
            class="text-sm text-gray-500 transition-colors hover:text-gray-700 dark:text-dark-400 dark:hover:text-white"
          >
            {{ t('home.docs') }}
          </a>
          <a
            :href="githubUrl"
            target="_blank"
            rel="noopener noreferrer"
            class="text-sm text-gray-500 transition-colors hover:text-gray-700 dark:text-dark-400 dark:hover:text-white"
          >
            GitHub
          </a>
        </div>
      </div>
    </footer>
  </div>
</template>

<script setup lang="ts">
import { ref, computed, onMounted } from 'vue'
import { useI18n } from 'vue-i18n'
import { isBuiltInSiteName } from '@/utils/branding'
import { useAuthStore, useAppStore } from '@/stores'
import { useFreeTrial } from '@/stores/freeTrial'
import FreeTrialLink from '@/components/common/FreeTrialLink.vue'
import LocaleSwitcher from '@/components/common/LocaleSwitcher.vue'
import Icon from '@/components/icons/Icon.vue'
import { sanitizeUrl } from '@/utils/url'
import { FeatureFlags, isFeatureFlagEnabled } from '@/utils/featureFlags'
import CarpoolProductCard from '@/components/home/CarpoolProductCard.vue'
import HomeActions from '@/components/home/HomeActions.vue'
import HomeModelEstimates from '@/components/home/HomeModelEstimates.vue'
import ChristmasScene from '@/components/home/ChristmasScene.vue'
import { localizedHomeCopy } from '@/i18n/homeCopy'
import { useHomeCopyDefaults } from '@/composables/useHomeCopyDefaults'
import { useHomeProducts } from '@/composables/useHomeProducts'

const { t, locale } = useI18n()

const authStore = useAuthStore()
const appStore = useAppStore()

// Site settings - directly from appStore (already initialized from injected config)
const defaults = useHomeCopyDefaults()
const siteName = computed(() => defaults.value.hero_title)
const siteSubtitle = computed(() => defaults.value.hero_subtitle)
const siteLogo = computed(() => sanitizeUrl(appStore.cachedPublicSettings?.site_logo || appStore.siteLogo || '', { allowRelative: true, allowDataUrl: true }))
const docUrl = computed(() => sanitizeUrl(appStore.cachedPublicSettings?.doc_url || appStore.docUrl || ''))
const homeContent = computed(() => appStore.cachedPublicSettings?.home_content || '')
const hasHomeContent = computed(() => homeContent.value.trim().length > 0)
const compactHomeEnabled = computed(() => appStore.cachedPublicSettings?.compact_home_enabled === true)
const modelPlazaEnabled = computed(() => isFeatureFlagEnabled(FeatureFlags.modelPlaza))

// Check if homeContent is a URL (for iframe display)
const isHomeContentUrl = computed(() => {
  const content = homeContent.value.trim()
  return content.startsWith('http://') || content.startsWith('https://')
})

// Theme
const isDark = ref(document.documentElement.classList.contains('dark'))

// GitHub URL
const githubUrl = 'https://github.com/Wei-Shaw/sub2api'

// Auth state
const isAuthenticated = computed(() => authStore.isAuthenticated)
const showRedeem = computed(() => !authStore.isSimpleMode && !appStore.backendModeEnabled)
const trial = useFreeTrial(authStore, () => isAuthenticated.value && showRedeem.value && !hasHomeContent.value)
const modelPlazaRequiresAuth = computed(
  () => appStore.cachedPublicSettings?.model_plaza_require_auth === true,
)
const showModelPlazaEntry = computed(
  () => modelPlazaEnabled.value && (isAuthenticated.value || !modelPlazaRequiresAuth.value),
)
const isAdmin = computed(() => authStore.isAdmin)
const dashboardPath = computed(() => isAdmin.value ? '/admin/dashboard' : '/dashboard')
const userInitial = computed(() => {
  const user = authStore.user
  if (!user || !user.email) return ''
  return user.email.charAt(0).toUpperCase()
})

// Current year for footer
const currentYear = computed(() => new Date().getFullYear())

const { products: carpoolProducts, data } = useHomeProducts()
const copy = computed(() => ({ ...defaults.value, ...localizedHomeCopy(data.value?.copy, locale.value) }))
const heroButton = computed(() => isAuthenticated.value ? copy.value.go_to_dashboard : copy.value.get_started)
const showHero = computed(() => copy.value.hero_title || copy.value.hero_subtitle || heroButton.value)
const christmas = computed(() =>
  Boolean(showHero.value) && new Date().getMonth() === 11 &&
  isBuiltInSiteName(appStore.cachedPublicSettings?.site_name || appStore.siteName)
)
const pauseKey = 'home:christmas-paused'
const paused = ref(localStorage.getItem(pauseKey) === 'true')

function toggleChristmas() {
  paused.value = !paused.value
  localStorage.setItem(pauseKey, String(paused.value))
}

// 接口失败时保留待定卡片，但不发布可能已撤下的优惠或联系方式。
const promotion = computed(() => data.value ? copy.value.subtitle : '')
const contact = computed(() => {
  if (!data.value || data.value.hide_contact) return ''
  return data.value.contact?.trim() || defaults.value.contact
})

// Toggle theme
function toggleTheme() {
  isDark.value = !isDark.value
  document.documentElement.classList.toggle('dark', isDark.value)
  localStorage.setItem('theme', isDark.value ? 'dark' : 'light')
}

// Initialize theme
function initTheme() {
  const savedTheme = localStorage.getItem('theme')
  if (
    savedTheme === 'dark' ||
    (!savedTheme && window.matchMedia('(prefers-color-scheme: dark)').matches)
  ) {
    isDark.value = true
    document.documentElement.classList.add('dark')
  }
}

onMounted(() => {
  initTheme()

  // Check auth state
  authStore.checkAuth()

  // Ensure public settings are loaded (will use cache if already loaded from injected config)
  if (!appStore.publicSettingsLoaded) {
    appStore.fetchPublicSettings()
  }
})
</script>

<style scoped>
.winter-hero {
  position: relative;
  isolation: isolate;
}

.winter-copy {
  position: relative;
  width: 100%;
  padding-bottom: clamp(9rem, 38vw, 12rem);
}

.winter-copy h1 {
  position: relative;
  width: fit-content;
  margin-inline: auto;
  color: #123e50;
  letter-spacing: .035em;
  text-shadow: 0 2px 0 #fff9;
}

.winter-copy h1::after {
  content: '';
  position: absolute;
  top: -.58em;
  right: -.51em;
  width: 1.35em;
  height: .96em;
  background: url('@/assets/christmas-hat.svg') center / contain no-repeat;
  pointer-events: none;
}

.winter-copy p {
  color: #234c5c;
  text-shadow: 0 1px 3px #fff;
}

.winter-plans p {
  color: #ad3937;
  font-weight: 500;
}

.dark .winter-copy h1,
.dark .winter-copy p {
  color: #f2fbff;
  text-shadow: 0 1px 6px #062137;
}

.dark .winter-plans p {
  color: #ffb7aa;
}

@media (min-width: 1024px) {
  .winter-copy h1 { margin-inline: 0; }

  .winter-copy {
    position: static;
    align-self: stretch;
    display: flex;
    flex-direction: column;
    justify-content: center;
    min-height: 24rem;
    padding-block: 1.5rem 10rem;
  }
}
</style>
