import { useId, useState, type ReactNode } from 'react'
import { useMutation } from '@tanstack/react-query'
import { useI18n } from '@/i18n'
import { apiPost, apiPut } from '@/lib/api-client'
import { Button } from '@/components/ui/button'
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
  SheetDescription,
  SheetFooter,
  SheetHeader,
  SheetTitle,
} from '@/components/ui/sheet'
import { Switch } from '@/components/ui/switch'
import { Tabs, TabsContent, TabsList, TabsTrigger } from '@/components/ui/tabs'
import { Textarea } from '@/components/ui/textarea'
import {
  configDraft,
  syncConfigPayload,
  syncDemoDraft,
  type ConfigDraft,
  type EndpointDraft,
  type SyncConfig,
} from './config-form'

type Choice = readonly [string, string]

function Setting({
  label,
  children,
}: {
  label: string
  children: (id: string) => ReactNode
}) {
  const id = useId()
  return (
    <div className='grid gap-1.5'>
      <Label htmlFor={id}>{label}</Label>
      {children(id)}
    </div>
  )
}

interface TextSettingProps {
  label: string
  value: string
  onChange: (value: string) => void
  placeholder?: string
  type?: 'text' | 'number' | 'password'
  rows?: number
}

function TextSetting({
  label,
  value,
  onChange,
  placeholder,
  type = 'text',
  rows,
}: TextSettingProps) {
  return (
    <Setting label={label}>
      {(id) =>
        rows ? (
          <Textarea
            id={id}
            rows={rows}
            value={value}
            placeholder={placeholder}
            className='font-mono text-xs'
            onChange={(event) => onChange(event.target.value)}
          />
        ) : (
          <Input
            id={id}
            type={type}
            value={value}
            placeholder={placeholder}
            autoComplete={type === 'password' ? 'new-password' : undefined}
            onChange={(event) => onChange(event.target.value)}
          />
        )
      }
    </Setting>
  )
}

function ChoiceSetting({
  label,
  value,
  choices,
  onChange,
}: {
  label: string
  value: string
  choices: readonly Choice[]
  onChange: (value: string) => void
}) {
  return (
    <Setting label={label}>
      {(id) => (
        <Select value={value} onValueChange={onChange}>
          <SelectTrigger id={id} className='w-full'>
            <SelectValue />
          </SelectTrigger>
          <SelectContent>
            {choices.map(([key, name]) => (
              <SelectItem key={key} value={key}>
                {name}
              </SelectItem>
            ))}
          </SelectContent>
        </Select>
      )}
    </Setting>
  )
}

function ToggleSetting({
  label,
  value,
  onChange,
}: {
  label: string
  value: boolean
  onChange: (value: boolean) => void
}) {
  const id = useId()
  return (
    <div className='flex items-center gap-2'>
      <Switch id={id} checked={value} onCheckedChange={onChange} />
      <Label htmlFor={id}>{label}</Label>
    </div>
  )
}

function EditorSection({
  title,
  children,
}: {
  title: string
  children: ReactNode
}) {
  return (
    <section className='space-y-3 rounded-md border bg-card p-4'>
      <h3 className='text-sm font-semibold'>{title}</h3>
      {children}
    </section>
  )
}

