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
          <!-- 普通用户为只读视图：仅提示当前可看什么，不提供任何管理入口 -->
          <p
            v-if="!canManage"
            class="mt-2 inline-flex items-center rounded-lg bg-gray-100 px-2 py-1 text-xs text-gray-600 dark:bg-dark-700 dark:text-dark-200"
            data-testid="scheduled-tests-readonly-hint"
          >
            {{ t('admin.scheduledTestCenter.readOnlyHint') }}
          </p>
        </div>
        <div class="flex flex-wrap items-center gap-2">
          <button
            type="button"
            class="btn btn-secondary"
            :disabled="loadingPlans"
            :title="t('common.refresh')"
            data-testid="refresh-plans"
            @click="reloadAll"
          >
            <Icon name="refresh" size="md" :class="loadingPlans ? 'animate-spin' : ''" />
          </button>
          <button
            v-if="canManage"
            type="button"
            class="btn btn-primary"
            @click="toggleCreateForm"
          >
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

      <!-- 新建计划表单：仅管理员可见可用 -->
      <div v-if="canManage && showCreateForm" class="card space-y-4 p-4">
        <div class="flex flex-wrap items-center justify-between gap-2">
          <div class="text-sm font-medium text-gray-700 dark:text-gray-300">
            {{ t('admin.scheduledTestCenter.createPlan') }}
          </div>
          <p class="text-xs text-gray-500 dark:text-dark-400">
            {{ activeQuestion ? activeQuestion.title : t('admin.scheduledTestCenter.selectQuestionFirst') }}
          </p>
        </div>

        <div class="space-y-4">
          <!-- 逐条绑定：每条配置 = 一个账号 → 该账号的模型 → 该行思考强度 -->
          <div class="space-y-3">
            <div class="flex flex-wrap items-baseline justify-between gap-2">
              <span class="text-sm font-medium text-gray-700 dark:text-gray-300">
                {{ t('admin.scheduledTestCenter.bindings') }}
              </span>
              <span class="text-xs text-gray-500 dark:text-dark-400">
                {{ t('admin.scheduledTestCenter.bindingsHint') }}
              </span>
            </div>

            <p v-if="loadingAccounts" class="text-xs text-gray-500 dark:text-dark-400">
              {{ t('common.loading') }}
            </p>
            <p v-else-if="accountError" class="text-xs text-orange-600 dark:text-orange-400">
              {{ accountError }}
            </p>

            <div
              v-for="(row, index) in planRows"
              :key="row.id"
              class="rounded-xl border border-gray-200 p-3 dark:border-dark-600"
              :data-testid="`plan-row-${index}`"
            >
              <div
                class="grid grid-cols-1 gap-3 lg:grid-cols-[minmax(0,1fr)_minmax(0,1fr)_minmax(0,1fr)_auto]"
              >
                <!-- 该行账号 -->
                <div>
                  <label class="input-label" :for="`plan-row-account-${index}`">
                    {{ t('admin.scheduledTestCenter.rowAccount') }}
                  </label>
                  <Select
                    :id="`plan-row-account-${index}`"
                    :model-value="row.accountId"
                    :options="accountOptions"
                    :searchable="true"
                    :disabled="creating || loadingAccounts"
                    :placeholder="t('admin.scheduledTestCenter.rowAccountPlaceholder')"
                    @update:model-value="(value) => onRowAccountChange(row.id, value)"
                  />
                </div>

                <!-- 该行模型：只列当前账号可用模型 -->
                <div>
                  <label class="input-label" :for="`plan-row-model-${index}`">
                    {{ t('admin.scheduledTestCenter.rowModel') }}
                  </label>
                  <Select
                    :id="`plan-row-model-${index}`"
                    :model-value="row.modelId"
                    :options="modelOptionsForRow(row)"
                    :disabled="creating || row.accountId === null || rowModelLoading(row)"
                    :placeholder="rowModelPlaceholder(row)"
                    @update:model-value="(value) => onRowModelChange(row.id, value)"
                  />
                  <p
                    v-if="rowModelError(row)"
                    class="mt-1 text-xs text-orange-600 dark:text-orange-400"
                  >
                    {{ rowModelError(row) }}
                  </p>
                  <p
                    v-else-if="rowModelEmptyHint(row)"
                    class="mt-1 text-xs text-gray-500 dark:text-dark-400"
                  >
                    {{ rowModelEmptyHint(row) }}
                  </p>
                </div>

                <!-- 该行思考强度 -->
                <div>
                  <label class="input-label" :for="`plan-row-reasoning-${index}`">
                    {{ t('admin.scheduledTestCenter.rowReasoning') }}
                  </label>
                  <Select
                    :id="`plan-row-reasoning-${index}`"
                    :model-value="row.reasoningEffort"
                    :options="reasoningEffortOptions"
                    :disabled="creating"
                    @update:model-value="(value) => onRowReasoningChange(row.id, value)"
                  />
                </div>

                <div class="flex items-end">
                  <button
                    type="button"
                    class="btn btn-secondary btn-sm"
                    :disabled="creating || planRows.length <= 1"
                    :title="t('admin.scheduledTestCenter.removeRow')"
                    :data-testid="`remove-plan-row-${index}`"
                    @click="removePlanRow(row.id)"
                  >
                    <Icon name="trash" size="sm" />
                  </button>
                </div>
              </div>

              <p
                v-if="planRowIssues[row.id]"
                class="mt-2 text-xs text-red-600 dark:text-red-400"
                :data-testid="`plan-row-issue-${index}`"
              >
                {{ planRowIssues[row.id] }}
              </p>
            </div>

            <div class="flex flex-wrap items-start justify-between gap-2">
              <button
                type="button"
                class="btn btn-secondary btn-sm"
                :disabled="creating"
                data-testid="add-plan-row"
                @click="addPlanRow"
              >
                <Icon name="plus" size="sm" class="mr-1" />
                {{ t('admin.scheduledTestCenter.addRow') }}
              </button>
              <p class="input-hint max-w-xl" data-testid="reasoning-effort-hint">
                {{ t('admin.scheduledTestCenter.reasoningEffortHint') }}
              </p>
            </div>
          </div>

          <!-- 频率：所有配置行共享 -->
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

          <!-- 降智判定：本次新建的全部计划共用同一匹配正文 -->
          <div class="space-y-2">
            <label class="flex items-center gap-2 text-sm text-gray-700 dark:text-gray-300">
              <input
                v-model="degradationEnabled"
                type="checkbox"
                data-testid="degradation-enabled"
                class="h-4 w-4 rounded border-gray-300 text-primary-600 focus:ring-primary-500"
              />
              {{ t('admin.scheduledTestCenter.degradationEnabled') }}
            </label>
            <p class="input-hint max-w-xl">{{ t('admin.scheduledTestCenter.degradationEnabledHint') }}</p>
            <div v-if="degradationEnabled" class="space-y-2">
              <div class="flex flex-wrap items-center gap-4">
                <span class="text-sm text-gray-700 dark:text-gray-300">
                  {{ t('admin.scheduledTestCenter.degradationMatchModeLabel') }}
                </span>
                <label class="flex items-center gap-2 text-sm text-gray-700 dark:text-gray-300">
                  <input
                    type="radio"
                    data-testid="degradation-match-mode-contains"
                    :checked="degradationMatchMode === 'contains'"
                    class="h-4 w-4 border-gray-300 text-primary-600 focus:ring-primary-500"
                    @change="degradationMatchMode = 'contains'"
                  />
                  {{ t('admin.scheduledTestCenter.degradationMatchModeContains') }}
                </label>
                <label class="flex items-center gap-2 text-sm text-gray-700 dark:text-gray-300">
                  <input
                    type="radio"
                    data-testid="degradation-match-mode-regex"
                    :checked="degradationMatchMode === 'regex'"
                    class="h-4 w-4 border-gray-300 text-primary-600 focus:ring-primary-500"
                    @change="degradationMatchMode = 'regex'"
                  />
                  {{ t('admin.scheduledTestCenter.degradationMatchModeRegex') }}
                </label>
              </div>
              <div class="flex flex-wrap items-center gap-4">
                <span class="text-sm text-gray-700 dark:text-gray-300">
                  {{ t('admin.scheduledTestCenter.degradationMode') }}
                </span>
                <label class="flex items-center gap-2 text-sm text-gray-700 dark:text-gray-300">
                  <input
                    type="radio"
                    data-testid="degradation-mode-match"
                    :checked="!degradationOnMismatch"
                    class="h-4 w-4 border-gray-300 text-primary-600 focus:ring-primary-500"
                    @change="degradationOnMismatch = false"
                  />
                  {{ t('admin.scheduledTestCenter.degradationModeMatch') }}
                </label>
                <label class="flex items-center gap-2 text-sm text-gray-700 dark:text-gray-300">
                  <input
                    type="radio"
                    data-testid="degradation-mode-mismatch"
                    :checked="degradationOnMismatch"
                    class="h-4 w-4 border-gray-300 text-primary-600 focus:ring-primary-500"
                    @change="degradationOnMismatch = true"
                  />
                  {{ t('admin.scheduledTestCenter.degradationModeMismatch') }}
                </label>
              </div>
              <div>
                <label class="input-label" for="scheduled-test-degradation-text">
                  {{ degradationMatchTextLabel }}
                </label>
                <textarea
                  id="scheduled-test-degradation-text"
                  v-model="degradationMatchText"
                  data-testid="degradation-match-text"
                  rows="2"
                  class="input font-mono"
                  :placeholder="degradationMatchTextPlaceholder"
                ></textarea>
                <p class="input-hint">
                  {{ degradationMatchTextHint }}
                </p>
                <p
                  v-if="degradationEnabled && degradationTextMissing"
                  class="text-xs text-red-600 dark:text-red-400"
                  data-testid="degradation-match-text-required"
                >
                  {{ t('admin.scheduledTestCenter.degradationMatchTextRequired') }}
                </p>
              </div>
            </div>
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
                failed: createReport.failures.length
              })
            }}
          </p>
          <ul v-if="createReport.failures.length > 0" class="mt-1 list-inside list-disc text-xs">
            <li v-for="failure in createReport.failures" :key="failure.rowNumber">
              {{ t('admin.scheduledTestCenter.failureRow', { row: failure.rowNumber }) }} ·
              {{ failure.label }}：{{ failure.reason }}
            </li>
          </ul>
          <p v-if="createReport.failures.length > 0" class="mt-1 text-xs">
            {{ t('admin.scheduledTestCenter.failedRowsKept') }}
          </p>
        </div>

        <div class="flex flex-wrap items-center justify-end gap-2">
          <span v-if="creating" class="text-xs text-gray-500 dark:text-dark-400">
            {{ t('admin.scheduledTestCenter.createProgress', { done: createProgress, total: createTotal }) }}
          </span>
          <button type="button" class="btn btn-secondary" :disabled="creating" @click="resetCreateForm">
            {{ t('common.cancel') }}
          </button>
          <button type="button" class="btn btn-primary" :disabled="creating || degradationTextMissing" @click="handleCreate">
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
              <span
                v-if="plan.degradation_enabled"
                class="rounded bg-amber-100 px-1 py-px text-amber-700 dark:bg-amber-500/20 dark:text-amber-300"
                :title="plan.degradation_match_text || ''"
              >
                {{ degradationBadgeText(plan) }}
              </span>
              <span class="font-mono text-gray-500 dark:text-dark-400">{{ plan.cron_expression }}</span>
              <span v-if="plan.last_run_at" class="text-gray-400 dark:text-dark-500">
                {{ formatDateTime(plan.last_run_at) }}
              </span>
              <!-- 立即执行、启停与删除都是管理动作，普通用户只看到只读的状态文字 -->
              <button
                v-if="canManage"
                type="button"
                class="btn btn-secondary btn-sm"
                :disabled="isPlanRunning(plan.id)"
                :title="planRunTitle(plan)"
                :aria-label="planRunTitle(plan)"
                :data-testid="`run-plan-now-${plan.id}`"
                @click="runPlanNow(plan)"
              >
                <Icon
                  :name="isPlanRunning(plan.id) ? 'refresh' : 'play'"
                  size="sm"
                  :class="isPlanRunning(plan.id) ? 'animate-spin' : ''"
                />
                <span class="ml-1">{{ planRunLabel(plan.id) }}</span>
              </button>
              <span
                v-if="canManage && runOutcomeByPlanId[plan.id]"
                :class="
                  runOutcomeByPlanId[plan.id].kind === 'success'
                    ? 'text-emerald-600 dark:text-emerald-400'
                    : 'text-orange-600 dark:text-orange-400'
                "
                :title="runOutcomeByPlanId[plan.id].detail"
                :data-testid="`run-plan-outcome-${plan.id}`"
              >
                {{ runOutcomeByPlanId[plan.id].text }}
              </span>
              <Toggle
                v-if="canManage"
                :model-value="plan.enabled"
                :disabled="updatingPlanIds.includes(plan.id)"
                @update:model-value="(value: boolean) => togglePlanEnabled(plan, value)"
              />
              <span
                v-else
                class="text-gray-600 dark:text-dark-300"
                :data-testid="`plan-state-${plan.id}`"
              >
                {{
                  plan.enabled
                    ? t('admin.scheduledTestCenter.planEnabled')
                    : t('admin.scheduledTestCenter.planPaused')
                }}
              </span>
              <button
                v-if="canManage"
                type="button"
                class="rounded p-1 text-gray-400 transition-colors hover:bg-red-50 hover:text-red-500 disabled:cursor-not-allowed disabled:opacity-50 disabled:hover:bg-transparent disabled:hover:text-gray-400 dark:hover:bg-red-900/20"
                :disabled="isPlanRunning(plan.id)"
                :title="
                  isPlanRunning(plan.id)
                    ? t('admin.scheduledTestCenter.deleteWhileRunning')
                    : t('admin.scheduledTestCenter.deletePlan')
                "
                :data-testid="`delete-plan-${plan.id}`"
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
      v-if="canManage"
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
import { testCenterAPI } from '@/api/testCenter'
import { scheduledTestsAPI as userScheduledTestsAPI } from '@/api/scheduledTests'
import { useAppStore } from '@/stores/app'
import { useAuthStore } from '@/stores/auth'
import { formatDateTime } from '@/utils/format'
import { buildTestArtifact, downloadTestArtifact, revokeTestArtifact } from '@/utils/testArtifact'
import { accountTestReasoningEffortOptions } from '@/components/admin/account/accountTestReasoningEffort'
import {
  SCHEDULED_TEST_CRON_PRESETS,
  buildAccountRows,
  filterEntriesByModels,
  isImageCapableModel,
  isValidCronExpression,
  snapshotPlanRows,
  validatePlanRows
} from '@/utils/scheduledTestPlanning'
import type {
  PlanRowIssue,
  ScheduledAccountRow,
  ScheduledResultViewModel
} from '@/utils/scheduledTestPlanning'
import type {
  AccountListItem,
  DegradationMatchMode,
  ScheduledTestPlan,
  ScheduledTestResult,
  ScheduledTestRunState
} from '@/types'

