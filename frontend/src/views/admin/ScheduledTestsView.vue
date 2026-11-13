<template>
  <AppLayout>
    <div class="space-y-4">
      <!-- 页头 -->
      <div class="flex flex-wrap items-start justify-between gap-3">
        <div class="min-w-0">
          <h1 class="text-xl font-semibold text-gray-900 dark:text-white">
            {{ t('admin.scheduledTestCenter.title') }}
          </h1>
          <p class="mt-1 text-sm text-gray-500 dark:text-dark-400">
            {{ t('admin.scheduledTestCenter.description') }}
          </p>
        </div>
        <div class="flex flex-wrap items-center gap-2">
          <button
            type="button"
            class="btn btn-secondary"
            :disabled="loadingPlans"
            :title="t('common.refresh')"
            @click="reloadAll"
          >
            <Icon name="refresh" size="md" :class="loadingPlans ? 'animate-spin' : ''" />
          </button>
          <button type="button" class="btn btn-primary" @click="toggleCreateForm">
            <Icon name="plus" size="md" class="mr-1" />
            {{
              showCreateForm
                ? t('admin.scheduledTestCenter.hideCreateForm')
                : t('admin.scheduledTestCenter.createPlan')
            }}
          </button>
        </div>
      </div>

      <!-- 题目 Tab -->
      <div class="card px-4 py-3">
        <div v-if="loadingQuestions" class="text-sm text-gray-500 dark:text-dark-400">
          {{ t('common.loading') }}
        </div>
        <div
          v-else
          class="tabs inline-flex max-w-full flex-wrap"
          role="tablist"
          :aria-label="t('admin.scheduledTestCenter.tabsAria')"
        >
          <button
            type="button"
            role="tab"
            class="tab"
            :class="activeTab === 'all' ? 'tab-active' : ''"
            :aria-selected="activeTab === 'all'"
            @click="selectTab('all')"
          >
            {{ t('admin.scheduledTestCenter.tabs.all') }}
          </button>
          <button
            v-for="question in questions"
            :key="question.id"
            type="button"
            role="tab"
            class="tab"
            :class="activeTab === String(question.id) ? 'tab-active' : ''"
            :aria-selected="activeTab === String(question.id)"
            :title="question.title"
            @click="selectTab(String(question.id))"
          >
            <span class="max-w-[14rem] truncate">{{ question.title }}</span>
          </button>
        </div>
        <p v-if="questionError" class="mt-2 text-sm text-red-600 dark:text-red-400">
          {{ questionError }}
        </p>
      </div>

      <!-- 新建计划表单 -->
      <div v-if="showCreateForm" class="card space-y-4 p-4">
        <div class="flex flex-wrap items-center justify-between gap-2">
          <div class="text-sm font-medium text-gray-700 dark:text-gray-300">
            {{ t('admin.scheduledTestCenter.createPlan') }}
          </div>
          <p class="text-xs text-gray-500 dark:text-dark-400">
            {{ activeQuestion ? activeQuestion.title : t('admin.scheduledTestCenter.selectQuestionFirst') }}
          </p>
        </div>

        <div class="grid grid-cols-1 gap-4 lg:grid-cols-2">
          <!-- 账号多选 -->
          <div class="rounded-xl border border-gray-200 dark:border-dark-600">
            <div class="flex items-center justify-between border-b border-gray-100 px-3 py-2 dark:border-dark-700">
              <span class="text-sm font-medium text-gray-700 dark:text-gray-300">
                {{ t('admin.scheduledTestCenter.accounts') }}
              </span>
              <span class="text-xs text-gray-500 dark:text-dark-400">
                {{ t('admin.scheduledTestCenter.selectedCount', { count: selectedAccountIds.length }) }}
              </span>
            </div>
            <div class="px-3 py-2">
              <input
                v-model="accountSearch"
                type="text"
                class="input input-sm"
                :placeholder="t('admin.scheduledTestCenter.accountSearch')"
              />
            </div>
            <div class="max-h-48 overflow-y-auto px-3 pb-2">
              <div v-if="loadingAccounts" class="py-2 text-xs text-gray-500 dark:text-dark-400">
                {{ t('common.loading') }}
              </div>
              <div v-else-if="accountError" class="py-2 text-xs text-orange-600 dark:text-orange-400">
                {{ accountError }}
              </div>
              <template v-else>
                <label
                  v-for="account in filteredAccounts"
                  :key="account.id"
                  class="flex cursor-pointer items-center gap-2 py-1 text-sm text-gray-700 dark:text-gray-300"
                >
                  <input
                    type="checkbox"
                    :checked="selectedAccountIds.includes(account.id)"
                    :data-testid="`account-checkbox-${account.id}`"
                    @change="toggleAccount(account.id)"
                  />
                  <span class="truncate">{{ account.name }}</span>
                  <span class="text-xs text-gray-400 dark:text-dark-500">{{ account.platform }}</span>
                </label>
                <p
                  v-if="filteredAccounts.length === 0"
                  class="py-2 text-xs text-gray-500 dark:text-dark-400"
                >
                  {{ t('admin.scheduledTestCenter.accountsEmpty') }}
                </p>
              </template>
            </div>
          </div>

          <!-- 模型多选 -->
          <div class="rounded-xl border border-gray-200 dark:border-dark-600">
            <div class="flex items-center justify-between border-b border-gray-100 px-3 py-2 dark:border-dark-700">
              <span class="text-sm font-medium text-gray-700 dark:text-gray-300">
                {{ t('admin.scheduledTestCenter.models') }}
              </span>
              <span class="text-xs text-gray-500 dark:text-dark-400">
                {{ t('admin.scheduledTestCenter.selectedCount', { count: selectedModelIds.length }) }}
              </span>
            </div>
            <div class="max-h-56 overflow-y-auto px-3 py-2">
              <p v-if="selectedAccountIds.length === 0" class="text-xs text-gray-500 dark:text-dark-400">
                {{ t('admin.scheduledTestCenter.selectAccountFirst') }}
              </p>
              <div v-else-if="loadingModelsFor.length > 0" class="text-xs text-gray-500 dark:text-dark-400">
                {{ t('admin.scheduledTestCenter.modelsLoading') }}
              </div>
              <template v-else>
                <p v-for="(message, index) in selectedModelErrors" :key="index" class="text-xs text-orange-600 dark:text-orange-400">
                  {{ message }}
                </p>
                <label
                  v-for="candidate in modelCandidates"
                  :key="candidate.id"
                  class="flex cursor-pointer items-center gap-2 py-1 text-sm text-gray-700 dark:text-gray-300"
                >
                  <input
                    type="checkbox"
                    :checked="selectedModelIds.includes(candidate.id)"
                    :data-testid="`model-checkbox-${candidate.id}`"
                    @change="toggleModel(candidate.id)"
                  />
                  <span class="truncate">{{ candidate.displayName }}</span>
                  <span
                    v-if="!candidate.availableOnAll"
                    class="shrink-0 rounded-full bg-amber-100 px-1.5 py-0.5 text-[10px] text-amber-700 dark:bg-amber-500/20 dark:text-amber-300"
                  >
                    {{ t('admin.scheduledTestCenter.modelPartial') }}
                  </span>
                </label>
                <p v-if="modelCandidates.length === 0" class="text-xs text-gray-500 dark:text-dark-400">
                  {{
                    requireImageModel
                      ? t('admin.scheduledTestCenter.noImageModel')
                      : t('admin.scheduledTestCenter.modelsEmpty')
                  }}
                </p>
              </template>
            </div>
          </div>

          <!-- 思考强度 -->
          <div>
            <label class="input-label" for="scheduled-test-reasoning">
              {{ t('admin.accounts.reasoningEffortLabel') }}
            </label>
            <Select
              id="scheduled-test-reasoning"
              v-model="reasoningEffort"
              :options="reasoningEffortOptions"
            />
            <p class="input-hint" data-testid="reasoning-effort-hint">
              {{ t('admin.scheduledTestCenter.reasoningEffortHint') }}
            </p>
          </div>

          <!-- 频率 -->
          <div class="space-y-2">
            <label class="input-label" for="scheduled-test-cron-custom">
              {{ t('admin.scheduledTestCenter.frequency.title') }}
            </label>
            <div class="flex flex-wrap items-center gap-2">
              <label
                v-for="preset in cronPresets"
                :key="preset.value"
                class="inline-flex cursor-pointer items-center gap-1 rounded-lg border px-2 py-1 text-xs"
                :class="
                  cronMode === 'preset' && cronPreset === preset.value
                    ? 'border-primary-400 bg-primary-50 text-primary-700 dark:border-primary-500 dark:bg-primary-900/30 dark:text-primary-300'
                    : 'border-gray-200 text-gray-600 dark:border-dark-600 dark:text-gray-300'
                "
              >
                <input
                  type="radio"
                  name="scheduled-test-cron-preset"
                  class="hidden"
                  :checked="cronMode === 'preset' && cronPreset === preset.value"
                  @change="selectCronPreset(preset.value)"
                />
                {{ t(preset.labelKey) }}
              </label>
              <label
                class="inline-flex cursor-pointer items-center gap-1 rounded-lg border px-2 py-1 text-xs"
                :class="
                  cronMode === 'custom'
                    ? 'border-primary-400 bg-primary-50 text-primary-700 dark:border-primary-500 dark:bg-primary-900/30 dark:text-primary-300'
                    : 'border-gray-200 text-gray-600 dark:border-dark-600 dark:text-gray-300'
                "
              >
                <input
                  type="radio"
                  name="scheduled-test-cron-preset"
                  class="hidden"
                  :checked="cronMode === 'custom'"
                  @change="selectCronCustom"
                />
                {{ t('admin.scheduledTestCenter.frequency.custom') }}
              </label>
            </div>
            <input
              v-if="cronMode === 'custom'"
              id="scheduled-test-cron-custom"
              v-model="cronCustom"
              type="text"
              class="input font-mono"
              placeholder="*/30 * * * *"
            />
            <p class="input-hint">{{ t('admin.scheduledTestCenter.frequency.serverTimezone') }}</p>
            <p v-if="cronMode === 'custom' && cronCustom && !cronValid" class="text-xs text-red-600 dark:text-red-400">
              {{ t('admin.scheduledTestCenter.frequency.invalid') }}
            </p>
          </div>
        </div>

        <p v-if="formError" class="rounded-lg bg-red-50 px-3 py-2 text-sm text-red-700 dark:bg-red-950/30 dark:text-red-300">
          {{ formError }}
        </p>

        <!-- 部分成功 / 失败明细 -->
        <div
          v-if="createReport"
          class="rounded-lg border px-3 py-2 text-sm"
          :class="
            createReport.failures.length > 0
              ? 'border-amber-200 bg-amber-50 text-amber-800 dark:border-amber-900/60 dark:bg-amber-950/20 dark:text-amber-300'
              : 'border-emerald-200 bg-emerald-50 text-emerald-800 dark:border-emerald-900/60 dark:bg-emerald-950/20 dark:text-emerald-300'
          "
        >
          <p>
            {{
              t('admin.scheduledTestCenter.createReport', {
                success: createReport.success,
                failed: createReport.failures.length,
                skipped: createReport.skipped.length
              })
            }}
          </p>
          <ul v-if="createReport.failures.length > 0" class="mt-1 list-inside list-disc text-xs">
            <li v-for="failure in createReport.failures" :key="failure.label">
              {{ failure.label }}：{{ failure.reason }}
            </li>
          </ul>
          <ul v-if="createReport.skipped.length > 0" class="mt-1 list-inside list-disc text-xs">
            <li v-for="item in createReport.skipped" :key="`${item.accountId}-${item.modelId}`">
              {{ item.accountName }} · {{ item.modelId }}：
              {{
                item.reason === 'image_model_required'
                  ? t('admin.scheduledTestCenter.skipImageModel')
                  : t('admin.scheduledTestCenter.skipModelUnavailable')
              }}
            </li>
          </ul>
        </div>

        <div class="flex flex-wrap items-center justify-end gap-2">
          <span v-if="creating" class="text-xs text-gray-500 dark:text-dark-400">
            {{ t('admin.scheduledTestCenter.createProgress', { done: createProgress, total: createTotal }) }}
          </span>
          <button type="button" class="btn btn-secondary" :disabled="creating" @click="resetCreateForm">
            {{ t('common.cancel') }}
          </button>
          <button type="button" class="btn btn-primary" :disabled="creating" @click="handleCreate">
            {{ creating ? t('common.submitting') : t('admin.scheduledTestCenter.submit') }}
          </button>
        </div>
      </div>

      <!-- 计划与结果 -->
      <div v-if="planError" class="flex flex-wrap items-center justify-between gap-3 rounded-lg border border-red-200 bg-red-50 px-4 py-3 text-sm text-red-700 dark:border-red-900/60 dark:bg-red-950/30 dark:text-red-300">
        <span>{{ planError }}</span>
        <button type="button" class="btn btn-secondary btn-sm" @click="reloadAll">
          {{ t('admin.scheduledTestCenter.retry') }}
        </button>
      </div>

      <div v-else-if="loadingPlans" class="card flex items-center justify-center py-10">
        <Icon name="refresh" size="md" class="animate-spin text-gray-400" />
        <span class="ml-2 text-sm text-gray-500 dark:text-dark-400">{{ t('common.loading') }}</span>
      </div>

      <div v-else-if="rows.length === 0" class="card px-4 py-10 text-center">
        <Icon name="clock" size="lg" class="mx-auto mb-2 text-gray-400" />
        <p class="text-sm text-gray-500 dark:text-dark-400">
          {{ t('admin.scheduledTestCenter.noPlans') }}
        </p>
        <p class="mt-1 text-xs text-gray-400 dark:text-dark-500">
          {{ t('admin.scheduledTestCenter.noPlansHint') }}
        </p>
      </div>

      <div v-else class="space-y-4">
        <section
          v-for="row in rows"
          :key="row.accountId"
          class="card min-w-0 p-4"
          :data-testid="`account-row-${row.accountId}`"
        >
          <!-- 行头：账号 + 模型过滤 + 刷新 -->
          <div class="flex flex-wrap items-start justify-between gap-2">
            <div class="min-w-0">
              <div class="truncate text-sm font-medium text-gray-900 dark:text-white">
                {{ row.accountName }}
              </div>
              <div class="mt-0.5 text-xs text-gray-500 dark:text-dark-400">
                {{ t('admin.scheduledTestCenter.rowSummary', { plans: row.plans.length, results: row.entries.length }) }}
              </div>
            </div>
            <div class="flex flex-wrap items-center gap-2">
              <span class="text-xs text-gray-500 dark:text-dark-400">
                {{ t('admin.scheduledTestCenter.rowModelFilter') }}
              </span>
              <button
                v-for="modelId in row.modelIds"
                :key="modelId"
                type="button"
                class="rounded-full border px-2 py-0.5 text-xs"
                :class="
                  isRowModelSelected(row.accountId, modelId)
                    ? 'border-primary-400 bg-primary-50 text-primary-700 dark:border-primary-500 dark:bg-primary-900/30 dark:text-primary-300'
                    : 'border-gray-200 text-gray-600 dark:border-dark-600 dark:text-gray-300'
                "
                :data-testid="`row-model-${row.accountId}-${modelId}`"
                @click="toggleRowModel(row.accountId, modelId)"
              >
                {{ modelDisplayNames[modelId] || modelId }}
              </button>
              <button
                type="button"
                class="btn btn-secondary btn-sm"
                :title="t('admin.scheduledTestCenter.refreshRow')"
                @click="refreshRow(row)"
              >
                <Icon
                  name="refresh"
                  size="sm"
                  :class="rowLoading(row) ? 'animate-spin' : ''"
                />
              </button>
            </div>
          </div>

          <!-- 结果卡片横向滚动 -->
          <div class="mt-3 min-w-0 overflow-x-auto pb-1">
            <div class="flex w-max items-start gap-3">
              <div
                v-for="entry in visibleEntries(row)"
                :key="entry.view.id"
                class="shrink-0"
                :data-testid="`result-${entry.view.id}`"
              >
                <ScheduledTestResultCard :result="entry.view" @inspect="openDetail" />
                <button
                  v-if="activeQuestion?.type === 'file'"
                  type="button"
                  class="btn btn-secondary btn-sm mt-1 w-[280px]"
                  @click="downloadArtifact(entry.view)"
                >
                  <Icon name="download" size="sm" class="mr-1" />
                  {{ t('admin.scheduledTestCenter.downloadFile') }}
                </button>
              </div>
              <p
                v-if="row.entries.length === 0 && !rowLoading(row)"
                class="py-6 text-sm text-gray-500 dark:text-dark-400"
              >
                {{ t('admin.scheduledTestCenter.noResults') }}
              </p>
              <p v-else-if="visibleEntries(row).length === 0" class="py-6 text-sm text-gray-500 dark:text-dark-400">
                {{ t('admin.scheduledTestCenter.noResultForFilter') }}
              </p>
              <p v-if="rowLoading(row)" class="py-6 text-sm text-gray-500 dark:text-dark-400">
                {{ t('admin.scheduledTestCenter.resultsLoading') }}
              </p>
            </div>
          </div>

          <!-- 行内计划管理 -->
          <div class="mt-3 flex flex-wrap items-center gap-2 border-t border-gray-100 pt-3 dark:border-dark-700">
            <div
              v-for="plan in row.plans"
              :key="plan.id"
              class="flex flex-wrap items-center gap-2 rounded-lg border border-gray-200 px-2 py-1 text-xs dark:border-dark-600"
            >
              <span class="font-medium text-gray-700 dark:text-gray-300">{{ plan.model_id }}</span>
              <span v-if="plan.reasoning_effort" class="text-gray-500 dark:text-dark-400">
                {{ plan.reasoning_effort }}
              </span>
              <span class="font-mono text-gray-500 dark:text-dark-400">{{ plan.cron_expression }}</span>
              <span v-if="plan.last_run_at" class="text-gray-400 dark:text-dark-500">
                {{ formatDateTime(plan.last_run_at) }}
              </span>
              <Toggle
                :model-value="plan.enabled"
                :disabled="updatingPlanIds.includes(plan.id)"
                @update:model-value="(value: boolean) => togglePlanEnabled(plan, value)"
              />
              <button
                type="button"
                class="rounded p-1 text-gray-400 transition-colors hover:bg-red-50 hover:text-red-500 dark:hover:bg-red-900/20"
                :title="t('admin.scheduledTestCenter.deletePlan')"
                @click="confirmDeletePlan(plan)"
              >
                <Icon name="trash" size="sm" />
              </button>
            </div>
            <p v-if="rowResultError(row)" class="text-xs text-orange-600 dark:text-orange-400">
              {{ rowResultError(row) }}
            </p>
          </div>
        </section>
      </div>
    </div>

    <ConfirmDialog
      :show="showDeleteConfirm"
      :title="t('admin.scheduledTestCenter.deletePlan')"
      :message="t('admin.scheduledTestCenter.deleteConfirm')"
      :confirm-text="t('common.delete')"
      :cancel-text="t('common.cancel')"
      danger
      @confirm="handleDeletePlan"
      @cancel="cancelDeletePlan"
    />

    <ScheduledTestResultDetailDialog
      :show="detailVisible"
      :result="detailResult"
      @close="closeDetail"
    />
  </AppLayout>
