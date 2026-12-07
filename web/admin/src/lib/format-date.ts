/**
 * Locale-aware date helpers backed by date-fns.
 * A single formatting rule keeps audit logs, job timelines and tables consistent.
 */
import { addDays, format, formatDistanceToNow, startOfDay } from 'date-fns'
import { enUS, zhCN, type Locale } from 'date-fns/locale'

const DATETIME_PATTERN = 'yyyy-MM-dd HH:mm:ss'
const DATE_PATTERN = 'yyyy-MM-dd'

function activeLocale(): Locale {
  if (typeof document === 'undefined') return zhCN
  return document.documentElement.lang.toLowerCase().startsWith('zh')
    ? zhCN
    : enUS
}

function toDate(value?: string | null): Date | null {
  if (!value) return null
  const date = new Date(value)
  return Number.isNaN(date.getTime()) ? null : date
}

export function formatDateTime(
  value?: string | null,
  locale: Locale = activeLocale()
): string {
  const date = toDate(value)
  return date ? format(date, DATETIME_PATTERN, { locale }) : '-'
}

/** Formats an already-parsed Date, for pickers that hold Date objects. */
export function formatDay(date: Date, locale: Locale = activeLocale()): string {
  return format(date, DATE_PATTERN, { locale })
}

/** "3 minutes ago" / "3 分钟前" — used by job timelines and recent-activity lists. */
export function formatRelativeTime(
  value?: string | null,
  locale: Locale = activeLocale()
): string {
  const date = toDate(value)
  if (!date) return '-'
  return formatDistanceToNow(date, { addSuffix: true, locale })
}

/** Local midnight of the given day, as an RFC3339 string for range filters. */
export function dayStartIso(date: Date): string {
  return startOfDay(date).toISOString()
}

/**
 * Exclusive upper bound for "up to and including this day": local midnight of
 * the next day, so a range ending today still covers all of today.
 */
export function dayEndExclusiveIso(date: Date): string {
  return startOfDay(addDays(date, 1)).toISOString()
}
