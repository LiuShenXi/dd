<template>
  <BaseDialog
    :show="true"
    :title="shopT('title')"
    width="wide"
    :show-close-button="!locked"
    :close-on-escape="!locked"
    @close="close"
  >
    <section v-if="result" class="space-y-4" data-test="shop-result">
      <div class="space-y-1">
        <h4 class="font-semibold text-gray-900 dark:text-white" role="status">
          {{ shopT('issued', { count: result.codes.length }) }} · {{ result.name }}
        </h4>
        <p class="text-sm text-amber-700 dark:text-amber-300">{{ shopT('onlyOnce') }}</p>
      </div>
      <textarea
        readonly
        :aria-label="shopT('issued', { count: result.codes.length })"
        :value="result.codes.join('\n')"
        :rows="Math.min(10, result.codes.length + 1)"
        class="input px-2 font-mono text-xs sm:px-4 sm:text-sm"
        wrap="off"
        spellcheck="false"
        @focus="($event.target as HTMLTextAreaElement).select()"
      />
      <div class="flex flex-wrap gap-2">
        <button type="button" class="btn btn-secondary" data-test="shop-copy"
          @click="copyToClipboard(result.codes.join('\n'), shopT('copied'))">
          <Icon name="copy" size="sm" />{{ shopT('copy') }}
        </button>
        <button type="button" class="btn btn-primary" data-test="shop-download" @click="download">
          <Icon name="download" size="sm" />{{ shopT('download') }}
        </button>
        <button type="button" class="btn btn-ghost sm:ml-auto" data-test="shop-done" @click="finishBatch">
          {{ shopT('done') }}
        </button>
      </div>
    </section>
    <template v-else>
      <div class="mb-4 flex gap-1 rounded-xl bg-gray-100 p-1 dark:bg-dark-900">
        <button
          v-for="tab in (['setup', 'history'] as const)" :key="tab"
          type="button" :data-test="'shop-' + tab" :aria-pressed="page === tab"
          :disabled="busy !== null"
          class="min-h-10 flex-1 rounded-lg px-2 py-2 text-sm font-medium transition-colors"
          :class="page === tab
            ? 'bg-white text-primary-700 shadow-sm dark:bg-dark-700 dark:text-primary-300'
            : 'text-gray-600 hover:text-primary-700 dark:text-dark-300'"
          @click="page = tab"
        >{{ shopT(tab) }}</button>
      </div>

      <CarpoolShopHistory v-if="page === 'history'" :plans="plans" />
      <p v-else-if="loading" role="status" class="py-6 text-center text-sm">{{ shopT('loading') }}</p>
      <div v-else-if="loadFailed" class="space-y-3 py-6 text-center">
        <p role="alert" class="text-sm text-red-600 dark:text-red-400">{{ shopT('loadError') }}</p>
        <button type="button" class="btn btn-secondary" @click="load">{{ shopT('retry') }}</button>
      </div>
      <p v-else-if="!plan" class="py-6 text-center text-sm text-gray-500 dark:text-dark-300">{{ shopT('empty') }}</p>
      <fieldset v-else :disabled="busy !== null" class="min-w-0 space-y-4">
        <div class="grid gap-3 sm:grid-cols-2">
          <label class="min-w-0">
            <span class="input-label">{{ shopT('scope') }}</span>
            <select v-model="scope" class="input" data-test="shop-scope">
              <option v-for="id in scopes" :key="id" :value="id">{{ shopT('scopes.' + id) }}</option>
            </select>
          </label>
          <label class="min-w-0">
            <span class="input-label">{{ shopT('tier') }}</span>
            <select v-model="planId" class="input" data-test="shop-plan">
              <option v-for="item in tiers" :key="item.plan_id" :value="item.plan_id">
                {{ item.name }} · ¥{{ formatCarpoolTargetAmount(item.price_cny) }} · #{{ item.plan_id }}
              </option>
            </select>
          </label>
        </div>
        <div class="rounded-xl bg-primary-50 px-4 py-3 text-sm text-primary-800 dark:bg-primary-500/10 dark:text-primary-200">
          {{ shopT('summary', {
            days: plan.duration_days,
            quota: formatCarpoolTargetAmount(plan.weekly_quota_usd) + (plan.scope_id === 3 ? ' × 2' : ''),
            boosts: plan.boost_count
          }) }}
        </div>
        <div>
          <div class="grid gap-3" :class="scope === 3 ? 'sm:grid-cols-2' : ''">
            <label v-for="field in groupFields" :key="field.key" class="min-w-0">
              <span class="input-label">{{ shopT('groups', { platform: field.label }) }}</span>
              <select v-model="draft[field.key]" class="input" :data-test="'shop-' + field.key">
                <option :value="0" disabled>{{ shopT(field.options.length ? 'selectGroup' : 'noGroup') }}</option>
                <option v-for="group in field.options" :key="group.id" :value="group.id">
                  {{ group.name }} · #{{ group.id }}
                </option>
              </select>
            </label>
          </div>
          <p class="input-hint">{{ shopT('groupHelp') }}</p>
        </div>
        <form class="space-y-3" data-test="shop-save-form" @submit.prevent="save">
          <label class="block">
            <span class="input-label">{{ shopT('link') }}</span>
            <input v-model.trim="draft.buy_url" type="url" maxlength="2048" placeholder="https://"
              autocomplete="off" class="input" data-test="shop-url" :aria-invalid="!validURL" />
          </label>
          <div class="flex flex-wrap items-center justify-between gap-2">
            <p v-if="!validURL" role="alert" class="input-error-text">{{ shopT('invalidLink') }}</p>
            <p v-else-if="sharedURL || changedGroup" role="alert" class="text-xs text-amber-700 dark:text-amber-300">
              {{ shopT(changedGroup ? 'changeGroup' : 'sharedLink') }}
            </p>
            <p v-else class="input-hint">{{ shopT('linkHelp') }}</p>
            <button class="btn btn-secondary" type="submit" data-test="shop-save" :disabled="!canSave">
              {{ shopT(busy === 'save' ? 'saving' : 'save') }}
            </button>
          </div>
        </form>
        <form class="border-t border-gray-200 pt-4 dark:border-dark-700" data-test="shop-issue-form" @submit.prevent="generate">
          <fieldset class="mb-3 min-w-0">
            <legend class="input-label">{{ shopT('codeExpiry') }}</legend>
            <div class="flex flex-wrap gap-2">
              <button
                v-for="option in expiryOptions" :key="option"
                type="button"
                :data-test="'shop-expiry-' + option"
                :aria-pressed="expiryOption === option"
                class="min-h-10 flex-auto rounded-lg border px-3 py-2 text-sm transition-colors"
                :class="expiryOption === option
                  ? 'border-primary-500 bg-primary-50 text-primary-700 dark:border-primary-400 dark:bg-primary-900/20 dark:text-primary-300'
                  : 'border-gray-200 text-gray-700 hover:bg-gray-50 dark:border-dark-600 dark:text-gray-300 dark:hover:bg-dark-700'"
                @click="chooseExpiry(option)"
              >{{ shopT('expiryLabels.' + option) }}</button>
            </div>
          </fieldset>
          <div class="grid items-end gap-3 sm:grid-cols-[1fr_1fr_auto]">
            <label class="min-w-0">
              <span class="input-label">{{ shopT('count') }}</span>
              <input v-model.number="count" type="number" class="input" min="1" max="100"
                step="1" required data-test="shop-count" />
            </label>
            <label class="min-w-0">
              <span class="input-label">{{ shopT('expiry') }}</span>
              <input ref="expiryInput" v-model.number="expiry" type="number" class="input" min="0" max="3650"
                step="1" required data-test="shop-expiry" />
            </label>
            <button type="submit" class="btn btn-primary" data-test="shop-generate" :disabled="!canIssue">
              {{ shopT(busy === 'generate' ? 'generating' : 'generate') }}
            </button>
          </div>
          <p v-if="!validNumbers" role="alert" class="input-error-text">{{ shopT('validNumbers') }}</p>
          <p class="input-hint">{{ shopT('expiryHelp', { days: plan.duration_days }) }}</p>
        </form>
        <p v-if="error" role="alert" class="text-sm text-red-600 dark:text-red-400">{{ shopT(error) }}</p>
        <p class="rounded-xl bg-amber-50 p-3 text-xs leading-5 text-amber-800 dark:bg-amber-500/10 dark:text-amber-200">
          {{ shopT('warning') }}
        </p>
      </fieldset>
    </template>
  </BaseDialog>
