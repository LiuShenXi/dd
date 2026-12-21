<template>
  <section class="card p-4 sm:p-6" aria-labelledby="pc-display-title">
    <h2 id="pc-display-title" class="text-lg font-semibold text-gray-900 dark:text-white">
      {{ t('admin.productConfig.displayTitle') }}
    </h2>
    <p class="mt-1 text-sm leading-relaxed text-gray-500 dark:text-dark-400">{{ t('admin.productConfig.displayHint') }}</p>
    <fieldset :disabled="saving" class="mt-5 min-w-0">
      <div class="mb-5 grid gap-4 sm:grid-cols-2">
        <HomeCopyField
          v-for="field in mainFields" :id="`pc-${field}`" :key="field"
          :label="label(field)" :default-text="defaults[field]" :model-value="display.copy?.[field]"
          @update:model-value="setPageText(field, $event)"
        />
        <HomeCopyField
          id="pc-contact" class="sm:col-span-2" :label="t('admin.productConfig.contact')"
          :default-text="defaults.contact" :model-value="display.hide_contact ? '' : display.contact || undefined"
          @update:model-value="setContact"
        />
      </div>

      <div v-for="card in cards" :key="card.id" class="relative border-t border-gray-100 dark:border-dark-700">
        <button
          type="button"
          class="absolute right-0 top-2 inline-flex items-center gap-1 rounded-md px-2 py-1.5 text-xs font-medium text-primary-700 hover:bg-primary-50 dark:text-primary-300 dark:hover:bg-primary-900/30"
          :aria-label="`${card.defaults.name} · ${t('admin.productConfig.editDocument')}`"
          :aria-controls="`pc-${card.id}-document`"
          @click="editDocument(card.id)"
        >
          <Icon name="edit" size="xs" />
          {{ t('admin.productConfig.editDocument') }}
        </button>
        <details class="group" :data-testid="`pc-${card.id}-editor`">
          <summary class="flex cursor-pointer list-none items-center gap-2 py-3.5 pr-32 text-sm font-semibold text-gray-900 dark:text-white">
            <Icon name="chevronRight" size="sm" class="shrink-0 transition-transform group-open:rotate-90" />
            {{ card.defaults.name }}
            <span class="ml-auto hidden text-xs font-normal text-gray-500 sm:inline dark:text-dark-400">
              {{ card.config.enabled ? t('admin.productConfig.cardCopy') : t('admin.productConfig.hiddenCard') }}
            </span>
          </summary>
          <div class="grid gap-4 pb-5 sm:grid-cols-2">
            <div class="flex items-center gap-5 sm:col-span-2">
              <ToggleSwitch
                :label="t('admin.productConfig.showOnHome')" :checked="card.config.enabled"
                @toggle="card.config.enabled = !card.config.enabled"
              />
              <div class="min-w-0 flex-1 sm:max-w-48">
                <label class="input-label" :for="`pc-${card.id}-status`">{{ t('admin.productConfig.status') }}</label>
                <select :id="`pc-${card.id}-status`" v-model="card.config.status" class="input">
                  <option v-for="status in statuses" :key="status" :value="status">
                    {{ t(`home.products.status.${status}`) }}
                  </option>
                </select>
              </div>
            </div>
            <HomeCopyField
              v-for="field in cardFields" :id="`pc-${card.id}-${field}`" :key="field"
              :label="label(field)" :default-text="card.defaults[field]" :model-value="card.config.copy?.[field]"
              @update:model-value="card.config.copy = { ...card.config.copy, [field]: $event }"
            />
            <div class="sm:col-span-2">
              <HomeCopyField
                :id="`pc-${card.id}-rules`" multiline :label="t('admin.productConfig.rules')"
                :default-text="card.rules" :model-value="card.config.hide_rules ? '' : card.config.rules.join('\n') || undefined"
                @update:model-value="setRules(card.config, $event)"
              />
              <p class="input-hint">{{ t('admin.productConfig.rulesHint') }}</p>
              <p class="input-hint">{{ card.variables }}</p>
            </div>
            <ProductRulesEditor
              :id="`pc-${card.id}-document`" v-model="card.config.rules_markdown"
              class="sm:col-span-2" :product-id="card.productId" :enabled="card.config.enabled"
            />
          </div>
        </details>
      </div>

      <details v-for="group in groups" :key="group.key" class="group border-t border-gray-100 dark:border-dark-700">
        <summary class="flex cursor-pointer list-none items-center gap-3 py-3.5 text-sm font-semibold text-gray-900 dark:text-white">
          <Icon name="chevronRight" size="sm" class="shrink-0 transition-transform group-open:rotate-90" />
          {{ t(`admin.productConfig.${group.key}`) }}
        </summary>
        <div class="grid gap-4 pb-5 sm:grid-cols-2">
          <HomeCopyField
            v-for="field in group.fields" :id="`pc-${field}`" :key="field"
            :label="label(field)" :default-text="defaults[field]" :model-value="display.copy?.[field]"
            @update:model-value="setPageText(field, $event)"
          />
        </div>
      </details>
    </fieldset>
    <div class="flex flex-wrap justify-end gap-2 border-t border-gray-100 pt-5 dark:border-dark-700">
      <router-link to="/home" target="_blank" class="btn btn-secondary">{{ t('admin.productConfig.previewHome') }}</router-link>
      <button type="button" class="btn btn-primary" :disabled="saving" data-testid="pc-display-save" @click="emit('save')">
        {{ saving ? t('common.saving') : t('admin.productConfig.saveDisplay') }}
      </button>
    </div>
  </section>
