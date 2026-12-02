import { useQuery, useQueryClient } from '@tanstack/react-query'
import { useCallback, useEffect, useState, type ReactNode } from 'react'
import { ACCESS_TOKEN_KEY, ACTIVE_OUTLET_KEY, registerUnauthorizedHandler, type AuthFailureReason } from '../api/client'
import { authApi } from '../api/iam'
import type { LoginPayload, MeResponse } from '../types/iam'
import { AuthContext } from './auth-context'

function readStoredOutletId(): number | null {
  const raw = localStorage.getItem(ACTIVE_OUTLET_KEY)
  if (!raw || raw === 'global') {
    return null
  }
  const parsed = Number(raw)
  return Number.isInteger(parsed) && parsed > 0 ? parsed : null
}

function normalizeOutletSelection(me: MeResponse, current: number | null): number | null {
  if (current !== null) {
    const valid = me.accessible_outlets.some((o) => o.id === current)
    if (valid) {
      return current
    }
  }
  if (me.has_global_role) {
    return null
  }
  return me.accessible_outlets.length > 0 ? me.accessible_outlets[0].id : null
}

function persistOutletId(outletId: number | null) {
  localStorage.setItem(ACTIVE_OUTLET_KEY, outletId === null ? 'global' : String(outletId))
}

export function AuthProvider({ children }: { children: ReactNode }) {
  const queryClient = useQueryClient()
  const [hasToken, setHasToken] = useState<boolean>(() => Boolean(localStorage.getItem(ACCESS_TOKEN_KEY)))
  const [activeOutletId, setActiveOutletIdState] = useState<number | null>(readStoredOutletId)
  const [logoutReason, setLogoutReason] = useState<AuthFailureReason | null>(null)

  const clearAuth = useCallback(
    (reason?: AuthFailureReason) => {
      localStorage.removeItem(ACCESS_TOKEN_KEY)
      setHasToken(false)
      setLogoutReason(reason ?? null)
      queryClient.setQueryData(['auth-me'], null)
      queryClient.clear()
    },
    [queryClient],
  )

  useEffect(() => {
    registerUnauthorizedHandler(clearAuth)
  }, [clearAuth])

  const meQuery = useQuery({
    queryKey: ['auth-me'],
    queryFn: async () => {
      const me = await authApi.me()
      const storedOutlet = readStoredOutletId()
      const resolvedOutlet = normalizeOutletSelection(me, storedOutlet)
      if (resolvedOutlet !== storedOutlet) {
        persistOutletId(resolvedOutlet)
        setActiveOutletIdState(resolvedOutlet)
        return authApi.me()
      }
      setActiveOutletIdState(resolvedOutlet)
      return me
    },
    enabled: hasToken,
    retry: false,
  })

  const user = hasToken ? (meQuery.data ?? null) : null
  const isLoading = hasToken && meQuery.isLoading

  const login = async (payload: LoginPayload) => {
    const res = await authApi.login(payload)
    localStorage.setItem(ACCESS_TOKEN_KEY, res.access_token)
    setLogoutReason(null)
    setHasToken(true)

    const resolvedOutlet = normalizeOutletSelection(res.user, readStoredOutletId())
    persistOutletId(resolvedOutlet)
    setActiveOutletIdState(resolvedOutlet)

    if (resolvedOutlet !== null) {
      const scopedMe = await authApi.me()
      queryClient.setQueryData(['auth-me'], scopedMe)
    } else {
      queryClient.setQueryData(['auth-me'], res.user)
    }
  }

  const logout = async () => {
    try {
      await authApi.logout()
    } catch {
      // Ignore errors when clearing local session
    } finally {
      clearAuth()
    }
  }

  const setActiveOutletId = async (outletId: number | null) => {
    persistOutletId(outletId)
    setActiveOutletIdState(outletId)
    try {
      const me = await authApi.me()
      queryClient.setQueryData(['auth-me'], me)
      await queryClient.invalidateQueries({
        predicate: (query) => query.queryKey[0] !== 'auth-me',
      })
    } catch {
      // Handled by interceptor if unauthorized
    }
  }

  const refreshProfile = async () => {
    await queryClient.invalidateQueries({ queryKey: ['auth-me'] })
  }

  const hasPermission = (permission: string) => {
    if (!user) return false
    return user.permissions.includes(permission)
  }

  return (
    <AuthContext.Provider
      value={{
        user,
        isAuthenticated: user !== null,
        isLoading,
        logoutReason,
        activeOutletId,
        setActiveOutletId,
        login,
        logout,
        refreshProfile,
        hasPermission,
      }}
    >
      {children}
    </AuthContext.Provider>
  )
}