const { t } = useI18n()
const appStore = useAppStore()
const authStore = useAuthStore()

/**
 * 是否具备管理能力：只认登录态里的管理员角色，不看路由或 props（那些可被篡改）。
 * 普通用户在本页只读：可看题目、计划与结果，不能新建/启停/立即执行/删除。
 */
const canManage = computed(() => authStore.isAdmin)

/** 题目列表：管理员走 admin 题库，普通用户走 test-center 题库。 */
async function fetchQuestions(): Promise<TestQuestion[]> {
  return canManage.value
    ? await adminAPI.testQuestions.list()
    : await testCenterAPI.listQuestions()
}

/** 计划与结果读取：管理员走 admin 接口，普通用户走只读接口，避免普通用户触碰 /admin。 */
async function fetchPlans(testQuestionId?: number): Promise<ScheduledTestPlan[]> {
  return canManage.value
    ? await adminAPI.scheduledTests.listPlans(testQuestionId)
    : await userScheduledTestsAPI.listPlans(testQuestionId)
}

async function fetchResults(planId: number, limit: number): Promise<ScheduledTestResult[]> {
  return canManage.value
    ? await adminAPI.scheduledTests.listResults(planId, limit)
    : await userScheduledTestsAPI.listResults(planId, limit)
}

// 每个计划最多拉取的结果条数：结果页只做近期展示，避免一次性拉全量历史。
const RESULT_LIMIT = 20
// 结果请求与建计划请求的并发上限，避免选中大量账号模型时打爆后端。
const RESULT_CONCURRENCY = 4
const CREATE_CONCURRENCY = 3
// 账号下拉只用于选择，使用 lite 列表并限制单页条数。
const ACCOUNT_PAGE_SIZE = 500
const DEFAULT_MAX_RESULTS = 100
// 立即执行：受理后每 2 秒查询一次状态，总时长与连续网络失败次数都有上限，避免按钮永久 loading。
const RUN_POLL_INTERVAL_MS = 2000
const RUN_POLL_TIMEOUT_MS = 7 * 60 * 1000
const RUN_POLL_MAX_NETWORK_FAILURES = 3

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

