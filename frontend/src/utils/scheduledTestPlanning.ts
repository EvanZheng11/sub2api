/**
 * 定时测试页的纯逻辑工具。
 * 只做纯计算（cron 校验、模型能力判断、账号×模型组合、结果聚合与过滤、结果快照适配），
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

/** 参与「账号 × 模型」笛卡尔积的账号信息。 */
export interface PlanAccountInput {
  id: number
  name: string
  platform?: string
}

/** 一条待创建的计划组合。 */
export interface PlanCombination {
  accountId: number
  accountName: string
  modelId: string
}

/** 因模型在该账号不可用而被跳过的组合。 */
export interface SkippedCombination {
  accountId: number
  accountName: string
  modelId: string
  reason: 'model_unavailable' | 'image_model_required'
}

export interface BuildCombinationsResult {
  combinations: PlanCombination[]
  skipped: SkippedCombination[]
}

/**
 * 生成「账号 × 模型」组合。
 * 不把账号 A 独有的模型静默配置给账号 B：某账号缺少该模型时跳过并记录原因，
 * 图片题还要求模型具备图片生成能力。
 */
export function buildPlanCombinations(
  accounts: PlanAccountInput[],
  modelIds: string[],
  modelsByAccount: Record<number, string[]>,
  options: { requireImageModel?: boolean } = {}
): BuildCombinationsResult {
  const combinations: PlanCombination[] = []
  const skipped: SkippedCombination[] = []
  const requireImageModel = options.requireImageModel === true

  for (const account of accounts) {
    const available = new Set(modelsByAccount[account.id] ?? [])
    for (const modelId of modelIds) {
      if (!available.has(modelId)) {
        skipped.push({
          accountId: account.id,
          accountName: account.name,
          modelId,
          reason: 'model_unavailable'
        })
        continue
      }
      if (requireImageModel && !isImageCapableModel(account.platform, modelId)) {
        skipped.push({
          accountId: account.id,
          accountName: account.name,
          modelId,
          reason: 'image_model_required'
        })
        continue
      }
      combinations.push({ accountId: account.id, accountName: account.name, modelId })
    }
  }

  return { combinations, skipped }
}

/**
 * 页面使用的结果视图模型，字段与结果卡片/详情弹框的契约一致。
 * 页面把它传给 ScheduledTestResultCard / ScheduledTestResultDetailDialog。
 */
export interface ScheduledResultViewModel {
  id: number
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
