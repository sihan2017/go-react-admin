import { useEffect } from 'react'
import { createFileRoute, Outlet, redirect } from '@tanstack/react-router'
import { AuthenticatedLayout } from '@/components/layout/authenticated-layout'
import { isExpired, useAuthStore } from '@/stores/auth-store'
import { adminPublicPath } from '@/features/auth/sign-in/login-destination'

export const Route = createFileRoute('/_authenticated')({
  beforeLoad: async ({ location }) => {
    const { auth } = useAuthStore.getState()
    await auth.restoreSession()
    const current = useAuthStore.getState().auth
    if (!current.authenticated) {
      throw redirect({
        to: '/sign-in',
        search: {
          return_to: adminPublicPath(
            `${location.pathname}${location.searchStr}${location.hash}`
          ),
        },
      })
    }
    if (!current.loaded || isExpired(current.validUntil)) {
      try {
        await current.hydrate()
      } catch (error) {
        if (useAuthStore.getState().auth.authenticated) throw error
      }
    }
  },
  component: AuthenticatedRouteLayout,
})

function AuthenticatedRouteLayout() {
  const {
    authenticated,
    validUntil,
    expireCapabilities,
    hydrate,
  } = useAuthStore((s) => s.auth)

  useEffect(() => {
    if (!authenticated) return
    const interval = window.setInterval(() => {
      if (isExpired(useAuthStore.getState().auth.validUntil)) {
        useAuthStore
          .getState()
          .auth.hydrate()
          .catch(() => {
            if (useAuthStore.getState().auth.authenticated) {
              useAuthStore.getState().auth.expireCapabilities()
            }
          })
      }
    }, 60_000)
    return () => window.clearInterval(interval)
  }, [authenticated, validUntil, expireCapabilities, hydrate])

  if (!authenticated) return null
  return (
    <AuthenticatedLayout>
      <Outlet />
    </AuthenticatedLayout>
  )
}
