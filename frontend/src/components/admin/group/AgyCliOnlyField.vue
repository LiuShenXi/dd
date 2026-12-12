<template>
  <div class="border-t pt-4 dark:border-dark-700">
    <div class="flex items-center justify-between gap-4">
      <span class="text-sm font-medium text-gray-700 dark:text-gray-300">
        {{ t('admin.groups.agyCli.title') }}
      </span>
      <Toggle
        v-model="enabled"
        :aria-label="t('admin.groups.agyCli.title')"
        :aria-describedby="hintId"
      />
    </div>
    <p :id="hintId" class="input-hint">{{ t('admin.groups.agyCli.hint') }}</p>
  </div>
</template>

<script setup lang="ts">
import { useId } from 'vue'
import { useI18n } from 'vue-i18n'
import Toggle from '@/components/common/Toggle.vue'

const enabled = defineModel<boolean>({ required: true })
const { t } = useI18n()
const hintId = useId()
</script>
