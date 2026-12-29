<template>
  <AppLayout>
    <div class="mx-auto max-w-5xl space-y-6">
      <PublicPagesEditor />
      <div v-if="loading" class="py-16 text-center text-sm text-gray-500">{{ t('common.loading') }}</div>
      <div v-else-if="loadError" class="py-16 text-center">
        <p class="mb-4 text-sm text-red-600">{{ t('admin.productConfig.loadFailed') }}</p>
        <button type="button" class="btn btn-secondary" @click="loadAll">{{ t('common.refresh') }}</button>
      </div>

      <template v-else>
        <HomeDisplayEditor v-model="display" :saving="savingDisplay" @save="saveDisplay" />
        <HomeEstimateEditor />
        <FreeTrialEditor :groups="groups" />
        <InviteBoostEditor />

        <div
          class="flex items-start gap-3 rounded-xl border border-amber-200 bg-amber-50 px-4 py-3 text-sm text-amber-800 dark:border-amber-500/30 dark:bg-amber-500/10 dark:text-amber-200"
          role="note"
        >
          <Icon name="exclamationTriangle" size="md" class="mt-0.5 shrink-0" />
          <p>{{ t('admin.productConfig.realConfigNotice') }}</p>
        </div>

        <!-- GPT, Gemini, and Dual use the same editor with independent plan versions. -->
        <section
          v-for="pool in pools" :key="pool.id"
          class="card p-4 sm:p-6"
          :aria-labelledby="`pc-${pool.id}-title`"
          :data-testid="`product-config-${pool.id}`"
        >
          <header class="mb-5 flex flex-wrap items-center justify-between gap-3">
            <div>
              <h2 :id="`pc-${pool.id}-title`" class="text-lg font-semibold text-gray-900 dark:text-white">
                <span v-if="pool.id === 'gemini'" aria-hidden="true" class="text-blue-500">✦ </span>
                <span v-else-if="pool.id === 'dual'" aria-hidden="true" class="text-indigo-500">G+✦ </span>{{ t(`home.products.${pool.id}.name`) }}
              </h2>
              <p class="text-sm text-gray-500 dark:text-dark-400">
                {{ pool.id === 'dual' ? t('admin.productConfig.dualHint') : t('admin.productConfig.gptHint') }}
              </p>
            </div>
            <button
              type="button"
              class="btn btn-secondary btn-sm"
              :data-testid="`pc-add-${pool.id}`"
              :disabled="carpoolRows[pool.id].some(row => !row.plan)"
              @click="addCarpoolRow(pool.id)"
            >
              <Icon name="plus" size="sm" />
              {{ t('admin.productConfig.addTier') }}
            </button>
          </header>

          <div class="tier-editor overflow-x-auto rounded-xl border border-gray-100 dark:border-dark-700">
            <table class="w-full text-left text-sm">
              <thead class="bg-gray-50 text-xs text-gray-500 dark:bg-dark-900/60 dark:text-dark-400">
                <tr>
                  <th scope="col">{{ t('admin.productConfig.tier') }}</th>
                  <th scope="col">{{ t('admin.productConfig.priceCny') }}</th>
                  <th scope="col">{{ quotaLabel(pool.id) }}</th>
                  <th scope="col">{{ concurrencyLabel(pool.id) }}</th>
                  <th scope="col">{{ t('admin.productConfig.boost') }}</th>
                  <th scope="col">{{ t('admin.productConfig.onSale') }}</th>
                  <th scope="col"><span class="sr-only">{{ t('common.actions') }}</span></th>
                </tr>
              </thead>
              <tbody class="divide-y divide-gray-100 dark:divide-dark-700">
                <tr
                  v-for="row in carpoolRows[pool.id]"
                  :key="row.plan?.code ?? 'draft'"
                  :data-testid="`pc-tier-${pool.id === 'gpt' ? '' : `${pool.id}-`}${row.plan?.code ?? 'draft'}`"
                >
                  <td :data-label="t('admin.productConfig.tier')">
                    <input
                      :id="`pc-name-${pool.id}-${row.plan?.code ?? 'draft'}`"
                      v-model="row.form.name"
                      type="text"
                      class="input"
                      :placeholder="pool.id === 'dual' ? 'lite' : t('admin.productConfig.nameExample')"
                      :aria-label="`${tierLabel(row)} ${t('admin.productConfig.tier')}`"
                      :disabled="row.saving"
                      required
                      maxlength="100"
                    />
                    <div v-if="row.plan" class="mt-1 text-xs text-gray-500 dark:text-dark-400">
                      #{{ row.plan.plan_id }} · v{{ row.plan.version }}
                    </div>
                  </td>
                  <td :data-label="t('admin.productConfig.priceCny')">
                    <input v-model="row.form.list_price_cny" type="text" inputmode="decimal" class="input" :disabled="row.saving" :aria-label="`${tierLabel(row)} ${t('admin.productConfig.priceCny')}`" />
                  </td>
                  <td :data-label="quotaLabel(pool.id)">
                    <input v-model="row.form.weekly_quota_usd" type="text" inputmode="decimal" class="input" :disabled="row.saving" :aria-label="`${tierLabel(row)} ${quotaLabel(pool.id)}`" />
                  </td>
                  <td :data-label="concurrencyLabel(pool.id)">
                    <input
                      v-model.number="row.form.default_concurrency"
                      type="number"
                      min="1"
                      step="1"
                      class="input"
                      :disabled="row.saving"
                      :data-testid="`pc-concurrency-${pool.id}-${row.plan?.code ?? 'draft'}`"
                      :aria-label="`${tierLabel(row)} ${concurrencyLabel(pool.id)}`"
                    />
                  </td>
                  <td :data-label="t('admin.productConfig.boost')">
                    <div class="flex items-center gap-1">
                      <select v-model.number="row.form.boost_count" class="input" :disabled="row.saving" :aria-label="`${tierLabel(row)} ${t('admin.productConfig.boostCount')}`">
                        <option :value="2">2</option>
                        <option :value="3">3</option>
                      </select>
                      <span class="whitespace-nowrap text-xs text-gray-500 dark:text-dark-400">× 10%</span>
                    </div>
                  </td>
                  <td>
                    <label class="inline-flex items-center gap-2">
                      <input v-model="row.form.enabled" type="checkbox" class="h-4 w-4 rounded border-gray-300 text-primary-600 focus:ring-primary-500" :disabled="row.saving" :aria-label="`${tierLabel(row)} ${t('admin.productConfig.onSale')}`" />
                      <span class="mobile-label">{{ t('admin.productConfig.onSale') }}</span>
                    </label>
                  </td>
                  <td>
                    <div class="flex items-center justify-end gap-2 whitespace-nowrap">
                      <button
                        type="button"
                        class="btn btn-primary btn-sm"
                        :disabled="!rowDirty(row, pool.id) || row.saving"
                        @click="saveCarpoolRow(row, pool.id)"
                      >
                        {{ row.saving ? t('common.saving') : t('common.save') }}
                      </button>
                      <button
                        type="button"
                        class="btn btn-sm"
                        :class="{ 'text-red-600 dark:text-red-400': row.plan }"
                        :disabled="row.saving"
                        :data-testid="`pc-delete-${pool.id}-${row.plan?.code ?? 'draft'}`"
                        @click="removeCarpoolRow(row, pool.id)"
                      >
                        {{ row.plan ? t('common.delete') : t('common.cancel') }}
                      </button>
                    </div>
                  </td>
                </tr>
                <tr v-if="carpoolRows[pool.id].length === 0">
                  <td colspan="7" class="text-center text-gray-500">{{ t('admin.productConfig.noCarpoolPlans') }}</td>
                </tr>
              </tbody>
            </table>
          </div>
          <p v-if="pool.id === 'dual'" class="mt-2 text-xs text-indigo-600 dark:text-indigo-300">{{ t('admin.productConfig.dualQuotaHint') }}</p>
          <p class="mt-2 text-xs text-gray-500 dark:text-dark-400">{{ t('admin.productConfig.carpoolVersionHint') }}</p>
        </section>

        <!-- ==================== Claude 周卡 ==================== -->
        <section class="card p-6" aria-labelledby="pc-claude-title" data-testid="product-config-claude">
          <header class="mb-5 flex flex-wrap items-center justify-between gap-3">
            <div>
              <h2 id="pc-claude-title" class="text-lg font-semibold text-gray-900 dark:text-white">
                {{ t('home.products.claudeWeekly.name') }}
              </h2>
              <p class="text-sm text-gray-500 dark:text-dark-400">{{ t('admin.productConfig.claudeHint') }}</p>
            </div>
          </header>

          <!-- 尚无周卡套餐：在 term 分组下一键创建 -->
          <div v-if="termPlans.length === 0" class="rounded-xl border border-dashed border-gray-300 p-5 dark:border-dark-600">
            <p class="mb-4 text-sm text-gray-600 dark:text-dark-300">{{ t('admin.productConfig.noClaudePlan') }}</p>
            <div class="grid gap-4 sm:grid-cols-4">
              <div class="sm:col-span-2">
                <label class="input-label" for="pc-new-group">{{ t('admin.productConfig.group') }}</label>
                <select id="pc-new-group" v-model.number="newPlan.group_id" class="input">
                  <option :value="0" disabled>{{ t('admin.productConfig.selectGroup') }}</option>
                  <option v-for="g in termGroups" :key="g.id" :value="g.id">{{ g.name }}</option>
                </select>
              </div>
              <div>
                <label class="input-label" for="pc-new-price">{{ t('admin.productConfig.priceCny') }}</label>
                <input id="pc-new-price" v-model="newPlan.price" type="text" inputmode="decimal" class="input" />
              </div>
              <div>
                <label class="input-label" for="pc-new-quota">{{ t('admin.productConfig.quotaUsd') }}</label>
                <input id="pc-new-quota" v-model="newPlan.quota" type="text" inputmode="decimal" class="input" />
              </div>
            </div>
            <p v-if="termGroups.length === 0" class="mt-3 text-xs text-red-600">{{ t('admin.productConfig.noTermGroup') }}</p>
            <div class="mt-4 flex justify-end">
              <button type="button" class="btn btn-primary" :disabled="!newPlanValid || creatingPlan" @click="createClaudePlan">
                {{ creatingPlan ? t('common.saving') : t('admin.productConfig.createPlan') }}
              </button>
            </div>
          </div>

          <template v-else>
            <div class="mb-4 max-w-md">
              <label class="input-label" for="pc-claude-plan">{{ t('admin.productConfig.linkedPlan') }}</label>
              <select id="pc-claude-plan" v-model.number="display.claude_weekly.plan_id" class="input" @change="syncClaudeForm">
                <option v-for="p in termPlans" :key="p.id" :value="p.id">#{{ p.id }} {{ p.name }}</option>
              </select>
            </div>

            <div v-if="linkedPlan" class="grid gap-4 sm:grid-cols-4">
              <div>
                <label class="input-label" for="pc-claude-price">{{ t('admin.productConfig.priceCny') }}</label>
                <input id="pc-claude-price" v-model="claudeForm.price" type="text" inputmode="decimal" class="input" />
              </div>
              <div>
                <label class="input-label" for="pc-claude-quota">{{ t('admin.productConfig.quotaUsd') }}</label>
                <input id="pc-claude-quota" v-model="claudeForm.quota" type="text" inputmode="decimal" class="input" />
              </div>
              <div>
                <label class="input-label" for="pc-claude-rate">{{ t('admin.productConfig.rateMultiplier') }}</label>
                <input id="pc-claude-rate" v-model="claudeForm.rate" type="text" inputmode="decimal" class="input" />
              </div>
              <div>
                <span class="input-label">{{ t('admin.productConfig.duration') }}</span>
                <p class="py-2 text-sm text-gray-700 dark:text-dark-200">{{ t('admin.productConfig.durationFixed') }}</p>
              </div>
            </div>
            <p class="mt-2 text-xs text-gray-500 dark:text-dark-400">
              {{ t('admin.productConfig.claudeApplyHint', { group: linkedGroup?.name || '-' }) }}
            </p>
            <div class="mt-4 flex justify-end">
              <button
                type="button"
                class="btn btn-primary"
                :disabled="!claudeDirty || savingClaude"
                data-testid="pc-claude-save"
                @click="saveClaude"
              >
                {{ savingClaude ? t('common.saving') : t('admin.productConfig.saveClaude') }}
              </button>
            </div>
          </template>
        </section>
      </template>
    </div>

    <ConfirmDialog
      :show="!!confirmState"
      :title="confirmState?.danger ? t('admin.productConfig.deleteTier') : t('admin.productConfig.confirmTitle')"
      :danger="confirmState?.danger"
      :message="confirmState?.message || ''"
      :confirm-text="confirmState?.danger ? t('common.delete') : t('common.confirm')"
      @confirm="runConfirmed"
      @cancel="confirmState = null"
    />
  </AppLayout>
