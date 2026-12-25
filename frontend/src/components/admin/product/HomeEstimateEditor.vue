<template>
  <section class="card p-4 sm:p-6" aria-labelledby="pc-estimates-title">
    <header class="flex items-start justify-between gap-3">
      <h2 id="pc-estimates-title" class="text-balance text-lg font-semibold text-gray-900 dark:text-white">{{ label('title') }}</h2>
      <div v-if="saved" class="flex shrink-0 flex-col-reverse items-center gap-1.5 sm:flex-row sm:gap-3">
        <label for="pc-auto-estimates" class="cursor-pointer text-sm font-medium">{{ label('auto') }}</label>
        <Toggle id="pc-auto-estimates" v-model="automatic" :disabled="saving" />
      </div>
    </header>
    <p v-if="saved" class="mt-1 text-sm leading-relaxed text-gray-500 dark:text-dark-400">
      {{ label(automatic ? 'autoHint' : 'manualHint') }}
    </p>

    <p v-if="loading" role="status" class="mt-3 text-sm">{{ t('common.loading') }}</p>
    <p v-else-if="!saved" role="alert" class="mt-3 text-sm text-red-600">
      {{ label('failed') }}
      <button type="button" class="ml-2 underline" @click="load">{{ t('common.refresh') }}</button>
    </p>
    <template v-else>
      <template v-if="!automatic">
        <p v-if="optionsLoading" role="status" class="mt-4 text-sm">{{ t('common.loading') }}</p>
        <p v-else-if="optionsFailed" role="status" class="mt-4 text-sm text-amber-700 dark:text-amber-300">
          {{ label('optionsFailed') }}
          <button type="button" class="ml-2 underline" :disabled="saving" @click="loadOptions">{{ t('common.refresh') }}</button>
        </p>
        <div v-if="rows.length" class="mt-5">
          <div aria-hidden="true" class="estimate-row hidden pb-2 text-sm font-medium text-gray-600 sm:grid dark:text-dark-300">
            <span></span><span>{{ label('model') }}</span><span>{{ label('tokens') }}</span><span>{{ label('preview') }}</span>
          </div>
          <div
            v-for="(row, i) in rows" :key="i"
            class="estimate-row grid items-center border-t border-gray-100 py-3 sm:py-2.5 dark:border-dark-700"
          >
            <div class="flex items-center gap-2">
              <span class="font-mono text-xs text-gray-500 dark:text-dark-400">0{{ i + 1 }}</span>
              <ModelIcon v-if="row.model" :model="row.model" size="18px" aria-hidden="true" class="dark:brightness-0 dark:invert" />
            </div>
            <HomeEstimateInput
              :id="'pc-estimate-model-' + i" :model-value="row.model" :label="label('model') + ' ' + (i + 1)"
              :placeholder="label('modelPlaceholder')" :options="modelOptions" filter :maxlength="128"
              :disabled="saving" :invalid="submitted && !row.model.trim()"
              @update:model-value="changeModel(row, $event)"
            />
            <HomeEstimateInput
              :id="'pc-estimate-tokens-' + i" v-model="row.tokens" :label="label('tokens') + ' ' + (i + 1)"
              :placeholder="label('tokenPlaceholder')" :options="tokenOptions(row.model)"
              :disabled="saving" :invalid="submitted && !counts[i]" :maxlength="32" class="col-start-2 sm:col-auto"
            />
            <div class="col-start-2 flex items-center gap-3 sm:col-auto">
              <div aria-hidden="true" class="h-2 flex-1 overflow-hidden rounded-full bg-accent-100 dark:bg-dark-700">
                <div class="h-full rounded-full bg-primary-500" :style="{ width: (counts[i] / maxTokens) * 100 + '%' }"></div>
              </div>
              <span class="min-w-16 text-right font-semibold tabular-nums text-primary-700 dark:text-primary-300">
                {{ counts[i] ? formatNumber(counts[i]) : '—' }}
              </span>
            </div>
          </div>
        </div>
      </template>
      <div v-if="!automatic || !saved.automatic" class="mt-3 flex flex-wrap items-center justify-end gap-3 border-t border-gray-100 pt-5 dark:border-dark-700">
        <span v-if="submitted && !automatic && invalid" class="mr-auto text-sm text-red-600 dark:text-red-400" role="alert">
          {{ label('invalid') }}
        </span>
        <router-link to="/home" target="_blank" class="btn btn-secondary">{{ t('admin.productConfig.previewHome') }}</router-link>
        <button type="button" class="btn btn-primary" data-testid="pc-estimate-save" :disabled="saving || (!automatic && !rows.length)" @click="save">
          {{ saving ? t('common.saving') : label('save') }}
        </button>
      </div>
    </template>
  </section>
</template>

