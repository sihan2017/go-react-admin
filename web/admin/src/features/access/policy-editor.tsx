import { useState } from 'react'
import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query'
import { useI18n } from '@/i18n'
import { toast } from 'sonner'
import { useAuthStore } from '@/stores/auth-store'
import { apiPut, getApiErrorStatus } from '@/lib/api-client'
import { Alert, AlertDescription } from '@/components/ui/alert'
import { Button } from '@/components/ui/button'
import {
  Dialog,
  DialogContent,
  DialogDescription,
  DialogFooter,
  DialogHeader,
  DialogTitle,
} from '@/components/ui/dialog'
import { menuTitle } from '@/components/layout/menu-title'
import { QueryState } from '@/components/query-state'
import { EndpointPreview } from './endpoint-preview'
import { catalogTitle } from './labels'
import { changeGrants, miscellaneousResource } from './policy-resources'
import { refreshAuthorization, roleBindingsQuery } from './queries'
import { ResourcePolicy } from './resource-policy'
import {
  type Catalog,
  type DataRule,
  type FieldRule,
  type MenuConfigNode,
  type Policy,
  type Role,
} from './types'

export function PolicyEditor({
  role,
  catalog,
  menus,
  saved,
  canEdit,
}: {
  role: Role
  catalog: Catalog
  menus: MenuConfigNode[]
  saved: Policy
  canEdit: boolean
}) {
  const { t, locale } = useI18n()
  const qc = useQueryClient()
  const isEditable = canEdit && !role.is_immutable
  const canPreview = useAuthStore((s) => s.auth.hasPermission('authz:simulate'))
  const canReadBindings = useAuthStore((s) =>
    s.auth.hasPermission('api:authz.binding.list')
  )
  const [draft, setDraft] = useState<Policy | null>(null)
  const [dialog, setDialog] = useState<'diff' | 'preview' | null>(null)
  const policy = draft ?? saved
  const grants = new Set(policy.permission_codes)
  const fullAccess = role.is_immutable && role.code === 'super_admin'
  const menuByCode = new Map(menus.map((node) => [node.code, node]))
  const permissions = new Map(
    catalog.permissions.map((permission) => [permission.code, permission])
  )
  const fields = new Map(catalog.fields.map((field) => [field.key, field]))
  const title = (code: string) => {
    const node = menuByCode.get(code)
    if (node) return menuTitle(node, locale, t)
    if (code === miscellaneousResource) return t('access.otherResources')
    return (
      catalogTitle(t, permissions.get(code) ?? fields.get(code), locale) || code
    )
  }
  const pendingScopes = catalog.permissions.filter(
    (action) =>
      action.scope_options?.length &&
      grants.has(action.code) &&
      !policy.data_rules.some((rule) => rule.action_code === action.code)
  )
  const invalid =
    pendingScopes.length > 0 ||
    policy.data_rules.some(
      (rule) =>
        rule.scope_kind === 'CUSTOM_ORGS' && !rule.custom_org_ids?.length
    )
  const bindings = useQuery({
    ...roleBindingsQuery(role.id),
    enabled: dialog === 'diff' && canReadBindings,
  })
  const save = useMutation({
    mutationFn: () =>
      apiPut<Policy>(`/api/v1/roles/${role.id}/policy`, {
        ...policy,
        expected_version: policy.policy_version,
      }),
    onSuccess: (next) => {
      qc.setQueryData(['role-policy', role.id], {
        ...next,
        data_rules: next.data_rules ?? [],
        field_rules: next.field_rules ?? [],
      })
      setDraft(null)
      setDialog(null)
      toast.success(t('access.policySaved'))
      void refreshAuthorization()
    },
    onError: (error) => {
      if (getApiErrorStatus(error) !== 409) toast.error(error.message)
    },
  })
  const conflict =
    (!!draft && draft.policy_version !== saved.policy_version) ||
    getApiErrorStatus(save.error) === 409
  const reload = async () => {
    await qc.invalidateQueries({ queryKey: ['role-policy', role.id] })
    save.reset()
    setDraft(null)
    setDialog(null)
  }
  const toggle = (codes: string[], value: boolean) =>
    setDraft((previous) =>
      changeGrants(previous ?? saved, catalog, codes, value)
    )
  const setDataRule = (rule: DataRule) =>
    setDraft((previous) => {
      const current = previous ?? saved
      return {
        ...current,
        data_rules: [
          ...current.data_rules.filter(
            (item) => item.action_code !== rule.action_code
          ),
          rule,
        ],
      }
    })
  const setFieldRule = (rule: FieldRule) =>
    setDraft((previous) => {
      const current = previous ?? saved
      return {
        ...current,
        field_rules: [
          ...current.field_rules.filter(
            (item) => item.field_key !== rule.field_key
          ),
          rule,
        ],
      }
    })

  return (
    <div className='space-y-4'>
      {role.is_immutable && (
        <p className='rounded-md border bg-muted/30 p-3 text-sm'>
          {t('access.superPolicy')}
        </p>
      )}
      {conflict && (
        <Alert variant='destructive'>
          <AlertDescription>
            {t('access.policyConflict')}
            <Button size='sm' variant='outline' onClick={() => void reload()}>
              {t('access.discardReload')}
            </Button>
          </AlertDescription>
        </Alert>
      )}
      <ResourcePolicy
        catalog={catalog}
        menus={menus}
        policy={policy}
        title={title}
        fullAccess={fullAccess}
        editable={isEditable}
        toggle={toggle}
        setDataRule={setDataRule}
        setFieldRule={setFieldRule}
      />
      {isEditable && (
        <div className='flex flex-wrap items-center justify-end gap-2'>
          {invalid && (
            <p className='mr-auto text-sm text-muted-foreground'>
              {t('access.scopeRequired')}{' '}
              {pendingScopes.map((action) => title(action.code)).join(' · ')}
            </p>
          )}
          <Button
            variant='outline'
            disabled={!draft || save.isPending}
            onClick={() => {
              setDraft(null)
              save.reset()
            }}
          >
            {t('common.reset')}
          </Button>
          {canPreview && (
            <Button
              variant='outline'
              disabled={!draft || invalid || conflict}
              onClick={() => setDialog('preview')}
            >
              {t('access.previewDraft')}
            </Button>
          )}
          <Button
            disabled={!draft || invalid || conflict}
            onClick={() => setDialog('diff')}
          >
            {t('access.reviewChanges')}
          </Button>
        </div>
      )}
      <Dialog
        open={!!dialog}
        onOpenChange={(open) => {
          if (!open && !save.isPending) setDialog(null)
        }}
      >
        <DialogContent className='max-h-[85svh] overflow-y-auto sm:max-w-2xl'>
          <DialogHeader>
            <DialogTitle>
              {t(
                dialog === 'preview'
                  ? 'access.previewDraft'
                  : 'access.reviewChanges'
              )}
            </DialogTitle>
            <DialogDescription>
              {t(
                dialog === 'preview'
                  ? 'access.previewDraftHint'
                  : 'access.diffHint',
                { name: role.name }
              )}
            </DialogDescription>
          </DialogHeader>
          {dialog === 'preview' ? (
            <EndpointPreview
              catalog={catalog}
              draft={{ roleID: role.id, policy }}
            />
          ) : (
            <>
              <PolicyDiff saved={saved} next={policy} title={title} />
              {canReadBindings && (
                <QueryState
                  isLoading={bindings.isLoading}
                  error={bindings.error}
                  onRetry={() => void bindings.refetch()}
                >
                  <p className='text-sm text-muted-foreground'>
                    {t('access.bindingImpact', {
                      count: bindings.data?.total ?? 0,
                    })}
                  </p>
                </QueryState>
              )}
              {conflict && (
                <p className='text-sm text-destructive'>
                  {t('access.policyConflict')}
                </p>
              )}
              <DialogFooter>
                <Button
                  variant='outline'
                  disabled={save.isPending}
                  onClick={() => setDialog(null)}
                >
                  {t('common.cancel')}
                </Button>
                <Button
                  disabled={save.isPending || conflict}
                  onClick={() => save.mutate()}
                >
                  {t('common.save')}
                </Button>
              </DialogFooter>
            </>
          )}
        </DialogContent>
      </Dialog>
    </div>
  )
}

