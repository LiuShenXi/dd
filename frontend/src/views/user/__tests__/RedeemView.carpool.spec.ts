import { afterEach, beforeAll, beforeEach, describe, expect, it, vi } from 'vitest'
import { reactive } from 'vue'
import { createPinia } from 'pinia'
import { enableAutoUnmount, flushPromises, mount, RouterLinkStub } from '@vue/test-utils'
import { i18n, loadLocaleMessages } from '@/i18n'
import { useCarpoolStore } from '@/stores/carpool'
import RedeemView from '../RedeemView.vue'

const mock = vi.hoisted(() => ({
  get: vi.fn(), post: vi.fn(), redeem: vi.fn(), refreshUser: vi.fn(), getDetails: vi.fn(),
  showError: vi.fn(), showSuccess: vi.fn(), showWarning: vi.fn()
}))
const user = reactive({ id: 1, balance: 10, concurrency: 2 })
const route = reactive({ query: { scope_id: '1' } })
vi.mock('vue-router', () => ({ useRoute: () => route }))
vi.mock('@/api/redeem', () => ({ redeemAPI: { getFreeTrialOffer: async () => ({ enabled: false }) } }))
vi.mock('@/api/client', () => ({ apiClient: { get: mock.get, post: mock.post } }))
vi.mock('@/api/carpool', () => ({ carpoolAPI: { getDetails: mock.getDetails } }))
vi.mock('@/api', () => ({
  redeemAPI: { redeem: mock.redeem, getHistory: async () => ({ items: [], total: 0 }) },
  authAPI: { getPublicSettings: async () => ({ contact_info: 'test-support' }) }
}))
vi.mock('@/stores/auth', () => ({ useAuthStore: () => ({ user, refreshUser: mock.refreshUser }) }))
vi.mock('@/stores/subscriptions', () => ({ useSubscriptionStore: () => ({}) }))
vi.mock('@/stores/app', () => ({ useAppStore: () => mock }))

const plan = {
  scope_id: 1, plan_id: 31, code: 'four_seat', name: 'pro', duration_days: 28,
  price_cny: '330.50', weekly_quota_usd: '275.00', boost_count: 2,
  buy_url: 'https://shop.example.com/buy/gpt?sku=31'
}
const receipt = {
  scope_id: 1, plan_id: 31, term_id: 123, plan_name: 'pro',
  starts_at: '2026-12-23T18:30:27Z', expires_at: '2027-01-20T18:30:27Z', renewed: false
}
const voucher = 'ST-0123-ABCD-2345-ABCD-4567-ABCD-6789-ABCD'

async function mountRedeem() {
  const wrapper = mount(RedeemView, {
    global: {
      plugins: [createPinia(), i18n],
      stubs: { AppLayout: { template: '<main><slot /></main>' }, RouterLink: RouterLinkStub, Icon: true }
    }
  })
  await flushPromises()
  return wrapper
}

enableAutoUnmount(afterEach)