<script setup lang="ts">
import { computed, onMounted, ref, watch } from 'vue'
import { useI18n } from 'vue-i18n'
import {
  getHomeEstimateHistory, getHomeEstimateModels, getHomeEstimateSettings, updateHomeEstimateSettings,
  type HomeEstimateHistory, type HomeEstimateSettings, type HomeModelEstimates
} from '@/api/homeProducts'
import ModelIcon from '@/components/common/ModelIcon.vue'
import Toggle from '@/components/common/Toggle.vue'
import { useAppStore } from '@/stores/app'
import { formatNumber } from '@/utils/format'
import HomeEstimateInput from './HomeEstimateInput.vue'

interface EstimateRow { model: string; tokens: string }
const { t } = useI18n()
const label = (key: string) => t('admin.productConfig.estimates.' + key)
const appStore = useAppStore()
const saved = ref<HomeEstimateSettings>()
const automatic = ref(true)
const loading = ref(true)
const saving = ref(false)
const submitted = ref(false)
const optionsLoading = ref(false)
const optionsFailed = ref(false)
const history = ref<HomeEstimateHistory>()
const models = ref<string[]>([])
const rows = ref<EstimateRow[]>([])
const modelOptions = computed(() => models.value.map(value => ({ label: value, value })))
const counts = computed(() => rows.value.map(row => parseTokens(row.tokens)))
const maxTokens = computed(() => Math.max(1, ...counts.value))
const invalid = computed(() => rows.value.length !== 5 || rows.value.some((row, i) => !row.model.trim() || !counts.value[i]))
const countFormatter = new Intl.NumberFormat('en-US')

// Shift the decimal point as text so a compact quantity always round-trips
// to an exact whole token count without floating-point multiplication.
const units: Record<string, number> = { '万': 4, '亿': 8, K: 3, M: 6, B: 9, T: 12 }
function parseTokens(text: string) {
  const match = /^(\d{1,3}(?:,\d{3})+|\d+)(?:\.(\d+))?\s*([万亿KMBT])?$/i.exec(text.trim())
  if (!match) return 0
  const places = units[match[3]?.toUpperCase()] ?? 0
  const fraction = (match[2] ?? '').replace(/0+$/, '')
  if (fraction.length > places) return 0
  const value = Number(match[1].replace(/,/g, '') + fraction.padEnd(places, '0'))
  return Number.isSafeInteger(value) && value > 0 ? value : 0
}

function setRows(source: HomeModelEstimates['models']) {
  rows.value = Array.from({ length: 5 }, (_, i) => ({
    model: source[i]?.model ?? '',
    tokens: source[i]?.estimated_tokens ? countFormatter.format(source[i].estimated_tokens) : ''
  }))
}

function changeModel(row: EstimateRow, model: string) {
  if (row.model.trim() !== model.trim()) row.tokens = ''
  row.model = model
}

function tokenOptions(model: string) {
  const values = history.value?.estimates[model.trim()]
  return history.value?.dates.map((date, i) => {
    const value = values?.[i]
    return {
      label: date + ' · ' + (value ? formatNumber(value) : t('home.estimates.insufficient')),
      value: value ? countFormatter.format(value) : '',
      disabled: !value || !Number.isSafeInteger(value)
    }
  }) ?? []
}

async function loadOptions() {
  if (optionsLoading.value) return
  optionsLoading.value = true
  const [catalog, usage] = await Promise.allSettled([getHomeEstimateModels(), getHomeEstimateHistory()])
  if (catalog.status === 'fulfilled') models.value = catalog.value
  if (usage.status === 'fulfilled') history.value = usage.value
  if (!rows.value.length) setRows(history.value?.automatic ?? [])
  optionsFailed.value = catalog.status === 'rejected' || usage.status === 'rejected'
  optionsLoading.value = false
}

watch(automatic, enabled => {
  submitted.value = false
  if (!enabled) void loadOptions()
})

async function load() {
  loading.value = true
  try {
    saved.value = await getHomeEstimateSettings()
    if (saved.value.models.length) setRows(saved.value.models)
    automatic.value = saved.value.automatic
  } catch {
    saved.value = undefined
  } finally {
    loading.value = false
  }
}

async function save() {
  if (!saved.value || saving.value) return
  submitted.value = true
  if (!automatic.value && invalid.value) return
  saving.value = true
  try {
    saved.value = await updateHomeEstimateSettings({
      automatic: automatic.value,
      models: automatic.value ? [] : rows.value.map((row, i) => ({ model: row.model.trim(), estimated_tokens: counts.value[i] }))
    })
    setRows(saved.value.models)
    submitted.value = false
    appStore.showSuccess(t('admin.productConfig.saved'))
  } catch {
    appStore.showError(label('saveFailed'))
  } finally {
    saving.value = false
  }
}

onMounted(load)
</script>

<style scoped>
.estimate-row {
  @apply grid-cols-[2.5rem_minmax(0,1fr)] gap-x-3 gap-y-2 sm:grid-cols-[2.5rem_minmax(0,1.25fr)_minmax(0,1fr)_minmax(0,0.75fr)] sm:gap-x-4;
}
</style>