</template>

<script setup lang="ts">
import { computed, nextTick, onMounted, reactive, ref } from 'vue'
import { useI18n } from 'vue-i18n'
import AppLayout from '@/components/layout/AppLayout.vue'
import Icon from '@/components/icons/Icon.vue'
import FreeTrialEditor from '@/components/admin/product/FreeTrialEditor.vue'
import InviteBoostEditor from '@/components/admin/product/InviteBoostEditor.vue'
import ConfirmDialog from '@/components/common/ConfirmDialog.vue'
import PublicPagesEditor from '@/components/admin/product/PublicPagesEditor.vue'
import HomeDisplayEditor from '@/components/admin/product/HomeDisplayEditor.vue'
import HomeEstimateEditor from '@/components/admin/product/HomeEstimateEditor.vue'
import adminAPI from '@/api/admin'
import { adminPaymentAPI } from '@/api/admin/payment'
import { getHomeProductsSettings, updateHomeProductsSettings, type HomeProductsSettings } from '@/api/homeProducts'
import { useAppStore } from '@/stores/app'
import { extractI18nErrorMessage } from '@/utils/apiError'
import { defaultDualConcurrency } from '@/utils/carpool'
import { formatQuotaUSD, validQuotaInput } from '@/utils/claudeQuota'
import type { CarpoolPlan, CarpoolPlanVersionRequest } from '@/types/carpool'
import type { SubscriptionPlan } from '@/types/payment'
import type { AdminGroup } from '@/types'

