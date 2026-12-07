export interface OAuthClientForm {
  id: string
  name: string
  is_confidential: boolean
  redirect_uris: string
  post_logout_uris: string
  grant_types: string[]
  scopes: string
}

export function splitLines(value: string): string[] {
  return value
    .split('\n')
    .map((s) => s.trim())
    .filter(Boolean)
}

export function splitList(value: string): string[] {
  return value
    .split(/[,\s]+/)
    .map((s) => s.trim())
    .filter(Boolean)
}

/**
 * Mirrors the server-side rules so users get immediate feedback instead of a 400.
 * Returns an i18n key suffix under `oauthClients.errors`, or null when valid.
 */
export function validateOAuthClientForm(
  form: OAuthClientForm,
  editing: boolean
): string | null {
  if (!editing && !/^[a-z][a-z0-9]([a-z0-9._-]{0,62})$/.test(form.id.trim())) {
    return 'invalidId'
  }
  if (!form.name.trim()) return 'nameRequired'
  const redirects = splitLines(form.redirect_uris)
  if (
    form.grant_types.includes('authorization_code') &&
    redirects.length === 0
  ) {
    return 'redirectRequired'
  }
  for (const uri of [...redirects, ...splitLines(form.post_logout_uris)]) {
    try {
      const parsed = new URL(uri)
      if (parsed.protocol === 'http:') {
        const host = parsed.hostname
        if (host !== 'localhost' && host !== '127.0.0.1' && host !== '::1') {
          return 'httpsRequired'
        }
      }
    } catch {
      return 'invalidUri'
    }
  }
  if (
    form.grant_types.includes('client_credentials') &&
    !form.is_confidential
  ) {
    return 'clientCredentialsNeedsSecret'
  }
  return null
}
