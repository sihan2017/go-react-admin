import { useState } from 'react'
import { useMutation } from '@tanstack/react-query'
import { useI18n } from '@/i18n'
import { apiPost } from '@/lib/api-client'
import { Badge } from '@/components/ui/badge'
import { Button } from '@/components/ui/button'
import { Label } from '@/components/ui/label'
import {
  Select,
  SelectContent,
  SelectItem,
  SelectTrigger,
  SelectValue,
} from '@/components/ui/select'
import { OrgTreeSelect } from '@/components/pickers/org-tree-select'
import { UserSelect } from '@/components/pickers/user-select'
import { QueryState } from '@/components/query-state'
import { catalogTitle } from './labels'
import { type Catalog, type FieldAccessMap, type Policy } from './types'

interface PreviewResult {
  admitted: boolean
  record_allowed?: boolean
  scope_count: number
  fields: FieldAccessMap
  binding_ids: string[]
  scopes: {
    binding_ids: string[]
    all: boolean
    org_ids?: string[]
    user_ids?: string[]
    owner_ids?: string[]
  }[]
}

export function EndpointPreview({
  catalog,
  draft,
}: {
  catalog: Catalog
  draft?: { roleID: string; policy: Policy }
}) {
  const { t } = useI18n()
  const [subject, setSubject] = useState<string | null>(null)
  const [selectedEndpoint, setSelectedEndpoint] = useState('')
  const [target, setTarget] = useState<string | null>(null)
  const [org, setOrg] = useState<string | null>(null)
  const endpoint =
    catalog.endpoints.find(({ key }) => key === selectedEndpoint) ??
    catalog.endpoints.find(
      ({ method, path }) => method === 'GET' && !path.includes('/:')
    ) ??
    catalog.endpoints[0]
  const targetKind = endpoint?.preview_target
  const preview = useMutation({
    mutationFn: () =>
      apiPost<PreviewResult>('/api/v1/authz/simulate', {
        subject_id: subject,
        endpoint_key: endpoint?.key,
        resource_id: targetKind === 'user' ? target || undefined : undefined,
        target_org_id:
          targetKind === 'organization' ? org || undefined : undefined,
        draft_role_id: draft?.roleID,
        draft_policy: draft?.policy,
      }),
  })
  const result = preview.data
  const fields = Object.entries(result?.fields ?? {})
  if (!endpoint)
    return (
      <p className='text-sm text-muted-foreground'>{t('common.noResults')}</p>
    )
  return (
    <div className='space-y-4'>
      <div className='grid gap-3 lg:grid-cols-2'>
        <div className='space-y-1'>
          <Label>{t('access.previewSubject')}</Label>
          <UserSelect
            value={subject}
            onChange={(id) => {
              setSubject(id)
              preview.reset()
            }}
          />
        </div>
        <div className='space-y-1'>
          <Label>{t('access.endpoint')}</Label>
          <Select
            value={endpoint.key}
            onValueChange={(key) => {
              setSelectedEndpoint(key)
              preview.reset()
            }}
          >
            <SelectTrigger className='w-full'>
              <SelectValue />
            </SelectTrigger>
            <SelectContent>
              {catalog.endpoints.map((endpoint) => (
                <SelectItem key={endpoint.key} value={endpoint.key}>
                  {endpoint.method} {endpoint.path}
                </SelectItem>
              ))}
            </SelectContent>
          </Select>
        </div>
        {targetKind && (
          <div className='space-y-1'>
            <Label>
              {t(
                targetKind === 'organization'
                  ? 'access.previewOrg'
                  : 'access.previewRecord'
              )}
            </Label>
            {targetKind === 'organization' ? (
              <OrgTreeSelect
                value={org}
                onChange={(id) => {
                  setOrg(id)
                  preview.reset()
                }}
              />
            ) : (
              <UserSelect
                value={target}
                onChange={(id) => {
                  setTarget(id)
                  preview.reset()
                }}
              />
            )}
          </div>
        )}
        <div className='self-end'>
          <Button
            disabled={!subject || preview.isPending}
            onClick={() => preview.mutate()}
          >
            {t('access.runPreview')}
          </Button>
        </div>
      </div>
      <QueryState error={preview.error}>
        {result && (
          <div
            role='status'
            className='space-y-3 rounded-md border bg-muted/30 p-3 text-sm'
          >
            <div className='flex flex-wrap gap-2'>
              <Badge variant={result.admitted ? 'default' : 'destructive'}>
                {t(result.admitted ? 'access.apiAllowed' : 'access.apiDenied')}
              </Badge>
              {result.record_allowed !== undefined && (
                <Badge
                  variant={result.record_allowed ? 'secondary' : 'destructive'}
                >
                  {t(
                    result.record_allowed
                      ? 'access.recordAllowed'
                      : 'access.recordDenied'
                  )}
                </Badge>
              )}
              <Badge variant='outline'>
                {t('access.scopeCount', { count: result.scope_count })}
              </Badge>
            </div>
            {result.binding_ids.length > 0 && (
              <div>
                <strong>{t('access.matchingBindings')}</strong>
                <div className='flex flex-wrap gap-2'>
                  {result.binding_ids.map((id) => (
                    <code key={id} className='text-xs'>
                      {id}
                    </code>
                  ))}
                </div>
              </div>
            )}
            {result.scopes?.map((scope, index) => (
              <div key={index} className='space-y-1 text-xs'>
                {scope.all && t('access.scopes.ALL')}
                {!!scope.org_ids?.length && (
                  <div className='break-words'>
                    {t('access.previewScopeOrgs')} · {scope.org_ids.join(', ')}
                  </div>
                )}
                {!!scope.user_ids?.length && (
                  <div className='break-words'>
                    {t('access.previewScopeUsers')} ·{' '}
                    {scope.user_ids.join(', ')}
                  </div>
                )}
                {!!scope.owner_ids?.length && (
                  <div className='break-words'>
                    {t('access.previewScopeOwners')} ·{' '}
                    {scope.owner_ids.join(', ')}
                  </div>
                )}
              </div>
            ))}
            {fields.length > 0 && (
              <dl className='grid gap-2 md:grid-cols-2'>
                {fields.map(([field, state]) => (
                  <div
                    key={field}
                    className='flex items-center justify-between gap-1 border-t pt-2'
                  >
                    <dt>
                      {catalogTitle(
                        t,
                        catalog.fields.find((item) => item.key === field)
                      ) || field}
                    </dt>
                    <dd className='flex flex-wrap gap-1'>
                      <Badge variant='outline'>
                        {t(`access.modes.${state.read_mode}`)}
                      </Badge>
                      <Badge variant='outline'>
                        {t(
                          state.writable ? 'access.writable' : 'access.readonly'
                        )}
                      </Badge>
                    </dd>
                  </div>
                ))}
              </dl>
            )}
          </div>
        )}
      </QueryState>
    </div>
  )
}
