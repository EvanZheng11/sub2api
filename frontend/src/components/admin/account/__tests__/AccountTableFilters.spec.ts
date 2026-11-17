import { afterEach, describe, expect, it, vi } from 'vitest'
import { mount } from '@vue/test-utils'
import { reactive } from 'vue'
import AccountTableFilters from '../AccountTableFilters.vue'
import { DEFAULT_ACCOUNT_STATUS_FILTER } from '@/utils/accountStatusFilter'

vi.mock('vue-i18n', () => ({ useI18n: () => ({ t: (key: string) => key }) }))

const wrappers: ReturnType<typeof mount>[] = []
afterEach(() => { wrappers.forEach(wrapper => wrapper.unmount()); wrappers.length = 0 })

function mountFilters() {
  const filters = reactive({ platform: '', type: '', status: DEFAULT_ACCOUNT_STATUS_FILTER, privacy_mode: '', group: '' })
  const wrapper = mount(AccountTableFilters, {
    attachTo: document.body,
    props: {
      searchQuery: '', filters,
      'onUpdate:filters': (value: Record<string, string>) => Object.assign(filters, value)
    },
    global: { stubs: { Select: true, SearchInput: true, Icon: true } }
  })
  wrappers.push(wrapper)
  return { wrapper, filters }
}

describe('账号管理状态多选', () => {
  it('显示三个默认勾选状态，勾选和取消后保持展开并通知刷新', async () => {
    const { wrapper, filters } = mountFilters()
    await wrapper.get('button[aria-expanded]').trigger('click')
    const checkedValues = () => wrapper.findAll('input:checked').map(input => input.element.getAttribute('value'))
    expect(checkedValues()).toEqual(['active', 'rate_limited', 'temp_unschedulable'])
    await wrapper.get('input[value="error"]').setValue(true)
    expect(filters.status).toBe(`${DEFAULT_ACCOUNT_STATUS_FILTER},error`)
    expect(wrapper.get('button[aria-expanded]').attributes('aria-expanded')).toBe('true')
    await wrapper.get('input[value="rate_limited"]').setValue(false)
    expect(checkedValues()).toEqual(['active', 'error', 'temp_unschedulable'])
    expect(wrapper.emitted('change')).toHaveLength(2)
  })

  it('全部状态清除限制，之后仍可继续勾选', async () => {
    const { wrapper, filters } = mountFilters()
    await wrapper.get('button[aria-expanded]').trigger('click')
    await wrapper.get('[role="group"] button').trigger('click')
    expect(filters.status).toBe('')
    expect(wrapper.findAll('input:checked')).toHaveLength(0)
    await wrapper.get('input[value="inactive"]').setValue(true)
    expect(filters.status).toBe('inactive')
  })

  it('Esc 和外部按下可关闭下拉', async () => {
    const { wrapper } = mountFilters()
    const trigger = wrapper.get('button[aria-expanded]')
    await trigger.trigger('click')
    await wrapper.get('input[value="active"]').trigger('keydown', { key: 'Escape' })
    expect(trigger.attributes('aria-expanded')).toBe('false')
    expect(document.activeElement).toBe(trigger.element)
    await trigger.trigger('click')
    document.body.dispatchEvent(new MouseEvent('mousedown', { bubbles: true }))
    await wrapper.vm.$nextTick()
    expect(trigger.attributes('aria-expanded')).toBe('false')
  })
})