</template>

<script setup lang="ts">
import { computed, onBeforeUnmount, onMounted, reactive, ref, watch } from 'vue'
import { useI18n } from 'vue-i18n'

import AppLayout from '@/components/layout/AppLayout.vue'
import ConfirmDialog from '@/components/common/ConfirmDialog.vue'
import Select from '@/components/common/Select.vue'
import Toggle from '@/components/common/Toggle.vue'
import Icon from '@/components/icons/Icon.vue'
import { ScheduledTestResultCard, ScheduledTestResultDetailDialog } from '@/views/admin/scheduledTests/resultComponents'
import type { ScheduledResultView } from '@/views/admin/scheduledTests/resultComponents'

import { adminAPI } from '@/api/admin'
import type { TestQuestion } from '@/api/admin/testQuestions'
import { useAppStore } from '@/stores/app'
import { formatDateTime } from '@/utils/format'
import { buildTestArtifact, downloadTestArtifact, revokeTestArtifact } from '@/utils/testArtifact'
import { accountTestReasoningEffortOptions } from '@/components/admin/account/accountTestReasoningEffort'
import {
  SCHEDULED_TEST_CRON_PRESETS,
  buildAccountRows,
  buildPlanCombinations,
  filterEntriesByModels,
  isImageCapableModel,
  isValidCronExpression
} from '@/utils/scheduledTestPlanning'
import type {
  ScheduledAccountRow,
  ScheduledResultViewModel,
  SkippedCombination
} from '@/utils/scheduledTestPlanning'
import type {
  AccountListItem,
  ScheduledTestPlan,
  ScheduledTestResult
} from '@/types'