const { t } = useI18n()
const appStore = useAppStore()

const loading = ref(true)
const loadError = ref(false)

// ==================== Display settings ====================

const display = ref<HomeProductsSettings>({
  gpt_carpool: { enabled: true, status: 'available', rules: [] },
  gemini_carpool: { enabled: true, status: 'pilot', rules: [] },
  dual_carpool: { enabled: true, status: 'pilot', rules: [] },
  claude_weekly: { enabled: true, status: 'pilot', plan_id: 0, rules: [] },
  contact: ''
})
const savingDisplay = ref(false)

function applyDisplay(settings: HomeProductsSettings) {
  display.value = {
    ...settings,
    gemini_carpool: settings.gemini_carpool ?? display.value.gemini_carpool,
    dual_carpool: settings.dual_carpool ?? display.value.dual_carpool
  }
}

async function saveDisplay() {
  savingDisplay.value = true
  try {
    const saved = await updateHomeProductsSettings(JSON.parse(JSON.stringify(display.value)))
    applyDisplay(saved)
    appStore.showSuccess(t('admin.productConfig.saved'))
  } catch (err) {
    appStore.showError(extractI18nErrorMessage(err, t, 'admin.productConfig.errors', t('common.error')))
  } finally {
    savingDisplay.value = false
  }
}

