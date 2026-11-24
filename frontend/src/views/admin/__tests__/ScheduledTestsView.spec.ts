import { flushPromises, mount } from '@vue/test-utils'
import { beforeEach, describe, expect, it, vi } from 'vitest'

import type { ScheduledTestPlan, ScheduledTestResult } from '@/types'
import ScheduledTestsView from '@/views/admin/ScheduledTestsView.vue'

// 定时测试页关键交互：题目 Tab、行级模型过滤、建计划请求（含部分失败）、异步竞态。
// 结果卡片/详情弹框由并行任务实现，这里整体 mock 集成点，页面契约通过 props 断言。

const {
  listQuestions,
  listAccounts,
  getAvailableModels,
  listPlans,
  listResults,
  createPlan,
  updatePlan,
  deletePlan,
  showSuccess,
  showError,
  showWarning
} = vi.hoisted(() => ({
  listQuestions: vi.fn(),
  listAccounts: vi.fn(),
  getAvailableModels: vi.fn(),
  listPlans: vi.fn(),
  listResults: vi.fn(),
  createPlan: vi.fn(),
  updatePlan: vi.fn(),
  deletePlan: vi.fn(),
  showSuccess: vi.fn(),
  showError: vi.fn(),
  showWarning: vi.fn()
}))

vi.mock('@/views/admin/scheduledTests/resultComponents', () => ({
  ScheduledTestResultCard: {
    name: 'ScheduledTestResultCard',
    props: { result: { type: Object, required: true } },
    emits: ['inspect'],
    template:
      '<div class="result-card" :data-model="result.model_id" :data-effort="result.reasoning_effort" :data-result-id="result.id" />'
  },
  ScheduledTestResultDetailDialog: {
    name: 'ScheduledTestResultDetailDialog',
    props: { show: { type: Boolean, default: false }, result: { type: Object, default: null } },
    emits: ['close'],
    template: '<div v-if="show" class="detail-dialog" />'
  }
}))

vi.mock('@/api/admin', () => ({
  adminAPI: {
    testQuestions: { list: listQuestions },
    accounts: { list: listAccounts, getAvailableModels },
    scheduledTests: {
      listPlans,
      listResults,
      create: createPlan,
      update: updatePlan,
      delete: deletePlan
    }
  }
}))

vi.mock('@/stores/app', () => ({
  useAppStore: () => ({ showSuccess, showError, showWarning })
}))

// 本文件覆盖管理员的完整能力：默认以管理员身份挂载页面。
vi.mock('@/stores/auth', () => ({
  useAuthStore: () => ({ isAdmin: true })
}))

vi.mock('vue-i18n', async () => {
  const actual = await vi.importActual<typeof import('vue-i18n')>('vue-i18n')
  return {
    ...actual,
    useI18n: () => ({
      t: (key: string, params?: Record<string, unknown>) =>
        params ? `${key}:${JSON.stringify(params)}` : key
    })
  }
})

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
    test_question_id: 5,
    reasoning_effort: 'medium',
    account_name: '账号甲',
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
    model_id: 'gpt-5.4',
    reasoning_effort: 'medium',
    ...overrides
  }
}

const questions = [
  { id: 5, title: '文本题A', prompt: 'p', type: 'text', created_at: '', updated_at: '' },
  { id: 6, title: '文本题B', prompt: 'p', type: 'text', created_at: '', updated_at: '' }
]

function mountView() {
  return mount(ScheduledTestsView, {
    global: {
      stubs: {
        AppLayout: { template: '<div><slot /></div>' },
        Icon: { template: '<i />' },
        Select: {
          name: 'Select',
          props: ['modelValue', 'options', 'id'],
          template: '<div class="select-stub" />'
        },
        Toggle: {
          name: 'Toggle',
          props: ['modelValue', 'disabled'],
          emits: ['update:modelValue'],
          template: '<button class="toggle-stub" @click="$emit(\'update:modelValue\', !modelValue)" />'
        },
        ConfirmDialog: {
          name: 'ConfirmDialog',
          props: ['show', 'title', 'message', 'confirmText', 'cancelText', 'danger'],
          emits: ['confirm', 'cancel'],
          template: '<div v-if="show" class="confirm-stub" />'
        }
      }
    }
  })
}

