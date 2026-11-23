import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import { enableAutoUnmount, flushPromises, mount } from '@vue/test-utils'

vi.mock('vue-i18n', async (importOriginal) => ({
  ...await importOriginal<typeof import('vue-i18n')>(),
  useI18n: () => ({ t: (key: string) => key }),
}))
enableAutoUnmount(afterEach)

import ScheduledTestsPanel from '../ScheduledTestsPanel.vue'

const { listByAccount, create, update, showError, showSuccess } = vi.hoisted(() => ({
  listByAccount: vi.fn(), create: vi.fn(), update: vi.fn(), showError: vi.fn(), showSuccess: vi.fn(),
}))
vi.mock('@/api/admin', () => ({ adminAPI: { scheduledTests: { listByAccount, create, update } } }))
vi.mock('@/stores/app', () => ({ useAppStore: () => ({ showError, showSuccess }) }))

async function mountPanel(plans: unknown[] = []) {
  listByAccount.mockResolvedValue(plans)
  const wrapper = mount(ScheduledTestsPanel, {
    props: { show: false, accountId: 1, modelOptions: [{ value: 'gpt-x', label: 'gpt-x' }] },
    global: {
      stubs: {
        BaseDialog: { template: '<div><slot /></div>' },
        Select: { props: ['modelValue', 'options'], template: '<div class="select-stub" />' },
      },
    },
  } as never)
  await wrapper.setProps({ show: true })
  await flushPromises()
  return wrapper
}

async function openPanel(plans: unknown[] = []) {
  const wrapper = await mountPanel(plans)
  await wrapper.findAll('button').find((button) => button.text().includes('admin.scheduledTests.addPlan'))!.trigger('click')
  await flushPromises()
  return wrapper
}

async function fillPlan(wrapper: Awaited<ReturnType<typeof openPanel>>) {
  const inputs = wrapper.findAll('input')
  await inputs[0].setValue('*/30 * * * *')
  ;(wrapper.vm as unknown as { newPlan: { model_id: string } }).newPlan.model_id = 'gpt-x'
}

const samplePlan = {
  id: 7,
  account_id: 1,
  model_id: 'gpt-x',
  cron_expression: '*/30 * * * *',
  enabled: true,
  max_results: 100,
  auto_recover: false,
  last_run_at: null,
  next_run_at: null,
  created_at: '2026-01-01T00:00:00Z',
  updated_at: '2026-01-01T00:00:00Z',
  degradation_enabled: true,
  degradation_match_text: '正确答案',
  degradation_on_mismatch: true,
}

describe('ScheduledTestsPanel 降智判定', () => {
  beforeEach(() => {
    vi.clearAllMocks()
    listByAccount.mockResolvedValue([])
    create.mockResolvedValue({})
    update.mockResolvedValue({})
  })

  it('默认不显示匹配正文输入，打开开关后显示且必填，默认「相同则降智」', async () => {
    const wrapper = await openPanel()

    expect(wrapper.text()).toContain('admin.scheduledTests.degradationEnabled')
    expect(wrapper.find('[data-testid="new-plan-degradation-match-text"] input').exists()).toBe(false)

    // 表单里最后一个开关就是降智判定（前一个是自动恢复）
    const toggles = wrapper.findAll('button[role="switch"]')
    await toggles[toggles.length - 1].trigger('click')
    expect(wrapper.find('[data-testid="new-plan-degradation-match-text"] input').exists()).toBe(true)
    // 默认沿用旧行为：相同触发，且提交 degradation_on_mismatch=false
    expect(
      (wrapper.get('[data-testid="new-plan-degradation-mode-match"]').element as HTMLInputElement).checked
    ).toBe(true)

    await fillPlan(wrapper)
    // 开启后未填正文时不能提交
    const save = wrapper.findAll('button').find((button) => button.text().includes('common.save'))!
    expect(save.attributes('disabled')).toBeDefined()

    await wrapper.get('[data-testid="new-plan-degradation-match-text"] input').setValue('降智正文')
    expect(save.attributes('disabled')).toBeUndefined()

    await save.trigger('click')
    await flushPromises()
    expect(create).toHaveBeenCalledWith(expect.objectContaining({
      degradation_enabled: true,
      degradation_match_text: '降智正文',
      degradation_on_mismatch: false,
    }))
  })

  it('新建选择「不同则降智」时按答案提交', async () => {
    const wrapper = await openPanel()
    const toggles = wrapper.findAll('button[role="switch"]')
    await toggles[toggles.length - 1].trigger('click')
    await wrapper.get('[data-testid="new-plan-degradation-mode-mismatch"]').setValue(true)

    await fillPlan(wrapper)
    await wrapper.get('[data-testid="new-plan-degradation-match-text"] input').setValue('正确答案')
    await wrapper.findAll('button').find((button) => button.text().includes('common.save'))!.trigger('click')
    await flushPromises()

    expect(create).toHaveBeenCalledWith(expect.objectContaining({
      degradation_enabled: true,
      degradation_match_text: '正确答案',
      degradation_on_mismatch: true,
    }))
  })

  it('编辑现有计划时回填并可按「不同则降智」保存', async () => {
    const wrapper = await mountPanel([samplePlan])
    await wrapper.findAll('button').find((button) => button.attributes('title') === 'admin.scheduledTests.editPlan')!
      .trigger('click')
    await flushPromises()

    expect(
      (wrapper.get('[data-testid="edit-plan-degradation-mode-mismatch"]').element as HTMLInputElement).checked
    ).toBe(true)

    await wrapper.findAll('button')
      .find((button) => button.text().includes('common.save'))!.trigger('click')
    await flushPromises()

    expect(update).toHaveBeenCalledWith(7, expect.objectContaining({
      degradation_enabled: true,
      degradation_match_text: '正确答案',
      degradation_on_mismatch: true,
    }))
  })
})
