import { StrictMode } from 'react'
import ReactDOM from 'react-dom/client'
import {
  QueryCache,
  QueryClient,
  QueryClientProvider,
} from '@tanstack/react-query'
import { RouterProvider, createRouter } from '@tanstack/react-router'
import { translateCurrent } from '@/i18n'
import { toast } from 'sonner'
import { useAuthStore } from '@/stores/auth-store'
import { getApiErrorStatus } from '@/lib/api-client'
import { handleServerError } from '@/lib/handle-server-error'
import { DirectionProvider } from './context/direction-provider'
import { FontProvider } from './context/font-provider'
import { ThemeProvider } from './context/theme-provider'
// Generated Routes
import { routeTree } from './routeTree.gen'
// Styles
import './styles/index.css'

const queryClient = new QueryClient({
  defaultOptions: {
    queries: {
      retry: (failureCount, error) => {
        if (import.meta.env.DEV || failureCount >= 2) return false
        const status = getApiErrorStatus(error)
        return status === 0 || status === 408 || status === 429 || status >= 500
      },
      refetchOnWindowFocus: import.meta.env.PROD,
      staleTime: 10 * 1000, // 10s
    },
    mutations: {
      onError: (error) => {
        handleServerError(error)
      },
    },
  },
  queryCache: new QueryCache({
    onError: (error) => {
      if (getApiErrorStatus(error) !== 401) return
      const { authenticated, reset } = useAuthStore.getState().auth
      if (!authenticated && router.history.location.pathname === '/sign-in')
        return
      reset()
      toast.error(translateCurrent('access.sessionExpired'))
      const redirect = `${router.history.location.href}`
      void router.navigate({ to: '/sign-in', search: { redirect } })
    },
  }),
})

// Authorization changes invalidate row projections and cached lists even when
// the user's list of permission codes is unchanged (for example a narrower scope).
const editorKeys = new Set([
  'roles',
  'role-policy',
  'authz-catalog',
  'menu-configuration',
])
useAuthStore.subscribe(({ auth }, { auth: previous }) => {
  if (auth.session !== previous.session) {
    queryClient.clear()
    return
  }
  if (!auth.loaded) return
  const capabilityChanged =
    !previous.loaded ||
    auth.validUntil !== previous.validUntil ||
    auth.permissions.join('|') !== previous.permissions.join('|') ||
    auth.pageAccess.join('|') !== previous.pageAccess.join('|')
  if (capabilityChanged) {
    void queryClient.resetQueries()
  } else if (auth.revision !== previous.revision) {
    // Keep the editor mounted so stale drafts can show their version conflict.
    void queryClient.invalidateQueries({
      predicate: ({ queryKey }) => editorKeys.has(String(queryKey[0])),
    })
    void queryClient.resetQueries({
      predicate: ({ queryKey }) => !editorKeys.has(String(queryKey[0])),
    })
  }
})

// Create a new router instance
const router = createRouter({
  routeTree,
  basepath: '/admin',
  context: { queryClient },
  defaultPreload: 'intent',
  defaultPreloadStaleTime: 0,
})

// Register the router instance for type safety
declare module '@tanstack/react-router' {
  interface Register {
    router: typeof router
  }
}

// Render the app
const rootElement = document.getElementById('root')!
if (!rootElement.innerHTML) {
  const root = ReactDOM.createRoot(rootElement)
  root.render(
    <StrictMode>
      <QueryClientProvider client={queryClient}>
        <ThemeProvider>
          <FontProvider>
            <DirectionProvider>
              <RouterProvider router={router} />
            </DirectionProvider>
          </FontProvider>
        </ThemeProvider>
      </QueryClientProvider>
    </StrictMode>
  )
}
