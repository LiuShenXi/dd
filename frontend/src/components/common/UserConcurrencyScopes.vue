<template>
  <section class="grid min-w-0 gap-3 text-xs sm:grid-cols-2" data-testid="user-concurrency-scopes">
    <div class="min-w-0 rounded-lg bg-gray-50 p-3 dark:bg-dark-900">
      <p class="font-medium text-gray-700 dark:text-gray-200">{{ t('concurrencyScopes.legacy') }}</p>
      <p class="mt-1 font-mono" data-testid="legacy-scope-stats">
        {{ legacyCurrent }} / {{ source.concurrency === 0 ? '∞' : count(source.concurrency) }}
      </p>
    </div>

    <div class="min-w-0 rounded-lg bg-blue-50 p-3 dark:bg-blue-900/20">
      <p class="font-medium text-gray-700 dark:text-gray-200">{{ t('concurrencyScopes.gemini') }}</p>
      <p class="mt-1 font-mono" data-testid="gemini-scope-stats">
        {{ geminiAvailable ? count(source.gemini_current_concurrency) : t('concurrencyScopes.unavailable') }} / {{ positive(source.effective_gemini_carpool_concurrency) }}
      </p>
      <p class="mt-1 text-gray-500">
        {{ t('concurrencyScopes.waiting') }}: {{ geminiAvailable ? count(source.gemini_waiting_count) : t('concurrencyScopes.unavailable') }}
      </p>
      <p class="mt-1 text-gray-500" data-testid="gemini-scope-policy">
        {{ t('concurrencyScopes.default') }}: {{ positive(source.default_gemini_carpool_concurrency) }} · {{ t('concurrencyScopes.override') }}: {{ source.gemini_carpool_concurrency == null ? t('concurrencyScopes.inheritGemini') : positive(source.gemini_carpool_concurrency) }}
      </p>
      <p v-if="source.gemini_concurrency_status === 'not_configured'" class="mt-1 text-amber-700 dark:text-amber-300">
        {{ t('concurrencyScopes.notConfiguredGemini') }}
      </p>
    </div>

    <div class="min-w-0 rounded-lg bg-indigo-50 p-3 dark:bg-indigo-900/20">
      <p class="font-medium text-gray-700 dark:text-gray-200">
        {{ t(legacyDual ? 'concurrencyScopes.dualTotal' : 'concurrencyScopes.dual') }}
      </p>
      <div data-testid="dual-scope-stats">
        <div v-for="side in dualSides" :key="side.id" :data-testid="`dual-${side.id}-stats`" class="mt-1 flex flex-wrap items-baseline gap-x-2">
          <span v-if="side.name" class="min-w-12">{{ side.name }}</span>
          <span class="font-mono">
            {{ side.status === 'available' ? count(side.current) : t('concurrencyScopes.unavailable') }} / {{ positive(source.effective_dual_carpool_concurrency) }}
          </span>
          <span class="text-gray-500">
            {{ t('concurrencyScopes.waiting') }}: {{ side.status === 'available' ? count(side.waiting) : t('concurrencyScopes.unavailable') }}
          </span>
        </div>
      </div>
      <p v-if="hasLegacyRequests" class="mt-1 text-amber-700 dark:text-amber-300" data-testid="dual-transition">
        {{ t('concurrencyScopes.dualTransition', { current: count(source.dual_current_concurrency), waiting: count(source.dual_waiting_count) }) }}
      </p>
      <p class="mt-1 text-gray-500" data-testid="dual-scope-policy">
        {{ t('concurrencyScopes.default') }}: {{ positive(source.default_dual_carpool_concurrency) }} · {{ t('concurrencyScopes.override') }}: {{ source.dual_carpool_concurrency == null ? t('concurrencyScopes.inheritDual') : positive(source.dual_carpool_concurrency) }}
      </p>
      <p v-if="dualSides.some(side => side.status === 'not_configured')" class="mt-1 text-amber-700 dark:text-amber-300">
        {{ t('concurrencyScopes.notConfiguredDual') }}
      </p>
    </div>

    <div class="min-w-0 rounded-lg bg-orange-50 p-3 dark:bg-orange-900/20">
      <p class="font-medium text-gray-700 dark:text-gray-200">{{ t('concurrencyScopes.claude') }}</p>
      <p class="mt-1 font-mono" data-testid="claude-scope-stats">
        {{ claudeAvailable ? count(source.claude_current_concurrency) : t('concurrencyScopes.unavailable') }} / {{ positive(source.effective_claude_subscription_concurrency) }}
      </p>
      <p class="mt-1 text-gray-500">
        {{ t('concurrencyScopes.waiting') }}: {{ claudeAvailable ? count(source.claude_waiting_count) : t('concurrencyScopes.unavailable') }}
      </p>
      <p class="mt-1 text-gray-500" data-testid="claude-scope-policy">
        {{ t('concurrencyScopes.default') }}: {{ positive(source.default_claude_subscription_concurrency) }} · {{ t('concurrencyScopes.override') }}: {{ source.claude_subscription_concurrency == null ? t('concurrencyScopes.inherit') : positive(source.claude_subscription_concurrency) }}
      </p>
      <p v-if="source.claude_concurrency_status === 'not_configured'" class="mt-1 text-amber-700 dark:text-amber-300">
        {{ t('concurrencyScopes.notConfigured') }}
      </p>
    </div>

    <p v-if="!compact" class="text-gray-500 sm:col-span-2">{{ t('concurrencyScopes.shared') }}</p>
  </section>
