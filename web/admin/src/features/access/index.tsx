import { useState } from 'react'
import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query'
import { Link } from '@tanstack/react-router'
import { useI18n } from '@/i18n'
import { FlaskConical, KeyRound, Plus } from 'lucide-react'
import { toast } from 'sonner'
import { useAuthStore } from '@/stores/auth-store'
import { apiDelete, apiPost, apiPut } from '@/lib/api-client'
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
import { Tabs, TabsContent, TabsList, TabsTrigger } from '@/components/ui/tabs'
import { ConfirmDialog } from '@/components/confirm-dialog'
import { Header } from '@/components/layout/header'
import { Main } from '@/components/layout/main'
import { QueryState } from '@/components/query-state'
import { TopBarActions } from '@/components/top-bar-actions'
import { BindingPanel } from './binding-panel'
import { MenuEditor } from './menu-editor'
import { PolicyEditor } from './policy-editor'
import {
  catalogQuery,
  menuConfigurationQuery,
  refreshAuthorization,
  rolePolicyQuery,
  rolesQuery,
} from './queries'
import { ScopeSelect } from './scope-select'
import { type Role, type Scope } from './types'

export function AccessCenter() {
  const { t } = useI18n()
  const superAdmin = useAuthStore((s) => s.auth.isSuperAdmin)
  const canEditRoles =
    useAuthStore((s) => s.auth.hasPermission('authz:role:write')) && superAdmin
  const canEditMenus =
    useAuthStore((s) => s.auth.hasPermission('authz:menu:write')) && superAdmin
  const canReadBindings = useAuthStore(
    (s) =>
      s.auth.hasPermission('api:authz.binding.list') &&
      s.auth.hasPermission('ui:roles:bindings')
  )
  const canPreview = useAuthStore((s) =>
    s.auth.pageAccess.includes('simulator')
  )
  const canSeeCredentials = useAuthStore((state) =>
    state.auth.pageAccess.includes('apikeys')
  )
  return (
    <>
      <Header fixed>
        <TopBarActions />
      </Header>
      <Main className='space-y-3'>
        <div className='flex flex-wrap items-start justify-between gap-2'>
          <h1 className='text-2xl font-bold tracking-tight'>
            {t('access.center')}
          </h1>
          <div className='flex flex-wrap items-center gap-2'>
            {canSeeCredentials && (
              <Button size='sm' variant='outline' asChild>
                <Link to='/api-keys'>
                  <KeyRound />
                  {t('catalog.credentialsTitle')}
                </Link>
              </Button>
            )}
            {canPreview && (
              <Button size='sm' variant='outline' asChild>
                <Link to='/simulator'>
                  <FlaskConical />
                  {t('access.preview')}
                </Link>
              </Button>
            )}
          </div>
        </div>
        <Tabs defaultValue='policies'>
          <TabsList className='max-w-full overflow-x-auto'>
            <TabsTrigger value='policies'>
              {t('access.rolePolicies')}
            </TabsTrigger>
            {canReadBindings && (
              <TabsTrigger value='bindings'>
                {t('access.personnelGrants')}
              </TabsTrigger>
            )}
            <TabsTrigger value='menus'>{t('access.menuSettings')}</TabsTrigger>
          </TabsList>
          <TabsContent
            value='policies'
            forceMount
            className='pt-2 data-[state=inactive]:hidden'
          >
            <RoleWorkspace
              canEdit={canEditRoles}
              canReadBindings={canReadBindings}
            />
          </TabsContent>
          {canReadBindings && (
            <TabsContent value='bindings' className='space-y-3 pt-2'>
              <BindingPanel />
            </TabsContent>
          )}
          <TabsContent
            value='menus'
            forceMount
            className='pt-2 data-[state=inactive]:hidden'
          >
            <MenuEditor canEdit={canEditMenus} />
          </TabsContent>
        </Tabs>
      </Main>
    </>
  )
}

