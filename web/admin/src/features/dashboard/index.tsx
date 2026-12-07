import { lazy, Suspense } from 'react'
import { useQuery } from '@tanstack/react-query'
import { Link } from '@tanstack/react-router'
import { useI18n } from '@/i18n'
import {
  Activity,
  Briefcase,
  Building2,
  KeyRound,
  Server,
  ShieldCheck,
  Users,
} from 'lucide-react'
import { useAuthStore } from '@/stores/auth-store'
import { apiGet } from '@/lib/api-client'
import { Avatar, AvatarFallback, AvatarImage } from '@/components/ui/avatar'
import { Badge } from '@/components/ui/badge'
import { Button } from '@/components/ui/button'
import {
  Card,
  CardContent,
  CardDescription,
  CardHeader,
  CardTitle,
} from '@/components/ui/card'
import { Skeleton } from '@/components/ui/skeleton'
import { Header } from '@/components/layout/header'
import { Main } from '@/components/layout/main'
import { QueryState } from '@/components/query-state'
import { TopBarActions } from '@/components/top-bar-actions'

// recharts and its d3 helpers weigh ~150 kB gzipped. Loading them lazily keeps that
// cost out of the shared authenticated bundle, so other admin pages stay light.
const OrgDepthChart = lazy(() =>
  import('./org-depth-chart').then((m) => ({ default: m.OrgDepthChart }))
)
const UserSourceChart = lazy(() =>
  import('./user-source-chart').then((m) => ({ default: m.UserSourceChart }))
)

interface SystemInfo {
  mode: string
  issuer: string
  drivers: Record<string, string | boolean>
}

interface OverviewStats {
  orgs_total: number
  org_levels: number
  positions_total: number
  roles_total: number
  audit_total: number
  orgs_by_depth: Array<{ key: string; count: number }>
}

interface PersonnelStats {
  users_total: number
  users_active: number
  users_by_gender: Array<{ key: string; count: number }>
  users_by_source: Array<{ key: string; count: number }>
  users_by_status: Array<{ key: string; count: number }>
  users_by_organization: Array<{ key: string; count: number }>
}

/** Keeps the card height stable while the chart chunk is being fetched. */
function ChartSkeleton({ height }: { height: number }) {
  return <Skeleton className='w-full' style={{ height }} />
}

export function Dashboard() {
  const canAdmin = useAuthStore(
    (s) =>
      s.auth.hasPermission('api:platform.overview.stats') &&
      (s.auth.hasPermission('ui:dashboard:overview') ||
        s.auth.hasPermission('ui:dashboard:org_depth'))
  )
  return canAdmin ? <AdminDashboard /> : <PersonalDashboard />
}

function PersonalDashboard() {
  const { t } = useI18n()
  const { user, roles } = useAuthStore((s) => s.auth)

  return (
    <>
      <Header fixed>
        <TopBarActions />
      </Header>

      <Main className='space-y-3'>
        <div>
          <h1 className='text-2xl font-bold tracking-tight'>
            {t('dashboard.personalWelcome', {
              name: user?.display_name || user?.username || '',
            })}
          </h1>
        </div>

        <Card>
          <CardHeader>
            <CardTitle className='text-base'>
              {t('dashboard.myProfileTitle')}
            </CardTitle>
          </CardHeader>
          <CardContent className='flex flex-wrap items-center gap-4'>
            <Avatar className='h-16 w-16 border'>
              <AvatarImage src={user?.avatar_url} />
              <AvatarFallback>
                {(user?.display_name || user?.username || 'U')
                  .slice(0, 2)
                  .toUpperCase()}
              </AvatarFallback>
            </Avatar>
            <div className='min-w-0 flex-1 space-y-1.5'>
              <div className='flex flex-wrap items-center gap-2'>
                <span className='text-base font-semibold'>
                  {user?.display_name || user?.username}
                </span>
                {user?.code && (
                  <Badge variant='outline' className='font-mono text-xs'>
                    {user.code}
                  </Badge>
                )}
                <Badge variant='secondary' className='text-xs'>
                  {user?.source || 'local'}
                </Badge>
              </div>
              <div className='text-xs text-muted-foreground'>
                {[user?.email, user?.phone].filter(Boolean).join(' · ')}
              </div>
              <div className='flex flex-wrap items-center gap-1.5'>
                <span className='text-xs text-muted-foreground'>
                  {t('dashboard.myRoles')}:
                </span>
                {roles.map((r) => (
                  <Badge key={r} className='text-xs'>
                    {r}
                  </Badge>
                ))}
              </div>
            </div>
            <Button variant='outline' size='sm' asChild>
              <Link to='/settings'>{t('dashboard.goProfile')}</Link>
            </Button>
          </CardContent>
        </Card>
        <PersonnelStatistics />
      </Main>
    </>
  )
}

