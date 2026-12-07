import { useState } from 'react'
import { useMutation, useQuery } from '@tanstack/react-query'
import { createFileRoute } from '@tanstack/react-router'
import { useI18n } from '@/i18n'
import { CheckCircle2, FlaskConical, XCircle } from 'lucide-react'
import { toast } from 'sonner'
import { apiPost } from '@/lib/api-client'
import { Badge } from '@/components/ui/badge'
import { Button } from '@/components/ui/button'
import {
  Card,
  CardContent,
  CardDescription,
  CardHeader,
  CardTitle,
} from '@/components/ui/card'
import { Input } from '@/components/ui/input'
import { Label } from '@/components/ui/label'
import {
  Select,
  SelectContent,
  SelectItem,
  SelectTrigger,
  SelectValue,
} from '@/components/ui/select'
import { Header } from '@/components/layout/header'
import { Main } from '@/components/layout/main'
import { OrgTreeSelect } from '@/components/pickers/org-tree-select'
import { PermissionMultiSelect } from '@/components/pickers/permission-select'
import { UserSelect } from '@/components/pickers/user-select'
import { QueryState } from '@/components/query-state'
import { TopBarActions } from '@/components/top-bar-actions'
import { EndpointPreview } from '@/features/access/endpoint-preview'
import { catalogQuery } from '@/features/access/queries'

export const Route = createFileRoute('/_authenticated/simulator')({
  component: SimulatorPage,
})

interface SimResp {
  decision: {
    allowed: boolean
    reason: string
    matched_role?: string
    matched_rule?: string
    effective_data_scope?: string
    trace: Array<{ stage: string; passed: boolean; message: string }>
  }
  data_filter: {
    AllowAll: boolean
    SelfOnly: boolean
    OwnerID: string
    OrgIDs: string[] | null
    DataScope: string
  }
}