// ==================== Carpool plans ====================

interface CarpoolRow {
  plan: CarpoolPlan | null
  form: {
    name: string
    list_price_cny: string
    weekly_quota_usd: string
    default_concurrency: number
    boost_count: number
    enabled: boolean
  }
  saving: boolean
  retry?: { fingerprint: string; key: string }
}
const pools = [{ id: 'gpt' }, { id: 'gemini' }, { id: 'dual' }] as const
type Pool = typeof pools[number]['id']
const carpoolRows = ref<Record<Pool, CarpoolRow[]>>({ gpt: [], gemini: [], dual: [] })

function poolAPI(pool: Pool) {
  return pool === 'dual' ? adminAPI.dualCarpool : pool === 'gemini' ? adminAPI.geminiCarpool : adminAPI.carpool
}

function tierLabel(row: CarpoolRow) {
  return row.plan?.name ?? t('admin.productConfig.addTier')
}

function quotaLabel(pool: Pool) {
  return pool === 'dual' ? t('admin.productConfig.weeklyQuotaPerSideUsd') : t('admin.productConfig.weeklyQuotaUsd')
}

function concurrencyLabel(pool: Pool) {
  return t(pool === 'dual' ? 'admin.productConfig.dualConcurrency' : 'admin.productConfig.defaultConcurrency')
}

function resolveDefaultConcurrency(plan: CarpoolPlan, pool: Pool): number {
  if (pool === 'dual') return defaultDualConcurrency(plan)
  if (typeof plan.default_concurrency === 'number' && Number.isInteger(plan.default_concurrency) && plan.default_concurrency >= 1) {
    return plan.default_concurrency
  }
  return plan.code === 'four_seat' ? 2 : 3
}

