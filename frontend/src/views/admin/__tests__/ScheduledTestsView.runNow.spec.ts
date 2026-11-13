import { flushPromises, mount } from '@vue/test-utils'
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'

import type { ScheduledTestPlan, ScheduledTestResult } from '@/types'
import ScheduledTestsView from '@/views/admin/ScheduledTestsView.vue'

// 定时测试页「立即执行单条计划」定向覆盖：
// 只请求对应计划、点击即 disable 防重复、轮询终态与超时、真实测试失败、
// 409/404/网络失败收尾、卸载清理，以及切题后旧题目执行不污染当前行。

const {
  listQuestions,
  listAccounts,
  getAvailableModels,
  listPlans,
  listResults,
  createPlan,
  updatePlan,
  deletePlan,
  runPlan,
  getRunState,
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
  runPlan: vi.fn(),
  getRunState: vi.fn(),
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
      '<div class="result-card" :data-model="result.model_id" :data-result-id="result.id" />'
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
      delete: deletePlan,
      runPlan,
      getRunState
    }
  }
}))

vi.mock('@/stores/app', () => ({
  useAppStore: () => ({ showSuccess, showError, showWarning })
}))

// 本文件覆盖管理员的立即执行能力：默认以管理员身份挂载页面。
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
          template: '<button class="toggle-stub" />'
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

async function settle() {
  await flushPromises()
  await flushPromises()
  await flushPromises()
}

/** 推进定时器（默认一个轮询间隔），让挂起的轮询回调与其后的 Promise 都执行完。 */
async function advance(ms = 2000) {
  await vi.advanceTimersByTimeAsync(ms)
  await settle()
}

function runButton(wrapper: ReturnType<typeof mountView>, planId: number) {
  return wrapper.find(`[data-testid="run-plan-now-${planId}"]`)
}

async function clickRun(wrapper: ReturnType<typeof mountView>, planId: number) {
  await runButton(wrapper, planId).trigger('click')
  await settle()
}

beforeEach(() => {
  vi.clearAllMocks()
  // 只假造页面轮询用到的计时器与 Date：保留真实 setImmediate，避免 flushPromises 挂住。
  vi.useFakeTimers({ toFake: ['setTimeout', 'clearTimeout', 'Date'] })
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
    { id: 'gpt-5.4', display_name: 'GPT-5.4', type: 'model', created_at: '' }
  ])
  listPlans.mockResolvedValue([])
  listResults.mockResolvedValue([])
  runPlan.mockResolvedValue({ run_id: 'run-1', status: 'running' })
  getRunState.mockResolvedValue({ run_id: 'run-1', status: 'running' })
})

afterEach(() => {
  vi.useRealTimers()
})

describe('定时测试页 - 立即执行：请求隔离与防重复', () => {
  it('点击只向对应计划发起 POST，按钮立即 disable，重复点击不再请求', async () => {
    listPlans.mockResolvedValue([
      makePlan({ id: 1, account_id: 10, model_id: 'gpt-5.4' }),
      makePlan({ id: 2, account_id: 10, model_id: 'gpt-5.4-mini' })
    ])
    // 受理请求挂起，验证 pending 阶段就已 disable
    runPlan.mockImplementation(() => new Promise(() => {}))

    const wrapper = mountView()
    await settle()

    expect(runButton(wrapper, 1).text()).toContain('admin.scheduledTestCenter.runNow')
    await clickRun(wrapper, 1)

    expect(runPlan).toHaveBeenCalledTimes(1)
    expect(runPlan).toHaveBeenCalledWith(1)
    expect(runButton(wrapper, 1).attributes('disabled')).toBeDefined()
    expect(runButton(wrapper, 1).text()).toContain('admin.scheduledTestCenter.runStarting')
    // 其它计划不受影响，可各自独立执行
    expect(runButton(wrapper, 2).attributes('disabled')).toBeUndefined()

    await clickRun(wrapper, 1)
    expect(runPlan).toHaveBeenCalledTimes(1)
    // 立即执行不改动计划本身（启用状态、频率都不变）
    expect(updatePlan).not.toHaveBeenCalled()
  })

  it('暂停中的计划也能立即执行，且不会因此被启用', async () => {
    listPlans.mockResolvedValue([makePlan({ id: 7, account_id: 10, enabled: false })])
    getRunState.mockResolvedValue({
      run_id: 'run-1',
      status: 'completed',
      result: makeResult({ id: 300, plan_id: 7 })
    })

    const wrapper = mountView()
    await settle()
    await clickRun(wrapper, 7)

    expect(runPlan).toHaveBeenCalledWith(7)
    expect(updatePlan).not.toHaveBeenCalled()
    await advance()
    expect(showSuccess).toHaveBeenCalled()
  })

  it('按钮带账号、模型与思考强度的可辨识说明', async () => {
    listPlans.mockResolvedValue([
      makePlan({ id: 1, account_id: 10, account_name: '账号甲', model_id: 'gpt-5.4', reasoning_effort: 'high' })
    ])
    runPlan.mockImplementation(() => new Promise(() => {}))

    const wrapper = mountView()
    await settle()

    const button = runButton(wrapper, 1)
    expect(button.attributes('title')).toContain('账号甲')
    expect(button.attributes('title')).toContain('gpt-5.4')
    expect(button.attributes('title')).toContain('high')
    expect(button.attributes('aria-label')).toBe(button.attributes('title'))
  })
})

