export type SSOCallbackParameters =
  | { error: string; returnTo?: never }
  | { returnTo?: string; error?: never }

/** Reads only local navigation state; credentials never come from the URL. */
export function readSSOCallback(
  search: string,
  _legacyFragment: string
): SSOCallbackParameters {
  const params = new URLSearchParams(search)
  const error = params.get('error')
  if (error) return { error }
  return { returnTo: params.get('return_to') || undefined }
}
