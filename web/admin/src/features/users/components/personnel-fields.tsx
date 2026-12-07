import { useI18n } from '@/i18n'
import { Input } from '@/components/ui/input'
import { Label } from '@/components/ui/label'
import { type FieldAccessMap } from '@/features/access/types'
import { contacts, type Contact } from './contacts'

export function PersonnelFields({
  fields,
  values,
  existing,
  onChange,
}: {
  fields?: FieldAccessMap
  values: Partial<Record<Contact, string>>
  existing?: Partial<Record<Contact, string>>
  onChange: (field: Contact, value: string) => void
}) {
  const { t } = useI18n()
  return contacts.map((contact) => {
    const access = fields?.[`org.user.${contact}`]
    if (!access || (!access.writable && access.read_mode === 'hidden'))
      return null
    const original =
      access.read_mode === 'plain' ? existing?.[contact] : undefined
    return (
      <div key={contact} className='space-y-1'>
        <Label className='grid gap-1'>
          <span className='text-xs'>{t(`users.${contact}`)}</span>
          <Input
            disabled={!access.writable}
            value={
              access.writable
                ? (values[contact] ?? original ?? '')
                : (existing?.[contact] ?? '')
            }
            onChange={(event) => onChange(contact, event.target.value)}
          />
        </Label>
        {access.writable && existing && access.read_mode !== 'plain' && (
          <p className='text-xs text-muted-foreground'>
            {t('access.replaceProtectedField')}
          </p>
        )}
      </div>
    )
  })
}
