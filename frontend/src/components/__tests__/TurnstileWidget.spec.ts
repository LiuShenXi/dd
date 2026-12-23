import { afterEach, describe, expect, it, vi } from 'vitest'
import { flushPromises, mount } from '@vue/test-utils'
import TurnstileWidget from '../TurnstileWidget.vue'

vi.mock('vue-i18n', () => ({
  useI18n: () => ({ t: (key: string) => key })
}))

const scriptSelector = 'script[src*="challenges.cloudflare.com/turnstile"]'
const scripts = () => document.querySelectorAll<HTMLScriptElement>(scriptSelector)
const mounted = new Set<{ unmount(): void }>()

function widget(action?: string, siteKey = 'site-key') {
  const result = mount(TurnstileWidget, { props: { siteKey, action } })
  mounted.add(result)
  return result
}

function installSDK() {
  const render = vi.fn<NonNullable<typeof window.turnstile>['render']>()
  render.mockImplementation(() => `widget-${render.mock.calls.length}`)
  window.turnstile = { render, reset: vi.fn(), remove: vi.fn() }
  return render
}

afterEach(() => {
  mounted.forEach(wrapper => wrapper.unmount())
  mounted.clear()
  delete window.turnstile
  scripts().forEach(script => script.remove())
  vi.useRealTimers()
  vi.restoreAllMocks()
})

