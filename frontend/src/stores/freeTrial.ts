import { defineStore } from 'pinia'
import { computed, ref, watch } from 'vue'
import { redeemAPI, type FreeTrialOffer } from '@/api/redeem'
import type { useAuthStore } from './auth'

// The header and redemption page mount together. Only the current account's
// latest request may publish an offer, even after switching back to that account.
const useFreeTrialStore = defineStore('free-trial', () => {
  const offer = ref<FreeTrialOffer | null>(null)
  const available = computed(() => offer.value?.enabled && offer.value.eligible && !offer.value.claimed)
  const quota = computed(() => '$' + (offer.value?.amount_usd ?? 0))
  let owner: number | undefined
  let pending: Promise<void> | undefined
  let generation = 0

  function dismiss() {
    generation++
    pending = undefined
    offer.value = null
  }

  function load(userId: number | undefined) {
    if (owner !== userId) {
      dismiss()
      owner = userId
    }
    if (!userId || pending) return pending
    const request = redeemAPI.getFreeTrialOffer()
      .then(value => {
        if (pending === request) offer.value = value
      })
      .catch(() => {
        // This optional promotion must not block ordinary redemption.
        if (pending === request) offer.value = null
      })
      .finally(() => {
        if (pending === request) pending = undefined
      })
    pending = request
    return request
  }

  async function claim() {
    if (!available.value || !offer.value) return
    const request = generation
    try {
      const result = await redeemAPI.claimFreeTrial(offer.value)
      if (generation !== request) return
      dismiss()
      return result
    } catch (err) {
      if (generation !== request) return
      dismiss()
      void load(owner)
      throw err
    }
  }

  return { offer, available, quota, load, claim, dismiss }
})

export function useFreeTrial(
  auth: Pick<ReturnType<typeof useAuthStore>, 'isAdmin' | 'isSimpleMode' | 'user'>,
  enabled: () => boolean = () => true
) {
  const trial = useFreeTrialStore()
  watch(
    () => !enabled() || auth.isSimpleMode || auth.isAdmin ? undefined : auth.user?.id,
    id => { void trial.load(id) },
    { immediate: true, flush: 'sync' }
  )
  return trial
}
