import { describe, expect, it, vi } from 'vitest'
import { mount } from '@vue/test-utils'
import UserConcurrencyScopes from '../UserConcurrencyScopes.vue'
vi.mock('vue-i18n', () => ({ useI18n: () => ({ t: (key: string) => key }) }))
describe('independent user concurrency scopes', () => {
  it('shows independent default3/override2 alongside legacy5 and exact zero active/wait counts', () => {
    const wrapper = mount(UserConcurrencyScopes, { props: { source: { concurrency: 5, current_concurrency: 5, default_claude_subscription_concurrency: 3, claude_subscription_concurrency: 2, effective_claude_subscription_concurrency: 2, claude_current_concurrency: 0, claude_waiting_count: 0, claude_concurrency_status: 'available' } } })
    expect(wrapper.get('[data-testid="legacy-scope-stats"]').text()).toBe('5 / 5'); expect(wrapper.get('[data-testid="claude-scope-stats"]').text()).toBe('0 / 2'); expect(wrapper.get('[data-testid="claude-scope-policy"]').text()).toContain('3'); expect(wrapper.get('[data-testid="claude-scope-policy"]').text()).toContain('2'); wrapper.unmount()
  })
  it('shows unavailable counts with known effective cap and never fabricates a free slot', () => {
    const wrapper = mount(UserConcurrencyScopes, { props: { source: { concurrency: 5, current_concurrency: null, default_claude_subscription_concurrency: 3, effective_claude_subscription_concurrency: 3, claude_current_concurrency: null, claude_waiting_count: null, claude_concurrency_status: 'unavailable' } } })
    expect(wrapper.get('[data-testid="claude-scope-stats"]').text()).toBe('concurrencyScopes.unavailable / 3'); expect(wrapper.get('[data-testid="legacy-scope-stats"]').text()).toBe('concurrencyScopes.unavailable / 5'); expect(wrapper.text()).not.toContain('0 /'); wrapper.unmount()
  })
  it('does not infer Claude cap from legacy when not configured', () => {
    const wrapper = mount(UserConcurrencyScopes, { props: { source: { concurrency: 99, effective_claude_subscription_concurrency: null, claude_concurrency_status: 'not_configured' } } })
    expect(wrapper.get('[data-testid="claude-scope-stats"]').text()).not.toContain('99'); expect(wrapper.text()).toContain('concurrencyScopes.notConfigured'); wrapper.unmount()
  })
  it('uses the server legacy projection ahead of the old admin-only current field', () => {
    const wrapper = mount(UserConcurrencyScopes, { props: { source: { concurrency: 5, current_concurrency: 99, legacy_current_concurrency: 2, legacy_concurrency_status: 'available', claude_current_concurrency: null, effective_claude_subscription_concurrency: 3, claude_concurrency_status: 'unavailable' } } })
    expect(wrapper.get('[data-testid="legacy-scope-stats"]').text()).toBe('2 / 5')
    expect(wrapper.get('[data-testid="claude-scope-stats"]').text()).toBe('concurrencyScopes.unavailable / 3')
    wrapper.unmount()
  })
  it('does not fall back to a stale old count when the explicit legacy status is unavailable', () => {
    const wrapper = mount(UserConcurrencyScopes, { props: { source: { concurrency: 5, current_concurrency: 0, legacy_current_concurrency: null, legacy_concurrency_status: 'unavailable', claude_current_concurrency: 1, claude_waiting_count: 0, effective_claude_subscription_concurrency: 3, claude_concurrency_status: 'available' } } })
    expect(wrapper.get('[data-testid="legacy-scope-stats"]').text()).toBe('concurrencyScopes.unavailable / 5')
    expect(wrapper.get('[data-testid="claude-scope-stats"]').text()).toBe('1 / 3')
    wrapper.unmount()
  })
  it('shows a single total for older dual responses and retains separate Gemini counts', () => {
    const wrapper = mount(UserConcurrencyScopes, {
      props: {
        source: {
          concurrency: 5,
          legacy_current_concurrency: 1,
          legacy_concurrency_status: 'available',
          default_gemini_carpool_concurrency: 2,
          gemini_carpool_concurrency: 3,
          effective_gemini_carpool_concurrency: 3,
          gemini_current_concurrency: 2,
          gemini_waiting_count: 1,
          gemini_concurrency_status: 'available',
          default_dual_carpool_concurrency: 3,
          dual_carpool_concurrency: null,
          effective_dual_carpool_concurrency: 3,
          dual_current_concurrency: 0,
          dual_waiting_count: 0,
          dual_concurrency_status: 'available',
          default_claude_subscription_concurrency: 3,
          effective_claude_subscription_concurrency: 3,
          claude_current_concurrency: 0,
          claude_waiting_count: 0,
          claude_concurrency_status: 'available'
        }
      }
    })
    expect(wrapper.get('[data-testid="gemini-scope-stats"]').text()).toBe('2 / 3')
    expect(wrapper.get('[data-testid="gemini-scope-policy"]').text()).toContain('2')
    expect(wrapper.get('[data-testid="gemini-scope-policy"]').text()).toContain('3')
    expect(wrapper.text()).toContain('concurrencyScopes.dualTotal')
    expect(wrapper.get('[data-testid="dual-total-stats"]').text()).toContain('0 / 3')
    expect(wrapper.find('[data-testid="dual-gpt-stats"]').exists()).toBe(false)
    expect(wrapper.find('[data-testid="dual-gemini-stats"]').exists()).toBe(false)
    expect(wrapper.get('[data-testid="dual-scope-policy"]').text()).toContain('3')
    expect(wrapper.get('[data-testid="dual-scope-policy"]').text()).toContain('concurrencyScopes.inheritDual')
    wrapper.unmount()
  })
  it('shows each dual side’s usage and queue against its own limit', async () => {
    const source = {
      default_dual_carpool_concurrency: 3,
      dual_carpool_concurrency: 2,
      effective_dual_carpool_concurrency: 2,
      dual_current_concurrency: 2,
      dual_waiting_count: 1,
      dual_concurrency_status: 'available',
      dual_gpt_current_concurrency: 2,
      dual_gpt_waiting_count: 1,
      dual_gpt_concurrency_status: 'available',
      dual_gemini_current_concurrency: 0,
      dual_gemini_waiting_count: 0,
      dual_gemini_concurrency_status: 'available'
    } as const
    const wrapper = mount(UserConcurrencyScopes, { props: { source } })
    const gpt = wrapper.get('[data-testid="dual-gpt-stats"]')
    const gemini = wrapper.get('[data-testid="dual-gemini-stats"]')
    expect(gpt.text()).toContain('GPT')
    expect(gpt.text()).toContain('2 / 2')
    expect(gpt.text()).toContain('concurrencyScopes.waiting: 1')
    expect(gemini.text()).toContain('Gemini')
    expect(gemini.text()).toContain('0 / 2')
    expect(gemini.text()).toContain('concurrencyScopes.waiting: 0')
    expect(wrapper.find('[data-testid="dual-total-stats"]').exists()).toBe(false)

    expect(wrapper.find('[data-testid="dual-transition"]').exists()).toBe(false)
    await wrapper.setProps({ source: { ...source, dual_waiting_count: 2 } })
    expect(wrapper.find('[data-testid="dual-transition"]').exists()).toBe(true)
    await wrapper.setProps({ source: { ...source, dual_current_concurrency: 99, dual_gpt_concurrency_status: 'unavailable' } })
    expect(wrapper.find('[data-testid="dual-transition"]').exists()).toBe(false)
    expect(gpt.text()).toContain('concurrencyScopes.unavailable / 2')
    expect(gpt.text()).toContain('concurrencyScopes.waiting: concurrencyScopes.unavailable')
    expect(gemini.text()).toContain('0 / 2')
    expect(wrapper.text()).not.toContain('99')
    wrapper.unmount()
  })
  it('renders not_configured warnings for Gemini and Dual without leaking legacy cap', () => {
    const wrapper = mount(UserConcurrencyScopes, {
      props: {
        source: {
          concurrency: 99,
          effective_gemini_carpool_concurrency: null,
          gemini_concurrency_status: 'not_configured',
          effective_dual_carpool_concurrency: null,
          dual_gpt_concurrency_status: 'not_configured',
          dual_gemini_concurrency_status: 'not_configured'
        }
      }
    })
    expect(wrapper.get('[data-testid="gemini-scope-stats"]').text()).not.toContain('99')
    expect(wrapper.get('[data-testid="dual-scope-stats"]').text()).not.toContain('99')
    expect(wrapper.text()).toContain('concurrencyScopes.notConfiguredGemini')
    expect(wrapper.text()).toContain('concurrencyScopes.notConfiguredDual')
    wrapper.unmount()
  })
})