function PolicyDiff({
  saved,
  next,
  title,
}: {
  saved: Policy
  next: Policy
  title: (code: string) => string
}) {
  const { t } = useI18n()
  const added = next.permission_codes.filter(
    (code) => !saved.permission_codes.includes(code)
  )
  const removed = saved.permission_codes.filter(
    (code) => !next.permission_codes.includes(code)
  )
  const scopeLabel = (rule?: DataRule) =>
    rule
      ? `${t(`access.scopes.${rule.scope_kind}`)}${rule.custom_org_ids?.length ? ` (${rule.custom_org_ids.length})` : ''}`
      : t('common.none')
  const ruleChanges = [
    ...new Set(
      [...saved.data_rules, ...next.data_rules].map((rule) => rule.action_code)
    ),
  ].flatMap((code) => {
    const before = saved.data_rules.find((rule) => rule.action_code === code)
    const after = next.data_rules.find((rule) => rule.action_code === code)
    return JSON.stringify(before) === JSON.stringify(after)
      ? []
      : [{ code, before: scopeLabel(before), after: scopeLabel(after) }]
  })
  const fieldKeys = [
    ...new Set(
      [...saved.field_rules, ...next.field_rules].map((rule) => rule.field_key)
    ),
  ]
  const changedFields = fieldKeys.filter(
    (key) =>
      JSON.stringify(
        saved.field_rules.find((rule) => rule.field_key === key)
      ) !==
      JSON.stringify(next.field_rules.find((rule) => rule.field_key === key))
  )
  return (
    <div className='space-y-2 text-sm'>
      <div>
        <strong>{t('access.addGrants')}</strong>{' '}
        <span className='break-words'>
          {added.map(title).join(' · ') || t('common.none')}
        </span>
      </div>
      <div>
        <strong>{t('access.removeGrants')}</strong>{' '}
        <span className='break-words'>
          {removed.map(title).join(' · ') || t('common.none')}
        </span>
      </div>
      <div>
        <strong>{t('roles.dataScope')}</strong>{' '}
        {ruleChanges.length ? (
          <ul className='list-inside list-disc'>
            {ruleChanges.map((change) => (
              <li key={change.code}>
                {title(change.code)} · {change.before} → {change.after}
              </li>
            ))}
          </ul>
        ) : (
          t('common.none')
        )}
      </div>
      <div>
        <strong>{t('access.fieldRules')}</strong>{' '}
        {changedFields.map(title).join(' · ') || t('common.none')}
      </div>
    </div>
  )
}
