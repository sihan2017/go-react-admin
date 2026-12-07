import { describe, expect, it } from 'vitest'
import {
  type OAuthClientForm,
  splitList,
  validateOAuthClientForm,
} from './validate'

const base: OAuthClientForm = {
  id: 'report-portal',
  name: '经营分析门户',
  is_confidential: false,
  redirect_uris: 'https://portal.example.com/auth/callback',
  post_logout_uris: '',
  grant_types: ['authorization_code', 'refresh_token'],
  scopes: 'openid, profile',
}

describe('validateOAuthClientForm', () => {
  it('accepts a well-formed public PKCE client', () => {
    expect(validateOAuthClientForm(base, false)).toBeNull()
  })

  it('rejects an invalid client_id only while creating', () => {
    expect(
      validateOAuthClientForm({ ...base, id: 'Report Portal' }, false)
    ).toBe('invalidId')
    expect(
      validateOAuthClientForm({ ...base, id: 'Report Portal' }, true)
    ).toBeNull()
  })

  it('requires a name', () => {
    expect(validateOAuthClientForm({ ...base, name: '  ' }, false)).toBe(
      'nameRequired'
    )
  })

  it('requires a redirect uri for authorization_code grants', () => {
    expect(
      validateOAuthClientForm(
        { ...base, redirect_uris: '', grant_types: ['authorization_code'] },
        false
      )
    ).toBe('redirectRequired')
  })

  it('allows client_credentials without a redirect uri', () => {
    expect(
      validateOAuthClientForm(
        {
          ...base,
          redirect_uris: '',
          is_confidential: true,
          grant_types: ['client_credentials'],
        },
        false
      )
    ).toBeNull()
  })

  it('rejects plain http outside localhost', () => {
    expect(
      validateOAuthClientForm(
        { ...base, redirect_uris: 'http://portal.example.com/cb' },
        false
      )
    ).toBe('httpsRequired')
    expect(
      validateOAuthClientForm(
        { ...base, redirect_uris: 'http://localhost:5173/auth/callback' },
        false
      )
    ).toBeNull()
  })

  it('rejects uris without a scheme', () => {
    expect(
      validateOAuthClientForm(
        { ...base, redirect_uris: 'portal/callback' },
        false
      )
    ).toBe('invalidUri')
  })

  it('requires a confidential client for client_credentials', () => {
    expect(
      validateOAuthClientForm(
        { ...base, grant_types: ['client_credentials'] },
        false
      )
    ).toBe('clientCredentialsNeedsSecret')
  })
})

describe('splitList', () => {
  it('splits on commas and whitespace and drops empties', () => {
    expect(splitList('openid, profile  email ')).toEqual([
      'openid',
      'profile',
      'email',
    ])
  })
})
