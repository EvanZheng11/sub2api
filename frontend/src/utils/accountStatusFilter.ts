export const ACCOUNT_FILTER_STATUSES = [
  'active',
  'inactive',
  'error',
  'rate_limited',
  'temp_unschedulable',
  'unschedulable'
] as const

export const DEFAULT_ACCOUNT_STATUS_FILTER = 'active,rate_limited,temp_unschedulable'

export function parseAccountStatusFilter(value: string): string[] {
  return [...new Set(value.split(',').map(status => status.trim()).filter(Boolean))]
}

export function restoreAccountStatusFilter(values: Record<string, unknown>): string {
  const isStatus = (value: unknown) =>
    typeof value === 'string' && ACCOUNT_FILTER_STATUSES.some(status => status === value)

  // 新格式的空数组表示用户主动选择全部；旧格式的空字符串升级为新的默认值。
  if (Array.isArray(values.statuses)) {
    return values.statuses.every(isStatus)
      ? [...new Set(values.statuses)].join(',')
      : DEFAULT_ACCOUNT_STATUS_FILTER
  }
  if (typeof values.status === 'string' && values.status) {
    const statuses = parseAccountStatusFilter(values.status)
    if (statuses.length > 0 && statuses.every(isStatus)) return statuses.join(',')
  }
  return DEFAULT_ACCOUNT_STATUS_FILTER
}

interface AccountStatusFields {
  status: string
  schedulable: boolean
  rate_limit_reset_at?: string | null
  temp_unschedulable_until?: string | null
}

export function matchesAccountStatusFilter(account: AccountStatusFields, filter: string): boolean {
  const statuses = parseAccountStatusFilter(filter)
  if (statuses.length === 0) return true

  const now = Date.now()
  const isRateLimited = !!account.rate_limit_reset_at && new Date(account.rate_limit_reset_at).getTime() > now
  const isTempUnschedulable = !!account.temp_unschedulable_until && new Date(account.temp_unschedulable_until).getTime() > now

  return statuses.some(status => {
    switch (status) {
      case 'active':
        return account.status === 'active' && account.schedulable && !isRateLimited && !isTempUnschedulable
      case 'rate_limited':
        return account.status === 'active' && isRateLimited && !isTempUnschedulable
      case 'temp_unschedulable':
        return account.status === 'active' && isTempUnschedulable
      case 'unschedulable':
        return account.status === 'active' && !account.schedulable && !isRateLimited && !isTempUnschedulable
      default:
        return account.status === status
    }
  })
}
