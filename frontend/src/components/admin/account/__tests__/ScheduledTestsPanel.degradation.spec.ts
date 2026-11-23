import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import { enableAutoUnmount, flushPromises, mount } from '@vue/test-utils'

vi.mock('vue-i18n', async (importOriginal) => ({
  ...await importOriginal<typeof import('vue-i18n')>(),
  useI18n: () => ({ t: (key: string) => key }),
}))
enableAutoUnmount(afterEach)

import ScheduledTestsPanel from '../ScheduledTestsPanel.vue'

const { listByAccount, create, showError, showSuccess } = vi.hoisted(() => ({
  listByAccount: vi.fn(), create: vi.fn(), showError: vi.fn(), showSuccess: vi.fn(),
}))
vi.mock('@/api/admin', () => ({ adminAPI: { scheduledTests: { listByAccount, create } } }))
vi.mock('@/stores/app', () => ({ useAppStore: () => ({ showError, showSuccess }) }))

async function openPanel() {
  const wrapper = mount(ScheduledTestsPanel, {
    props: { show: false, accountId: 1, modelOptions: [{ value: 'gpt-x', label: 'gpt-x' }] },
    global: {
      stubs: {
        BaseDialog: { template: '<div><slot /></div>' },
        Select: { props: ['modelValue', 'options'], template: '<div class="select-stub" />' },
      },
    },
  })
  await wrapper.setProps({ show: true })
  await flushPromises()
  await wrapper.findAll('button').find((button) => button.text().includes('admin.scheduledTests.addPlan'))!.trigger('click')
  await flushPromises()
  return wrapper
}

async function fillPlan(wrapper: Awaited<ReturnType<typeof openPanel>>) {
  const inputs = wrapper.findAll('input')
  await inputs[0].setValue('*/30 * * * *')
  ;(wrapper.vm as unknown as { newPlan: { model_id: string } }).newPlan.model_id = 'gpt-x'
}

describe('ScheduledTestsPanel 降智判定', () => {
  beforeEach(() => {
    vi.clearAllMocks()
    listByAccount.mockResolvedValue([])
    create.mockResolvedValue({})
  })

  it('默认不显示匹配正文输入，打开开关后显示且必填', async () => {
    const wrapper = await openPanel()

    expect(wrapper.text()).toContain('admin.scheduledTests.degradationEnabled')
    expect(wrapper.find('[data-testid="new-plan-degradation-match-text"] input').exists()).toBe(false)

    // 表单里最后一个开关就是降智判定（前一个是自动恢复）
    const toggles = wrapper.findAll('button[role="switch"]')
    await toggles[toggles.length - 1].trigger('click')
    expect(wrapper.find('[data-testid="new-plan-degradation-match-text"] input').exists()).toBe(true)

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
    }))
  })
})
