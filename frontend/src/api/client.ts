import axios, { AxiosError, type InternalAxiosRequestConfig } from 'axios'
import type { SessionLimitPayload } from '../types/iam'

export type { ApiEnvelope } from '../types/iam'

const apiBaseUrl = import.meta.env.VITE_API_BASE_URL
if (!apiBaseUrl) {
  console.error('VITE_API_BASE_URL is not configured in environment (.env)')
}

const parsedTimeout = Number(import.meta.env.VITE_REQUEST_TIMEOUT_MS)
const requestTimeoutMs = Number.isFinite(parsedTimeout) && parsedTimeout > 0 ? parsedTimeout : 15000

export const APP_NAME: string = import.meta.env.VITE_APP_NAME || 'ERP System'

export const ACCESS_TOKEN_KEY = 'access_token'
export const ACTIVE_OUTLET_KEY = 'active_outlet_id'

export type AuthFailureReason = 'session_revoked' | 'account_expired' | 'unauthorized'

let onUnauthorizedCallback: ((reason?: AuthFailureReason) => void) | null = null

export function registerUnauthorizedHandler(handler: (reason?: AuthFailureReason) => void) {
  onUnauthorizedCallback = handler
}

export const apiClient = axios.create({
  baseURL: apiBaseUrl,
  timeout: requestTimeoutMs,
  withCredentials: true,
  headers: {
    'Content-Type': 'application/json',
  },
})

interface RetryableRequestConfig extends InternalAxiosRequestConfig {
  _retry?: boolean
}

let isRefreshing = false
let refreshSubscribers: Array<(newToken: string | null) => void> = []

function notifyRefreshSubscribers(newToken: string | null) {
  refreshSubscribers.forEach((cb) => cb(newToken))
  refreshSubscribers = []
}

export function extractErrorCode(err: unknown): string | undefined {
  if (!axios.isAxiosError(err)) return undefined
  const body = err.response?.data as
    | { error?: unknown; data?: { error_code?: unknown }; error_code?: unknown }
    | undefined
  if (typeof body?.data?.error_code === 'string') return body.data.error_code
  if (typeof body?.error_code === 'string') return body.error_code
  if (typeof body?.error === 'string') return body.error
  return undefined
}

export function extractHttpStatus(err: unknown): number | undefined {
  return axios.isAxiosError(err) ? err.response?.status : undefined
}

/**
 * Reads the 409 SESSION_LIMIT_REACHED payload produced by the IAM handler.
 * The backend sends it inside the standard envelope: `{ success, message, data }`.
 */
export function extractSessionLimitPayload(err: unknown): SessionLimitPayload | null {
  if (!axios.isAxiosError(err) || err.response?.status !== 409) {
    return null
  }

  const body = err.response.data as { data?: Partial<SessionLimitPayload> } | undefined
  const data = body?.data
  if (!data || data.error_code !== 'SESSION_LIMIT_REACHED') {
    return null
  }

  return {
    error_code: 'SESSION_LIMIT_REACHED',
    max_active_sessions:
      typeof data.max_active_sessions === 'number' && data.max_active_sessions > 0
        ? data.max_active_sessions
        : 1,
    active_sessions: Array.isArray(data.active_sessions) ? data.active_sessions : [],
  }
}

let isRedirectingToLogin = false

function redirectToLoginReason(reason: 'session_revoked' | 'account_expired') {
  if (typeof window === 'undefined') return

  const { pathname, search } = window.location
  const target = `/login?reason=${reason}`
  if (pathname === '/login') {
    // Already on the login screen: make sure the informational banner is visible.
    if (!search.includes(`reason=${reason}`)) {
      window.history.replaceState(window.history.state, '', target)
    }
    return
  }

  if (isRedirectingToLogin) return
  isRedirectingToLogin = true
  window.location.assign(target)
}

function handleSessionRevoked() {
  localStorage.removeItem(ACCESS_TOKEN_KEY)
  localStorage.removeItem(ACTIVE_OUTLET_KEY)
  notifyRefreshSubscribers(null)
  onUnauthorizedCallback?.('session_revoked')
  redirectToLoginReason('session_revoked')
}

function handleAccountExpired() {
  localStorage.removeItem(ACCESS_TOKEN_KEY)
  localStorage.removeItem(ACTIVE_OUTLET_KEY)
  notifyRefreshSubscribers(null)
  onUnauthorizedCallback?.('account_expired')
  redirectToLoginReason('account_expired')
}

