import { afterEach, describe, expect, it, vi } from 'vitest'
import { enableAutoUnmount, flushPromises, mount } from '@vue/test-utils'
import SubscriptionsView from '../SubscriptionsView.vue'

const getMySubscriptions = vi.hoisted(() => vi.fn())
vi.mock('@/api/subscriptions', () => ({ default: { getMySubscriptions } }))
vi.mock('@/stores/auth', () => ({ useAuthStore: () => ({ user: { id: 1 } }) }))
vi.mock('@/stores/app', () => ({ useAppStore: () => ({}) }))
vi.mock('@/stores/subscriptions', () => ({
  useSubscriptionStore: () => ({
    termSummaries: [], fetchTermSummaries: async () => [], isCurrentTermSummaries: () => true
  })
}))
vi.mock('vue-router', () => ({ useRouter: () => ({}) }))
vi.mock('vue-i18n', async importOriginal => ({
  ...await importOriginal<typeof import('vue-i18n')>(),
  useI18n: () => ({ t: (key: string) => key })
}))

enableAutoUnmount(afterEach)
describe('subscription usage after the first week', () => {
  it.each([true, false])('keeps a 28-day trial distinct from a regular 28-day plan (is_trial=%s)', async trial => {
    const day = 24 * 60 * 60 * 1000
    const start = new Date(Date.now() - 8 * day).toISOString()
    getMySubscriptions.mockResolvedValue([{
      id: 1, group_id: 3, quota_mode: 'windows', status: 'active', is_trial: trial,
      starts_at: start, expires_at: new Date(Date.now() + 20 * day).toISOString(),
      group: { name: 'GPT', platform: 'openai', weekly_limit_usd: 5, monthly_limit_usd: 100 },
      weekly_usage_usd: 2, weekly_window_start: start, monthly_window_start: start,
      invite_boost_total_usd: 50, invite_boost_remaining_usd: 12.75
    }])
    const wrapper = mount(SubscriptionsView, {
      global: { stubs: { AppLayout: { template: '<main><slot /></main>' }, Icon: true } }
    })
    await flushPromises()
    const text = wrapper.text()
    expect(text).toContain(trial ? 'keyUsage.totalQuota' : 'userSubscriptions.weekly')
    expect(text).toContain('$2.00 / $5.00')
    expect(text).toContain(trial ? 'affiliate.boost.includedBalance' : 'affiliate.boost.balance')
    expect(text).toContain('12.75')
    expect(text).toContain('userSubscriptions.daysRemaining')
    expect(text.match(/userSubscriptions\.resetIn/g) ?? []).toHaveLength(trial ? 0 : 2)
  })
})
