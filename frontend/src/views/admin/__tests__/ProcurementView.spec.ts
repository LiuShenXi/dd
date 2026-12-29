import { afterEach, describe, expect, it, vi } from 'vitest'
import { enableAutoUnmount, flushPromises, mount } from '@vue/test-utils'
import { createI18n } from 'vue-i18n'
import ProcurementView from '../ProcurementView.vue'
import procurement from '@/i18n/locales/zh/procurement'
import type { ProcurementSnapshot } from '@/types/procurement'

const get = vi.hoisted(() => vi.fn())
vi.mock('@/api/client', () => ({ apiClient: { get } }))
vi.mock('@/components/layout/AppLayout.vue', () => ({ default: { template: '<main><slot /></main>' } }))

enableAutoUnmount(afterEach)
afterEach(() => get.mockReset())

function fixture(): ProcurementSnapshot {
  const now = '2026-12-29T00:00:00+08:00'
  return {
    as_of: now, active_users: 10, price_cny: 350, weekly_quota: 500, boost_count: 2, boost_ratio: 0.1,
    group_id: 1, history_complete: true, sample_days: 28, sample_users: 3, person_days: 70, requests: 20,
    sample_start: '2026-12-01T00:00:00+08:00', sample_end: now, peak_5h: 150, peak_24h: 410,
    hours: Array.from({ length: 672 }, () => ({ demand: 2, concurrency: 0.2 })),
    accounts: [{
      id: 8, kind: '10x', plan: 'pro_10x', available: true, reason: '', concurrency: 8,
      weekly_quota: 2800, remaining_weekly: 2800, remaining_5h: null, used_5h_percent: null,
      used_weekly_percent: 0, expires_at: '2027-01-14T00:00:00+08:00', weekly_reset_at: null,
      reset_5h_at: null, observed_at: now, created_at: now, first_used_at: null, last_used_at: null
    }]
  }
}

async function open() {
  const i18n = createI18n({ legacy: false, locale: 'zh', messages: { zh: { procurement } } })
  const page = mount(ProcurementView, { global: { plugins: [i18n], stubs: { Icon: true } } })
  await flushPromises()
  return { page, field: (id: string) => page.get(`[data-testid="${id}"]`) }
}

describe('admin procurement page', () => {
  it('reads the GPT snapshot once, shows both horizons and keeps edits across refreshes', async () => {
    get.mockResolvedValueOnce({ data: fixture() })
    const { page, field } = await open()
    expect(get).toHaveBeenCalledWith('/admin/carpool/procurement')
    expect(field('comparison').findAll('tbody tr')).toHaveLength(4)
    const start = field('profit').text()
    await field('horizon-24').trigger('click')
    expect(field('profit').text()).not.toBe(start)
    await field('scale-50').trigger('click')
    await field('cheapPrice').setValue('46')
    await field('cheapDays').setValue('3.5')
    expect(get).toHaveBeenCalledTimes(1)
    get.mockResolvedValueOnce({ data: { ...fixture(), active_users: 20, price_cny: 390 } })
    await field('refresh').trigger('click')
    await flushPromises()
    expect(field('priceCny').attributes('placeholder')).toBe('390')
    expect((field('cheapPrice').element as HTMLInputElement).value).toBe('46')
    await field('cheapPrice').setValue('')
    expect(field('cheapPrice').attributes('placeholder')).toBe('30')
    expect(page.text()).toContain('50 人')
  })

  it('keeps unconfirmed 10x out of the reserve, respects zero and manual CPA totals, and clears back to auto', async () => {
    get.mockResolvedValue({ data: fixture() })
    const { page, field } = await open()
    await field('reserve5').setValue(1960)
    await field('fixed20_5').setValue('0')
    const order = () => field('purchase-regular').get('td:last-child').text()
    expect(order()).toBe('+7')
    await page.get('.stock-panel select').setValue('regular')
    expect(order()).toBe('+6')
    await field('regular-count').setValue('2')
    expect(order()).toBe('+5')
    expect(field('regular-balance').attributes('placeholder')).toBe('5600')
    await field('regular-count').setValue('0')
    expect(order()).toBe('+7')
    await field('regular-count').setValue('')
    expect(order()).toBe('+6')
    await field('regular-balance').setValue(-2)
    expect(field('new-cash').text()).toBe('—')
  })

  it('stays usable without a server, rejects invalid input and restores live data on request', async () => {
    get.mockRejectedValueOnce(new Error('offline'))
    const { page, field } = await open()
    expect(field('invalid').text()).toContain('付费人数')
    await field('scale-10').trigger('click')
    for (const [id, value] of Object.entries({ usage: 2400, peak5h: 120, peak24h: 380, peakConcurrency: 0.5 })) {
      await field(id).setValue(value)
    }
    expect(field('profit').text()).toContain('¥')
    await field('passRate').setValue('101')
    expect(field('invalid').text()).toContain('验收通过率')
    await field('passRate').setValue('0')
    expect(field('purchase-cheap').get('td:last-child').text()).toBe('0')
    get.mockResolvedValueOnce({ data: { ...fixture(), accounts: null } })
    await field('refresh').trigger('click')
    await flushPromises()
    expect(page.text()).toContain('在订 10 人')
    expect((field('usage').element as HTMLInputElement).value).toBe('2400')
  })
})

