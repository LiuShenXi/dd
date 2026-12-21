<template>
  <div class="min-w-0">
    <div class="flex flex-wrap items-center justify-between gap-2">
      <label class="input-label mb-0" :for="id">{{ t('admin.productConfig.documentTitle') }}</label>
      <router-link
        v-if="enabled" :to="`/plans/${productId}`" target="_blank" rel="noopener"
        class="inline-flex items-center gap-1 text-xs font-medium text-primary-700 hover:underline dark:text-primary-300"
      >
        {{ t('admin.productConfig.viewDocument') }}
        <Icon name="externalLink" size="xs" />
      </router-link>
    </div>
    <p :id="`${id}-hint`" class="input-hint">{{ t('admin.productConfig.documentHint') }}</p>
    <div class="mt-3 grid min-w-0 overflow-hidden rounded-xl border border-gray-200 lg:grid-cols-2 dark:border-dark-700">
      <div class="flex min-w-0 flex-col">
        <div class="flex min-h-10 flex-wrap items-center gap-0.5 border-b border-gray-200 bg-gray-50 px-2 py-1 dark:border-dark-700 dark:bg-dark-900">
          <button
            v-for="tool in tools" :key="tool" type="button"
            class="rounded-md px-2 py-1 text-xs font-medium text-gray-700 hover:bg-gray-200 dark:text-dark-200 dark:hover:bg-dark-700"
            @click="insert(tool)"
          >{{ t(`admin.productConfig.documentTools.${tool}`) }}</button>
        </div>
        <textarea
          :id="id" ref="editor" v-model="markdown" :aria-describedby="`${id}-hint`"
          class="min-h-56 w-full flex-1 resize-y bg-transparent p-4 font-mono text-sm leading-6 text-gray-900 focus:outline-none focus:ring-2 focus:ring-inset focus:ring-primary-500 dark:text-white"
          :placeholder="t('admin.productConfig.documentPlaceholder')" rows="11" maxlength="20000"
        ></textarea>
      </div>
      <div class="min-w-0 border-t border-gray-200 lg:border-l lg:border-t-0 dark:border-dark-700">
        <div class="flex min-h-10 items-center justify-between border-b border-gray-200 bg-gray-50 px-4 text-xs font-medium text-gray-600 dark:border-dark-700 dark:bg-dark-900 dark:text-dark-300">
          <span>{{ t('admin.productConfig.documentPreview') }}</span>
          <span class="tabular-nums">{{ markdown?.length ?? 0 }} / 20000</span>
        </div>
        <PlanRulesDocument
          v-if="markdown?.trim()" :markdown="markdown" class="max-h-80 p-4" @click.prevent
        />
        <p v-else class="p-4 text-sm text-gray-500 dark:text-dark-400">{{ t('home.products.docPending') }}</p>
      </div>
    </div>
  </div>
</template>

<script setup lang="ts">
import { nextTick, ref } from 'vue'
import { useI18n } from 'vue-i18n'
import Icon from '@/components/icons/Icon.vue'
import PlanRulesDocument from '@/components/home/PlanRulesDocument.vue'
import type { CarpoolProductId } from '@/constants/carpoolProducts'

defineProps<{ id: string; productId: CarpoolProductId; enabled: boolean }>()
const markdown = defineModel<string>()
const editor = ref<HTMLTextAreaElement>()
const { t } = useI18n()
const tools = ['heading', 'bold', 'list', 'table', 'link', 'image'] as const

async function insert(tool: typeof tools[number]) {
  const input = editor.value
  if (!input) return
  const { selectionStart: start, selectionEnd: end, value } = input
  const label = value.slice(start, end) || t(`admin.productConfig.documentTools.${tool}`)
  const snippet = {
    heading: `## ${label}`,
    bold: `**${label}**`,
    list: label.split('\n').map(line => `- ${line}`).join('\n'),
    table: `| ${label} | … |\n| --- | --- |\n| … | … |`,
    link: `[${label}](https://)`,
    image: `![${label}](https://)`
  }[tool]
  const block = tool === 'heading' || tool === 'list' || tool === 'table'
  const before = value.slice(0, start)
  const after = value.slice(end)
  const prefix = block && before && !before.endsWith('\n') ? '\n\n' : ''
  const suffix = block && after && !after.startsWith('\n') ? '\n\n' : ''
  const updated = before + prefix + snippet + suffix + after
  if (updated.length > input.maxLength) return
  markdown.value = updated
  await nextTick()
  input.focus()
  const target = tool === 'link' || tool === 'image' ? 'https://' : label.split('\n')[0]
  const cursor = start + prefix.length + snippet.lastIndexOf(target)
  input.setSelectionRange(cursor, cursor + target.length)
}
</script>
