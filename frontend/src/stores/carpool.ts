import { defineStore } from 'pinia'
import { computed, ref, toRaw } from 'vue'
import { carpoolAPI } from '@/api/carpool'
import type { CarpoolBoostStatus, CarpoolDetails } from '@/types/carpool'

function createRequestKey(): string {
  if (typeof crypto !== 'undefined' && typeof crypto.randomUUID === 'function') return crypto.randomUUID()
  return `carpool-${Date.now()}-${Math.random().toString(36).slice(2)}`
}

export const useCarpoolStore = defineStore('carpool', () => {
  const details = ref<CarpoolDetails | null>(null)
  const selected = ref<'gpt' | 'gemini' | null>(null)
  const hasGPT = computed(() => !!(details.value?.term || details.value?.billing_mode === 'carpool'))
  const hasBoth = computed(() => !!details.value?.gemini && hasGPT.value)
  const usingGemini = computed(() => !!details.value?.gemini && (!hasGPT.value || selected.value === 'gemini'
    || (!selected.value && !details.value.quota && !!details.value.gemini.quota)))
  const current = computed(() => usingGemini.value ? details.value?.gemini ?? null : details.value)
  const boosts = ref<CarpoolBoostStatus | null>(null)
  const detailsLoading = ref(false)
  const detailsError = ref(false)
  const boostsLoading = ref(false)
  const claiming = ref(false)
  const claimKeys = new Map<boolean, string>()
  let identity: number | null = null
  let generation = 0
  let detailsRequestSequence = 0
  let boostsRequestSequence = 0
  let latestDetailsError: unknown = null
  let detailsRefreshTimer: ReturnType<typeof setInterval> | null = null

  const billingMode = computed(() => current.value?.billing_mode ?? (current.value ? (current.value.term || current.value.quota ? 'carpool' : 'standard') : null))
  const availableQuotaUsd = computed(() => billingMode.value === 'carpool' ? current.value?.quota?.available_usd ?? '0' : null)

  function selectPool(pool: 'gpt' | 'gemini') {
    if (claiming.value || !hasBoth.value) return
    const previous = usingGemini.value
    selected.value = pool
    if (usingGemini.value !== previous) invalidateBoosts()
  }

  function invalidateBoosts() {
    boostsRequestSequence++
    boosts.value = null
    boostsLoading.value = false
  }

  function isCurrentDetails(result: CarpoolDetails): boolean {
    return details.value !== null && toRaw(details.value) === result
  }

  function isCurrentDetailsError(error: unknown): boolean {
    return latestDetailsError === error
  }

  function setIdentity(userId: number | null) {
    if (identity === userId) return
    identity = userId
    generation += 1
    details.value = null
    boosts.value = null
    detailsLoading.value = false
    detailsError.value = false
    boostsLoading.value = false
    claiming.value = false
    selected.value = null
    claimKeys.clear()
    latestDetailsError = null
  }

  async function fetchDetails(): Promise<CarpoolDetails> {
    const requestGeneration = generation
    const requestSequence = ++detailsRequestSequence
    latestDetailsError = null
    detailsLoading.value = true
    try {
      const result = await carpoolAPI.getDetails()
      if (requestGeneration === generation && requestSequence === detailsRequestSequence) {
        const previous = usingGemini.value
        details.value = result
        if (previous !== usingGemini.value) invalidateBoosts()
        detailsError.value = false
        latestDetailsError = null
      }
      return result
    } catch (error) {
      if (requestGeneration === generation && requestSequence === detailsRequestSequence) {
        detailsError.value = true
        latestDetailsError = error
      }
      throw error
    } finally {
      if (requestGeneration === generation && requestSequence === detailsRequestSequence) detailsLoading.value = false
    }
  }

  async function fetchBoosts(): Promise<CarpoolBoostStatus> {
    const requestGeneration = generation
    const requestSequence = ++boostsRequestSequence
    boostsLoading.value = true
    try {
      const result = await (usingGemini.value ? carpoolAPI.getBoosts(true) : carpoolAPI.getBoosts())
      if (requestGeneration === generation && requestSequence === boostsRequestSequence) boosts.value = result
      return result
    } finally {
      if (requestGeneration === generation && requestSequence === boostsRequestSequence) boostsLoading.value = false
    }
  }

  async function claimBoost(): Promise<CarpoolBoostStatus> {
    if (claiming.value) throw new Error('CARPOOL_BOOST_IN_PROGRESS')
    claiming.value = true
    const gemini = usingGemini.value
    const claimKey = claimKeys.get(gemini) ?? createRequestKey()
    claimKeys.set(gemini, claimKey)
    const requestGeneration = generation
    try {
      const result = await (gemini ? carpoolAPI.claimBoost(claimKey, true) : carpoolAPI.claimBoost(claimKey))
      if (requestGeneration === generation) {
        if (gemini === usingGemini.value) boosts.value = result
        claimKeys.delete(gemini)
      }
      return result
    } finally {
      if (requestGeneration === generation) claiming.value = false
    }
  }

  function startDetailsPolling() {
    if (detailsRefreshTimer) return
    detailsRefreshTimer = setInterval(() => {
      if (document.visibilityState === 'visible') {
        void fetchDetails().catch((error) => {
          if (isCurrentDetailsError(error)) console.error('Failed to refresh carpool quota:', error)
        })
      }
    }, 45_000)
  }

  function stopDetailsPolling() {
    if (detailsRefreshTimer) clearInterval(detailsRefreshTimer)
    detailsRefreshTimer = null
  }

  function reset() {
    stopDetailsPolling()
    identity = null
    generation += 1
    detailsRequestSequence += 1
    boostsRequestSequence += 1
    details.value = null
    boosts.value = null
    detailsLoading.value = false
    detailsError.value = false
    boostsLoading.value = false
    claiming.value = false
    selected.value = null
    claimKeys.clear()
    latestDetailsError = null
  }

  return {
    details,
    current,
    hasBoth,
    usingGemini,
    selectPool,
    boosts,
    availableQuotaUsd,
    billingMode,
    isCurrentDetails,
    isCurrentDetailsError,
    detailsLoading,
    detailsError,
    boostsLoading,
    claiming,
    setIdentity,
    fetchDetails,
    fetchBoosts,
    claimBoost,
    startDetailsPolling,
    stopDetailsPolling,
    reset,
  }
})
