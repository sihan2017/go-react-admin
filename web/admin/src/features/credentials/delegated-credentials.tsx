import { useState } from 'react'
import { useMutation } from '@tanstack/react-query'
import { useI18n } from '@/i18n'
import { Copy, KeyRound } from 'lucide-react'
import { toast } from 'sonner'
import { useAuthStore } from '@/stores/auth-store'
import { apiPost } from '@/lib/api-client'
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
import { Textarea } from '@/components/ui/textarea'
import { PermissionMultiSelect } from '@/components/pickers/permission-select'

export function DelegatedCredentials() {
  const { t } = useI18n()
  const permissions = useAuthStore((state) => state.auth.permissions)
  const [kind, setKind] = useState('agent')
  const [subject, setSubject] = useState('')
  const [scopes, setScopes] = useState<string[]>([])
  const [resources, setResources] = useState('')
  const [ttl, setTTL] = useState('1800')
  const [token, setToken] = useState('')
  const actions = permissions.filter((code) => !/^(api:|ui:|menu:)/.test(code))
  const mint = useMutation({
    mutationFn: () =>
      apiPost<{ tokens: { access_token: string } }>(
        '/api/v1/auth/token-exchange',
        {
          target_kind: kind,
          subject_id: subject.trim(),
          scopes,
          allowed_resources: resources
            .split(',')
            .map((resource) => resource.trim())
            .filter(Boolean),
          ttl_seconds: Number(ttl),
        }
      ),
    onSuccess: (data) => {
      setToken(data.tokens.access_token)
      toast.success(t('catalog.credentialIssued'))
    },
    onError: (error) => toast.error(error.message),
  })
  return (
    <Card className='max-w-3xl'>
      <CardHeader>
        <CardTitle className='flex items-center gap-2 text-base'>
          <KeyRound className='size-4' />
          {t('catalog.issueAgent')}
        </CardTitle>
        <CardDescription>{t('catalog.delegatedHint')}</CardDescription>
      </CardHeader>
      <CardContent className='space-y-4'>
        <div className='grid gap-3 sm:grid-cols-2'>
          <div className='space-y-1'>
            <Label htmlFor='credential-kind'>
              {t('simulator.principalKind')}
            </Label>
            <Select value={kind} onValueChange={setKind}>
              <SelectTrigger id='credential-kind' className='w-full'>
                <SelectValue />
              </SelectTrigger>
              <SelectContent>
                <SelectItem value='agent'>
                  {t('catalog.agentCredential')}
                </SelectItem>
                <SelectItem value='scoped_token'>
                  {t('catalog.scopedCredential')}
                </SelectItem>
              </SelectContent>
            </Select>
          </div>
          <div className='space-y-1'>
            <Label htmlFor='credential-subject'>
              {t('catalog.credentialSubject')}
            </Label>
            <Input
              id='credential-subject'
              value={subject}
              onChange={(event) => setSubject(event.target.value)}
            />
          </div>
          <div className='space-y-1'>
            <Label htmlFor='credential-resources'>
              {t('simulator.allowedResources')}
            </Label>
            <Input
              id='credential-resources'
              placeholder='org.user:*'
              value={resources}
              onChange={(event) => setResources(event.target.value)}
            />
          </div>
          <div className='space-y-1'>
            <Label htmlFor='credential-ttl'>
              {t('catalog.credentialDuration')}
            </Label>
            <Select value={ttl} onValueChange={setTTL}>
              <SelectTrigger id='credential-ttl' className='w-full'>
                <SelectValue />
              </SelectTrigger>
              <SelectContent>
                {[300, 1800, 3600].map((seconds) => (
                  <SelectItem key={seconds} value={String(seconds)}>
                    {t('catalog.credentialMinutes', { count: seconds / 60 })}
                  </SelectItem>
                ))}
              </SelectContent>
            </Select>
          </div>
        </div>
        <div className='space-y-1'>
          <Label>{t('simulator.scopeCeiling')}</Label>
          <PermissionMultiSelect
            value={scopes}
            onChange={setScopes}
            options={actions.map((code) => ({
              code,
              name: code,
              type: 'action',
              resource_type: '',
            }))}
          />
        </div>
        <Button
          disabled={
            mint.isPending ||
            scopes.length === 0 ||
            (kind === 'agent' && !subject.trim())
          }
          onClick={() => {
            setToken('')
            mint.mutate()
          }}
        >
          {t('simulator.mintBtn')}
        </Button>
        {token && (
          <div className='space-y-2 rounded-md border bg-muted/30 p-3'>
            <div className='flex items-center justify-between gap-2'>
              <Label htmlFor='delegated-token'>
                {t('catalog.credentialToken')}
              </Label>
              <Button
                size='sm'
                variant='outline'
                onClick={async () => {
                  try {
                    await navigator.clipboard.writeText(token)
                    toast.success(t('common.copied'))
                  } catch {
                    toast.error(t('catalog.copyFailed'))
                  }
                }}
              >
                <Copy />
                {t('catalog.copy')}
              </Button>
            </div>
            <Textarea
              id='delegated-token'
              autoComplete='off'
              value={token}
              readOnly
              rows={4}
              className='font-mono text-xs break-all'
            />
          </div>
        )}
      </CardContent>
    </Card>
  )
}
