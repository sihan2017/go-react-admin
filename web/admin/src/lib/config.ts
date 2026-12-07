interface AppRuntimeConfig {
  title: string
  apiBaseUrl: string
  oidcIssuer: string
  oidcClient: string
  mode: 'standalone' | 'distributed' | string
}

declare global {
  interface Window {
    __APP_CONFIG__?: Partial<AppRuntimeConfig>
  }
}

export function getAppConfig(): AppRuntimeConfig {
  const w = typeof window !== 'undefined' ? window.__APP_CONFIG__ : undefined
  return {
    title: w?.title || 'Go React Admin',
    apiBaseUrl: w?.apiBaseUrl || '',
    oidcIssuer:
      w?.oidcIssuer ||
      (typeof window !== 'undefined' ? window.location.origin : ''),
    oidcClient: w?.oidcClient || 'admin-web',
    mode: w?.mode || 'standalone',
  }
}