const { t } = useI18n()
const appStore = useAppStore()

// 每个计划最多拉取的结果条数：结果页只做近期展示，避免一次性拉全量历史。
const RESULT_LIMIT = 20
// 结果请求与建计划请求的并发上限，避免选中大量账号模型时打爆后端。
const RESULT_CONCURRENCY = 4
const CREATE_CONCURRENCY = 3
// 账号下拉只用于选择，使用 lite 列表并限制单页条数。
const ACCOUNT_PAGE_SIZE = 500
const DEFAULT_MAX_RESULTS = 100

// ---------- 题目 Tab ----------
const questions = ref<TestQuestion[]>([])
const loadingQuestions = ref(false)
const questionError = ref('')
const activeTab = ref('all')

const activeQuestionId = computed<number | null>(() =>
  activeTab.value === 'all' ? null : Number(activeTab.value)
)
const activeQuestion = computed(
  () => questions.value.find((question) => question.id === activeQuestionId.value) ?? null
)
const requireImageModel = computed(() => activeQuestion.value?.type === 'image')

// ---------- 账号与模型 ----------
const accounts = ref<AccountListItem[]>([])
const loadingAccounts = ref(false)
const accountError = ref('')
const accountSearch = ref('')
const selectedAccountIds = ref<number[]>([])