function RoleWorkspace({
  canEdit,
  canReadBindings,
}: {
  canEdit: boolean
  canReadBindings: boolean
}) {
  const { t } = useI18n()
  const [selected, setSelected] = useState('')
  const [editing, setEditing] = useState<'new' | Role | null>(null)
  const roles = useQuery(rolesQuery)
  const active =
    roles.data?.find((role) => role.id === selected) ?? roles.data?.[0]

  return (
    <QueryState
      isLoading={roles.isLoading}
      error={roles.error}
      onRetry={() => void roles.refetch()}
    >
      <div className='grid items-start gap-3 lg:grid-cols-[14rem_minmax(0,1fr)]'>
        <aside className='space-y-2 rounded-lg border p-2'>
          <div className='flex items-center justify-between gap-1'>
            <h2 className='px-1 text-sm font-medium'>{t('roles.roleList')}</h2>
            {canEdit && (
              <Button
                size='sm'
                variant='outline'
                onClick={() => setEditing('new')}
              >
                <Plus />
                {t('common.create')}
              </Button>
            )}
          </div>
          <div className='max-h-[60svh] space-y-1 overflow-y-auto'>
            {roles.data?.map((role) => (
              <Button
                key={role.id}
                className='h-auto w-full flex-col items-start gap-1 text-start whitespace-normal'
                variant={role.id === active?.id ? 'secondary' : 'ghost'}
                aria-pressed={role.id === active?.id}
                onClick={() => setSelected(role.id)}
              >
                <span className='break-all'>
                  {role.name}{' '}
                  {role.status !== 'active' && (
                    <Badge variant='outline'>{t('common.disabled')}</Badge>
                  )}
                </span>
                <code className='text-xs text-muted-foreground'>
                  {role.code}
                </code>
              </Button>
            ))}
          </div>
        </aside>
        {active && (
          <RoleWorkspaceDetail
            key={active.id}
            role={active}
            canEdit={canEdit}
            canReadBindings={canReadBindings}
            edit={() => setEditing(active)}
          />
        )}
      </div>
      {editing && (
        <RoleDialog
          role={editing === 'new' ? undefined : editing}
          close={() => setEditing(null)}
          onSaved={(id) => setSelected(id)}
        />
      )}
    </QueryState>
  )
}

function RoleWorkspaceDetail({
  role,
  canEdit,
  canReadBindings,
  edit,
}: {
  role: Role
  canEdit: boolean
  canReadBindings: boolean
  edit: () => void
}) {
  const { t } = useI18n()
  const [remove, setRemove] = useState(false)
  const qc = useQueryClient()
  const catalog = useQuery(catalogQuery)
  const menus = useQuery(menuConfigurationQuery)
  const policy = useQuery(rolePolicyQuery(role.id))
  const removeRole = useMutation({
    mutationFn: () => apiDelete(`/api/v1/roles/${role.id}`),
    onSuccess: () => {
      toast.success(t('access.roleDeleted'))
      void qc.invalidateQueries({ queryKey: rolesQuery.queryKey })
      void refreshAuthorization()
    },
    onError: (error) => toast.error(error.message),
  })
  return (
    <div className='min-w-0 space-y-3 rounded-lg border p-3'>
      <div className='flex items-start justify-between gap-2'>
        <div>
          <h2 className='font-semibold'>{role.name}</h2>
          {role.description && (
            <p className='text-sm text-muted-foreground'>{role.description}</p>
          )}
        </div>
        {canEdit && !role.is_immutable && (
          <Button size='sm' variant='outline' onClick={edit}>
            {t('access.roleDetails')}
          </Button>
        )}
      </div>
      <Tabs defaultValue='policy'>
        <TabsList>
          <TabsTrigger value='policy'>{t('access.rolePolicies')}</TabsTrigger>
          {canReadBindings && (
            <TabsTrigger value='bindings'>
              {t('access.roleMembers')}
            </TabsTrigger>
          )}
        </TabsList>
        <TabsContent
          value='policy'
          forceMount
          className='pt-2 data-[state=inactive]:hidden'
        >
          <QueryState
            isLoading={catalog.isLoading || menus.isLoading || policy.isLoading}
            error={catalog.error ?? menus.error ?? policy.error}
            onRetry={() => {
              void catalog.refetch()
              void menus.refetch()
              void policy.refetch()
            }}
          >
            {catalog.data && menus.data && policy.data && (
              <PolicyEditor
                role={role}
                catalog={catalog.data}
                menus={menus.data.nodes}
                saved={policy.data}
                canEdit={canEdit}
              />
            )}
          </QueryState>
        </TabsContent>
        {canReadBindings && (
          <TabsContent value='bindings' className='pt-2'>
            <BindingPanel role={role} />
          </TabsContent>
        )}
      </Tabs>
      {canEdit && !role.is_builtin && (
        <div className='border-t pt-3 text-end'>
          <Button
            size='sm'
            variant='outline'
            className='text-destructive'
            onClick={() => setRemove(true)}
          >
            {t('common.delete')}
          </Button>
        </div>
      )}
      <ConfirmDialog
        open={remove}
        onOpenChange={setRemove}
        destructive
        title={t('roles.deleteRoleTitle')}
        desc={t('access.deleteRoleHint', { name: role.name })}
        isLoading={removeRole.isPending}
        cancelBtnText={t('common.cancel')}
        confirmText={t('common.delete')}
        handleConfirm={() => removeRole.mutate()}
      />
    </div>
  )
}

