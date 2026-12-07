import { useMemo, useState } from 'react'
import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query'
import { useI18n } from '@/i18n'
import {
  Building2,
  ChevronDown,
  ChevronRight,
  Copy,
  Edit,
  Eye,
  MoveRight,
  Ellipsis,
  KeyRound,
  Plus,
  RotateCcw,
  Search,
  Shield,
  UserCheck,
  UserX,
} from 'lucide-react'
import { toast } from 'sonner'
import { useAuthStore } from '@/stores/auth-store'
import { apiGet, apiPost, apiPut } from '@/lib/api-client'
import { type OrgTreeNode } from '@/lib/org-tree'
import { cn } from '@/lib/utils'
import { useDebouncedValue } from '@/hooks/use-debounced-value'
import { Avatar, AvatarFallback, AvatarImage } from '@/components/ui/avatar'
import { Badge } from '@/components/ui/badge'
import { Button } from '@/components/ui/button'
import { Card, CardContent, CardHeader, CardTitle } from '@/components/ui/card'
import { Checkbox } from '@/components/ui/checkbox'
import {
  Dialog,
  DialogContent,
  DialogFooter,
  DialogDescription,
  DialogHeader,
  DialogTitle,
} from '@/components/ui/dialog'
import {
  DropdownMenu,
  DropdownMenuContent,
  DropdownMenuItem,
  DropdownMenuTrigger,
} from '@/components/ui/dropdown-menu'
import { Input } from '@/components/ui/input'
import { Label } from '@/components/ui/label'
import {
  Select,
  SelectContent,
  SelectItem,
  SelectTrigger,
  SelectValue,
} from '@/components/ui/select'
import {
  Sheet,
  SheetContent,
  SheetFooter,
  SheetHeader,
  SheetTitle,
} from '@/components/ui/sheet'
import { Switch } from '@/components/ui/switch'
import { Can } from '@/components/can'
import { ConfirmDialog } from '@/components/confirm-dialog'
import { Header } from '@/components/layout/header'
import { Main } from '@/components/layout/main'
import { OrgTreeSelect } from '@/components/pickers/org-tree-select'
import { QueryState } from '@/components/query-state'
import { TopBarActions } from '@/components/top-bar-actions'
import { BindingPanel } from '@/features/access/binding-panel'
import { rolesQuery, refreshAuthorization } from '@/features/access/queries'
import { type FieldAccessMap } from '@/features/access/types'
import { BatchStatusBar } from './components/batch-status-bar'
import { contactPayload, type Contact } from './components/contacts'
import { PersonnelFields } from './components/personnel-fields'

interface UserItem {
  id: string
  code: string
  username: string
  display_name: string
  gender: 'male' | 'female' | 'unknown'
  email?: string
  phone?: string
  title: string
  avatar_url: string
  status: string
  primary_org_id?: string | null
  primary_org_code?: string
  primary_org_name?: string
  org_path_names?: string
  source: string
  roles: string[]
  created_at: string
  capabilities: {
    update: boolean
    transfer: boolean
    change_status: boolean
    reset_password: boolean
    fields: FieldAccessMap
  }
}

interface PositionItem {
  id: string
  code: string
  name: string
}

function generatePassword(length = 14): string {
  const charset =
    'ABCDEFGHJKLMNPQRSTUVWXYZabcdefghijkmnopqrstuvwxyz23456789!@#$%'
  const bytes = new Uint32Array(length)
  crypto.getRandomValues(bytes)
  return Array.from(bytes, (b) => charset[b % charset.length]).join('')
}

function filterOrgTree(nodes: OrgTreeNode[], q: string): OrgTreeNode[] {
  if (!q) return nodes
  const kw = q.toLowerCase()
  const out: OrgTreeNode[] = []
  for (const n of nodes) {
    const match =
      n.name.toLowerCase().includes(kw) || n.code.toLowerCase().includes(kw)
    const kids = n.children ? filterOrgTree(n.children, q) : []
    if (match || kids.length > 0) out.push({ ...n, children: kids })
  }
  return out
}

