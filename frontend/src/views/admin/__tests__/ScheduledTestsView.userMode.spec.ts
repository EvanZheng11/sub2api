import { flushPromises, mount } from '@vue/test-utils'
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import { reactive } from 'vue'

import type { ScheduledTestPlan, ScheduledTestResult } from '@/types'
import ScheduledTestsView from '@/views/admin/ScheduledTestsView.vue'

// 定时测试页普通用户只读模式定向覆盖：
// 题目走 test-center、计划与结果走只读接口，全程不触达 /admin；
// 新建/启停/立即执行/删除只对管理员可见可用；角色切换后停止轮询并按只读接口重载。

const {
  adminQuestionList,
  adminAccountList,
  adminGetAvailableModels,
  adminListPlans,
  adminListResults,
  adminCreate,
  adminUpdate,
  adminDelete,
  adminRunPlan,
  adminGetRunState,
  userQuestionList,
  userListPlans,
  userListResults,
  showSuccess,
  showError,
  showWarning
} = vi.hoisted(() => ({
  adminQuestionList: vi.fn(),
  adminAccountList: vi.fn(),
  adminGetAvailableModels: vi.fn(),
  adminListPlans: vi.fn(),
  adminListResults: vi.fn(),
  adminCreate: vi.fn(),
  adminUpdate: vi.fn(),
  adminDelete: vi.fn(),
  adminRunPlan: vi.fn(),
  adminGetRunState: vi.fn(),
  userQuestionList: vi.fn(),
  userListPlans: vi.fn(),
  userListResults: vi.fn(),
  showSuccess: vi.fn(),
  showError: vi.fn(),
  showWarning: vi.fn()
}))

// 登录态用响应式对象，便于模拟管理员登出后变普通用户。
const authState = reactive({ isAdmin: false })

vi.mock('@/stores/auth', () => ({
  useAuthStore: () => authState
}))

vi.mock('@/views/admin/scheduledTests/resultComponents', () => ({
  ScheduledTestResultCard: {
    name: 'ScheduledTestResultCard',
    props: { result: { type: Object, required: true } },
    emits: ['inspect'],
    template:
      '<button class="result-card" :data-model="result.model_id" :data-result-id="result.id" @click="$emit(\'inspect\', result)" />'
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
    testQuestions: { list: adminQuestionList },
    accounts: { list: adminAccountList, getAvailableModels: adminGetAvailableModels },
    scheduledTests: {
      listPlans: adminListPlans,
      listResults: adminListResults,
      create: adminCreate,
      update: adminUpdate,
      delete: adminDelete,
      runPlan: adminRunPlan,
      getRunState: adminGetRunState
    }
  }
}))

vi.mock('@/api/testCenter', () => ({
  testCenterAPI: { listQuestions: userQuestionList }
}))

