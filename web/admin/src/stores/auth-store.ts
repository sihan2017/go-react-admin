import { create } from 'zustand'

export function isExpired(validUntil: string | null): boolean {
  return !!validUntil && new Date(validUntil).getTime() <= Date.now()
}

export interface AuthUser {
  id: string
  code?: string
  username: string
  display_name: string
  gender?: string
  email: string
  phone?: string
  title?: string
  avatar_url?: string
  primary_org_id?: string | null
  source?: string
  ext?: Record<string, unknown>
}

export interface MenuNode {
  code: string
  name: string
  path: string
  icon: string
  sort_order: number
  route_key: string
  title_key?: string
  title_overrides?: Record<string, string> | null
  children?: MenuNode[]
}

type EndpointFields = Record<
  string,
  Record<
    string,
    { read_mode: 'plain' | 'hidden' | 'masked'; writable: boolean }
  >
>

export interface CapabilitiesResp {
  roles: string[]
  permissions: string[]
  menus: MenuNode[]
  is_super_admin: boolean
  page_access: string[]
  endpoint_fields?: EndpointFields
  authorization_revision: number
  valid_until: string | null
}

export interface AuthApplication {
  id: 'admin' | 'dsh'
  href: string
}

interface LoginSessionResponse {
  active: boolean
  userId?: string
  applications: AuthApplication[]
}

let hydration: { session: number; promise: Promise<void> } | undefined
let sessionRestore: Promise<void> | undefined

interface AuthState {
  auth: {
    user: AuthUser | null
    authenticated: boolean
    sessionChecked: boolean
    applications: AuthApplication[]
    setAuthenticated: (authenticated: boolean) => void
    restoreSession: (force?: boolean) => Promise<void>
    roles: string[]
    permissions: string[]
    menus: MenuNode[]
    isSuperAdmin: boolean
    loaded: boolean
    pageAccess: string[]
    endpointFields: EndpointFields
    revision: number
    validUntil: string | null
    session: number
    capabilitiesError: unknown
    expireCapabilities: (error?: unknown) => void
    setUser: (user: AuthUser | null) => void
    setCapabilities: (caps: CapabilitiesResp) => void
    hasPermission: (perm: string) => boolean
    hydrate: (afterChange?: boolean) => Promise<void>
    logout: () => Promise<void>
    reset: () => void
  }
}

const emptyCapabilities = {
  roles: [] as string[],
  permissions: [] as string[],
  menus: [] as MenuNode[],
  pageAccess: [] as string[],
  endpointFields: {} as EndpointFields,
  isSuperAdmin: false,
  revision: 0,
  validUntil: null,
  loaded: false,
  capabilitiesError: null as unknown,
}

export const useAuthStore = create<AuthState>()((set, get) => {
  const clearIdentity = (sessionChecked: boolean) =>
    set((s) => ({
      auth: {
        ...s.auth,
        user: null,
        authenticated: false,
        sessionChecked,
        applications: [],
        ...emptyCapabilities,
        session: s.auth.session + 1,
      },
    }))

  return {
    auth: {
      user: null,
      authenticated: false,
      sessionChecked: false,
      applications: [],
      setAuthenticated: (authenticated) =>
        set((s) => ({
          auth: { ...s.auth, authenticated, sessionChecked: true },
        })),
      restoreSession: async (force = false) => {
        if (get().auth.sessionChecked && !force) return
        if (!sessionRestore) {
          const request = (async () => {
            try {
              const { apiGet } = await import('@/lib/api-client')
              const session = await apiGet<LoginSessionResponse>(
                '/auth/session'
              )
              if (!session.active) {
                clearIdentity(true)
                return
              }
              set((s) => ({
                auth: {
                  ...s.auth,
                  authenticated: true,
                  sessionChecked: true,
                  applications: session.applications || [],
                },
              }))
            } catch {
              clearIdentity(true)
            } finally {
              sessionRestore = undefined
            }
          })()
          sessionRestore = request
        }
        return sessionRestore
      },
      ...emptyCapabilities,
      session: 0,
      expireCapabilities: (error) =>
        set((s) => ({
          auth: { ...s.auth, loaded: false, capabilitiesError: error ?? null },
        })),
      setUser: (user) => set((s) => ({ auth: { ...s.auth, user } })),
      setCapabilities: (caps) =>
        set((s) => ({
          auth: {
            ...s.auth,
            roles: caps.roles || [],
            permissions: caps.permissions || [],
            menus: caps.menus || [],
            isSuperAdmin: !!caps.is_super_admin,
            pageAccess: caps.page_access ?? [],
            endpointFields: caps.endpoint_fields ?? {},
            revision: caps.authorization_revision,
            validUntil: caps.valid_until,
            loaded: true,
            capabilitiesError: null,
          },
        })),
      hasPermission: (perm) => {
        const { permissions, loaded } = get().auth
        return loaded && permissions.includes(perm)
      },
      hydrate: (afterChange = false) => {
        const { authenticated, session } = get().auth
        if (!authenticated) return Promise.resolve()
        if (hydration?.session === session) {
          if (!afterChange) return hydration.promise
          return hydration.promise
            .catch(() => {})
            .then(() => {
              if (get().auth.session === session) return get().auth.hydrate()
            })
        }

        const promise = (async () => {
          const { apiGet } = await import('@/lib/api-client')
          const [me, caps] = await Promise.all([
            apiGet<{
              user: AuthUser | null
              principal: {
                id: string
                username?: string
                display_name?: string
              }
            }>('/api/v1/me'),
            apiGet<CapabilitiesResp>('/api/v1/me/permissions'),
          ])
          const user: AuthUser | null =
            me.user ||
            (me.principal?.id
              ? {
                  id: me.principal.id,
                  username: me.principal.username || me.principal.id,
                  display_name:
                    me.principal.display_name ||
                    me.principal.username ||
                    'User',
                  email: '',
                }
              : null)
          if (get().auth.session === session) {
            get().auth.setUser(user)
            get().auth.setCapabilities(caps)
          }
        })().finally(() => {
          if (hydration?.promise === promise) hydration = undefined
        })
        hydration = { session, promise }
        return promise
      },
      logout: async () => {
        const { authenticated, session } = get().auth
        try {
          if (authenticated) {
            const { apiPost } = await import('@/lib/api-client')
            await apiPost('/api/v1/auth/logout', {})
          }
        } catch {
          // Local logout still clears all browser-visible authorization state.
        }
        if (get().auth.session === session) get().auth.reset()
      },
      reset: () => clearIdentity(false),
    },
  }
})