</template>

<script setup lang="ts">
import { computed } from 'vue'
import { useI18n } from 'vue-i18n'
import type { HomePageCopy, HomeProductCopy, HomeProductDisplay, HomeProductsSettings } from '@/api/homeProducts'
import { buildCarpoolProducts } from '@/constants/carpoolProducts'
import { useHomeCopyDefaults } from '@/composables/useHomeCopyDefaults'
import Icon from '@/components/icons/Icon.vue'
import ToggleSwitch from '@/components/payment/ToggleSwitch.vue'
import HomeCopyField from './HomeCopyField.vue'
import ProductRulesEditor from './ProductRulesEditor.vue'

defineProps<{ saving: boolean }>()
const display = defineModel<HomeProductsSettings>({ required: true })
const emit = defineEmits<{ save: [] }>()
const { t } = useI18n()
const defaults = useHomeCopyDefaults()
const statuses = ['available', 'pilot', 'soon', 'sold_out']
const mainFields = ['title', 'subtitle'] as const
const groups = [
  { key: 'tableCopy', fields: ['tier_seats', 'tier_price', 'tier_quota', 'price_tbd'] },
  { key: 'heroCopy', fields: ['hero_title', 'hero_subtitle', 'get_started', 'go_to_dashboard'] },
  { key: 'terminalCopy', fields: ['terminal_title', 'terminal_command', 'terminal_comment', 'terminal_status', 'terminal_response'] }
] as const
const cardFields = ['name', 'tagline', 'mark', 'status_label', 'price_unit', 'highlight', 'highlight_pending', 'view_rules'] as const
const label = (key: keyof HomePageCopy | keyof HomeProductCopy) => t(`admin.productConfig.fields.${key}`, { n: '{n}' })

// 使用与访客页面相同的默认规则和顺序，但显示可编辑的变量，避免保存后冻结套餐数值。
const products = buildCarpoolProducts(null)
const variables = { days: '{days}', cycle: '{cycle}', boosts: '{boosts}', percent: '{percent}', quota: '{quota}', rate: '{rate}' }
const cards = computed(() => products.map(({ id, i18nKey, ruleKeys }) => {
  const weekly = i18nKey === 'claudeWeekly'
  const config = weekly ? display.value.claude_weekly
    : i18nKey === 'dual' ? display.value.dual_carpool
    : i18nKey === 'gemini' ? display.value.gemini_carpool : display.value.gpt_carpool
  const prefix = `home.products.${i18nKey}`
  return {
    id: weekly ? 'claude' : i18nKey,
    productId: id,
    config,
    defaults: {
      name: t(`${prefix}.name`),
      tagline: t(`${prefix}.tagline`),
      mark: t(`${prefix}.mark`),
      status_label: t(`home.products.status.${config.status}`),
      price_unit: t(`${prefix}.priceUnit`),
      highlight: t(`${prefix}.highlight`, variables),
      highlight_pending: t(`${prefix}.highlightPending`),
      view_rules: t('home.products.viewRules')
    },
    rules: ruleKeys.map(key => t(`${prefix}.rules.${key}`, variables)).join('\n'),
    variables: t(weekly ? 'admin.productConfig.weeklyVariables' : 'admin.productConfig.poolVariables', variables)
  }
}))

function editDocument(id: string) {
  const editor = document.getElementById(`pc-${id}-document`)
  const panel = editor?.closest('details')
  if (!editor || !panel) return
  panel.open = true
  editor.focus({ preventScroll: true })
  editor.scrollIntoView?.({ block: 'center', behavior: 'instant' })
}

function setPageText(key: keyof HomePageCopy, value?: string) {
  display.value.copy = { ...display.value.copy, [key]: value }
}

function setContact(value?: string) {
  display.value.contact = value ?? ''
  display.value.hide_contact = value !== undefined && !value.trim()
}

function setRules(card: HomeProductDisplay, value?: string) {
  card.rules = value ? value.split('\n') : []
  card.hide_rules = value !== undefined && !value.trim()
}
</script>