export function Users() {
  const { t } = useI18n()
  const qc = useQueryClient()
  const canReadRoles = useAuthStore((s) =>
    s.auth.hasPermission('api:authz.role.list')
  )
  const canReadBindings = useAuthStore((s) =>
    s.auth.hasPermission('api:authz.binding.list')
  )
  const canReadOrgs = useAuthStore((s) =>
    s.auth.hasPermission('api:org.organization.tree')
  )
  const canCreateAPI = useAuthStore((s) =>
    s.auth.hasPermission('api:org.user.create')
  )
  const canViewDetails = useAuthStore((s) =>
    s.auth.hasPermission('api:org.user.detail')
  )
  const canChangeStatus = useAuthStore((s) =>
    s.auth.hasPermission('api:org.user.batch_status')
  )

  // Filters & Pagination
  const [page, setPage] = useState(1)
  const [pageSize, setPageSize] = useState(20)
  const [keyword, setKeyword] = useState('')
  const [orgId, setOrgId] = useState<string>('')
  const [includeChildren, setIncludeChildren] = useState(true)
  const [genderFilter, setGenderFilter] = useState('')
  const [statusFilter, setStatusFilter] = useState('')
  const [sourceFilter, setSourceFilter] = useState('')
  const [roleFilter, setRoleFilter] = useState('')

  // Left Org Tree state
  const [orgSearch, setOrgSearch] = useState('')
  const [expandedOrgs, setExpandedOrgs] = useState<Record<string, boolean>>({})

  // Dialogs / Sheets
  const [createOpen, setCreateOpen] = useState(false)
  const [editUser, setEditUser] = useState<UserItem | null>(null)
  const [roleDialogUser, setRoleDialogUser] = useState<UserItem | null>(null)
  const [detailUser, setDetailUser] = useState<UserItem | null>(null)
  const [transferUser, setTransferUser] = useState<UserItem | null>(null)
  const [transferOrg, setTransferOrg] = useState<string | null>(null)
  const [editContacts, setEditContacts] = useState<
    Partial<Record<Contact, string>>
  >({})
  const [pwdDialogUser, setPwdDialogUser] = useState<UserItem | null>(null)
  const [newPassword, setNewPassword] = useState('')
  const [statusTarget, setStatusTarget] = useState<UserItem | null>(null)
  const [selectedIds, setSelectedIds] = useState<string[]>([])
  const [batchTarget, setBatchTarget] = useState<'active' | 'disabled' | null>(
    null
  )
  const [batchResult, setBatchResult] = useState<{
    updated: number
    skipped: number
  } | null>(null)

  const debouncedKeyword = useDebouncedValue(keyword.trim(), 350)

  const [createForm, setCreateForm] = useState({
    code: '',
    username: '',
    display_name: '',
    gender: 'male',
    phone: '',
    email: '',
    title: '',
    password: '',
    primary_org_id: '',
    position_id: '',
  })

  const [editForm, setEditForm] = useState({
    code: '',
    display_name: '',
    gender: 'unknown',
    title: '',
  })

  const { data: orgTree = [] } = useQuery({
    queryKey: ['orgs-tree'],
    queryFn: () => apiGet<OrgTreeNode[]>('/api/v1/orgs/tree'),
    staleTime: 60_000,
    enabled: canReadOrgs,
  })

  const { data: roles = [] } = useQuery({
    ...rolesQuery,
    enabled: canReadRoles && canReadBindings,
  })

  const { data: positions = [] } = useQuery({
    queryKey: ['positions'],
    queryFn: () => apiGet<PositionItem[]>('/api/v1/positions'),
    enabled: canReadOrgs && createOpen,
  })

  const createContext = useQuery({
    queryKey: ['personnel-create-context', createForm.primary_org_id],
    queryFn: () =>
      apiGet<{ create_context?: { allowed: boolean; fields: FieldAccessMap } }>(
        '/api/v1/me/permissions',
        {
          endpoint_key: 'org.user.create',
          target_org_id: createForm.primary_org_id,
        }
      ),
    enabled: createOpen && canCreateAPI && !!createForm.primary_org_id,
  })
  const createAccess = createContext.data?.create_context

  const {
    data: usersPage,
    isLoading,
    isFetching,
    error: usersError,
    refetch: refetchUsers,
  } = useQuery({
    queryKey: [
      'users',
      page,
      pageSize,
      debouncedKeyword,
      canReadOrgs ? orgId : '',
      includeChildren,
      genderFilter,
      statusFilter,
      sourceFilter,
      canReadBindings ? roleFilter : '',
    ],
    queryFn: () =>
      apiGet<{
        items: UserItem[]
        total: number
        page: number
        page_size: number
      }>('/api/v1/users', {
        page,
        page_size: pageSize,
        keyword: debouncedKeyword,
        ...(orgId && canReadOrgs
          ? { org_id: orgId, include_children: String(includeChildren) }
          : {}),
        ...(genderFilter ? { gender: genderFilter } : {}),
        ...(statusFilter ? { status: statusFilter } : {}),
        ...(sourceFilter ? { source: sourceFilter } : {}),
        ...(roleFilter && canReadBindings ? { role_code: roleFilter } : {}),
      }),
  })

  const visibleOrgTree = useMemo(
    () => filterOrgTree(orgTree, orgSearch.trim()),
    [orgTree, orgSearch]
  )

  const isOrgExpanded = (n: OrgTreeNode) => {
    if (orgSearch.trim() !== '') return true
    if (n.id in expandedOrgs) return expandedOrgs[n.id]
    return n.depth < 2
  }

  const createMut = useMutation({
    mutationFn: () =>
      apiPost('/api/v1/users', {
        code: createForm.code || undefined,
        username: createForm.username,
        display_name: createForm.display_name,
        gender: createForm.gender,
        ...contactPayload(createAccess?.fields, {
          phone: createForm.phone || undefined,
          email: createForm.email || undefined,
        }),
        title: createForm.title,
        password: createForm.password,
        primary_org_id: createForm.primary_org_id || null,
        position_id: createForm.position_id || null,
      }),
    onSuccess: () => {
      toast.success(t('users.createdMsg'))
      setCreateOpen(false)
      setCreateForm({
        code: '',
        username: '',
        display_name: '',
        gender: 'male',
        phone: '',
        email: '',
        title: '',
        password: '',
        primary_org_id: '',
        position_id: '',
      })
      qc.invalidateQueries({ queryKey: ['users'] })
      qc.invalidateQueries({ queryKey: ['orgs-tree'] })
    },
    onError: (e: Error) => toast.error(e.message),
  })

  const pageItems = usersPage?.items ?? []
  const currentEditUser = pageItems.find(
    (u) => u.id === editUser?.id && u.capabilities.update
  )
  const editableStatusRows = pageItems.filter(
    (u) => u.capabilities.change_status
  )
  const selectedVisible = selectedIds.filter((id) =>
    editableStatusRows.some((u) => u.id === id)
  )
  const allPageSelected =
    editableStatusRows.length > 0 &&
    selectedVisible.length === editableStatusRows.length

  const refreshUsers = () => {
    void qc.invalidateQueries({ queryKey: ['users'] })
    void qc.invalidateQueries({ queryKey: ['personnel-detail'] })
    void qc.invalidateQueries({ queryKey: ['stats-personnel'] })
  }

  const updateMut = useMutation({
    mutationFn: (user: UserItem) =>
      apiPut(`/api/v1/users/${user.id}`, {
        ...Object.fromEntries(
          Object.entries(editForm).filter(
            ([key, value]) => value !== editUser?.[key as keyof typeof editForm]
          )
        ),
        ...contactPayload(
          user.capabilities.fields,
          editContacts,
          editUser ?? undefined
        ),
      }),
    onSuccess: () => {
      toast.success(t('users.updatedMsg'))
      setEditUser(null)
      refreshUsers()
    },
    onError: (e: Error) => toast.error(e.message),
  })

  const transferMut = useMutation({
    mutationFn: (id: string) =>
      apiPost(`/api/v1/users/${id}/transfer`, { primary_org_id: transferOrg }),
    onSuccess: () => {
      toast.success(t('access.transferred'))
      setTransferUser(null)
      refreshUsers()
      void qc.invalidateQueries({ queryKey: ['orgs-tree'] })
      void refreshAuthorization()
    },
    onError: (e: Error) => toast.error(e.message),
  })

  const toggleStatusMut = useMutation({
    mutationFn: (u: UserItem) =>
      apiPost('/api/v1/users/batch-status', {
        ids: [u.id],
        status: u.status === 'active' ? 'disabled' : 'active',
      }),
    onSuccess: () => {
      toast.success(t('users.updatedMsg'))
      setStatusTarget(null)
      refreshUsers()
      void refreshAuthorization()
    },
    onError: (e: Error) => toast.error(e.message),
  })

  const batchStatusMut = useMutation({
    mutationFn: (status: 'active' | 'disabled') =>
      apiPost<{
        updated: string[]
        skipped: Array<{ id: string; reason: string }>
      }>('/api/v1/users/batch-status', { ids: selectedVisible, status }),
    onSuccess: (res) => {
      setBatchResult({
        updated: res.updated?.length ?? 0,
        skipped: res.skipped?.length ?? 0,
      })
      setSelectedIds([])
      setBatchTarget(null)
      refreshUsers()
      void refreshAuthorization()
    },
    onError: (e: Error) => toast.error(e.message),
  })

  const resetPwdMut = useMutation({
    mutationFn: () =>
      apiPost(`/api/v1/users/${pwdDialogUser!.id}/reset-password`, {
        password: newPassword,
      }),
    onSuccess: () => {
      toast.success(t('users.pwdResetMsg'))
      setPwdDialogUser(null)
    },
    onError: (e: Error) => toast.error(e.message),
  })

  const total = usersPage?.total ?? 0
  const totalPages = Math.max(1, Math.ceil(total / pageSize))
  const toggleRow = (id: string) =>
    setSelectedIds((prev) =>
      prev.includes(id) ? prev.filter((x) => x !== id) : [...prev, id]
    )
  const toggleAllPage = () =>
    setSelectedIds(allPageSelected ? [] : editableStatusRows.map((u) => u.id))
  const canCreate =
    createForm.username.trim().length > 0 &&
    createForm.display_name.trim().length > 0 &&
    createForm.password.length >= 8 &&
    createAccess?.allowed &&
    !createContext.isFetching &&
    !createContext.error

  const resetFilters = () => {
    setKeyword('')
    setOrgId('')
    setGenderFilter('')
    setStatusFilter('')
    setSourceFilter('')
    setRoleFilter('')
    setPage(1)
  }

  const renderTreeNodes = (nodes: OrgTreeNode[]) =>
    nodes.map((n) => {
      const hasKids = !!n.children?.length
      const openNode = isOrgExpanded(n)
      const selected = orgId === n.id
      return (
        <div key={n.id}>
          <div
            className={cn(
              'flex cursor-pointer items-center gap-1 rounded px-1.5 py-1 text-xs hover:bg-accent',
              selected && 'bg-primary/10 font-medium text-primary'
            )}
            style={{ paddingLeft: `${n.depth * 12 + 4}px` }}
            onClick={() => {
              setOrgId(n.id)
              setPage(1)
            }}
          >
            <button
              type='button'
              className={cn(
                'flex h-4 w-4 shrink-0 items-center justify-center rounded hover:bg-muted',
                !hasKids && 'invisible'
              )}
              onClick={(e) => {
                e.stopPropagation()
                setExpandedOrgs((p) => ({ ...p, [n.id]: !openNode }))
              }}
            >
              {openNode ? (
                <ChevronDown className='h-3 w-3' />
              ) : (
                <ChevronRight className='h-3 w-3' />
              )}
            </button>
            <span className='flex-1 truncate'>{n.name}</span>
            <span className='font-mono text-[10px] text-muted-foreground'>
              {n.total_user_count}
            </span>
          </div>
          {hasKids && openNode && renderTreeNodes(n.children!)}
        </div>
      )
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
              {t('users.title')}
            </h1>
            <p className='text-sm text-muted-foreground'>
              {t('users.subtitle', { total: total.toLocaleString() })}
              {isFetching && !isLoading && (
                <span className='ml-2 text-xs text-muted-foreground/80'>
                  {t('common.refreshing')}
                </span>
              )}
            </p>
          </div>
          <Can perm='api:org.user.create'>
            <Button onClick={() => setCreateOpen(true)}>
              <Plus className='mr-1.5 h-4 w-4' /> {t('users.createBtn')}
            </Button>
          </Can>
        </div>

        <div
          className={cn(
            'grid gap-4',
            canReadOrgs &&
              'lg:grid-cols-[11rem_minmax(0,1fr)] xl:grid-cols-[13rem_minmax(0,1fr)]'
          )}
        >
          {/* Left 7-Level Org Filter Tree */}
          {canReadOrgs && (
            <Card className='min-w-0'>
              <CardHeader className='space-y-2 pb-2'>
                <div className='flex flex-wrap items-center justify-between gap-x-2 gap-y-1'>
                  <CardTitle className='flex items-center gap-1.5 text-sm'>
                    <Building2 className='h-4 w-4' /> {t('users.orgTreeTitle')}
                  </CardTitle>
                  <div className='flex items-center gap-1.5 text-xs'>
                    <span className='text-muted-foreground'>
                      {t('users.includeSubOrgs')}
                    </span>
                    <Switch
                      checked={includeChildren}
                      onCheckedChange={(v) => {
                        setIncludeChildren(v)
                        setPage(1)
                      }}
                    />
                  </div>
                </div>
                <div className='relative'>
                  <Search className='absolute top-2 left-2 h-3.5 w-3.5 text-muted-foreground' />
                  <Input
                    className='h-8 pl-7 text-xs'
                    placeholder={t('common.searchOrg')}
                    value={orgSearch}
                    onChange={(e) => setOrgSearch(e.target.value)}
                  />
                </div>
              </CardHeader>
              <CardContent className='max-h-[640px] space-y-0.5 overflow-y-auto px-2 pb-3'>
                <button
                  type='button'
                  onClick={() => {
                    setOrgId('')
                    setPage(1)
                  }}
                  className={cn(
                    'mb-1 flex w-full items-center justify-between rounded px-2 py-1.5 text-left text-xs hover:bg-accent',
                    orgId === '' && 'bg-primary/10 font-medium text-primary'
                  )}
                >
                  <span>{t('users.allOrgs')}</span>
                </button>
                {renderTreeNodes(visibleOrgTree)}
              </CardContent>
            </Card>
          )}

          {/* Right Multi-Filter User Table */}
          <Card className='min-w-0'>
            <CardHeader className='space-y-3 pb-3'>
              <div className='flex flex-wrap items-center gap-2'>
                <div className='relative min-w-[220px] flex-1'>
                  <Search className='absolute top-2.5 left-2.5 h-4 w-4 text-muted-foreground' />
                  <Input
                    placeholder={t('users.keywordPlaceholder')}
                    className='pl-8'
                    value={keyword}
                    onChange={(e) => {
                      setKeyword(e.target.value)
                      setPage(1)
                    }}
                  />
                </div>
                <Select
                  value={genderFilter || '__all__'}
                  onValueChange={(v) => {
                    setGenderFilter(v === '__all__' ? '' : v)
                    setPage(1)
                  }}
                >
                  <SelectTrigger className='w-28'>
                    <SelectValue placeholder={t('users.genderFilter')} />
                  </SelectTrigger>
                  <SelectContent>
                    <SelectItem value='__all__'>
                      {t('users.genderFilter')}: {t('common.all')}
                    </SelectItem>
                    <SelectItem value='male'>{t('users.male')}</SelectItem>
                    <SelectItem value='female'>{t('users.female')}</SelectItem>
                    <SelectItem value='unknown'>
                      {t('users.unknown')}
                    </SelectItem>
                  </SelectContent>
                </Select>
                <Select
                  value={statusFilter || '__all__'}
                  onValueChange={(v) => {
                    setStatusFilter(v === '__all__' ? '' : v)
                    setPage(1)
                  }}
                >
                  <SelectTrigger className='w-28'>
                    <SelectValue placeholder={t('users.statusFilter')} />
                  </SelectTrigger>
                  <SelectContent>
                    <SelectItem value='__all__'>
                      {t('users.statusFilter')}: {t('common.all')}
                    </SelectItem>
                    <SelectItem value='active'>{t('common.active')}</SelectItem>
                    <SelectItem value='disabled'>
                      {t('common.disabled')}
                    </SelectItem>
                  </SelectContent>
                </Select>
                <Select
                  value={sourceFilter || '__all__'}
                  onValueChange={(v) => {
                    setSourceFilter(v === '__all__' ? '' : v)
                    setPage(1)
                  }}
                >
                  <SelectTrigger className='w-28'>
                    <SelectValue placeholder={t('users.sourceFilter')} />
                  </SelectTrigger>
                  <SelectContent>
                    <SelectItem value='__all__'>
                      {t('users.sourceFilter')}: {t('common.all')}
                    </SelectItem>
                    <SelectItem value='local'>local</SelectItem>
                    <SelectItem value='sync'>sync</SelectItem>
                    <SelectItem value='sso'>sso</SelectItem>
                  </SelectContent>
                </Select>
                {canReadRoles && canReadBindings && (
                  <Select
                    value={roleFilter || '__all__'}
                    onValueChange={(v) => {
                      setRoleFilter(v === '__all__' ? '' : v)
                      setPage(1)
                    }}
                  >
                    <SelectTrigger className='w-36'>
                      <SelectValue placeholder={t('users.roleFilter')} />
                    </SelectTrigger>
                    <SelectContent>
                      <SelectItem value='__all__'>
                        {t('users.roleFilter')}: {t('common.all')}
                      </SelectItem>
                      {roles.map((r) => (
                        <SelectItem key={r.id} value={r.code}>
                          {r.name} ({r.code})
                        </SelectItem>
                      ))}
                    </SelectContent>
                  </Select>
                )}
                <Button variant='ghost' size='sm' onClick={resetFilters}>
                  <RotateCcw className='mr-1 h-3.5 w-3.5' /> {t('common.reset')}
                </Button>
              </div>
            </CardHeader>

            <CardContent className='space-y-4'>
              <BatchStatusBar
                count={selectedVisible.length}
                isPending={batchStatusMut.isPending}
                onEnable={() => setBatchTarget('active')}
                onDisable={() => setBatchTarget('disabled')}
                onClear={() => setSelectedIds([])}
              />
              <div className='overflow-x-auto'>
                <table className='w-full min-w-[680px] table-fixed text-sm'>
                  <colgroup>
                    <col className='w-8' />
                    <col className='w-[7.5rem]' />
                    <col className='w-[6.5rem]' />
                    <col />
                    <col className='w-[7rem]' />
                    <col className='w-[5.5rem]' />
                    <col className='w-12' />
                    <col className='w-12' />
                  </colgroup>
                  <thead>
                    <tr className='border-b text-left text-xs text-muted-foreground'>
                      <th className='w-8 py-2 pr-2 font-medium'>
                        {canChangeStatus && (
                          <Checkbox
                            disabled={!editableStatusRows.length}
                            aria-label={t('users.selectAll')}
                            checked={allPageSelected}
                            onCheckedChange={toggleAllPage}
                          />
                        )}
                      </th>
                      <th className='py-2 pr-3 font-medium'>
                        {t('users.colUser')}
                      </th>
                      <th className='py-2 pr-3 font-medium'>
                        {t('users.colCodeUser')}
                      </th>
                      <th className='py-2 pr-3 font-medium'>
                        {t('users.colOrgTitle')}
                      </th>
                      <th className='py-2 pr-3 font-medium'>
                        {t('users.colContact')}
                      </th>
                      <th className='py-2 pr-3 font-medium'>
                        {t('users.colRoles')}
                      </th>
                      <th className='py-2 pr-3 font-medium'>
                        {t('users.colStatus')}
                      </th>
                      <th className='sticky end-0 z-10 bg-card py-2 text-center font-medium'>
                        {t('common.actions')}
                      </th>
                    </tr>
                  </thead>
                  <tbody>
                    {isLoading ? (
                      <tr>
                        <td
                          colSpan={8}
                          className='py-8 text-center text-muted-foreground'
                        >
                          {t('common.loading')}
                        </td>
                      </tr>
                    ) : usersError ? (
                      <tr>
                        <td colSpan={8} className='py-8 text-center'>
                          <p className='text-sm text-destructive'>
                            {usersError instanceof Error
                              ? usersError.message
                              : t('common.loadFailed')}
                          </p>
                          <Button
                            size='sm'
                            variant='outline'
                            className='mt-2'
                            onClick={() => refetchUsers()}
                          >
                            {t('common.retry')}
                          </Button>
                        </td>
                      </tr>
                    ) : (usersPage?.items || []).length === 0 ? (
                      <tr>
                        <td
                          colSpan={8}
                          className='py-8 text-center text-muted-foreground'
                        >
                          {t('common.noResults')}
                        </td>
                      </tr>
                    ) : (
                      (usersPage?.items || []).map((u) => (
                        <tr
                          key={u.id}
                          className='border-b last:border-0 hover:bg-muted/30'
                        >
                          <td className='py-2 pr-2'>
                            {u.capabilities.change_status && (
                              <Checkbox
                                aria-label={t('users.selectRow', {
                                  name: u.display_name,
                                })}
                                checked={selectedIds.includes(u.id)}
                                onCheckedChange={() => toggleRow(u.id)}
                              />
                            )}
                          </td>
                          <td className='py-2 pr-3'>
                            <div className='flex items-center gap-2'>
                              <Avatar className='size-8 shrink-0 rounded-md'>
                                <AvatarImage src={u.avatar_url} alt='' />
                                <AvatarFallback className='rounded-md text-xs'>
                                  {u.display_name.slice(0, 1)}
                                </AvatarFallback>
                              </Avatar>
                              <div className='max-w-[5em] min-w-0'>
                                <div
                                  className='truncate font-medium'
                                  title={u.display_name}
                                >
                                  {u.display_name}
                                </div>
                                <div className='text-xs text-muted-foreground'>
                                  {t(`users.${u.gender || 'unknown'}`)}
                                </div>
                              </div>
                            </div>
                          </td>
                          <td className='py-2 pr-3'>
                            <div
                              className='truncate font-mono text-xs font-medium'
                              title={u.code}
                            >
                              {u.code || '-'}
                            </div>
                            <div
                              className='truncate font-mono text-xs text-muted-foreground'
                              title={u.username}
                            >
                              @{u.username}
                            </div>
                          </td>
                          <td className='max-w-[240px] py-2 pr-3'>
                            <div
                              className='truncate text-xs font-medium'
                              title={
                                u.primary_org_name &&
                                `${u.primary_org_name}${u.primary_org_code ? `(${u.primary_org_code})` : ''}`
                              }
                            >
                              {u.primary_org_name
                                ? `${u.primary_org_name}${u.primary_org_code ? `(${u.primary_org_code})` : ''}`
                                : '-'}
                            </div>
                            <div
                              className='truncate text-[11px] text-muted-foreground'
                              title={u.org_path_names}
                            >
                              {u.title || u.org_path_names || '-'}
                            </div>
                          </td>
                          <td className='py-2 pr-3'>
                            <div className='font-mono text-xs'>
                              {u.phone || '-'}
                            </div>
                            <div className='truncate text-[11px] text-muted-foreground'>
                              {u.email || '-'}
                            </div>
                          </td>
                          <td className='py-2 pr-3'>
                            <div className='flex flex-wrap gap-1'>
                              {(u.roles || []).map((r) => (
                                <Badge
                                  key={r}
                                  variant={
                                    r === 'super_admin'
                                      ? 'default'
                                      : 'secondary'
                                  }
                                  className='text-[10px]'
                                >
                                  {r}
                                </Badge>
                              ))}
                            </div>
                          </td>
                          <td className='py-2 pr-3'>
                            <Badge
                              variant={
                                u.status === 'active'
                                  ? 'default'
                                  : 'destructive'
                              }
                            >
                              {u.status === 'active'
                                ? t('common.active')
                                : t('common.disabled')}
                            </Badge>
                          </td>
                          <td className='sticky end-0 z-10 bg-card py-2 text-center'>
                            {(canViewDetails ||
                              canReadBindings ||
                              u.capabilities.update ||
                              (u.capabilities.transfer && canReadOrgs) ||
                              u.capabilities.reset_password ||
                              u.capabilities.change_status) && (
                              <DropdownMenu modal={false}>
                                <DropdownMenuTrigger asChild>
                                  <Button
                                    size='icon'
                                    variant='ghost'
                                    aria-label={t('catalog.moreActions')}
                                  >
                                    <Ellipsis />
                                  </Button>
                                </DropdownMenuTrigger>
                                <DropdownMenuContent align='end'>
                                  {canViewDetails && (
                                    <DropdownMenuItem
                                      onSelect={() => setDetailUser(u)}
                                    >
                                      <Eye />
                                      {t('access.viewPersonnel')}
                                    </DropdownMenuItem>
                                  )}
                                  {u.capabilities.update && (
                                    <DropdownMenuItem
                                      onSelect={() => {
                                        setEditUser(u)
                                        setEditContacts({})
                                        setEditForm({
                                          code: u.code,
                                          display_name: u.display_name,
                                          gender: u.gender || 'unknown',
                                          title: u.title || '',
                                        })
                                      }}
                                    >
                                      <Edit />
                                      {t('common.edit')}
                                    </DropdownMenuItem>
                                  )}
                                  {canReadBindings && (
                                    <DropdownMenuItem
                                      onSelect={() => setRoleDialogUser(u)}
                                    >
                                      <Shield />
                                      {t('access.personnelGrants')}
                                    </DropdownMenuItem>
                                  )}
                                  {u.capabilities.transfer && canReadOrgs && (
                                    <DropdownMenuItem
                                      onSelect={() => {
                                        setTransferUser(u)
                                        setTransferOrg(null)
                                      }}
                                    >
                                      <MoveRight />
                                      {t('access.actions.transfer')}
                                    </DropdownMenuItem>
                                  )}
                                  {u.capabilities.reset_password && (
                                    <DropdownMenuItem
                                      onSelect={() => {
                                        setPwdDialogUser(u)
                                        setNewPassword(generatePassword())
                                      }}
                                    >
                                      <KeyRound />
                                      {t('access.actions.resetPassword')}
                                    </DropdownMenuItem>
                                  )}
                                  {u.capabilities.change_status && (
                                    <DropdownMenuItem
                                      variant={
                                        u.status === 'active'
                                          ? 'destructive'
                                          : 'default'
                                      }
                                      onSelect={() => setStatusTarget(u)}
                                    >
                                      {u.status === 'active' ? (
                                        <UserX />
                                      ) : (
                                        <UserCheck />
                                      )}
                                      {t(
                                        u.status === 'active'
                                          ? 'users.disableUser'
                                          : 'users.enableUser'
                                      )}
                                    </DropdownMenuItem>
                                  )}
                                </DropdownMenuContent>
                              </DropdownMenu>
                            )}
                          </td>
                        </tr>
                      ))
                    )}
                  </tbody>
                </table>
              </div>

              {/* Pagination Controls */}
              <div className='flex flex-wrap items-center justify-between gap-2 border-t pt-3 text-xs'>
                <div className='text-muted-foreground'>
                  {t('common.pageInfo', {
                    page,
                    totalPages,
                    total: total.toLocaleString(),
                  })}
                </div>
                <div className='flex items-center gap-2'>
                  <span className='text-muted-foreground'>
                    {t('common.pageSize')}
                  </span>
                  <Select
                    value={String(pageSize)}
                    onValueChange={(v) => {
                      setPageSize(Number(v))
                      setPage(1)
                    }}
                  >
                    <SelectTrigger className='h-8 w-20'>
                      <SelectValue />
                    </SelectTrigger>
                    <SelectContent>
                      <SelectItem value='10'>10</SelectItem>
                      <SelectItem value='20'>20</SelectItem>
                      <SelectItem value='50'>50</SelectItem>
                      <SelectItem value='100'>100</SelectItem>
                    </SelectContent>
                  </Select>
                  <Button
                    size='sm'
                    variant='outline'
                    disabled={page <= 1}
                    onClick={() => setPage((p) => p - 1)}
                  >
                    {t('common.prevPage')}
                  </Button>
                  <Button
                    size='sm'
                    variant='outline'
                    disabled={page >= totalPages}
                    onClick={() => setPage((p) => p + 1)}
                  >
                    {t('common.nextPage')}
                  </Button>
                </div>
              </div>
            </CardContent>
          </Card>
        </div>

        {/* Create User Dialog */}
        <Dialog open={createOpen && canCreateAPI} onOpenChange={setCreateOpen}>
          <DialogContent className='max-h-[90svh] overflow-y-auto sm:max-w-lg'>
            <DialogHeader>
              <DialogTitle>{t('users.createTitle')}</DialogTitle>
            </DialogHeader>
            <div className='grid gap-3 py-2'>
              <div className='space-y-1'>
                <Label className='text-xs'>{t('users.primaryOrg')}</Label>
                <OrgTreeSelect
                  value={createForm.primary_org_id || null}
                  onChange={(id) =>
                    setCreateForm({
                      ...createForm,
                      primary_org_id: id || '',
                      phone: '',
                      email: '',
                    })
                  }
                />
                {createForm.primary_org_id && (
                  <QueryState
                    isLoading={createContext.isLoading}
                    error={createContext.error}
                    onRetry={() => void createContext.refetch()}
                  >
                    {createAccess && !createAccess.allowed && (
                      <p className='text-sm text-destructive'>
                        {t('access.createOutsideScope')}
                      </p>
                    )}
                  </QueryState>
                )}
              </div>
              <div className='grid grid-cols-2 gap-3'>
                <div className='grid gap-1'>
                  <Label className='text-xs'>{t('users.empCode')}</Label>
                  <Input
                    placeholder='EMP10001'
                    value={createForm.code}
                    onChange={(e) =>
                      setCreateForm({ ...createForm, code: e.target.value })
                    }
                  />
                </div>
                <div className='grid gap-1'>
                  <Label className='text-xs'>{t('auth.username')}</Label>
                  <Input
                    value={createForm.username}
                    onChange={(e) =>
                      setCreateForm({ ...createForm, username: e.target.value })
                    }
                  />
                </div>
              </div>
              <div className='grid grid-cols-2 gap-3'>
                <div className='grid gap-1'>
                  <Label className='text-xs'>{t('users.displayName')}</Label>
                  <Input
                    value={createForm.display_name}
                    onChange={(e) =>
                      setCreateForm({
                        ...createForm,
                        display_name: e.target.value,
                      })
                    }
                  />
                </div>
                <div className='grid gap-1'>
                  <Label className='text-xs'>{t('users.gender')}</Label>
                  <Select
                    value={createForm.gender}
                    onValueChange={(v) =>
                      setCreateForm({ ...createForm, gender: v })
                    }
                  >
                    <SelectTrigger>
                      <SelectValue />
                    </SelectTrigger>
                    <SelectContent>
                      <SelectItem value='male'>{t('users.male')}</SelectItem>
                      <SelectItem value='female'>
                        {t('users.female')}
                      </SelectItem>
                      <SelectItem value='unknown'>
                        {t('users.unknown')}
                      </SelectItem>
                    </SelectContent>
                  </Select>
                </div>
              </div>
              <div className='grid grid-cols-2 gap-3'>
                <PersonnelFields
                  fields={createAccess?.fields}
                  values={createForm}
                  onChange={(field, value) =>
                    setCreateForm({ ...createForm, [field]: value })
                  }
                />
              </div>
              <div className='grid grid-cols-2 gap-3'>
                <div className='grid gap-1'>
                  <Label className='text-xs'>{t('users.jobTitle')}</Label>
                  <Input
                    value={createForm.title}
                    onChange={(e) =>
                      setCreateForm({ ...createForm, title: e.target.value })
                    }
                  />
                </div>
                <div className='grid gap-1'>
                  <Label className='text-xs'>{t('auth.password')}</Label>
                  <Input
                    type='password'
                    value={createForm.password}
                    onChange={(e) =>
                      setCreateForm({ ...createForm, password: e.target.value })
                    }
                  />
                  {createForm.password.length > 0 &&
                    createForm.password.length < 8 && (
                      <p className='text-xs text-destructive'>
                        {t('users.passwordMin')}
                      </p>
                    )}
                </div>
              </div>
              <div className='space-y-1'>
                <Label className='text-xs'>{t('users.position')}</Label>
                <Select
                  value={createForm.position_id}
                  onValueChange={(v) =>
                    setCreateForm({ ...createForm, position_id: v })
                  }
                >
                  <SelectTrigger>
                    <SelectValue placeholder={t('users.position')} />
                  </SelectTrigger>
                  <SelectContent>
                    {positions.map((p) => (
                      <SelectItem key={p.id} value={p.id}>
                        [{p.code}] {p.name}
                      </SelectItem>
                    ))}
                  </SelectContent>
                </Select>
                <p className='text-xs text-muted-foreground'>
                  {t('access.baseRoleHint')}
                </p>
              </div>
            </div>
            <DialogFooter>
              <Button variant='outline' onClick={() => setCreateOpen(false)}>
                {t('common.cancel')}
              </Button>
              <Button
                disabled={createMut.isPending || !canCreate}
                onClick={() => createMut.mutate()}
              >
                {t('common.save')}
              </Button>
            </DialogFooter>
          </DialogContent>
        </Dialog>

        <Sheet
          open={!!editUser && !!currentEditUser}
          onOpenChange={(open) => !open && setEditUser(null)}
        >
          <SheetContent className='overflow-y-auto sm:max-w-md'>
            <SheetHeader>
              <SheetTitle>{t('users.detailTitle')}</SheetTitle>
            </SheetHeader>
            {currentEditUser && (
              <div className='grid gap-3 px-4'>
                <Label className='grid gap-1'>
                  {t('users.empCode')}
                  <Input
                    value={editForm.code}
                    onChange={(event) =>
                      setEditForm({ ...editForm, code: event.target.value })
                    }
                  />
                </Label>
                <Label className='grid gap-1'>
                  {t('users.displayName')}
                  <Input
                    value={editForm.display_name}
                    onChange={(event) =>
                      setEditForm({
                        ...editForm,
                        display_name: event.target.value,
                      })
                    }
                  />
                </Label>
                <div className='space-y-1'>
                  <Label>{t('users.genderFilter')}</Label>
                  <Select
                    value={editForm.gender}
                    onValueChange={(gender) =>
                      setEditForm({ ...editForm, gender })
                    }
                  >
                    <SelectTrigger className='w-full'>
                      <SelectValue />
                    </SelectTrigger>
                    <SelectContent>
                      {['unknown', 'male', 'female'].map((gender) => (
                        <SelectItem key={gender} value={gender}>
                          {t(`users.${gender}`)}
                        </SelectItem>
                      ))}
                    </SelectContent>
                  </Select>
                </div>
                <PersonnelFields
                  fields={currentEditUser.capabilities.fields}
                  existing={currentEditUser}
                  values={editContacts}
                  onChange={(field, value) =>
                    setEditContacts({ ...editContacts, [field]: value })
                  }
                />
                <Label className='grid gap-1'>
                  {t('users.jobTitle')}
                  <Input
                    value={editForm.title}
                    onChange={(event) =>
                      setEditForm({ ...editForm, title: event.target.value })
                    }
                  />
                </Label>
              </div>
            )}
            <SheetFooter>
              <Button variant='outline' onClick={() => setEditUser(null)}>
                {t('common.cancel')}
              </Button>
              <Button
                disabled={!currentEditUser || updateMut.isPending}
                onClick={() =>
                  currentEditUser && updateMut.mutate(currentEditUser)
                }
              >
                {t('common.save')}
              </Button>
            </SheetFooter>
          </SheetContent>
        </Sheet>

        {roleDialogUser && canReadBindings && (
          <Dialog
            open
            onOpenChange={(open) => !open && setRoleDialogUser(null)}
          >
            <DialogContent className='max-h-[85svh] overflow-y-auto sm:max-w-3xl'>
              <DialogHeader>
                <DialogTitle>
                  {t('users.assignRoleTitle', {
                    name: roleDialogUser.display_name,
                  })}
                </DialogTitle>
              </DialogHeader>
              <BindingPanel userID={roleDialogUser.id} />
            </DialogContent>
          </Dialog>
        )}

        {detailUser && canViewDetails && (
          <PersonnelDetail
            id={detailUser.id}
            onClose={() => setDetailUser(null)}
          />
        )}

        {transferUser &&
          canReadOrgs &&
          pageItems.some(
            (u) => u.id === transferUser.id && u.capabilities.transfer
          ) && (
            <Dialog
              open
              onOpenChange={(open) => !open && setTransferUser(null)}
            >
              <DialogContent>
                <DialogHeader>
                  <DialogTitle>
                    {t('access.actions.transfer')} · {transferUser.display_name}
                  </DialogTitle>
                  <DialogDescription>
                    {t('access.transferHint')}
                  </DialogDescription>
                </DialogHeader>
                <OrgTreeSelect value={transferOrg} onChange={setTransferOrg} />
                <DialogFooter>
                  <Button
                    variant='outline'
                    onClick={() => setTransferUser(null)}
                  >
                    {t('common.cancel')}
                  </Button>
                  <Button
                    disabled={
                      !transferOrg ||
                      transferOrg === transferUser.primary_org_id ||
                      transferMut.isPending
                    }
                    onClick={() => transferMut.mutate(transferUser.id)}
                  >
                    {t('common.confirm')}
                  </Button>
                </DialogFooter>
              </DialogContent>
            </Dialog>
          )}

        {/* Reset Password Dialog */}
        <Dialog
          open={
            !!pwdDialogUser &&
            pageItems.some(
              (u) => u.id === pwdDialogUser.id && u.capabilities.reset_password
            )
          }
          onOpenChange={(o) => !o && setPwdDialogUser(null)}
        >
          <DialogContent className='max-w-sm'>
            <DialogHeader>
              <DialogTitle>
                {t('users.resetPwdTitle', {
                  name: pwdDialogUser?.display_name || '',
                })}
              </DialogTitle>
            </DialogHeader>
            <div className='grid gap-2 py-2'>
              <Label className='text-xs'>{t('users.newPassword')}</Label>
              <div className='flex gap-2'>
                <Input
                  readOnly
                  className='font-mono'
                  value={newPassword}
                  aria-label={t('users.newPassword')}
                />
                <Button
                  type='button'
                  variant='outline'
                  size='icon'
                  aria-label={t('common.copy')}
                  onClick={async () => {
                    try {
                      await navigator.clipboard.writeText(newPassword)
                      toast.success(t('common.copied'))
                    } catch {
                      toast.error(t('common.copyFailed'))
                    }
                  }}
                >
                  <Copy className='h-4 w-4' />
                </Button>
              </div>
              <p className='text-xs text-muted-foreground'>
                {t('users.passwordOnceHint')}
              </p>
              <Button
                type='button'
                variant='ghost'
                size='sm'
                className='w-fit'
                onClick={() => setNewPassword(generatePassword())}
              >
                <RotateCcw className='mr-1 h-3.5 w-3.5' />{' '}
                {t('users.regenerate')}
              </Button>
            </div>
            <DialogFooter>
              <Button variant='outline' onClick={() => setPwdDialogUser(null)}>
                {t('common.cancel')}
              </Button>
              <Button
                disabled={resetPwdMut.isPending || newPassword.length < 8}
                onClick={() => resetPwdMut.mutate()}
              >
                {t('common.confirm')}
              </Button>
            </DialogFooter>
          </DialogContent>
        </Dialog>

        <ConfirmDialog
          open={
            !!statusTarget &&
            editableStatusRows.some((u) => u.id === statusTarget.id)
          }
          onOpenChange={(o) => !o && setStatusTarget(null)}
          title={
            statusTarget?.status === 'active'
              ? t('users.confirmDisableTitle')
              : t('users.confirmEnableTitle')
          }
          desc={
            statusTarget?.status === 'active'
              ? t('users.confirmDisableDesc', {
                  name: statusTarget?.display_name || '',
                })
              : t('users.confirmEnableDesc', {
                  name: statusTarget?.display_name || '',
                })
          }
          confirmText={
            statusTarget?.status === 'active'
              ? t('users.disableUser')
              : t('users.enableUser')
          }
          destructive={statusTarget?.status === 'active'}
          isLoading={toggleStatusMut.isPending}
          handleConfirm={() =>
            statusTarget && toggleStatusMut.mutate(statusTarget)
          }
        />

        <ConfirmDialog
          open={!!batchTarget && selectedVisible.length > 0}
          onOpenChange={(o) => !o && setBatchTarget(null)}
          title={
            batchTarget === 'disabled'
              ? t('users.batchConfirmDisableTitle')
              : t('users.batchConfirmEnableTitle')
          }
          desc={t(
            batchTarget === 'disabled'
              ? 'users.batchConfirmDisableDesc'
              : 'users.batchConfirmEnableDesc',
            { count: selectedVisible.length }
          )}
          confirmText={
            batchTarget === 'disabled'
              ? t('users.batchDisable')
              : t('users.batchEnable')
          }
          destructive={batchTarget === 'disabled'}
          isLoading={batchStatusMut.isPending}
          handleConfirm={() =>
            batchTarget && batchStatusMut.mutate(batchTarget)
          }
        />

        <ConfirmDialog
          open={!!batchResult}
          onOpenChange={(o) => !o && setBatchResult(null)}
          title={t('users.batchResultTitle')}
          desc={t('users.batchResultDesc', {
            updated: batchResult?.updated ?? 0,
            skipped: batchResult?.skipped ?? 0,
          })}
          confirmText={t('common.close')}
          handleConfirm={() => setBatchResult(null)}
        />
      </Main>
    </>
  )
}

function PersonnelDetail({ id, onClose }: { id: string; onClose: () => void }) {
  const { t } = useI18n()
  const detail = useQuery({
    queryKey: ['personnel-detail', id],
    queryFn: () => apiGet<UserItem>(`/api/v1/users/${id}`),
  })
  const user = detail.data
  return (
    <Dialog open onOpenChange={(open) => !open && onClose()}>
      <DialogContent>
        <DialogHeader>
          <DialogTitle>{t('access.viewPersonnel')}</DialogTitle>
        </DialogHeader>
        <QueryState
          isLoading={detail.isLoading}
          error={detail.error}
          onRetry={() => void detail.refetch()}
        >
          {user && (
            <dl className='grid grid-cols-2 gap-3 text-sm'>
              {Object.entries({
                'users.displayName': user.display_name,
                'auth.username': user.username,
                'users.primaryOrg': user.primary_org_name || '—',
                'users.jobTitle': user.title || '—',
                'users.phone': user.phone,
                'users.email': user.email,
              }).map(
                ([label, value]) =>
                  value !== undefined && (
                    <div key={label}>
                      <dt className='text-xs text-muted-foreground'>
                        {t(label)}
                      </dt>
                      <dd>{value || '—'}</dd>
                    </div>
                  )
              )}
            </dl>
          )}
        </QueryState>
      </DialogContent>
    </Dialog>
  )
}