function EndpointSettings({
  value,
  onChange,
  kind,
  children,
}: {
  value: EndpointDraft
  onChange: (value: EndpointDraft) => void
  kind: 'users' | 'orgs' | 'members'
  children?: ReactNode
}) {
  const { t } = useI18n()
  const set = <K extends keyof EndpointDraft>(key: K, next: EndpointDraft[K]) =>
    onChange({ ...value, [key]: next })
  const edit =
    (key: keyof EndpointDraft & Exclude<keyof EndpointDraft, 'pagingInBody'>) =>
    (next: string) =>
      set(key, next)
  const enabled = kind === 'users' || !!value.url.trim()
  const methodChoices = ['GET', 'POST', 'PUT', 'PATCH', 'DELETE'].map(
    (method) => [method, method] as const
  )
  const pagingChoices = ['none', 'page', 'offset', 'cursor'].map(
    (mode) => [mode, t(`orgsync.paging.${mode}`)] as const
  )

  return (
    <>
      <EditorSection title={t('orgsync.requestSection')}>
        <div className='grid gap-3 sm:grid-cols-[minmax(0,1fr)_8rem]'>
          <TextSetting
            label={t(
              kind === 'users'
                ? 'orgsync.endpointUrl'
                : 'orgsync.optionalEndpointUrl'
            )}
            value={value.url}
            onChange={edit('url')}
            placeholder='https://…'
          />
          <ChoiceSetting
            label={t('orgsync.requestMethod')}
            choices={methodChoices}
            value={value.method}
            onChange={edit('method')}
          />
        </div>
        {enabled && (
          <>
            <TextSetting
              label={t('orgsync.requestBody')}
              rows={3}
              value={value.body}
              onChange={edit('body')}
              placeholder='{}'
            />
            {children}
          </>
        )}
      </EditorSection>
      {enabled && (
        <>
          <EditorSection title={t('orgsync.responseSection')}>
            <div className='grid gap-3 sm:grid-cols-2'>
              <TextSetting
                label={t('orgsync.recordsPath')}
                value={value.recordsPath}
                onChange={edit('recordsPath')}
                placeholder={kind === 'users' ? 'data.records' : 'data'}
              />
              <TextSetting
                label={t('orgsync.totalPath')}
                value={value.totalPath}
                onChange={edit('totalPath')}
                placeholder='data.total'
              />
              <TextSetting
                label={t('orgsync.successPath')}
                value={value.successPath}
                onChange={edit('successPath')}
                placeholder='code'
              />
              <TextSetting
                label={t('orgsync.successValue')}
                value={value.successValue}
                onChange={edit('successValue')}
                placeholder='0'
              />
            </div>
          </EditorSection>
          <EditorSection title={t('orgsync.paginationType')}>
            <ChoiceSetting
              label={t('orgsync.paginationType')}
              choices={pagingChoices}
              value={value.paging}
              onChange={edit('paging')}
            />
            {value.paging !== 'none' && (
              <>
                <ToggleSetting
                  label={t('orgsync.paginationInBody')}
                  value={value.pagingInBody}
                  onChange={(next) => set('pagingInBody', next)}
                />
                <div className='grid gap-3 sm:grid-cols-3'>
                  {value.paging === 'cursor' ? (
                    <>
                      <TextSetting
                        label={t('orgsync.cursorParam')}
                        value={value.cursorParam}
                        onChange={edit('cursorParam')}
                        placeholder='cursor'
                      />
                      <TextSetting
                        label={t('orgsync.cursorPath')}
                        value={value.cursorPath}
                        onChange={edit('cursorPath')}
                        placeholder='next_cursor'
                      />
                    </>
                  ) : (
                    <TextSetting
                      label={t(
                        value.paging === 'offset'
                          ? 'orgsync.offsetParam'
                          : 'orgsync.pageParam'
                      )}
                      value={value.pageParam}
                      onChange={edit('pageParam')}
                      placeholder={
                        value.paging === 'offset' ? 'offset' : 'page'
                      }
                    />
                  )}
                  <TextSetting
                    label={t('orgsync.sizeParam')}
                    value={value.sizeParam}
                    onChange={edit('sizeParam')}
                    placeholder={
                      value.paging === 'offset' ? 'limit' : 'page_size'
                    }
                  />
                  <TextSetting
                    label={t('orgsync.pageSize')}
                    type='number'
                    value={value.pageSize}
                    onChange={edit('pageSize')}
                    placeholder='200'
                  />
                </div>
              </>
            )}
          </EditorSection>
          <EditorSection title={t('catalog.syncMapping')}>
            <TextSetting
              label={t(
                `orgsync.${{ users: 'userFields', orgs: 'orgFields', members: 'membershipFields' }[kind]}`
              )}
              rows={5}
              value={value.fields}
              onChange={edit('fields')}
              placeholder={
                kind === 'members'
                  ? 'user_external_id=userCode'
                  : 'external_id=id'
              }
            />
            <p className='text-xs text-muted-foreground'>
              {t('orgsync.fieldMappingHint')}
            </p>
            {kind !== 'members' && (
              <TextSetting
                label={t('orgsync.statusValues')}
                rows={2}
                value={value.statusValues}
                onChange={edit('statusValues')}
                placeholder={'1=active\n2=disabled'}
              />
            )}
          </EditorSection>
        </>
      )}
    </>
  )
}

