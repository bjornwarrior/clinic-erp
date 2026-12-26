import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query'
import { KeyRound, Lock, Pencil, Plus, ShieldCheck, Trash2, Users } from 'lucide-react'
import { useState } from 'react'
import { Link } from 'react-router-dom'
import { extractErrorMessage } from '../../api/client'
import { iamRolesApi } from '../../api/iam'
import { PermissionGuard } from '../../components/PermissionGuard'
import type { RoleScope, RoleSummary } from '../../types/iam'

const SCOPE_STYLES: Record<string, string> = {
  GLOBAL: 'bg-[var(--primary-soft-bg)] text-[var(--primary-soft-text)]',
  OUTLET: 'bg-amber-500/15 text-amber-700 dark:text-amber-300',
  SELF: 'bg-slate-500/15 text-slate-700 dark:text-slate-300',
}

export function RolesListPage() {
  const queryClient = useQueryClient()
  const [actionError, setActionError] = useState<string | null>(null)
  const [deletingRole, setDeletingRole] = useState<RoleSummary | null>(null)
  const [scopeFilter, setScopeFilter] = useState<RoleScope | ''>('')

  const rolesQuery = useQuery({
    queryKey: ['iam-roles', scopeFilter],
    queryFn: () => iamRolesApi.listRoles({ role_scope: scopeFilter }),
  })

  const deleteMutation = useMutation({
    mutationFn: (id: number) => iamRolesApi.deleteRole(id),
    onSuccess: () => {
      setActionError(null)
      setDeletingRole(null)
      void queryClient.invalidateQueries({ queryKey: ['iam-roles'] })
    },
    onError: (err) => {
      setActionError(extractErrorMessage(err, 'Gagal menghapus role'))
      setDeletingRole(null)
    },
  })

  return (
    <div className="space-y-6">
      <div className="flex flex-col gap-3 sm:flex-row sm:items-center sm:justify-between">
        <div>
          <h1 className="text-2xl font-bold tracking-tight text-[var(--text-primary)]">
            Roles &amp; Permission Matrix
          </h1>
          <p className="text-sm text-[var(--text-secondary)]">
            Kelola peran pengguna, batas sesi aktif, dan hak akses granular ala Filament Shield.
          </p>
        </div>

        <PermissionGuard permission="iam:role:create">
          <Link
            to="/iam/roles/create"
            className="inline-flex items-center gap-2 self-start rounded-xl bg-[var(--primary)] px-4 py-2.5 text-sm font-semibold text-white shadow-sm transition hover:bg-[var(--primary-hover)]"
          >
            <Plus className="h-4 w-4" />
            <span>Buat Role Baru</span>
          </Link>
        </PermissionGuard>
      </div>

      {actionError && (
        <div className="rounded-xl border border-rose-500/30 bg-rose-500/10 px-4 py-3 text-sm text-rose-600 dark:text-rose-400">
          {actionError}
        </div>
      )}

      <div className="rounded-2xl border border-[var(--border-card)] bg-[var(--bg-surface)] p-4">
        <div className="grid gap-3 md:grid-cols-2 lg:grid-cols-12 lg:items-end">
          <div className="lg:col-span-4">
            <label htmlFor="role-scope-filter" className="mb-1 block text-xs font-semibold text-[var(--text-secondary)]">
              Cakupan Role
            </label>
            <select
              id="role-scope-filter"
              data-testid="role-scope-filter"
              value={scopeFilter}
              onChange={(e) => setScopeFilter(e.target.value as RoleScope | '')}
              className="w-full rounded-xl border border-[var(--border-card)] bg-[var(--bg-app-alt)] px-3 py-2 text-sm font-medium text-[var(--text-primary)] focus:border-[var(--primary)] focus:outline-none"
            >
              <option value="">Semua Cakupan</option>
              <option value="INTERNAL">Internal</option>
              <option value="EXTERNAL">Eksternal</option>
            </select>
          </div>
          <div className="lg:col-span-2">
            <button
              type="button"
              onClick={() => setScopeFilter('')}
              disabled={!scopeFilter}
              className="inline-flex w-full items-center justify-center gap-1.5 rounded-xl border border-[var(--border-card)] px-3 py-2 text-xs font-semibold text-[var(--text-secondary)] transition hover:bg-[var(--bg-muted)] disabled:cursor-not-allowed disabled:opacity-45"
            >
              Reset Filter
            </button>
          </div>
        </div>
      </div>

      <div className="overflow-hidden rounded-2xl border border-[var(--border-card)] bg-[var(--bg-surface)] shadow-xs">
        <div className="overflow-x-auto">
          <table className="w-full border-collapse text-left text-sm">
            <thead>
              <tr className="border-b border-[var(--border-card)] bg-[var(--bg-muted)]/60 text-xs font-semibold uppercase tracking-wider text-[var(--text-secondary)]">
                <th className="px-5 py-3.5">Role &amp; Kode</th>
                <th className="px-5 py-3.5">Data Scope</th>
                <th className="px-5 py-3.5">Batas Sesi</th>
                <th className="px-5 py-3.5">Pengguna</th>
                <th className="px-5 py-3.5">Permissions</th>
                <th className="px-5 py-3.5">Status</th>
                <th className="px-5 py-3.5 text-right">Aksi</th>
              </tr>
            </thead>
            <tbody className="divide-y divide-[var(--border-card)]">
              {rolesQuery.isLoading && (
                <tr>
                  <td colSpan={7} className="px-5 py-8 text-center text-[var(--text-secondary)]">
                    Memuat daftar role...
                  </td>
                </tr>
              )}
              {rolesQuery.isError && (
                <tr>
                  <td colSpan={7} className="px-5 py-8 text-center text-rose-500">
                    {extractErrorMessage(rolesQuery.error, 'Gagal memuat daftar role')}
                  </td>
                </tr>
              )}
              {!rolesQuery.isLoading && !rolesQuery.isError && rolesQuery.data?.length === 0 && (
                <tr>
                  <td colSpan={7} className="px-5 py-8 text-center text-[var(--text-secondary)]">
                    Tidak ada role pada cakupan ini.
                  </td>
                </tr>
              )}
              {rolesQuery.data?.map((role) => {
                const roleScope = role.role_scope ?? 'INTERNAL'
                const cannotDelete = role.is_system || role.user_count > 0
                const deleteTooltip = role.is_system
                  ? 'Role sistem tidak dapat dihapus'
                  : role.user_count > 0
                    ? 'Masih digunakan oleh user aktif'
                    : 'Hapus role'

                return (
                  <tr key={role.id} className="transition hover:bg-[var(--bg-muted)]/40">
                    <td className="px-5 py-4">
                      <div className="flex items-center gap-2.5">
                        <span className="font-semibold text-[var(--text-primary)]">{role.name}</span>
                        <span
                          data-testid={`role-scope-badge-${role.id}`}
                          className={`inline-flex rounded-full border px-2 py-0.5 text-[11px] font-semibold ${
                            roleScope === 'EXTERNAL'
                              ? 'border-amber-500/30 bg-amber-500/10 text-amber-700 dark:text-amber-300'
                              : 'border-sky-500/30 bg-sky-500/10 text-sky-700 dark:text-sky-300'
                          }`}
                        >
                          {roleScope === 'EXTERNAL' ? 'Eksternal' : 'Internal'}
                        </span>
                        {role.is_system && (
                          <span className="inline-flex items-center gap-1 rounded-md bg-[var(--primary-soft-bg)] px-2 py-0.5 text-[11px] font-semibold text-[var(--primary-soft-text)]">
                            <ShieldCheck className="h-3 w-3" />
                            System Role
                          </span>
                        )}
                      </div>
                      <div className="mt-0.5 font-mono text-xs text-[var(--text-secondary)]">{role.code}</div>
                    </td>

                    <td className="px-5 py-4">
                      <span
                        className={`inline-flex rounded-lg px-2.5 py-1 text-xs font-bold ${
                          SCOPE_STYLES[role.data_scope] ?? SCOPE_STYLES.SELF
                        }`}
                      >
                        {role.data_scope}
                      </span>
                    </td>

                    <td className="px-5 py-4 text-xs text-[var(--text-secondary)]">
                      {role.max_active_sessions === null ? (
                        <span className="font-medium text-[var(--text-primary)]">Unlimited</span>
                      ) : (
                        <span>{role.max_active_sessions} perangkat</span>
                      )}
                    </td>

                    <td className="px-5 py-4">
                      <span className="inline-flex items-center gap-1.5 text-xs font-medium text-[var(--text-primary)]">
                        <Users className="h-3.5 w-3.5 text-[var(--text-secondary)]" />
                        {role.user_count}
                      </span>
                    </td>

                    <td className="px-5 py-4">
                      <span className="inline-flex items-center gap-1.5 rounded-lg bg-[var(--bg-muted)] px-2.5 py-1 text-xs font-semibold text-[var(--text-primary)]">
                        <KeyRound className="h-3.5 w-3.5 text-[var(--primary)]" />
                        {role.permission_count} izin
                      </span>
                    </td>

                    <td className="px-5 py-4">
                      {role.is_active ? (
                        <span className="inline-flex rounded-full bg-emerald-500/15 px-2.5 py-0.5 text-xs font-semibold text-emerald-600 dark:text-emerald-400">
                          Aktif
                        </span>
                      ) : (
                        <span className="inline-flex rounded-full bg-slate-500/15 px-2.5 py-0.5 text-xs font-semibold text-[var(--text-secondary)]">
                          Nonaktif
                        </span>
                      )}
                    </td>

                    <td className="px-5 py-4">
                      <div className="flex items-center justify-end gap-2">
                        <PermissionGuard permission="iam:role:update">
                          <Link
                            to={`/iam/roles/${role.id}/edit`}
                            className="inline-flex items-center gap-1.5 rounded-lg border border-[var(--border-card)] px-2.5 py-1.5 text-xs font-semibold text-[var(--text-primary)] transition hover:border-[var(--primary)] hover:text-[var(--primary)]"
                          >
                            <Pencil className="h-3.5 w-3.5" />
                            <span>Atur Izin</span>
                          </Link>
                        </PermissionGuard>

                        <PermissionGuard permission="iam:role:delete">
                          <button
                            type="button"
                            disabled={cannotDelete}
                            title={deleteTooltip}
                            onClick={() => setDeletingRole(role)}
                            className="inline-flex items-center gap-1 rounded-lg border border-[var(--border-card)] px-2.5 py-1.5 text-xs font-semibold text-rose-600 transition hover:bg-rose-500/10 disabled:cursor-not-allowed disabled:opacity-40 dark:text-rose-400"
                          >
                            {role.is_system ? <Lock className="h-3.5 w-3.5" /> : <Trash2 className="h-3.5 w-3.5" />}
                            <span>Hapus</span>
                          </button>
                        </PermissionGuard>
                      </div>
                    </td>
                  </tr>
                )
              })}
            </tbody>
          </table>
        </div>
      </div>

      {/* Delete Confirmation Modal */}
      {deletingRole && (
        <div className="fixed inset-0 z-50 flex items-center justify-center bg-slate-950/60 p-4 backdrop-blur-xs">
          <div className="w-full max-w-md rounded-2xl border border-[var(--border-card)] bg-[var(--bg-surface)] p-6 shadow-xl">
            <h3 className="text-lg font-bold text-[var(--text-primary)]">Hapus Role Kustom?</h3>
            <p className="mt-2 text-sm text-[var(--text-secondary)]">
              Anda yakin ingin menghapus role <strong className="text-[var(--text-primary)]">{deletingRole.name}</strong> (
              <code className="font-mono text-xs">{deletingRole.code}</code>)? Tindakan ini tidak dapat dibatalkan.
            </p>
            <div className="mt-6 flex justify-end gap-2.5">
              <button
                type="button"
                onClick={() => setDeletingRole(null)}
                className="rounded-xl border border-[var(--border-card)] px-4 py-2 text-xs font-semibold text-[var(--text-secondary)] hover:bg-[var(--bg-muted)]"
              >
                Batal
              </button>
              <button
                type="button"
                disabled={deleteMutation.isPending}
                onClick={() => deleteMutation.mutate(deletingRole.id)}
                className="rounded-xl bg-rose-600 px-4 py-2 text-xs font-semibold text-white hover:bg-rose-700 disabled:opacity-60"
              >
                {deleteMutation.isPending ? 'Menghapus...' : 'Ya, Hapus Role'}
              </button>
            </div>
          </div>
        </div>
      )}
    </div>
  )
}