function mixedSnapshot(): ProcurementSnapshot {
  const data = fixture()
  const date = (offset: number) => new Date(Date.parse(data.as_of) + offset * 3600000).toISOString()
  const terms = ['two_seat', 'three_seat', 'four_seat'].map((code, i) => ({
    member: i + 1, starts_at: date(i === 2 ? 24 : -168), expires_at: date([12, 168, 336][i]),
    next_reset_at: null, remaining: 2000, boost_remaining: 0, concurrency: 2,
    usage_24h: i === 2 ? 0 : 24, usage_7d: i === 2 ? 0 : 168, observed_hours: i === 2 ? 0 : 168,
    price_cny: 300, weekly_quota: 2000, duration_days: 30, cycle_days: 7, boost_count: 0, boost_ratio: 0,
    group_id: 9, plan_id: i + 1, name: code, code, dual: false, history_complete: true
  }))
  return { ...data, group_id: 0, profile_type: 'gpt_carpool', active_users: 2, weekly_quota: 2000,
    usage_24h: 48, usage_7d: 336, subscriptions: terms, groups: [{ id: 9, name: 'Pool A' }],
    recent_hours: Array.from({ length: 168 }, () => ({ demand: 2, concurrency: 1 })),
    accounts: [{ ...data.accounts[0], kind: '20x', group_ids: [9], observed_at: data.as_of, remaining_weekly: 500 }] }
}

