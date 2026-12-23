import { reactive } from 'vue'
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import { flushPromises, mount, type VueWrapper } from '@vue/test-utils'
import { createI18n } from 'vue-i18n'
import RedeemView from '../RedeemView.vue'
import { carpoolShopMessages } from '@/components/admin/redeem/carpoolShopMessages'

const { api, legacy, generateLegacy, groups, copy, success, error } = vi.hoisted(() => ({
  api: { get: vi.fn(), put: vi.fn(), post: vi.fn(), delete: vi.fn() },
  legacy: vi.fn(), generateLegacy: vi.fn(), groups: vi.fn(), copy: vi.fn(), success: vi.fn(), error: vi.fn()
}))
vi.mock('@/api/admin', () => ({
  adminAPI: { redeem: { list: legacy, generate: generateLegacy }, groups: { getAll: groups } }
}))
vi.mock('@/api/client', () => ({ apiClient: api }))
vi.mock('@/composables/useClipboard', () => ({ useClipboard: () => ({ copyToClipboard: copy }) }))
vi.mock('@/stores/app', () => ({ useAppStore: () => ({ showSuccess: success, showError: error }) }))
vi.mock('@/stores/auth', () => ({ useAuthStore: () => auth }))

const auth = reactive({ user: { id: 4 } })
const shop = '/admin/carpool/shop'
const codeURL = shop + '/codes'
const codes = ['ST-1234-5678-ABCD', 'ST-9876-5432-CDEF']
function plan(scope_id: number, plan_id: number, name: string, group_id = 0) {
  return {
    plan_id, scope_id, group_id, name, price_cny: '55.00', weekly_quota_usd: '350.00',
    duration_days: 28, boost_count: 3, buy_url: '', gemini_group_id: 0, code: 'three_seat'
  }
}
function record(id: number, status = 'unused') {
  return {
    id, plan_id: 17, scope_id: 1, plan_name: '原档位', code_hint: 'END-' + id, status,
    created_at: '2026-10-05T12:00:00Z', expires_at: null, used_by: 77, used_at: '2026-10-06T12:00:00Z'
  }
}
function items(rows: unknown[] | null) {
  return { data: { items: rows } }
}
function deferred<T>() {
  let resolve!: (value: T) => void
  let reject!: (cause: unknown) => void
  const promise = new Promise<T>((ok, fail) => { resolve = ok; reject = fail })
  return { promise, resolve, reject }
}

let wrapper: VueWrapper
const field = (name: string) => wrapper.get(`[data-test="shop-${name}"]`)
const click = async (name: string) => { await field(name).trigger('click'); await flushPromises() }
const open = async () => {
  await wrapper.get('[data-test="carpool-shop-open"]').trigger('click')
  await flushPromises()
}
async function render(locale = 'zh', quickOpen = true) {
  const i18n = createI18n({ legacy: false, locale, missingWarn: false, fallbackWarn: false })
  wrapper = mount(RedeemView, {
    attachTo: document.body,
    global: {
      plugins: [i18n],
      stubs: {
        AppLayout: { template: '<div><slot/></div>' },
        TablePageLayout: { template: '<div><slot name="filters"/></div>' },
        DataTable: true, GroupBadge: true, GroupOptionItem: true, Icon: true,
        Pagination: true, Teleport: true
      }
    }
  })
  await flushPromises()
  expect(api.get).not.toHaveBeenCalled()
  if (quickOpen) await open()
}

beforeEach(() => {
  auth.user.id = 4
  vi.resetAllMocks()
  legacy.mockResolvedValue({ items: [], page: 1, pages: 1, page_size: 20, total: 0 })
  groups.mockResolvedValue([
    { id: 11, platform: 'openai', status: 'active', subscription_type: 'standard', name: 'GPT-A' },
    { id: 13, platform: 'openai', status: 'active', subscription_type: 'standard', name: 'GPT-B' },
    { id: 14, platform: 'openai', status: 'active', subscription_type: 'carpool', name: 'GPT-legacy' },
    { id: 15, platform: 'openai', status: 'inactive', subscription_type: 'standard', name: 'inactive' },
    { id: 17, platform: 'openai', status: 'active', subscription_type: 'subscription', name: 'ordinary' },
    { id: 21, platform: 'gemini', status: 'active', subscription_type: 'carpool', name: 'GM-legacy' },
    { id: 22, platform: 'gemini', status: 'active', subscription_type: 'standard', name: 'GM-A' }
  ])
  api.get.mockImplementation((url: string) => url === shop
    ? items([plan(1, 17, 'A', 11), plan(1, 18, 'B'), plan(2, 19, 'G', 22), plan(3, 20, 'Dual')])
    : items([record(5), record(4, 'used'), record(3, 'revoked'), record(2, 'expired'), record(1, 'future_state')]))
  api.put.mockResolvedValue({ data: { success: true } })
  api.delete.mockResolvedValue({ data: { success: true } })
  api.post.mockResolvedValue({ data: { codes } })
})
afterEach(() => {
  wrapper?.unmount()
  document.body.innerHTML = ''
  vi.unstubAllGlobals()
  vi.restoreAllMocks()
})