describe('Monthly pass purchase and redemption at /redeem', () => {
  beforeAll(async () => {
    await Promise.all([loadLocaleMessages('zh'), loadLocaleMessages('en')])
  })
  beforeEach(() => {
    vi.clearAllMocks()
    user.id = 1
    route.query.scope_id = '1'
    i18n.global.locale.value = 'zh'
    mock.get.mockResolvedValue({ data: { items: [plan] } })
    mock.post.mockResolvedValue({ data: receipt })
    mock.getDetails.mockResolvedValue({ billing_mode: 'carpool', quota: { available_usd: '275' } })
    mock.refreshUser.mockResolvedValue(user)
  })

  it('honors the linked pool, shows its live price and opens only bare HTTPS product links', async () => {
    route.query.scope_id = '3'
    mock.get.mockResolvedValue({ data: { items: [
      plan,
      { ...plan, scope_id: 3, price_cny: '490', buy_url: 'https://shop.example.com/dual' },
      ...['http://shop.example.com', 'https://secret@shop.example.com', 'javascript:alert(1)', '/local', '', 'https://shop.example.com/?access_token=bad']
        .map((buy_url, i) => ({ ...plan, plan_id: i + 100, buy_url }))
    ] } })
    const view = await mountRedeem()
    expect(mock.get).toHaveBeenCalledWith('/user/carpool/shop')
    expect(view.get('[aria-pressed="true"]').text()).toContain('双拼')
    expect(view.text()).toContain('$275 × 2')
    expect(view.text()).toContain('¥490')
    expect(view.get('a[target]').attributes('href')).toBe('https://shop.example.com/dual')
    const focus = vi.spyOn(view.get<HTMLInputElement>('#code').element, 'focus')
    await view.get('[aria-labelledby="monthly-shop"] button').trigger('click')
    expect(focus).toHaveBeenCalledOnce()
    await view.get('[aria-pressed="false"]').trigger('click')
    expect(view.findAll('a[target]')).toHaveLength(1)
    expect(view.get('a[target]').attributes()).toMatchObject({
      href: plan.buy_url, rel: 'noopener noreferrer', target: '_blank'
    })
    expect(view.text()).toContain('¥330.5')
    route.query.scope_id = '2'
    await flushPromises()
    expect(view.find('a[target]').exists()).toBe(false)
    expect(view.get('[aria-labelledby="monthly-shop"]').text()).toContain('test-support')
  })

  it('shows the server’s purchase blocks even when an old product URL is present', async () => {
    mock.get.mockResolvedValue({ data: { items: ['balance', 'group', 'plan']
      .map((blocked_reason, i) => ({ ...plan, plan_id: i + 1, blocked_reason, buy_url: i ? '' : plan.buy_url })) } })
    const view = await mountRedeem()
    expect(view.find('a[target]').exists()).toBe(false)
    expect(view.text()).toContain('处理账户余额')
    expect(view.text()).toContain('密钥不匹配')
    expect(view.text()).toContain('仅可续费')
  })

  it('shows the latest receipts in server order even without listings, using Beijing time and only code tails', async () => {
    mock.get.mockResolvedValueOnce({ data: { items: [], recent: [
      { ...receipt, scope_id: 3, renewed: true, code_hint: 'ABC12345', used_at: '2026-12-07T16:00:00Z' },
      { ...receipt, code_hint: 'DEF67890', used_at: '2026-11-01T16:00:00Z' }
    ] } })
    const view = await mountRedeem()
    expect(view.text()).toContain('普通兑换码说明')
    expect(view.text()).toContain('普通兑换与账户变动')
    const history = view.get('details')
    expect(history.attributes('open')).toBeUndefined()
    expect(history.get('summary').text()).toBe('月卡兑换记录')
    await history.get('summary').trigger('click')
    expect(history.text()).toContain('兑换时的回执')
    const rows = history.findAll('li')
    expect(rows).toHaveLength(2)
    expect(rows[0].text()).toContain('续费')
    expect(rows[0].text()).toContain('双拼')
    expect(rows[0].text()).toContain('pro')
    expect(rows[0].text()).toContain('码尾 ABC12345')
    expect(rows[0].findAll('time').map(time => time.text())).toEqual([
      '2026/12/08 00:00:00', '2026/12/24 02:30:27', '2027/01/21 02:30:27'
    ])
    expect(rows[1].text()).toContain('新开')
    expect(rows[1].text()).toContain('DEF67890')
    expect(mock.get).toHaveBeenCalledOnce()
    user.id = 2
    await flushPromises()
    expect(view.find('details').exists()).toBe(false)
    expect(view.text()).not.toContain('ABC12345')
  })

  it('includes the latest renewal in the normal post-redemption refresh and shows at most ten receipts', async () => {
    i18n.global.locale.value = 'en'
    const renewed = { ...receipt, renewed: true }
    mock.post.mockResolvedValueOnce({ data: renewed })
    mock.get.mockResolvedValueOnce({ data: { items: [plan], recent: [] } })
      .mockResolvedValueOnce({ data: { items: [plan], recent: Array.from({ length: 11 }, (_, i) => ({
        ...renewed, term_id: 123 - i, code_hint: i ? 'EEEEEEEE' : '6789ABCD', used_at: '2026-12-01T12:00:00Z'
      })) } })
    const view = await mountRedeem()
    expect(view.find('details').exists()).toBe(false)
    await view.get('#code').setValue(voucher)
    await view.get('form').trigger('submit')
    await flushPromises()
    expect(mock.get).toHaveBeenCalledTimes(2)
    expect(view.get('summary').text()).toBe('Monthly pass history')
    expect(view.findAll('details li')).toHaveLength(10)
    const latest = view.get('details li')
    expect(latest.text()).toContain('Renewal')
    expect(latest.text()).toContain('Code ending in 6789ABCD')
    expect(latest.text()).toContain('21/01/2027, 02:30:27')
    expect(view.html()).not.toContain(voucher)
  })

  it('lets a user open a pass once without any shop links or ordinary balance credit', async () => {
    mock.get.mockResolvedValue({ data: { items: null } })
    const view = await mountRedeem()
    expect(view.find('a[target]').exists()).toBe(false)
    await view.get('#code').setValue('  ' + voucher.toLowerCase() + '  ')
    expect(view.get('form button').text()).toBe('兑换月卡')
    expect(view.text()).not.toContain('前往链动小铺')
    await Promise.all([view.get('form').trigger('submit'), view.get('form').trigger('submit')])
    await flushPromises()
    expect(mock.post).toHaveBeenCalledOnce()
    expect(mock.post).toHaveBeenCalledWith('/user/carpool/shop/redeem', { code: voucher })
    expect(mock.redeem).not.toHaveBeenCalled()
    expect(mock.refreshUser).toHaveBeenCalledOnce()
    expect(mock.get).toHaveBeenCalledTimes(2)
    expect(useCarpoolStore().availableQuotaUsd).toBe('275')
    expect(view.get('[role=status]').text()).toContain('月卡已开通')
    expect(view.findAll('time').map(time => time.text())).toEqual(['2026/12/24 02:30:27', '2027/01/21 02:30:27'])
    expect(view.getComponent(RouterLinkStub).props('to')).toBe('/carpool')
    expect(view.html()).not.toContain(voucher)
    expect(view.get<HTMLInputElement>('#code').element.value).toBe('')
  })

  it('preserves a confirmed renewal if catalog and post-redeem refresh both fail', async () => {
    i18n.global.locale.value = 'en'
    mock.get.mockRejectedValueOnce(new Error('offline'))
    mock.post.mockResolvedValue({ data: { ...receipt, renewed: true } })
    mock.getDetails.mockRejectedValueOnce(new Error('offline'))
    const view = await mountRedeem()
    expect(view.get('[role=alert]').text()).toContain('still redeem')
    await view.get('#code').setValue(voucher)
    await view.get('form').trigger('submit')
    await flushPromises()
    expect(view.get('[role=status]').text()).toContain('Pass renewed')
    expect(mock.showWarning).toHaveBeenCalledOnce()
    expect(mock.showError).not.toHaveBeenCalled()
  })

  it.each([
    ['CARPOOL_VOUCHER_INVALID', '已失效'],
    ['CARPOOL_OPENING_BALANCE_REQUIRES_MIGRATION', '处理账户余额'],
    ['CARPOOL_OPENING_KEY_GROUP_CONFLICT', '密钥分组'],
    ['CARPOOL_TERM_OVERLAP', '重叠'],
    ['CARPOOL_RELATIONSHIP_INVALID', '车次和档位'],
    ['CARPOOL_UNAVAILABLE', '稍后重试'],
    ['ERR_NETWORK', '暂时无法确认兑换结果']
  ])('preserves the code and explains %s without falling back to ordinary redemption', async (reason, message) => {
    mock.post.mockRejectedValueOnce({ code: 400, reason })
    const view = await mountRedeem()
    await view.get('#code').setValue(voucher)
    await view.get('form').trigger('submit')
    await flushPromises()
    expect(view.get('[role=alert]').text()).toContain(message)
    expect(view.get<HTMLInputElement>('#code').element.value).toBe(voucher)
    expect(mock.refreshUser).not.toHaveBeenCalled()
    expect(mock.redeem).not.toHaveBeenCalled()
  })

  it.each([true, false])('ignores a pending redemption after switching accounts (success=%s)', async success => {
    let finish!: () => void
    mock.post.mockImplementationOnce(() => new Promise((resolve, reject) => {
      finish = () => success ? resolve({ data: receipt }) : reject(new Error('offline'))
    }))
    const view = await mountRedeem()
    await view.get('#code').setValue(voucher)
    await view.get('form').trigger('submit')
    user.id = 2
    await flushPromises()
    expect(view.get<HTMLInputElement>('#code').element.value).toBe('')
    await view.get('#code').setValue('new-user-code')
    finish()
    await flushPromises()
    expect(view.get<HTMLInputElement>('#code').element.value).toBe('new-user-code')
    expect(view.find('time').exists()).toBe(false)
    expect(mock.showError).not.toHaveBeenCalled()
    expect(mock.showSuccess).not.toHaveBeenCalled()
    expect(mock.refreshUser).not.toHaveBeenCalled()
  })
})
