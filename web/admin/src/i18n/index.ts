import { create } from 'zustand'
import { enUS } from './en-US'
import { zhCN } from './zh-CN'

export type Locale = 'zh-CN' | 'en-US'

const LOCALE_STORAGE_KEY = 'fde_locale'

function loadInitialLocale(): Locale {
  if (typeof window === 'undefined') return 'zh-CN'
  const saved = localStorage.getItem(LOCALE_STORAGE_KEY)
  if (saved === 'en-US' || saved === 'zh-CN') return saved
  return 'zh-CN'
}

const dictionaries = {
  'zh-CN': zhCN,
  'en-US': enUS,
} as const

function lookup(obj: Record<string, unknown>, path: string): string {
  const parts = path.split('.')
  let cur: unknown = obj
  for (const p of parts) {
    if (
      cur &&
      typeof cur === 'object' &&
      p in (cur as Record<string, unknown>)
    ) {
      cur = (cur as Record<string, unknown>)[p]
    } else {
      return path
    }
  }
  return typeof cur === 'string' ? cur : path
}

interface I18nState {
  locale: Locale
  setLocale: (locale: Locale) => void
}

const useI18nStore = create<I18nState>()((set) => ({
  locale: loadInitialLocale(),
  setLocale: (locale) => {
    if (typeof window !== 'undefined') {
      localStorage.setItem(LOCALE_STORAGE_KEY, locale)
      document.documentElement.lang = locale
    }
    set({ locale })
  },
}))

export function translate(
  locale: Locale,
  key: string,
  vars?: Record<string, string | number>
): string {
  let msg = lookup(
    dictionaries[locale] as unknown as Record<string, unknown>,
    key
  )
  if (vars) {
    for (const [k, v] of Object.entries(vars)) {
      msg = msg.split(`{${k}}`).join(String(v))
    }
  }
  return msg
}

export function translateCurrent(key: string) {
  return translate(useI18nStore.getState().locale, key)
}

export function useI18n() {
  const locale = useI18nStore((s) => s.locale)
  const setLocale = useI18nStore((s) => s.setLocale)
  const t = (key: string, vars?: Record<string, string | number>) =>
    translate(locale, key, vars)
  return { locale, setLocale, t }
}
