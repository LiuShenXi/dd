import { enableAutoUnmount, flushPromises, mount } from '@vue/test-utils'
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import UserBalanceModal from '../UserBalanceModal.vue'
import type { AdminUser } from '@/types'
const mocks = vi.hoisted(() => ({ updateBalance: vi.fn(), showError: vi.fn(), showSuccess: vi.fn() }))
vi.mock('@/api/admin', () => ({ adminAPI: { users: mocks } }))
vi.mock('@/stores/app', () => ({ useAppStore: () => mocks }))
vi.mock('vue-i18n', () => ({ useI18n: () => ({ t: (key: string) => key }) }))
vi.mock('@/components/common/BaseDialog.vue', () => ({
  default: {
    name: 'BaseDialog',
    props: ['show', 'title', 'width'],
    template: '<div v-if="show"><slot /><slot name="footer" /></div>',
  },
}))

enableAutoUnmount(afterEach)
beforeEach(() => { vi.clearAllMocks(); vi.spyOn(console, 'error').mockImplementation(() => {}) })
afterEach(() => vi.restoreAllMocks())
describe('balance operation error feedback', () => {
  it.each([
    [{ message: 'User balance changed; retry' }, 'User balance changed; retry'],
    [{ response: { data: { detail: 'Legacy detail' } } }, 'Legacy detail'],
    [{}, 'common.error'],
  ])('shows the available API error and keeps the dialog open', async (error, message) => {
    mocks.updateBalance.mockRejectedValueOnce(error)
    const w = mount(UserBalanceModal, { props: { show: true, operation: 'add', user: { id: 1, email: 'a@example.com', balance: 5 } as AdminUser },
      global: { stubs: { BaseDialog: { template: '<div><slot /><slot name="footer" /></div>' } } } })
    await w.get('input[type="number"]').setValue('1')
    await w.get('form').trigger('submit'); await flushPromises()
    expect(mocks.showError).toHaveBeenCalledWith(message)
    expect(w.emitted('success')).toBeUndefined(); expect(w.emitted('close')).toBeUndefined()
    expect(w.get('button[type="submit"]').attributes('disabled')).toBeUndefined()
  })
})

function makeUser(balance: number) {
  return { id: 7, email: 'user@example.com', balance } as AdminUser
}

describe('UserBalanceModal', () => {
  it('submits withdraw all as an atomic set-to-zero operation when the displayed balance becomes stale', async () => {
    const wrapper = mount(UserBalanceModal, {
      props: { show: true, user: makeUser(276.80589308), operation: 'subtract' },
    })

    const withdrawAllButton = wrapper.findAll('button').find((button) => button.text() === 'admin.users.withdrawAll')
    expect(withdrawAllButton).toBeTruthy()
    await withdrawAllButton!.trigger('click')
    await wrapper.setProps({ user: makeUser(275.58) })
    await wrapper.get('form').trigger('submit')
    await flushPromises()

    expect(mocks.updateBalance).toHaveBeenCalledWith(7, 0, 'set', '')
  })

  it('uses a regular subtraction after the admin edits an amount filled by withdraw all', async () => {
    const wrapper = mount(UserBalanceModal, {
      props: { show: true, user: makeUser(276.80589308), operation: 'subtract' },
    })

    const withdrawAllButton = wrapper.findAll('button').find((button) => button.text() === 'admin.users.withdrawAll')
    await withdrawAllButton!.trigger('click')
    await wrapper.get('input[type="number"]').setValue('100')
    await wrapper.get('form').trigger('submit')
    await flushPromises()

    expect(mocks.updateBalance).toHaveBeenCalledWith(7, 100, 'subtract', '')
  })
})
