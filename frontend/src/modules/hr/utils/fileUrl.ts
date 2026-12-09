/**
 * Resolves an uploaded file path (for example `/uploads/hr/photos/avatar.png`)
 * to an absolute URL that points at the backend origin, not the frontend dev
 * server. Absolute URLs (http/data/blob) are returned untouched.
 */
export function fileUrl(url?: string | null): string {
  if (!url) return ''
  if (/^(https?:|data:|blob:)/i.test(url)) return url

  const normalized = url.startsWith('/') ? url : `/${url}`
  const base = (import.meta as any).env?.VITE_API_BASE_URL || 'http://localhost:8080/api/v1'

  try {
    const origin = new URL(base, window.location.origin).origin
    return `${origin}${normalized}`
  } catch {
    return normalized
  }
}