// 新建计划要求先选中具体题目：挂载后切到题目 Tab。
async function mountWithQuestion() {
  const wrapper = mountView()
  await settle()
  await wrapper.findAll('[role="tab"]')[1].trigger('click')
  await settle()
  return wrapper
}

async function settle() {
  await flushPromises()
  await flushPromises()
  await flushPromises()
}

function findButtonByText(wrapper: ReturnType<typeof mountView>, text: string) {
  return wrapper.findAll('button').find((button) => button.text().includes(text))
}

beforeEach(() => {
  vi.clearAllMocks()
  listQuestions.mockResolvedValue(questions)
  listAccounts.mockResolvedValue({
    items: [
      { id: 10, name: '账号甲', platform: 'openai' },
      { id: 20, name: '账号乙', platform: 'openai' }
    ],
    total: 2,
    page: 1,
    page_size: 500,
    pages: 1
  })
  getAvailableModels.mockResolvedValue([
    { id: 'gpt-5.4', display_name: 'GPT-5.4', type: 'model', created_at: '' },
    { id: 'gpt-5.4-mini', display_name: 'GPT-5.4 mini', type: 'model', created_at: '' }
  ])
  listPlans.mockResolvedValue([])
  listResults.mockResolvedValue([])
  createPlan.mockResolvedValue({})
  updatePlan.mockResolvedValue({})
  deletePlan.mockResolvedValue(undefined)
})

describe('定时测试页 - 题目 Tab', () => {
  it('渲染全部与各题目 Tab，切换题目时按题目请求计划', async () => {
    listPlans.mockResolvedValue([])
    const wrapper = mountView()
    await settle()

    const tabs = wrapper.findAll('[role="tab"]')
    expect(tabs).toHaveLength(3)
    expect(tabs[0].text()).toBe('admin.scheduledTestCenter.tabs.all')
    expect(tabs[1].text()).toBe('文本题A')

    // 首屏默认「全部」：不传题目过滤
    expect(listPlans).toHaveBeenCalledTimes(1)
    expect(listPlans.mock.calls[0][0]).toBeUndefined()

    await tabs[1].trigger('click')
    await settle()

    expect(listPlans).toHaveBeenCalledTimes(2)
    expect(listPlans.mock.calls[1][0]).toBe(5)
    expect(wrapper.findAll('[role="tab"]')[1].attributes('aria-selected')).toBe('true')
  })
})

describe('定时测试页 - 行聚合与模型过滤', () => {
  it('同账号多计划结果聚合成一行，行级模型多选过滤生效', async () => {
    listPlans.mockResolvedValue([
      makePlan({ id: 1, account_id: 10, model_id: 'gpt-5.4', account_name: '账号甲' }),
      makePlan({ id: 2, account_id: 10, model_id: 'gpt-5.4-mini', account_name: '账号甲' }),
      makePlan({ id: 3, account_id: 20, model_id: 'gpt-5.4', account_name: '账号乙' })
    ])
    listResults.mockImplementation((planId: number) => {
      if (planId === 1) return Promise.resolve([makeResult({ id: 101, plan_id: 1, model_id: 'gpt-5.4' })])
      if (planId === 2) return Promise.resolve([makeResult({ id: 201, plan_id: 2, model_id: 'gpt-5.4-mini' })])
      return Promise.resolve([])
    })

    const wrapper = mountView()
    await settle()

    const rows = wrapper.findAll('[data-testid^="account-row-"]')
    expect(rows).toHaveLength(2)
    const firstRow = wrapper.find('[data-testid="account-row-10"]')
    expect(firstRow.findAll('.result-card')).toHaveLength(2)

    // 行级模型筛选：只选 gpt-5.4 后行内只剩该模型的结果
    await wrapper.find('[data-testid="row-model-10-gpt-5.4"]').trigger('click')
    await settle()
    const cards = wrapper.find('[data-testid="account-row-10"]').findAll('.result-card')
    expect(cards).toHaveLength(1)
    expect(cards[0].attributes('data-model')).toBe('gpt-5.4')

    // 取消筛选恢复全部
    await wrapper.find('[data-testid="row-model-10-gpt-5.4"]').trigger('click')
    await settle()
    expect(wrapper.find('[data-testid="account-row-10"]').findAll('.result-card')).toHaveLength(2)
  })

  it('结果卡片使用结果自身的模型与思考强度快照，而不是计划当前值', async () => {
    listPlans.mockResolvedValue([
      makePlan({ id: 1, account_id: 10, model_id: 'gpt-5.4', reasoning_effort: 'high' })
    ])
    listResults.mockResolvedValue([
      makeResult({ id: 101, plan_id: 1, model_id: 'gpt-5.4-mini', reasoning_effort: 'low' })
    ])

    const wrapper = mountView()
    await settle()

    const card = wrapper.find('.result-card')
    expect(card.attributes('data-model')).toBe('gpt-5.4-mini')
    expect(card.attributes('data-effort')).toBe('low')
  })

  it('结果加载失败时行内显示可诊断信息', async () => {
    listPlans.mockResolvedValue([makePlan({ id: 1, account_id: 10 })])
    listResults.mockRejectedValue(new Error('结果接口 500'))

    const wrapper = mountView()
    await settle()

    expect(wrapper.text()).toContain('结果接口 500')
  })
})

