<template>
  <label class="proc-field" :class="{ edited: model !== undefined, invalid }">
    <span v-if="!compact">{{ label }}</span>
    <input :value="model" type="number" :min="min" :max="max" :step="whole ? 1 : 'any'"
      :aria-label="label" :aria-invalid="!!invalid" :data-testid="id"
      :placeholder="placeholder ?? (base == null ? '—' : String(Number(base.toFixed(4))))"
      :title="label + (hint ? ' · ' + hint : '')" @input="change" />
  </label>
</template>

<script setup lang="ts">
defineProps<{
  id: string
  label: string
  base?: number | null
  placeholder?: string
  hint?: string
  invalid?: boolean
  compact?: boolean
  min?: number
  max?: number
  whole?: boolean
}>()
const model = defineModel<number>()
function change(event: Event) {
  const el = event.target as HTMLInputElement
  model.value = el.value === '' && !el.validity.badInput ? undefined : el.valueAsNumber
}
</script>
