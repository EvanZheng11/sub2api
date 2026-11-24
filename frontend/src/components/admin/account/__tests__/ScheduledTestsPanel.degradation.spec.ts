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
  degradation_match_mode: 'regex',
  degradation_on_mismatch: true,
}

describe('ScheduledTestsPanel 降智判定', () => {
  beforeEach(() => {
    vi.clearAllMocks()
    listByAccount.mockResolvedValue([])
    create.mockResolvedValue({})
    update.mockResolvedValue({})
  })

  it('默认不显示匹配文本输入，打开开关后显示且必填，默认「包含」+「命中则降智」', async () => {
    const wrapper = await openPanel()

    expect(wrapper.text()).toContain('admin.scheduledTests.degradationEnabled')
    expect(wrapper.find('[data-testid="new-plan-degradation-match-text"] input').exists()).toBe(false)

    // 表单里最后一个开关就是降智判定（前一个是自动恢复）
    const toggles = wrapper.findAll('button[role="switch"]')
    await toggles[toggles.length - 1].trigger('click')
    expect(wrapper.find('[data-testid="new-plan-degradation-match-text"] input').exists()).toBe(true)
    // 默认沿用旧行为：包含 + 命中触发，提交 degradation_match_mode='contains' / on_mismatch=false
    expect(
      (wrapper.get('[data-testid="new-plan-degradation-match-mode-contains"]').element as HTMLInputElement).checked
    ).toBe(true)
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
      degradation_match_mode: 'contains',
      degradation_on_mismatch: false,
    }))
  })

  it('新建选择「正则表达式」+「未命中则降智」时提交两个字段', async () => {
    const wrapper = await openPanel()
    const toggles = wrapper.findAll('button[role="switch"]')
    await toggles[toggles.length - 1].trigger('click')
    await wrapper.get('[data-testid="new-plan-degradation-match-mode-regex"]').setValue(true)
    await wrapper.get('[data-testid="new-plan-degradation-mode-mismatch"]').setValue(true)
    await flushPromises()

    // 标签、占位与提示随匹配方式切换为正则文案
    const textInput = wrapper.get('[data-testid="new-plan-degradation-match-text"] input')
    expect(textInput.attributes('placeholder')).toBe('admin.scheduledTests.degradationRegexPlaceholder')
    expect(wrapper.text()).toContain('admin.scheduledTests.degradationRegexText')
    expect(wrapper.text()).toContain('admin.scheduledTests.degradationRegexHintMismatch')

    await fillPlan(wrapper)
    await textInput.setValue('^答案是\\s*21$')
    await wrapper.findAll('button').find((button) => button.text().includes('common.save'))!.trigger('click')
    await flushPromises()

    expect(create).toHaveBeenCalledWith(expect.objectContaining({
      degradation_enabled: true,
      degradation_match_text: '^答案是\\s*21$',
      degradation_match_mode: 'regex',
      degradation_on_mismatch: true,
    }))
  })

  it('编辑现有计划时回填匹配方式与方向并原样保存', async () => {
    const wrapper = await mountPanel([samplePlan])
    await wrapper.findAll('button').find((button) => button.attributes('title') === 'admin.scheduledTests.editPlan')!
      .trigger('click')
    await flushPromises()

    expect(
      (wrapper.get('[data-testid="edit-plan-degradation-match-mode-regex"]').element as HTMLInputElement).checked
    ).toBe(true)
    expect(
      (wrapper.get('[data-testid="edit-plan-degradation-mode-mismatch"]').element as HTMLInputElement).checked
    ).toBe(true)

    await wrapper.findAll('button')
      .find((button) => button.text().includes('common.save'))!.trigger('click')
    await flushPromises()

    expect(update).toHaveBeenCalledWith(7, expect.objectContaining({
      degradation_enabled: true,
      degradation_match_text: '正确答案',
      degradation_match_mode: 'regex',
      degradation_on_mismatch: true,
    }))
  })

  it('旧计划未返回 degradation_match_mode 时按 contains 展示并提交', async () => {
    const legacyPlan = { ...samplePlan, degradation_match_mode: undefined, degradation_on_mismatch: false }
    const wrapper = await mountPanel([legacyPlan])
    await wrapper.findAll('button').find((button) => button.attributes('title') === 'admin.scheduledTests.editPlan')!
      .trigger('click')
    await flushPromises()

    expect(
      (wrapper.get('[data-testid="edit-plan-degradation-match-mode-contains"]').element as HTMLInputElement).checked
    ).toBe(true)

    await wrapper.findAll('button')
      .find((button) => button.text().includes('common.save'))!.trigger('click')
    await flushPromises()

    expect(update).toHaveBeenCalledWith(7, expect.objectContaining({
      degradation_match_mode: 'contains',
      degradation_on_mismatch: false,
    }))
  })
})