const modelsByAccount = reactive<Record<number, string[]>>({})
const modelDisplayNames = reactive<Record<string, string>>({})
const modelErrors = reactive<Record<number, string>>({})
const loadingModelsFor = ref<number[]>([])
const selectedModelIds = ref<string[]>([])

// ---------- 思考强度与频率 ----------
const reasoningEffort = ref('')
const reasoningEffortOptions = computed(() => [
  { value: '', label: t('admin.accounts.reasoningEffortDefault') },
  ...accountTestReasoningEffortOptions().map((value) => ({ value, label: value }))
])
const cronPresets = SCHEDULED_TEST_CRON_PRESETS
const cronMode = ref<'preset' | 'custom'>('preset')
const cronPreset = ref(SCHEDULED_TEST_CRON_PRESETS[0].value)
const cronCustom = ref('')
const cronExpression = computed(() =>
  cronMode.value === 'preset' ? cronPreset.value : cronCustom.value.trim()
)
const cronValid = computed(() => isValidCronExpression(cronExpression.value))

// ---------- 新建表单状态 ----------
const showCreateForm = ref(false)
const formError = ref('')
const creating = ref(false)
const createProgress = ref(0)
const createTotal = ref(0)
const createReport = ref<{
  success: number
  failures: Array<{ label: string; reason: string }>
  skipped: SkippedCombination[]
} | null>(null)

