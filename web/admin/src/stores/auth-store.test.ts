import { beforeEach, describe, expect, it, vi } from 'vitest'

const mocks = vi.hoisted(() => ({
  apiGet: vi.fn(),
  apiPost: vi.fn(() => Promise.resolve(null)),
}))

vi.mock('@/lib/api-client', () => ({
  apiGet: mocks.apiGet,
  apiPost: mocks.apiPost,
}))

async function importAuthStore() {
  const { useAuthStore } = await import('./auth-store')
  return useAuthStore
}

const sampleUser = {
  id: 'u-1',
  username: 'alice',
  display_name: 'Alice',
  email: 'user@example.com',
}

describe('useAuthStore', () => {
  beforeEach(() => {
    vi.clearAllMocks()
    vi.resetModules()
  })

  it('does not expose or persist JavaScript-readable tokens', async () => {
    const useAuthStore = await importAuthStore()

    expect(useAuthStore.getState().auth.authenticated).toBe(false)
    expect(useAuthStore.getState().auth.sessionChecked).toBe(false)
    expect(useAuthStore.getState().auth).not.toHaveProperty('accessToken')
    expect(useAuthStore.getState().auth).not.toHaveProperty('refreshToken')
    expect(document.cookie).not.toContain('gra_admin_access')
    expect(document.cookie).not.toContain('gra_admin_refresh')
  })

  it('restores the shared HttpOnly login session and authorized applications', async () => {
    mocks.apiGet.mockResolvedValueOnce({
      active: true,
      userId: 'u-1',
      applications: [
        { id: 'admin', href: '/' },
        { id: 'dsh', href: '/dsh/' },
      ],
    })
    const useAuthStore = await importAuthStore()

    await useAuthStore.getState().auth.restoreSession()

    expect(mocks.apiGet).toHaveBeenCalledWith('/auth/session')
    expect(useAuthStore.getState().auth.authenticated).toBe(true)
    expect(useAuthStore.getState().auth.sessionChecked).toBe(true)
    expect(useAuthStore.getState().auth.applications).toEqual([
      { id: 'admin', href: '/' },
      { id: 'dsh', href: '/dsh/' },
    ])
  })

  it('marks a missing or expired cookie session as checked and signed out', async () => {
    mocks.apiGet.mockRejectedValueOnce(new Error('unauthorized'))
    const useAuthStore = await importAuthStore()

    await useAuthStore.getState().auth.restoreSession(true)

    expect(useAuthStore.getState().auth.authenticated).toBe(false)
    expect(useAuthStore.getState().auth.sessionChecked).toBe(true)
    expect(useAuthStore.getState().auth.applications).toEqual([])
  })

  it('updates the signed-in user via setUser', async () => {
    const useAuthStore = await importAuthStore()

    useAuthStore.getState().auth.setUser({ ...sampleUser })

    expect(useAuthStore.getState().auth.user).toEqual(sampleUser)
  })

  it('reset clears identity, permissions and application state', async () => {
    const useAuthStore = await importAuthStore()
    useAuthStore.getState().auth.setAuthenticated(true)
    useAuthStore.getState().auth.setUser({ ...sampleUser })

    useAuthStore.getState().auth.reset()

    expect(useAuthStore.getState().auth.user).toBeNull()
    expect(useAuthStore.getState().auth.authenticated).toBe(false)
    expect(useAuthStore.getState().auth.applications).toEqual([])
  })
})
