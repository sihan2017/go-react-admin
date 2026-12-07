import { useState } from 'react'
import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query'
import { createFileRoute, useNavigate } from '@tanstack/react-router'
import { useI18n } from '@/i18n'
import {
  Boxes,
  Code2,
  Copy,
  Database,
  ExternalLink,
  HardDrive,
  Plus,
  Rocket,
  Save,
  ShieldAlert,
  Trash2,
} from 'lucide-react'
import { toast } from 'sonner'
import { useAuthStore } from '@/stores/auth-store'
import { apiDelete, apiGet, apiPost, apiPut } from '@/lib/api-client'
import { Badge } from '@/components/ui/badge'
import { Button } from '@/components/ui/button'
import {
  Card,
  CardContent,
  CardDescription,
  CardHeader,
  CardTitle,
} from '@/components/ui/card'
import { Checkbox } from '@/components/ui/checkbox'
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
import { Header } from '@/components/layout/header'
import { Main } from '@/components/layout/main'
import { TopBarActions } from '@/components/top-bar-actions'

export const Route = createFileRoute('/_authenticated/models')({
  component: ModelsPage,
})

export interface FieldDef {
  name: string
  label: string
  label_en?: string
  type: 'string' | 'text' | 'number' | 'boolean' | 'datetime' | 'enum' | 'ref'
  required: boolean
  indexed: boolean
  unique: boolean
  searchable: boolean
  show_in_list: boolean
  default_expr?: string
  enum_values?: string[]
  ref_target?: string
}

export interface ValidationRule {
  name: string
  expression: string
  message: string
}

export interface ModelDef {
  id?: string
  name: string
  display_name: string
  display_name_en?: string
  description?: string
  icon?: string
  storage_strategy: 'jsonb' | 'table'
  table_name?: string
  version?: number
  status?: 'draft' | 'published'
  expose_menu?: boolean
  record_count?: number
  fields: FieldDef[]
  validations?: ValidationRule[]
}

const EMPTY_MODEL: ModelDef = {
  name: '',
  display_name: '',
  display_name_en: '',
  description: '',
  storage_strategy: 'jsonb',
  status: 'draft',
  expose_menu: true,
  fields: [
    {
      name: 'code',
      label: '业务编码',
      type: 'string',
      required: true,
      indexed: true,
      unique: true,
      searchable: true,
      show_in_list: true,
      default_expr: 'seq("MOD")',
    },
    {
      name: 'title',
      label: '名称',
      type: 'string',
      required: true,
      indexed: true,
      unique: false,
      searchable: true,
      show_in_list: true,
    },
  ],
  validations: [],
}

