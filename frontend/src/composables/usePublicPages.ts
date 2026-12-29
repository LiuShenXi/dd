import { computed, onScopeDispose, ref, shallowRef, watch, type Ref } from 'vue'
import { getAdminPublicPages, getPublicPages, type ManagedPage } from '@/api/publicPages'
import type { PublicPage } from '@/content/catalog'
import { useAuthStore } from '@/stores'

// View-scoped: never persist drafts or put them in the shared public settings.
// Recheck on navigation, account changes and returning from another tab.
export function usePublicPages(enabled: Ref<boolean>, path: () => string = () => '/') {
  const auth = useAuthStore()
  const admin = computed(() => auth.isAuthenticated && auth.isAdmin)
  const pages = shallowRef<(ManagedPage | PublicPage)[]>([])
  const published = computed(() => pages.value.filter(p => !('visible' in p) || p.visible))
  const loading = ref(false)
  const failed = ref(false)
  let generation = 0

  async function load(background = false) {
    const request = ++generation
    if (!background || !enabled.value) pages.value = []
    failed.value = false
    loading.value = enabled.value && !pages.value.length
    if (!enabled.value) return
    try {
      const result = await (admin.value ? getAdminPublicPages() : getPublicPages())
      if (request !== generation) return
      pages.value = admin.value ? result : result.filter(p => !('visible' in p) || p.visible === true)
    } catch {
      if (request === generation) {
        pages.value = []
        failed.value = true
      }
    } finally {
      if (request === generation) loading.value = false
    }
  }

  const reload = () => load()
  watch([enabled, path, admin, () => auth.user?.id], reload, { immediate: true })

  function onVisible() {
    if (document.visibilityState === 'visible') void load(true)
  }
  function onStorage(event: StorageEvent) {
    if (event.key === 'auth_user' || event.key === null) void reload()
  }
  document.addEventListener('visibilitychange', onVisible)
  window.addEventListener('storage', onStorage)
  onScopeDispose(() => {
    generation++
    document.removeEventListener('visibilitychange', onVisible)
    window.removeEventListener('storage', onStorage)
  })
  return { pages, published, loading, failed, reload }
}