const modelsByAccount = reactive<Record<number, string[]>>({})
const modelDisplayNames = reactive<Record<string, string>>({})
const modelErrors = reactive<Record<number, string>>({})
const loadingModelsFor = ref<number[]>([])

// ---------- 逐条配置行（账号 → 模型 → 思考强度一对一绑定） ----------
interface PlanRowState {
  /** 行标识：删除/新增行时保持各行的编辑状态不串行 */
  id: number
  accountId: number | null
  modelId: string
  reasoningEffort: string
}

let planRowSeq = 0

function createPlanRow(): PlanRowState {
  planRowSeq += 1
  return { id: planRowSeq, accountId: null, modelId: '', reasoningEffort: '' }
}

// 表单默认带一行空配置，至少保留一行，避免出现没有任何输入项的空白表单。
const planRows = ref<PlanRowState[]>([createPlanRow()])

// 行级校验提示：key 为行 id，提交校验失败时按行显示，避免整表单只有一句笼统报错。
const planRowIssues = reactive<Record<number, string>>({})

function clearPlanRowIssues() {
  for (const key of Object.keys(planRowIssues)) delete planRowIssues[Number(key)]
}

function planRowIssueText(issue: PlanRowIssue): string {
  switch (issue.kind) {
    case 'account_required':
      return t('admin.scheduledTestCenter.issueAccountRequired')
    case 'model_required':
      return t('admin.scheduledTestCenter.issueModelRequired')
    case 'model_unavailable':
      return t('admin.scheduledTestCenter.issueModelUnavailable')
    case 'duplicate':
      return t('admin.scheduledTestCenter.issueDuplicate', { row: issue.duplicateOfRowNumber })
  }
}

