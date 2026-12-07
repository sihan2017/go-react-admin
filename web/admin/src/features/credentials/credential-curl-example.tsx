import { useI18n } from '@/i18n'
import { Copy } from 'lucide-react'
import { toast } from 'sonner'
import { Button } from '@/components/ui/button'
import {
  Card,
  CardContent,
  CardDescription,
  CardHeader,
  CardTitle,
} from '@/components/ui/card'

export function CredentialCurlExample({
  kind,
}: {
  kind: 'keys' | 'delegated'
}) {
  const { t } = useI18n()
  const header =
    kind === 'keys'
      ? 'X-API-Key: $API_KEY'
      : 'Authorization: Bearer $ACCESS_TOKEN'
  const curl = (path: string) =>
    `curl -fsS -H "${header}" "$APP_URL/api/v1/${path}"`
  const example = `${curl('me')}\n${curl('orgs')}`

  async function copyExample() {
    try {
      await navigator.clipboard.writeText(example)
      toast.success(t('common.copied'))
    } catch {
      toast.error(t('catalog.copyFailed'))
    }
  }

  return (
    <Card>
      <CardHeader className='flex flex-wrap items-start justify-between gap-2'>
        <div className='space-y-1'>
          <CardTitle className='text-base'>{t('catalog.curlTitle')}</CardTitle>
          <CardDescription>
            {t(
              kind === 'keys'
                ? 'catalog.curlKeySetup'
                : 'catalog.curlTokenSetup'
            )}
          </CardDescription>
        </div>
        <Button size='sm' variant='outline' onClick={copyExample}>
          <Copy /> {t('catalog.copy')}
        </Button>
      </CardHeader>
      <CardContent className='space-y-2'>
        <pre className='overflow-x-auto rounded-md border bg-muted/40 p-3 text-xs leading-6'>
          <code>{example}</code>
        </pre>
        <p className='text-xs text-muted-foreground'>
          {t(
            kind === 'keys'
              ? 'catalog.curlKeyScope'
              : 'catalog.curlDelegatedScope'
          )}
        </p>
      </CardContent>
    </Card>
  )
}