function trimDecimal(value: string | number) {
  const n = Number(value)
  return Number.isFinite(n) ? String(Number(n.toFixed(8))) : String(value)
}

function carpoolForm(plan: CarpoolPlan, pool: Pool): CarpoolRow['form'] {
  return {
    name: plan.name,
    list_price_cny: trimDecimal(plan.list_price_cny),
    weekly_quota_usd: trimDecimal(plan.weekly_quota_usd),
    default_concurrency: resolveDefaultConcurrency(plan, pool),
    boost_count: plan.boost_count,
    enabled: plan.enabled
  }
}

function rowDirty(row: CarpoolRow, pool: Pool) {
  return !row.plan || JSON.stringify(row.form) !== JSON.stringify(carpoolForm(row.plan, pool))
}

function validMoney(value: string, allowZero = false) {
  if (!/^\d+(\.\d{1,8})?$/.test(value.trim())) return false
  return allowZero ? Number(value) >= 0 : Number(value) > 0
}

function newKey() {
  return typeof crypto !== 'undefined' && crypto.randomUUID ? crypto.randomUUID() : `pc-${Date.now()}-${Math.random().toString(36).slice(2)}`
}

async function addCarpoolRow(pool: Pool) {
  const rows = carpoolRows.value[pool]
  if (rows.some(row => !row.plan)) return
  rows.unshift({
    plan: null,
    form: {
      name: '',
      list_price_cny: '',
      weekly_quota_usd: '',
      default_concurrency: 2,
      boost_count: 2,
      enabled: true
    },
    saving: false
  })
  await nextTick()
  document.getElementById(`pc-name-${pool}-draft`)?.focus()
}

function sortRows(a: CarpoolRow, b: CarpoolRow) {
  if (!a.plan || !b.plan) return Number(!!a.plan) - Number(!!b.plan)
  return Number(a.plan.list_price_cny) - Number(b.plan.list_price_cny)
}

// A lost response can follow a successful write. Only an exact retry may reuse the key.
async function submitTier(row: CarpoolRow, pool: Pool, input: CarpoolPlanVersionRequest | null) {
  if (row.saving || !carpoolRows.value[pool].includes(row)) return
  const id = row.plan?.plan_id
  const fingerprint = JSON.stringify([pool, id, input])
  if (row.retry?.fingerprint !== fingerprint) row.retry = { fingerprint, key: newKey() }
  const key = row.retry.key
  const api = poolAPI(pool)
  row.saving = true
  try {
    if (input === null) {
      if (!id) return
      await api.deletePlan(id, key)
      carpoolRows.value[pool] = carpoolRows.value[pool].filter(item => item !== row)
      appStore.showSuccess(t('admin.productConfig.deleted'))
      return
    }
    const concurrencyChanged = row.plan && resolveDefaultConcurrency(row.plan, pool) !== input.default_concurrency
    const next = id ? await api.createPlanVersion(id, input, key) : await api.createPlan(input, key)
    row.plan = next
    row.form = carpoolForm(next, pool)
    row.retry = undefined
    carpoolRows.value[pool].sort(sortRows)
    appStore.showSuccess(concurrencyChanged && next.synced_user_count != null
      ? t('admin.productConfig.synced', { count: next.synced_user_count })
      : t('admin.productConfig.saved'))
  } catch (err) {
    appStore.showError(extractI18nErrorMessage(err, t, 'admin.carpool.errors', t('common.error')))
  } finally {
    row.saving = false
  }
}

function removeCarpoolRow(row: CarpoolRow, pool: Pool) {
  if (row.saving) return
  if (!row.plan) {
    carpoolRows.value[pool] = carpoolRows.value[pool].filter(item => item !== row)
    return
  }
  askConfirm(
    t('admin.productConfig.confirmDelete', {
      pool: t(`home.products.${pool}.name`),
      name: row.plan.name,
      id: row.plan.plan_id
    }),
    () => submitTier(row, pool, null),
    true
  )
}