function AdminDashboard() {
  const { t } = useI18n()
  const { user, roles } = useAuthStore((s) => s.auth)

  const canReadSystem = useAuthStore((s) =>
    s.auth.hasPermission('api:platform.system.info')
  )
  const canSeeOverview = useAuthStore((s) =>
    s.auth.hasPermission('ui:dashboard:overview')
  )
  const canSeeOrgDepth = useAuthStore((s) =>
    s.auth.hasPermission('ui:dashboard:org_depth')
  )
  const { data: sysInfo } = useQuery({
    enabled: canReadSystem,
    queryKey: ['system-info'],
    queryFn: () => apiGet<SystemInfo>('/api/v1/system/info'),
  })

  const { data: stats } = useQuery({
    queryKey: ['stats-overview'],
    queryFn: () => apiGet<OverviewStats>('/api/v1/stats/overview'),
  })

  const canReadAudit = useAuthStore(
    (s) =>
      s.auth.hasPermission('api:audit.log.list') &&
      s.auth.hasPermission('ui:dashboard:activity')
  )
  const { data: auditPage } = useQuery({
    enabled: canReadAudit,
    queryKey: ['audit-recent'],
    queryFn: () =>
      apiGet<{
        items: Array<{
          id: string
          action: string
          principal_kind: string
          principal_id: string
          actor_id?: string
          status_code: number
          created_at: string
        }>
        total: number
      }>('/api/v1/audit-logs', { page: 1, page_size: 6 }),
  })

  return (
    <>
      <Header fixed>
        <TopBarActions />
      </Header>

      <Main className='space-y-3'>
        <div className='flex flex-wrap items-center justify-between gap-2'>
          <div>
            <h1 className='text-2xl font-bold tracking-tight'>
              {t('dashboard.title')}
            </h1>
            <p className='text-sm text-muted-foreground'>
              {t('dashboard.currentUser', {
                name: user?.display_name || user?.username || 'Admin',
                roles: roles.join(', ') || 'super_admin',
              })}
            </p>
          </div>
          {sysInfo && (
            <Badge
              variant={sysInfo.mode === 'distributed' ? 'default' : 'secondary'}
              className='px-3 py-1 text-xs'
            >
              {t('dashboard.deployMode', { mode: sysInfo.mode.toUpperCase() })}
            </Badge>
          )}
        </div>

        {canSeeOverview && (
          <div className='grid gap-4 sm:grid-cols-2 lg:grid-cols-3'>
            <Card>
              <CardHeader className='flex flex-row items-center justify-between pb-2'>
                <CardTitle className='text-sm font-medium'>
                  {t('dashboard.totalOrgs')}
                </CardTitle>
                <Building2 className='h-4 w-4 text-muted-foreground' />
              </CardHeader>
              <CardContent>
                <div className='text-2xl font-bold'>
                  {stats?.orgs_total?.toLocaleString() ?? '-'}
                </div>
                <p className='text-xs text-muted-foreground'>
                  {t('dashboard.totalOrgsDesc', {
                    levels: stats?.org_levels ?? 1,
                    maxDepth: Math.max(0, (stats?.org_levels ?? 1) - 1),
                  })}
                </p>
              </CardContent>
            </Card>

            <Card>
              <CardHeader className='flex flex-row items-center justify-between pb-2'>
                <CardTitle className='text-sm font-medium'>
                  {t('dashboard.totalPositions')}
                </CardTitle>
                <Briefcase className='h-4 w-4 text-muted-foreground' />
              </CardHeader>
              <CardContent>
                <div className='text-2xl font-bold'>
                  {stats?.positions_total ?? '-'}
                </div>
                <p className='text-xs text-muted-foreground'>
                  {t('dashboard.totalPositionsDesc')}
                </p>
              </CardContent>
            </Card>

            <Card>
              <CardHeader className='flex flex-row items-center justify-between pb-2'>
                <CardTitle className='text-sm font-medium'>
                  {t('dashboard.totalRolesAndAudit')}
                </CardTitle>
                <KeyRound className='h-4 w-4 text-muted-foreground' />
              </CardHeader>
              <CardContent>
                <div className='text-2xl font-bold'>
                  {stats ? `${stats.roles_total} / ${stats.audit_total}` : '-'}
                </div>
                <p className='text-xs text-muted-foreground'>
                  {t('dashboard.totalRolesDesc')}
                </p>
              </CardContent>
            </Card>
          </div>
        )}

        <div className='grid gap-4 lg:grid-cols-2'>
          {canSeeOrgDepth && (
            <Card>
              <CardHeader>
                <CardTitle className='text-base'>
                  {t('dashboard.orgDepthDist')}
                </CardTitle>
                <CardDescription>{t('dashboard.orgDepthDesc')}</CardDescription>
              </CardHeader>
              <CardContent>
                {stats?.orgs_by_depth?.length ? (
                  <Suspense fallback={<ChartSkeleton height={220} />}>
                    <OrgDepthChart data={stats.orgs_by_depth} />
                  </Suspense>
                ) : (
                  <div className='flex h-[220px] items-center justify-center text-sm text-muted-foreground'>
                    {t('common.noData')}
                  </div>
                )}
              </CardContent>
            </Card>
          )}

          <PersonnelStatistics />
        </div>

        <div className='grid gap-4 lg:grid-cols-2'>
          <Card>
            <CardHeader>
              <CardTitle className='flex items-center gap-2 text-base'>
                <Server className='h-4 w-4' /> {t('dashboard.driversTitle')}
              </CardTitle>
              <CardDescription>{t('dashboard.driversDesc')}</CardDescription>
            </CardHeader>
            <CardContent className='grid grid-cols-2 gap-3 text-sm'>
              {sysInfo ? (
                Object.entries(sysInfo.drivers).map(([k, v]) => (
                  <div
                    key={k}
                    className='flex items-center justify-between rounded-md border px-3 py-2'
                  >
                    <span className='font-mono text-xs text-muted-foreground'>
                      {k}
                    </span>
                    <Badge variant='outline'>{String(v)}</Badge>
                  </div>
                ))
              ) : (
                <div className='text-muted-foreground'>
                  {t('common.loading')}
                </div>
              )}
              {sysInfo && (
                <div className='col-span-2 flex items-center justify-between rounded-md border bg-muted/40 px-3 py-2'>
                  <span className='flex items-center gap-1.5 text-xs font-medium'>
                    <ShieldCheck className='h-3.5 w-3.5' /> OIDC Issuer
                  </span>
                  <span className='font-mono text-xs'>{sysInfo.issuer}</span>
                </div>
              )}
            </CardContent>
          </Card>

          {canReadAudit && (
            <Card>
              <CardHeader>
                <CardTitle className='flex items-center gap-2 text-base'>
                  <Activity className='h-4 w-4' />{' '}
                  {t('dashboard.recentAuditTitle')}
                </CardTitle>
                <CardDescription>
                  {t('dashboard.recentAuditDesc')}
                </CardDescription>
              </CardHeader>
              <CardContent className='space-y-2 text-sm'>
                {auditPage?.items?.length ? (
                  auditPage.items.map((it) => (
                    <div
                      key={it.id}
                      className='flex items-center justify-between border-b pb-2 last:border-0'
                    >
                      <div>
                        <div className='font-mono text-xs font-medium'>
                          {it.action}
                        </div>
                        <div className='text-xs text-muted-foreground'>
                          {it.principal_kind}:{it.principal_id || 'anon'}
                          {it.actor_id ? ` (act: ${it.actor_id})` : ''}
                        </div>
                      </div>
                      <Badge
                        variant={
                          it.status_code < 400 ? 'secondary' : 'destructive'
                        }
                      >
                        {it.status_code}
                      </Badge>
                    </div>
                  ))
                ) : (
                  <div className='text-muted-foreground'>
                    {t('dashboard.noAudit')}
                  </div>
                )}
              </CardContent>
            </Card>
          )}
        </div>
      </Main>
    </>
  )
}

