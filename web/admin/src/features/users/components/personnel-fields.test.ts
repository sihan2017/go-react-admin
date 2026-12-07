import { describe, expect, it } from 'vitest'
import { contactPayload } from './contacts'

describe('personnel contact payload', () => {
  it('omits masked values the user has not changed and rejects edits to read-only fields', () => {
    const fields = {
      'org.user.phone': { read_mode: 'masked', writable: true },
      'org.user.email': { read_mode: 'plain', writable: false },
    } as const
    expect(
      contactPayload(
        fields,
        { email: 'changed@example.test' },
        { phone: '138****1234' }
      )
    ).toEqual({})
    expect(
      contactPayload(fields, { phone: '13800001234' }, { phone: '138****1234' })
    ).toEqual({ phone: '13800001234' })
  })
})