apiClient.interceptors.request.use((config) => {
  const token = localStorage.getItem(ACCESS_TOKEN_KEY)
  if (token) {
    config.headers.Authorization = `Bearer ${token}`
  }

  const activeOutletId = localStorage.getItem(ACTIVE_OUTLET_KEY)
  if (activeOutletId && activeOutletId !== 'global') {
    config.headers['X-Outlet-ID'] = activeOutletId
  }

  // Let the browser set multipart boundary for FormData uploads. The axios
  // default application/json header would break multipart parsing.
  const isFormData = typeof FormData !== 'undefined' && config.data instanceof FormData
  if (isFormData) {
    delete config.headers['Content-Type']
    delete config.headers['content-type']
  }

  const method = config.method?.toUpperCase()
  if (method === 'POST' || method === 'PUT' || method === 'PATCH') {
    if (!config.headers['X-Idempotency-Key']) {
      config.headers['X-Idempotency-Key'] = generateUUID()
    }
  }

  return config
})

apiClient.interceptors.response.use(
  (response) => response,
  async (error: AxiosError) => {
    const originalRequest = error.config as RetryableRequestConfig | undefined
    const status = error.response?.status

    if (!originalRequest || status !== 401) {
      return Promise.reject(error)
    }

    const requestUrl = originalRequest.url || ''
    const errCode = extractErrorCode(error)

    // Instant session revocation / account expiry checks: never attempt a refresh,
    // clear local state and redirect (login endpoint itself just returns the error).
    if (errCode === 'SESSION_REVOKED' && !requestUrl.includes('/auth/login')) {
      handleSessionRevoked()
      return Promise.reject(error)
    }

    if (errCode === 'ACCOUNT_EXPIRED' && !requestUrl.includes('/auth/login')) {
      handleAccountExpired()
      return Promise.reject(error)
    }

    if (requestUrl.includes('/auth/login') || requestUrl.includes('/auth/refresh') || originalRequest._retry) {
      return Promise.reject(error)
    }

    originalRequest._retry = true

    if (isRefreshing) {
      return new Promise((resolve, reject) => {
        refreshSubscribers.push((newToken) => {
          if (!newToken) {
            reject(error)
            return
          }
          originalRequest.headers.Authorization = `Bearer ${newToken}`
          resolve(apiClient(originalRequest))
        })
      })
    }

    isRefreshing = true
    try {
      const refreshRes = await axios.post<{
        success: boolean
        data: { access_token: string }
      }>(
        `${apiBaseUrl}/auth/refresh`,
        {},
        {
          withCredentials: true,
          timeout: requestTimeoutMs,
        },
      )

      const newToken = refreshRes.data?.data?.access_token
      if (!newToken) {
        throw new Error('Refresh response missing access_token')
      }

      localStorage.setItem(ACCESS_TOKEN_KEY, newToken)
      notifyRefreshSubscribers(newToken)

      originalRequest.headers.Authorization = `Bearer ${newToken}`
      return apiClient(originalRequest)
    } catch (refreshError) {
      const refreshErrCode = extractErrorCode(refreshError)
      if (refreshErrCode === 'SESSION_REVOKED') {
        handleSessionRevoked()
      } else if (refreshErrCode === 'ACCOUNT_EXPIRED') {
        handleAccountExpired()
      } else {
        localStorage.removeItem(ACCESS_TOKEN_KEY)
        notifyRefreshSubscribers(null)
        onUnauthorizedCallback?.('unauthorized')
      }
      return Promise.reject(refreshError)
    } finally {
      isRefreshing = false
    }
  },
)

export function extractErrorMessage(err: unknown, fallback = 'Terjadi kesalahan pada permintaan'): string {
  if (axios.isAxiosError(err)) {
    const data = err.response?.data as { message?: string } | undefined
    if (data?.message) {
      return data.message
    }
    if (err.message) {
      return err.message
    }
  } else if (err instanceof Error) {
    return err.message
  }
  return fallback
}

export function generateUUID(): string {
  // 1. Gunakan crypto.randomUUID jika berjalan di HTTPS / localhost
  if (typeof crypto !== 'undefined' && typeof crypto.randomUUID === 'function') {
    return crypto.randomUUID()
  }

  // 2. Fallback aman menggunakan crypto.getRandomValues untuk akses HTTP via IP LAN (HP)
  if (typeof crypto !== 'undefined' && typeof crypto.getRandomValues === 'function') {
    const bytes = new Uint8Array(16)
    crypto.getRandomValues(bytes)
    bytes[6] = (bytes[6] & 0x0f) | 0x40 // UUID v4
    bytes[8] = (bytes[8] & 0x3f) | 0x80 // Variant 10
    const hex = Array.from(bytes, (b) => b.toString(16).padStart(2, '0')).join('')
    return `${hex.slice(0, 8)}-${hex.slice(8, 12)}-${hex.slice(12, 16)}-${hex.slice(16, 20)}-${hex.slice(20)}`
  }

  // 3. Fallback terakhir
  return 'xxxxxxxx-xxxx-4xxx-yxxx-xxxxxxxxxxxx'.replace(/[xy]/g, (c) => {
    const r = (Math.random() * 16) | 0
    const v = c === 'x' ? r : (r & 0x3) | 0x8
    return v.toString(16)
  })
}
