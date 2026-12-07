import { useEffect, useState } from 'react'
import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query'
import { useI18n } from '@/i18n'
import { Plus, Trash2 } from 'lucide-react'
import { toast } from 'sonner'
import { useAuthStore } from '@/stores/auth-store'
import { apiDelete, apiPost } from '@/lib/api-client'
import { Badge } from '@/components/ui/badge'
import { Button } from '@/components/ui/button'
import { Checkbox } from '@/components/ui/checkbox'
import {
  Dialog,
  DialogContent,
  DialogDescription,
  DialogFooter,
  DialogHeader,
  DialogTitle,
} from '@/components/ui/dialog'
import { Input } from '@/components/ui/input'
import { Label } from '@/components/ui/label'
import {
  Select,
  SelectContent,
  SelectItem,
  SelectTrigger,
  SelectValue,
} from '@/components/ui/select'
import { ConfirmDialog } from '@/components/confirm-dialog'
import { OrgTreeSelect } from '@/components/pickers/org-tree-select'
import { UserSelect } from '@/components/pickers/user-select'
import { QueryState } from '@/components/query-state'
import {
  bindingsPageSize,
  refreshAuthorization,
  bindingsQuery,
  rolesQuery,
} from './queries'
import { type Binding, type Role } from './types'

export function BindingPanel({
  role,
  userID,
}: {
  role?: Role
  userID?: string
}) {
  const { t, locale } = useI18n()
  const now = useNow()
  const qc = useQueryClient()
  const canPickOrg = useAuthStore((s) =>
    s.auth.hasPermission('api:org.organization.tree')
  )
  const canPickUser = useAuthStore((s) =>
    s.auth.hasPermission('api:org.user.list')
  )
  const isSuper = useAuthStore((s) => s.auth.isSuperAdmin)
  const canGrant =
    useAuthStore((s) => s.auth.hasPermission('api:authz.binding.grant')) &&
    isSuper
  const canRevoke =
    useAuthStore((s) => s.auth.hasPermission('api:authz.binding.revoke')) &&
    isSuper
  const [page, setPage] = useState(1)
  const [grant, setGrant] = useState(false)
  const [remove, setRemove] = useState<Binding | null>(null)
  const [subject, setSubject] = useState<string | null>(null)
  const [roleFilter, setRoleFilter] = useState('all')
  const [org, setOrg] = useState<string | null>(null)
  const [status, setStatus] = useState('all')
  const [source, setSource] = useState('all')
  const global = !role && !userID
  const roles = useQuery({ ...rolesQuery, enabled: global })
  const activeQuery = useQuery(
    bindingsQuery(
      {
        role_id: role?.id ?? (roleFilter !== 'all' ? roleFilter : undefined),
        subject_id: userID || subject || undefined,
        scope_org_id: org || undefined,
        status: status !== 'all' ? status : undefined,
        source: source !== 'all' ? source : undefined,
      },
      page
    )
  )
  const rows = activeQuery.data?.items ?? []
  const total = activeQuery.data?.total ?? 0
  useEffect(() => {
    if (activeQuery.data)
      setPage((current) =>
        Math.min(
          current,
          Math.max(1, Math.ceil(activeQuery.data.total / bindingsPageSize))
        )
      )
  }, [activeQuery.data])
  const invalidate = () => {
    void qc.invalidateQueries({ queryKey: ['role-bindings'] })
    void qc.invalidateQueries({ queryKey: ['users'] })
    void refreshAuthorization()
  }
  const revoke = useMutation({
    mutationFn: (id: string) => apiDelete(`/api/v1/role-bindings/${id}`),
    onSuccess: () => {
      setRemove(null)
      toast.success(t('access.revoked'))
      invalidate()
    },
    onError: (e) => toast.error(e.message),
  })
  const date = new Intl.DateTimeFormat(locale, {
    dateStyle: 'medium',
    timeStyle: 'short',
  })

  return (
    <div className='min-w-0 space-y-3'>
      <div className='flex flex-wrap items-center justify-between gap-2'>
        <p className='text-sm text-muted-foreground'>
          {global ? t('catalog.visibleGrants') : t('access.bindingHint')}
        </p>
        {canGrant && (!role || role.status === 'active') && (
          <Button size='sm' onClick={() => setGrant(true)}>
            <Plus /> {t('access.grant')}
          </Button>
        )}
      </div>
      {global && (
        <div className='grid gap-2 rounded-lg border bg-card p-3 sm:grid-cols-2 xl:grid-cols-5'>
          {canPickUser && (
            <div className='min-w-0 space-y-1'>
              <Label>{t('access.user')}</Label>
              <UserSelect
                value={subject}
                onChange={(id) => {
                  setSubject(id)
                  setPage(1)
                }}
              />
            </div>
          )}
          <div className='min-w-0 space-y-1'>
            <Label htmlFor='grant-role-filter'>{t('access.role')}</Label>
            <Select
              value={roleFilter}
              onValueChange={(value) => {
                setRoleFilter(value)
                setPage(1)
              }}
            >
              <SelectTrigger id='grant-role-filter' className='w-full'>
                <SelectValue />
              </SelectTrigger>
              <SelectContent>
                <SelectItem value='all'>{t('catalog.allRoles')}</SelectItem>
                {(roles.data ?? []).map((item) => (
                  <SelectItem key={item.id} value={item.id}>
                    {item.name}
                  </SelectItem>
                ))}
              </SelectContent>
            </Select>
          </div>
          {canPickOrg && (
            <div className='min-w-0 space-y-1'>
              <Label>{t('roles.scopeOrg')}</Label>
              <OrgTreeSelect
                value={org}
                onChange={(id) => {
                  setOrg(id)
                  setPage(1)
                }}
              />
            </div>
          )}
          <div className='space-y-1'>
            <Label htmlFor='grant-status-filter'>{t('common.status')}</Label>
            <Select
              value={status}
              onValueChange={(value) => {
                setStatus(value)
                setPage(1)
              }}
            >
              <SelectTrigger id='grant-status-filter' className='w-full'>
                <SelectValue />
              </SelectTrigger>
              <SelectContent>
                <SelectItem value='all'>{t('catalog.allStatuses')}</SelectItem>
                <SelectItem value='active'>{t('common.active')}</SelectItem>
                <SelectItem value='expired'>{t('access.expired')}</SelectItem>
                <SelectItem value='disabled'>{t('common.disabled')}</SelectItem>
              </SelectContent>
            </Select>
          </div>
          <div className='space-y-1'>
            <Label htmlFor='grant-source-filter'>{t('access.source')}</Label>
            <Select
              value={source}
              onValueChange={(value) => {
                setSource(value)
                setPage(1)
              }}
            >
              <SelectTrigger id='grant-source-filter' className='w-full'>
                <SelectValue />
              </SelectTrigger>
              <SelectContent>
                <SelectItem value='all'>{t('catalog.allSources')}</SelectItem>
                {['manual', 'orgsync', 'sso', 'seed', 'legacy_unknown'].map(
                  (value) => (
                    <SelectItem key={value} value={value}>
                      {sourceLabel(t, value)}
                    </SelectItem>
                  )
                )}
              </SelectContent>
            </Select>
          </div>
        </div>
      )}
      <QueryState
        isLoading={activeQuery.isLoading}
        error={activeQuery.error}
        onRetry={() => void activeQuery.refetch()}
        isEmpty={!rows.length}
      >
        <div className='overflow-x-auto rounded-md border'>
          <table className='w-full text-sm'>
            <thead className='bg-muted/50 text-start text-xs text-muted-foreground'>
              <tr>
                {[
                  ...(!userID ? ['access.user'] : []),
                  ...(!role ? ['access.role'] : []),
                  'roles.scopeOrg',
                  'roles.expiresAt',
                  'access.source',
                  'common.status',
                  'catalog.grantedAt',
                ].map((key) => (
                  <th className='p-2 text-start font-medium' key={key}>
                    {t(key)}
                  </th>
                ))}
                {canRevoke && (
                  <th className='p-2 text-start font-medium'>
                    {t('access.revoke')}
                  </th>
                )}
              </tr>
            </thead>
            <tbody>
              {rows.map((binding) => {
                const expired =
                  !!binding.expires_at && Date.parse(binding.expires_at) <= now
                const inactive = expired || binding.role_status !== 'active'
                const name =
                  binding.subject_name ||
                  binding.subject_username ||
                  binding.subject_id
                return (
                  <tr className='border-t align-middle' key={binding.id}>
                    {!userID && (
                      <td className='p-2 font-medium'>
                        {name}
                        <div className='text-xs font-normal text-muted-foreground'>
                          {binding.subject_username}
                        </div>
                      </td>
                    )}
                    {!role && (
                      <td className='p-2 font-medium'>
                        {binding.role_name || binding.role_code}
                      </td>
                    )}
                    <td className='p-2'>
                      {binding.scope_org_id ? (
                        <>
                          <span className='break-all'>
                            {binding.scope_org_name || binding.scope_org_id}
                            {binding.scope_org_code &&
                              `(${binding.scope_org_code})`}
                          </span>
                          <div className='text-xs text-muted-foreground'>
                            {t(
                              binding.include_children
                                ? 'roles.includeChildren'
                                : 'access.singleOrg'
                            )}
                          </div>
                        </>
                      ) : (
                        t('access.noOrgCap')
                      )}
                    </td>
                    <td className='p-2'>
                      {binding.expires_at
                        ? date.format(new Date(binding.expires_at))
                        : t('roles.permanent')}
                    </td>
                    <td className='p-2'>{sourceLabel(t, binding.source)}</td>
                    <td className='p-2'>
                      <Badge variant={inactive ? 'outline' : 'secondary'}>
                        {t(
                          expired
                            ? 'access.expired'
                            : inactive
                              ? 'common.disabled'
                              : 'common.active'
                        )}
                      </Badge>
                    </td>
                    <td className='p-2 whitespace-nowrap text-muted-foreground'>
                      {date.format(new Date(binding.created_at))}
                    </td>
                    {canRevoke && (
                      <td className='p-2'>
                        {binding.subject_kind === 'user' && (
                          <Button
                            size='icon'
                            variant='ghost'
                            aria-label={t('access.revoke')}
                            onClick={() => setRemove(binding)}
                          >
                            <Trash2 />
                          </Button>
                        )}
                      </td>
                    )}
                  </tr>
                )
              })}
            </tbody>
          </table>
        </div>
      </QueryState>
      {activeQuery.data && (
        <div className='flex flex-wrap items-center justify-between gap-2 text-sm text-muted-foreground'>
          <span>{t('catalog.grantCount', { count: total })}</span>
          <div className='flex items-center gap-2'>
            <Button
              variant='outline'
              size='sm'
              disabled={page === 1}
              onClick={() => setPage(page - 1)}
            >
              {t('common.prevPage')}
            </Button>
            <span>
              {page} / {Math.max(1, Math.ceil(total / bindingsPageSize))}
            </span>
            <Button
              variant='outline'
              size='sm'
              disabled={page * bindingsPageSize >= total}
              onClick={() => setPage(page + 1)}
            >
              {t('common.nextPage')}
            </Button>
          </div>
        </div>
      )}
      {grant && canGrant && (
        <GrantDialog
          role={role}
          userID={userID}
          close={() => setGrant(false)}
          onGranted={invalidate}
        />
      )}
      <ConfirmDialog
        open={!!remove && canRevoke}
        onOpenChange={(open) => !open && setRemove(null)}
        title={t('roles.unbindTitle')}
        desc={t('access.revokeHint')}
        destructive
        cancelBtnText={t('common.cancel')}
        confirmText={t('access.revoke')}
        isLoading={revoke.isPending}
        handleConfirm={() => remove && revoke.mutate(remove.id)}
      />
    </div>
  )
}

