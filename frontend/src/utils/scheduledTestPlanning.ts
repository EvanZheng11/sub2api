/**
 * 定时测试页的纯逻辑工具。
 * 只做纯计算（cron 校验、模型能力判断、逐条配置行校验、结果聚合与过滤、结果快照适配），
 * 不发起请求、不依赖组件，便于单测覆盖。
 */

import type { ScheduledTestPlan, ScheduledTestResult } from '@/types'

/** 常用频率预设；自定义仍可填写标准 5 段 cron。 */
export interface ScheduledTestCronPreset {
  value: string
  labelKey: string
}

export const SCHEDULED_TEST_CRON_PRESETS: ScheduledTestCronPreset[] = [
  { value: '*/30 * * * *', labelKey: 'admin.scheduledTestCenter.frequency.presetEvery30Minutes' },
  { value: '0 * * * *', labelKey: 'admin.scheduledTestCenter.frequency.presetHourly' },
  { value: '0 */6 * * *', labelKey: 'admin.scheduledTestCenter.frequency.presetEvery6Hours' },
  { value: '0 9 * * *', labelKey: 'admin.scheduledTestCenter.frequency.presetDaily9' },
  { value: '0 9 * * 1', labelKey: 'admin.scheduledTestCenter.frequency.presetWeeklyMonday9' }
]

const CRON_FIELD_LIMITS: Array<[number, number]> = [
  [0, 59], // 分钟
  [0, 23], // 小时
  [1, 31], // 日
  [1, 12], // 月
  [0, 7] // 星期（0 与 7 都是周日）
]

function isValidCronField(field: string, min: number, max: number): boolean {
  for (const part of field.split(',')) {
    if (!part) return false
    const [rangePart, stepPart, ...rest] = part.split('/')
    if (rest.length > 0) return false
    if (stepPart !== undefined) {
      if (!/^\d+$/.test(stepPart)) return false
      const step = Number(stepPart)
      if (step < 1 || step > max) return false
    }
    if (rangePart === '*') continue
    const rangeMatch = /^(\d+)(?:-(\d+))?$/.exec(rangePart)
    if (!rangeMatch) return false
    const start = Number(rangeMatch[1])
    const end = rangeMatch[2] ? Number(rangeMatch[2]) : start
    if (start < min || start > max) return false
    if (end < min || end > max || end < start) return false
  }
  return true
}

/** 校验标准 5 段 cron（分钟 小时 日 月 星期），不接受 6/7 段。 */
export function isValidCronExpression(expression: string): boolean {
  const fields = expression.trim().split(/\s+/)
  if (fields.length !== 5) return false
  return fields.every((field, index) => {
    const [min, max] = CRON_FIELD_LIMITS[index]
    return isValidCronField(field, min, max)
  })
}

/**
 * 判断模型是否为图片生成模型。
 * 与账号测试弹框的判定保持一致：Grok 想象系、OpenAI gpt-image-*、Gemini 带 -image 的模型。
 */
export function isImageCapableModel(platform: string | undefined, modelId: string): boolean {
  const id = (modelId || '').toLowerCase()
  if (!id) return false
  const normalizedPlatform = (platform || '').toLowerCase()
  if (normalizedPlatform === 'grok') {
    return (
      id === 'grok-imagine' ||
      id === 'grok-imagine-edit' ||
      id.startsWith('grok-imagine-image')
    )
  }
  if (normalizedPlatform === 'openai') return id.startsWith('gpt-image-')
  if (normalizedPlatform === 'gemini' || normalizedPlatform === 'antigravity') {
    return id.startsWith('gemini-') && id.includes('-image')
  }
  return false
}

/** 选择账号时需要的账号信息。 */
export interface PlanAccountRef {
  id: number
  name: string
  platform?: string
}

/**
 * 一条待创建配置的草稿：一个账号 → 该账号的一个模型 → 该行的思考强度。
 * 三者一对一绑定，不做账号与模型的并集或笛卡尔积。
 */
export interface PlanRowDraft {
  accountId: number | null
  modelId: string
  reasoningEffort: string
}

/** 行级校验问题；rowNumber 从 1 开始，便于直接提示「第 N 条配置」。 */
export interface PlanRowIssue {
  rowNumber: number
  kind: 'account_required' | 'model_required' | 'model_unavailable' | 'duplicate'
  /** 重复时指向先出现的那一行 */
  duplicateOfRowNumber?: number
}

/** 校验通过、可直接用于创建请求的一行配置。 */
export interface PlanRowRequest {
  rowNumber: number
  accountId: number
  accountName: string
  modelId: string
  reasoningEffort: string
}

export interface ValidatePlanRowsResult {
  requests: PlanRowRequest[]
  issues: PlanRowIssue[]
}

/** 复制行配置草稿，供提交时冻结快照（之后的编辑不影响本次提交）。 */
export function snapshotPlanRows(rows: PlanRowDraft[]): PlanRowDraft[] {
  return rows.map((row) => ({
    accountId: row.accountId,
    modelId: row.modelId,
    reasoningEffort: row.reasoningEffort
  }))
}

/**
 * 校验逐条配置行并生成创建请求。
 * 每行只绑定自己的账号与模型：账号缺失、模型未选、模型不在该账号可用范围内、
 * 图片题模型不具备图片能力、以及完全相同的三元组重复，都按行报出问题并阻止提交。
 */
