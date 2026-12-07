export function catalogTitle(
  t: (key: string) => string,
  entry?: { name?: string; name_en?: string; title_key?: string },
  locale?: string
) {
  const key = entry?.title_key
  const label = key ? t(key) : ''
  return label && label !== key
    ? label
    : (locale === 'en-US' && entry?.name_en) || entry?.name
}
