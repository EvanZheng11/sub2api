import { describe, expect, it, vi } from 'vitest'
import { mount } from '@vue/test-utils'

import UsageTable from '../UsageTable.vue'

vi.mock('@/utils/ipGeoLookup', () => ({ fetchBatch: vi.fn(), getEntry: vi.fn(() => ({ status: 'idle' })) }))
vi.mock('@/stores/app', () => ({ useAppStore: () => ({ showSuccess: vi.fn(), showError: vi.fn() }) }))
vi.mock('vue-i18n', async (importOriginal) => ({
  ...await importOriginal<typeof import('vue-i18n')>(),
  useI18n: () => ({ t: (key: string) => key }),
}))

const DataTableStub = {
  props: ['data'],
  template: `
    <div>
      <div v-for="row in data" :key="row.id" :data-row-id="row.id">
        <slot name="cell-account" :row="row" />
      </div>
    </div>
  `,
}

const mountTable = (data: unknown[]) =>
  mount(UsageTable, {
    props: { data: data as never, loading: false, columns: [{ key: 'account', label: 'Account' }] },
    global: { stubs: { DataTable: DataTableStub, EmptyState: true, Icon: true } },
  })

describe('UsageTable 账号列降智标记', () => {
  it('account.degraded 为真时在账号名旁显示降智标记', () => {
    const wrapper = mountTable([
      { id: 1, account: { id: 9, name: 'acc-a', degraded: true } },
      { id: 2, account: { id: 10, name: 'acc-b', degraded: false } },
      { id: 3 },
    ])

    expect(wrapper.get('[data-row-id="1"]').text()).toContain('acc-a')
    expect(wrapper.find('[data-row-id="1"] [data-testid="account-degraded-badge"]').exists()).toBe(true)
    expect(wrapper.find('[data-row-id="2"] [data-testid="account-degraded-badge"]').exists()).toBe(false)
    expect(wrapper.get('[data-row-id="3"]').text()).toContain('-')
    wrapper.unmount()
  })
})
