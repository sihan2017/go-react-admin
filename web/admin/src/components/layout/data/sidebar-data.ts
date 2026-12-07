import {
  Boxes,
  Clock,
  FlaskConical,
  Key,
  KeyRound,
  LayoutDashboard,
  Link2,
  Network,
  RefreshCw,
  ScrollText,
  Settings,
  Table2,
  Users,
} from 'lucide-react'

import type { LucideIcon } from 'lucide-react'

// Stable route identifiers map only to built-in routes. The server controls
// which entries appear, with what labels and in which order and group.
interface NavigationRoute {
  url: string
  titleKey: string
  icon: LucideIcon
  external?: boolean
}

export const navigationRoutes = new Map<string, NavigationRoute>([
  ['dashboard', { url: '/', titleKey: 'nav.dashboard', icon: LayoutDashboard }],
  ['users', { url: '/users', titleKey: 'nav.users', icon: Users }],
  ['orgs', { url: '/orgs', titleKey: 'nav.orgs', icon: Network }],
  ['orgsync', { url: '/orgsync', titleKey: 'nav.orgsync', icon: RefreshCw }],
  ['roles', { url: '/roles', titleKey: 'access.rolePolicies', icon: KeyRound }],
  [
    'simulator',
    { url: '/simulator', titleKey: 'nav.simulator', icon: FlaskConical },
  ],
  ['sso', { url: '/sso', titleKey: 'nav.sso', icon: Link2 }],
  ['apikeys', { url: '/api-keys', titleKey: 'nav.apiKeys', icon: Key }],
  ['models', { url: '/models', titleKey: 'nav.models', icon: Boxes }],
  ['dyn_data', { url: '/data', titleKey: 'nav.dynData', icon: Table2 }],
  ['audit', { url: '/audit', titleKey: 'nav.audit', icon: ScrollText }],
  ['jobs', { url: '/jobs', titleKey: 'nav.jobs', icon: Clock }],
  ['settings', { url: '/settings', titleKey: 'nav.settings', icon: Settings }],
])

const groupTitles = new Map([
  ['menu:workspace', 'nav.overview'],
  ['menu:org', 'nav.orgGroup'],
  ['menu:authz', 'access.center'],
  ['menu:iam', 'access.identity'],
  ['menu:meta', 'nav.metaGroup'],
  ['menu:system', 'nav.systemGroup'],
])

export function menuTitleKey(code: string, routeKey: string) {
  return navigationRoutes.get(routeKey)?.titleKey ?? groupTitles.get(code)
}

export function getRouteKey(pathname: string): string | undefined {
  for (const [key, { url, external }] of navigationRoutes) {
    if (!external && (pathname === url || (url !== '/' && pathname.startsWith(`${url}/`)))) {
      return key
    }
  }
}