describe('admin /admin/redeem carpool passes', () => {
  it('opens carpool issuance from the original type selector without submitting a regular code', async () => {
    await render('zh', false)
    await wrapper.get('[data-test="redeem-generate-open"]').trigger('click')
    await wrapper.get('[data-test="redeem-generate-type"] button').trigger('click')
    await flushPromises()
    const option = wrapper.findAll('[role="option"]').find(o => o.text() === '拼车月卡')
    expect(option).toBeDefined()
    await option!.trigger('click')
    await flushPromises()
    expect(wrapper.find('[data-test="redeem-generate-form"]').exists()).toBe(false)
    expect(field('scope').text()).toContain('GPT')
    expect(field('issue-form').text()).toContain('续期 28 天')
    expect(field('expiry-never').attributes('aria-pressed')).toBe('true')
    for (const days of [1, 3, 7]) {
      await click('expiry-' + days)
      expect((field('expiry').element as HTMLInputElement).value).toBe(String(days))
      expect(field('expiry-' + days).attributes('aria-pressed')).toBe('true')
    }
    await click('expiry-never')
    expect((field('expiry').element as HTMLInputElement).value).toBe('0')
    await click('expiry-custom')
    expect(document.activeElement).toBe(field('expiry').element)
    await field('issue-form').trigger('submit')
    expect(api.post).not.toHaveBeenCalled()
    await field('expiry').setValue('60')
    await field('issue-form').trigger('submit')
    await flushPromises()
    expect(api.post).toHaveBeenCalledWith(codeURL, {
      plan_id: 17, count: 1, expires_in_days: 60, group_id: 11, gemini_group_id: 0
    })
    expect(generateLegacy).not.toHaveBeenCalled()
  })

  it('keeps regular balance code generation on its existing endpoint', async () => {
    await render('en', false)
    generateLegacy.mockResolvedValueOnce([{ code: 'X' }])
    await wrapper.get('[data-test="redeem-generate-open"]').trigger('click')
    await wrapper.get('[data-test="redeem-generate-form"]').trigger('submit')
    await flushPromises()
    expect(generateLegacy).toHaveBeenCalledWith(1, 'balance', 10, undefined, undefined, undefined)
    expect(api.post).not.toHaveBeenCalled()
  })

  it('keeps the component-local translation keys aligned in both languages', () => {
    function keys(value: object): string[] {
      return Object.entries(value).flatMap(([name, message]) =>
        typeof message === 'string' && message.trim() ? [name] : keys(message).map(child => name + '.' + child)
      ).sort()
    }
    expect(keys(carpoolShopMessages.zh)).toEqual(keys(carpoolShopMessages.en))
  })

  it('loads only on request and saves an HTTPS product URL against exact tier and eligible groups', async () => {
    await render()
    expect(api.get).toHaveBeenCalledWith(shop)
    expect(wrapper.text()).toContain('不计入现金收款')
    expect(field('group_id').text()).toContain('GPT-B')
    for (const text of ['inactive', 'ordinary', 'GM-A', 'GPT-legacy']) expect(field('group_id').text()).not.toContain(text)
    await field('plan').setValue('18')
    expect(field('generate').attributes('disabled')).toBeDefined()
    await field('group_id').setValue('13')
    for (const url of ['https://a:b@shop.test/item', 'https://shop.test/?access_token=x',
      'http://shop.test', 'javascript:alert(1)', '//test', 'https://shop.test/#token=bad']) {
      await field('url').setValue(url)
      await field('save-form').trigger('submit')
    }
    expect(api.put).not.toHaveBeenCalled()
    await field('url').setValue(' https://shop.test/item?id=79 ')
    await field('issue-form').trigger('submit')
    expect(api.post).not.toHaveBeenCalled()
    await field('save-form').trigger('submit')
    await flushPromises()
    expect(api.put).toHaveBeenCalledWith(shop + '/18', {
      group_id: 13, gemini_group_id: 0, buy_url: 'https://shop.test/item?id=79'
    })
    await field('plan').setValue('17')
    await field('plan').setValue('18')
    expect((field('url').element as HTMLInputElement).value).toBe('https://shop.test/item?id=79')
    await field('url').setValue('')
    await field('save-form').trigger('submit')
    expect(api.put).toHaveBeenLastCalledWith(shop + '/18', { group_id: 13, gemini_group_id: 0, buy_url: '' })
  })

  it('rejects old carpool group bindings without silently assigning a replacement', async () => {
    api.get.mockResolvedValueOnce(items([
      plan(1, 17, 'GPT', 14),
      plan(2, 19, 'Gemini', 21),
      { ...plan(3, 20, 'Dual', 11), gemini_group_id: 21 }
    ]))
    await render()
    for (const id of ['1', '2', '3']) {
      await field('scope').setValue(id)
      const selected = field(id === '3' ? 'gemini_group_id' : 'group_id')
      expect(selected.text()).not.toContain('legacy')
      expect((selected.element as HTMLSelectElement).value).toBe('0')
      expect(field('generate').attributes('disabled')).toBeDefined()
      await field('save-form').trigger('submit')
      await field('issue-form').trigger('submit')
    }
    expect(api.put).not.toHaveBeenCalled()
    expect(api.post).not.toHaveBeenCalled()
  })

  it('issues the saved dual groups once and exports only complete codes separated by line breaks', async () => {
    await render()
    await field('scope').setValue('3')
    expect(field('gemini_group_id').text()).toContain('GM-A')
    expect(field('gemini_group_id').text()).not.toContain('GPT-A')
    await field('group_id').setValue('13')
    await field('save-form').trigger('submit')
    expect(api.put).not.toHaveBeenCalled()
    await field('gemini_group_id').setValue('22')
    await field('save-form').trigger('submit')
    await flushPromises()
    expect(api.put).toHaveBeenCalledWith(shop + '/20', { group_id: 13, gemini_group_id: 22, buy_url: '' })
    expect(wrapper.text()).toContain('350 × 2')
    await field('count').setValue('2')
    await field('expiry').setValue('3650')
    const pending = deferred<unknown>()
    api.post.mockReturnValueOnce(pending.promise)
    await field('issue-form').trigger('submit')
    await field('issue-form').trigger('submit')
    expect(api.post).toHaveBeenCalledTimes(1)
    expect(api.post).toHaveBeenCalledWith(codeURL, {
      plan_id: 20, count: 2, expires_in_days: 3650, group_id: 13, gemini_group_id: 22
    })
    pending.resolve({ data: { codes } })
    await flushPromises()
    document.dispatchEvent(new KeyboardEvent('keydown', { key: 'Escape' }))
    await flushPromises()
    expect((field('result').get('textarea').element as HTMLTextAreaElement).value).toBe(codes.join('\n'))
    await click('copy')
    expect(copy).toHaveBeenCalledWith(codes.join('\n'), '已复制')
    const create = vi.fn((_blob: Blob | MediaSource) => 'blob:carpool')
    const revoke = vi.fn()
    vi.stubGlobal('URL', class extends URL {
      static createObjectURL = create
      static revokeObjectURL = revoke
    })
    let filename = ''
    vi.spyOn(HTMLAnchorElement.prototype, 'click').mockImplementation(function(this: HTMLAnchorElement) {
      filename = this.download
    })
    await click('download')
    expect(filename).toMatch(/^carpool-20-\d+\.txt$/)
    const reader = new FileReader()
    const text = new Promise(resolve => { reader.onload = () => resolve(reader.result) })
    reader.readAsText(create.mock.calls[0][0] as Blob)
    expect(await text).toBe(codes.join('\n'))
    expect(revoke).toHaveBeenCalledWith('blob:carpool')
    await click('done')
    expect(wrapper.find('textarea').exists()).toBe(false)
    expect(wrapper.html()).not.toContain(codes[0])
    expect(wrapper.text()).toContain('END-5')
  })

  it('validates integer bounds and posts the Gemini group in the single-service field', async () => {
    await render('en')
    await field('scope').setValue('2')
    expect(field('group_id').text()).toContain('GM-A')
    expect(wrapper.find('[data-test="shop-gemini_group_id"]').exists()).toBe(false)
    for (const [count, days] of [['', '0'], ['0', '0'], ['101', '0'], ['1', '3651'], ['1.3', '0'], ['1', '-1']]) {
      await field('count').setValue(count)
      await field('expiry').setValue(days)
      await field('issue-form').trigger('submit')
    }
    expect(api.post).not.toHaveBeenCalled()
    await field('count').setValue('100')
    await field('expiry').setValue('0')
    api.post.mockRejectedValueOnce(new Error('Timeout'))
    await field('issue-form').trigger('submit')
    await flushPromises()
    expect(api.post).toHaveBeenCalledTimes(1)
    expect(api.post).toHaveBeenCalledWith(codeURL, {
      plan_id: 19, group_id: 22, gemini_group_id: 0, count: 100, expires_in_days: 0
    })
    expect(wrapper.text()).toContain('Check code history')
  })

  it('prompts a refresh on a stale version or changed group and never silently retries', async () => {
    await render()
    api.post.mockRejectedValueOnce({ code: 409, reason: 'CARPOOL_SHOP_CHANGED' })
    await field('issue-form').trigger('submit')
    await flushPromises()
    expect(api.post).toHaveBeenCalledTimes(1)
    expect(wrapper.text()).toContain('套餐或分组已变更')
    expect(wrapper.find('[data-test="shop-result"]').exists()).toBe(false)
  })

  it.each(['zh', 'en'])('shows masked statuses in %s and only revokes an unused row after confirmation', async locale => {
    await render(locale)
    await click('history')
    expect(wrapper.text()).toContain(locale === 'zh' ? '已作废' : 'Revoked')
    expect(wrapper.text()).toContain('future_state')
    expect(wrapper.text()).toContain('#77')
    expect(field('record-4').find('button').exists()).toBe(false)
    expect(field('record-3').find('button').exists()).toBe(false)
    await field('record-5').get('button').trigger('click')
    expect(api.delete).not.toHaveBeenCalled()
    const confirm = wrapper.findAll('[role="dialog"]')[1]
    expect(confirm.text()).toContain('END-5')
    await confirm.get('button.bg-red-600').trigger('click')
    await flushPromises()
    expect(api.delete).toHaveBeenCalledWith(codeURL + '/5')
    expect(api.get).toHaveBeenCalledTimes(3)
  })

  it('retires stale filters, appends older rows using the last ID and handles an empty list', async () => {
    await render()
    const slow = deferred<unknown>()
    api.get.mockReturnValueOnce(slow.promise)
    await click('history')
    api.get.mockResolvedValueOnce(items(Array.from({ length: 100 }, (_, n) => record(150 - n))))
    await field('filter').setValue('17')
    await flushPromises()
    expect(api.get).toHaveBeenCalledWith(codeURL, { params: { plan_id: 17 } })
    slow.reject(new Error('stale'))
    await flushPromises()
    expect(field('record-51').text()).toContain('END-51')
    api.get.mockResolvedValueOnce(items([record(50)]))
    await click('more')
    expect(api.get).toHaveBeenCalledWith(codeURL, { params: { plan_id: 17, before_id: 51 } })
    expect(field('record-150').exists()).toBe(true)
    expect(field('record-50').exists()).toBe(true)
    expect(wrapper.find('[data-test="shop-more"]').exists()).toBe(false)
    api.get.mockResolvedValueOnce(items(null))
    await click('refresh')
    expect(wrapper.text()).toContain('暂无发码记录')
  })

  it('ignores stale dialog reads, catalog failures, and an issuance that resolves after identity changes', async () => {
    const slow = deferred<unknown>()
    api.get.mockReturnValueOnce(slow.promise)
    await render()
    await wrapper.get('[aria-label="Close modal"]').trigger('click')
    api.get.mockRejectedValueOnce(new Error('Unavailable'))
    await open()
    expect(wrapper.text()).toContain('无法加载套餐或分组')
    await wrapper.get('[role="dialog"] .btn-secondary').trigger('click')
    await flushPromises()
    slow.resolve(items(null))
    await flushPromises()
    expect(field('scope').text()).toContain('GPT')
    const issuing = deferred<unknown>()
    api.post.mockReturnValueOnce(issuing.promise)
    await field('issue-form').trigger('submit')
    auth.user.id = 9
    await flushPromises()
    issuing.resolve({ data: { codes } })
    await flushPromises()
    expect(wrapper.find('[role="dialog"]').exists()).toBe(false)
    await open()
    expect(wrapper.html()).not.toContain(codes[0])
  })
})