function PersonnelStatistics() {
  const { t } = useI18n()
  const canRender = useAuthStore(
    (s) =>
      s.auth.hasPermission('ui:dashboard:user_stats') &&
      s.auth.hasPermission('api:org.user.stats')
  )
  const stats = useQuery({
    queryKey: ['stats-personnel'],
    queryFn: () => apiGet<PersonnelStats>('/api/v1/stats/users'),
    enabled: canRender,
  })
  if (!canRender) return null
  return (
    <Card>
      <CardHeader>
        <CardTitle className='flex items-center gap-2 text-base'>
          <Users className='size-4' />
          {t('access.actions.statsCard')}
        </CardTitle>
        <CardDescription>{t('access.personnelStatsHint')}</CardDescription>
      </CardHeader>
      <CardContent className='space-y-3'>
        <QueryState
          isLoading={stats.isLoading}
          error={stats.error}
          onRetry={() => void stats.refetch()}
        >
          {stats.data && (
            <>
              <div>
                <div className='text-2xl font-bold'>
                  {stats.data.users_total.toLocaleString()}
                </div>
                <div className='text-sm text-muted-foreground'>
                  {t('dashboard.totalUsersDesc', {
                    active: stats.data.users_active.toLocaleString(),
                  })}
                </div>
              </div>
              {!!stats.data.users_by_source?.length && (
                <Suspense fallback={<ChartSkeleton height={150} />}>
                  <UserSourceChart data={stats.data.users_by_source} />
                </Suspense>
              )}
              <div className='grid gap-3 sm:grid-cols-2'>
                <PersonnelDimension
                  title={t('catalog.byStatus')}
                  data={stats.data.users_by_status}
                  label={(key) => t(`common.statusValues.${key}`)}
                />
                <PersonnelDimension
                  title={t('catalog.byGender')}
                  data={stats.data.users_by_gender}
                  label={(key) => t(`users.${key || 'unknown'}`)}
                />
                <PersonnelDimension
                  title={t('catalog.byOrganization')}
                  data={stats.data.users_by_organization}
                  label={(key) => key || t('catalog.noOrganization')}
                />
              </div>
            </>
          )}
        </QueryState>
      </CardContent>
    </Card>
  )
}

function PersonnelDimension({
  title,
  data,
  label,
}: {
  title: string
  data: Array<{ key: string; count: number }>
  label: (key: string) => string
}) {
  if (!data?.length) return null
  return (
    <section className='min-w-0 space-y-1 rounded-md border bg-muted/30 p-2.5'>
      <h3 className='text-xs font-medium text-muted-foreground'>{title}</h3>
      {data.map(({ key, count }) => (
        <div
          key={key}
          className='flex items-center justify-between gap-2 text-sm'
        >
          <span className='truncate' title={label(key)}>
            {label(key)}
          </span>
          <span className='tabular-nums'>{count.toLocaleString()}</span>
        </div>
      ))}
    </section>
  )
}