/** 账号下拉选项：沿用账号 lite 列表，下拉自带搜索。 */
const accountOptions = computed(() =>
  accounts.value.map((account) => ({
    value: account.id,
    label: account.platform ? `${account.name} · ${account.platform}` : account.name
  }))
)

// ---------- 思考强度与频率 ----------
const reasoningEffortOptions = computed(() => [
  { value: '', label: t('admin.accounts.reasoningEffortDefault') },
  ...accountTestReasoningEffortOptions().map((value) => ({ value, label: value }))
])
const cronPresets = SCHEDULED_TEST_CRON_PRESETS
const cronMode = ref<'preset' | 'custom'>('preset')
const cronPreset = ref(SCHEDULED_TEST_CRON_PRESETS[0].value)
const cronCustom = ref('')
// 降智判定：新建时全部行共用开关 + 匹配正文（后端按计划存储）
const degradationEnabled = ref(false)
const degradationMatchText = ref('')
// 匹配方式：contains = 区分大小写的原文子串，regex = Go RE2 正则
const degradationMatchMode = ref<DegradationMatchMode>('contains')
// 触发方向：false = 命中则降智（默认），true = 未命中则降智
const degradationOnMismatch = ref(false)
const degradationTextMissing = computed(
  () => degradationEnabled.value && degradationMatchText.value.trim() === ''
)
// 文本框标签、占位与提示随匹配方式和触发方向变化
const degradationMatchTextLabel = computed(() =>
  degradationMatchMode.value === 'regex'
    ? t('admin.scheduledTestCenter.degradationRegexText')
    : t('admin.scheduledTestCenter.degradationMatchText')
)
const degradationMatchTextPlaceholder = computed(() =>
  degradationMatchMode.value === 'regex'
    ? t('admin.scheduledTestCenter.degradationRegexPlaceholder')
    : t('admin.scheduledTestCenter.degradationMatchTextPlaceholder')
)
const degradationMatchTextHint = computed(() => {
  if (degradationMatchMode.value === 'regex') {
    return degradationOnMismatch.value
      ? t('admin.scheduledTestCenter.degradationRegexHintMismatch')
      : t('admin.scheduledTestCenter.degradationRegexHint')
  }
  return degradationOnMismatch.value
    ? t('admin.scheduledTestCenter.degradationMatchTextHintMismatch')
    : t('admin.scheduledTestCenter.degradationMatchTextHint')
})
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
  failures: Array<{ rowNumber: number; label: string; reason: string }>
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

// ---------- 立即执行 ----------
/** 单条计划的一次立即执行会话：独立计时、独立轮询，互不串行。 */
interface PlanRunSession {
  planId: number
  runId: string | null
  startedAt: number
  networkFailures: number
  timer: ReturnType<typeof setTimeout> | null
  /** 卸载时置位，之后不再写入任何页面状态 */
  cancelled: boolean
}

interface PlanRunOutcome {
  kind: 'success' | 'test_failed' | 'error' | 'expired'
  text: string
  detail: string
}

