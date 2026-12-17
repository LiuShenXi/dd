<template>
  <BaseDialog
    :show="show"
    :title="t('admin.users.createUser')"
    width="normal"
    @close="$emit('close')"
  >
    <form id="create-user-form" @submit.prevent="submit" class="space-y-5">
      <div>
        <label class="input-label">{{ t('admin.users.email') }}</label>
        <input v-model="form.email" type="email" required class="input" :placeholder="t('admin.users.enterEmail')" />
      </div>
      <div>
        <label class="input-label">{{ t('admin.users.password') }}</label>
        <div class="flex gap-2">
          <div class="relative flex-1">
            <input v-model="form.password" type="text" required class="input pr-10" :placeholder="t('admin.users.enterPassword')" />
          </div>
          <button type="button" @click="generateRandomPassword" class="btn btn-secondary px-3">
            <Icon name="refresh" size="md" />
          </button>
        </div>
      </div>
      <div>
        <label class="input-label">{{ t('admin.users.username') }}</label>
        <input v-model="form.username" type="text" class="input" :placeholder="t('admin.users.enterUsername')" />
      </div>
      <div>
        <label class="input-label">{{ t('admin.users.form.roleLabel') }}</label>
        <select v-model="form.role" class="input">
          <option value="user">{{ t('admin.users.roles.user') }}</option>
          <option value="admin">{{ t('admin.users.roles.admin') }}</option>
        </select>
      </div>
      <div class="grid grid-cols-1 sm:grid-cols-2 gap-4">
        <div>
          <label class="input-label">{{ t('admin.users.columns.balance') }}</label>
          <input v-model="form.balance" type="number" step="any" class="input" />
        </div>
        <div>
          <label class="input-label">{{ t('concurrencyScopes.legacy') }}</label>
          <input v-model.number="form.concurrency" type="number" class="input" />
        </div>
      </div>
      <label class="block">
        <span class="input-label">{{ t('concurrencyScopes.editGeminiOverride') }}</span>
        <input v-model="geminiOverride" type="text" inputmode="numeric" class="input" data-testid="gemini-concurrency-input" />
        <span class="input-hint">{{ t('concurrencyScopes.createGeminiHint') }}</span>
      </label>
      <label class="block">
        <span class="input-label">{{ t('concurrencyScopes.editDualOverride') }}</span>
        <input v-model="dualOverride" type="text" inputmode="numeric" class="input" data-testid="dual-concurrency-input" />
        <span class="input-hint">{{ t('concurrencyScopes.createDualHint') }}</span>
      </label>
      <label class="block">
        <span class="input-label">{{ t('concurrencyScopes.editOverride') }}</span>
        <input v-model="claudeOverride" type="text" inputmode="numeric" class="input" data-testid="claude-concurrency-input" />
        <span class="input-hint">{{ t('concurrencyScopes.createHint') }}</span>
      </label>
      <div>
        <label class="input-label">{{ t('admin.users.form.rpmLimit') }}</label>
        <input
          v-model.number="form.rpm_limit"
          type="number"
          min="0"
          step="1"
          class="input"
          :placeholder="t('admin.users.form.rpmLimitPlaceholder')"
        />
        <p class="input-hint">{{ t('admin.users.form.rpmLimitHint') }}</p>
      </div>
    </form>
    <template #footer>
      <div class="flex justify-end gap-3">
        <button @click="$emit('close')" type="button" class="btn btn-secondary">{{ t('common.cancel') }}</button>
        <button type="submit" form="create-user-form" :disabled="mutationBusy" class="btn btn-primary">
          {{ mutationBusy ? t('admin.users.creating') : t('common.create') }}
        </button>
      </div>
    </template>
  </BaseDialog>

  <!-- 创建管理员账号时后端要求 step-up 2FA，弹出 TOTP 验证后自动重试 -->
  <TotpStepUpDialog :controller="stepUp" />
</template>

<script setup lang="ts">
import { reactive, ref, watch } from 'vue'
import { useI18n } from 'vue-i18n'; import { adminAPI } from '@/api/admin'
import { useAppStore } from '@/stores/app'
import BaseDialog from '@/components/common/BaseDialog.vue'
import Icon from '@/components/icons/Icon.vue'
import { useStepUp, isStepUpBlocked, isStepUpCancelled, stepUpBlockReason } from '@/composables/useStepUp'
import TotpStepUpDialog from '@/components/auth/TotpStepUpDialog.vue'
import { useAuthStore } from '@/stores/auth'
import { useQuotaRequestIdentity } from '@/composables/useQuotaRequestIdentity'
import { useQuotaMutationMutex } from '@/composables/useQuotaMutationMutex'