// ---------- 计划与结果 ----------
const plans = ref<ScheduledTestPlan[]>([])
const loadingPlans = ref(false)
const planError = ref('')
const resultsByPlanId = reactive<Record<number, ScheduledTestResult[]>>({})
const resultErrors = reactive<Record<number, string>>({})
const loadingResultsFor = ref<number[]>([])
const rowModelFilters = reactive<Record<number, string[]>>({})

// ---------- 详情弹框 ----------
const detailVisible = ref(false)
const detailResult = ref<ScheduledResultView | null>(null)

// ---------- 计划操作 ----------
const showDeleteConfirm = ref(false)
const deletingPlan = ref<ScheduledTestPlan | null>(null)
const updatingPlanIds = ref<number[]>([])

// 请求序号：切换题目/刷新/卸载时递增，旧请求返回后直接丢弃，避免覆盖新数据。
let loadSeq = 0

const filteredAccounts = computed(() => {
  const keyword = accountSearch.value.trim().toLowerCase()
  if (!keyword) return accounts.value
  return accounts.value.filter((account) =>
    `${account.name} ${account.platform}`.toLowerCase().includes(keyword)
  )
})

function accountPlatform(accountId: number): string | undefined {
  return accounts.value.find((account) => account.id === accountId)?.platform
}