function SimulatorPage() {
  const { t } = useI18n()
  const catalog = useQuery(catalogQuery)
  const [simForm, setSimForm] = useState({
    kind: 'user',
    id: '',
    customSubjectId: 'copilot-agent',
    actor_id: '',
    scopes: [] as string[],
    allowed_resources: '',
    action: 'org:user:read',
    res_type: 'org.user',
    res_id: '',
    owner_id: '',
    org_id: '',
  })

  const permissions =
    catalog.data?.permissions.filter((entry) => entry.type === 'action') ?? []
  const resourceTypes = catalog.data?.resource_types ?? []

  const simMut = useMutation({
    mutationFn: () =>
      apiPost<SimResp>('/api/v1/authz/simulate', {
        principal: {
          kind: simForm.kind,
          id: simForm.kind === 'user' ? simForm.id : simForm.customSubjectId,
          scopes: simForm.scopes.length ? simForm.scopes : undefined,
          actor: simForm.actor_id
            ? { kind: 'user', id: simForm.actor_id }
            : undefined,
          constraints: {
            allowed_resources: simForm.allowed_resources
              ? simForm.allowed_resources
                  .split(',')
                  .map((s) => s.trim())
                  .filter(Boolean)
              : undefined,
          },
        },
        action: simForm.action,
        resource: {
          type: simForm.res_type,
          id: simForm.res_id,
          attrs: {
            ...(simForm.owner_id ? { owner_id: simForm.owner_id } : {}),
            ...(simForm.org_id ? { org_id: simForm.org_id } : {}),
          },
        },
      }),
    onError: (e: Error) => toast.error(e.message),
  })

  return (
    <>
      <Header fixed>
        <TopBarActions />
      </Header>

      <Main className='space-y-3'>
        <div>
          <h1 className='text-2xl font-bold tracking-tight'>
            {t('access.preview')}
          </h1>
          <p className='text-sm text-muted-foreground'>
            {t('access.previewHint')}
          </p>
        </div>

        <Card>
          <CardContent>
            <QueryState
              isLoading={catalog.isLoading}
              error={catalog.error}
              onRetry={() => void catalog.refetch()}
            >
              {catalog.data && <EndpointPreview catalog={catalog.data} />}
            </QueryState>
          </CardContent>
        </Card>

        <div className='max-w-4xl'>
          {catalog.data && (
            <details>
              <summary className='cursor-pointer p-2 text-sm font-medium'>
                {t('catalog.advancedCheck')}
              </summary>
              <Card>
                <CardHeader>
                  <CardTitle className='flex items-center gap-2 text-base'>
                    <FlaskConical className='h-4 w-4' />{' '}
                    {t('simulator.simTitle')}
                  </CardTitle>
                  <CardDescription>{t('simulator.subtitle')}</CardDescription>
                </CardHeader>
                <CardContent className='space-y-3'>
                  <div className='grid grid-cols-2 gap-3'>
                    <div className='grid gap-1'>
                      <Label className='text-xs'>
                        {t('simulator.principalKind')}
                      </Label>
                      <Select
                        value={simForm.kind}
                        onValueChange={(v) =>
                          setSimForm({ ...simForm, kind: v })
                        }
                      >
                        <SelectTrigger>
                          <SelectValue />
                        </SelectTrigger>
                        <SelectContent>
                          <SelectItem value='user'>user</SelectItem>
                          <SelectItem value='agent'>agent</SelectItem>
                          <SelectItem value='scoped_token'>
                            scoped_token
                          </SelectItem>
                          <SelectItem value='service'>service</SelectItem>
                        </SelectContent>
                      </Select>
                    </div>
                    <div className='grid gap-1'>
                      <Label className='text-xs'>
                        {t('simulator.principalUser')}
                      </Label>
                      {simForm.kind === 'user' ? (
                        <UserSelect
                          value={simForm.id || null}
                          onChange={(id) =>
                            setSimForm({ ...simForm, id: id || '' })
                          }
                        />
                      ) : (
                        <Input
                          value={simForm.customSubjectId}
                          onChange={(e) =>
                            setSimForm({
                              ...simForm,
                              customSubjectId: e.target.value,
                            })
                          }
                        />
                      )}
                    </div>
                  </div>

                  <div className='grid grid-cols-2 gap-3'>
                    <div className='grid gap-1'>
                      <Label className='text-xs'>
                        {t('simulator.actorUser')}
                      </Label>
                      <UserSelect
                        value={simForm.actor_id || null}
                        onChange={(id) =>
                          setSimForm({ ...simForm, actor_id: id || '' })
                        }
                      />
                    </div>
                    <div className='grid gap-1'>
                      <Label className='text-xs'>{t('simulator.action')}</Label>
                      <Select
                        value={simForm.action}
                        onValueChange={(v) =>
                          setSimForm({ ...simForm, action: v })
                        }
                      >
                        <SelectTrigger>
                          <SelectValue />
                        </SelectTrigger>
                        <SelectContent>
                          {permissions.map((p) => (
                            <SelectItem key={p.code} value={p.code}>
                              {p.name} ({p.code})
                            </SelectItem>
                          ))}
                        </SelectContent>
                      </Select>
                    </div>
                  </div>

                  <div className='grid grid-cols-2 gap-3'>
                    <div className='grid gap-1'>
                      <Label className='text-xs'>
                        {t('simulator.scopeCeiling')}
                      </Label>
                      <PermissionMultiSelect
                        value={simForm.scopes}
                        onChange={(scopes) =>
                          setSimForm({ ...simForm, scopes })
                        }
                      />
                    </div>
                    <div className='grid gap-1'>
                      <Label className='text-xs'>
                        {t('simulator.allowedResources')}
                      </Label>
                      <Input
                        placeholder='org.user:123'
                        value={simForm.allowed_resources}
                        onChange={(e) =>
                          setSimForm({
                            ...simForm,
                            allowed_resources: e.target.value,
                          })
                        }
                      />
                    </div>
                  </div>

                  <div className='grid grid-cols-2 gap-3'>
                    <div className='grid gap-1'>
                      <Label className='text-xs'>
                        {t('simulator.resourceType')}
                      </Label>
                      <Select
                        value={simForm.res_type}
                        onValueChange={(v) =>
                          setSimForm({ ...simForm, res_type: v })
                        }
                      >
                        <SelectTrigger>
                          <SelectValue />
                        </SelectTrigger>
                        <SelectContent>
                          {resourceTypes.map((rt) => (
                            <SelectItem key={rt.name} value={rt.name}>
                              {rt.display_name} ({rt.name})
                            </SelectItem>
                          ))}
                        </SelectContent>
                      </Select>
                    </div>
                    <div className='grid gap-1'>
                      <Label className='text-xs'>
                        {t('simulator.resourceOrg')}
                      </Label>
                      <OrgTreeSelect
                        value={simForm.org_id || null}
                        onChange={(id) =>
                          setSimForm({ ...simForm, org_id: id || '' })
                        }
                      />
                    </div>
                  </div>

                  <div className='grid grid-cols-2 gap-3'>
                    <div className='grid gap-1'>
                      <Label className='text-xs'>
                        {t('simulator.resourceId')}
                      </Label>
                      <Input
                        placeholder='123'
                        value={simForm.res_id}
                        onChange={(e) =>
                          setSimForm({ ...simForm, res_id: e.target.value })
                        }
                      />
                    </div>
                    <div className='grid gap-1'>
                      <Label className='text-xs'>
                        {t('simulator.ownerId')}
                      </Label>
                      <UserSelect
                        value={simForm.owner_id || null}
                        onChange={(id) =>
                          setSimForm({ ...simForm, owner_id: id || '' })
                        }
                      />
                    </div>
                  </div>

                  <Button
                    className='w-full'
                    onClick={() => simMut.mutate()}
                    disabled={simMut.isPending}
                  >
                    {t('simulator.runSim')}
                  </Button>

                  {simMut.data && (
                    <div className='space-y-2 rounded-md border bg-muted/30 p-3 text-sm'>
                      <div className='flex items-center justify-between'>
                        <div className='flex items-center gap-2 font-semibold'>
                          {simMut.data.decision.allowed ? (
                            <CheckCircle2 className='h-5 w-5 text-emerald-600' />
                          ) : (
                            <XCircle className='h-5 w-5 text-destructive' />
                          )}
                          {simMut.data.decision.allowed
                            ? t('simulator.allowLabel')
                            : t('simulator.denyLabel')}
                        </div>
                        {simMut.data.decision.effective_data_scope && (
                          <Badge variant='outline'>
                            Scope: {simMut.data.decision.effective_data_scope}
                          </Badge>
                        )}
                      </div>
                      <div className='text-xs text-muted-foreground'>
                        {simMut.data.decision.reason}
                      </div>
                      <div className='space-y-1 pt-1'>
                        {simMut.data.decision.trace.map((st, idx) => (
                          <div
                            key={idx}
                            className='flex items-center justify-between gap-2 rounded bg-background px-2 py-1 text-xs'
                          >
                            <span className='font-mono'>{st.stage}</span>
                            <span
                              className={
                                st.passed
                                  ? 'text-emerald-600'
                                  : 'text-destructive'
                              }
                            >
                              {st.message}
                            </span>
                          </div>
                        ))}
                      </div>
                    </div>
                  )}
                </CardContent>
              </Card>
            </details>
          )}
        </div>
      </Main>
    </>
  )
}
