/**
 * Resolves a stored attendance upload path (for example `/uploads/attendance/...`
 * or `/api/v1/uploads/...`) to a browser-loadable URL.
 *
 * In development (`import.meta.env.DEV`), `/uploads/*` and `/api/v1/uploads/*`
 * remain root-relative so Vite's `/uploads` proxy forwards requests to the
 * backend seamlessly regardless of localhost vs LAN IP access. In production,
 * relative paths resolve against `VITE_API_BASE_URL`'s origin.
 */
export function resolveFileUrl(url?: string | null): string {
  if (!url) return ''
  const trimmed = url.trim()
  if (!trimmed) return ''
  if (/^(https?:|data:|blob:)/i.test(trimmed)) return trimmed

  const normalized = trimmed.startsWith('/') ? trimmed : `/${trimmed}`

  if (
    typeof window !== 'undefined' &&
    (import.meta as { env?: { DEV?: boolean } }).env?.DEV &&
    (normalized.startsWith('/uploads/') || normalized.startsWith('/api/v1/uploads/'))
  ) {
    return normalized
  }

  const base = (import.meta as { env?: { VITE_API_BASE_URL?: string } }).env?.VITE_API_BASE_URL
  if (base && typeof window !== 'undefined') {
    try {
      const origin = new URL(base, window.location.origin).origin
      return `${origin}${normalized}`
    } catch {
      return normalized
    }
  }

  return normalized
}