</template>
<script setup lang="ts">
import { computed } from 'vue'
import { useI18n } from 'vue-i18n'
import type { UserConcurrencyProjection } from '@/types/userConcurrency'
const props = defineProps<{ source: UserConcurrencyProjection; compact?: boolean }>()
const { t } = useI18n()
const claudeAvailable = computed(() => props.source.claude_concurrency_status === 'available')
const geminiAvailable = computed(() => props.source.gemini_concurrency_status === 'available')
const legacyDual = computed(() => props.source.dual_gpt_concurrency_status === undefined
  && props.source.dual_gemini_concurrency_status === undefined
  && props.source.dual_concurrency_status !== undefined)
const dualSides = computed(() => {
  const s = props.source
  if (legacyDual.value) {
    return [{ id: 'total', name: '', status: s.dual_concurrency_status, current: s.dual_current_concurrency, waiting: s.dual_waiting_count }]
  }
  return [
    { id: 'gpt', name: 'GPT', status: s.dual_gpt_concurrency_status, current: s.dual_gpt_current_concurrency, waiting: s.dual_gpt_waiting_count },
    { id: 'gemini', name: 'Gemini', status: s.dual_gemini_concurrency_status, current: s.dual_gemini_current_concurrency, waiting: s.dual_gemini_waiting_count }
  ]
})
// During a rolling update the total can include requests admitted by the previous version.
const hasLegacyRequests = computed(() => {
  const s = props.source
  if (s.dual_concurrency_status !== 'available' || s.dual_gpt_concurrency_status !== 'available' || s.dual_gemini_concurrency_status !== 'available') return false
  return (s.dual_current_concurrency != null && s.dual_gpt_current_concurrency != null && s.dual_gemini_current_concurrency != null
    && s.dual_current_concurrency > s.dual_gpt_current_concurrency + s.dual_gemini_current_concurrency)
    || (s.dual_waiting_count != null && s.dual_gpt_waiting_count != null && s.dual_gemini_waiting_count != null
      && s.dual_waiting_count > s.dual_gpt_waiting_count + s.dual_gemini_waiting_count)
})
const legacyCurrent = computed(() => {
  const source = props.source
  if (source.legacy_concurrency_status !== undefined || source.legacy_current_concurrency !== undefined) {
    return source.legacy_concurrency_status === 'available' ? count(source.legacy_current_concurrency) : t('concurrencyScopes.unavailable')
  }
  return count(source.current_concurrency)
})
function count(value: number | null | undefined) { return value != null && Number.isSafeInteger(value) && value >= 0 ? String(value) : t('concurrencyScopes.unavailable') }
function positive(value: number | null | undefined) { return value != null && value > 0 ? count(value) : t('concurrencyScopes.unavailable') }
</script>
