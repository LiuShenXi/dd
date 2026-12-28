<template>
  <section class="card p-4 sm:p-6" aria-labelledby="pc-invite-boost-title">
    <header class="flex items-start justify-between gap-3">
      <h2 id="pc-invite-boost-title" class="text-lg font-semibold text-gray-900 dark:text-white">
        {{ t('admin.productConfig.inviteBoost.title') }}
      </h2>
      <div v-if="settings" class="flex shrink-0 flex-col-reverse items-center gap-1.5 sm:flex-row sm:gap-3">
        <label for="pc-invite-boost-enabled" class="cursor-pointer text-sm font-medium">
          {{ t('admin.productConfig.inviteBoost.enabled') }}
        </label>
        <Toggle id="pc-invite-boost-enabled" v-model="settings.enabled" :disabled="saving" />
      </div>
    </header>
    <p v-if="loading" role="status" class="mt-3 text-sm">{{ t('common.loading') }}</p>
    <p v-else-if="!settings" role="alert" class="mt-3 text-sm text-red-600">
      {{ t('admin.productConfig.inviteBoost.loadFailed') }}
      <button type="button" class="ml-2 underline" @click="load">{{ t('common.refresh') }}</button>
    </p>
    <form v-else novalidate @submit.prevent="save">
      <p class="mt-1 text-sm leading-relaxed text-gray-500 dark:text-dark-400">
        {{ t('admin.productConfig.inviteBoost.hint') }}
      </p>
      <fieldset :disabled="saving" class="mt-5 grid min-w-0 items-end gap-4 sm:grid-cols-3">
        <div>
          <label class="input-label" for="pc-invite-boost-count">{{ t('admin.productConfig.inviteBoost.count') }}</label>
          <input
            id="pc-invite-boost-count" v-model.number="settings.card_count" type="number"
            inputmode="numeric" class="input" min="2" max="100" step="1"
          />
        </div>
        <div>
          <label class="input-label" for="pc-invite-boost-min">{{ t('admin.productConfig.inviteBoost.minimum') }}</label>
          <input
            id="pc-invite-boost-min" v-model.number="settings.min_amount_usd" type="number"
            inputmode="decimal" class="input" min="50" max="1000000" step="0.01"
          />
        </div>
        <div>
          <label class="input-label" for="pc-invite-boost-trial">{{ t('admin.productConfig.inviteBoost.trialAmount') }}</label>
          <input
            id="pc-invite-boost-trial" v-model.number="settings.trial_amount_usd" type="number"
            inputmode="decimal" class="input" min="0.01" max="1000000" step="0.01"
          />
        </div>
      </fieldset>
      <p class="input-hint">{{ t('admin.productConfig.inviteBoost.amountHint') }}</p>
      <div class="mt-5 flex justify-end border-t border-gray-100 pt-5 dark:border-dark-700">
        <button type="submit" class="btn btn-primary" :disabled="saving" data-testid="pc-invite-boost-save">
          {{ saving ? t('common.saving') : t('admin.productConfig.inviteBoost.save') }}
        </button>
      </div>
    </form>
  </section>
</template>

<script setup lang="ts">
import { onMounted, ref } from 'vue'
import { useI18n } from 'vue-i18n'
import { inviteBoostAPI, type InviteBoostSettings } from '@/api/inviteBoost'
import Toggle from '@/components/common/Toggle.vue'
import { useAppStore } from '@/stores/app'

const { t } = useI18n()
const appStore = useAppStore()
const settings = ref<InviteBoostSettings | null>(null)
const loading = ref(false)
const saving = ref(false)

async function load() {
  loading.value = true
  try {
    settings.value = await inviteBoostAPI.getSettings()
  } catch {
    settings.value = null
  } finally {
    loading.value = false
  }
}

function validAmount(amount: number, minimum: number) {
  return Number.isFinite(amount) && amount >= minimum && amount <= 1000000 && Number(amount.toFixed(2)) === amount
}

async function save() {
  if (!settings.value || saving.value) return
  const { card_count: count, min_amount_usd: amount, trial_amount_usd: trialAmount } = settings.value
  if (!Number.isInteger(count) || count < 2 || count > 100) {
    appStore.showError(t('admin.productConfig.inviteBoost.invalidCount'))
    return
  }
  if (!validAmount(amount, 50)) {
    appStore.showError(t('admin.productConfig.inviteBoost.invalidAmount'))
    return
  }
  if (!validAmount(trialAmount, 0.01)) {
    appStore.showError(t('admin.productConfig.inviteBoost.invalidTrialAmount'))
    return
  }
  saving.value = true
  try {
    settings.value = await inviteBoostAPI.updateSettings({ ...settings.value })
    if (appStore.cachedPublicSettings) appStore.cachedPublicSettings.invite_boost_enabled = settings.value.enabled
    appStore.showSuccess(t('admin.productConfig.saved'))
  } catch {
    appStore.showError(t('admin.productConfig.inviteBoost.saveFailed'))
  } finally {
    saving.value = false
  }
}

onMounted(load)
</script>
