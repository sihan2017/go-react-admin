import { useMemo, useState } from 'react'
import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query'
import { createFileRoute, useNavigate } from '@tanstack/react-router'
import { useI18n } from '@/i18n'
import {
  Boxes,
  Database,
  Edit,
  HardDrive,
  Plus,
  Search,
  Trash2,
} from 'lucide-react'
import { toast } from 'sonner'
import { useAuthStore } from '@/stores/auth-store'
import { apiDelete, apiGet, apiPost, apiPut } from '@/lib/api-client'
import { Badge } from '@/components/ui/badge'
import { Button } from '@/components/ui/button'
import { Card, CardContent } from '@/components/ui/card'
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
import { Textarea } from '@/components/ui/textarea'
import { Header } from '@/components/layout/header'
import { Main } from '@/components/layout/main'
import { OrgTreeSelect } from '@/components/pickers/org-tree-select'
import { UserSelect } from '@/components/pickers/user-select'
import { QueryState } from '@/components/query-state'
import { TopBarActions } from '@/components/top-bar-actions'
import type { FieldDef, ModelDef } from './models'

export const Route = createFileRoute('/_authenticated/data')({
  component: DynamicDataWorkspace,
})

interface DynRecord {
  id: string
  model_name: string
  org_id?: string | null
  org_name?: string
  owner_id: string
  owner_name?: string
  data: Record<string, unknown>
  version: number
  created_at: string
  updated_at: string
}