const runSessions = new Map<number, PlanRunSession>()
/** starting：已点击、等待 POST 受理；running：已受理、正在轮询结果 */
const runPhaseByPlanId = reactive<Record<number, 'starting' | 'running'>>({})
const runOutcomeByPlanId = reactive<Record<number, PlanRunOutcome>>({})

function isPlanRunning(planId: number): boolean {
  return runPhaseByPlanId[planId] !== undefined
}

function planRunLabel(planId: number): string {
  const phase = runPhaseByPlanId[planId]
  if (phase === 'starting') return t('admin.scheduledTestCenter.runStarting')
  if (phase === 'running') return t('admin.scheduledTestCenter.runRunning')
  return t('admin.scheduledTestCenter.runNow')
}

/** 降智徽标：同时标出匹配方式与触发方向，旧计划缺字段时按「包含 + 命中」展示。 */
function degradationBadgeText(plan: ScheduledTestPlan): string {
  const mode =
    plan.degradation_match_mode === 'regex'
      ? t('admin.scheduledTestCenter.degradationBadgeRegex')
      : t('admin.scheduledTestCenter.degradationBadgeContains')
  const trigger = plan.degradation_on_mismatch
    ? t('admin.scheduledTestCenter.degradationModeMismatch')
    : t('admin.scheduledTestCenter.degradationModeMatch')
  return `${t('admin.scheduledTestCenter.degradationBadge')} · ${mode} · ${trigger}`
}

/** 按钮的可辨识说明：账号 · 模型 · 思考强度，便于分辨同一账号下的多条计划。 */
function planRunTitle(plan: ScheduledTestPlan): string {
  return t('admin.scheduledTestCenter.runNowTitle', {
    account: plan.account_name || `#${plan.account_id}`,
    model: plan.model_id,
    effort: plan.reasoning_effort || t('admin.accounts.reasoningEffortDefault')
  })
}

/** 错误状态码：apiClient 在 reject 时给出 status 字段，网络错误则没有。 */
function errorStatus(error: unknown): number | undefined {
  const status = Number((error as { status?: unknown })?.status)
  return Number.isFinite(status) && status > 0 ? status : undefined
}

function clearRunTimer(session: PlanRunSession) {
  if (session.timer !== null) {
    clearTimeout(session.timer)
    session.timer = null
  }
}

/** 结束一次立即执行会话：清计时器、恢复按钮，可按需给出本计划的结果状态。 */
function endRunSession(session: PlanRunSession, outcome?: PlanRunOutcome) {
  clearRunTimer(session)
  session.cancelled = true
  runSessions.delete(session.planId)
  delete runPhaseByPlanId[session.planId]
  if (outcome) runOutcomeByPlanId[session.planId] = outcome
}

/** 只刷新这条计划所属账号的结果行：不重载整页，也不清用户当前模型过滤。 */
async function refreshPlanResults(planId: number) {
  if (!plans.value.some((plan) => plan.id === planId)) return
  const seq = loadSeq
  loadingResultsFor.value = [...new Set([...loadingResultsFor.value, planId])]
  try {
    const results = await fetchResults(planId, RESULT_LIMIT)
    // 切题、刷新或卸载后丢弃旧请求，避免旧结果覆盖当前行。
    if (seq !== loadSeq || !plans.value.some((plan) => plan.id === planId)) return
    resultsByPlanId[planId] = results
    delete resultErrors[planId]
  } catch (error: any) {
    if (seq !== loadSeq || !plans.value.some((plan) => plan.id === planId)) return
    console.error('[定时测试] 立即执行后刷新结果失败', planId)
    resultErrors[planId] = error?.message || t('admin.scheduledTestCenter.resultsLoadFailed')
  } finally {
    if (seq === loadSeq) {
      loadingResultsFor.value = loadingResultsFor.value.filter((id) => id !== planId)
    }
  }
}

function scheduleRunPoll(session: PlanRunSession) {
  session.timer = setTimeout(() => {
    void pollRunState(session)
  }, RUN_POLL_INTERVAL_MS)
}

/** 轮询一次执行状态；未终态继续按间隔轮询，超时/过期/连续网络失败都会收尾。 */
async function pollRunState(session: PlanRunSession) {
  session.timer = null
  if (session.cancelled) return
  if (!session.runId) {
    endRunSession(session, {
      kind: 'error',
      text: t('admin.scheduledTestCenter.runOutcomeError'),
      detail: t('admin.scheduledTestCenter.runStartFailed')
    })
    appStore.showError(t('admin.scheduledTestCenter.runStartFailed'))
    return
  }
  if (Date.now() - session.startedAt >= RUN_POLL_TIMEOUT_MS) {
    endRunSession(session, {
      kind: 'error',
      text: t('admin.scheduledTestCenter.runOutcomeError'),
      detail: t('admin.scheduledTestCenter.runTimeout')
    })
    appStore.showWarning(t('admin.scheduledTestCenter.runTimeout'))
    void refreshPlanResults(session.planId)
    return
  }

  try {
    const state = await adminAPI.scheduledTests.getRunState(session.planId, session.runId)
    if (session.cancelled) return
    session.networkFailures = 0
    if (state?.status === 'completed') {
      await handleRunCompleted(session, state)
      return
    }
    if (state?.status === 'failed') {
      handleRunJobFailed(session, state?.error)
      return
    }
    scheduleRunPoll(session)
  } catch (error: any) {
    if (session.cancelled) return
    const status = errorStatus(error)
    if (status === 404) {
      // 服务重启或任务过期：明确提示并刷新一次结果，不无限轮询。
      endRunSession(session, {
        kind: 'expired',
        text: t('admin.scheduledTestCenter.runOutcomeExpired'),
        detail: t('admin.scheduledTestCenter.runExpired')
      })
      appStore.showError(t('admin.scheduledTestCenter.runExpired'))
      void refreshPlanResults(session.planId)
      return
    }
    session.networkFailures += 1
    console.warn(
      '[定时测试] 立即执行状态查询失败',
      session.planId,
      status ?? 'network',
      `${session.networkFailures}/${RUN_POLL_MAX_NETWORK_FAILURES}`
    )
    if (session.networkFailures >= RUN_POLL_MAX_NETWORK_FAILURES) {
      endRunSession(session, {
        kind: 'error',
        text: t('admin.scheduledTestCenter.runOutcomeError'),
        detail: t('admin.scheduledTestCenter.runPollNetworkFailed')
      })
      appStore.showError(t('admin.scheduledTestCenter.runPollNetworkFailed'))
      void refreshPlanResults(session.planId)
      return
    }
    scheduleRunPoll(session)
  }
}