const props = defineProps<{ show: boolean }>()
const emit = defineEmits(['close', 'success']); const { t } = useI18n()
const appStore = useAppStore()
const auth = useAuthStore()
const claudeOverride = ref('')
const geminiOverride = ref('')
const dualOverride = ref('')

const form = reactive({ email: '', password: '', username: '', notes: '', role: 'user' as 'user' | 'admin', balance: '', concurrency: 1, rpm_limit: 0 })
const identity = useQuotaRequestIdentity(() => JSON.stringify([props.show, auth.user?.id, form, claudeOverride.value, geminiOverride.value, dualOverride.value]))
const mutex = useQuotaMutationMutex('admin-user-create', () => String(auth.user?.id))
const mutationBusy = mutex.busy

const stepUp = useStepUp()
const isValidPositiveInt = (raw: string) => /^[1-9]\d*$/.test(raw) && Number.isSafeInteger(Number(raw))
const submit = async () => {
  if (!props.show || mutationBusy.value) return
  if (claudeOverride.value !== '' && !isValidPositiveInt(claudeOverride.value)) { appStore.showError(t('concurrencyScopes.invalid')); return }
  if (geminiOverride.value !== '' && !isValidPositiveInt(geminiOverride.value)) { appStore.showError(t('concurrencyScopes.invalidGemini')); return }
  if (dualOverride.value !== '' && !isValidPositiveInt(dualOverride.value)) { appStore.showError(t('concurrencyScopes.invalidDual')); return }
  const current = identity.capture()
  const releaseMutation = mutex.acquire()
  if (!releaseMutation) return
  try {
    const { balance: rawBalance, ...rest } = { ...form }
    const balance = String(rawBalance).trim()
    const payload: typeof rest & {
      balance?: number
      claude_subscription_concurrency?: number
      gemini_carpool_concurrency?: number
      dual_carpool_concurrency?: number
    } = { ...rest }
    if (claudeOverride.value !== '') payload.claude_subscription_concurrency = Number(claudeOverride.value)
    if (geminiOverride.value !== '') payload.gemini_carpool_concurrency = Number(geminiOverride.value)
    if (dualOverride.value !== '') payload.dual_carpool_concurrency = Number(dualOverride.value)
    if (balance !== '') {
      payload.balance = Number(balance)
    }
    // 创建管理员属敏感操作：后端返回 STEP_UP_REQUIRED 时弹 TOTP 验证并重试
    await stepUp.run(() => { if (!current()) throw new Error('STALE_USER_CREATE'); return adminAPI.users.create(payload) })
    if (!current()) return
    appStore.showSuccess(t('admin.users.userCreated'))
    emit('success'); emit('close')
  } catch (e: any) {
    if (!current()) return
    if (isStepUpCancelled(e)) {
      // 用户主动取消二次验证：静默返回，表单保持打开。
    } else if (isStepUpBlocked(e)) {
      appStore.showError(
        stepUpBlockReason(e) === 'STEP_UP_ADMIN_API_KEY_FORBIDDEN'
          ? t('stepUp.adminApiKeyForbidden')
          : t('stepUp.notEnabled')
      )
    } else {
      appStore.showError(e?.message || t('admin.users.failedToCreate'))
    }
  } finally { releaseMutation() }
}

watch(() => props.show, (v) => {
  if (v) {
    Object.assign(form, { email: '', password: '', username: '', notes: '', role: 'user', balance: '', concurrency: 1, rpm_limit: 0 })
    claudeOverride.value = ''
    geminiOverride.value = ''
    dualOverride.value = ''
  }
})

const generateRandomPassword = () => {
  const chars = 'ABCDEFGHJKLMNPQRSTUVWXYZabcdefghjkmnpqrstuvwxyz23456789!@#$%^&*'
  let p = ''; for (let i = 0; i < 16; i++) p += chars.charAt(Math.floor(Math.random() * chars.length))
  form.password = p
}
</script>
