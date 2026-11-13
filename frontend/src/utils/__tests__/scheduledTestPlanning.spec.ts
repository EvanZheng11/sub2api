import { describe, expect, it } from 'vitest'

import type { ScheduledTestPlan, ScheduledTestResult } from '@/types'
import {
  adaptScheduledResult,
  buildAccountRows,
  filterEntriesByModels,
  isImageCapableModel,
  isValidCronExpression,
  snapshotPlanRows,
  validatePlanRows
} from '../scheduledTestPlanning'
import type { PlanRowDraft } from '../scheduledTestPlanning'

function makePlan(overrides: Partial<ScheduledTestPlan> = {}): ScheduledTestPlan {
  return {
    id: 1,
    account_id: 10,
    model_id: 'gpt-5.4',
    cron_expression: '*/30 * * * *',
    enabled: true,
    max_results: 100,
    auto_recover: false,
    last_run_at: null,
    next_run_at: null,
    created_at: '2026-11-01T00:00:00Z',
    updated_at: '2026-11-01T00:00:00Z',
    ...overrides
  }
}

function makeResult(overrides: Partial<ScheduledTestResult> = {}): ScheduledTestResult {
  return {
    id: 100,
    plan_id: 1,
    status: 'success',
    response_text: 'ok',
    error_message: '',
    latency_ms: 1200,
    started_at: '2026-11-13T01:00:00Z',
    finished_at: '2026-11-13T01:00:02Z',
    created_at: '2026-11-13T01:00:02Z',
    ...overrides
  }
}

describe('isValidCronExpression', () => {
  it('接受标准 5 段 cron 与预设', () => {
    expect(isValidCronExpression('*/30 * * * *')).toBe(true)
    expect(isValidCronExpression('0 9 * * 1')).toBe(true)
    expect(isValidCronExpression('0 9,18 1-15 1-12 0-7')).toBe(true)
    expect(isValidCronExpression('  0   */6   *   *   *  ')).toBe(true)
  })

  it('拒绝段数不对或字段越界的表达式', () => {
    expect(isValidCronExpression('')).toBe(false)
    expect(isValidCronExpression('*/30 * * *')).toBe(false)
    expect(isValidCronExpression('*/30 * * * * *')).toBe(false)
    expect(isValidCronExpression('60 * * * *')).toBe(false)
    expect(isValidCronExpression('* 24 * * *')).toBe(false)
    expect(isValidCronExpression('* * 0 * *')).toBe(false)
    expect(isValidCronExpression('* * * 13 *')).toBe(false)
    expect(isValidCronExpression('* * * * 8')).toBe(false)
    expect(isValidCronExpression('*/0 * * * *')).toBe(false)
    expect(isValidCronExpression('5-1 * * * *')).toBe(false)
    expect(isValidCronExpression('a * * * *')).toBe(false)
  })
})

describe('isImageCapableModel', () => {
  it('按平台判定图片生成模型', () => {
    expect(isImageCapableModel('grok', 'grok-imagine')).toBe(true)
    expect(isImageCapableModel('grok', 'grok-imagine-image-1')).toBe(true)
    expect(isImageCapableModel('grok', 'grok-4')).toBe(false)
    expect(isImageCapableModel('openai', 'gpt-image-1')).toBe(true)
    expect(isImageCapableModel('openai', 'gpt-5.4')).toBe(false)
    expect(isImageCapableModel('gemini', 'gemini-2.5-flash-image')).toBe(true)
    expect(isImageCapableModel('gemini', 'gemini-2.5-pro')).toBe(false)
    expect(isImageCapableModel(undefined, 'gpt-image-1')).toBe(false)
  })
})