</template>

<script setup lang="ts">
import { computed, onBeforeUnmount, onMounted, reactive, ref, watch } from 'vue'
import { useI18n } from 'vue-i18n'
import { adminAPI } from '@/api/admin'
import { carpoolShopAPI, type ShopPlan, type ShopSettings } from '@/api/admin/carpoolShop'
import type { CarpoolShopScope } from '@/api/carpoolShop'
import { isCarpoolBuyURL } from '@/utils/carpoolShop'
import BaseDialog from '@/components/common/BaseDialog.vue'
import Icon from '@/components/icons/Icon.vue'
import { useClipboard } from '@/composables/useClipboard'
import { useAppStore } from '@/stores/app'
import { useAuthStore } from '@/stores/auth'
import type { Group } from '@/types'
import { formatCarpoolTargetAmount } from '@/utils/carpool'
import CarpoolShopHistory from './CarpoolShopHistory.vue'
import { carpoolShopMessages } from './carpoolShopMessages'

const emit = defineEmits<{ close: [] }>()
const { t: shopT } = useI18n({ useScope: 'local', messages: carpoolShopMessages })
const { copyToClipboard } = useClipboard()
const app = useAppStore()
const auth = useAuthStore()
const page = ref<'setup' | 'history'>('setup')
const loading = ref(false)
const loadFailed = ref(false)
const plans = ref<ShopPlan[]>([])
const groups = ref<Group[]>([])
const scope = ref<CarpoolShopScope>()
const planId = ref<number>()
const draft = reactive<ShopSettings>({ group_id: 0, gemini_group_id: 0, buy_url: '' })
const count = ref(1)
const expiry = ref<number | ''>(0)
const expiryInput = ref<HTMLInputElement>()
const expiryOptions = ['never', 1, 3, 7, 'custom'] as const
const expiryOption = computed(() => {
  const days = expiry.value
  if (days === 0) return 'never'
  return days === 1 || days === 3 || days === 7 ? days : 'custom'
})