export function SyncConfigEditor({
  config,
  onClose,
  onSaved,
}: {
  config?: SyncConfig
  onClose: () => void
  onSaved: () => void
}) {
  const { t } = useI18n()
  const [draft, setDraft] = useState(() => configDraft(config))
  const [formError, setFormError] = useState('')
  const set = <K extends keyof ConfigDraft>(key: K, value: ConfigDraft[K]) =>
    setDraft((current) => ({ ...current, [key]: value }))
  const edit =
    (
      key: {
        [K in keyof ConfigDraft]: ConfigDraft[K] extends string ? K : never
      }[keyof ConfigDraft]
    ) =>
    (value: string) =>
      set(key, value)
  const isHTTP = !config || config.source_type === 'http'
  const save = useMutation({
    mutationFn: (payload: ReturnType<typeof syncConfigPayload>) =>
      config
        ? apiPut(`/api/v1/orgsync/configs/${config.id}`, payload)
        : apiPost('/api/v1/orgsync/configs', payload),
    onSuccess: onSaved,
    onError: (error) => setFormError(error.message),
  })

  function submit() {
    setFormError('')
    let payload: ReturnType<typeof syncConfigPayload>
    try {
      payload = syncConfigPayload(draft, config)
    } catch (error) {
      const key =
        error instanceof Error && error.message === 'map'
          ? 'invalidPairs'
          : 'invalidJSON'
      setFormError(t(`orgsync.${key}`))
      return
    }
    const activeEndpoints = [draft.users, draft.orgs, draft.members].filter(
      (endpoint) => endpoint.url.trim()
    )
    const invalidSize = activeEndpoints.some(
      ({ pageSize }) =>
        pageSize &&
        (!Number.isInteger(Number(pageSize)) || Number(pageSize) < 1)
    )
    const preview = Number(draft.previewLimit)
    if (
      isHTTP &&
      (invalidSize ||
        (draft.previewLimit &&
          (!Number.isInteger(preview) || preview < 1 || preview > 100)))
    ) {
      setFormError(t('orgsync.invalidSize'))
      return
    }
    save.mutate(payload)
  }

  const authChoices: Choice[] = [
    ['none', t('orgsync.authNone')],
    ['bearer', 'Bearer Token'],
    ['api_key', 'API Key'],
    ['oauth2_client_credentials', t('orgsync.authClient')],
  ]
  if (!authChoices.some(([key]) => key === draft.auth))
    authChoices.push([draft.auth, draft.auth])
  const paneClass = 'min-h-0 flex-1 space-y-3 overflow-y-auto px-5 py-4'
  return (
    <Sheet open onOpenChange={(open) => !open && !save.isPending && onClose()}>
      <SheetContent className='w-full gap-0 sm:max-w-3xl'>
        <SheetHeader className='shrink-0 border-b px-5 pr-12'>
          <SheetTitle>
            {t(config ? 'orgsync.editConfig' : 'orgsync.addConfig')}
          </SheetTitle>
          <SheetDescription>
            {t('catalog.syncDrawerDescription')}
          </SheetDescription>
        </SheetHeader>
        <Tabs
          defaultValue={isHTTP ? 'auth' : 'rules'}
          className='min-h-0 flex-1 gap-0'
        >
          <div className='shrink-0 overflow-x-auto border-b px-5 py-2'>
            <TabsList>
              {isHTTP && (
                <>
                  <TabsTrigger value='auth'>
                    {t('orgsync.authType')}
                  </TabsTrigger>
                  <TabsTrigger value='users'>
                    {t('orgsync.usersTab')}
                  </TabsTrigger>
                  <TabsTrigger value='orgs'>{t('orgsync.orgsTab')}</TabsTrigger>
                  <TabsTrigger value='members'>
                    {t('orgsync.membersTab')}
                  </TabsTrigger>
                </>
              )}
              <TabsTrigger value='rules'>{t('catalog.syncRules')}</TabsTrigger>
            </TabsList>
          </div>
          {isHTTP && (
            <>
              <TabsContent value='auth' className={paneClass}>
                <EditorSection title={t('orgsync.authType')}>
                  {!config && (
                    <Button
                      size='sm'
                      variant='outline'
                      onClick={() => setDraft(syncDemoDraft)}
                    >
                      {t('orgsync.useSyncDemoTemplate')}
                    </Button>
                  )}
                  <TextSetting
                    label={t('orgsync.configName')}
                    value={draft.name}
                    onChange={edit('name')}
                    placeholder={t('orgsync.configNameExample')}
                  />
                  <p className='text-xs text-muted-foreground'>
                    {t('orgsync.sharedAuthHint')}
                  </p>
                  <ChoiceSetting
                    label={t('orgsync.authType')}
                    choices={authChoices}
                    value={draft.auth}
                    onChange={edit('auth')}
                  />
                  {['bearer', 'api_key'].includes(draft.auth) && (
                    <TextSetting
                      label={t('orgsync.authToken')}
                      type='password'
                      value={draft.token}
                      onChange={edit('token')}
                      placeholder={config ? t('catalog.keepSecret') : undefined}
                    />
                  )}
                  {draft.auth === 'api_key' && (
                    <TextSetting
                      label={t('orgsync.authHeader')}
                      value={draft.headerName}
                      onChange={edit('headerName')}
                      placeholder='X-API-Key'
                    />
                  )}
                  {draft.auth === 'oauth2_client_credentials' && (
                    <>
                      <TextSetting
                        label={t('orgsync.tokenUrl')}
                        value={draft.tokenUrl}
                        onChange={edit('tokenUrl')}
                      />
                      <div className='grid gap-3 sm:grid-cols-2'>
                        <TextSetting
                          label={t('sso.clientId')}
                          value={draft.clientId}
                          onChange={edit('clientId')}
                        />
                        <TextSetting
                          label={t('sso.clientSecret')}
                          type='password'
                          value={draft.clientSecret}
                          onChange={edit('clientSecret')}
                          placeholder={
                            config ? t('catalog.keepSecret') : undefined
                          }
                        />
                        <TextSetting
                          label={t('orgsync.grantType')}
                          value={draft.grantType}
                          onChange={edit('grantType')}
                          placeholder='client_credentials'
                        />
                        <TextSetting
                          label={t('orgsync.tokenPath')}
                          value={draft.tokenPath}
                          onChange={edit('tokenPath')}
                          placeholder='access_token'
                        />
                        <TextSetting
                          label={t('orgsync.extraForm')}
                          rows={3}
                          value={draft.extraForm}
                          onChange={edit('extraForm')}
                        />
                        <TextSetting
                          label={t('orgsync.tokenHeaders')}
                          rows={3}
                          value={draft.tokenHeaders}
                          onChange={edit('tokenHeaders')}
                        />
                      </div>
                    </>
                  )}
                </EditorSection>
              </TabsContent>
              {(['users', 'orgs', 'members'] as const).map((kind) => (
                <TabsContent key={kind} value={kind} className={paneClass}>
                  <EndpointSettings
                    kind={kind}
                    value={draft[kind]}
                    onChange={(value) => set(kind, value)}
                  >
                    {kind === 'members' && (
                      <div className='space-y-3 border-t pt-3'>
                        <TextSetting
                          label={t('orgsync.membersOrgField')}
                          value={draft.memberOrgField}
                          onChange={edit('memberOrgField')}
                          placeholder='org_code'
                        />
                        <ToggleSetting
                          label={t('orgsync.membersOrgInBody')}
                          value={draft.memberOrgInBody}
                          onChange={(value) => set('memberOrgInBody', value)}
                        />
                        {draft.memberOrgInBody && (
                          <ToggleSetting
                            label={t('orgsync.membersOrgAsArray')}
                            value={draft.memberOrgAsArray}
                            onChange={(value) => set('memberOrgAsArray', value)}
                          />
                        )}
                      </div>
                    )}
                  </EndpointSettings>
                </TabsContent>
              ))}
            </>
          )}
          <TabsContent value='rules' className={paneClass}>
            <EditorSection title={t('catalog.syncRules')}>
              {!isHTTP && (
                <TextSetting
                  label={t('orgsync.configName')}
                  value={draft.name}
                  onChange={edit('name')}
                />
              )}
              <ToggleSetting
                label={t('orgsync.enabled')}
                value={draft.enabled}
                onChange={(value) => set('enabled', value)}
              />
              <div className='grid gap-3 sm:grid-cols-3'>
                <TextSetting
                  label={t('orgsync.schedule')}
                  value={draft.cron}
                  onChange={edit('cron')}
                  placeholder='0 */6 * * *'
                />
                <TextSetting
                  label={t('orgsync.threshold')}
                  value={draft.threshold}
                  onChange={edit('threshold')}
                  placeholder='0.2'
                />
                {isHTTP && (
                  <TextSetting
                    label={t('catalog.previewLimit')}
                    type='number'
                    value={draft.previewLimit}
                    onChange={edit('previewLimit')}
                    placeholder='30'
                  />
                )}
              </div>
            </EditorSection>
          </TabsContent>
        </Tabs>
        <SheetFooter className='shrink-0 border-t'>
          {formError && (
            <p role='alert' className='text-sm text-destructive'>
              {formError}
            </p>
          )}
          <div className='flex justify-end gap-2'>
            <Button
              variant='outline'
              onClick={onClose}
              disabled={save.isPending}
            >
              {t('common.cancel')}
            </Button>
            <Button
              onClick={submit}
              disabled={
                save.isPending ||
                !draft.name.trim() ||
                (isHTTP && !draft.users.url.trim())
              }
            >
              {t('common.save')}
            </Button>
          </div>
        </SheetFooter>
      </SheetContent>
    </Sheet>
  )
}