describe('validatePlanRows', () => {
  const accounts = [
    { id: 1, name: '账号甲', platform: 'openai' },
    { id: 2, name: '账号乙', platform: 'openai' }
  ]
  const modelsByAccount = {
    1: ['gpt-5.4', 'gpt-5.4-mini'],
    2: ['gpt-5.4']
  }

  function draft(overrides: Partial<PlanRowDraft> = {}): PlanRowDraft {
    return { accountId: 1, modelId: 'gpt-5.4', reasoningEffort: '', ...overrides }
  }

  it('每行只产出自己绑定的一个账号与一个模型，不做并集或笛卡尔积', () => {
    const { requests, issues } = validatePlanRows(
      [draft({ accountId: 1, modelId: 'gpt-5.4', reasoningEffort: 'high' }), draft({ accountId: 2, modelId: 'gpt-5.4', reasoningEffort: 'low' })],
      accounts,
      modelsByAccount
    )
    expect(issues).toEqual([])
    expect(requests).toEqual([
      {
        rowNumber: 1,
        accountId: 1,
        accountName: '账号甲',
        modelId: 'gpt-5.4',
        reasoningEffort: 'high'
      },
      {
        rowNumber: 2,
        accountId: 2,
        accountName: '账号乙',
        modelId: 'gpt-5.4',
        reasoningEffort: 'low'
      }
    ])
  })

  it('同账号多行可用不同模型与不同强度', () => {
    const { requests, issues } = validatePlanRows(
      [
        draft({ accountId: 1, modelId: 'gpt-5.4', reasoningEffort: 'high' }),
        draft({ accountId: 1, modelId: 'gpt-5.4-mini', reasoningEffort: 'low' })
      ],
      accounts,
      modelsByAccount
    )
    expect(issues).toEqual([])
    expect(requests.map((request) => `${request.accountId}:${request.modelId}:${request.reasoningEffort}`)).toEqual([
      '1:gpt-5.4:high',
      '1:gpt-5.4-mini:low'
    ])
  })

  it('账号为空、模型为空、模型不属于该账号都按行拒绝', () => {
    const { requests, issues } = validatePlanRows(
      [
        draft({ accountId: null }),
        draft({ modelId: '  ' }),
        draft({ accountId: 2, modelId: 'gpt-5.4-mini' }),
        draft({ accountId: 1, modelId: 'gpt-5.4' })
      ],
      accounts,
      modelsByAccount
    )
    expect(issues.map((issue) => `${issue.rowNumber}:${issue.kind}`)).toEqual([
      '1:account_required',
      '2:model_required',
      '3:model_unavailable'
    ])
    expect(requests).toHaveLength(1)
    expect(requests[0].rowNumber).toBe(4)
  })

  it('完整三元组重复时拒绝后面的行并指向先出现的行', () => {
    const { requests, issues } = validatePlanRows(
      [
        draft({ accountId: 1, modelId: 'gpt-5.4', reasoningEffort: 'high' }),
        draft({ accountId: 1, modelId: 'gpt-5.4', reasoningEffort: 'high' }),
        draft({ accountId: 1, modelId: 'gpt-5.4', reasoningEffort: 'low' })
      ],
      accounts,
      modelsByAccount
    )
    expect(issues).toEqual([{ rowNumber: 2, kind: 'duplicate', duplicateOfRowNumber: 1 }])
    expect(requests.map((request) => request.reasoningEffort)).toEqual(['high', 'low'])
  })

  it('图片题要求该行的模型具备图片生成能力', () => {
    const imageModels = { 1: ['gpt-5.4', 'gpt-image-1'], 2: ['gpt-5.4'] }
    const { requests, issues } = validatePlanRows(
      [draft({ accountId: 1, modelId: 'gpt-5.4' }), draft({ accountId: 1, modelId: 'gpt-image-1' })],
      accounts,
      imageModels,
      { requireImageModel: true }
    )
    expect(issues).toEqual([{ rowNumber: 1, kind: 'model_unavailable' }])
    expect(requests.map((request) => request.modelId)).toEqual(['gpt-image-1'])
  })

  it('模型 id 前后空格被裁掉后再校验', () => {
    const { requests } = validatePlanRows([draft({ modelId: ' gpt-5.4 ' })], accounts, modelsByAccount)
    expect(requests[0].modelId).toBe('gpt-5.4')
  })
})

describe('snapshotPlanRows', () => {
  it('冻结提交瞬间的行配置，之后的编辑不影响快照', () => {
    const rows: PlanRowDraft[] = [
      { accountId: 1, modelId: 'gpt-5.4', reasoningEffort: 'high' }
    ]
    const snapshot = snapshotPlanRows(rows)
    rows[0].accountId = 2
    rows[0].modelId = 'gpt-5.4-mini'
    rows[0].reasoningEffort = 'low'
    expect(snapshot).toEqual([{ accountId: 1, modelId: 'gpt-5.4', reasoningEffort: 'high' }])
  })
})