describe('定时测试页 - 建计划请求', () => {
  type Wrapper = ReturnType<typeof mountView>

  async function openForm(wrapper: Wrapper) {
    await findButtonByText(wrapper, 'admin.scheduledTestCenter.createPlan')!.trigger('click')
    await settle()
  }

  // 表单里的 Select 被 stub，直接按行 id 取组件并驱动 v-model。
  function rowSelect(wrapper: Wrapper, kind: 'account' | 'model' | 'reasoning', index: number) {
    const select = wrapper
      .findAllComponents({ name: 'Select' })
      .find((item) => item.props('id') === `plan-row-${kind}-${index}`)
    if (!select) throw new Error(`未找到第 ${index} 行的 ${kind} 下拉`)
    return select
  }

  async function setRowAccount(wrapper: Wrapper, index: number, accountId: number | null) {
    await rowSelect(wrapper, 'account', index).vm.$emit('update:modelValue', accountId)
    await settle()
  }

  async function setRowModel(wrapper: Wrapper, index: number, modelId: string) {
    await rowSelect(wrapper, 'model', index).vm.$emit('update:modelValue', modelId)
    await settle()
  }

  async function setRowReasoning(wrapper: Wrapper, index: number, effort: string) {
    await rowSelect(wrapper, 'reasoning', index).vm.$emit('update:modelValue', effort)
    await settle()
  }

  async function addRow(wrapper: Wrapper) {
    await wrapper.find('[data-testid="add-plan-row"]').trigger('click')
    await settle()
  }

  async function fillRow(
    wrapper: Wrapper,
    index: number,
    accountId: number,
    modelId: string,
    effort = ''
  ) {
    await setRowAccount(wrapper, index, accountId)
    await setRowModel(wrapper, index, modelId)
    if (effort) await setRowReasoning(wrapper, index, effort)
  }

  async function submit(wrapper: Wrapper) {
    await findButtonByText(wrapper, 'admin.scheduledTestCenter.submit')!.trigger('click')
    await settle()
  }

  it('两行各自绑定账号、模型与强度时只创建两条计划，不做并集或笛卡尔积', async () => {
    const wrapper = await mountWithQuestion()
    await openForm(wrapper)

    await fillRow(wrapper, 0, 10, 'gpt-5.4', 'high')
    await addRow(wrapper)
    await fillRow(wrapper, 1, 20, 'gpt-5.4-mini', 'low')

    await submit(wrapper)

    expect(createPlan).toHaveBeenCalledTimes(2)
    const payloads = createPlan.mock.calls.map((call) => call[0])
    expect(payloads).toEqual([
      expect.objectContaining({
        account_id: 10,
        model_id: 'gpt-5.4',
        reasoning_effort: 'high',
        cron_expression: '*/30 * * * *',
        test_question_id: 5,
        enabled: true
      }),
      expect.objectContaining({
        account_id: 20,
        model_id: 'gpt-5.4-mini',
        reasoning_effort: 'low',
        cron_expression: '*/30 * * * *',
        test_question_id: 5,
        enabled: true
      })
    ])
    expect(showSuccess).toHaveBeenCalled()
  })

  it('每行强度独立，默认档位不发送 reasoning_effort', async () => {
    const wrapper = await mountWithQuestion()
    await openForm(wrapper)

    await fillRow(wrapper, 0, 10, 'gpt-5.4', 'medium')
    await addRow(wrapper)
    await fillRow(wrapper, 1, 20, 'gpt-5.4')

    await submit(wrapper)

    expect(createPlan).toHaveBeenCalledTimes(2)
    const [first, second] = createPlan.mock.calls.map((call) => call[0])
    expect(first.reasoning_effort).toBe('medium')
    expect('reasoning_effort' in second).toBe(false)
  })

  it('降智判定开关与匹配文本随建计划提交，默认包含+命中，开了但未填则拦下', async () => {
    const wrapper = await mountWithQuestion()
    await openForm(wrapper)
    await fillRow(wrapper, 0, 10, 'gpt-5.4')

    await wrapper.find('[data-testid="degradation-enabled"]').setValue(true)
    await settle()
    expect(wrapper.find('[data-testid="degradation-match-text"]').exists()).toBe(true)
    expect(wrapper.find('[data-testid="degradation-match-text-required"]').exists()).toBe(true)
    // 默认「包含」+「命中则降智」
    expect(
      (wrapper.get('[data-testid="degradation-match-mode-contains"]').element as HTMLInputElement).checked
    ).toBe(true)
    expect((wrapper.get('[data-testid="degradation-mode-match"]').element as HTMLInputElement).checked).toBe(true)

    // 未填文本时不提交
    await submit(wrapper)
    expect(createPlan).not.toHaveBeenCalled()

    await wrapper.find('[data-testid="degradation-match-text"]').setValue('答案是21')
    await settle()
    await submit(wrapper)

    expect(createPlan).toHaveBeenCalledTimes(1)
    expect(createPlan.mock.calls[0][0]).toEqual(expect.objectContaining({
      degradation_enabled: true,
      degradation_match_text: '答案是21',
      degradation_match_mode: 'contains',
      degradation_on_mismatch: false
    }))
  })

  it('降智判定选「正则表达式」+「未命中则降智」时提交对应字段', async () => {
    const wrapper = await mountWithQuestion()
    await openForm(wrapper)
    await fillRow(wrapper, 0, 10, 'gpt-5.4')

    await wrapper.find('[data-testid="degradation-enabled"]').setValue(true)
    await settle()

    await wrapper.find('[data-testid="degradation-match-mode-regex"]').setValue(true)
    await wrapper.find('[data-testid="degradation-mode-mismatch"]').setValue(true)
    await wrapper.find('[data-testid="degradation-match-text"]').setValue('^答案是\\s*21$')
    await settle()
    await submit(wrapper)

    expect(createPlan).toHaveBeenCalledTimes(1)
    expect(createPlan.mock.calls[0][0]).toEqual(expect.objectContaining({
      degradation_enabled: true,
      degradation_match_text: '^答案是\\s*21$',
      degradation_match_mode: 'regex',
      degradation_on_mismatch: true
    }))
  })

  it('列表徽标显示匹配方式与触发方向，旧计划缺字段按包含+命中展示', async () => {
    listPlans.mockResolvedValue([
      makePlan({ id: 1, degradation_enabled: true, degradation_match_mode: 'regex', degradation_on_mismatch: true }),
      makePlan({ id: 2, degradation_enabled: true })
    ])
    const wrapper = await mountView()
    await settle()

    const badges = wrapper.findAll('.bg-amber-100').map((badge) => badge.text())
    expect(badges[0]).toContain('admin.scheduledTestCenter.degradationBadgeRegex')
    expect(badges[0]).toContain('admin.scheduledTestCenter.degradationModeMismatch')
    expect(badges[1]).toContain('admin.scheduledTestCenter.degradationBadgeContains')
    expect(badges[1]).toContain('admin.scheduledTestCenter.degradationModeMatch')
  })

  it('换账号立刻清空该行模型，且不影响其它行', async () => {
    const wrapper = await mountWithQuestion()
    await openForm(wrapper)

    await fillRow(wrapper, 0, 10, 'gpt-5.4', 'high')
    await addRow(wrapper)
    await fillRow(wrapper, 1, 20, 'gpt-5.4-mini', 'low')

    await setRowAccount(wrapper, 0, 20)

    expect(rowSelect(wrapper, 'model', 0).props('modelValue')).toBe('')
    // 强度只属于本行，换账号不清空；另一行完全不受影响
    expect(rowSelect(wrapper, 'reasoning', 0).props('modelValue')).toBe('high')
    expect(rowSelect(wrapper, 'account', 1).props('modelValue')).toBe(20)
    expect(rowSelect(wrapper, 'model', 1).props('modelValue')).toBe('gpt-5.4-mini')
  })

  it('候选模型按账号隔离，异步返回后不会串到其它行', async () => {
    getAvailableModels.mockImplementation((accountId: number) =>
      accountId === 10
        ? Promise.resolve([
            { id: 'model-a', display_name: 'Model A', type: 'model', created_at: '' }
          ])
        : Promise.resolve([
            { id: 'model-b', display_name: 'Model B', type: 'model', created_at: '' }
          ])
    )

    const wrapper = await mountWithQuestion()
    await openForm(wrapper)

    await setRowAccount(wrapper, 0, 10)
    await addRow(wrapper)
    await setRowAccount(wrapper, 1, 20)
    await settle()

    const firstOptions = rowSelect(wrapper, 'model', 0).props('options') as Array<{ value: string }>
    const secondOptions = rowSelect(wrapper, 'model', 1).props('options') as Array<{ value: string }>
    expect(firstOptions.map((option) => option.value)).toEqual(['model-a'])
    expect(secondOptions.map((option) => option.value)).toEqual(['model-b'])
  })

  it('可以增删配置行，但至少保留一行', async () => {
    const wrapper = await mountWithQuestion()
    await openForm(wrapper)

    expect(wrapper.findAll('[data-testid^="plan-row-"]').filter((row) => row.classes().includes('rounded-xl'))).toHaveLength(1)
    await addRow(wrapper)
    expect(wrapper.find('[data-testid="plan-row-1"]').exists()).toBe(true)

    await wrapper.find('[data-testid="remove-plan-row-0"]').trigger('click')
    await settle()
    expect(wrapper.find('[data-testid="plan-row-1"]').exists()).toBe(false)

    const removeButton = wrapper.find('[data-testid="remove-plan-row-0"]')
    expect(removeButton.attributes('disabled')).toBeDefined()
  })

  it('空行、缺模型、重复三元组都按行拒绝提交', async () => {
    const wrapper = await mountWithQuestion()
    await openForm(wrapper)

    await submit(wrapper)
    expect(createPlan).not.toHaveBeenCalled()
    expect(wrapper.find('[data-testid="plan-row-issue-0"]').text()).toBe(
      'admin.scheduledTestCenter.issueAccountRequired'
    )
    expect(wrapper.text()).toContain('admin.scheduledTestCenter.rowIssuesSummary')

    // 选账号但没选模型
    await setRowAccount(wrapper, 0, 10)
    await submit(wrapper)
    expect(createPlan).not.toHaveBeenCalled()
    expect(wrapper.find('[data-testid="plan-row-issue-0"]').text()).toBe(
      'admin.scheduledTestCenter.issueModelRequired'
    )

    // 完整三元组重复：第 2 行指向第 1 行
    await setRowModel(wrapper, 0, 'gpt-5.4')
    await setRowReasoning(wrapper, 0, 'high')
    await addRow(wrapper)
    await fillRow(wrapper, 1, 10, 'gpt-5.4', 'high')
    await submit(wrapper)
    expect(createPlan).not.toHaveBeenCalled()
    expect(wrapper.find('[data-testid="plan-row-issue-1"]').text()).toContain(
      'admin.scheduledTestCenter.issueDuplicate'
    )
  })

  it('部分失败时如实提示，只保留失败行，重试不会重建成功的那条', async () => {
    createPlan.mockImplementation((payload: { account_id: number }) =>
      payload.account_id === 20 ? Promise.reject(new Error('账号不可用')) : Promise.resolve({})
    )

    const wrapper = await mountWithQuestion()
    await openForm(wrapper)

    await fillRow(wrapper, 0, 10, 'gpt-5.4', 'high')
    await addRow(wrapper)
    await fillRow(wrapper, 1, 20, 'gpt-5.4-mini', 'low')

    await submit(wrapper)

    expect(createPlan).toHaveBeenCalledTimes(2)
    expect(showSuccess).not.toHaveBeenCalled()
    expect(showWarning).toHaveBeenCalled()
    expect(showError).not.toHaveBeenCalled()
    expect(wrapper.text()).toContain('admin.scheduledTestCenter.createReport')
    expect(wrapper.text()).toContain('账号不可用')
    // 成功的第 1 行已移出表单，只剩失败行且保留原配置
    expect(wrapper.find('[data-testid="plan-row-1"]').exists()).toBe(false)
    expect(rowSelect(wrapper, 'account', 0).props('modelValue')).toBe(20)
    expect(rowSelect(wrapper, 'model', 0).props('modelValue')).toBe('gpt-5.4-mini')
    expect(rowSelect(wrapper, 'reasoning', 0).props('modelValue')).toBe('low')

    await submit(wrapper)

    expect(createPlan).toHaveBeenCalledTimes(3)
    expect(createPlan.mock.calls[2][0]).toEqual(
      expect.objectContaining({ account_id: 20, model_id: 'gpt-5.4-mini', reasoning_effort: 'low' })
    )
  })

  it('思考强度沿用账号测试的全档位能力函数，并说明按行生效', async () => {
    const wrapper = await mountWithQuestion()
    await openForm(wrapper)

    const options = rowSelect(wrapper, 'reasoning', 0).props('options') as Array<{ value: string }>
    // 「默认」空值在前，其后是账号测试同一能力函数的全部标准档位
    expect(options.map((option) => option.value)).toEqual([
      '',
      'none',
      'minimal',
      'low',
      'medium',
      'high',
      'xhigh',
      'max'
    ])
    // 不支持组合的说明走页面专属文案，避免与单次账号测试提示混用
    expect(wrapper.find('[data-testid="reasoning-effort-hint"]').text()).toBe(
      'admin.scheduledTestCenter.reasoningEffortHint'
    )
  })

  it('自定义 cron 非法时拒绝提交', async () => {
    const wrapper = await mountWithQuestion()
    await openForm(wrapper)
    await fillRow(wrapper, 0, 10, 'gpt-5.4', 'high')

    const customRadio = wrapper
      .findAll('input[name="scheduled-test-cron-preset"]')
      .at(-1)
    await customRadio!.trigger('change')
    await settle()

    const cronInput = wrapper.find('#scheduled-test-cron-custom')
    await cronInput.setValue('99 * * *')
    await settle()

    await submit(wrapper)

    expect(createPlan).not.toHaveBeenCalled()
    expect(wrapper.text()).toContain('admin.scheduledTestCenter.frequency.invalid')
  })
})