/** completed：结果已保存；结果自身 status 为 failed 表示真实测试失败，仍需明确报错。 */
async function handleRunCompleted(session: PlanRunSession, state: ScheduledTestRunState) {
  const plan = plans.value.find((item) => item.id === session.planId)
  const label = plan ? `${plan.model_id}${plan.reasoning_effort ? ` · ${plan.reasoning_effort}` : ''}` : `#${session.planId}`
  const result = state.result
  const testFailed = result?.status === 'failed'
  const reason = result?.error_message || t('admin.scheduledTestCenter.runNoErrorDetail')

  // 先结束 loading 再刷新结果，用户不必等结果请求返回就能重试。
  endRunSession(
    session,
    testFailed
      ? {
          kind: 'test_failed',
          text: t('admin.scheduledTestCenter.runOutcomeTestFailed'),
          detail: reason
        }
      : { kind: 'success', text: t('admin.scheduledTestCenter.runOutcomeSuccess'), detail: label }
  )

  if (testFailed) {
    appStore.showError(t('admin.scheduledTestCenter.runTestFailed', { model: label, reason }))
  } else {
    appStore.showSuccess(t('admin.scheduledTestCenter.runSuccess', { model: label }))
  }
  await refreshPlanResults(session.planId)
}

/** job failed：系统未能执行或保存结果，与「测试本身失败」区分提示。 */
function handleRunJobFailed(session: PlanRunSession, error?: string) {
  const reason = error || t('admin.scheduledTestCenter.runNoErrorDetail')
  // 只记录计划与状态，不打印可能含敏感信息的后端错误原文。
  console.error('[定时测试] 立即执行任务失败', session.planId, session.runId ?? '')
  endRunSession(session, {
    kind: 'error',
    text: t('admin.scheduledTestCenter.runOutcomeError'),
    detail: reason
  })
  appStore.showError(t('admin.scheduledTestCenter.runJobFailed', { reason }))
  void refreshPlanResults(session.planId)
}

/**
 * 立即执行单条计划：只请求这条计划，不影响其启用状态与运行频率。
 * 同一计划同一时间只允许一次执行，点击后按钮立即 disable。
 */
async function runPlanNow(plan: ScheduledTestPlan) {
  // 立即执行是管理动作：普通用户即使通过控制台触达也不能发起 admin 请求。
  if (!canManage.value) return
  if (runSessions.has(plan.id)) return
  const session: PlanRunSession = {
    planId: plan.id,
    runId: null,
    startedAt: Date.now(),
    networkFailures: 0,
    timer: null,
    cancelled: false
  }
  runSessions.set(plan.id, session)
  runPhaseByPlanId[plan.id] = 'starting'
  delete runOutcomeByPlanId[plan.id]

  try {
    const accepted = await adminAPI.scheduledTests.runPlan(plan.id)
    if (session.cancelled) return
    session.runId = accepted?.run_id ?? ''
    runPhaseByPlanId[plan.id] = 'running'
    scheduleRunPoll(session)
  } catch (error: any) {
    if (session.cancelled) return
    const status = errorStatus(error)
    // 不打印请求体与凭据，只记录计划与错误码。
    console.error('[定时测试] 立即执行受理失败', plan.id, status ?? 'network')
    let message: string
    if (status === 409) {
      message = t('admin.scheduledTestCenter.runAlreadyRunning')
    } else if (status === 404) {
      message = t('admin.scheduledTestCenter.runPlanNotFound')
    } else if (status === 503) {
      message = t('admin.scheduledTestCenter.runBusy')
    } else {
      message = error?.message || t('admin.scheduledTestCenter.runStartFailed')
    }
    endRunSession(session, {
      kind: 'error',
      text: t('admin.scheduledTestCenter.runOutcomeError'),
      detail: message
    })
    // 409/503 是「没有开始」，不能报成功；统一用错误提示并恢复按钮。
    if (status === 409 || status === 503) {
      appStore.showWarning(message)
    } else {
      appStore.showError(message)
    }
  }
}


// 请求序号：切换题目/刷新/卸载时递增，旧请求返回后直接丢弃，避免覆盖新数据。
let loadSeq = 0

function accountPlatform(accountId: number): string | undefined {
  return accounts.value.find((account) => account.id === accountId)?.platform
}

/** 该行候选模型：只取本行账号的可用模型，图片题再按图片生成能力过滤，不与其它行合并。 */
function rowModelIds(row: PlanRowState): string[] {
  if (row.accountId === null) return []
  const platform = accountPlatform(row.accountId)
  return (modelsByAccount[row.accountId] ?? []).filter(
    (modelId) => !requireImageModel.value || isImageCapableModel(platform, modelId)
  )
}

