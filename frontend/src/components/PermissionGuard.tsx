import { ShieldAlert } from 'lucide-react'
import type { ReactNode } from 'react'
import { Navigate, useLocation } from 'react-router-dom'
import { useAuth } from '../contexts/auth-context'

interface PermissionGuardProps {
  permission?: string
  anyOf?: string[]
  children: ReactNode
  fallback?: ReactNode
}

export function PermissionGuard({ permission, anyOf, children, fallback = null }: PermissionGuardProps) {
  const { hasPermission } = useAuth()

  const allowedBySingle = permission ? hasPermission(permission) : true
  const allowedByAny = anyOf && anyOf.length > 0 ? anyOf.some((perm) => hasPermission(perm)) : true

  if (!allowedBySingle || !allowedByAny) {
    return <>{fallback}</>
  }

  return <>{children}</>
}

interface ProtectedRouteProps {
  permission?: string
  children: ReactNode
}

export function ProtectedRoute({ permission, children }: ProtectedRouteProps) {
  const { isAuthenticated, isLoading, logoutReason, hasPermission } = useAuth()
  const location = useLocation()

  if (isLoading) {
    return (
      <div className="flex min-h-screen items-center justify-center bg-[var(--bg-app)] text-[var(--text-secondary)]">
        <div className="flex flex-col items-center gap-3">
          <div className="h-8 w-8 animate-spin rounded-full border-2 border-[var(--primary)] border-t-transparent" />
          <p className="text-sm font-medium">Memuat sesi dan hak akses...</p>
        </div>
      </div>
    )
  }

  if (!isAuthenticated) {
    const loginPath =
      logoutReason === 'session_revoked'
        ? '/login?reason=session_revoked'
        : logoutReason === 'account_expired'
          ? '/login?reason=account_expired'
          : '/login'
    return <Navigate to={loginPath} state={{ from: location }} replace />
  }

  if (permission && !hasPermission(permission)) {
    return (
      <div className="mx-auto mt-16 max-w-md rounded-2xl border border-[var(--border-card)] bg-[var(--bg-surface)] p-8 text-center shadow-sm">
        <div className="mx-auto mb-4 flex h-12 w-12 items-center justify-center rounded-full bg-rose-500/10 text-rose-500">
          <ShieldAlert className="h-6 w-6" />
        </div>
        <h2 className="text-lg font-semibold text-[var(--text-primary)]">Akses Ditolak (403)</h2>
        <p className="mt-2 text-sm text-[var(--text-secondary)]">
          Anda tidak memiliki izin <code className="rounded bg-[var(--bg-muted)] px-1.5 py-0.5 text-xs">{permission}</code> pada cabang aktif saat ini.
        </p>
      </div>
    )
  }

  return <>{children}</>
}