describe('定时测试页 - 立即执行：轮询与结果刷新', () => {
  it('running 期间持续轮询，completed 后恢复按钮、提示成功并只刷新本行结果', async () => {
    listPlans.mockResolvedValue([makePlan({ id: 1, account_id: 10, model_id: 'gpt-5.4' })])
    listResults
      .mockResolvedValueOnce([makeResult({ id: 100, plan_id: 1 })])
      .mockResolvedValue([
        makeResult({ id: 200, plan_id: 1, started_at: '2026-11-13T02:00:00Z' }),
        makeResult({ id: 100, plan_id: 1 })
      ])
    getRunState
      .mockResolvedValueOnce({ run_id: 'run-1', status: 'running' })
      .mockResolvedValue({
        run_id: 'run-1',
        status: 'completed',
        result: makeResult({ id: 200, plan_id: 1 })
      })

    const wrapper = mountView()
    await settle()

    // 用户先选了模型过滤，轮询完成后不能被清掉
    await wrapper.find('[data-testid="row-model-10-gpt-5.4"]').trigger('click')
    await settle()

    await clickRun(wrapper, 1)
    expect(runButton(wrapper, 1).text()).toContain('admin.scheduledTestCenter.runRunning')
    // 未到轮询间隔不查询状态
    expect(getRunState).not.toHaveBeenCalled()

    await advance()
    expect(getRunState).toHaveBeenCalledWith(1, 'run-1')
    expect(runButton(wrapper, 1).attributes('disabled')).toBeDefined()

    await advance()
    expect(getRunState).toHaveBeenCalledTimes(2)
    expect(showSuccess).toHaveBeenCalled()
    expect(showError).not.toHaveBeenCalled()
    expect(runButton(wrapper, 1).attributes('disabled')).toBeUndefined()
    expect(runButton(wrapper, 1).text()).toContain('admin.scheduledTestCenter.runNow')
    // 结果刷新：重新拉取该计划结果并出现新卡片
    expect(listResults).toHaveBeenCalledTimes(2)
    expect(wrapper.find('[data-testid="result-200"]').exists()).toBe(true)
    // 行级模型过滤保留，且未触发整页计划重载
    expect(wrapper.find('[data-testid="row-model-10-gpt-5.4"]').classes()).toContain(
      'border-primary-400'
    )
    expect(listPlans).toHaveBeenCalledTimes(1)
    expect(wrapper.find('[data-testid="run-plan-outcome-1"]').text()).toBe(
      'admin.scheduledTestCenter.runOutcomeSuccess'
    )
  })

  it('completed 但结果本身是 failed 时按测试失败报错，结果仍可查看', async () => {
    listPlans.mockResolvedValue([makePlan({ id: 1, account_id: 10 })])
    listResults
      .mockResolvedValueOnce([])
      .mockResolvedValue([
        makeResult({ id: 400, plan_id: 1, status: 'failed', error_message: '上游 500' })
      ])
    getRunState.mockResolvedValue({
      run_id: 'run-1',
      status: 'completed',
      result: makeResult({ id: 400, plan_id: 1, status: 'failed', error_message: '上游 500' })
    })

    const wrapper = mountView()
    await settle()
    await clickRun(wrapper, 1)
    await advance()

    expect(showSuccess).not.toHaveBeenCalled()
    expect(showError).toHaveBeenCalled()
    expect(String(showError.mock.calls[0][0])).toContain('上游 500')
    expect(wrapper.find('[data-testid="result-400"]').exists()).toBe(true)
    expect(wrapper.find('[data-testid="run-plan-outcome-1"]').text()).toBe(
      'admin.scheduledTestCenter.runOutcomeTestFailed'
    )
    expect(runButton(wrapper, 1).attributes('disabled')).toBeUndefined()
  })

  it('job failed 与测试失败区分提示，并停止轮询', async () => {
    listPlans.mockResolvedValue([makePlan({ id: 1, account_id: 10 })])
    getRunState.mockResolvedValue({ run_id: 'run-1', status: 'failed', error: '保存结果失败' })

    const wrapper = mountView()
    await settle()
    await clickRun(wrapper, 1)
    await advance()

    expect(String(showError.mock.calls[0][0])).toContain('保存结果失败')
    expect(runButton(wrapper, 1).attributes('disabled')).toBeUndefined()

    await advance(10000)
    expect(getRunState).toHaveBeenCalledTimes(1)
  })
})

