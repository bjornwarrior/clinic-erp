import { createContext, useContext } from 'react'
import type { AuthFailureReason } from '../api/client'
import type { LoginPayload, MeResponse } from '../types/iam'

export interface AuthContextValue {
  user: MeResponse | null
  isAuthenticated: boolean
  isLoading: boolean
  logoutReason: AuthFailureReason | null
  activeOutletId: number | null
  setActiveOutletId: (outletId: number | null) => Promise<void>
  login: (payload: LoginPayload) => Promise<void>
  logout: () => Promise<void>
  refreshProfile: () => Promise<void>
  hasPermission: (permission: string) => boolean
}

export const AuthContext = createContext<AuthContextValue | undefined>(undefined)

export function useAuth() {
  const ctx = useContext(AuthContext)
  if (!ctx) {
    throw new Error('useAuth must be used within AuthProvider')
  }
  return ctx
}
