import { describe, expect, it } from 'vitest'
import { readSSOCallback } from './sso-callback-params'

describe('readSSOCallback', () => {
  it('ignores legacy fragment tokens and keeps only the local return target', () => {
    expect(
      readSSOCallback('?return_to=%2Fdsh%2F', '#access_token=secret&refresh_token=secret')
    ).toEqual({ returnTo: '/dsh/' })
  })

  it('returns the provider error without accepting credentials', () => {
    expect(readSSOCallback('?error=access_denied', '')).toEqual({
      error: 'access_denied',
    })
  })
})
