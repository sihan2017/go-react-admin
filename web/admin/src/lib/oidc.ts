import { getAppConfig } from '@/lib/config'

const PKCE_VERIFIER_KEY = 'fde_pkce_verifier'
const PKCE_STATE_KEY = 'fde_pkce_state'

function base64UrlEncode(buf: ArrayBuffer): string {
  const bytes = new Uint8Array(buf)
  let str = ''
  for (const b of bytes) str += String.fromCharCode(b)
  return btoa(str).replace(/\+/g, '-').replace(/\//g, '_').replace(/=+$/, '')
}

function randomString(len = 48): string {
  const arr = new Uint8Array(len)
  crypto.getRandomValues(arr)
  return base64UrlEncode(arr.buffer)
}

export async function startOIDCLogin(): Promise<void> {
  const cfg = getAppConfig()
  const verifier = randomString(48)
  const state = randomString(24)
  sessionStorage.setItem(PKCE_VERIFIER_KEY, verifier)
  sessionStorage.setItem(PKCE_STATE_KEY, state)

  const digest = await crypto.subtle.digest(
    'SHA-256',
    new TextEncoder().encode(verifier)
  )
  const challenge = base64UrlEncode(digest)

  const redirectUri = `${window.location.origin}/auth/callback`
  const params = new URLSearchParams({
    client_id: cfg.oidcClient,
    redirect_uri: redirectUri,
    response_type: 'code',
    scope: 'openid profile email offline_access',
    state,
    code_challenge: challenge,
    code_challenge_method: 'S256',
  })
  const base = cfg.apiBaseUrl || ''
  window.location.href = `${base}/authorize?${params.toString()}`
}

export async function exchangeOIDCCode(
  code: string,
  state: string
): Promise<{
  access_token: string
  refresh_token?: string
}> {
  const expectedState = sessionStorage.getItem(PKCE_STATE_KEY)
  const verifier = sessionStorage.getItem(PKCE_VERIFIER_KEY)
  if (!verifier || (expectedState && expectedState !== state)) {
    throw new Error('Invalid or expired OIDC state/verifier')
  }
  const cfg = getAppConfig()
  const redirectUri = `${window.location.origin}/auth/callback`
  const body = new URLSearchParams({
    grant_type: 'authorization_code',
    client_id: cfg.oidcClient,
    code,
    redirect_uri: redirectUri,
    code_verifier: verifier,
  })

  const res = await fetch(`${cfg.apiBaseUrl}/oauth/token`, {
    method: 'POST',
    headers: { 'Content-Type': 'application/x-www-form-urlencoded' },
    body: body.toString(),
  })
  if (!res.ok) {
    const txt = await res.text()
    throw new Error(`Token exchange failed: ${txt}`)
  }
  sessionStorage.removeItem(PKCE_VERIFIER_KEY)
  sessionStorage.removeItem(PKCE_STATE_KEY)
  return res.json()
}
