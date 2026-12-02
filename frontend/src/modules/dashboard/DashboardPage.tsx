import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query'
import {
  Activity,
  Building2,
  CheckCircle2,
  KeyRound,
  Laptop,
  RefreshCw,
  Shield,
  Trash2,
  Users,
  XCircle,
} from 'lucide-react'
import { Link } from 'react-router-dom'
import { apiClient, type ApiEnvelope } from '../../api/client'
import { authApi } from '../../api/iam'
import { PermissionGuard } from '../../components/PermissionGuard'
import { useAuth } from '../../contexts/auth-context'

interface HealthStatus {
  status: string
  env?: string
}

export function DashboardPage() {
  const { user, activeOutletId } = useAuth()
  const queryClient = useQueryClient()

  const healthQuery = useQuery({
    queryKey: ['system-health'],
    queryFn: async () => {
      const res = await apiClient.get<ApiEnvelope<HealthStatus>>('/health')
      return res.data
    },
  })

  const sessionsQuery = useQuery({
    queryKey: ['my-sessions'],
    queryFn: authApi.mySessions,
  })

  const revokeSessionMutation = useMutation({
    mutationFn: (sessionId: string) => authApi.revokeMySession(sessionId),
    onSuccess: () => {
      void queryClient.invalidateQueries({ queryKey: ['my-sessions'] })
    },
  })

  const activeOutlet = user?.accessible_outlets.find((o) => o.id === activeOutletId)

  return (
    <div className="space-y-6">
      <div className="flex flex-col gap-2 sm:flex-row sm:items-center sm:justify-between">
        <div>
          <h1 className="text-2xl font-bold tracking-tight text-[var(--text-primary)]">
            Selamat datang, {user?.profile.full_name}
          </h1>
          <p className="text-sm text-[var(--text-secondary)]">
            Ringkasan keamanan sesi, cakupan cabang aktif, dan kontrol akses IAM.
          </p>
        </div>

        <button
          type="button"
          onClick={() => {
            void healthQuery.refetch()
            void sessionsQuery.refetch()
          }}
          className="inline-flex items-center gap-2 self-start rounded-xl border border-[var(--border-card)] bg-[var(--bg-surface)] px-3.5 py-2 text-xs font-semibold text-[var(--text-primary)] shadow-xs transition hover:border-[var(--primary)]"
        >
          <RefreshCw className="h-3.5 w-3.5" />
          <span>Muat Ulang Status</span>
        </button>
      </div>

      {/* Summary KPI Cards */}
      <div className="grid gap-4 sm:grid-cols-2 lg:grid-cols-4">
        <div className="rounded-2xl border border-[var(--border-card)] bg-[var(--bg-surface)] p-5 shadow-xs">
          <div className="flex items-center justify-between">
            <span className="text-xs font-semibold uppercase tracking-wider text-[var(--text-secondary)]">
              Backend API
            </span>
            <Activity className="h-4 w-4 text-[var(--primary)]" />
          </div>
          <div className="mt-3 flex items-center gap-2">
            {healthQuery.isLoading && <span className="text-sm text-[var(--text-secondary)]">Memeriksa...</span>}
            {healthQuery.isError && (
              <span className="inline-flex items-center gap-1.5 text-sm font-semibold text-rose-500">
                <XCircle className="h-4 w-4" /> Offline
              </span>
            )}
            {healthQuery.data && (
              <span className="inline-flex items-center gap-1.5 text-sm font-semibold text-emerald-600 dark:text-emerald-400">
                <CheckCircle2 className="h-4 w-4" /> Healthy ({healthQuery.data.data.env || 'api'})
              </span>
            )}
          </div>
        </div>

        <div className="rounded-2xl border border-[var(--border-card)] bg-[var(--bg-surface)] p-5 shadow-xs">
          <div className="flex items-center justify-between">
            <span className="text-xs font-semibold uppercase tracking-wider text-[var(--text-secondary)]">
              Konteks Cabang
            </span>
            <Building2 className="h-4 w-4 text-[var(--primary)]" />
          </div>
          <div className="mt-3 text-sm font-bold text-[var(--text-primary)]">
            {activeOutlet ? `[${activeOutlet.code}] ${activeOutlet.name}` : 'Semua Cabang / Pusat (Global)'}
          </div>
        </div>

        <div className="rounded-2xl border border-[var(--border-card)] bg-[var(--bg-surface)] p-5 shadow-xs">
          <div className="flex items-center justify-between">
            <span className="text-xs font-semibold uppercase tracking-wider text-[var(--text-secondary)]">
              Effective Scope
            </span>
            <Shield className="h-4 w-4 text-[var(--primary)]" />
          </div>
          <div className="mt-3">
            <span className="inline-flex rounded-lg bg-[var(--primary-soft-bg)] px-2.5 py-1 text-xs font-bold text-[var(--primary-soft-text)]">
              {user?.effective_scope ?? 'SELF'}
            </span>
          </div>
        </div>

        <div className="rounded-2xl border border-[var(--border-card)] bg-[var(--bg-surface)] p-5 shadow-xs">
          <div className="flex items-center justify-between">
            <span className="text-xs font-semibold uppercase tracking-wider text-[var(--text-secondary)]">
              Permission Aktif
            </span>
            <KeyRound className="h-4 w-4 text-[var(--primary)]" />
          </div>
          <div className="mt-3 text-2xl font-bold text-[var(--text-primary)]">
            {user?.permissions.length ?? 0}
          </div>
        </div>
      </div>

      {/* Quick Actions */}
      <div className="grid gap-4 md:grid-cols-2">
        <PermissionGuard permission="iam:role:read">
          <Link
            to="/iam/roles"
            className="group rounded-2xl border border-[var(--border-card)] bg-[var(--bg-surface)] p-6 transition hover:border-[var(--primary)]"
          >
            <div className="flex items-center gap-3">
              <div className="flex h-11 w-11 items-center justify-center rounded-xl bg-[var(--primary-soft-bg)] text-[var(--primary-soft-text)]">
                <KeyRound className="h-5 w-5" />
              </div>
              <div>
                <h2 className="text-base font-bold text-[var(--text-primary)] group-hover:text-[var(--primary)]">
                  Matriks Role &amp; Permission (Shield)
                </h2>
                <p className="text-xs text-[var(--text-secondary)]">
                  Atur peran, data scope, batas sesi perangkat, dan matriks hak akses granular per resource.
                </p>
              </div>
            </div>
          </Link>
        </PermissionGuard>

        <PermissionGuard permission="iam:user:read">
          <Link
            to="/iam/users"
            className="group rounded-2xl border border-[var(--border-card)] bg-[var(--bg-surface)] p-6 transition hover:border-[var(--primary)]"
          >
            <div className="flex items-center gap-3">
              <div className="flex h-11 w-11 items-center justify-center rounded-xl bg-[var(--primary-soft-bg)] text-[var(--primary-soft-text)]">
                <Users className="h-5 w-5" />
              </div>
              <div>
                <h2 className="text-base font-bold text-[var(--text-primary)] group-hover:text-[var(--primary)]">
                  Manajemen Pengguna &amp; Multi-Cabang
                </h2>
                <p className="text-xs text-[var(--text-secondary)]">
                  Kelola akun staf, penugasan role lintas cabang, dan putus paksa sesi login aktif.
                </p>
              </div>
            </div>
          </Link>
        </PermissionGuard>
      </div>

      {/* Personal Active Sessions */}
      <div className="rounded-2xl border border-[var(--border-card)] bg-[var(--bg-surface)] p-6 shadow-xs">
        <div className="mb-4 flex items-center justify-between">
          <div>
            <h2 className="text-base font-bold text-[var(--text-primary)]">Perangkat Login Aktif Anda</h2>
            <p className="text-xs text-[var(--text-secondary)]">
              Daftar perangkat yang saat ini memiliki refresh token aktif untuk akun Anda.
            </p>
          </div>
          <span className="rounded-full bg-[var(--primary-soft-bg)] px-2.5 py-1 text-xs font-semibold text-[var(--primary-soft-text)]">
            {sessionsQuery.data?.length ?? 0} Sesi
          </span>
        </div>

        <div className="divide-y divide-[var(--border-card)]">
          {sessionsQuery.isLoading && (
            <p className="py-4 text-sm text-[var(--text-secondary)]">Memuat sesi aktif...</p>
          )}
          {sessionsQuery.data?.map((session) => (
            <div key={session.id} className="flex flex-col gap-3 py-3 sm:flex-row sm:items-center sm:justify-between">
              <div className="flex items-start gap-3">
                <div className="mt-0.5 flex h-9 w-9 shrink-0 items-center justify-center rounded-xl bg-[var(--bg-muted)] text-[var(--text-secondary)]">
                  <Laptop className="h-4 w-4" />
                </div>
                <div>
                  <div className="flex items-center gap-2">
                    <span className="text-sm font-semibold text-[var(--text-primary)]">
                      {session.device_info || 'Browser Session'}
                    </span>
                    {session.is_current && (
                      <span className="rounded-md bg-emerald-500/15 px-2 py-0.5 text-[11px] font-semibold text-emerald-600 dark:text-emerald-400">
                        Perangkat Ini
                      </span>
                    )}
                  </div>
                  <div className="mt-0.5 text-xs text-[var(--text-secondary)]">
                    IP: {session.ip_address || '-'} &bull; Terakhir aktif:{' '}
                    {new Date(session.last_used_at).toLocaleString('id-ID')}
                  </div>
                </div>
              </div>

              {!session.is_current && (
                <button
                  type="button"
                  disabled={revokeSessionMutation.isPending}
                  onClick={() => revokeSessionMutation.mutate(session.id)}
                  className="inline-flex items-center gap-1.5 self-start rounded-xl border border-rose-500/30 px-3 py-1.5 text-xs font-semibold text-rose-600 transition hover:bg-rose-500/10 dark:text-rose-400 sm:self-auto"
                >
                  <Trash2 className="h-3.5 w-3.5" />
                  <span>Putus Sesi</span>
                </button>
              )}
            </div>
          ))}
        </div>
      </div>
    </div>
  )
}
