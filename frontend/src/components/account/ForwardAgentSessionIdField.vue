<template>
  <div class="border-t border-gray-200 pt-4 dark:border-dark-600">
    <div class="flex items-center justify-between">
      <div>
        <label class="input-label mb-0">{{ t('admin.accounts.forwardAgentSessionId.title') }}</label>
        <p class="mt-1 text-xs text-gray-500 dark:text-gray-400">
          {{ t('admin.accounts.forwardAgentSessionId.hint') }}
        </p>
      </div>
      <button
        type="button"
        data-testid="forward-agent-session-id-toggle"
        :aria-label="t('admin.accounts.forwardAgentSessionId.title')"
        :aria-pressed="modelValue"
        @click="$emit('update:modelValue', !modelValue)"
        :class="[
          'relative inline-flex h-6 w-11 flex-shrink-0 cursor-pointer rounded-full border-2 border-transparent transition-colors duration-200 ease-in-out focus:outline-none focus:ring-2 focus:ring-primary-500 focus:ring-offset-2',
          modelValue ? 'bg-primary-600' : 'bg-gray-200 dark:bg-dark-600'
        ]"
      >
        <span
          :class="[
            'pointer-events-none inline-block h-5 w-5 transform rounded-full bg-white shadow ring-0 transition duration-200 ease-in-out',
            modelValue ? 'translate-x-5' : 'translate-x-0'
          ]"
        />
      </button>
    </div>

    <div v-if="modelValue" class="mt-3 space-y-3">
      <div class="rounded-lg bg-blue-50 p-3 dark:bg-blue-900/20">
        <p class="text-xs text-blue-700 dark:text-blue-400">
          <Icon name="exclamationCircle" size="sm" class="mr-1 inline" :stroke-width="2" />
          {{ t('admin.accounts.forwardAgentSessionId.info') }}
        </p>
      </div>
      <div v-if="conflict" class="rounded-lg bg-amber-50 p-3 dark:bg-amber-900/20">
        <p class="text-xs text-amber-700 dark:text-amber-400" data-testid="forward-agent-session-id-conflict">
          {{ t('admin.accounts.forwardAgentSessionId.conflictStaticSessionId') }}
        </p>
      </div>
    </div>
  </div>
</template>

<script setup lang="ts">
import { useI18n } from 'vue-i18n'
import Icon from '@/components/icons/Icon.vue'

defineProps<{
  modelValue: boolean
  /** 与启用中的静态 X-Session-ID 覆写冲突 */
  conflict?: boolean
}>()

defineEmits<{ (e: 'update:modelValue', value: boolean): void }>()

const { t } = useI18n()
</script>
