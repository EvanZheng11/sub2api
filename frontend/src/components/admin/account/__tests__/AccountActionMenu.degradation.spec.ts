import { describe, expect, it, vi } from 'vitest'
import { mount } from '@vue/test-utils'

import AccountActionMenu from '../AccountActionMenu.vue'
import type { Account } from '@/types'

vi.mock('vue-i18n', async (importOriginal) => ({
  ...await importOriginal<typeof import('vue-i18n')>(),
  useI18n: () => ({ t: (key: string) => key }),
}))

vi.mock('@/utils/accountQuota', () => ({ supportsAccountQuota: () => false }))

function makeAccount(overrides: Partial<Account>): Account {
  return {
    id: 1,
    name: 'test-account',
    platform: 'anthropic',
    type: 'apikey',
    proxy_id: null,
    concurrency: 1,
    priority: 50,
    status: 'active',
    error_message: null,
    last_used_at: null,
    expires_at: null,
    auto_pause_on_expired: false,
    created_at: '2026-01-01T00:00:00Z',
    updated_at: '2026-01-01T00:00:00Z',
    schedulable: true,
    rate_limited_at: null,
    rate_limit_reset_at: null,
    overload_until: null,
    temp_unschedulable_until: null,
    temp_unschedulable_reason: null,
    session_window_start: null,
    session_window_end: null,
    session_window_status: null,
    ...overrides,
  }
}

const anchorRect = new DOMRect(100, 100, 24, 24)
const getBodyButtons = () => Array.from(document.body.querySelectorAll('button'))

function mountMenu(account: Account) {
  return mount(AccountActionMenu, {
    props: { show: true, account, anchorRect },
    attachTo: document.body,
  })
}

describe('AccountActionMenu — 清除降智', () => {
  it('account.degraded 为真时显示「清除降智」并派发事件', async () => {
    const account = makeAccount({ degraded: true })
    const wrapper = mountMenu(account)

    const button = getBodyButtons().find((item) => item.textContent?.includes('admin.accounts.clearDegradation'))
    expect(button).toBeDefined()

    button!.click()
    await wrapper.vm.$nextTick()
    expect(wrapper.emitted('clear-degradation')?.[0]?.[0]).toMatchObject({ id: 1, degraded: true })
    wrapper.unmount()
  })

  it('未降智账号不显示「清除降智」', () => {
    const wrapper = mountMenu(makeAccount({ degraded: false }))
    expect(document.body.textContent).not.toContain('admin.accounts.clearDegradation')
    wrapper.unmount()
  })
})
