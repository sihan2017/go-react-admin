const PUBLIC_ROUTES = new Set(['sign-in', 'auth', 'error'])
const RESERVED_DSH_ROUTES = [
  '/api',
  '/auth',
  '/logout',
  '/oauth',
  '/oidc',
  '/.well-known',
  '/authorize',
  '/userinfo',
  '/revoke',
  '/end_session',
  '/keys',
  '/healthz',
  '/config.js',
  '/sign-in',
  '/error',
  '/apps/dsh',
]

export interface LoginDestination {
  readonly application: 'admin' | 'dsh'
  readonly path: string
}

function firstSegment(pathname: string): string | null {
  try {
    return decodeURIComponent(pathname.split('/')[1] || '').toLowerCase()
  } catch {
    return null
  }
}

function defaultDestination(applications: string[]): LoginDestination {
  return applications.includes('admin')
    ? { application: 'admin', path: '/' }
    : { application: 'dsh', path: '/' }
}

function reservedDshPath(pathname: string): boolean {
  return RESERVED_DSH_ROUTES.some(
    (prefix) => pathname === prefix || pathname.startsWith(`${prefix}/`)
  )
}

/** Prefix a browser-visible Admin target without duplicating the Router basepath. */
export function adminPublicPath(path: string): string {
  if (!path.startsWith('/')) return path
  return path === '/admin' || path.startsWith('/admin/') ? path : `/admin${path}`
}

/**
 * Restrict post-login navigation to an authorized application. Admin paths are
 * returned without their public basepath; DSH paths remain document addresses.
 */
export function loginDestination(
  candidate: string | undefined,
  pageAccess: string[],
  applications: string[]
): LoginDestination {
  const fallback = defaultDestination(applications)
  if (!candidate) return fallback
  if (!candidate.startsWith('/') || candidate.startsWith('//') || candidate.includes('\\')) return fallback

  const pathname = candidate.split(/[?#]/, 1)[0]
  let parsed: URL
  try {
    parsed = new URL(candidate, 'https://gra.test')
  } catch {
    return fallback
  }
  if (parsed.origin !== 'https://gra.test' || parsed.pathname !== pathname) return fallback
  try {
    decodeURIComponent(pathname)
  } catch {
    return fallback
  }

  if (pathname === '/admin' || pathname.startsWith('/admin/')) {
    if (!applications.includes('admin')) return fallback
    const adminPathname = pathname.slice('/admin'.length) || '/'
    const segment = firstSegment(adminPathname)
    if (segment === null || !segment || PUBLIC_ROUTES.has(segment)) return fallback
    if (!pageAccess.includes('*') && !pageAccess.includes(segment)) return fallback
    return { application: 'admin', path: adminPathname + candidate.slice(pathname.length) }
  }

  if (!applications.includes('dsh') || reservedDshPath(pathname)) return fallback
  return { application: 'dsh', path: candidate }
}

/** Follow a typed destination through the Admin router or a DSH document navigation. */
export async function followLoginDestination(
  destination: LoginDestination,
  openAdmin: (path: string) => void | Promise<void>,
  openDsh: (path: string) => void
): Promise<void> {
  if (destination.application === 'dsh') {
    openDsh(destination.path)
    return
  }
  await openAdmin(destination.path)
}