describe('TurnstileWidget', () => {
  it('shares an explicit SDK load but keeps tokens and actions separate', async () => {
    const send = widget('send_code')
    const create = widget('create_account')
    expect(send.get('[role="status"]').text()).toBe('auth.captchaLoading')
    expect(scripts()).toHaveLength(1)
    expect(new URL(scripts()[0].src).searchParams.get('render')).toBe('explicit')
    const container = send.get('.turnstile-container').element
    const render = installSDK()
    scripts()[0].dispatchEvent(new Event('load'))
    await flushPromises()

    expect(render).toHaveBeenCalledTimes(2)
    expect(render).toHaveBeenCalledWith(container, expect.objectContaining({
      sitekey: 'site-key', appearance: 'interaction-only', action: 'send_code'
    }))
    expect(render.mock.calls[1][1].action).toBe('create_account')
    expect(send.find('[role="status"]').exists()).toBe(false)
    render.mock.calls[1][1].callback('create-proof')
    expect(create.emitted('verify')).toEqual([['create-proof']])
    expect(send.emitted('verify')).toBeUndefined()
  })

  it('lets the next page finish loading after the first page unmounts', async () => {
    const login = widget('login')
    login.unmount()
    mounted.delete(login)
    const register = widget('register')
    const render = installSDK()
    expect(scripts()).toHaveLength(1)
    scripts()[0].dispatchEvent(new Event('load'))
    await flushPromises()

    expect(render).toHaveBeenCalledOnce()
    expect(render.mock.calls[0][1].action).toBe('register')
    render.mock.calls[0][1].callback('fresh')
    expect(register.emitted('verify')).toEqual([['fresh']])
    expect(login.emitted('verify')).toBeUndefined()
  })

  it('initializes an already loaded SDK and removes the widget on unmount', async () => {
    const render = installSDK()
    const onVerify = vi.fn()
    const onExpire = vi.fn()
    const onError = vi.fn()
    const wrapper = mount(TurnstileWidget, { props: { siteKey: 'test', onVerify, onExpire, onError } })
    await flushPromises()
    expect(scripts()).toHaveLength(0)
    const options = render.mock.calls[0][1]
    expect(options).not.toHaveProperty('action')
    options.callback('verified-token')
    expect(wrapper.emitted('verify')).toEqual([['verified-token']])

    wrapper.unmount()
    expect(window.turnstile?.remove).toHaveBeenCalledWith('widget-1')
    options.callback('stale')
    options['expired-callback']()
    options['error-callback']()
    expect(onVerify).toHaveBeenCalledOnce()
    expect(onExpire).not.toHaveBeenCalled()
    expect(onError).not.toHaveBeenCalled()
  })

  it.each(['error', 'timeout', 'missing SDK'])('recovers in place after script %s', async failure => {
    vi.useFakeTimers()
    const wrapper = widget()
    const first = scripts()[0]
    if (failure === 'timeout') await vi.advanceTimersByTimeAsync(15000)
    else first.dispatchEvent(new Event(failure === 'error' ? 'error' : 'load'))
    await flushPromises()

    expect(scripts()).toHaveLength(0)
    expect(wrapper.find('[role="status"]').exists()).toBe(false)
    expect(wrapper.emitted('error')).toEqual([[]])
    const retry = wrapper.get('[role="alert"] button')
    expect(retry.attributes('type')).toBe('button')
    expect(retry.text()).toBe('common.tryAgain')
    await retry.trigger('click')
    expect(scripts()).toHaveLength(1)
    expect(scripts()[0]).not.toBe(first)
    const render = installSDK()
    first.dispatchEvent(new Event('load'))
    await flushPromises()
    expect(render).not.toHaveBeenCalled()
    scripts()[0].dispatchEvent(new Event('load'))
    await flushPromises()
    render.mock.calls[0][1].callback('retried')
    expect(wrapper.emitted('verify')).toEqual([['retried']])
    expect(wrapper.find('[role="alert"]').exists()).toBe(false)
  })

  it('retires expired and reset proofs and ignores old callbacks after an action change', async () => {
    const render = installSDK()
    const wrapper = widget('send_code')
    await flushPromises()
    const first = render.mock.calls[0][1]
    first.callback('old')
    first['expired-callback']()
    first.callback('late')
    await flushPromises()
    expect(wrapper.emitted('expire')).toEqual([[]])
    expect(window.turnstile?.remove).toHaveBeenCalledWith('widget-1')
    const second = render.mock.calls[1][1]
    await wrapper.vm.reset()
    second.callback('consumed')
    second['error-callback']()
    const third = render.mock.calls[2][1]
    third.callback('sent')
    await wrapper.setProps({ action: 'create_account' })
    await flushPromises()
    third.callback('stale')
    expect(wrapper.emitted('expire')).toHaveLength(2)
    expect(render.mock.calls[3][1].action).toBe('create_account')
    render.mock.calls[3][1].callback('created')
    expect(wrapper.emitted('verify')).toEqual([['old'], ['sent'], ['created']])
    expect(wrapper.emitted('error')).toBeUndefined()
  })

  it('does not leave a silent verification stuck or time out an interactive challenge', async () => {
    vi.useFakeTimers()
    const render = installSDK()
    const wrapper = widget()
    await flushPromises()
    expect(wrapper.find('[role="status"]').exists()).toBe(false)
    await vi.advanceTimersByTimeAsync(1000)
    expect(wrapper.get('[role="status"]').text()).toBe('auth.captchaLoading')
    await vi.advanceTimersByTimeAsync(29000)
    expect(wrapper.emitted('error')).toHaveLength(1)

    await wrapper.get('button').trigger('click')
    await flushPromises()
    const next = render.mock.calls[1][1]
    await vi.advanceTimersByTimeAsync(1000)
    expect(wrapper.find('[role="status"]').exists()).toBe(true)
    next['before-interactive-callback']()
    await vi.advanceTimersByTimeAsync(60000)
    expect(wrapper.emitted('error')).toHaveLength(1)
    expect(wrapper.find('[role="status"]').exists()).toBe(false)
    next['after-interactive-callback']()
    next.callback('ok')
    await vi.advanceTimersByTimeAsync(60000)
    expect(wrapper.emitted('verify')).toEqual([['ok']])
    expect(wrapper.emitted('error')).toHaveLength(1)
  })

  it.each(['error-callback', 'unsupported-callback', 'timeout-callback'] as const)(
    'offers a fresh challenge after %s without accepting late tokens',
    async event => {
      const render = installSDK()
      const wrapper = widget()
      await flushPromises()
      const options = render.mock.calls[0][1]
      options[event]()
      options.callback('late')
      await flushPromises()
      expect(wrapper.emitted('error')).toEqual([[]])
      expect(wrapper.emitted('verify')).toBeUndefined()
      await wrapper.get('button').trigger('click')
      await flushPromises()
      render.mock.calls[1][1].callback('fresh')
      expect(wrapper.emitted('verify')).toEqual([['fresh']])
    }
  )

  it('renders only when a site key appears and invalidates a token when it changes', async () => {
    const wrapper = widget(undefined, '')
    await flushPromises()
    expect(wrapper.find('.turnstile-wrapper').exists()).toBe(false)
    expect(scripts()).toHaveLength(0)
    const render = installSDK()
    await wrapper.setProps({ siteKey: 'key-1' })
    await flushPromises()
    render.mock.calls[0][1].callback('verified')
    await wrapper.setProps({ siteKey: 'key-2' })
    await flushPromises()
    expect(wrapper.emitted('expire')).toEqual([[]])
    expect(render.mock.calls[1][1].sitekey).toBe('key-2')
    await wrapper.setProps({ siteKey: '' })
    render.mock.calls[1][1].callback('late')
    expect(wrapper.emitted('verify')).toEqual([['verified']])
    expect(wrapper.find('.turnstile-wrapper').exists()).toBe(false)
  })
})
