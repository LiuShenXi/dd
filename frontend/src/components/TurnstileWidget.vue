<template>
  <div v-if="siteKey" class="turnstile-wrapper w-full">
    <div v-if="loading" role="status" class="py-1 text-sm text-gray-500 dark:text-dark-300">
      {{ t('auth.captchaLoading') }}
    </div>
    <div v-if="failed" role="alert" class="flex flex-wrap items-center justify-between gap-2 text-sm">
      <span class="text-red-600 dark:text-red-400">{{ t('auth.turnstileFailed') }}</span>
      <button type="button" class="btn btn-secondary btn-sm" @click="reset">
        {{ t('common.tryAgain') }}
      </button>
    </div>
    <div ref="containerRef" class="turnstile-container w-full leading-[0]"></div>
  </div>
</template>

<script setup lang="ts">
import { onBeforeUnmount, onMounted, ref, watch } from 'vue'
import { useI18n } from 'vue-i18n'
import { loadTurnstile } from '@/utils/turnstile'

const props = withDefaults(
  defineProps<{
    siteKey: string
    action?: string
    theme?: 'light' | 'dark' | 'auto'
    size?: 'normal' | 'compact' | 'flexible'
  }>(),
  {
    theme: 'auto',
    size: 'flexible'
  }
)

const emit = defineEmits<{
  (e: 'verify', token: string): void
  (e: 'expire'): void
  (e: 'error'): void
}>()

const { t } = useI18n()
const loading = ref(Boolean(props.siteKey))
const failed = ref(false)
const containerRef = ref<HTMLElement | null>(null)
let generation = 0
let widgetId: string | undefined
let verified = false
let loadingDelay: number | undefined
let challengeTimeout: number | undefined

function stopWaiting() {
  window.clearTimeout(loadingDelay)
  window.clearTimeout(challengeTimeout)
  loading.value = false
}

function dispose() {
  generation++
  stopWaiting()
  verified = false
  if (widgetId) {
    try {
      window.turnstile?.remove(widgetId)
    } catch {
      // The SDK may already have removed a failed widget.
    }
    widgetId = undefined
  }
}

// Re-render on reset so callbacks from a consumed proof cannot supply a new one.
async function reset() {
  dispose()
  failed.value = false
  if (!props.siteKey || !containerRef.value) return

  const current = generation
  const fail = () => {
    if (current !== generation) return
    dispose()
    failed.value = true
    emit('error')
  }
  const waitForChallenge = () => {
    if (current !== generation || verified) return
    stopWaiting()
    // Avoid flashing a message on fast silent checks, but explain a disabled submit button.
    loadingDelay = window.setTimeout(() => { loading.value = true }, 1000)
    challengeTimeout = window.setTimeout(fail, 30000)
  }

  loading.value = true
  try {
    const sdk = await loadTurnstile()
    if (current !== generation || !containerRef.value) return
    waitForChallenge()
    const id = sdk.render(containerRef.value, {
      sitekey: props.siteKey,
      ...(props.action ? { action: props.action } : {}),
      theme: props.theme,
      size: props.size,
      appearance: 'interaction-only',
      retry: 'never',
      'refresh-expired': 'never',
      callback(token) {
        if (current !== generation || verified) return
        if (!token) return fail()
        stopWaiting()
        verified = true
        emit('verify', token)
      },
      'expired-callback'() {
        if (current !== generation) return
        emit('expire')
        void reset()
      },
      'error-callback'() {
        fail()
        return true
      },
      'timeout-callback': fail,
      'unsupported-callback': fail,
      // Never impose our network watchdog on a visitor solving a challenge.
      'before-interactive-callback'() {
        if (current === generation) stopWaiting()
      },
      'after-interactive-callback': waitForChallenge
    })
    if (!id) return fail()
    if (current === generation) widgetId = id
    else sdk.remove(id)
  } catch {
    fail()
  }
}

defineExpose({ reset })
onMounted(reset)
onBeforeUnmount(dispose)
watch(
  () => [props.siteKey, props.action, props.theme, props.size],
  () => {
    if (verified) emit('expire')
    void reset()
  },
  { flush: 'post' }
)
</script>
