<template>
  <section class="card p-4 sm:p-6" aria-labelledby="pc-free-trial-title" data-testid="free-trial-config">
    <header class="flex items-start justify-between gap-3">
      <h2 id="pc-free-trial-title" class="text-lg font-semibold text-gray-900 dark:text-white">
        {{ t('admin.productConfig.freeTrialTitle') }}
      </h2>
      <div v-if="card" class="flex shrink-0 flex-col-reverse items-center gap-1.5 sm:flex-row sm:gap-3">
        <label for="pc-free-trial-enabled" class="cursor-pointer text-sm font-medium">
          {{ t('admin.productConfig.freeTrialEnabled') }}
        </label>
        <Toggle id="pc-free-trial-enabled" v-model="card.enabled" :disabled="saving" />
      </div>
    </header>
    <p v-if="loading" role="status" class="mt-3 text-sm">{{ t('common.loading') }}</p>
    <p v-else-if="!card" role="alert" class="mt-3 text-sm text-red-600">
      {{ t('admin.productConfig.freeTrialLoadFailed') }}
      <button type="button" class="ml-2 underline" @click="load">{{ t('common.refresh') }}</button>
    </p>
    <template v-else>
      <p class="mt-1 text-sm leading-relaxed text-gray-500 dark:text-dark-400">
        {{ t('admin.productConfig.freeTrialHint') }}
      </p>
      <fieldset :disabled="saving" class="mt-5 grid min-w-0 grid-cols-2 gap-4 sm:grid-cols-4">
        <div class="col-span-2">
          <label class="input-label" for="pc-free-trial-group">{{ t('admin.productConfig.freeTrialGroup') }}</label>
          <select id="pc-free-trial-group" v-model.number="card.group_id" class="input">
            <option :value="0">{{ t('admin.productConfig.selectGroup') }}</option>
            <option v-if="card.group_id && !selectedGroup" :value="card.group_id" disabled>
              #{{ card.group_id }} · {{ t('admin.productConfig.freeTrialMissingGroup') }}
            </option>
            <option v-for="group in candidates" :key="group.id" :value="group.id">
              #{{ group.id }} {{ group.name }}
            </option>
          </select>
        </div>
        <div>
          <label class="input-label" for="pc-free-trial-quota">{{ t('admin.productConfig.freeTrialQuota') }}</label>
          <input
            id="pc-free-trial-quota" v-model.number="card.quota_usd" type="number" inputmode="decimal"
            min="0.01" max="1000000" step="0.01" class="input"
          />
        </div>
        <div>
          <label class="input-label" for="pc-free-trial-days">{{ t('admin.productConfig.freeTrialDays') }}</label>
          <input
            id="pc-free-trial-days" v-model.number="card.validity_days" type="number" inputmode="numeric"
            min="1" :max="maxValidityDays" step="1" class="input"
          />
        </div>
      </fieldset>
      <p class="input-hint">
        {{ t('admin.productConfig.freeTrialGroupHint') }}
        <router-link to="/admin/groups" class="text-primary-700 underline dark:text-primary-300">
          {{ t('admin.productConfig.freeTrialManageGroups') }}
        </router-link>
      </p>
      <p v-if="limitExceeded" role="alert" class="mt-2 text-sm text-red-600 dark:text-red-400">
        {{ t('admin.productConfig.freeTrialLimitExceeded') }}
      </p>
      <div class="mt-5 flex justify-end border-t border-gray-100 pt-5 dark:border-dark-700">
        <button
          type="button" class="btn btn-primary" :disabled="saving || limitExceeded"
          data-testid="pc-free-trial-save" @click="save"
        >
          {{ saving ? t('common.saving') : t('admin.productConfig.saveFreeTrial') }}
        </button>
      </div>
    </template>
  </section>
</template>

<script setup lang="ts">
import { computed, onMounted, ref } from 'vue'
import { useI18n } from 'vue-i18n'
import { redeemAPI, type FreeTrialSettings } from '@/api/redeem'
import Toggle from '@/components/common/Toggle.vue'
import { useAppStore } from '@/stores/app'
import type { AdminGroup } from '@/types'
import { extractI18nErrorMessage } from '@/utils/apiError'

const props = defineProps<{ groups: AdminGroup[] }>()
const maxValidityDays = 36500
const { t } = useI18n()
const appStore = useAppStore()
const card = ref<FreeTrialSettings | null>(null)
const loading = ref(false)
const saving = ref(false)

const candidates = computed(() => props.groups.filter(group =>
  group.platform === 'openai' && group.status === 'active' &&
  group.subscription_type === 'subscription' && group.subscription_quota_mode === 'windows'
))
const selectedGroup = computed(() => candidates.value.find(group => group.id === card.value?.group_id))
const limitExceeded = computed(() => {
  const group = selectedGroup.value
  const settings = card.value
  if (!group || !settings?.enabled) return false
  return [group.daily_limit_usd, group.weekly_limit_usd, group.monthly_limit_usd].some(
    limit => limit != null && limit > 0 && limit < settings.quota_usd
  )
})

async function load() {
  loading.value = true
  try {
    card.value = await redeemAPI.getFreeTrialSettings()
  } catch {
    card.value = null
  } finally {
    loading.value = false
  }
}

async function save() {
  if (!card.value || saving.value || limitExceeded.value) return
  const { enabled, quota_usd: quota, validity_days: days } = card.value
  if (enabled && !selectedGroup.value) {
    appStore.showError(t('admin.productConfig.freeTrialSelectGroup'))
    return
  }
  if (!Number.isFinite(quota) || quota < 0.01 || quota > 1000000 || Number(quota.toFixed(2)) !== quota) {
    appStore.showError(t('admin.productConfig.errors.FREE_TRIAL_INVALID_QUOTA'))
    return
  }
  if (!Number.isInteger(days) || days < 1 || days > maxValidityDays) {
    appStore.showError(t('admin.productConfig.errors.FREE_TRIAL_INVALID_DAYS'))
    return
  }
  saving.value = true
  try {
    card.value = await redeemAPI.updateFreeTrialSettings({ ...card.value })
    appStore.showSuccess(t('admin.productConfig.saved'))
  } catch (err) {
    appStore.showError(extractI18nErrorMessage(err, t, 'admin.productConfig.errors', t('common.error')))
  } finally {
    saving.value = false
  }
}

onMounted(load)
</script>
