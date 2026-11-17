import { afterEach, describe, expect, it, vi } from 'vitest'
import { DEFAULT_ACCOUNT_STATUS_FILTER, matchesAccountStatusFilter, parseAccountStatusFilter, restoreAccountStatusFilter } from '../accountStatusFilter'

const normal = { status: 'active', schedulable: true }
const future = '2026-11-18T00:00:00Z'
const now = '2026-11-17T00:00:00Z'

afterEach(() => vi.useRealTimers())

describe('账号状态筛选', () => {
  it('去重并解析多选参数', () => {
    expect(parseAccountStatusFilter(' active,rate_limited,active, ')).toEqual(['active', 'rate_limited'])
    expect(parseAccountStatusFilter('')).toEqual([])
  })

  it.each([{}, { status: '' }, { status: 'invalid' }, { statuses: ['invalid'] }])('未配置或无效旧配置使用三个默认状态：%j', values => {
    expect(restoreAccountStatusFilter(values)).toBe(DEFAULT_ACCOUNT_STATUS_FILTER)
  })

  it('保留旧单状态选择与新的多状态选择', () => {
    expect(restoreAccountStatusFilter({ status: 'error' })).toBe('error')
    expect(restoreAccountStatusFilter({ statuses: ['active', 'error', 'active'] })).toBe('active,error')
  })

  it('保留用户主动选择全部状态', () => {
    expect(restoreAccountStatusFilter({ statuses: [] })).toBe('')
  })

  it('默认状态按并集匹配，排除停用、异常和手动不可调度', () => {
    vi.useFakeTimers().setSystemTime(new Date(now))
    for (const account of [normal, { ...normal, rate_limit_reset_at: future }, { ...normal, temp_unschedulable_until: future }]) {
      expect(matchesAccountStatusFilter(account, DEFAULT_ACCOUNT_STATUS_FILTER)).toBe(true)
    }
    for (const account of [{ ...normal, status: 'inactive' }, { ...normal, status: 'error' }, { ...normal, schedulable: false }]) {
      expect(matchesAccountStatusFilter(account, DEFAULT_ACCOUNT_STATUS_FILTER)).toBe(false)
    }
  })

  it('任意组合和全部状态均可筛选', () => {
    expect(matchesAccountStatusFilter(normal, 'error,inactive')).toBe(false)
    expect(matchesAccountStatusFilter({ ...normal, status: 'error' }, 'error,inactive')).toBe(true)
    expect(matchesAccountStatusFilter({ ...normal, status: 'inactive' }, 'error,inactive')).toBe(true)
    expect(matchesAccountStatusFilter({ ...normal, status: 'error' }, '')).toBe(true)
  })

  it('临时不可调度优先于限流，过期时间恰好等于当前时恢复正常', () => {
    vi.useFakeTimers().setSystemTime(new Date(now))
    const blocked = { ...normal, rate_limit_reset_at: future, temp_unschedulable_until: future }
    expect(matchesAccountStatusFilter(blocked, 'rate_limited')).toBe(false)
    expect(matchesAccountStatusFilter(blocked, 'temp_unschedulable')).toBe(true)
    expect(matchesAccountStatusFilter({ ...normal, rate_limit_reset_at: now, temp_unschedulable_until: now }, 'active')).toBe(true)
    expect(matchesAccountStatusFilter({ ...normal, schedulable: false, rate_limit_reset_at: now }, 'unschedulable')).toBe(true)
  })
})