export function validatePlanRows(
  rows: PlanRowDraft[],
  accounts: PlanAccountRef[],
  modelsByAccount: Record<number, string[]>,
  options: { requireImageModel?: boolean } = {}
): ValidatePlanRowsResult {
  const accountById = new Map(accounts.map((account) => [account.id, account]))
  const requireImageModel = options.requireImageModel === true
  const requests: PlanRowRequest[] = []
  const issues: PlanRowIssue[] = []
  // 完整三元组去重：避免同一账号、模型、强度被误建成多个计划。
  const seenTriples = new Map<string, number>()

  rows.forEach((row, index) => {
    const rowNumber = index + 1
    const account = row.accountId === null ? undefined : accountById.get(row.accountId)
    if (!account) {
      issues.push({ rowNumber, kind: 'account_required' })
      return
    }
    const modelId = row.modelId.trim()
    if (!modelId) {
      issues.push({ rowNumber, kind: 'model_required' })
      return
    }
    const available = modelsByAccount[account.id] ?? []
    const usable =
      available.includes(modelId) &&
      (!requireImageModel || isImageCapableModel(account.platform, modelId))
    if (!usable) {
      issues.push({ rowNumber, kind: 'model_unavailable' })
      return
    }

    const tripleKey = `${account.id}\u0000${modelId}\u0000${row.reasoningEffort}`
    const duplicateOfRowNumber = seenTriples.get(tripleKey)
    if (duplicateOfRowNumber !== undefined) {
      issues.push({ rowNumber, kind: 'duplicate', duplicateOfRowNumber })
      return
    }
    seenTriples.set(tripleKey, rowNumber)
    requests.push({
      rowNumber,
      accountId: account.id,
      accountName: account.name,
      modelId,
      reasoningEffort: row.reasoningEffort
    })
  })

  return { requests, issues }
}

/**
 * 页面使用的结果视图模型，字段与结果卡片/详情弹框的契约一致。
 * 页面把它传给 ScheduledTestResultCard / ScheduledTestResultDetailDialog。
 */
export interface ScheduledResultViewModel {
  id: number
  question_prompt?: string
  status: string
  response_text: string
  error_message: string
  latency_ms: number
  started_at: string
  finished_at: string
  model_id: string
  reasoning_effort: string
  media?: Array<{ type: 'image' | 'audio' | 'video'; url: string; mime_type?: string }>
}

/**
 * 把接口结果适配成卡片视图。
 * 优先使用结果自带的快照字段（model_id / reasoning_effort），缺失时才回退到计划当前值，
 * 避免用计划的最新思考强度覆盖历史记录。
 */
export function adaptScheduledResult(
  result: ScheduledTestResult,
  plan?: ScheduledTestPlan | null
): ScheduledResultViewModel {
  return {
    id: result.id,
    question_prompt: result.question_prompt,
    status: result.status ?? '',
    response_text: result.response_text ?? '',
    error_message: result.error_message ?? '',
    latency_ms: Number(result.latency_ms) || 0,
    started_at: result.started_at ?? '',
    finished_at: result.finished_at ?? '',
    model_id: result.model_id || plan?.model_id || '',
    reasoning_effort: result.reasoning_effort ?? plan?.reasoning_effort ?? '',
    media: result.media ?? undefined
  }
}

/** 结果行内的一条结果（带所属计划，便于展示计划信息）。 */
export interface ScheduledResultEntry {
  planId: number
  view: ScheduledResultViewModel
  startedAt: number
}

/** 同一账号的所有计划结果聚合成一行。 */
export interface ScheduledAccountRow {
  accountId: number
  accountName: string
  plans: ScheduledTestPlan[]
  entries: ScheduledResultEntry[]
  modelIds: string[]
}

function startedAtValue(view: ScheduledResultViewModel): number {
  const raw = view.started_at || view.finished_at
  const time = raw ? Date.parse(raw) : NaN
  return Number.isFinite(time) ? time : 0
}

/**
 * 按账号聚合计划与其结果：一个账号一行，行内结果按开始时间倒序（新的在前）。
 * resultsByPlanId 中缺失的计划按「暂无结果」处理，不影响其它计划展示。
 */
export function buildAccountRows(
  plans: ScheduledTestPlan[],
  resultsByPlanId: Record<number, ScheduledTestResult[] | undefined>
): ScheduledAccountRow[] {
  const rows = new Map<number, ScheduledAccountRow>()

  for (const plan of plans) {
    const accountId = plan.account_id
    let row = rows.get(accountId)
    if (!row) {
      row = {
        accountId,
        accountName: plan.account_name || `#${accountId}`,
        plans: [],
        entries: [],
        modelIds: []
      }
      rows.set(accountId, row)
    }
    row.plans.push(plan)
    if (plan.model_id && !row.modelIds.includes(plan.model_id)) {
      row.modelIds.push(plan.model_id)
    }

    const results = resultsByPlanId[plan.id] ?? []
    for (const result of results) {
      const view = adaptScheduledResult(result, plan)
      row.entries.push({ planId: plan.id, view, startedAt: startedAtValue(view) })
      if (view.model_id && !row.modelIds.includes(view.model_id)) {
        row.modelIds.push(view.model_id)
      }
    }
  }

  for (const row of rows.values()) {
    row.entries.sort((a, b) => b.startedAt - a.startedAt || b.view.id - a.view.id)
    row.modelIds.sort((a, b) => a.localeCompare(b))
  }

  return [...rows.values()].sort((a, b) => a.accountName.localeCompare(b.accountName))
}

/** 行级模型多选过滤：selectedModelIds 为空表示不过滤。 */
export function filterEntriesByModels(
  entries: ScheduledResultEntry[],
  selectedModelIds: string[]
): ScheduledResultEntry[] {
  if (selectedModelIds.length === 0) return entries
  const selected = new Set(selectedModelIds)
  return entries.filter((entry) => selected.has(entry.view.model_id))
}
