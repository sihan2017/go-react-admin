import { type FieldAccessMap } from '@/features/access/types'

export const contacts = ['phone', 'email'] as const
export type Contact = (typeof contacts)[number]
export function contactPayload(
  fields: FieldAccessMap | undefined,
  values: Partial<Record<Contact, string>>,
  original?: Partial<Record<Contact, string>>
) {
  return Object.fromEntries(
    contacts.flatMap((contact) => {
      const value = values[contact]
      if (
        !fields?.[`org.user.${contact}`]?.writable ||
        value === undefined ||
        value === original?.[contact]
      )
        return []
      return [[contact, value]]
    })
  )
}
