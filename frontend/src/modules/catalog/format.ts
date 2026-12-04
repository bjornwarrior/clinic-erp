const idNumberFormatter = new Intl.NumberFormat('id-ID', {
  maximumFractionDigits: 4,
})

export function formatRupiah(value: number | null | undefined, currencyCode = 'IDR'): string {
  if (value === null || value === undefined || Number.isNaN(Number(value))) {
    return '-'
  }
  const code = (currencyCode || 'IDR').toUpperCase()
  try {
    return new Intl.NumberFormat('id-ID', {
      style: 'currency',
      currency: code,
      maximumFractionDigits: 2,
    }).format(Number(value))
  } catch {
    return `${code} ${idNumberFormatter.format(Number(value))}`
  }
}

export function formatNumber(value: number | null | undefined): string {
  if (value === null || value === undefined || Number.isNaN(Number(value))) {
    return '-'
  }
  return idNumberFormatter.format(Number(value))
}

export function formatDateTime(value: string | null | undefined): string {
  if (!value) return '-'
  const date = new Date(value)
  if (Number.isNaN(date.getTime())) return '-'
  return new Intl.DateTimeFormat('id-ID', {
    dateStyle: 'medium',
    timeStyle: 'short',
  }).format(date)
}

export function formatDate(value: string | null | undefined): string {
  if (!value) return '-'
  const date = new Date(value)
  if (Number.isNaN(date.getTime())) return '-'
  return new Intl.DateTimeFormat('id-ID', { dateStyle: 'medium' }).format(date)
}

export function toDateInputValue(value: string | null | undefined): string {
  if (!value) return ''
  return value.slice(0, 10)
}

export function toIsoTimestamp(dateInput: string): string {
  if (!dateInput) {
    return new Date().toISOString()
  }
  const parsed = new Date(`${dateInput}T00:00:00`)
  if (Number.isNaN(parsed.getTime())) {
    return new Date().toISOString()
  }
  return parsed.toISOString()
}

export function humanizeEnum(value: string | null | undefined): string {
  if (!value) return '-'
  return value
    .toLowerCase()
    .split('_')
    .filter(Boolean)
    .map((part) => part.charAt(0).toUpperCase() + part.slice(1))
    .join(' ')
}

export function todayDateInput(): string {
  return new Date().toISOString().slice(0, 10)
}
