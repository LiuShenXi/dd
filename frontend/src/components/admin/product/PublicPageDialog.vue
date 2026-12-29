<template>
  <BaseDialog :show="true" width="wide" :title="label('edit')" :show-close-button="!saving" @close="close">
    <fieldset :disabled="saving" class="min-w-0 space-y-4">
      <div class="flex flex-wrap items-center justify-between gap-2 text-sm text-gray-500 dark:text-dark-400">
        <span class="break-all">{{ page.path }} · {{ label(page.visible ? 'published' : 'private') }}</span>
        <router-link :to="page.path" target="_blank" rel="noopener" class="text-primary-700 hover:underline dark:text-primary-300">
          {{ label('previewSaved') }}
        </router-link>
      </div>
      <label class="block">
        <span class="input-label">{{ label('pageTitle') }}</span>
        <input v-model="draft.title" class="input" maxlength="200" required data-testid="page-title" />
      </label>
      <label class="block">
        <span class="input-label">{{ label('description') }}</span>
        <textarea v-model="draft.description" class="input min-h-16 max-h-96 [field-sizing:content]" rows="3" maxlength="1000" required />
      </label>

      <section
        v-for="(section, index) in draft.sections" :key="index"
        class="space-y-3 border-t border-gray-200 pt-4 dark:border-dark-700"
      >
        <div class="flex items-center justify-between">
          <h4 class="text-sm font-semibold">{{ t('admin.productConfig.pages.section', { n: index + 1 }) }}</h4>
          <button
            type="button" class="btn btn-sm text-red-600 dark:text-red-400"
            :disabled="draft.sections.length === 1 && needsSection"
            @click="draft.sections.splice(index, 1)"
          >
            {{ label('removeSection') }}
          </button>
        </div>
        <input v-model="section.heading" class="input" :aria-label="label('heading')" :placeholder="label('heading')" maxlength="200" required />
        <template v-for="field in fields" :key="field">
          <div v-for="(_, i) in section[field]" :key="i" class="flex items-start gap-2">
            <label class="flex min-w-0 flex-1 flex-col gap-1 sm:flex-row sm:items-baseline sm:gap-3">
              <span class="shrink-0 text-xs font-medium text-gray-600 dark:text-dark-300">{{ label(field) }} {{ i + 1 }}</span>
              <textarea v-model="section[field][i]" class="input min-h-16 max-h-96 [field-sizing:content]" :rows="field === 'paragraphs' ? 3 : 2" maxlength="5000" required />
            </label>
            <button
              type="button" class="btn btn-sm mt-5 text-gray-500 hover:text-red-600 sm:mt-1 dark:text-dark-400"
              :aria-label="t('common.delete') + ' ' + label(field) + ' ' + (i + 1)" @click="section[field].splice(i, 1)"
            >
              <Icon name="trash" size="sm" />
            </button>
          </div>
        </template>
        <div class="flex flex-wrap gap-2">
          <button
            v-for="field in fields" :key="field" type="button" class="btn btn-secondary btn-sm"
            :disabled="section[field].length >= 100" @click="section[field].push('')"
          >
            <Icon name="plus" size="xs" /> {{ label(field) }}
          </button>
        </div>
      </section>
      <button
        type="button" class="btn btn-secondary btn-sm" :disabled="draft.sections.length >= 40"
        @click="draft.sections.push({ heading: '', paragraphs: [''], steps: [] })"
      >
        <Icon name="plus" size="xs" /> {{ label('addSection') }}
      </button>
    </fieldset>

    <template #footer>
      <div class="w-full space-y-2">
        <p v-if="error || invalid" role="alert" class="text-sm text-red-600 dark:text-red-400">
          {{ invalid ? label('invalid') : error }}
        </p>
        <p v-else class="text-xs leading-relaxed text-gray-600 dark:text-dark-300">{{ label('saveHint') }}</p>
        <div class="flex flex-wrap items-center justify-end gap-2">
          <div class="mr-auto flex items-center gap-2">
            <Toggle id="pc-page-visible" v-model="visible" :disabled="saving" />
            <label for="pc-page-visible" class="cursor-pointer text-sm font-medium">{{ label('visible') }}</label>
          </div>
          <div class="flex gap-2">
            <button type="button" class="btn btn-secondary" :disabled="saving" @click="close">{{ t('common.cancel') }}</button>
            <button
              type="button" class="btn btn-primary" data-testid="pc-page-save"
              :disabled="saving || !dirty || invalid" @click="save"
            >
              {{ saving ? t('common.saving') : label(visible ? 'publish' : page.visible ? 'unpublish' : 'savePrivate') }}
            </button>
          </div>
        </div>
      </div>
    </template>
  </BaseDialog>
</template>

<script setup lang="ts">
import { computed, reactive, ref, watch } from 'vue'
import { useI18n } from 'vue-i18n'
import { savePublicPage, type ManagedPage } from '@/api/publicPages'
import BaseDialog from '@/components/common/BaseDialog.vue'
import Toggle from '@/components/common/Toggle.vue'
import Icon from '@/components/icons/Icon.vue'
import { extractI18nErrorMessage } from '@/utils/apiError'

const { page } = defineProps<{ page: ManagedPage }>()
const emit = defineEmits<{ close: []; saved: [pages: ManagedPage[]] }>()
const { t } = useI18n()
const label = (key: string) => t('admin.productConfig.pages.' + key)
const fields = ['paragraphs', 'steps'] as const
const saving = ref(false)
const error = ref('')
const visible = ref(page.visible)
const draft = reactive({
  title: page.title,
  description: page.description,
  sections: page.sections.map(({ heading, paragraphs, steps }) => ({
    heading, paragraphs: [...paragraphs], steps: [...(steps ?? [])]
  }))
})
const original = JSON.stringify(draft)
const dirty = computed(() => visible.value !== page.visible || JSON.stringify(draft) !== original)
const needsSection = page.kind !== 'pricing' && page.kind !== 'index'
const invalid = computed(() => {
  if (!draft.title.trim() || !draft.description.trim() || (needsSection && !draft.sections.length)) return true
  let length = draft.title.length + draft.description.length
  for (const section of draft.sections) {
    const lines = [...section.paragraphs, ...section.steps]
    if (!section.heading.trim() || !lines.length || lines.some(line => !line.trim())) return true
    length += section.heading.length + lines.reduce((sum, line) => sum + line.length, 0)
  }
  return length > 50000
})

// A previous publication decision only covers the exact text that was reviewed.
watch(draft, () => {
  visible.value = false
  error.value = ''
})

function close() {
  if (!saving.value && (!dirty.value || window.confirm(label('discard')))) emit('close')
}

async function save() {
  if (saving.value || !dirty.value || invalid.value) return
  saving.value = true
  error.value = ''
  try {
    const updated = await savePublicPage({ ...draft, path: page.path, visible: visible.value })
    emit('saved', updated)
  } catch (err) {
    error.value = extractI18nErrorMessage(err, t, 'admin.productConfig.errors', label('saveFailed'))
  } finally {
    saving.value = false
  }
}
</script>