function saveCarpoolRow(row: CarpoolRow, pool: Pool) {
  if (row.saving || !rowDirty(row, pool)) return
  const f = row.form
  const input: CarpoolPlanVersionRequest = {
    name: f.name.trim(),
    list_price_cny: f.list_price_cny.trim(),
    weekly_quota_usd: f.weekly_quota_usd.trim(),
    default_concurrency: f.default_concurrency,
    boost_ratio: '0.10000000',
    boost_count: f.boost_count,
    enabled: f.enabled
  }
  if (
    !input.name || input.name.length > 100 ||
    !validMoney(input.list_price_cny) || !/^\d+(\.\d{1,2})?$/.test(input.list_price_cny) ||
    !validMoney(input.weekly_quota_usd) ||
    !Number.isInteger(f.default_concurrency) || f.default_concurrency < 1 || f.default_concurrency > 2147483647 ||
    ![2, 3].includes(f.boost_count)
  ) {
    appStore.showError(t('admin.productConfig.invalidCarpool'))
    return
  }
  const previous = row.plan && resolveDefaultConcurrency(row.plan, pool)
  const note = previous && previous !== f.default_concurrency
    ? t('admin.productConfig.syncNotice', { previous, next: f.default_concurrency })
    : ''
  askConfirm(
    t(pool === 'dual' ? 'admin.productConfig.confirmCarpoolDual' : 'admin.productConfig.confirmCarpool', {
      tier: `${t(`home.products.${pool}.name`)} · ${input.name}`,
      price: input.list_price_cny,
      quota: input.weekly_quota_usd,
      concurrency: input.default_concurrency,
      status: input.enabled ? t('admin.productConfig.onSale') : t('admin.productConfig.offSale'),
      note,
      version: (row.plan?.version ?? 0) + 1
    }),
    () => submitTier(row, pool, input)
  )
}

// ==================== Claude weekly plan ====================

const groups = ref<AdminGroup[]>([])
const subscriptionPlans = ref<SubscriptionPlan[]>([])
const termGroups = computed(() => groups.value.filter((g) => g.subscription_quota_mode === 'term' && g.platform === 'anthropic'))
const termPlans = computed(() => subscriptionPlans.value.filter((p) => p.quota_mode === 'term'))
const linkedPlan = computed(() => termPlans.value.find((p) => p.id === display.value.claude_weekly.plan_id))
const linkedGroup = computed(() => groups.value.find((g) => g.id === linkedPlan.value?.group_id))

const claudeForm = reactive({ price: '', quota: '', rate: '' })
const savingClaude = ref(false)

function claudeBaseline() {
  return {
    price: linkedPlan.value ? trimDecimal(linkedPlan.value.price) : '',
    quota: linkedPlan.value?.default_quota_usd ? trimDecimal(linkedPlan.value.default_quota_usd) : '',
    rate: linkedGroup.value ? trimDecimal(linkedGroup.value.rate_multiplier) : ''
  }
}
function syncClaudeForm() {
  Object.assign(claudeForm, claudeBaseline())
}
const claudeDirty = computed(() => JSON.stringify({ ...claudeForm }) !== JSON.stringify(claudeBaseline()))

function saveClaude() {
  const plan = linkedPlan.value
  const group = linkedGroup.value
  if (!plan || !group) return
  if (!validMoney(claudeForm.price, true) || !validQuotaInput(claudeForm.quota) || !validMoney(claudeForm.rate)) {
    appStore.showError(t('admin.productConfig.invalidClaude'))
    return
  }
  const baseline = claudeBaseline()
  askConfirm(
    t('admin.productConfig.confirmClaude', {
      price: claudeForm.price,
      quota: claudeForm.quota,
      rate: claudeForm.rate,
      group: group.name
    }),
    async () => {
      savingClaude.value = true
      try {
        if (claudeForm.price !== baseline.price || claudeForm.quota !== baseline.quota) {
          const res = await adminPaymentAPI.updatePlan(plan.id, {
            price: Number(claudeForm.price),
            default_quota_usd: claudeForm.quota.trim()
          })
          Object.assign(plan, res.data)
        }
        if (claudeForm.rate !== baseline.rate) {
          const updated = await adminAPI.groups.update(group.id, { rate_multiplier: Number(claudeForm.rate) })
          Object.assign(group, updated)
        }
        syncClaudeForm()
        appStore.showSuccess(t('admin.productConfig.saved'))
      } catch (err) {
        appStore.showError(extractI18nErrorMessage(err, t, 'payment.errors', t('common.error')))
      } finally {
        savingClaude.value = false
      }
    }
  )
}