function RoleDialog({
  role,
  close,
  onSaved,
}: {
  role?: Role
  close: () => void
  onSaved: (id: string) => void
}) {
  const { t } = useI18n()
  const qc = useQueryClient()
  const [code, setCode] = useState(role?.code ?? '')
  const [name, setName] = useState(role?.name ?? '')
  const [description, setDescription] = useState(role?.description ?? '')
  const [status, setStatus] = useState(role?.status ?? 'active')
  const [scope, setScope] = useState<Scope>(role?.data_scope ?? 'SELF')
  const [orgs, setOrgs] = useState(role?.custom_org_ids ?? [])
  const save = useMutation({
    mutationFn: () => {
      const body = {
        name: name.trim(),
        description,
        data_scope: scope,
        custom_org_ids: orgs,
      }
      return role
        ? apiPut<Role>(`/api/v1/roles/${role.id}`, { ...body, status })
        : apiPost<Role>('/api/v1/roles', { ...body, code })
    },
    onSuccess: (next) => {
      qc.setQueryData<Role[]>(rolesQuery.queryKey, (previous) => [
        ...(previous ?? []).filter((item) => item.id !== next.id),
        next,
      ])
      onSaved(next.id)
      close()
      toast.success(t('access.roleSaved'))
      void refreshAuthorization()
    },
    onError: (error) => toast.error(error.message),
  })
  const invalidCode = !role && !/^[a-z][a-z0-9_-]{1,31}$/.test(code)
  return (
    <Dialog open onOpenChange={(open) => !open && close()}>
      <DialogContent>
        <DialogHeader>
          <DialogTitle>
            {t(role ? 'access.roleDetails' : 'roles.createRole')}
          </DialogTitle>
          <DialogDescription>{t('access.roleDetailsHint')}</DialogDescription>
        </DialogHeader>
        <div className='space-y-3'>
          <Label className='grid gap-1'>
            {t('access.roleCode')}
            <Input
              value={code}
              disabled={!!role}
              onChange={(event) => setCode(event.target.value)}
            />
          </Label>
          {!role && (
            <p className='text-xs text-muted-foreground'>
              {t('roles.codeRule')}
            </p>
          )}
          <Label className='grid gap-1'>
            {t('access.roleName')}
            <Input
              value={name}
              onChange={(event) => setName(event.target.value)}
            />
          </Label>
          <Label className='grid gap-1'>
            {t('access.roleDescription')}
            <Input
              value={description}
              onChange={(event) => setDescription(event.target.value)}
            />
          </Label>
          <div className='space-y-1'>
            <Label>{t('access.legacyScope')}</Label>
            <ScopeSelect
              scope={scope}
              orgs={orgs}
              onChange={(value, ids) => {
                setScope(value)
                setOrgs(ids)
              }}
            />
          </div>
          {role && role.code !== 'user' && (
            <Label>
              <Checkbox
                checked={status === 'active'}
                onCheckedChange={(value) =>
                  setStatus(value ? 'active' : 'disabled')
                }
              />
              {t('common.active')}
            </Label>
          )}
        </div>
        <DialogFooter>
          <Button variant='outline' onClick={close}>
            {t('common.cancel')}
          </Button>
          <Button
            disabled={
              invalidCode ||
              !name.trim() ||
              save.isPending ||
              (scope === 'CUSTOM_ORGS' && !orgs.length)
            }
            onClick={() => save.mutate()}
          >
            {t('common.save')}
          </Button>
        </DialogFooter>
      </DialogContent>
    </Dialog>
  )
}
