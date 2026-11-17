<template>
  <!-- 窄屏两列网格铺满宽度，sm 起恢复单行流式排布 -->
  <div class="grid w-full grid-cols-2 gap-3 sm:flex sm:w-auto sm:flex-wrap sm:items-center">
    <SearchInput
      :model-value="searchQuery"
      :placeholder="t('admin.accounts.searchAccounts')"
      class="col-span-2 sm:w-52"
      @update:model-value="$emit('update:searchQuery', $event)"
      @search="$emit('change')"
    />
    <Select :model-value="filters.platform" class="min-w-0 sm:w-40" :options="pOpts" @update:model-value="updatePlatform" @change="$emit('change')" />
    <Select :model-value="filters.type" class="min-w-0 sm:w-40" :options="tOpts" @update:model-value="updateType" @change="$emit('change')" />
    <div ref="statusFilterRef" class="relative min-w-0 sm:w-64" @keydown.esc.stop.prevent="closeStatusFilter">
      <button
        ref="statusTriggerRef"
        type="button"
        class="status-trigger"
        :aria-label="t('admin.accounts.columns.status')"
        :aria-expanded="showStatusFilter"
        :title="statusLabel"
        @click="showStatusFilter = !showStatusFilter"
      >
        <span class="flex-1 truncate text-left">{{ statusLabel }}</span>
        <Icon name="chevronDown" size="md" class="shrink-0 text-gray-400" />
      </button>
      <div v-if="showStatusFilter" class="status-dropdown" role="group" :aria-label="t('admin.accounts.columns.status')">
        <button type="button" class="status-option w-full" @click="updateStatus([])">
          <span class="flex-1 text-left">{{ t('admin.accounts.allStatus') }}</span>
          <Icon v-if="selectedStatuses.length === 0" name="check" size="sm" />
        </button>
        <label v-for="option in sOpts" :key="option.value" class="status-option cursor-pointer gap-2">
          <input
            type="checkbox"
            class="h-4 w-4 rounded border-gray-300 text-primary-600 focus:ring-primary-500"
            :value="option.value"
            :checked="selectedStatuses.includes(option.value)"
            @change="toggleStatus(option.value)"
          />
          <span>{{ option.label }}</span>
        </label>
      </div>
    </div>
    <Select :model-value="filters.privacy_mode" class="min-w-0 sm:w-48" :options="privacyOpts" @update:model-value="updatePrivacyMode" @change="$emit('change')" />
    <Select :model-value="filters.group" class="col-span-2 min-w-0 sm:w-40" :options="gOpts" @update:model-value="updateGroup" @change="$emit('change')" />
  </div>
</template>

<script setup lang="ts">
import { computed, ref } from 'vue'; import { useI18n } from 'vue-i18n'; import Select from '@/components/common/Select.vue'; import SearchInput from '@/components/common/SearchInput.vue'
import Icon from '@/components/icons/Icon.vue'
import type { AdminGroup } from '@/types'
import { CONCRETE_PLATFORM_OPTIONS } from '@/constants/platforms'
import { useDropdownDismiss } from '@/composables/useDropdownDismiss'
import { parseAccountStatusFilter } from '@/utils/accountStatusFilter'
const props = defineProps<{ searchQuery: string; filters: Record<string, any>; groups?: AdminGroup[] }>()
const emit = defineEmits(['update:searchQuery', 'update:filters', 'change']); const { t } = useI18n()
const updatePlatform = (value: string | number | boolean | null) => { emit('update:filters', { ...props.filters, platform: value }) }
const updateType = (value: string | number | boolean | null) => { emit('update:filters', { ...props.filters, type: value }) }
const statusFilterRef = ref<HTMLElement | null>(null)
const statusTriggerRef = ref<HTMLButtonElement | null>(null)
const showStatusFilter = ref(false)
const selectedStatuses = computed(() => parseAccountStatusFilter(props.filters.status || ''))
const statusLabel = computed(() => selectedStatuses.value.length === 0
  ? t('admin.accounts.allStatus')
  : sOpts.value.filter(option => selectedStatuses.value.includes(option.value)).map(option => option.label).join('、'))
const updateStatus = (statuses: string[]) => {
  emit('update:filters', { ...props.filters, status: statuses.join(',') })
  emit('change')
}
const toggleStatus = (status: string) => {
  const statuses = selectedStatuses.value
  updateStatus(statuses.includes(status) ? statuses.filter(value => value !== status) : [...statuses, status])
}
const closeStatusFilter = () => {
  showStatusFilter.value = false
  statusTriggerRef.value?.focus()
}
useDropdownDismiss({
  isOpen: showStatusFilter,
  close: () => { showStatusFilter.value = false },
  inside: () => [statusFilterRef.value]
})
const updatePrivacyMode = (value: string | number | boolean | null) => { emit('update:filters', { ...props.filters, privacy_mode: value }) }
const updateGroup = (value: string | number | boolean | null) => { emit('update:filters', { ...props.filters, group: value }) }
const pOpts = computed(() => [{ value: '', label: t('admin.accounts.allPlatforms') }, ...CONCRETE_PLATFORM_OPTIONS])
const tOpts = computed(() => [{ value: '', label: t('admin.accounts.allTypes') }, { value: 'oauth', label: t('admin.accounts.oauthType') }, { value: 'setup-token', label: t('admin.accounts.setupToken') }, { value: 'apikey', label: t('admin.accounts.apiKey') }, { value: 'bedrock', label: 'AWS Bedrock' }])
const sOpts = computed(() => [{ value: 'active', label: t('admin.accounts.status.active') }, { value: 'inactive', label: t('admin.accounts.status.inactive') }, { value: 'error', label: t('admin.accounts.status.error') }, { value: 'rate_limited', label: t('admin.accounts.status.rateLimited') }, { value: 'temp_unschedulable', label: t('admin.accounts.status.tempUnschedulable') }, { value: 'unschedulable', label: t('admin.accounts.status.unschedulable') }])
const privacyOpts = computed(() => [
  { value: '', label: t('admin.accounts.allPrivacyModes') },
  { value: '__unset__', label: t('admin.accounts.privacyUnset') },
  { value: 'training_off', label: 'Privacy' },
  { value: 'training_set_cf_blocked', label: 'CF' },
  { value: 'training_set_failed', label: 'Fail' }
])
const gOpts = computed(() => [
  { value: '', label: t('admin.accounts.allGroups') },
  { value: 'ungrouped', label: t('admin.accounts.ungroupedGroup') },
  ...(props.groups || []).map(g => ({ value: String(g.id), label: g.name }))
])
</script>

<style scoped>
.status-trigger {
  @apply flex w-full cursor-pointer items-center justify-between gap-2 rounded-xl border border-gray-200 bg-white px-4 py-2.5 text-sm text-gray-900 transition-all duration-200;
  @apply hover:border-gray-300 focus:border-primary-500 focus:outline-none focus:ring-2 focus:ring-primary-500/30;
  @apply dark:border-dark-600 dark:bg-dark-800 dark:text-gray-100 dark:hover:border-dark-500;
}
.status-dropdown {
  @apply absolute left-0 top-full z-50 mt-1 max-h-80 w-full min-w-56 overflow-y-auto rounded-xl border border-gray-200 bg-white py-1 shadow-lg;
  @apply dark:border-dark-700 dark:bg-dark-800;
}
.status-option {
  @apply flex items-center px-4 py-2.5 text-sm text-gray-700 hover:bg-gray-100;
  @apply dark:text-gray-200 dark:hover:bg-dark-700;
}
</style>