vi.mock('@/api/scheduledTests', () => ({
  scheduledTestsAPI: {
    listPlans: userListPlans,
    listResults: userListResults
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

// 记录已挂载实例：共享的登录态切换会让所有存活实例的 watcher 触发，
// 因此每个用例结束后必须卸载，避免旧实例继续请求接口污染后续断言。
const mountedWrappers: Array<ReturnType<typeof mount>> = []

function mountView() {
  const wrapper = mount(ScheduledTestsView, {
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
  mountedWrappers.push(wrapper)
  return wrapper
}

async function settle() {
  await flushPromises()
  await flushPromises()
  await flushPromises()
}

beforeEach(() => {
  vi.clearAllMocks()
  authState.isAdmin = false
  userQuestionList.mockResolvedValue(questions)
  userListPlans.mockResolvedValue([])
  userListResults.mockResolvedValue([])
  adminQuestionList.mockResolvedValue(questions)
  adminAccountList.mockResolvedValue({ items: [], total: 0, page: 1, page_size: 500, pages: 1 })
  adminGetAvailableModels.mockResolvedValue([])
  adminListPlans.mockResolvedValue([])
  adminListResults.mockResolvedValue([])
  adminCreate.mockResolvedValue({})
  adminUpdate.mockResolvedValue({})
  adminDelete.mockResolvedValue(undefined)
  adminRunPlan.mockResolvedValue({ run_id: 'run-1', status: 'running' })
  adminGetRunState.mockResolvedValue({ run_id: 'run-1', status: 'running' })
})

describe('定时测试页 - 普通用户只读视图', () => {
  it('不渲染任何管理控制，题目走 test-center、计划与结果走只读接口', async () => {
    userListPlans.mockResolvedValue([
      makePlan({ id: 1, account_id: 10, model_id: 'gpt-5.4', enabled: true, account_name: '账号甲' }),
      makePlan({ id: 2, account_id: 10, model_id: 'gpt-5.4-mini', enabled: false, account_name: '账号甲' })
    ])
    userListResults.mockResolvedValue([makeResult({ id: 100, plan_id: 1 })])

    const wrapper = mountView()
    await settle()

    // 只读提示可见，管理入口全部缺席
    expect(wrapper.find('[data-testid="scheduled-tests-readonly-hint"]').text()).toBe(
      'admin.scheduledTestCenter.readOnlyHint'
    )
    expect(
      wrapper.findAll('button').some((button) => button.text().includes('admin.scheduledTestCenter.createPlan'))
    ).toBe(false)
    expect(wrapper.findAll('[data-testid^="run-plan-now-"]')).toHaveLength(0)
    expect(wrapper.findAll('[data-testid^="delete-plan-"]')).toHaveLength(0)
    expect(wrapper.find('.toggle-stub').exists()).toBe(false)
    expect(wrapper.find('.confirm-stub').exists()).toBe(false)
    // 计划状态以文字呈现，不是可点开关
    expect(wrapper.find('[data-testid="plan-state-1"]').text()).toBe(
      'admin.scheduledTestCenter.planEnabled'
    )
    expect(wrapper.find('[data-testid="plan-state-2"]').text()).toBe(
      'admin.scheduledTestCenter.planPaused'
    )

    // 数据来源：题目走 test-center，计划与结果走只读接口
    expect(userQuestionList).toHaveBeenCalledTimes(1)
    expect(userListPlans).toHaveBeenCalledTimes(1)
    expect(userListResults).toHaveBeenCalledWith(1, 20)
    expect(userListResults).toHaveBeenCalledWith(2, 20)

    // 全程不触达 /admin：题库、账号、模型、计划与结果都未走 admin 接口
    expect(adminQuestionList).not.toHaveBeenCalled()
    expect(adminAccountList).not.toHaveBeenCalled()
    expect(adminGetAvailableModels).not.toHaveBeenCalled()
    expect(adminListPlans).not.toHaveBeenCalled()
    expect(adminListResults).not.toHaveBeenCalled()
    // 也没有任何管理写请求
    expect(adminCreate).not.toHaveBeenCalled()
    expect(adminUpdate).not.toHaveBeenCalled()
    expect(adminDelete).not.toHaveBeenCalled()
    expect(adminRunPlan).not.toHaveBeenCalled()
    expect(adminGetRunState).not.toHaveBeenCalled()
  })

  it('题目 Tab 过滤、行级模型筛选与手动刷新都可用，且仍只走只读接口', async () => {
    userListPlans.mockImplementation((questionId?: number) =>
      Promise.resolve(
        questionId === 5
          ? [makePlan({ id: 5, account_id: 20, model_id: 'gpt-5.4', account_name: '账号乙' })]
          : [
              makePlan({ id: 1, account_id: 10, model_id: 'gpt-5.4', account_name: '账号甲' }),
              makePlan({ id: 2, account_id: 10, model_id: 'gpt-5.4-mini', account_name: '账号甲' })
            ]
      )
    )
    userListResults.mockImplementation((planId: number) =>
      Promise.resolve(
        planId === 1
          ? [
              makeResult({ id: 101, plan_id: 1, model_id: 'gpt-5.4' }),
              makeResult({ id: 102, plan_id: 1, model_id: 'gpt-5.4-mini' })
            ]
          : [makeResult({ id: 201, plan_id: 2, model_id: 'gpt-5.4-mini' })]
      )
    )

    const wrapper = mountView()
    await settle()

    const tabs = wrapper.findAll('[role="tab"]')
    expect(tabs).toHaveLength(3)
    expect(tabs[0].text()).toBe('admin.scheduledTestCenter.tabs.all')

    // 行级模型筛选：初始 3 条结果，单选一个模型后只剩该模型的 1 条，再次多选恢复
    expect(wrapper.findAll('.result-card')).toHaveLength(3)
    await wrapper.find('[data-testid="row-model-10-gpt-5.4"]').trigger('click')
    await settle()
    expect(wrapper.findAll('.result-card')).toHaveLength(1)
    await wrapper.find('[data-testid="row-model-10-gpt-5.4-mini"]').trigger('click')
    await settle()
    expect(wrapper.findAll('.result-card')).toHaveLength(3)
    await wrapper.find('[data-testid="row-model-10-gpt-5.4"]').trigger('click')
    await settle()
    expect(wrapper.findAll('.result-card')).toHaveLength(2)

    // 手动刷新：按当前题目重新拉取计划与结果
    const planCallsBefore = userListPlans.mock.calls.length
    await wrapper.find('[data-testid="refresh-plans"]').trigger('click')
    await settle()
    expect(userListPlans.mock.calls.length).toBe(planCallsBefore + 1)
    expect(adminListPlans).not.toHaveBeenCalled()

    // 切到具体题目：带题目过滤重新拉取，只显示该题目的计划
    await wrapper.findAll('[role="tab"]')[1].trigger('click')
    await settle()
    expect(userListPlans).toHaveBeenLastCalledWith(5)
    expect(wrapper.text()).toContain('账号乙')
    expect(wrapper.text()).not.toContain('账号甲')
    expect(adminListPlans).not.toHaveBeenCalled()
  })

  it('结果详情可查看与关闭，详情内仍无管理动作', async () => {
    userListPlans.mockResolvedValue([makePlan({ id: 1, account_id: 10 })])
    userListResults.mockResolvedValue([makeResult({ id: 100, plan_id: 1 })])

    const wrapper = mountView()
    await settle()

    expect(wrapper.find('.detail-dialog').exists()).toBe(false)
    await wrapper.find('.result-card').trigger('click')
    await settle()
    expect(wrapper.find('.detail-dialog').exists()).toBe(true)
    expect(wrapper.find('[data-testid="run-plan-now-1"]').exists()).toBe(false)
    expect(wrapper.find('[data-testid="delete-plan-1"]').exists()).toBe(false)
  })
})

describe('定时测试页 - 角色切换收尾', () => {
  beforeEach(() => {
    // 只假造轮询用到的计时器与 Date：保留真实 setImmediate，避免 flushPromises 挂住。
    vi.useFakeTimers({ toFake: ['setTimeout', 'clearTimeout', 'Date'] })
  })

  afterEach(() => {
    vi.useRealTimers()
  })

  it('管理员登出切普通用户后停止轮询，管理控制消失并改走只读接口', async () => {
    authState.isAdmin = true
    adminListPlans.mockResolvedValue([makePlan({ id: 1, account_id: 10 })])
    adminListResults.mockResolvedValue([makeResult({ id: 100, plan_id: 1 })])

    const wrapper = mountView()
    await settle()

    // 管理员身份：可见立即执行，点击后进入轮询
    await wrapper.find('[data-testid="run-plan-now-1"]').trigger('click')
    await settle()
    await vi.advanceTimersByTimeAsync(2000)
    await settle()
    expect(adminRunPlan).toHaveBeenCalledTimes(1)
    expect(adminGetRunState).toHaveBeenCalledTimes(1)

    // 登出：角色变为普通用户
    authState.isAdmin = false
    await settle()

    expect(wrapper.find('[data-testid="run-plan-now-1"]').exists()).toBe(false)
    expect(wrapper.find('[data-testid="delete-plan-1"]').exists()).toBe(false)
    expect(wrapper.find('[data-testid="scheduled-tests-readonly-hint"]').exists()).toBe(true)
    // 数据改走只读接口，admin 接口不再被调用
    expect(userListPlans).toHaveBeenCalled()
    expect(adminListPlans).toHaveBeenCalledTimes(1)
    expect(adminListResults).toHaveBeenCalledTimes(1)

    // 旧轮询已清理：继续推进时间也不会再查询执行状态
    await vi.advanceTimersByTimeAsync(20000)
    await settle()
    expect(adminGetRunState).toHaveBeenCalledTimes(1)
    expect(showSuccess).not.toHaveBeenCalled()

    wrapper.unmount()
  })

  it('管理员切普通用户后新建表单自动收起，且不发起建计划请求', async () => {
    authState.isAdmin = true
    adminListPlans.mockResolvedValue([])

    const wrapper = mountView()
    await settle()
    await wrapper
      .findAll('button')
      .find((button) => button.text().includes('admin.scheduledTestCenter.createPlan'))!
      .trigger('click')
    await settle()
    expect(wrapper.findAll('[data-testid^="plan-row-"]').length).toBeGreaterThan(0)

    authState.isAdmin = false
    await settle()

    expect(wrapper.findAll('[data-testid^="plan-row-"]')).toHaveLength(0)
    expect(adminCreate).not.toHaveBeenCalled()
    wrapper.unmount()
  })
})

// 用例结束后统一卸载：避免旧实例挂在共享登录态上继续发请求。
afterEach(() => {
  while (mountedWrappers.length > 0) {
    mountedWrappers.pop()!.unmount()
  }
})