describe('定时测试页 - 立即执行：失败与预算', () => {
  it('409 提示已在执行且不误报成功，按钮恢复可重试', async () => {
    listPlans.mockResolvedValue([makePlan({ id: 1, account_id: 10 })])
    runPlan.mockRejectedValue({ status: 409, message: 'plan already running' })

    const wrapper = mountView()
    await settle()
    await clickRun(wrapper, 1)

    expect(showWarning).toHaveBeenCalled()
    expect(showSuccess).not.toHaveBeenCalled()
    expect(String(showWarning.mock.calls[0][0])).toBe(
      'admin.scheduledTestCenter.runAlreadyRunning'
    )
    expect(runButton(wrapper, 1).attributes('disabled')).toBeUndefined()
    expect(getRunState).not.toHaveBeenCalled()
  })

  it('503 并发饱和给友好提示并恢复按钮', async () => {
    listPlans.mockResolvedValue([makePlan({ id: 1, account_id: 10 })])
    runPlan.mockRejectedValue({ status: 503 })

    const wrapper = mountView()
    await settle()
    await clickRun(wrapper, 1)

    expect(String(showWarning.mock.calls[0][0])).toBe('admin.scheduledTestCenter.runBusy')
    expect(runButton(wrapper, 1).attributes('disabled')).toBeUndefined()
  })

  it('轮询连续网络失败达到上限后停止等待，不留永久 loading', async () => {
    listPlans.mockResolvedValue([makePlan({ id: 1, account_id: 10 })])
    getRunState.mockRejectedValue(new Error('network down'))

    const wrapper = mountView()
    await settle()
    await clickRun(wrapper, 1)

    await advance()
    await advance()
    await advance()

    expect(getRunState).toHaveBeenCalledTimes(3)
    expect(String(showError.mock.calls.at(-1)?.[0])).toBe(
      'admin.scheduledTestCenter.runPollNetworkFailed'
    )
    expect(runButton(wrapper, 1).attributes('disabled')).toBeUndefined()

    await advance(20000)
    expect(getRunState).toHaveBeenCalledTimes(3)
  })

  it('轮询 404 提示状态失效并刷新一次结果，不再继续轮询', async () => {
    listPlans.mockResolvedValue([makePlan({ id: 1, account_id: 10 })])
    listResults.mockResolvedValue([makeResult({ id: 500, plan_id: 1 })])
    getRunState.mockRejectedValue({ status: 404 })

    const wrapper = mountView()
    await settle()
    await clickRun(wrapper, 1)
    await advance()

    expect(String(showError.mock.calls.at(-1)?.[0])).toBe('admin.scheduledTestCenter.runExpired')
    expect(listResults).toHaveBeenCalledTimes(2)
    expect(wrapper.find('[data-testid="result-500"]').exists()).toBe(true)
    expect(runButton(wrapper, 1).attributes('disabled')).toBeUndefined()

    await advance(20000)
    expect(getRunState).toHaveBeenCalledTimes(1)
  })

  it('等待超过 7 分钟预算后停止轮询并提示', async () => {
    listPlans.mockResolvedValue([makePlan({ id: 1, account_id: 10 })])
    getRunState.mockResolvedValue({ run_id: 'run-1', status: 'running' })

    const wrapper = mountView()
    await settle()
    await clickRun(wrapper, 1)

    // 逐次推进到 7 分钟之后
    for (let i = 0; i < 212; i += 1) {
      await advance()
    }

    expect(showWarning).toHaveBeenCalled()
    expect(String(showWarning.mock.calls.at(-1)?.[0])).toBe(
      'admin.scheduledTestCenter.runTimeout'
    )
    expect(runButton(wrapper, 1).attributes('disabled')).toBeUndefined()
    const callsAtTimeout = getRunState.mock.calls.length
    await advance(20000)
    expect(getRunState.mock.calls.length).toBe(callsAtTimeout)
  })
})