function chooseExpiry(option: typeof expiryOptions[number]) {
  if (option === 'custom') {
    if (expiryOption.value !== 'custom') expiry.value = ''
    expiryInput.value?.focus()
    expiryInput.value?.select()
    return
  }
  expiry.value = option === 'never' ? 0 : option
}
const busy = ref<'save' | 'generate' | null>(null)
const error = ref('')
const result = ref<{ name: string; planId: number; codes: string[] } | null>(null)
const locked = computed(() => busy.value !== null || !!result.value)
const scopes = computed(() => ([1, 2, 3] as const).filter(id => plans.value.some(p => p.scope_id === id)))
const tiers = computed(() => plans.value.filter(p => p.scope_id === scope.value))
const plan = computed(() => tiers.value.find(p => p.plan_id === planId.value))
const groupFields = computed(() => {
  const eligible = (platform: 'openai' | 'gemini') => groups.value.filter(g =>
    g.status === 'active' && g.platform === platform && g.subscription_type === 'standard'
  )
  const gpt = { key: 'group_id', label: 'GPT', options: eligible('openai') } as const
  const gemini = { key: 'gemini_group_id', label: 'Gemini', options: eligible('gemini') } as const
  if (scope.value === 2) return [{ ...gemini, key: 'group_id' as const }]
  return scope.value === 3 ? [gpt, gemini] : [gpt]
})
const validGroups = computed(() => groupFields.value.every(field =>
  field.options.some(group => group.id === draft[field.key])
))
const validURL = computed(() => !draft.buy_url || isCarpoolBuyURL(draft.buy_url))
const sharedURL = computed(() => draft.buy_url && plans.value.some(
  item => item.plan_id !== planId.value && item.buy_url === draft.buy_url
))
const changedGroup = computed(() => plan.value?.group_id && validGroups.value &&
  (plan.value.group_id !== draft.group_id || plan.value.gemini_group_id !== draft.gemini_group_id))