/** 候选模型：所选账号可用模型的并集；图片题只保留具备图片生成能力的模型。 */
const modelCandidates = computed(() => {
  const ids = selectedAccountIds.value
  const union = new Set<string>()
  for (const id of ids) {
    for (const modelId of modelsByAccount[id] ?? []) union.add(modelId)
  }
  const candidates: Array<{
    id: string
    displayName: string
    availableOnAll: boolean
  }> = []
  for (const modelId of [...union].sort()) {
    const owners = ids.filter((id) => (modelsByAccount[id] ?? []).includes(modelId))
    if (requireImageModel.value) {
      const imageCapable = owners.some((id) => isImageCapableModel(accountPlatform(id), modelId))
      if (!imageCapable) continue
    }
    candidates.push({
      id: modelId,
      displayName: modelDisplayNames[modelId] || modelId,
      availableOnAll: owners.length === ids.length
    })
  }
  return candidates
})

const rows = computed(() => buildAccountRows(plans.value, resultsByPlanId))

// 只展示所选账号的模型加载失败提示，避免历史失败信息干扰。
const selectedModelErrors = computed(() =>
  selectedAccountIds.value.map((id) => modelErrors[id]).filter((message): message is string => Boolean(message))
)

function visibleEntries(row: ScheduledAccountRow) {
  return filterEntriesByModels(row.entries, rowModelFilters[row.accountId] ?? [])
}

function isRowModelSelected(accountId: number, modelId: string): boolean {
  return (rowModelFilters[accountId] ?? []).includes(modelId)
}

function toggleRowModel(accountId: number, modelId: string) {
  const current = rowModelFilters[accountId] ?? []
  rowModelFilters[accountId] = current.includes(modelId)
    ? current.filter((item) => item !== modelId)
    : [...current, modelId]
}

function rowLoading(row: ScheduledAccountRow): boolean {
  return row.plans.some((plan) => loadingResultsFor.value.includes(plan.id))
}

function rowResultError(row: ScheduledAccountRow): string {
  for (const plan of row.plans) {
    const message = resultErrors[plan.id]
    if (message) return message
  }
  return ''
}

async function loadQuestions() {
  loadingQuestions.value = true
  questionError.value = ''
  try {
    questions.value = await adminAPI.testQuestions.list()
    console.info('[定时测试] 已加载题目', questions.value.length, '道')
  } catch (error) {
    console.error('[定时测试] 加载题库失败', error)
    questions.value = []
    questionError.value = t('admin.scheduledTestCenter.questionsLoadFailed')
  } finally {
    loadingQuestions.value = false
  }
}

async function loadAccounts() {
  loadingAccounts.value = true
  accountError.value = ''
  try {
    const page = await adminAPI.accounts.list(1, ACCOUNT_PAGE_SIZE, { lite: '1' })
    accounts.value = page.items ?? []
  } catch (error) {
    console.error('[定时测试] 加载账号列表失败', error)
    accounts.value = []
    accountError.value = t('admin.scheduledTestCenter.accountsLoadFailed')
  } finally {
    loadingAccounts.value = false
  }
}

/** 按需加载账号可用模型；已有缓存不重复请求。 */
async function loadModelsForAccounts(accountIds: number[]) {
  const missing = accountIds.filter(
    (id) => !modelsByAccount[id] && !loadingModelsFor.value.includes(id)
  )
  if (missing.length === 0) return
  loadingModelsFor.value = [...loadingModelsFor.value, ...missing]
  const queue = [...missing]
  const worker = async () => {
    while (queue.length > 0) {
      const accountId = queue.shift() as number
      try {
        const models = await adminAPI.accounts.getAvailableModels(accountId)
        modelsByAccount[accountId] = models.map((model) => model.id)
        for (const model of models) {
          modelDisplayNames[model.id] = model.display_name || model.id
        }
        delete modelErrors[accountId]
      } catch (error) {
        console.error('[定时测试] 加载账号模型失败', accountId, error)
        modelErrors[accountId] = t('admin.scheduledTestCenter.modelsLoadFailed')
      } finally {
        loadingModelsFor.value = loadingModelsFor.value.filter((id) => id !== accountId)
      }
    }
  }
  await Promise.all(Array.from({ length: Math.min(3, missing.length) }, () => worker()))
}

function toggleAccount(accountId: number) {
  selectedAccountIds.value = selectedAccountIds.value.includes(accountId)
    ? selectedAccountIds.value.filter((id) => id !== accountId)
    : [...selectedAccountIds.value, accountId]
}