describe('定时测试页 - 立即执行：清理与切题', () => {
  it('结果刷新在途时切到仍含同计划的题目，旧响应不能覆盖新列表', async () => {
    listPlans.mockResolvedValue([makePlan({ id: 1, test_question_id: 5 })])
    let resolveOld!: (results: ScheduledTestResult[]) => void
    listResults.mockResolvedValueOnce([])
      .mockImplementationOnce(() => new Promise<ScheduledTestResult[]>((resolve) => { resolveOld = resolve }))
      .mockResolvedValue([makeResult({ id: 802 })])
    getRunState.mockResolvedValue({ run_id: 'run-1', status: 'completed', result: makeResult() })
    const wrapper = mountView()
    await settle()
    await clickRun(wrapper, 1)
    await advance()
    await wrapper.findAll('[role="tab"]')[1].trigger('click')
    await settle()
    expect(wrapper.find('[data-testid="result-802"]').exists()).toBe(true)
    resolveOld([makeResult({ id: 801 })])
    await settle()
    expect(wrapper.find('[data-testid="result-802"]').exists()).toBe(true)
    expect(wrapper.find('[data-testid="result-801"]').exists()).toBe(false)
    wrapper.unmount()
  })

  it('卸载后清理轮询，不再查询状态也不再写页面', async () => {
    listPlans.mockResolvedValue([makePlan({ id: 1, account_id: 10 })])
    getRunState.mockResolvedValue({ run_id: 'run-1', status: 'running' })

    const wrapper = mountView()
    await settle()
    await clickRun(wrapper, 1)
    await advance()
    expect(getRunState).toHaveBeenCalledTimes(1)

    wrapper.unmount()
    await vi.advanceTimersByTimeAsync(20000)
    await flushPromises()

    expect(getRunState).toHaveBeenCalledTimes(1)
    expect(showSuccess).not.toHaveBeenCalled()
  })

  it('执行中不允许删除该计划', async () => {
    listPlans.mockResolvedValue([makePlan({ id: 1, account_id: 10 })])
    getRunState.mockResolvedValue({ run_id: 'run-1', status: 'running' })

    const wrapper = mountView()
    await settle()
    expect(wrapper.find('[data-testid="delete-plan-1"]').attributes('disabled')).toBeUndefined()

    await clickRun(wrapper, 1)
    expect(wrapper.find('[data-testid="delete-plan-1"]').attributes('disabled')).toBeDefined()

    getRunState.mockResolvedValue({
      run_id: 'run-1',
      status: 'completed',
      result: makeResult({ id: 600, plan_id: 1 })
    })
    await advance()
    expect(wrapper.find('[data-testid="delete-plan-1"]').attributes('disabled')).toBeUndefined()
  })

  it('切题后旧题目的执行继续在后台轮询，但不会覆盖当前题目的行', async () => {
    listPlans.mockImplementation((questionId?: number) =>
      Promise.resolve(
        questionId === 5
          ? [makePlan({ id: 9, account_id: 20, account_name: '账号乙', test_question_id: 5 })]
          : [makePlan({ id: 1, account_id: 10, account_name: '账号甲' })]
      )
    )
    listResults.mockResolvedValue([])
    getRunState.mockResolvedValue({
      run_id: 'run-1',
      status: 'completed',
      result: makeResult({ id: 700, plan_id: 1 })
    })

    const wrapper = mountView()
    await settle()
    await clickRun(wrapper, 1)
    expect(wrapper.text()).toContain('账号甲')

    // 切到具体题目：当前页面只剩题目 5 的计划
    await wrapper.findAll('[role="tab"]')[1].trigger('click')
    await settle()
    expect(wrapper.text()).toContain('账号乙')
    expect(wrapper.text()).not.toContain('账号甲')

    const resultsCallsBefore = listResults.mock.calls.length
    await advance()

    // 后台轮询继续，但旧题目计划已不在当前列表，不刷新、不写入其结果
    expect(getRunState).toHaveBeenCalledTimes(1)
    expect(listResults.mock.calls.length).toBe(resultsCallsBefore)
    expect(wrapper.text()).not.toContain('账号甲')
    expect(showError).not.toHaveBeenCalled()
  })
})
