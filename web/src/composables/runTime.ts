export function elapsedSeconds(start?: string, end?: string) {
  if (!start || !end) return null
  const difference = Date.parse(end) - Date.parse(start)
  return Number.isFinite(difference) && difference >= 0 ? Math.round(difference / 1000) : null
}

export function formatDuration(seconds: number | null, locale: string) {
  if (seconds === null) return '—'
  const units: { value: number; unit: Intl.NumberFormatOptions['unit'] }[] = [
    { value: Math.floor(seconds / 3600), unit: 'hour' },
    { value: Math.floor(seconds / 60) % 60, unit: 'minute' },
    { value: seconds % 60, unit: 'second' },
  ]
  const visible = units.filter(item => item.value > 0).slice(0, 2)
  return (visible.length ? visible : units.slice(-1)).map(({ value, unit }) =>
    new Intl.NumberFormat(locale, { style: 'unit', unit, unitDisplay: 'narrow' }).format(value),
  ).join(' ')
}

export function formatStamp(value: string | undefined, locale: string) {
  return value ? new Date(value).toLocaleString(locale, { dateStyle: 'medium', timeStyle: 'short' }) : '—'
}

export function runningDuration(start: string | undefined, finish: string | undefined, running: boolean, now: number) {
  return elapsedSeconds(start, finish ?? (running ? new Date(now).toISOString() : undefined))
}