describe('定时测试页 - 异步竞态', () => {
  it('切题后旧题目的计划响应不会覆盖新数据', async () => {
    let resolveAll: ((plans: ScheduledTestPlan[]) => void) | null = null
    let resolveQuestion5: ((plans: ScheduledTestPlan[]) => void) | null = null

    listPlans.mockImplementation((questionId?: number) => {
      if (questionId === 5) {
        return new Promise<ScheduledTestPlan[]>((resolve) => {
          resolveQuestion5 = resolve
        })
      }
      return new Promise<ScheduledTestPlan[]>((resolve) => {
        resolveAll = resolve
      })
    })

    const wrapper = mountView()
    await flushPromises()

    // 切到题目 5，再先返回题目 5 的数据
    await wrapper.findAll('[role="tab"]')[1].trigger('click')
    await flushPromises()
    resolveQuestion5!([makePlan({ id: 55, account_id: 10, account_name: '新题目账号' })])
    await settle()
    expect(wrapper.text()).toContain('新题目账号')

    // 旧「全部」请求此时才返回，必须被丢弃
    resolveAll!([makePlan({ id: 99, account_id: 20, account_name: '旧题目账号' })])
    await settle()
    expect(wrapper.text()).not.toContain('旧题目账号')
    expect(wrapper.text()).toContain('新题目账号')
  })
})
