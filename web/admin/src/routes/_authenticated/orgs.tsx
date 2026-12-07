import { useMemo, useState } from 'react'
import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query'
import { createFileRoute } from '@tanstack/react-router'
import { useI18n } from '@/i18n'
import {
  Building2,
  ChevronDown,
  ChevronRight,
  Edit,
  Plus,
  Search,
  Trash2,
  Users as UsersIcon,
} from 'lucide-react'
import { toast } from 'sonner'
import { useAuthStore } from '@/stores/auth-store'
import { apiDelete, apiGet, apiPost, apiPut } from '@/lib/api-client'
import { flattenOrgTree, type OrgTreeNode } from '@/lib/org-tree'
import { cn } from '@/lib/utils'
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
import {
  Dialog,
  DialogContent,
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
import { Tabs, TabsContent, TabsList, TabsTrigger } from '@/components/ui/tabs'
import { Can } from '@/components/can'
import { ConfirmDialog } from '@/components/confirm-dialog'
import { Header } from '@/components/layout/header'
import { Main } from '@/components/layout/main'
import { OrgTreeSelect } from '@/components/pickers/org-tree-select'
import { UserSelect } from '@/components/pickers/user-select'
import { QueryState } from '@/components/query-state'
import { TopBarActions } from '@/components/top-bar-actions'

export const Route = createFileRoute('/_authenticated/orgs')({
  component: OrgsPage,
})

interface Position {
  id: string
  code: string
  name: string
  description: string
  status: string
  source: string
}

interface DeptMember {
  id: string
  code: string
  username: string
  display_name: string
  gender: string
  phone: string
  title: string
  avatar_url: string
  status: string
}

const ORG_TYPES = [
  'group',
  'division',
  'company',
  'center',
  'department',
  'section',
  'team',
]

function filterTree(nodes: OrgTreeNode[], q: string): OrgTreeNode[] {
  if (!q) return nodes
  const kw = q.toLowerCase()
  const out: OrgTreeNode[] = []
  for (const n of nodes) {
    const match =
      n.name.toLowerCase().includes(kw) || n.code.toLowerCase().includes(kw)
    const kids = n.children ? filterTree(n.children, q) : []
    if (match || kids.length > 0) out.push({ ...n, children: kids })
  }
  return out
}

function OrgsPage() {
  const { t } = useI18n()
  const { hasPermission: can } = useAuthStore((state) => state.auth)
  const canSeePositions =
    can('ui:orgs:positions') && can('api:org.position.list')
  const qc = useQueryClient()

  const [treeSearch, setTreeSearch] = useState('')
  const [expanded, setExpanded] = useState<Record<string, boolean>>({})
  const [selectedOrgId, setSelectedOrgId] = useState<string>('')
  const [memberPage, setMemberPage] = useState(1)

  const [createOrgOpen, setCreateOrgOpen] = useState(false)
  const [orgForm, setOrgForm] = useState({
    parent_id: null as string | null,
    code: '',
    name: '',
    org_type: 'department',
    description: '',
    leader_id: null as string | null,
  })

  const [editOrgOpen, setEditOrgOpen] = useState(false)
  const [editOrgForm, setEditOrgForm] = useState({
    name: '',
    org_type: 'department',
    description: '',
    leader_id: null as string | null,
    parent_id: null as string | null,
  })

  const [posDialogOpen, setPosDialogOpen] = useState(false)
  const [editingPos, setEditingPos] = useState<Position | null>(null)
  const [posForm, setPosForm] = useState({
    code: '',
    name: '',
    description: '',
  })
  const [deleteOrgTarget, setDeleteOrgTarget] = useState<OrgTreeNode | null>(
    null
  )
  const [deletePosTarget, setDeletePosTarget] = useState<Position | null>(null)

  const {
    data: tree = [],
    isLoading: treeLoading,
    error: treeError,
    refetch: refetchTree,
  } = useQuery({
    queryKey: ['orgs-tree'],
    queryFn: () => apiGet<OrgTreeNode[]>('/api/v1/orgs/tree'),
  })

  const {
    data: positions = [],
    isLoading: posLoading,
    error: posError,
    refetch: refetchPositions,
  } = useQuery({
    queryKey: ['positions'],
    enabled: canSeePositions,
    queryFn: () => apiGet<Position[]>('/api/v1/positions'),
  })

  const flat = useMemo(() => flattenOrgTree(tree), [tree])
  const selectedOrg = useMemo(
    () => flat.find((o) => o.id === selectedOrgId) || tree[0] || null,
    [flat, selectedOrgId, tree]
  )

  const { data: membersPage } = useQuery({
    queryKey: ['org-members', selectedOrg?.id, memberPage],
    queryFn: () =>
      apiGet<{ items: DeptMember[]; total: number }>('/api/v1/users', {
        org_id: selectedOrg!.id,
        include_children: 'false',
        page: memberPage,
        page_size: 10,
      }),
    enabled: !!selectedOrg?.id && can('api:org.user.list'),
  })

  const visibleTree = useMemo(
    () => filterTree(tree, treeSearch.trim()),
    [tree, treeSearch]
  )

  const isExpanded = (n: OrgTreeNode) => {
    if (treeSearch.trim() !== '') return true
    if (n.id in expanded) return expanded[n.id]
    return n.depth < 2
  }

  const createOrgMut = useMutation({
    mutationFn: () =>
      apiPost('/api/v1/orgs', {
        parent_id: orgForm.parent_id || null,
        code: orgForm.code,
        name: orgForm.name,
        org_type: orgForm.org_type,
        description: orgForm.description,
        leader_id: orgForm.leader_id || null,
      }),
    onSuccess: () => {
      toast.success(t('common.save'))
      setCreateOrgOpen(false)
      qc.invalidateQueries({ queryKey: ['orgs-tree'] })
    },
    onError: (e: Error) => toast.error(e.message),
  })

  const updateOrgMut = useMutation({
    mutationFn: () =>
      apiPut(`/api/v1/orgs/${selectedOrg!.id}`, {
        name: editOrgForm.name,
        org_type: editOrgForm.org_type,
        description: editOrgForm.description,
        leader_id: editOrgForm.leader_id || '',
        clear_leader: !editOrgForm.leader_id,
        parent_id: editOrgForm.parent_id,
        move_root: !editOrgForm.parent_id,
      }),
    onSuccess: () => {
      toast.success(t('common.save'))
      setEditOrgOpen(false)
      qc.invalidateQueries({ queryKey: ['orgs-tree'] })
    },
    onError: (e: Error) => toast.error(e.message),
  })

  const deleteOrgMut = useMutation({
    mutationFn: (id: string) => apiDelete(`/api/v1/orgs/${id}`),
    onSuccess: () => {
      toast.success(t('common.delete'))
      setDeleteOrgTarget(null)
      setSelectedOrgId('')
      qc.invalidateQueries({ queryKey: ['orgs-tree'] })
    },
    onError: (e: Error) => toast.error(e.message),
  })

  const savePosMut = useMutation({
    mutationFn: () =>
      editingPos
        ? apiPut(`/api/v1/positions/${editingPos.id}`, {
            name: posForm.name,
            description: posForm.description,
          })
        : apiPost('/api/v1/positions', posForm),
    onSuccess: () => {
      toast.success(t('common.save'))
      setPosDialogOpen(false)
      setEditingPos(null)
      qc.invalidateQueries({ queryKey: ['positions'] })
    },
    onError: (e: Error) => toast.error(e.message),
  })

  const deletePosMut = useMutation({
    mutationFn: (id: string) => apiDelete(`/api/v1/positions/${id}`),
    onSuccess: () => {
      toast.success(t('common.delete'))
      setDeletePosTarget(null)
      qc.invalidateQueries({ queryKey: ['positions'] })
    },
    onError: (e: Error) => toast.error(e.message),
  })

  const renderTree = (nodes: OrgTreeNode[]) =>
    nodes.map((n) => {
      const hasKids = !!n.children?.length
      const openNode = isExpanded(n)
      const isSel = selectedOrg?.id === n.id
      return (
        <div key={n.id}>
          <div
            className={cn(
              'flex cursor-pointer items-center gap-1.5 rounded px-2 py-1.5 text-xs hover:bg-accent',
              isSel && 'bg-primary/10 font-medium text-primary'
            )}
            style={{ paddingLeft: `${n.depth * 14 + 6}px` }}
            onClick={() => {
              setSelectedOrgId(n.id)
              setMemberPage(1)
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
                setExpanded((p) => ({ ...p, [n.id]: !openNode }))
              }}
            >
              {openNode ? (
                <ChevronDown className='h-3.5 w-3.5' />
              ) : (
                <ChevronRight className='h-3.5 w-3.5' />
              )}
            </button>
            <span className='flex-1 truncate'>
              {t('common.orgNameCode', { name: n.name, code: n.code })}
            </span>
            <Badge
              variant='outline'
              className='px-1 py-0 font-mono text-[10px]'
            >
              {n.total_user_count ?? '—'}
            </Badge>
          </div>
          {hasKids && openNode && renderTree(n.children!)}
        </div>
      )
    })

  return (
    <>
      <Header fixed>
        <TopBarActions />
      </Header>

      <Main className='space-y-3'>
        <div>
          <h1 className='text-2xl font-bold tracking-tight'>
            {t('orgs.title')}
          </h1>
          <p className='text-sm text-muted-foreground'>{t('orgs.subtitle')}</p>
        </div>

        <Tabs defaultValue='tree'>
          <TabsList>
            <TabsTrigger value='tree'>{t('orgs.tabTree')}</TabsTrigger>
            {canSeePositions && (
              <TabsTrigger value='positions'>
                {t('orgs.tabPositions')} ({positions.length})
              </TabsTrigger>
            )}
          </TabsList>

          <TabsContent value='tree' className='mt-4'>
            <div className='grid gap-4 lg:grid-cols-12'>
              {/* Left 600-Node Tree */}
              <Card className='lg:col-span-5'>
                <CardHeader className='space-y-2 pb-3'>
                  <div className='flex items-center justify-between'>
                    <CardTitle className='text-base'>
                      {t('orgs.treeTitle')} ({flat.length})
                    </CardTitle>
                    <Can perm='ui:orgs:manage'>
                      <Can perm='api:org.organization.create'>
                        <Button
                          size='sm'
                          variant='outline'
                          onClick={() => {
                            setOrgForm({
                              parent_id: null,
                              code: '',
                              name: '',
                              org_type: 'group',
                              description: '',
                              leader_id: null,
                            })
                            setCreateOrgOpen(true)
                          }}
                        >
                          <Plus className='mr-1 h-3.5 w-3.5' />{' '}
                          {t('orgs.createRootOrg')}
                        </Button>
                      </Can>
                    </Can>
                  </div>
                  <div className='relative'>
                    <Search className='absolute top-2.5 left-2.5 h-3.5 w-3.5 text-muted-foreground' />
                    <Input
                      placeholder={t('common.searchOrg')}
                      className='h-8 pl-8 text-xs'
                      value={treeSearch}
                      onChange={(e) => setTreeSearch(e.target.value)}
                    />
                  </div>
                </CardHeader>
                <CardContent className='max-h-[640px] space-y-0.5 overflow-y-auto px-2 pb-3'>
                  <QueryState
                    isLoading={treeLoading}
                    error={treeError}
                    isEmpty={visibleTree.length === 0}
                    emptyText={t('common.noResults')}
                    onRetry={() => refetchTree()}
                  >
                    {renderTree(visibleTree)}
                  </QueryState>
                </CardContent>
              </Card>

              {/* Right Selected Org Workspace */}
              <div className='space-y-4 lg:col-span-7'>
                {!selectedOrg ? (
                  <Card>
                    <CardContent className='py-12 text-center text-sm text-muted-foreground'>
                      {t('orgs.selectPrompt')}
                    </CardContent>
                  </Card>
                ) : (
                  <>
                    <Card>
                      <CardHeader>
                        <div className='flex flex-wrap items-start justify-between gap-2'>
                          <div>
                            <div className='flex items-center gap-2'>
                              <Building2 className='h-5 w-5 text-primary' />
                              <CardTitle className='text-lg'>
                                {t('common.orgNameCode', {
                                  name: selectedOrg.name,
                                  code: selectedOrg.code,
                                })}
                              </CardTitle>
                              <Badge variant='outline'>
                                {t(
                                  `orgs.types.${selectedOrg.org_type || 'department'}`
                                )}
                              </Badge>
                            </div>
                            <CardDescription className='mt-1'>
                              {selectedOrg.description || '-'}
                            </CardDescription>
                          </div>
                          <Can perm='ui:orgs:manage'>
                            <div className='flex flex-wrap gap-1.5'>
                              <Can perm='api:org.organization.create'>
                                <Button
                                  size='sm'
                                  variant='outline'
                                  onClick={() => {
                                    setOrgForm({
                                      parent_id: selectedOrg.id,
                                      code: '',
                                      name: '',
                                      org_type:
                                        ORG_TYPES[
                                          Math.min(
                                            selectedOrg.depth + 1,
                                            ORG_TYPES.length - 1
                                          )
                                        ],
                                      description: '',
                                      leader_id: null,
                                    })
                                    setCreateOrgOpen(true)
                                  }}
                                >
                                  <Plus className='mr-1 h-3.5 w-3.5' />{' '}
                                  {t('orgs.createChildOrg')}
                                </Button>
                              </Can>
                              <Can perm='api:org.organization.update'>
                                <Button
                                  size='sm'
                                  variant='outline'
                                  onClick={() => {
                                    setEditOrgForm({
                                      name: selectedOrg.name,
                                      org_type:
                                        selectedOrg.org_type || 'department',
                                      description:
                                        selectedOrg.description || '',
                                      leader_id: selectedOrg.leader_id || null,
                                      parent_id: selectedOrg.parent_id || null,
                                    })
                                    setEditOrgOpen(true)
                                  }}
                                >
                                  <Edit className='mr-1 h-3.5 w-3.5' />{' '}
                                  {t('common.edit')}
                                </Button>
                              </Can>
                              <Can perm='api:org.organization.delete'>
                                <Button
                                  size='sm'
                                  variant='ghost'
                                  aria-label={t('orgs.deleteOrg')}
                                  onClick={() =>
                                    setDeleteOrgTarget(selectedOrg)
                                  }
                                >
                                  <Trash2 className='h-4 w-4 text-destructive' />
                                </Button>
                              </Can>
                            </div>
                          </Can>
                        </div>
                      </CardHeader>
                      <CardContent className='grid grid-cols-2 gap-3 text-sm sm:grid-cols-4'>
                        <div className='rounded border p-2.5'>
                          <div className='text-xs text-muted-foreground'>
                            {t('orgs.depthLevel')}
                          </div>
                          <div className='mt-0.5 font-mono font-semibold'>
                            L{selectedOrg.depth}
                          </div>
                        </div>
                        <div className='rounded border p-2.5'>
                          <div className='text-xs text-muted-foreground'>
                            {t('orgs.directUsers')}
                          </div>
                          <div className='mt-0.5 font-mono font-semibold'>
                            {selectedOrg.direct_user_count ?? '—'}
                          </div>
                        </div>
                        <div className='rounded border p-2.5'>
                          <div className='text-xs text-muted-foreground'>
                            {t('orgs.totalUsers')}
                          </div>
                          <div className='mt-0.5 font-mono font-semibold'>
                            {selectedOrg.total_user_count ?? '—'}
                          </div>
                        </div>
                        <div className='rounded border p-2.5'>
                          <div className='text-xs text-muted-foreground'>
                            {t('orgs.leader')}
                          </div>
                          <div className='mt-0.5 truncate font-medium'>
                            {selectedOrg.leader_name
                              ? `${selectedOrg.leader_name} (${selectedOrg.leader_code})`
                              : '-'}
                          </div>
                        </div>
                      </CardContent>
                    </Card>

                    <Card>
                      <CardContent className='pt-4'>
                        <Tabs defaultValue='members'>
                          <TabsList>
                            <TabsTrigger value='members'>
                              <UsersIcon className='mr-1.5 h-3.5 w-3.5' />{' '}
                              {t('orgs.membersTab')} (
                              {membersPage?.total ??
                                selectedOrg.direct_user_count}
                              )
                            </TabsTrigger>
                            <TabsTrigger value='children'>
                              {t('orgs.subOrgsTab')} (
                              {selectedOrg.children?.length ?? 0})
                            </TabsTrigger>
                          </TabsList>

                          <TabsContent
                            value='members'
                            className='mt-3 space-y-3'
                          >
                            {(membersPage?.items || []).length === 0 ? (
                              <div className='py-6 text-center text-xs text-muted-foreground'>
                                {t('common.noResults')}
                              </div>
                            ) : (
                              <div className='space-y-1.5'>
                                {(membersPage?.items || []).map((m) => (
                                  <div
                                    key={m.id}
                                    className='flex items-center justify-between rounded border px-3 py-2 text-xs'
                                  >
                                    <div className='flex items-center gap-2.5'>
                                      <Avatar className='h-7 w-7 rounded-md'>
                                        <AvatarImage src={m.avatar_url} />
                                        <AvatarFallback>
                                          {m.display_name.slice(0, 1)}
                                        </AvatarFallback>
                                      </Avatar>
                                      <div>
                                        <div className='font-medium'>
                                          {m.display_name}{' '}
                                          <span className='font-mono text-muted-foreground'>
                                            [{m.code}]
                                          </span>
                                        </div>
                                        <div className='text-muted-foreground'>
                                          {m.title || `@${m.username}`}
                                        </div>
                                      </div>
                                    </div>
                                    <div className='flex items-center gap-2'>
                                      <span className='font-mono text-muted-foreground'>
                                        {m.phone}
                                      </span>
                                      <Badge
                                        variant={
                                          m.status === 'active'
                                            ? 'default'
                                            : 'destructive'
                                        }
                                      >
                                        {m.status}
                                      </Badge>
                                    </div>
                                  </div>
                                ))}
                              </div>
                            )}
                            {(membersPage?.total ?? 0) > 10 && (
                              <div className='flex justify-end gap-2'>
                                <Button
                                  size='sm'
                                  variant='outline'
                                  disabled={memberPage <= 1}
                                  onClick={() => setMemberPage((p) => p - 1)}
                                >
                                  {t('common.prevPage')}
                                </Button>
                                <Button
                                  size='sm'
                                  variant='outline'
                                  disabled={
                                    memberPage * 10 >= (membersPage?.total ?? 0)
                                  }
                                  onClick={() => setMemberPage((p) => p + 1)}
                                >
                                  {t('common.nextPage')}
                                </Button>
                              </div>
                            )}
                          </TabsContent>

                          <TabsContent
                            value='children'
                            className='mt-3 space-y-1.5'
                          >
                            {(selectedOrg.children || []).length === 0 ? (
                              <div className='py-6 text-center text-xs text-muted-foreground'>
                                {t('common.noResults')}
                              </div>
                            ) : (
                              (selectedOrg.children || []).map((ch) => (
                                <button
                                  key={ch.id}
                                  type='button'
                                  onClick={() => {
                                    setSelectedOrgId(ch.id)
                                    setMemberPage(1)
                                  }}
                                  className='flex w-full items-center justify-between rounded border px-3 py-2 text-left text-xs hover:bg-accent'
                                >
                                  <span className='font-medium'>
                                    {t('common.orgNameCode', {
                                      name: ch.name,
                                      code: ch.code,
                                    })}
                                  </span>
                                  <Badge variant='outline'>
                                    {ch.total_user_count ?? '—'}
                                  </Badge>
                                </button>
                              ))
                            )}
                          </TabsContent>
                        </Tabs>
                      </CardContent>
                    </Card>
                  </>
                )}
              </div>
            </div>
          </TabsContent>

          {canSeePositions && (
            <TabsContent value='positions' className='mt-4'>
              <Card>
                <CardHeader className='flex flex-row items-center justify-between'>
                  <CardTitle className='text-base'>
                    {t('orgs.tabPositions')}
                  </CardTitle>
                  <Can perm='ui:orgs:manage_positions'>
                    <Can perm='api:org.position.create'>
                      <Button
                        size='sm'
                        onClick={() => {
                          setEditingPos(null)
                          setPosForm({ code: '', name: '', description: '' })
                          setPosDialogOpen(true)
                        }}
                      >
                        <Plus className='mr-1 h-4 w-4' /> {t('orgs.createPos')}
                      </Button>
                    </Can>
                  </Can>
                </CardHeader>
                <CardContent>
                  <QueryState
                    isLoading={posLoading}
                    error={posError}
                    isEmpty={positions.length === 0}
                    emptyText={t('orgs.emptyPositions')}
                    onRetry={() => refetchPositions()}
                  >
                    <div className='grid gap-2.5 sm:grid-cols-2 lg:grid-cols-3'>
                      {positions.map((p) => (
                        <div
                          key={p.id}
                          className='flex items-start justify-between rounded-md border p-3 text-sm'
                        >
                          <div>
                            <div className='font-medium'>
                              {p.name}{' '}
                              <span className='font-mono text-xs text-muted-foreground'>
                                ({p.code})
                              </span>
                            </div>
                            <div className='mt-1 text-xs text-muted-foreground'>
                              {p.description || '-'}
                            </div>
                          </div>
                          <Can perm='ui:orgs:manage_positions'>
                            <div className='flex gap-1'>
                              <Can perm='api:org.position.update'>
                                <Button
                                  size='sm'
                                  variant='ghost'
                                  onClick={() => {
                                    setEditingPos(p)
                                    setPosForm({
                                      code: p.code,
                                      name: p.name,
                                      description: p.description,
                                    })
                                    setPosDialogOpen(true)
                                  }}
                                >
                                  <Edit className='h-3.5 w-3.5' />
                                </Button>
                              </Can>
                              <Can perm='api:org.position.delete'>
                                <Button
                                  size='sm'
                                  variant='ghost'
                                  aria-label={t('orgs.deletePosition')}
                                  onClick={() => setDeletePosTarget(p)}
                                >
                                  <Trash2 className='h-3.5 w-3.5 text-destructive' />
                                </Button>
                              </Can>
                            </div>
                          </Can>
                        </div>
                      ))}
                    </div>
                  </QueryState>
                </CardContent>
              </Card>
            </TabsContent>
          )}
        </Tabs>

        {/* Create Org Dialog */}
        <Dialog open={createOrgOpen} onOpenChange={setCreateOrgOpen}>
          <DialogContent>
            <DialogHeader>
              <DialogTitle>
                {orgForm.parent_id
                  ? t('orgs.createChildOrg')
                  : t('orgs.createRootOrg')}
              </DialogTitle>
            </DialogHeader>
            <div className='grid gap-3 py-2'>
              <div className='grid gap-1'>
                <Label className='text-xs'>{t('orgs.parentOrg')}</Label>
                <OrgTreeSelect
                  value={orgForm.parent_id}
                  onChange={(id) => setOrgForm({ ...orgForm, parent_id: id })}
                />
              </div>
              <div className='grid grid-cols-2 gap-2'>
                <div className='grid gap-1'>
                  <Label className='text-xs'>{t('orgs.orgCode')}</Label>
                  <Input
                    value={orgForm.code}
                    onChange={(e) =>
                      setOrgForm({ ...orgForm, code: e.target.value })
                    }
                  />
                </div>
                <div className='grid gap-1'>
                  <Label className='text-xs'>{t('orgs.orgType')}</Label>
                  <Select
                    value={orgForm.org_type}
                    onValueChange={(v) =>
                      setOrgForm({ ...orgForm, org_type: v })
                    }
                  >
                    <SelectTrigger>
                      <SelectValue />
                    </SelectTrigger>
                    <SelectContent>
                      {ORG_TYPES.map((tp) => (
                        <SelectItem key={tp} value={tp}>
                          {t(`orgs.types.${tp}`)}
                        </SelectItem>
                      ))}
                    </SelectContent>
                  </Select>
                </div>
              </div>
              <div className='grid gap-1'>
                <Label className='text-xs'>{t('orgs.orgName')}</Label>
                <Input
                  value={orgForm.name}
                  onChange={(e) =>
                    setOrgForm({ ...orgForm, name: e.target.value })
                  }
                />
              </div>
              <div className='grid gap-1'>
                <Label className='text-xs'>{t('orgs.leader')}</Label>
                <UserSelect
                  value={orgForm.leader_id}
                  onChange={(id) => setOrgForm({ ...orgForm, leader_id: id })}
                />
              </div>
              <div className='grid gap-1'>
                <Label className='text-xs'>{t('orgs.description')}</Label>
                <Input
                  value={orgForm.description}
                  onChange={(e) =>
                    setOrgForm({ ...orgForm, description: e.target.value })
                  }
                />
              </div>
            </div>
            <DialogFooter>
              <Button variant='outline' onClick={() => setCreateOrgOpen(false)}>
                {t('common.cancel')}
              </Button>
              <Button
                disabled={createOrgMut.isPending}
                onClick={() => createOrgMut.mutate()}
              >
                {t('common.save')}
              </Button>
            </DialogFooter>
          </DialogContent>
        </Dialog>

        {/* Edit Org Dialog */}
        <Dialog open={editOrgOpen} onOpenChange={setEditOrgOpen}>
          <DialogContent>
            <DialogHeader>
              <DialogTitle>{t('orgs.editOrg')}</DialogTitle>
            </DialogHeader>
            <div className='grid gap-3 py-2'>
              <div className='grid gap-1'>
                <Label className='text-xs'>{t('orgs.parentOrg')}</Label>
                <OrgTreeSelect
                  value={editOrgForm.parent_id}
                  onChange={(id) =>
                    setEditOrgForm({ ...editOrgForm, parent_id: id })
                  }
                />
              </div>
              <div className='grid grid-cols-2 gap-2'>
                <div className='grid gap-1'>
                  <Label className='text-xs'>{t('orgs.orgName')}</Label>
                  <Input
                    value={editOrgForm.name}
                    onChange={(e) =>
                      setEditOrgForm({ ...editOrgForm, name: e.target.value })
                    }
                  />
                </div>
                <div className='grid gap-1'>
                  <Label className='text-xs'>{t('orgs.orgType')}</Label>
                  <Select
                    value={editOrgForm.org_type}
                    onValueChange={(v) =>
                      setEditOrgForm({ ...editOrgForm, org_type: v })
                    }
                  >
                    <SelectTrigger>
                      <SelectValue />
                    </SelectTrigger>
                    <SelectContent>
                      {ORG_TYPES.map((tp) => (
                        <SelectItem key={tp} value={tp}>
                          {t(`orgs.types.${tp}`)}
                        </SelectItem>
                      ))}
                    </SelectContent>
                  </Select>
                </div>
              </div>
              <div className='grid gap-1'>
                <Label className='text-xs'>{t('orgs.leader')}</Label>
                <UserSelect
                  value={editOrgForm.leader_id}
                  valueLabel={selectedOrg?.leader_name}
                  onChange={(id) =>
                    setEditOrgForm({ ...editOrgForm, leader_id: id })
                  }
                />
              </div>
              <div className='grid gap-1'>
                <Label className='text-xs'>{t('orgs.description')}</Label>
                <Input
                  value={editOrgForm.description}
                  onChange={(e) =>
                    setEditOrgForm({
                      ...editOrgForm,
                      description: e.target.value,
                    })
                  }
                />
              </div>
            </div>
            <DialogFooter>
              <Button variant='outline' onClick={() => setEditOrgOpen(false)}>
                {t('common.cancel')}
              </Button>
              <Button
                disabled={updateOrgMut.isPending}
                onClick={() => updateOrgMut.mutate()}
              >
                {t('common.save')}
              </Button>
            </DialogFooter>
          </DialogContent>
        </Dialog>

        {/* Create/Edit Position Dialog */}
        <Dialog open={posDialogOpen} onOpenChange={setPosDialogOpen}>
          <DialogContent className='max-w-sm'>
            <DialogHeader>
              <DialogTitle>
                {editingPos ? t('orgs.editPos') : t('orgs.createPos')}
              </DialogTitle>
            </DialogHeader>
            <div className='grid gap-3 py-2'>
              <div className='grid gap-1'>
                <Label className='text-xs'>{t('orgs.posCode')}</Label>
                <Input
                  disabled={!!editingPos}
                  value={posForm.code}
                  onChange={(e) =>
                    setPosForm({ ...posForm, code: e.target.value })
                  }
                />
              </div>
              <div className='grid gap-1'>
                <Label className='text-xs'>{t('orgs.posName')}</Label>
                <Input
                  value={posForm.name}
                  onChange={(e) =>
                    setPosForm({ ...posForm, name: e.target.value })
                  }
                />
              </div>
              <div className='grid gap-1'>
                <Label className='text-xs'>{t('orgs.posDesc')}</Label>
                <Input
                  value={posForm.description}
                  onChange={(e) =>
                    setPosForm({ ...posForm, description: e.target.value })
                  }
                />
              </div>
            </div>
            <DialogFooter>
              <Button variant='outline' onClick={() => setPosDialogOpen(false)}>
                {t('common.cancel')}
              </Button>
              <Button
                disabled={savePosMut.isPending}
                onClick={() => savePosMut.mutate()}
              >
                {t('common.save')}
              </Button>
            </DialogFooter>
          </DialogContent>
        </Dialog>

        <ConfirmDialog
          open={!!deleteOrgTarget}
          onOpenChange={(o) => !o && setDeleteOrgTarget(null)}
          title={t('orgs.confirmDeleteOrgTitle')}
          desc={t('orgs.confirmDeleteOrgDesc', {
            name: deleteOrgTarget
              ? `[${deleteOrgTarget.code}] ${deleteOrgTarget.name}`
              : '',
            count: deleteOrgTarget?.total_user_count ?? '—',
          })}
          confirmText={t('common.delete')}
          destructive
          isLoading={deleteOrgMut.isPending}
          handleConfirm={() =>
            deleteOrgTarget && deleteOrgMut.mutate(deleteOrgTarget.id)
          }
        />

        <ConfirmDialog
          open={!!deletePosTarget}
          onOpenChange={(o) => !o && setDeletePosTarget(null)}
          title={t('orgs.confirmDeletePosTitle')}
          desc={t('common.dangerConfirmDesc', {
            name: deletePosTarget
              ? `${deletePosTarget.name} (${deletePosTarget.code})`
              : '',
          })}
          confirmText={t('common.delete')}
          destructive
          isLoading={deletePosMut.isPending}
          handleConfirm={() =>
            deletePosTarget && deletePosMut.mutate(deletePosTarget.id)
          }
        />
      </Main>
    </>
  )
}