function sourceLabel(t: (key: string) => string, source: string) {
  const key = `access.sources.${source}`
  const label = t(key)
  return label !== key ? label : source || t('access.sources.legacy')
}

function GrantDialog({
  role,
  userID,
  close,
  onGranted,
}: {
  role?: Role
  userID?: string
  close: () => void
  onGranted: () => void
}) {
  const { t } = useI18n()
  const now = useNow()
  const [subject, setSubject] = useState(userID ?? '')
  const [roleID, setRoleID] = useState(role?.id ?? '')
  const [org, setOrg] = useState<string | null>(null)
  const [includeChildren, setIncludeChildren] = useState(false)
  const [expires, setExpires] = useState('')
  const roles = useQuery({ ...rolesQuery, enabled: !role })
  const selected = role ?? roles.data?.find((item) => item.id === roleID)
  const superRole = selected?.code === 'super_admin'
  const expiration = expires ? new Date(expires) : null
  const validDate = !expiration || expiration.getTime() > now
  const grant = useMutation({
    mutationFn: () =>
      apiPost('/api/v1/role-bindings', {
        subject_kind: 'user',
        subject_id: subject,
        role_id: roleID,
        scope_org_id: superRole ? null : org,
        include_children: !superRole && !!org && includeChildren,
        expires_at: superRole ? null : (expiration?.toISOString() ?? null),
      }),
    onSuccess: () => {
      toast.success(t('access.granted'))
      onGranted()
      close()
    },
    onError: (e) => toast.error(e.message),
  })
  return (
    <Dialog open onOpenChange={(open) => !open && close()}>
      <DialogContent>
        <DialogHeader>
          <DialogTitle>{t('access.grant')}</DialogTitle>
          <DialogDescription>{t('access.grantHint')}</DialogDescription>
        </DialogHeader>
        <div className='space-y-3'>
          {!userID && (
            <div className='space-y-1'>
              <Label>{t('access.user')}</Label>
              <UserSelect
                value={subject}
                onChange={(id) => setSubject(id ?? '')}
              />
            </div>
          )}
          {!role && (
            <div className='space-y-1'>
              <Label>{t('access.role')}</Label>
              <Select value={roleID} onValueChange={setRoleID}>
                <SelectTrigger className='w-full'>
                  <SelectValue placeholder={t('access.role')} />
                </SelectTrigger>
                <SelectContent>
                  {roles.data
                    ?.filter((item) => item.status === 'active')
                    .map((item) => (
                      <SelectItem key={item.id} value={item.id}>
                        {item.name} ({item.code})
                      </SelectItem>
                    ))}
                </SelectContent>
              </Select>
            </div>
          )}
          {superRole ? (
            <p className='text-sm text-muted-foreground'>
              {t('access.superPermanent')}
            </p>
          ) : (
            <>
              <div className='space-y-1'>
                <Label>{t('roles.scopeOrg')}</Label>
                <OrgTreeSelect
                  value={org}
                  onChange={(id) => {
                    setOrg(id)
                    setIncludeChildren(false)
                  }}
                  placeholder={t('access.noOrgCap')}
                />
              </div>
              <Label>
                <Checkbox
                  checked={includeChildren && !!org}
                  disabled={!org}
                  onCheckedChange={(value) =>
                    setIncludeChildren(value === true)
                  }
                />{' '}
                {t('roles.includeChildren')}
              </Label>
              <div className='space-y-1'>
                <Label htmlFor='binding-expiration'>
                  {t('roles.expiresAt')}
                </Label>
                <Input
                  id='binding-expiration'
                  type='datetime-local'
                  value={expires}
                  onChange={(event) => setExpires(event.target.value)}
                />
                {!validDate && (
                  <p className='text-sm text-destructive'>
                    {t('access.futureExpiry')}
                  </p>
                )}
              </div>
            </>
          )}
        </div>
        <DialogFooter>
          <Button variant='outline' onClick={close}>
            {t('common.cancel')}
          </Button>
          <Button
            disabled={
              !subject ||
              !roleID ||
              (!superRole && !validDate) ||
              grant.isPending
            }
            onClick={() => grant.mutate()}
          >
            {t('access.grant')}
          </Button>
        </DialogFooter>
      </DialogContent>
    </Dialog>
  )
}

function useNow() {
  const [now, setNow] = useState(Date.now)
  useEffect(() => {
    const timer = window.setInterval(() => setNow(Date.now()), 1000)
    return () => window.clearInterval(timer)
  }, [])
  return now
}
