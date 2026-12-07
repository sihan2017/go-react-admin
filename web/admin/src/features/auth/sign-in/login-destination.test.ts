import { describe, expect, it, vi } from 'vitest'
import { adminPublicPath, followLoginDestination, loginDestination } from './login-destination'

describe('loginDestination', () => {
  it('allows an authorized same-origin DSH deep link', () => {
    expect(
      loginDestination('/session/abc?tab=log', ['dashboard'], ['dsh'])
    ).toEqual({ application: 'dsh', path: '/session/abc?tab=log' })
  })

  it('uses the independent DSH root for a DSH-only user', () => {
    expect(loginDestination(undefined, [], ['dsh'])).toEqual({ application: 'dsh', path: '/' })
    expect(loginDestination('/admin/users', [], ['dsh'])).toEqual({ application: 'dsh', path: '/' })
  })

  it('uses the Admin router root for an Admin user', () => {
    expect(loginDestination(undefined, ['dashboard'], ['admin', 'dsh'])).toEqual({ application: 'admin', path: '/' })
    expect(loginDestination('/session/abc', ['dashboard'], ['admin'])).toEqual({ application: 'admin', path: '/' })
  })

  it('maps an authorized public Admin deep link to its router-internal path', () => {
    expect(
      loginDestination('/admin/settings?tab=general', ['settings'], ['admin', 'dsh'])
    ).toEqual({ application: 'admin', path: '/settings?tab=general' })
  })

  it('rejects an unauthorized Admin page', () => {
    expect(loginDestination('/admin/roles', ['dashboard'], ['admin'])).toEqual({ application: 'admin', path: '/' })
  })

  it('rejects absolute, protocol-relative, malformed and unclean destinations', () => {
    for (const candidate of [
      'https://evil.example/session/abc',
      '//evil.example/session/abc',
      '/%zz',
      '/session\\@evil.example',
      '/session/../admin',
    ]) {
      expect(loginDestination(candidate, ['dashboard'], ['dsh'])).toEqual({ application: 'dsh', path: '/' })
    }
  })

  it('does not treat API, auth, OIDC or old Admin paths as DSH pages', () => {
    for (const candidate of [
      '/api/session/list',
      '/api/v1/users',
      '/auth/session',
      '/logout',
      '/oauth/token',
      '/oidc/login',
      '/.well-known/jwks.json',
      '/apps/dsh',
    ]) {
      expect(loginDestination(candidate, ['dashboard'], ['dsh'])).toEqual({ application: 'dsh', path: '/' })
    }
  })
})

describe('adminPublicPath', () => {
  it('prefixes an internal Admin target exactly once', () => {
    expect(adminPublicPath('/settings?tab=general')).toBe('/admin/settings?tab=general')
    expect(adminPublicPath('/admin/settings?tab=general')).toBe('/admin/settings?tab=general')
  })
})

describe('followLoginDestination', () => {
  it('opens DSH as a document and Admin through its router', async () => {
    const openAdmin = vi.fn()
    const openDsh = vi.fn()
    await followLoginDestination({ application: 'dsh', path: '/session/abc' }, openAdmin, openDsh)
    expect(openDsh).toHaveBeenCalledWith('/session/abc')
    expect(openAdmin).not.toHaveBeenCalled()

    await followLoginDestination({ application: 'admin', path: '/settings' }, openAdmin, openDsh)
    expect(openAdmin).toHaveBeenCalledWith('/settings')
    expect(openDsh).toHaveBeenCalledTimes(1)
  })
})