function DynamicDataWorkspace() {
  const { t, locale } = useI18n()
  const qc = useQueryClient()
  const navigate = useNavigate()
  const userId = useAuthStore((s) => s.auth.user?.id)
  const revision = useAuthStore((s) => s.auth.revision)
  const canOpenStudio = useAuthStore((s) =>
    s.auth.pageAccess.includes('models')
  )

  const models = useQuery({
    queryKey: ['ledger-models', userId, revision],
    queryFn: () => apiGet<ModelDef[]>('/api/v1/dyn/_models'),
  })
  const publishedModels = models.data ?? []

  const urlModel =
    typeof window !== 'undefined'
      ? new URLSearchParams(window.location.search).get('model') || ''
      : ''

  const [modelNameState, setModelName] = useState(urlModel)
  const activeModel =
    publishedModels.find((m) => m.name === modelNameState) ?? publishedModels[0]
  const modelName = activeModel?.name ?? ''
  const endpointPrefix = activeModel?.id
    ? `api:dyn.${modelName}.${activeModel.id}`
    : ''
  const canCreate = useAuthStore((s) =>
    s.auth.hasPermission(`${endpointPrefix}.create`)
  )
  const canUpdate = useAuthStore((s) =>
    s.auth.hasPermission(`${endpointPrefix}.update`)
  )
  const canDelete = useAuthStore((s) =>
    s.auth.hasPermission(`${endpointPrefix}.delete`)
  )
  const canManageRows = canUpdate || canDelete
  const [keyword, setKeyword] = useState('')
  const [orgFilter, setOrgFilter] = useState('')
  const [enumFilterVal, setEnumFilterVal] = useState('')
  const [page, setPage] = useState(1)
  const [pageSize, setPageSize] = useState(15)

  const [sheetOpen, setSheetOpen] = useState(false)
  const [editingRecord, setEditingRecord] = useState<DynRecord | null>(null)
  const [formOrgId, setFormOrgId] = useState('')
  const [formData, setFormData] = useState<Record<string, unknown>>({})

  const firstEnumField = useMemo(
    () => activeModel?.fields.find((f) => f.type === 'enum') || null,
    [activeModel]
  )

  const enumFieldName = firstEnumField?.name ?? ''

  const queryParams = useMemo(() => {
    const p: Record<string, string | number> = { page, page_size: pageSize }
    if (keyword.trim()) p.keyword = keyword.trim()
    if (orgFilter) p.org_id = orgFilter
    if (enumFieldName && enumFilterVal) {
      p[`f_${enumFieldName}`] = enumFilterVal
    }
    return p
  }, [page, pageSize, keyword, orgFilter, enumFieldName, enumFilterVal])

  const records = useQuery({
    queryKey: [
      'dyn-records',
      modelName,
      activeModel?.id,
      userId,
      revision,
      queryParams,
    ],
    queryFn: () =>
      apiGet<{ model: ModelDef; items: DynRecord[]; total: number }>(
        `/api/v1/dyn/${modelName}`,
        queryParams
      ),
    enabled: !!modelName,
  })
  const { data: listResp, isLoading } = records

  const visibleFields = useMemo(() => {
    const fields = activeModel?.fields || listResp?.model?.fields || []
    const flagged = fields.filter((f) => f.show_in_list)
    return flagged.length > 0 ? flagged : fields.slice(0, 6)
  }, [activeModel, listResp])
  const tableColumns = visibleFields.length + 3 + Number(canManageRows)

  const createMut = useMutation({
    mutationFn: () =>
      apiPost<DynRecord>(`/api/v1/dyn/${modelName}`, {
        org_id: formOrgId || null,
        data: formData,
      }),
    onSuccess: () => {
      toast.success(t('dynData.recordCreated'))
      setSheetOpen(false)
      qc.invalidateQueries({ queryKey: ['dyn-records', modelName] })
      qc.invalidateQueries({ queryKey: ['meta-models'] })
    },
    onError: (err: Error) => toast.error(err.message),
  })

  const updateMut = useMutation({
    mutationFn: () =>
      apiPut<DynRecord>(`/api/v1/dyn/${modelName}/${editingRecord?.id}`, {
        org_id: formOrgId || '',
        data: formData,
      }),
    onSuccess: () => {
      toast.success(t('dynData.recordUpdated'))
      setSheetOpen(false)
      qc.invalidateQueries({ queryKey: ['dyn-records', modelName] })
    },
    onError: (err: Error) => toast.error(err.message),
  })

  const deleteMut = useMutation({
    mutationFn: (id: string) => apiDelete(`/api/v1/dyn/${modelName}/${id}`),
    onSuccess: () => {
      toast.success(t('dynData.recordDeleted'))
      qc.invalidateQueries({ queryKey: ['dyn-records', modelName] })
      qc.invalidateQueries({ queryKey: ['meta-models'] })
    },
    onError: (err: Error) => toast.error(err.message),
  })

  const openCreate = () => {
    setEditingRecord(null)
    setFormOrgId('')
    const init: Record<string, unknown> = {}
    for (const f of activeModel?.fields || []) {
      if (f.type === 'boolean') init[f.name] = false
    }
    setFormData(init)
    setSheetOpen(true)
  }

  const openEdit = (rec: DynRecord) => {
    setEditingRecord(rec)
    setFormOrgId(rec.org_id || '')
    setFormData({ ...rec.data })
    setSheetOpen(true)
  }

  const items = listResp?.items || []
  const total = listResp?.total || 0
  const totalPages = Math.max(1, Math.ceil(total / pageSize))

  const fieldLabel = (f: FieldDef) =>
    locale === 'en-US' && f.label_en ? f.label_en : f.label

  return (
    <>
      <Header fixed>
        <TopBarActions />
      </Header>

      <Main className='space-y-3'>
        <div className='flex flex-wrap items-center justify-between gap-2'>
          <div>
            <h1 className='text-xl font-bold tracking-tight'>
              {t('dynData.title')}
            </h1>
            <p className='text-xs text-muted-foreground'>
              {t('dynData.subtitle')}
            </p>
          </div>
          <div className='flex items-center gap-2'>
            {canOpenStudio && (
              <Button
                size='sm'
                variant='outline'
                onClick={() => navigate({ to: '/models' })}
              >
                <Boxes className='me-1.5 h-3.5 w-3.5' />
                {t('dynData.goStudio')}
              </Button>
            )}
            {canCreate && (
              <Button size='sm' onClick={openCreate}>
                <Plus className='me-1.5 h-3.5 w-3.5' />
                {t('dynData.createRecord')}
              </Button>
            )}
          </div>
        </div>

        {models.isLoading || models.error ? (
          <QueryState
            isLoading={models.isLoading}
            error={models.error}
            onRetry={() => void models.refetch()}
          />
        ) : publishedModels.length === 0 ? (
          <Card>
            <CardContent className='flex flex-col items-center justify-center gap-3 py-10 text-center'>
              <p className='text-sm text-muted-foreground'>
                {t('dynData.noModels')}
              </p>
            </CardContent>
          </Card>
        ) : (
          <>
            <div className='flex flex-wrap items-center gap-1.5'>
              {publishedModels.map((m) => {
                const active = m.name === modelName
                const title =
                  locale === 'en-US' && m.display_name_en
                    ? m.display_name_en
                    : m.display_name
                return (
                  <Button
                    key={m.name}
                    size='sm'
                    variant={active ? 'default' : 'outline'}
                    className='h-8 gap-1.5 text-xs'
                    onClick={() => {
                      setModelName(m.name)
                      setPage(1)
                      setEnumFilterVal('')
                    }}
                  >
                    {m.storage_strategy === 'table' ? (
                      <HardDrive className='h-3.5 w-3.5' />
                    ) : (
                      <Database className='h-3.5 w-3.5' />
                    )}
                    <span>{title}</span>
                  </Button>
                )
              })}
            </div>

            <Card>
              <CardContent className='space-y-3 pt-1'>
                <div className='flex flex-wrap items-center gap-2'>
                  <div className='relative min-w-52 flex-1'>
                    <Search className='absolute top-2.5 left-2.5 h-4 w-4 text-muted-foreground' />
                    <Input
                      value={keyword}
                      onChange={(e) => {
                        setKeyword(e.target.value)
                        setPage(1)
                      }}
                      placeholder={t('dynData.keywordPlaceholder')}
                      className='h-9 ps-8 text-xs'
                    />
                  </div>
                  <div className='w-52'>
                    <OrgTreeSelect
                      value={orgFilter}
                      onChange={(v) => {
                        setOrgFilter(v || '')
                        setPage(1)
                      }}
                      placeholder={t('dynData.allOrgs')}
                    />
                  </div>
                  {firstEnumField && (
                    <Select
                      value={enumFilterVal || '__all__'}
                      onValueChange={(v) => {
                        setEnumFilterVal(v === '__all__' ? '' : v)
                        setPage(1)
                      }}
                    >
                      <SelectTrigger className='h-9 w-40 text-xs'>
                        <SelectValue placeholder={fieldLabel(firstEnumField)} />
                      </SelectTrigger>
                      <SelectContent>
                        <SelectItem value='__all__'>
                          {t('common.all')} ({fieldLabel(firstEnumField)})
                        </SelectItem>
                        {(firstEnumField.enum_values || []).map((ev) => (
                          <SelectItem key={ev} value={ev}>
                            {ev}
                          </SelectItem>
                        ))}
                      </SelectContent>
                    </Select>
                  )}
                </div>

                <div className='overflow-x-auto rounded-md border'>
                  <table className='w-full text-xs'>
                    <thead className='bg-muted/50 text-muted-foreground'>
                      <tr>
                        {visibleFields.map((f) => (
                          <th
                            key={f.name}
                            className='px-3 py-2 text-left font-medium'
                          >
                            {fieldLabel(f)}
                          </th>
                        ))}
                        <th className='px-3 py-2 text-left font-medium'>
                          {t('dynData.orgCol')}
                        </th>
                        <th className='px-3 py-2 text-left font-medium'>
                          {t('dynData.ownerCol')}
                        </th>
                        <th className='px-3 py-2 text-left font-medium'>
                          {t('dynData.updatedCol')}
                        </th>
                        {canManageRows && (
                          <th className='px-3 py-2 text-right font-medium'>
                            {t('common.actions')}
                          </th>
                        )}
                      </tr>
                    </thead>
                    <tbody className='divide-y'>
                      {records.error ? (
                        <tr>
                          <td colSpan={tableColumns} className='px-3'>
                            <QueryState
                              error={records.error}
                              onRetry={() => void records.refetch()}
                            />
                          </td>
                        </tr>
                      ) : isLoading ? (
                        <tr>
                          <td
                            colSpan={tableColumns}
                            className='py-8 text-center text-muted-foreground'
                          >
                            {t('common.loading')}
                          </td>
                        </tr>
                      ) : items.length === 0 ? (
                        <tr>
                          <td
                            colSpan={tableColumns}
                            className='py-8 text-center text-muted-foreground'
                          >
                            {t('common.noResults')}
                          </td>
                        </tr>
                      ) : (
                        items.map((rec) => (
                          <tr key={rec.id} className='hover:bg-muted/30'>
                            {visibleFields.map((f) => {
                              const val = rec.data?.[f.name]
                              return (
                                <td key={f.name} className='px-3 py-2'>
                                  {f.type === 'boolean' ? (
                                    <Badge
                                      variant={val ? 'default' : 'secondary'}
                                      className='text-[10px]'
                                    >
                                      {val ? t('common.yes') : t('common.no')}
                                    </Badge>
                                  ) : f.type === 'enum' ? (
                                    <Badge
                                      variant='outline'
                                      className='font-mono text-[11px]'
                                    >
                                      {String(val ?? '—')}
                                    </Badge>
                                  ) : f.type === 'datetime' && val ? (
                                    <span className='font-mono text-muted-foreground'>
                                      {String(val).slice(0, 10)}
                                    </span>
                                  ) : (
                                    <span>
                                      {val !== undefined &&
                                      val !== null &&
                                      val !== ''
                                        ? String(val)
                                        : '—'}
                                    </span>
                                  )}
                                </td>
                              )
                            })}
                            <td className='px-3 py-2 text-muted-foreground'>
                              {rec.org_name || '—'}
                            </td>
                            <td className='px-3 py-2 text-muted-foreground'>
                              {rec.owner_name || rec.owner_id || '—'}
                            </td>
                            <td className='px-3 py-2 font-mono text-muted-foreground'>
                              {rec.updated_at?.slice(0, 10)}
                            </td>
                            {canManageRows && (
                              <td className='px-3 py-2 text-right'>
                                <div className='inline-flex items-center gap-1'>
                                  {canUpdate && (
                                    <Button
                                      size='icon'
                                      variant='ghost'
                                      className='h-7 w-7'
                                      aria-label={t('dynData.editRecord')}
                                      onClick={() => openEdit(rec)}
                                    >
                                      <Edit className='h-3.5 w-3.5' />
                                    </Button>
                                  )}
                                  {canDelete && (
                                    <Button
                                      size='icon'
                                      variant='ghost'
                                      className='h-7 w-7 text-destructive'
                                      aria-label={t('common.delete')}
                                      onClick={() => deleteMut.mutate(rec.id)}
                                    >
                                      <Trash2 className='h-3.5 w-3.5' />
                                    </Button>
                                  )}
                                </div>
                              </td>
                            )}
                          </tr>
                        ))
                      )}
                    </tbody>
                  </table>
                </div>

                <div className='flex flex-wrap items-center justify-between gap-2 text-xs text-muted-foreground'>
                  <span>
                    {t('common.pageInfo', { page, totalPages, total })}
                  </span>
                  <div className='flex items-center gap-2'>
                    <Select
                      value={String(pageSize)}
                      onValueChange={(v) => {
                        setPageSize(Number(v))
                        setPage(1)
                      }}
                    >
                      <SelectTrigger className='h-8 w-20 text-xs'>
                        <SelectValue />
                      </SelectTrigger>
                      <SelectContent>
                        <SelectItem value='15'>15</SelectItem>
                        <SelectItem value='30'>30</SelectItem>
                        <SelectItem value='50'>50</SelectItem>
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
          </>
        )}
      </Main>

      <Sheet open={sheetOpen} onOpenChange={setSheetOpen}>
        <SheetContent className='overflow-y-auto sm:max-w-lg'>
          <SheetHeader>
            <SheetTitle>
              {editingRecord
                ? t('dynData.editRecord')
                : t('dynData.createRecord')}
            </SheetTitle>
          </SheetHeader>

          <div className='space-y-3 px-4 py-2'>
            <div className='space-y-1'>
              <Label className='text-xs'>{t('dynData.orgCol')}</Label>
              <OrgTreeSelect
                value={formOrgId}
                onChange={(v) => setFormOrgId(v || '')}
              />
            </div>

            {(activeModel?.fields || []).map((f) => {
              const val = formData[f.name]
              return (
                <div key={f.name} className='space-y-1'>
                  <div className='flex items-center justify-between'>
                    <Label className='text-xs'>
                      {fieldLabel(f)}
                      {f.required && (
                        <span className='ms-1 text-destructive'>*</span>
                      )}
                    </Label>
                    {!editingRecord && f.default_expr && (
                      <Badge
                        variant='outline'
                        className='font-mono text-[10px]'
                      >
                        default: {f.default_expr}
                      </Badge>
                    )}
                  </div>

                  {f.type === 'text' ? (
                    <Textarea
                      rows={3}
                      value={String(val ?? '')}
                      onChange={(e) =>
                        setFormData({ ...formData, [f.name]: e.target.value })
                      }
                    />
                  ) : f.type === 'number' ? (
                    <Input
                      type='number'
                      value={
                        val !== undefined && val !== null ? String(val) : ''
                      }
                      onChange={(e) =>
                        setFormData({
                          ...formData,
                          [f.name]:
                            e.target.value === '' ? '' : Number(e.target.value),
                        })
                      }
                    />
                  ) : f.type === 'boolean' ? (
                    <div className='flex items-center gap-2 pt-1'>
                      <Switch
                        checked={Boolean(val)}
                        onCheckedChange={(c) =>
                          setFormData({ ...formData, [f.name]: c })
                        }
                      />
                    </div>
                  ) : f.type === 'datetime' ? (
                    <Input
                      type='date'
                      value={val ? String(val).slice(0, 10) : ''}
                      onChange={(e) =>
                        setFormData({ ...formData, [f.name]: e.target.value })
                      }
                    />
                  ) : f.type === 'enum' ? (
                    <Select
                      value={String(val ?? '')}
                      onValueChange={(v) =>
                        setFormData({ ...formData, [f.name]: v })
                      }
                    >
                      <SelectTrigger>
                        <SelectValue placeholder={f.default_expr || '...'} />
                      </SelectTrigger>
                      <SelectContent>
                        {(f.enum_values || []).map((ev) => (
                          <SelectItem key={ev} value={ev}>
                            {ev}
                          </SelectItem>
                        ))}
                      </SelectContent>
                    </Select>
                  ) : f.type === 'ref' && f.ref_target === 'org.user' ? (
                    <UserSelect
                      value={String(val ?? '')}
                      onChange={(v) =>
                        setFormData({ ...formData, [f.name]: v || '' })
                      }
                    />
                  ) : f.type === 'ref' &&
                    f.ref_target === 'org.organization' ? (
                    <OrgTreeSelect
                      value={String(val ?? '')}
                      onChange={(v) =>
                        setFormData({ ...formData, [f.name]: v || '' })
                      }
                    />
                  ) : (
                    <Input
                      value={String(val ?? '')}
                      placeholder={
                        !editingRecord && f.default_expr
                          ? `Auto: ${f.default_expr}`
                          : ''
                      }
                      onChange={(e) =>
                        setFormData({ ...formData, [f.name]: e.target.value })
                      }
                    />
                  )}
                </div>
              )
            })}
          </div>

          <SheetFooter className='px-4'>
            <Button variant='outline' onClick={() => setSheetOpen(false)}>
              {t('common.cancel')}
            </Button>
            <Button
              onClick={() =>
                editingRecord ? updateMut.mutate() : createMut.mutate()
              }
              disabled={
                createMut.isPending ||
                updateMut.isPending ||
                (editingRecord ? !canUpdate : !canCreate)
              }
            >
              {t('common.save')}
            </Button>
          </SheetFooter>
        </SheetContent>
      </Sheet>
    </>
  )
}
