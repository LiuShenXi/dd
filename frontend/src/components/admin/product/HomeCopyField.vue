<template>
  <div class="min-w-0">
    <div class="mb-1.5 flex items-center justify-between gap-2">
      <label class="input-label mb-0" :for="id">{{ label }}</label>
      <button
        v-if="modelValue !== undefined"
        type="button"
        class="shrink-0 text-xs font-medium text-primary-700 hover:underline dark:text-primary-300"
        :aria-label="`${label} · ${t('admin.productConfig.resetCopy')}`"
        :data-testid="`${id}-reset`"
        @click="emit('update:modelValue', undefined)"
      >
        {{ t('admin.productConfig.resetCopy') }}
      </button>
    </div>
    <textarea v-if="multiline" :id="id" v-model="text" rows="6" class="input" :placeholder="placeholder"></textarea>
    <input v-else :id="id" v-model="text" type="text" maxlength="200" class="input" :placeholder="placeholder" />
  </div>
</template>

<script setup lang="ts">
import { computed } from 'vue'
import { useI18n } from 'vue-i18n'

const props = defineProps<{
  id: string
  label: string
  modelValue?: string
  defaultText: string
  multiline?: boolean
}>()
const emit = defineEmits<{ 'update:modelValue': [string | undefined] }>()
const { t } = useI18n()
const text = computed({
  get: () => props.modelValue ?? props.defaultText,
  set: (value: string) => emit('update:modelValue', value)
})
const placeholder = computed(() => t('admin.productConfig.hiddenCopy'))
</script>
