interface TurnstileRenderOptions {
  sitekey: string
  action?: string
  callback: (token: string) => void
  'expired-callback': () => void
  'error-callback': () => boolean
  'timeout-callback': () => void
  'unsupported-callback': () => void
  'before-interactive-callback': () => void
  'after-interactive-callback': () => void
  'refresh-expired': 'never'
  retry: 'never'
  appearance: 'interaction-only'
  theme: 'light' | 'dark' | 'auto'
  size: 'normal' | 'compact' | 'flexible'
}

interface TurnstileAPI {
  render: (container: HTMLElement, options: TurnstileRenderOptions) => string | undefined
  reset: (widgetId: string) => void
  remove: (widgetId: string) => void
}

declare global {
  interface Window {
    turnstile?: TurnstileAPI
  }
}

const sdkURL = 'https://challenges.cloudflare.com/turnstile/v0/api.js?render=explicit'
let pending: Promise<TurnstileAPI> | undefined

// A navigation may unmount the first caller while another form is still waiting.
export function loadTurnstile(): Promise<TurnstileAPI> {
  if (pending) return pending
  if (window.turnstile?.render) return Promise.resolve(window.turnstile)

  pending = new Promise<TurnstileAPI>((resolve, reject) => {
    const existing = document.querySelector<HTMLScriptElement>(`script[src="${sdkURL}"]`)
    const script = existing ?? document.createElement('script')
    const timeout = window.setTimeout(fail, 15000)

    function cleanup() {
      window.clearTimeout(timeout)
      script.removeEventListener('load', loaded)
      script.removeEventListener('error', fail)
    }

    function fail() {
      cleanup()
      script.remove()
      reject(new Error('Turnstile SDK unavailable'))
    }

    function loaded() {
      if (!window.turnstile?.render) return fail()
      cleanup()
      resolve(window.turnstile)
    }

    script.addEventListener('load', loaded)
    script.addEventListener('error', fail)
    if (!existing) {
      script.src = sdkURL
      script.async = true
      document.head.appendChild(script)
    }
  }).finally(() => { pending = undefined })
  return pending
}
