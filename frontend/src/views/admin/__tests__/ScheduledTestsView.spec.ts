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
  async function openFormWithSelection(wrapper: ReturnType<typeof mountView>) {
    const createButton = findButtonByText(wrapper, 'admin.scheduledTestCenter.createPlan')
    await createButton!.trigger('click')
    await settle()

    await wrapper.find('[data-testid="account-checkbox-10"]').setValue(true)
    await wrapper.find('[data-testid="account-checkbox-20"]').setValue(true)
    await settle()

    await wrapper.find('[data-testid="model-checkbox-gpt-5.4"]').setValue(true)
    await settle()
  }

  it('按账号 × 模型多次创建计划，并带上题目与思考强度', async () => {
    const wrapper = await mountWithQuestion()
    await openFormWithSelection(wrapper)

    const submit = findButtonByText(wrapper, 'admin.scheduledTestCenter.submit')
    await submit!.trigger('click')
    await settle()

    expect(createPlan).toHaveBeenCalledTimes(2)
    const payloads = createPlan.mock.calls.map((call) => call[0])
    expect(payloads).toEqual([
      expect.objectContaining({
        account_id: 10,
        model_id: 'gpt-5.4',
        cron_expression: '*/30 * * * *',
        test_question_id: 5,
        enabled: true
      }),
      expect.objectContaining({
        account_id: 20,
        model_id: 'gpt-5.4',
        cron_expression: '*/30 * * * *',
        test_question_id: 5,
        enabled: true
      })
    ])
    // 默认「默认」档位不发送 reasoning_effort
    expect(payloads.every((payload) => !('reasoning_effort' in payload))).toBe(true)
    expect(showSuccess).toHaveBeenCalled()
  })

  it('选择思考强度后按档位透传 reasoning_effort', async () => {
    const wrapper = await mountWithQuestion()
    await openFormWithSelection(wrapper)

    // Select 组件在本用例中被 stub，这里直接驱动页面状态所绑定的 v-model。
    const select = wrapper.findComponent({ name: 'Select' })
    await select.vm.$emit('update:modelValue', 'high')
    await settle()

    await findButtonByText(wrapper, 'admin.scheduledTestCenter.submit')!.trigger('click')
    await settle()

    expect(createPlan).toHaveBeenCalledTimes(2)
    expect(createPlan.mock.calls[0][0]).toEqual(
      expect.objectContaining({ reasoning_effort: 'high' })
    )
  })

  it('思考强度沿用账号测试的全档位能力函数，并说明组合由上游决定', async () => {
    const wrapper = await mountWithQuestion()
    await findButtonByText(wrapper, 'admin.scheduledTestCenter.createPlan')!.trigger('click')
    await settle()

    const select = wrapper.findComponent({ name: 'Select' })
    const options = select.props('options') as Array<{ value: string; label: string }>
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

  it('部分失败时如实提示，不整批报成功', async () => {
    createPlan.mockImplementation((payload: { account_id: number }) =>
      payload.account_id === 20 ? Promise.reject(new Error('账号不可用')) : Promise.resolve({})
    )

    const wrapper = await mountWithQuestion()
    await openFormWithSelection(wrapper)

    await findButtonByText(wrapper, 'admin.scheduledTestCenter.submit')!.trigger('click')
    await settle()

    expect(showSuccess).not.toHaveBeenCalled()
    expect(showWarning).toHaveBeenCalled()
    expect(showError).not.toHaveBeenCalled()
    expect(wrapper.text()).toContain('admin.scheduledTestCenter.createReport')
    expect(wrapper.text()).toContain('账号不可用')
  })

  it('缺少账号时不提交并给出校验提示', async () => {
    const wrapper = await mountWithQuestion()

    await findButtonByText(wrapper, 'admin.scheduledTestCenter.createPlan')!.trigger('click')
    await settle()
    await findButtonByText(wrapper, 'admin.scheduledTestCenter.submit')!.trigger('click')
    await settle()

    expect(createPlan).not.toHaveBeenCalled()
    expect(wrapper.text()).toContain('admin.scheduledTestCenter.accountsRequired')
  })

  it('自定义 cron 非法时拒绝提交', async () => {
    const wrapper = await mountWithQuestion()
    await openFormWithSelection(wrapper)

    const customRadio = wrapper
      .findAll('input[name="scheduled-test-cron-preset"]')
      .at(-1)
    await customRadio!.trigger('change')
    await settle()

    const cronInput = wrapper.find('#scheduled-test-cron-custom')
    await cronInput.setValue('99 * * *')
    await settle()

    await findButtonByText(wrapper, 'admin.scheduledTestCenter.submit')!.trigger('click')
    await settle()

    expect(createPlan).not.toHaveBeenCalled()
    expect(wrapper.text()).toContain('admin.scheduledTestCenter.frequency.invalid')
  })

  it('账号缺少该模型时跳过并说明原因', async () => {
    getAvailableModels.mockImplementation((accountId: number) =>
      accountId === 10
        ? Promise.resolve([
            { id: 'gpt-5.4', display_name: 'GPT-5.4', type: 'model', created_at: '' },
            { id: 'only-on-a', display_name: 'Only A', type: 'model', created_at: '' }
          ])
        : Promise.resolve([{ id: 'gpt-5.4', display_name: 'GPT-5.4', type: 'model', created_at: '' }])
    )

    const wrapper = await mountWithQuestion()
    await openFormWithSelection(wrapper)

    await wrapper.find('[data-testid="model-checkbox-only-on-a"]').setValue(true)
    await settle()

    await findButtonByText(wrapper, 'admin.scheduledTestCenter.submit')!.trigger('click')
    await settle()

    // 只创建账号甲上的 only-on-a，账号乙被跳过
    expect(createPlan).toHaveBeenCalledTimes(3)
    expect(wrapper.text()).toContain('admin.scheduledTestCenter.skipModelUnavailable')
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