function modelOptionsForRow(row: PlanRowState): Array<{ value: string; label: string }> {
  return [...rowModelIds(row)]
    .sort((a, b) => a.localeCompare(b))
    .map((modelId) => ({ value: modelId, label: modelDisplayNames[modelId] || modelId }))
}

function rowModelLoading(row: PlanRowState): boolean {
  return row.accountId !== null && loadingModelsFor.value.includes(row.accountId)
}

function rowModelError(row: PlanRowState): string {
  return row.accountId === null ? '' : modelErrors[row.accountId] ?? ''
}

/** 该账号没有可选的模型时给出具体原因，避免用户对着空下拉猜。 */
function rowModelEmptyHint(row: PlanRowState): string {
  if (row.accountId === null || rowModelLoading(row) || rowModelError(row)) return ''
  if (rowModelIds(row).length > 0) return ''
  return requireImageModel.value
    ? t('admin.scheduledTestCenter.noImageModel')
    : t('admin.scheduledTestCenter.modelsEmpty')
}

function rowModelPlaceholder(row: PlanRowState): string {
  if (row.accountId === null) return t('admin.scheduledTestCenter.selectAccountFirst')
  if (rowModelLoading(row)) return t('admin.scheduledTestCenter.modelsLoading')
  return t('admin.scheduledTestCenter.rowModelPlaceholder')
}

const rows = computed(() => buildAccountRows(plans.value, resultsByPlanId))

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
    questions.value = await fetchQuestions()
    console.info('[定时测试] 已加载题目', questions.value.length, '道')
  } catch (error) {
    console.error('[定时测试] 加载题库失败', error)
    questions.value = []
    questionError.value = t('admin.scheduledTestCenter.questionsLoadFailed')
  } finally {
    loadingQuestions.value = false
  }
}