describe('adaptScheduledResult', () => {
  it('优先使用结果自身的快照字段，不被计划当前思考强度覆盖', () => {
    const plan = makePlan({ model_id: 'gpt-5.4', reasoning_effort: 'high' })
    const result = makeResult({ model_id: 'gpt-5.4-mini', reasoning_effort: 'low' })
    const view = adaptScheduledResult(result, plan)
    expect(view.model_id).toBe('gpt-5.4-mini')
    expect(view.reasoning_effort).toBe('low')
  })

  it('旧结果缺少快照字段时回退到计划值', () => {
    const plan = makePlan({ model_id: 'gpt-5.4', reasoning_effort: 'medium' })
    const view = adaptScheduledResult(makeResult(), plan)
    expect(view.model_id).toBe('gpt-5.4')
    expect(view.reasoning_effort).toBe('medium')
  })

  it('默认档位的空字符串也是执行快照，不被计划的新档位覆盖', () => {
    const plan = makePlan({ reasoning_effort: 'high' })
    const view = adaptScheduledResult(makeResult({ reasoning_effort: '' }), plan)
    expect(view.reasoning_effort).toBe('')
  })

  it('保留媒体附件', () => {
    const view = adaptScheduledResult(
      makeResult({ media: [{ type: 'image', url: 'https://example.com/a.png', mime_type: 'image/png' }] })
    )
    expect(view.media).toEqual([
      { type: 'image', url: 'https://example.com/a.png', mime_type: 'image/png' }
    ])
  })
})

describe('buildAccountRows', () => {
  it('同一账号的多个计划结果聚合成一行，并按时间倒序', () => {
    const plans = [
      makePlan({ id: 1, account_id: 10, model_id: 'gpt-5.4', account_name: '账号甲' }),
      makePlan({ id: 2, account_id: 10, model_id: 'gpt-5.4-mini', account_name: '账号甲' }),
      makePlan({ id: 3, account_id: 20, model_id: 'gpt-5.4', account_name: '账号乙' })
    ]
    const rows = buildAccountRows(plans, {
      1: [makeResult({ id: 101, plan_id: 1, started_at: '2026-11-13T01:00:00Z' })],
      2: [makeResult({ id: 201, plan_id: 2, started_at: '2026-11-13T03:00:00Z' })],
      3: []
    })

    expect(rows).toHaveLength(2)
    const first = rows[0]
    expect(first.accountId).toBe(10)
    expect(first.plans).toHaveLength(2)
    expect(first.entries.map((entry) => entry.view.id)).toEqual([201, 101])
    expect(first.modelIds).toEqual(['gpt-5.4', 'gpt-5.4-mini'])
  })

  it('缺少结果数据的计划仍保留在行内', () => {
    const rows = buildAccountRows([makePlan({ id: 7, account_id: 30, account_name: '账号丙' })], {})
    expect(rows).toHaveLength(1)
    expect(rows[0].plans).toHaveLength(1)
    expect(rows[0].entries).toEqual([])
  })
})

describe('filterEntriesByModels', () => {
  const rows = buildAccountRows(
    [
      makePlan({ id: 1, account_id: 10, model_id: 'gpt-5.4', account_name: '账号甲' }),
      makePlan({ id: 2, account_id: 10, model_id: 'gpt-5.4-mini', account_name: '账号甲' })
    ],
    {
      1: [makeResult({ id: 101, plan_id: 1 })],
      2: [makeResult({ id: 201, plan_id: 2 })]
    }
  )
  const entries = rows[0].entries

  it('未选模型时不过滤', () => {
    expect(filterEntriesByModels(entries, [])).toHaveLength(2)
  })

  it('支持多选模型过滤', () => {
    expect(filterEntriesByModels(entries, ['gpt-5.4']).map((entry) => entry.view.id)).toEqual([101])
    expect(filterEntriesByModels(entries, ['gpt-5.4', 'gpt-5.4-mini'])).toHaveLength(2)
    expect(filterEntriesByModels(entries, ['other-model'])).toHaveLength(0)
  })
})
