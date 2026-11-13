import { beforeAll, describe, expect, it, vi } from 'vitest'

// 路由可达性：定时测试对普通用户只读开放（/scheduled-tests 只需登录），
// 管理入口仍是 /admin/scheduled-tests（需管理员），两者复用同一个页面组件。

const harness = vi.hoisted(() => ({ routes: [] as Array<Record<string, any>> }))

const authStore = vi.hoisted(() => ({
  checkAuth: vi.fn(),
  isAuthenticated: true,
  isAdmin: false,
  isSimpleMode: false,
  hasPendingAuthSession: false
}))

vi.mock('vue-router', () => ({
  createWebHistory: vi.fn(() => ({})),
  createRouter: vi.fn((options: { routes: Array<Record<string, unknown>> }) => {
    harness.routes = options.routes
    return {
      beforeEach: vi.fn(),
      afterEach: vi.fn(),
      onError: vi.fn()
    }
  })
}))

vi.mock('@/stores/auth', () => ({
  useAuthStore: () => authStore
}))

vi.mock('@/stores/app', () => ({
  useAppStore: () => ({
    siteName: 'Sub2API',
    backendModeEnabled: false,
    publicSettingsLoaded: false,
    cachedPublicSettings: null,
    fetchPublicSettings: vi.fn()
  })
}))

vi.mock('@/stores/adminSettings', () => ({
  useAdminSettingsStore: () => ({ customMenuItems: [], fetch: vi.fn() })
}))

vi.mock('@/stores/adminCompliance', () => ({
  useAdminComplianceStore: () => ({
    initialized: true,
    fetchStatus: vi.fn(),
    requireAcknowledgement: vi.fn()
  })
}))

vi.mock('@/composables/useNavigationLoading', () => ({
  useNavigationLoadingState: () => ({
    startNavigation: vi.fn(),
    endNavigation: vi.fn(),
    isLoading: { value: false }
  })
}))

vi.mock('@/composables/useRoutePrefetch', () => ({
  useRoutePrefetch: () => ({
    triggerPrefetch: vi.fn(),
    cancelPendingPrefetch: vi.fn(),
    resetPrefetchState: vi.fn()
  })
}))

function findRoute(path: string): Record<string, any> {
  const route = harness.routes.find((item) => item.path === path)
  if (!route) throw new Error(`未找到路由 ${path}`)
  return route
}

describe('定时测试路由', () => {
  beforeAll(async () => {
    await import('@/router')
  })

  it('普通用户在 /scheduled-tests 可直接进入，不需要管理员身份', () => {
    const route = findRoute('/scheduled-tests')
    expect(route.name).toBe('ScheduledTests')
    expect(route.meta).toMatchObject({ requiresAuth: true, requiresAdmin: false })
  })

  it('管理入口 /admin/scheduled-tests 仍要求管理员', () => {
    const route = findRoute('/admin/scheduled-tests')
    expect(route.meta).toMatchObject({ requiresAuth: true, requiresAdmin: true })
  })

  it('用户与管理入口复用同一个定时测试页面组件', () => {
    expect(String(findRoute('/scheduled-tests').component)).toBe(
      String(findRoute('/admin/scheduled-tests').component)
    )
  })
})
