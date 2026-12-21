<template>
  <article class="markdown-body min-w-0 overflow-x-auto [overflow-wrap:anywhere] [&>:first-child]:mt-0 [&>:last-child]:mb-0">
    <pre v-if="html === null" class="whitespace-pre-wrap">{{ markdown }}</pre>
    <div v-else class="[&>:first-child]:mt-0 [&>:last-child]:mb-0" v-html="html"></div>
  </article>
</template>

<script setup lang="ts">
import { computed } from 'vue'
import DOMPurify from 'dompurify'
import { Marked } from 'marked'
import '@/styles/announcement-markdown.css'

const props = defineProps<{ markdown: string }>()
// Do not inherit global marked extensions from other pages or render raw HTML.
const parser = new Marked({
  gfm: true,
  breaks: true,
  renderer: {
    html: () => '',
    image: ({ href }) => /^(?:https:\/\/|\/(?![\/\\]))/i.test(href) ? false : ''
  }
})
const html = computed(() => {
  try {
    const rendered = parser.parse(props.markdown, { async: false })
    return DOMPurify.sanitize(rendered, {
      ALLOWED_TAGS: [
        'p', 'br', 'hr', 'h1', 'h2', 'h3', 'h4', 'h5', 'h6', 'strong', 'em', 'del', 'a', 'img',
        'ul', 'ol', 'li', 'blockquote', 'pre', 'code', 'table', 'thead', 'tbody', 'tr', 'th', 'td'
      ],
      ALLOWED_ATTR: ['href', 'src', 'alt', 'title', 'start'],
      ALLOW_DATA_ATTR: false,
      ALLOW_ARIA_ATTR: false
    })
  } catch {
    // A malformed document should remain readable as escaped text.
    return null
  }
})
</script>
