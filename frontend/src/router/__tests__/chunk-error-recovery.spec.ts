import { beforeEach, describe, expect, it, vi } from 'vitest'

type ErrorHandler = (error: unknown, to?: { fullPath?: string }) => void

const routerHarness = vi.hoisted(() => ({
  onError: null as ErrorHandler | null,
}))

vi.mock('vue-router', () => ({
  createWebHistory: vi.fn(() => ({})),
  createRouter: vi.fn(() => ({
    beforeEach: vi.fn(),
    afterEach: vi.fn(),
    onError: vi.fn((handler: ErrorHandler) => {
      routerHarness.onError = handler
    }),
  })),
}))

vi.mock('@/stores/auth', () => ({
  useAuthStore: () => ({
    checkAuth: vi.fn(),
    isAuthenticated: false,
    isAdmin: false,
  }),
}))

vi.mock('@/stores/app', () => ({
  useAppStore: () => ({
    siteName: 'Sub2API',
    backendModeEnabled: false,
    publicSettingsLoaded: false,
    cachedPublicSettings: null,
    fetchPublicSettings: vi.fn(),
  }),
}))

vi.mock('@/stores/adminCompliance', () => ({
  useAdminComplianceStore: () => ({
    initialized: true,
    fetchStatus: vi.fn(),
    requireAcknowledgement: vi.fn(),
  }),
}))

vi.mock('@/composables/useNavigationLoading', () => ({
  useNavigationLoadingState: () => ({
    startNavigation: vi.fn(),
    endNavigation: vi.fn(),
    isLoading: { value: false },
  }),
}))

vi.mock('@/composables/useRoutePrefetch', () => ({
  useRoutePrefetch: () => ({
    triggerPrefetch: vi.fn(),
    cancelPendingPrefetch: vi.fn(),
    resetPrefetchState: vi.fn(),
  }),
}))

vi.mock('@/api/setup', () => ({
  getSetupStatus: vi.fn().mockResolvedValue({ needs_setup: false }),
}))

describe('router chunk error recovery', () => {
  beforeEach(() => {
    vi.resetModules()
    sessionStorage.clear()
    window.history.replaceState({}, '', '/login?redirect=/admin/accounts')
  })

  async function loadRouterWithRecoverSpy() {
    const recover = vi.fn()
    vi.doMock('@/utils/chunkLoadError', async () => {
      const actual = await vi.importActual<typeof import('@/utils/chunkLoadError')>(
        '@/utils/chunkLoadError',
      )
      return {
        ...actual,
        recoverFromChunkLoadError: recover,
      }
    })

    await import('@/router')
    return recover
  }

  it('recovers from Safari module-script failures and keeps the requested route', async () => {
    const recover = await loadRouterWithRecoverSpy()

    routerHarness.onError?.(
      new Error('Importing a module script failed.'),
      { fullPath: '/admin/accounts' },
    )

    expect(recover).toHaveBeenCalledWith('/admin/accounts')
  })

  it('ignores non-chunk navigation errors', async () => {
    const recover = await loadRouterWithRecoverSpy()

    routerHarness.onError?.(new Error('Invalid credentials'), { fullPath: '/login' })

    expect(recover).not.toHaveBeenCalled()
  })
})