function toggleModel(modelId: string) {
  selectedModelIds.value = selectedModelIds.value.includes(modelId)
    ? selectedModelIds.value.filter((id) => id !== modelId)
    : [...selectedModelIds.value, modelId]
}

function selectCronPreset(value: string) {
  cronMode.value = 'preset'
  cronPreset.value = value
}

function selectCronCustom() {
  cronMode.value = 'custom'
}

watch(
  () => [...selectedAccountIds.value],
  (ids) => {
    void loadModelsForAccounts(ids)
  }
)

// 候选模型变化（换账号/切到图片题）后，把已经不可选的模型从选择里剔除。
watch(
  () => modelCandidates.value.map((candidate) => candidate.id).join(','),
  () => {
    const allowed = new Set(modelCandidates.value.map((candidate) => candidate.id))
    const pruned = selectedModelIds.value.filter((id) => allowed.has(id))
    if (pruned.length !== selectedModelIds.value.length) {
      selectedModelIds.value = pruned
    }
  }
)

function selectTab(key: string) {
  if (activeTab.value === key) return
  activeTab.value = key
  void reloadAll()
}

function toggleCreateForm() {
  showCreateForm.value = !showCreateForm.value
  if (showCreateForm.value) {
    formError.value = ''
    createReport.value = null
  }
}

function resetCreateForm() {
  showCreateForm.value = false
  formError.value = ''
  createReport.value = null
  selectedAccountIds.value = []
  selectedModelIds.value = []
  reasoningEffort.value = ''
  cronMode.value = 'preset'
  cronPreset.value = SCHEDULED_TEST_CRON_PRESETS[0].value
  cronCustom.value = ''
  accountSearch.value = ''
}

async function reloadAll() {
  const seq = ++loadSeq
  loadingPlans.value = true
  planError.value = ''
  try {
    const loaded = await adminAPI.scheduledTests.listPlans(activeQuestionId.value ?? undefined)
    if (seq !== loadSeq) return
    plans.value = loaded
    // 切换题目后清空旧结果，避免不同题目的结果混在一行里。
    for (const key of Object.keys(resultsByPlanId)) delete resultsByPlanId[Number(key)]
    for (const key of Object.keys(resultErrors)) delete resultErrors[Number(key)]
    for (const key of Object.keys(rowModelFilters)) delete rowModelFilters[Number(key)]
    console.info('[定时测试] 已加载计划', loaded.length, '个')
    await loadResultsForPlans(loaded, seq)
  } catch (error: any) {
    if (seq !== loadSeq) return
    console.error('[定时测试] 加载计划失败', error)
    plans.value = []
    planError.value = error?.message || t('admin.scheduledTestCenter.plansLoadFailed')
  } finally {
    if (seq === loadSeq) loadingPlans.value = false
  }
}

async function loadResultsForPlans(planList: ScheduledTestPlan[], seq: number) {
  if (planList.length === 0) return
  const ids = planList.map((plan) => plan.id)
  loadingResultsFor.value = [...new Set([...loadingResultsFor.value, ...ids])]
  const queue = [...planList]
  const worker = async () => {
    while (queue.length > 0) {
      const plan = queue.shift() as ScheduledTestPlan
      try {
        const results = await adminAPI.scheduledTests.listResults(plan.id, RESULT_LIMIT)
        if (seq !== loadSeq) return
        resultsByPlanId[plan.id] = results
        delete resultErrors[plan.id]
      } catch (error: any) {
        if (seq !== loadSeq) return
        console.error('[定时测试] 加载结果失败', plan.id, error)
        resultErrors[plan.id] = error?.message || t('admin.scheduledTestCenter.resultsLoadFailed')
      } finally {
        loadingResultsFor.value = loadingResultsFor.value.filter((id) => id !== plan.id)
      }
    }
  }
  await Promise.all(
    Array.from({ length: Math.min(RESULT_CONCURRENCY, planList.length) }, () => worker())
  )
}

async function refreshRow(row: ScheduledAccountRow) {
  await loadResultsForPlans(row.plans, loadSeq)
}