const validNumbers = computed(() =>
  Number.isInteger(count.value) && count.value >= 1 && count.value <= 100 &&
  expiry.value !== '' && Number.isInteger(expiry.value) && expiry.value >= 0 && expiry.value <= 3650
)
const canSave = computed(() => !!plan.value && !locked.value && validGroups.value && validURL.value)
const canIssue = computed(() => !!plan.value && !locked.value && validGroups.value && validNumbers.value &&
  plan.value.group_id === draft.group_id && plan.value.gemini_group_id === draft.gemini_group_id
)

watch(scope, () => { planId.value = tiers.value[0]?.plan_id }, { flush: 'sync' })
watch(plan, selected => {
  if (!selected) return
  error.value = ''
  draft.buy_url = selected.buy_url
  draft.gemini_group_id = 0
  for (const field of groupFields.value) {
    const id = selected[field.key]
    draft[field.key] = field.options.some(g => g.id === id) ? id : 0
  }
  count.value = 1
  expiry.value = 0
}, { flush: 'sync' })

// The dialog has one lifetime per open. Retire pending work on close or account change.
let active = true
function retire() {
  active = false
  result.value = null
}
function close() {
  if (locked.value) return
  retire()
  emit('close')
}
watch(() => auth.user?.id, () => {
  retire()
  emit('close')
}, { flush: 'sync' })

async function load() {
  if (loading.value) return
  loading.value = true
  loadFailed.value = false
  try {
    const [items, available] = await Promise.all([carpoolShopAPI.listPlans(), adminAPI.groups.getAll()])
    if (!active) return
    groups.value = available ?? []
    plans.value = items
    scope.value = scopes.value[0]
  } catch {
    if (active) loadFailed.value = true
  } finally {
    if (active) loading.value = false
  }
}

async function save() {
  const target = plan.value
  if (!active || !target || !canSave.value) return
  const settings = { ...draft }
  busy.value = 'save'
  error.value = ''
  try {
    await carpoolShopAPI.save(target.plan_id, settings)
    if (!active) return
    Object.assign(target, settings)
    app.showSuccess(shopT('saved'))
  } catch {
    if (active) error.value = 'saveError'
  } finally {
    if (active) busy.value = null
  }
}

async function generate() {
  const target = plan.value
  if (!active || !target || !canIssue.value || expiry.value === '') return
  const batch = {
    plan_id: target.plan_id, count: count.value, expires_in_days: expiry.value,
    group_id: draft.group_id, gemini_group_id: draft.gemini_group_id
  }
  busy.value = 'generate'
  error.value = ''
  try {
    const codes = await carpoolShopAPI.generate(batch)
    if (active) {
      result.value = { name: shopT('scopes.' + target.scope_id) + ' · ' + target.name, planId: target.plan_id, codes }
    }
  } catch (cause) {
    if (active) error.value = (cause as { reason?: string })?.reason === 'CARPOOL_SHOP_CHANGED' ? 'changed' : 'generateError'
  } finally {
    if (active) busy.value = null
  }
}

function download() {
  if (!result.value) return
  const blob = new Blob([result.value.codes.join('\n')], { type: 'text/plain;charset=utf-8' })
  const link = document.createElement('a')
  link.href = URL.createObjectURL(blob)
  link.download = `carpool-${result.value.planId}-${Date.now()}.txt`
  document.body.appendChild(link)
  link.click()
  link.remove()
  URL.revokeObjectURL(link.href)
}

function finishBatch() {
  result.value = null
  count.value = 1
  page.value = 'history'
}

function warnBeforeUnload(event: BeforeUnloadEvent) {
  if (busy.value !== 'generate' && !result.value) return
  event.preventDefault()
  event.returnValue = true
}
onMounted(() => {
  window.addEventListener('beforeunload', warnBeforeUnload)
  void load()
})
onBeforeUnmount(() => {
  retire()
  window.removeEventListener('beforeunload', warnBeforeUnload)
})
</script>
