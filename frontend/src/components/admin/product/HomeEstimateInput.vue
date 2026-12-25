<template>
  <div class="relative min-w-0">
    <input
      :id="id" ref="input" v-model="text" type="text" role="combobox" autocomplete="off"
      spellcheck="false" autocapitalize="off" :disabled="disabled" :maxlength="maxlength"
      :placeholder="placeholder" :aria-label="label" :aria-invalid="invalid"
      :aria-autocomplete="filter ? 'list' : 'none'" :aria-expanded="expanded"
      :aria-controls="expanded ? `${id}-list` : undefined"
      :aria-activedescendant="expanded && active >= 0 ? `${id}-option-${active}` : undefined"
      class="input pr-10" :class="{ 'input-error': invalid }"
      @focus="open(); input?.select()" @click="open()" @blur="close" @keydown="onKeydown"
    />
    <button
      type="button" tabindex="-1" :disabled="disabled" :aria-label="label" :aria-expanded="expanded"
      aria-haspopup="listbox" class="absolute inset-y-0 right-0 px-3 text-gray-500 dark:text-dark-300"
      @mousedown.prevent @click="toggle"
    >
      <Icon name="chevronDown" size="sm" :class="{ 'rotate-180': expanded }" />
    </button>
    <ul
      v-if="expanded" :id="`${id}-list`" ref="list" role="listbox" :aria-label="label"
      class="absolute inset-x-0 z-30 max-h-[min(19rem,40dvh)] overflow-y-auto overscroll-contain rounded-xl border border-gray-200 bg-white p-1 text-sm shadow-lg dark:border-dark-600 dark:bg-dark-800"
      :class="above ? 'bottom-full mb-1' : 'top-full mt-1'" @mousedown.prevent
    >
      <li
        v-for="(option, index) in visible" :id="`${id}-option-${index}`" :key="index"
        role="option" :aria-disabled="!!option.disabled" :aria-selected="index === active" :title="option.value"
        class="rounded-lg px-3 py-2.5 [overflow-wrap:anywhere]"
        :class="[
          option.disabled ? 'cursor-not-allowed text-gray-400 dark:text-dark-500'
            : 'cursor-pointer text-gray-800 hover:bg-gray-100 dark:text-dark-100 dark:hover:bg-dark-700',
          index === active && 'bg-primary-50 dark:bg-primary-900/40'
        ]"
        @click="choose(index)"
      >{{ option.label }}</li>
    </ul>
  </div>
</template>

<script setup lang="ts">
import { computed, nextTick, ref, watch } from 'vue'
import Icon from '@/components/icons/Icon.vue'

const props = defineProps<{
  id: string
  label: string
  placeholder: string
  options: Array<{ label: string; value: string; disabled?: boolean }>
  filter?: boolean
  disabled?: boolean
  invalid?: boolean
  maxlength?: number
}>()
const model = defineModel<string>({ required: true })
const input = ref<HTMLInputElement>()
const list = ref<HTMLUListElement>()
const above = ref(false)
const active = ref(-1)
// A fresh focus shows every choice, even when the field is already filled.
const query = ref<string | null>(null)
const text = computed({
  get: () => model.value,
  set(value: string) {
    model.value = value
    open(value)
  }
})
const visible = computed(() => {
  const term = props.filter && query.value?.trim().toLowerCase()
  if (!term) return props.options
  return props.options.filter(item => item.label.toLowerCase().includes(term) || item.value.toLowerCase().includes(term))
})
const expanded = computed(() => !props.disabled && query.value !== null && visible.value.length > 0)
watch(() => props.disabled, close)

function open(value = '') {
  const rect = input.value?.getBoundingClientRect()
  if (rect) above.value = window.innerHeight - rect.bottom < Math.min(310, rect.top)
  query.value = value
  active.value = -1
}

function close() {
  query.value = null
  active.value = -1
}

function toggle() {
  if (expanded.value && !query.value) return close()
  input.value?.focus()
  open()
}

function choose(index: number) {
  const item = visible.value[index]
  if (!item || item.disabled) return
  model.value = item.value
  close()
}

function onKeydown(event: KeyboardEvent) {
  if (event.isComposing || event.keyCode === 229) return
  if (event.key === 'Tab' || event.key === 'Escape') return close()
  if (event.key === 'Enter') {
    if (expanded.value) event.preventDefault()
    if (active.value >= 0) choose(active.value)
    else close()
    return
  }
  if (event.key !== 'ArrowDown' && event.key !== 'ArrowUp') return
  event.preventDefault()
  if (query.value === null) open()
  const step = event.key === 'ArrowDown' ? 1 : -1
  const count = visible.value.length
  let index = active.value < 0 && step < 0 ? count : active.value
  for (let n = 0; n < count; n++) {
    index = (index + step + count) % count
    if (!visible.value[index].disabled) {
      active.value = index
      nextTick(() => list.value?.children[index]?.scrollIntoView?.({ block: 'nearest' }))
      break
    }
  }
}
</script>