async function handleCreate() {
  formError.value = ''
  createReport.value = null

  if (!activeQuestionId.value) {
    formError.value = t('admin.scheduledTestCenter.selectQuestionFirst')
    return
  }
  if (selectedAccountIds.value.length === 0) {
    formError.value = t('admin.scheduledTestCenter.accountsRequired')
    return
  }
  if (selectedModelIds.value.length === 0) {
    formError.value = t('admin.scheduledTestCenter.modelsRequired')
    return
  }
  if (loadingModelsFor.value.length > 0) {
    formError.value = t('admin.scheduledTestCenter.modelsLoadingWait')
    return
  }
  if (!cronValid.value) {
    formError.value = t('admin.scheduledTestCenter.frequency.invalid')
    return
  }

  const selectedAccounts = accounts.value
    .filter((account) => selectedAccountIds.value.includes(account.id))
    .map((account) => ({ id: account.id, name: account.name, platform: account.platform }))
  const modelsByAccountIds: Record<number, string[]> = {}
  for (const account of selectedAccounts) {
    modelsByAccountIds[account.id] = modelsByAccount[account.id] ?? []
  }
  const { combinations, skipped } = buildPlanCombinations(
    selectedAccounts,
    selectedModelIds.value,
    modelsByAccountIds,
    { requireImageModel: requireImageModel.value }
  )

  if (combinations.length === 0) {
    formError.value = t('admin.scheduledTestCenter.noCombination')
    createReport.value = { success: 0, failures: [], skipped }
    return
  }

  creating.value = true
  createTotal.value = combinations.length
  createProgress.value = 0
  const failures: Array<{ label: string; reason: string }> = []
  let success = 0
  const queue = [...combinations]
  const worker = async () => {
    while (queue.length > 0) {
      const combination = queue.shift()!
      try {
        await adminAPI.scheduledTests.create({
          account_id: combination.accountId,
          model_id: combination.modelId,
          cron_expression: cronExpression.value,
          enabled: true,
          max_results: DEFAULT_MAX_RESULTS,
          test_question_id: activeQuestionId.value as number,
          ...(reasoningEffort.value ? { reasoning_effort: reasoningEffort.value } : {})
        })
        success += 1
      } catch (error: any) {
        failures.push({
          label: `${combination.accountName} · ${combination.modelId}`,
          reason: error?.message || t('admin.scheduledTestCenter.createFailed')
        })
      } finally {
        createProgress.value += 1
      }
    }
  }

  try {
    await Promise.all(
      Array.from({ length: Math.min(CREATE_CONCURRENCY, combinations.length) }, () => worker())
    )
  } finally {
    creating.value = false
  }

  createReport.value = { success, failures, skipped }
  if (success > 0 && failures.length === 0) {
    appStore.showSuccess(t('admin.scheduledTestCenter.createSuccess', { count: success }))
  } else if (success > 0) {
    // 部分成功必须显式提示，不能整批报成功。
    appStore.showWarning(
      t('admin.scheduledTestCenter.createPartial', { success, failed: failures.length })
    )
  } else {
    appStore.showError(t('admin.scheduledTestCenter.createFailedAll'))
  }

  if (success > 0) await reloadAll()
}

async function togglePlanEnabled(plan: ScheduledTestPlan, enabled: boolean) {
  if (updatingPlanIds.value.includes(plan.id)) return
  updatingPlanIds.value = [...updatingPlanIds.value, plan.id]
  try {
    const updated = await adminAPI.scheduledTests.update(plan.id, { enabled })
    const index = plans.value.findIndex((item) => item.id === plan.id)
    if (index !== -1) {
      plans.value[index] = { ...plans.value[index], ...updated }
    }
    appStore.showSuccess(t('admin.scheduledTestCenter.updateSuccess'))
  } catch (error: any) {
    console.error('[定时测试] 更新计划失败', error)
    appStore.showError(error?.message || t('admin.scheduledTestCenter.updateFailed'))
  } finally {
    updatingPlanIds.value = updatingPlanIds.value.filter((id) => id !== plan.id)
  }
}

function confirmDeletePlan(plan: ScheduledTestPlan) {
  deletingPlan.value = plan
  showDeleteConfirm.value = true
}

function cancelDeletePlan() {
  showDeleteConfirm.value = false
  deletingPlan.value = null
}

async function handleDeletePlan() {
  const plan = deletingPlan.value
  if (!plan) return
  try {
    await adminAPI.scheduledTests.delete(plan.id)
    plans.value = plans.value.filter((item) => item.id !== plan.id)
    delete resultsByPlanId[plan.id]
    delete resultErrors[plan.id]
    appStore.showSuccess(t('admin.scheduledTestCenter.deleteSuccess'))
  } catch (error: any) {
    console.error('[定时测试] 删除计划失败', error)
    appStore.showError(error?.message || t('admin.scheduledTestCenter.deleteFailed'))
  } finally {
    cancelDeletePlan()
  }
}

function openDetail(result: ScheduledResultView) {
  detailResult.value = result
  detailVisible.value = true
}

function closeDetail() {
  detailVisible.value = false
  detailResult.value = null
}

/** file 题按现有文件提取逻辑，从响应文本里提取可下载文件。 */
function downloadArtifact(result: ScheduledResultViewModel) {
  const artifact = buildTestArtifact(
    result.response_text,
    activeQuestion.value?.title || 'scheduled-test-result'
  )
  if (!artifact) {
    appStore.showError(t('admin.scheduledTestCenter.noFileArtifact'))
    return
  }
  downloadTestArtifact(artifact)
  revokeTestArtifact(artifact)
}

onMounted(async () => {
  await Promise.all([loadQuestions(), loadAccounts()])
  await reloadAll()
})

onBeforeUnmount(() => {
  // 递增序号让在途请求失效，组件卸载后不再写入状态。
  loadSeq += 1
})
</script>