// 首次使用：在 term 分组下创建周卡套餐（不上架，只作为开通/展示的价格与额度来源）
const newPlan = reactive({ group_id: 0, price: '100', quota: '150' })
const creatingPlan = ref(false)
const newPlanValid = computed(() => newPlan.group_id > 0 && validMoney(newPlan.price, true) && validQuotaInput(newPlan.quota))

async function createClaudePlan() {
  if (!newPlanValid.value) return
  creatingPlan.value = true
  try {
    const res = await adminPaymentAPI.createPlan({
      group_id: newPlan.group_id,
      name: t('home.products.claudeWeekly.name'),
      description: '',
      price: Number(newPlan.price),
      validity_days: 7,
      validity_unit: 'days',
      default_quota_usd: newPlan.quota.trim(),
      for_sale: false,
      sort_order: 0,
      features: ''
    })
    await loadClaude()
    display.value.claude_weekly.plan_id = res.data.id
    syncClaudeForm()
    await saveDisplay()
  } catch (err) {
    appStore.showError(extractI18nErrorMessage(err, t, 'payment.errors', t('common.error')))
  } finally {
    creatingPlan.value = false
  }
}

async function loadClaude() {
  const [groupList, plans] = await Promise.all([adminAPI.groups.getAll(), adminPaymentAPI.getPlans()])
  groups.value = groupList
  subscriptionPlans.value = plans.data || []
  if (newPlan.group_id === 0 && termGroups.value.length > 0) newPlan.group_id = termGroups.value[0].id
}

// ==================== Confirm + load ====================

const confirmState = ref<{ message: string; run: () => Promise<void>; danger: boolean } | null>(null)
function askConfirm(message: string, run: () => Promise<void>, danger = false) {
  confirmState.value = { message, run, danger }
}
async function runConfirmed() {
  const state = confirmState.value
  confirmState.value = null
  if (state) await state.run()
}

async function loadAll() {
  loading.value = true
  loadError.value = false
  try {
    const [settings, gptPlans, geminiPlans, dualPlans] = await Promise.all([
      getHomeProductsSettings(),
      adminAPI.carpool.listPlans(),
      adminAPI.geminiCarpool.listPlans(),
      adminAPI.dualCarpool.listPlans(),
      loadClaude()
    ])
    applyDisplay(settings)
    const rows = (plans: CarpoolPlan[], pool: Pool) =>
      plans
        .map((plan) => ({ plan, form: carpoolForm(plan, pool), saving: false }))
        .sort(sortRows)
    carpoolRows.value = {
      gpt: rows(gptPlans, 'gpt'),
      gemini: rows(geminiPlans, 'gemini'),
      dual: rows(dualPlans, 'dual')
    }
    if (!linkedPlan.value && termPlans.value.length > 0) display.value.claude_weekly.plan_id = termPlans.value[0].id
    syncClaudeForm()
  } catch {
    loadError.value = true
  } finally {
    loading.value = false
  }
}

onMounted(loadAll)

defineExpose({ formatQuotaUSD })
</script>

<style scoped>
.tier-editor { container-type: inline-size; }
.tier-editor th, .tier-editor td { padding: 0.625rem 0.5rem; }
.tier-editor th { font-weight: 500; }
.tier-editor td { vertical-align: top; }
.tier-editor td:first-child { width: 27%; }
.tier-editor td:nth-child(2), .tier-editor td:nth-child(3) { width: 12%; }
.tier-editor td:nth-child(4) { width: 10%; }
.tier-editor td:nth-child(5) { width: 15%; }
.tier-editor td:nth-child(6) { padding-top: 1.25rem; }
.tier-editor td:last-child { padding-top: 0.875rem; }
.mobile-label { display: none; }

@container (max-width: 54rem) {
  .tier-editor table, .tier-editor tbody { display: block; }
  .tier-editor thead { display: none; }
  .tier-editor tr {
    display: grid;
    grid-template-columns: repeat(2, minmax(0, 1fr));
    align-items: end;
    gap: 0.875rem;
    padding: 1rem;
  }
  .tier-editor tr td:nth-child(n) { width: auto; padding: 0; }
  .tier-editor td:first-child { grid-column: 1 / -1; }
  .tier-editor td:nth-child(6) { align-self: center; }
  .tier-editor td[data-label]::before, .mobile-label {
    display: block;
    font-size: 0.75rem;
    font-weight: 500;
  }
  .tier-editor td[data-label]::before { content: attr(data-label); margin-bottom: 0.25rem; }
}
</style>