/** 账号/模型只服务于管理员的建计划表单，普通用户不加载，避免调用 admin 账号接口。 */
async function loadAccounts() {
  if (!canManage.value) return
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
  if (!canManage.value) return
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

function findPlanRow(rowId: number): PlanRowState | undefined {
  return planRows.value.find((row) => row.id === rowId)
}

/** 切换账号：立即清空该行旧模型，只影响本行，并按需加载该账号可用模型。 */
function onRowAccountChange(rowId: number, value: string | number | boolean | null | undefined) {
  const row = findPlanRow(rowId)
  if (!row) return
  const nextId = typeof value === 'number' ? value : Number(value)
  row.accountId = value === null || value === '' || !Number.isFinite(nextId) ? null : nextId
  row.modelId = ''
  delete planRowIssues[rowId]
  if (row.accountId !== null) void loadModelsForAccounts([row.accountId])
}

function onRowModelChange(rowId: number, value: string | number | boolean | null | undefined) {
  const row = findPlanRow(rowId)
  if (!row) return
  row.modelId = value === null || value === undefined ? '' : String(value)
  delete planRowIssues[rowId]
}

function onRowReasoningChange(rowId: number, value: string | number | boolean | null | undefined) {
  const row = findPlanRow(rowId)
  if (!row) return
  row.reasoningEffort = value === null || value === undefined ? '' : String(value)
  delete planRowIssues[rowId]
}

function addPlanRow() {
  if (!canManage.value) return
  planRows.value = [...planRows.value, createPlanRow()]
}

function removePlanRow(rowId: number) {
  if (!canManage.value) return
  // 至少保留一行，避免表单变成没有任何输入项。
  if (planRows.value.length <= 1) return
  planRows.value = planRows.value.filter((row) => row.id !== rowId)
  delete planRowIssues[rowId]
}

function selectCronPreset(value: string) {
  cronMode.value = 'preset'
  cronPreset.value = value
}

function selectCronCustom() {
  cronMode.value = 'custom'
}

// 切到图片题后，把该行已不再可选的模型清空，避免提交非法组合。
watch(requireImageModel, () => {
  for (const row of planRows.value) {
    if (row.modelId && !rowModelIds(row).includes(row.modelId)) {
      row.modelId = ''
    }
  }
})

function selectTab(key: string) {
  if (activeTab.value === key) return
  activeTab.value = key
  void reloadAll()
}

function toggleCreateForm() {
  if (!canManage.value) return
  showCreateForm.value = !showCreateForm.value
  if (showCreateForm.value) {
    formError.value = ''
    createReport.value = null
    clearPlanRowIssues()
  }
}

function resetCreateForm() {
  showCreateForm.value = false
  formError.value = ''
  createReport.value = null
  clearPlanRowIssues()
  planRows.value = [createPlanRow()]
  cronMode.value = 'preset'
  cronPreset.value = SCHEDULED_TEST_CRON_PRESETS[0].value
  cronCustom.value = ''
  degradationEnabled.value = false
  degradationMatchText.value = ''
  degradationMatchMode.value = 'contains'
  degradationOnMismatch.value = false
}

async function reloadAll() {
  const seq = ++loadSeq
  loadingPlans.value = true
  planError.value = ''
  try {
    const loaded = await fetchPlans(activeQuestionId.value ?? undefined)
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
        const results = await fetchResults(plan.id, RESULT_LIMIT)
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
  if (!canManage.value) return
  formError.value = ''
  createReport.value = null
  clearPlanRowIssues()

  if (!activeQuestionId.value) {
    formError.value = t('admin.scheduledTestCenter.selectQuestionFirst')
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
  if (degradationTextMissing.value) {
    formError.value = t('admin.scheduledTestCenter.degradationMatchTextRequired')
    return
  }

  // 冻结提交瞬间的行配置：创建过程中即使表单被改动，也按本次快照逐条创建。
  const frozenRows = snapshotPlanRows(planRows.value)
  const frozenQuestionId = activeQuestionId.value
  const frozenCronExpression = cronExpression.value
  const frozenDegradationEnabled = degradationEnabled.value
  const frozenDegradationText = degradationMatchText.value
  const frozenDegradationMatchMode = degradationMatchMode.value
  const frozenDegradationOnMismatch = degradationOnMismatch.value
  const frozenRowIds = planRows.value.map((row) => row.id)
  const { requests, issues } = validatePlanRows(
    frozenRows,
    accounts.value.map((account) => ({
      id: account.id,
      name: account.name,
      platform: account.platform
    })),
    modelsByAccount,
    { requireImageModel: requireImageModel.value }
  )

  if (issues.length > 0) {
    // 行级问题按行标出，整体不提交，避免把空行/非法模型/重复三元组建成计划。
    for (const issue of issues) {
      const rowId = frozenRowIds[issue.rowNumber - 1]
      if (rowId !== undefined) planRowIssues[rowId] = planRowIssueText(issue)
    }
    formError.value = t('admin.scheduledTestCenter.rowIssuesSummary', { count: issues.length })
    return
  }
  if (requests.length === 0) {
    formError.value = t('admin.scheduledTestCenter.rowIssuesSummary', { count: 0 })
    return
  }

  creating.value = true
  createTotal.value = requests.length
  createProgress.value = 0
  const failures: Array<{ rowNumber: number; rowId: number; label: string; reason: string }> = []
  let success = 0
  const queue = [...requests]
  const worker = async () => {
    while (queue.length > 0) {
      const request = queue.shift()!
      try {
        await adminAPI.scheduledTests.create({
          account_id: request.accountId,
          model_id: request.modelId,
          cron_expression: frozenCronExpression,
          enabled: true,
          max_results: DEFAULT_MAX_RESULTS,
          test_question_id: frozenQuestionId,
          degradation_enabled: frozenDegradationEnabled,
          degradation_match_text: frozenDegradationEnabled ? frozenDegradationText : '',
          degradation_match_mode: frozenDegradationMatchMode,
          degradation_on_mismatch: frozenDegradationOnMismatch,
          ...(request.reasoningEffort ? { reasoning_effort: request.reasoningEffort } : {})
        })
        success += 1
      } catch (error: any) {
        failures.push({
          rowNumber: request.rowNumber,
          rowId: frozenRowIds[request.rowNumber - 1],
          label: `${request.accountName} · ${request.modelId}`,
          reason: error?.message || t('admin.scheduledTestCenter.createFailed')
        })
      } finally {
        createProgress.value += 1
      }
    }
  }

  try {
    await Promise.all(
      Array.from({ length: Math.min(CREATE_CONCURRENCY, requests.length) }, () => worker())
    )
  } finally {
    creating.value = false
  }

  // 只保留失败行：重试时不会把已成功的计划再创建一遍。
  if (failures.length > 0) {
    const failedRowIds = new Set(failures.map((failure) => failure.rowId))
    planRows.value = planRows.value.filter((row) => failedRowIds.has(row.id))
  }
  createReport.value = {
    success,
    failures: failures.map(({ rowNumber, label, reason }) => ({ rowNumber, label, reason }))
  }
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
  if (!canManage.value) return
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
  if (!canManage.value) return
  deletingPlan.value = plan
  showDeleteConfirm.value = true
}

function cancelDeletePlan() {
  showDeleteConfirm.value = false
  deletingPlan.value = null
}

async function handleDeletePlan() {
  if (!canManage.value) return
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

/** 收尾全部立即执行会话：清掉计时器并标记取消，之后不再查询执行状态。 */
function cancelRunSessions() {
  for (const session of runSessions.values()) {
    clearRunTimer(session)
    session.cancelled = true
  }
  runSessions.clear()
  for (const key of Object.keys(runPhaseByPlanId)) delete runPhaseByPlanId[Number(key)]
  for (const key of Object.keys(runOutcomeByPlanId)) delete runOutcomeByPlanId[Number(key)]
}

/**
 * 角色切换（管理员登出后变普通用户，或普通用户提权）时立刻收尾：
 * 停止全部立即执行轮询、清掉与旧角色绑定的账号/模型与表单状态，再按新角色重新加载数据，
 * 避免管理员登出后页面仍继续调用 /admin 接口。
 */
watch(canManage, (manageable) => {
  cancelRunSessions()
  resetCreateForm()
  updatingPlanIds.value = []
  if (!manageable) {
    // 只读视图不需要账号与模型：清空缓存，避免残留管理员数据
    accounts.value = []
    accountError.value = ''
    for (const key of Object.keys(modelsByAccount)) delete modelsByAccount[Number(key)]
    for (const key of Object.keys(modelErrors)) delete modelErrors[Number(key)]
    loadingModelsFor.value = []
  } else {
    void loadAccounts()
  }
  void loadQuestions()
  void reloadAll()
})

onMounted(async () => {
  await loadQuestions()
  if (canManage.value) await loadAccounts()
  await reloadAll()
})

onBeforeUnmount(() => {
  // 递增序号让在途请求失效，组件卸载后不再写入状态。
  loadSeq += 1
  // 立即执行的后台轮询同样收尾：清掉计时器并标记会话，卸载后不再写任何页面状态。
  cancelRunSessions()
})
</script>