describe('live pool and staggered subscriptions', () => {
  it('keeps the live monitor independent of scale and scenario and prorates only booked term hours', async () => {
    get.mockResolvedValue({ data: mixedSnapshot() })
    const { page, field } = await open()
    expect(page.text()).not.toContain('四人车 · 28')
    expect(field('last24').text()).toBe('$48')
    expect(field('last7').text()).toBe('$336')
    expect(field('forecast24').text()).toBe('$36')
    expect(field('pool-monitor').attributes('data-risk')).toBe('ok')
    expect(field('pool-monitor').attributes('data-confidence')).toBe('limited')
    const actual = field('pool-monitor').text()
    expect(field('schedule').text()).toContain('二人车')
    expect(field('schedule').text()).toContain('三人车')
    expect(field('schedule').text()).toContain('四人车')
    expect(field('plan-basis').text()).toContain('13.5 人天')
    expect(page.get('.totals').text()).toContain('¥135')
    await field('window').setValue('1')
    expect(field('plan-basis').text()).toContain('1.5 人天')
    expect(page.get('.totals').text()).toContain('¥15')
    await field('scale-100').trigger('click')
    expect(field('plan-basis').text()).toContain('75 人天')
    await field('scenario').setValue('standard')
    await field('horizon-24').trigger('click')
    expect(field('pool-monitor').text()).toBe(actual)
    await field('risk-toggle').trigger('click')
    expect(field('risk-detail').text()).toContain('累计缺额')
  })

  it('separates inventory overrides between groups and restores them on return', async () => {
    const data = mixedSnapshot()
    get.mockResolvedValueOnce({ data }).mockResolvedValueOnce({ data: { ...data, group_id: 9 } })
      .mockResolvedValueOnce({ data })
    const { field } = await open()
    await field('max-count').setValue('0')
    expect(field('pool-monitor').attributes('data-risk')).toBe('critical')
    await field('pool-select').setValue('9')
    await flushPromises()
    expect(get).toHaveBeenLastCalledWith('/admin/carpool/procurement', { params: { group_id: 9 } })
    expect(field('pool-remaining').text()).toBe('$500')
    await field('pool-select').setValue('0')
    await flushPromises()
    expect(field('pool-remaining').text()).toBe('$0')
  })

  it('shows read-only quota estimates separately from confirmed supply', async () => {
    const data = mixedSnapshot()
    data.accounts[0].expires_at = null
    get.mockResolvedValueOnce({ data })
    const { field } = await open()
    expect(field('pool-remaining').text()).toBe('$500')
    expect(field('pool-monitor').attributes('data-risk')).toBe('unknown')
    await field('life-8').setValue('1')
    expect(field('pool-monitor').attributes('data-risk')).toBe('short')
  })
})

describe('procurement decisions', () => {
  it('keeps stable labels for the same operator without saving current entitlements', async () => {
    const data = fixture()
    get.mockResolvedValue({ data })
    localStorage.setItem('auth_user', JSON.stringify({ id: 45 }))
    const key = 'procurement:labels:v1:45'
    try {
      const { page, field } = await open()
      await page.get('.stock-panel select').setValue('regular')
      await page.get('.stock-panel .channel').setValue('A')
      await field('balance-8').setValue('812')
      expect(JSON.parse(localStorage.getItem(key)!)).toEqual({ 8: { offer: 'regular', channel: 'A' } })
      const second = await open()
      expect((second.page.get('.stock-panel select').element as HTMLSelectElement).value).toBe('regular')
      expect((second.field('balance-8').element as HTMLInputElement).value).toBe('')
      localStorage.setItem('auth_user', JSON.stringify({ id: 46 }))
      expect(((await open()).page.get('.stock-panel select').element as HTMLSelectElement).value).toBe('')
    } finally {
      localStorage.removeItem('auth_user')
      localStorage.removeItem(key)
    }
  })

  it('compares automatic objectives, controls growth separately from the monitor, and opens stress results', async () => {
    get.mockResolvedValue({ data: mixedSnapshot() })
    const { field, page } = await open()
    const actual = field('pool-monitor').text()
    expect(field('strategies').findAll('tbody tr')).toHaveLength(3)
    await field('strategy-stability').trigger('click')
    expect(field('strategy-stability').attributes('aria-pressed')).toBe('true')
    await field('percentile-99').trigger('click')
    await field('roster-mode').setValue('business')
    await field('renew-0').setValue('100')
    expect(page.get('.totals').text()).toContain('¥200')
    await field('renew-0').setValue('101')
    expect(field('invalid').text()).toContain('续费率')
    await field('roster-mode').setValue('steady')
    expect(field('plan-basis').text()).toContain('14 人天')
    expect(field('pool-monitor').text()).toBe(actual)
    const details = page.findAll('details').at(-1)!
    ;(details.element as HTMLDetailsElement).open = true
    await details.trigger('toggle')
    expect(field('outage-scenarios').findAll('tbody tr')).toHaveLength(4)
  })
})
