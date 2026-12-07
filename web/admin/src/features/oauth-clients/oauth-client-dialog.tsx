import { useI18n } from '@/i18n'
import { Button } from '@/components/ui/button'
import { Checkbox } from '@/components/ui/checkbox'
import { Input } from '@/components/ui/input'
import { Label } from '@/components/ui/label'
import {
  Sheet,
  SheetContent,
  SheetDescription,
  SheetFooter,
  SheetHeader,
  SheetTitle,
} from '@/components/ui/sheet'
import { Switch } from '@/components/ui/switch'
import { Textarea } from '@/components/ui/textarea'
import { type OAuthClientForm, validateOAuthClientForm } from './validate'

const GRANT_OPTIONS = [
  'authorization_code',
  'refresh_token',
  'client_credentials',
]

interface OAuthClientDialogProps {
  open: boolean
  onOpenChange: (open: boolean) => void
  editing: boolean
  form: OAuthClientForm
  onFormChange: (form: OAuthClientForm) => void
  isPending: boolean
  onSubmit: () => void
}

export function OAuthClientDialog({
  open,
  onOpenChange,
  editing,
  form,
  onFormChange,
  isPending,
  onSubmit,
}: OAuthClientDialogProps) {
  const { t } = useI18n()
  const invalid = validateOAuthClientForm(form, editing)

  const toggleGrant = (grant: string, checked: boolean) => {
    const next = checked
      ? [...form.grant_types, grant]
      : form.grant_types.filter((g) => g !== grant)
    onFormChange({ ...form, grant_types: next })
  }

  return (
    <Sheet open={open} onOpenChange={onOpenChange}>
      <SheetContent className='w-full gap-0 sm:max-w-xl'>
        <SheetHeader className='shrink-0 border-b pr-12'>
          <SheetTitle>
            {editing
              ? t('oauthClients.editTitle')
              : t('oauthClients.createTitle')}
          </SheetTitle>
          <SheetDescription>{t('oauthClients.dialogDesc')}</SheetDescription>
        </SheetHeader>

        <div className='min-h-0 flex-1 space-y-3 overflow-y-auto p-4'>
          <div className='grid gap-3 sm:grid-cols-2'>
            <div className='grid gap-1'>
              <Label className='text-xs'>
                {t('oauthClients.clientId')}
                <span className='text-destructive'> *</span>
              </Label>
              <Input
                value={form.id}
                disabled={editing}
                placeholder='report-portal'
                className='font-mono'
                onChange={(e) => onFormChange({ ...form, id: e.target.value })}
              />
              <p className='text-[11px] text-muted-foreground'>
                {editing
                  ? t('oauthClients.clientIdImmutable')
                  : t('oauthClients.clientIdHint')}
              </p>
            </div>
            <div className='grid gap-1'>
              <Label className='text-xs'>
                {t('oauthClients.nameLabel')}
                <span className='text-destructive'> *</span>
              </Label>
              <Input
                value={form.name}
                placeholder='经营分析门户'
                onChange={(e) =>
                  onFormChange({ ...form, name: e.target.value })
                }
              />
            </div>
          </div>

          <div className='flex items-center justify-between rounded border p-2.5'>
            <div>
              <Label className='text-xs'>
                {t('oauthClients.confidential')}
              </Label>
              <p className='text-[11px] text-muted-foreground'>
                {form.is_confidential
                  ? t('oauthClients.confidentialHint')
                  : t('oauthClients.publicHint')}
              </p>
            </div>
            <Switch
              checked={form.is_confidential}
              onCheckedChange={(v) =>
                onFormChange({ ...form, is_confidential: v })
              }
            />
          </div>

          <div className='grid gap-1'>
            <Label className='text-xs'>
              {t('oauthClients.redirectUris')}
              {form.grant_types.includes('authorization_code') && (
                <span className='text-destructive'> *</span>
              )}
            </Label>
            <Textarea
              rows={3}
              className='font-mono text-xs'
              placeholder={
                'https://portal.example.com/auth/callback\nhttp://localhost:5173/auth/callback'
              }
              value={form.redirect_uris}
              onChange={(e) =>
                onFormChange({ ...form, redirect_uris: e.target.value })
              }
            />
            <p className='text-[11px] text-muted-foreground'>
              {t('oauthClients.redirectHint')}
            </p>
          </div>

          <div className='grid gap-1'>
            <Label className='text-xs'>
              {t('oauthClients.postLogoutUris')}
            </Label>
            <Textarea
              rows={2}
              className='font-mono text-xs'
              placeholder='https://portal.example.com/sign-in'
              value={form.post_logout_uris}
              onChange={(e) =>
                onFormChange({ ...form, post_logout_uris: e.target.value })
              }
            />
          </div>

          <div className='grid gap-1'>
            <Label className='text-xs'>{t('oauthClients.grantTypes')}</Label>
            <div className='flex flex-wrap gap-3'>
              {GRANT_OPTIONS.map((grant) => (
                <label
                  key={grant}
                  className='flex items-center gap-1.5 font-mono text-xs'
                >
                  <Checkbox
                    checked={form.grant_types.includes(grant)}
                    onCheckedChange={(v) => toggleGrant(grant, v === true)}
                  />
                  {grant}
                </label>
              ))}
            </div>
          </div>

          <div className='grid gap-1'>
            <Label className='text-xs'>{t('oauthClients.scopesLabel')}</Label>
            <Input
              className='font-mono text-xs'
              value={form.scopes}
              onChange={(e) =>
                onFormChange({ ...form, scopes: e.target.value })
              }
            />
            <p className='text-[11px] text-muted-foreground'>
              {t('oauthClients.scopesHint')}
            </p>
          </div>

          {invalid && (
            <p className='text-xs text-destructive'>
              {t(`oauthClients.errors.${invalid}`)}
            </p>
          )}
        </div>

        <SheetFooter className='shrink-0 border-t sm:flex-row sm:justify-end'>
          <Button variant='outline' onClick={() => onOpenChange(false)}>
            {t('common.cancel')}
          </Button>
          <Button onClick={onSubmit} disabled={!!invalid || isPending}>
            {t('common.save')}
          </Button>
        </SheetFooter>
      </SheetContent>
    </Sheet>
  )
}