function ModelsPage() {
  const { t, locale } = useI18n()
  const { hasPermission: can, pageAccess } = useAuthStore((state) => state.auth)
  const canManage = can('ui:models:manage')
  const canCreate = canManage && can('api:meta.model.create')
  const canEdit = canManage && can('api:meta.model.update')
  const canReadDetail = can('api:meta.model.detail')
  const canReadDDL = can('api:meta.model.ddl')
  const qc = useQueryClient()
  const navigate = useNavigate()

  const { data: models = [] } = useQuery({
    queryKey: ['meta-models'],
    queryFn: async () =>
      (await apiGet<ModelDef[] | null>('/api/v1/meta/models')) ?? [],
  })

  const [selectedName, setSelectedName] = useState<string>('')
  const [draftOverride, setDraftOverride] = useState<ModelDef | null>(null)
  const [isNew, setIsNew] = useState(false)

  const resolvedName = selectedName || models[0]?.name || ''
  const { data: detail, isFetching: detailLoading } = useQuery({
    queryKey: ['meta-model-detail', resolvedName],
    queryFn: () => apiGet<ModelDef>(`/api/v1/meta/models/${resolvedName}`),
    enabled: !isNew && !!resolvedName && canReadDetail,
  })
  const summary = models.find((model) => model.name === resolvedName)
  const draft = draftOverride ?? detail ?? summary ?? EMPTY_MODEL
  const showForm = isNew || (canReadDetail && !!detail)
  const canSave = isNew ? canCreate : canEdit && showForm
  const showDDL = !isNew && !!resolvedName && canReadDDL

  const setDraft = (updater: ModelDef | ((prev: ModelDef) => ModelDef)) => {
    setDraftOverride(typeof updater === 'function' ? updater(draft) : updater)
  }

  const { data: ddlResp } = useQuery({
    queryKey: ['meta-ddl', resolvedName],
    queryFn: () =>
      apiGet<{ ddl: string }>(`/api/v1/meta/models/${resolvedName}/ddl`),
    enabled: showDDL,
  })

  const saveDraft = () =>
    isNew
      ? apiPost<ModelDef>('/api/v1/meta/models', draft)
      : apiPut<ModelDef>(`/api/v1/meta/models/${resolvedName}`, draft)

  const refreshModel = (model: ModelDef) => {
    setIsNew(false)
    setSelectedName(model.name)
    setDraftOverride(null)
    qc.setQueryData(['meta-model-detail', model.name], model)
    void qc.invalidateQueries({ queryKey: ['meta-models'] })
    void qc.invalidateQueries({ queryKey: ['meta-ddl', model.name] })
    if (model.status === 'published') {
      void qc.invalidateQueries({ queryKey: ['ledger-models'] })
      void qc.invalidateQueries({ queryKey: ['authz-catalog'] })
    }
  }

  const saveMut = useMutation({
    mutationFn: saveDraft,
    onSuccess: (saved) => {
      toast.success(t('meta.savedToast'))
      refreshModel(saved)
    },
    onError: (err: Error) => toast.error(err.message),
  })

  const publishMut = useMutation({
    mutationFn: async () => {
      let name = resolvedName
      if (isNew || draftOverride) {
        const saved = await saveDraft()
        refreshModel(saved)
        name = saved.name
      }
      return apiPost<ModelDef>(`/api/v1/meta/models/${name}/publish`, {})
    },
    onSuccess: (model) => {
      toast.success(t('meta.publishedToast', { name: model.name }))
      refreshModel(model)
      void qc.invalidateQueries({ queryKey: ['permissions'] })
      void useAuthStore.getState().auth.hydrate(true)
    },
    onError: (err: Error) => toast.error(err.message),
  })

  const materializeMut = useMutation({
    mutationFn: () =>
      apiPost<{ model: ModelDef; migrated_rows: number }>(
        `/api/v1/meta/models/${draft.name}/materialize`,
        {}
      ),
    onSuccess: (res) => {
      toast.success(t('meta.materializedToast', { rows: res.migrated_rows }))
      refreshModel(res.model)
    },
    onError: (err: Error) => toast.error(err.message),
  })

  const deleteMut = useMutation({
    mutationFn: () => apiDelete(`/api/v1/meta/models/${draft.name}`),
    onSuccess: () => {
      toast.success(t('meta.deletedToast'))
      setSelectedName('')
      setIsNew(false)
      setDraftOverride(null)
      qc.setQueryData<ModelDef[]>(['meta-models'], (current) =>
        current?.filter((model) => model.name !== draft.name)
      )
      qc.removeQueries({ queryKey: ['meta-model-detail', draft.name] })
      qc.removeQueries({ queryKey: ['meta-ddl', draft.name] })
      void qc.invalidateQueries({ queryKey: ['meta-models'] })
      void qc.invalidateQueries({ queryKey: ['ledger-models'] })
      void qc.invalidateQueries({ queryKey: ['authz-catalog'] })
      void useAuthStore.getState().auth.hydrate(true)
    },
    onError: (err: Error) => toast.error(err.message),
  })

  const updateField = (idx: number, patch: Partial<FieldDef>) => {
    setDraft((prev) => {
      const next = [...prev.fields]
      next[idx] = { ...next[idx], ...patch }
      return { ...prev, fields: next }
    })
  }

  const addField = () => {
    setDraft((prev) => ({
      ...prev,
      fields: [
        ...prev.fields,
        {
          name: `field_${prev.fields.length + 1}`,
          label: `扩展字段 ${prev.fields.length + 1}`,
          type: 'string',
          required: false,
          indexed: false,
          unique: false,
          searchable: true,
          show_in_list: true,
        },
      ],
    }))
  }

  const removeField = (idx: number) => {
    setDraft((prev) => ({
      ...prev,
      fields: prev.fields.filter((_, i) => i !== idx),
    }))
  }

  const addRule = () => {
    setDraft((prev) => ({
      ...prev,
      validations: [
        ...(prev.validations || []),
        {
          name: `rule_${(prev.validations?.length || 0) + 1}`,
          expression: 'true',
          message: '业务校验规则未通过',
        },
      ],
    }))
  }

  return (
    <>
      <Header fixed>
        <TopBarActions />
      </Header>

      <Main className='space-y-3'>
        <div className='flex flex-wrap items-center justify-between gap-2'>
          <div>
            <h1 className='text-xl font-bold tracking-tight'>
              {t('meta.title')}
            </h1>
          </div>
          {canCreate && (
            <Button
              size='sm'
              onClick={() => {
                setIsNew(true)
                setSelectedName('')
                setDraftOverride(structuredClone(EMPTY_MODEL))
              }}
            >
              <Plus className='me-1.5 h-4 w-4' />
              {t('meta.createModelBtn')}
            </Button>
          )}
        </div>

        <div className='grid gap-3 lg:grid-cols-12'>
          <Card className='lg:col-span-4 xl:col-span-3'>
            <CardHeader className='pb-2'>
              <CardTitle className='flex items-center gap-2 text-sm'>
                <Boxes className='h-4 w-4 text-primary' />
                {t('meta.modelListTitle')} ({models.length})
              </CardTitle>
            </CardHeader>
            <CardContent className='space-y-1.5'>
              {models.map((m) => {
                const active = !isNew && m.name === resolvedName
                const title =
                  locale === 'en-US' && m.display_name_en
                    ? m.display_name_en
                    : m.display_name
                return (
                  <button
                    key={m.name}
                    type='button'
                    onClick={() => {
                      setIsNew(false)
                      setSelectedName(m.name)
                      setDraftOverride(null)
                    }}
                    className={`w-full rounded-md border p-2.5 text-left transition ${
                      active
                        ? 'border-primary bg-primary/5'
                        : 'hover:bg-muted/60'
                    }`}
                  >
                    <div className='flex items-center justify-between gap-1'>
                      <span className='truncate text-sm font-semibold'>
                        {title}
                      </span>
                      <Badge
                        variant={
                          m.status === 'published' ? 'default' : 'secondary'
                        }
                        className='text-[10px]'
                      >
                        {m.status} v{m.version || 1}
                      </Badge>
                    </div>
                    <div className='mt-1 flex flex-wrap items-center justify-between gap-1 text-[11px] text-muted-foreground'>
                      <span className='font-mono'>dyn.{m.name}</span>
                      <div className='flex items-center gap-1'>
                        <Badge
                          variant='outline'
                          className='px-1 py-0 font-mono text-[10px]'
                        >
                          {m.storage_strategy === 'table' ? (
                            <span className='flex items-center gap-0.5'>
                              <HardDrive className='h-2.5 w-2.5' /> table
                            </span>
                          ) : (
                            <span className='flex items-center gap-0.5'>
                              <Database className='h-2.5 w-2.5' /> jsonb
                            </span>
                          )}
                        </Badge>
                        <span>{m.record_count ?? 0}</span>
                      </div>
                    </div>
                  </button>
                )
              })}
            </CardContent>
          </Card>

          {(isNew || !!resolvedName) && (
            <Card className='lg:col-span-8 xl:col-span-9'>
              <CardHeader className='flex flex-row flex-wrap items-start justify-between gap-2 pb-2'>
                <div>
                  <CardTitle className='text-sm'>
                    {isNew
                      ? t('meta.createModelBtn')
                      : `${draft.display_name || draft.name} (dyn.${draft.name})`}
                  </CardTitle>
                  <CardDescription className='text-xs'>
                    {draft.storage_strategy === 'table'
                      ? `${t('meta.strategyTable')}: ${draft.table_name || `dyn_t_${draft.name}`}`
                      : t('meta.strategyJsonb')}
                  </CardDescription>
                </div>
                <div className='flex flex-wrap items-center gap-1.5'>
                  {!isNew &&
                    draft.status === 'published' &&
                    pageAccess.includes('dyn_data') &&
                    can(`dyn.${draft.name}:read`) && (
                      <Button
                        size='sm'
                        variant='outline'
                        onClick={() =>
                          navigate({
                            to: '/data',
                            search: { model: draft.name } as never,
                          })
                        }
                      >
                        <ExternalLink className='me-1 h-3.5 w-3.5' />
                        {t('meta.openDataBtn')}
                      </Button>
                    )}
                  {canSave && (
                    <Button
                      size='sm'
                      variant='outline'
                      onClick={() => saveMut.mutate()}
                      disabled={saveMut.isPending || publishMut.isPending}
                    >
                      <Save className='me-1 h-3.5 w-3.5' />
                      {t('meta.saveBtn')}
                    </Button>
                  )}
                  {canManage && can('api:meta.model.publish') && (
                    <Button
                      size='sm'
                      onClick={() => publishMut.mutate()}
                      disabled={
                        publishMut.isPending ||
                        saveMut.isPending ||
                        ((isNew || !!draftOverride) && !canSave)
                      }
                    >
                      <Rocket className='me-1 h-3.5 w-3.5' />
                      {t('meta.publishBtn')}
                    </Button>
                  )}
                  {canManage &&
                    can('api:meta.model.materialize') &&
                    !isNew &&
                    draft.storage_strategy === 'jsonb' && (
                      <Button
                        size='sm'
                        variant='secondary'
                        onClick={() => materializeMut.mutate()}
                        disabled={materializeMut.isPending || !!draftOverride}
                      >
                        <HardDrive className='me-1 h-3.5 w-3.5' />
                        {t('meta.materializeBtn')}
                      </Button>
                    )}
                  {canManage &&
                    can('api:meta.model.delete') &&
                    !isNew &&
                    (draft.record_count ?? 0) === 0 && (
                      <Button
                        size='sm'
                        variant='destructive'
                        aria-label={t('meta.deleteBtn')}
                        onClick={() => deleteMut.mutate()}
                        disabled={deleteMut.isPending}
                      >
                        <Trash2 className='h-3.5 w-3.5' />
                      </Button>
                    )}
                </div>
              </CardHeader>

              <CardContent className='space-y-3'>
                {showForm && (
                  <fieldset
                    disabled={!canSave}
                    className='grid gap-2.5 sm:grid-cols-2 lg:grid-cols-4'
                  >
                    <div className='space-y-1'>
                      <Label className='text-xs'>{t('meta.modelName')}</Label>
                      <Input
                        value={draft.name}
                        disabled={!isNew}
                        placeholder='sales_order'
                        className='h-8 font-mono text-xs'
                        onChange={(e) =>
                          setDraft({ ...draft, name: e.target.value })
                        }
                      />
                    </div>
                    <div className='space-y-1'>
                      <Label className='text-xs'>{t('meta.displayName')}</Label>
                      <Input
                        value={draft.display_name}
                        className='h-8 text-xs'
                        onChange={(e) =>
                          setDraft({ ...draft, display_name: e.target.value })
                        }
                      />
                    </div>
                    <div className='space-y-1'>
                      <Label className='text-xs'>
                        {t('meta.displayNameEn')}
                      </Label>
                      <Input
                        value={draft.display_name_en || ''}
                        className='h-8 text-xs'
                        onChange={(e) =>
                          setDraft({
                            ...draft,
                            display_name_en: e.target.value,
                          })
                        }
                      />
                    </div>
                    <div className='space-y-1'>
                      <Label className='text-xs'>
                        {t('meta.storageStrategy')}
                      </Label>
                      <Select
                        value={draft.storage_strategy}
                        disabled={!isNew}
                        onValueChange={(v) =>
                          setDraft({
                            ...draft,
                            storage_strategy: v as 'jsonb' | 'table',
                          })
                        }
                      >
                        <SelectTrigger className='h-8 text-xs'>
                          <SelectValue />
                        </SelectTrigger>
                        <SelectContent>
                          <SelectItem value='jsonb'>
                            {t('meta.strategyJsonb')}
                          </SelectItem>
                          <SelectItem value='table'>
                            {t('meta.strategyTable')}
                          </SelectItem>
                        </SelectContent>
                      </Select>
                    </div>
                    <div className='space-y-1 sm:col-span-2 lg:col-span-4'>
                      <Label className='text-xs'>{t('meta.description')}</Label>
                      <Input
                        value={draft.description || ''}
                        className='h-8 text-xs'
                        onChange={(e) =>
                          setDraft({ ...draft, description: e.target.value })
                        }
                      />
                    </div>
                  </fieldset>
                )}
                {canReadDetail && !isNew && detailLoading && !detail && (
                  <p className='text-xs text-muted-foreground'>
                    {t('common.loading')}
                  </p>
                )}
                {(showForm || showDDL) && (
                  <Tabs
                    key={showForm ? 'details' : 'ddl-only'}
                    defaultValue={showForm ? 'fields' : 'ddl'}
                  >
                    <TabsList className='h-8'>
                      {showForm && (
                        <>
                          <TabsTrigger value='fields' className='text-xs'>
                            {t('meta.fieldsTab')} ({draft.fields.length})
                          </TabsTrigger>
                          <TabsTrigger value='rules' className='text-xs'>
                            {t('meta.rulesTab')} (
                            {draft.validations?.length || 0})
                          </TabsTrigger>
                        </>
                      )}
                      {showDDL && (
                        <TabsTrigger value='ddl' className='text-xs'>
                          {t('meta.ddlTab')}
                        </TabsTrigger>
                      )}
                    </TabsList>

                    {showForm && (
                      <>
                        <TabsContent value='fields' className='pt-2'>
                          <fieldset disabled={!canSave} className='space-y-2'>
                            <div className='flex flex-wrap items-center justify-between gap-2'>
                              <p className='text-[11px] text-muted-foreground'>
                                {t('meta.exprHint')}
                              </p>
                              <Button
                                size='sm'
                                variant='outline'
                                className='h-7 text-xs'
                                onClick={addField}
                              >
                                <Plus className='me-1 h-3.5 w-3.5' />
                                {t('meta.addField')}
                              </Button>
                            </div>

                            <div className='overflow-x-auto rounded-md border'>
                              <table className='w-full text-xs'>
                                <thead className='bg-muted/50 text-muted-foreground'>
                                  <tr>
                                    <th className='px-2 py-1.5 text-left'>
                                      {t('meta.fieldName')}
                                    </th>
                                    <th className='px-2 py-1.5 text-left'>
                                      {t('meta.fieldLabel')}
                                    </th>
                                    <th className='px-2 py-1.5 text-left'>
                                      {t('meta.fieldType')}
                                    </th>
                                    <th className='px-2 py-1.5 text-left'>
                                      {t('meta.defaultExpr')}
                                    </th>
                                    <th className='px-2 py-1.5 text-left'>
                                      {t('meta.enumValues')} /{' '}
                                      {t('meta.refTarget')}
                                    </th>
                                    <th className='px-2 py-1.5 text-center'>
                                      {t('meta.required')}
                                    </th>
                                    <th className='px-2 py-1.5 text-center'>
                                      {t('meta.unique')}
                                    </th>
                                    <th className='px-2 py-1.5 text-center'>
                                      {t('meta.showInList')}
                                    </th>
                                    <th className='px-2 py-1.5 text-right' />
                                  </tr>
                                </thead>
                                <tbody className='divide-y'>
                                  {draft.fields.map((f, idx) => (
                                    <tr key={idx} className='hover:bg-muted/20'>
                                      <td className='p-1.5'>
                                        <Input
                                          value={f.name}
                                          className='h-7 w-28 font-mono text-xs'
                                          onChange={(e) =>
                                            updateField(idx, {
                                              name: e.target.value,
                                            })
                                          }
                                        />
                                      </td>
                                      <td className='p-1.5'>
                                        <Input
                                          value={f.label}
                                          className='h-7 w-28 text-xs'
                                          onChange={(e) =>
                                            updateField(idx, {
                                              label: e.target.value,
                                            })
                                          }
                                        />
                                      </td>
                                      <td className='p-1.5'>
                                        <Select
                                          value={f.type}
                                          onValueChange={(v) =>
                                            updateField(idx, {
                                              type: v as FieldDef['type'],
                                            })
                                          }
                                        >
                                          <SelectTrigger className='h-7 w-26 text-xs'>
                                            <SelectValue />
                                          </SelectTrigger>
                                          <SelectContent>
                                            <SelectItem value='string'>
                                              string
                                            </SelectItem>
                                            <SelectItem value='text'>
                                              text
                                            </SelectItem>
                                            <SelectItem value='number'>
                                              number
                                            </SelectItem>
                                            <SelectItem value='boolean'>
                                              boolean
                                            </SelectItem>
                                            <SelectItem value='datetime'>
                                              datetime
                                            </SelectItem>
                                            <SelectItem value='enum'>
                                              enum
                                            </SelectItem>
                                            <SelectItem value='ref'>
                                              ref
                                            </SelectItem>
                                          </SelectContent>
                                        </Select>
                                      </td>
                                      <td className='p-1.5'>
                                        <Input
                                          value={f.default_expr || ''}
                                          placeholder='seq("PRE") / "val"'
                                          className='h-7 w-32 font-mono text-xs'
                                          onChange={(e) =>
                                            updateField(idx, {
                                              default_expr: e.target.value,
                                            })
                                          }
                                        />
                                      </td>
                                      <td className='p-1.5'>
                                        {f.type === 'enum' ? (
                                          <Input
                                            value={(f.enum_values || []).join(
                                              ','
                                            )}
                                            placeholder='a,b,c'
                                            className='h-7 w-36 font-mono text-xs'
                                            onChange={(e) =>
                                              updateField(idx, {
                                                enum_values: e.target.value
                                                  .split(',')
                                                  .map((s) => s.trim())
                                                  .filter(Boolean),
                                              })
                                            }
                                          />
                                        ) : f.type === 'ref' ? (
                                          <Select
                                            value={f.ref_target || 'org.user'}
                                            onValueChange={(v) =>
                                              updateField(idx, {
                                                ref_target: v,
                                              })
                                            }
                                          >
                                            <SelectTrigger className='h-7 w-36 font-mono text-xs'>
                                              <SelectValue />
                                            </SelectTrigger>
                                            <SelectContent>
                                              <SelectItem value='org.user'>
                                                org.user
                                              </SelectItem>
                                              <SelectItem value='org.organization'>
                                                org.organization
                                              </SelectItem>
                                              <SelectItem value='dyn.customer'>
                                                dyn.customer
                                              </SelectItem>
                                            </SelectContent>
                                          </Select>
                                        ) : (
                                          <span className='text-muted-foreground'>
                                            —
                                          </span>
                                        )}
                                      </td>
                                      <td className='p-1.5 text-center'>
                                        <Checkbox
                                          checked={f.required}
                                          onCheckedChange={(c) =>
                                            updateField(idx, { required: !!c })
                                          }
                                        />
                                      </td>
                                      <td className='p-1.5 text-center'>
                                        <Checkbox
                                          checked={f.unique}
                                          onCheckedChange={(c) =>
                                            updateField(idx, {
                                              unique: !!c,
                                              indexed: !!c || f.indexed,
                                            })
                                          }
                                        />
                                      </td>
                                      <td className='p-1.5 text-center'>
                                        <Checkbox
                                          checked={f.show_in_list}
                                          onCheckedChange={(c) =>
                                            updateField(idx, {
                                              show_in_list: !!c,
                                            })
                                          }
                                        />
                                      </td>
                                      <td className='p-1.5 text-right'>
                                        <Button
                                          size='icon'
                                          variant='ghost'
                                          className='h-7 w-7 text-destructive'
                                          onClick={() => removeField(idx)}
                                          disabled={draft.fields.length <= 1}
                                        >
                                          <Trash2 className='h-3.5 w-3.5' />
                                        </Button>
                                      </td>
                                    </tr>
                                  ))}
                                </tbody>
                              </table>
                            </div>
                          </fieldset>
                        </TabsContent>

                        <TabsContent value='rules' className='pt-2'>
                          <fieldset disabled={!canSave} className='space-y-2'>
                            <div className='flex items-center justify-between'>
                              <div className='flex items-center gap-1.5 text-xs text-muted-foreground'>
                                <ShieldAlert className='h-4 w-4 text-amber-500' />
                                <span>{t('meta.exprHint')}</span>
                              </div>
                              <Button
                                size='sm'
                                variant='outline'
                                className='h-7 text-xs'
                                onClick={addRule}
                              >
                                <Plus className='me-1 h-3.5 w-3.5' />
                                {t('meta.addRule')}
                              </Button>
                            </div>
                            <div className='space-y-2'>
                              {(draft.validations || []).map((rule, idx) => (
                                <div
                                  key={idx}
                                  className='grid gap-2 rounded-md border p-2.5 sm:grid-cols-12'
                                >
                                  <div className='sm:col-span-3'>
                                    <Label className='text-[11px]'>
                                      {t('meta.ruleName')}
                                    </Label>
                                    <Input
                                      value={rule.name}
                                      className='mt-1 h-7 font-mono text-xs'
                                      onChange={(e) => {
                                        const next = [
                                          ...(draft.validations || []),
                                        ]
                                        next[idx] = {
                                          ...next[idx],
                                          name: e.target.value,
                                        }
                                        setDraft({
                                          ...draft,
                                          validations: next,
                                        })
                                      }}
                                    />
                                  </div>
                                  <div className='sm:col-span-4'>
                                    <Label className='text-[11px]'>
                                      {t('meta.ruleExpr')}
                                    </Label>
                                    <Input
                                      value={rule.expression}
                                      className='mt-1 h-7 font-mono text-xs'
                                      onChange={(e) => {
                                        const next = [
                                          ...(draft.validations || []),
                                        ]
                                        next[idx] = {
                                          ...next[idx],
                                          expression: e.target.value,
                                        }
                                        setDraft({
                                          ...draft,
                                          validations: next,
                                        })
                                      }}
                                    />
                                  </div>
                                  <div className='sm:col-span-4'>
                                    <Label className='text-[11px]'>
                                      {t('meta.ruleMsg')}
                                    </Label>
                                    <Input
                                      value={rule.message}
                                      className='mt-1 h-7 text-xs'
                                      onChange={(e) => {
                                        const next = [
                                          ...(draft.validations || []),
                                        ]
                                        next[idx] = {
                                          ...next[idx],
                                          message: e.target.value,
                                        }
                                        setDraft({
                                          ...draft,
                                          validations: next,
                                        })
                                      }}
                                    />
                                  </div>
                                  <div className='flex items-end justify-end sm:col-span-1'>
                                    <Button
                                      size='icon'
                                      variant='ghost'
                                      className='h-7 w-7 text-destructive'
                                      onClick={() =>
                                        setDraft({
                                          ...draft,
                                          validations: (
                                            draft.validations || []
                                          ).filter((_, i) => i !== idx),
                                        })
                                      }
                                    >
                                      <Trash2 className='h-3.5 w-3.5' />
                                    </Button>
                                  </div>
                                </div>
                              ))}
                            </div>
                          </fieldset>
                        </TabsContent>
                      </>
                    )}

                    {showDDL && (
                      <TabsContent value='ddl' className='space-y-2 pt-2'>
                        <div className='flex items-center justify-between'>
                          <div className='flex items-center gap-1.5 text-xs text-muted-foreground'>
                            <Code2 className='h-4 w-4' />
                            <span className='font-mono'>
                              dyn_t_{draft.name || 'model'} · API: /api/v1/dyn/
                              {draft.name || 'model'}
                            </span>
                          </div>
                          <Button
                            size='sm'
                            variant='outline'
                            className='h-7 text-xs'
                            disabled={!ddlResp?.ddl}
                            onClick={() => {
                              navigator.clipboard.writeText(ddlResp?.ddl || '')
                              toast.success(t('common.copied'))
                            }}
                          >
                            <Copy className='me-1 h-3.5 w-3.5' />
                            {t('meta.copySql')}
                          </Button>
                        </div>
                        <pre className='max-h-72 overflow-auto rounded-md border bg-muted/40 p-3 font-mono text-xs'>
                          {ddlResp?.ddl || t('common.noData')}
                        </pre>
                      </TabsContent>
                    )}
                  </Tabs>
                )}
              </CardContent>
            </Card>
          )}
        </div>
      </Main>
    </>
  )
}
