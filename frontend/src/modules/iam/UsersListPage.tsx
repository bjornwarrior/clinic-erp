import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query'
import {
  Building2,
  ChevronLeft,
  ChevronRight,
  Laptop,
  LogOut,
  Pencil,
  Plus,
  Search,
  Trash2,
  UserPlus,
  X,
} from 'lucide-react'
import { useState, type FormEvent } from 'react'
import { extractErrorMessage } from '../../api/client'
import { iamRolesApi, iamUsersApi } from '../../api/iam'
import { PermissionGuard } from '../../components/PermissionGuard'
import type { CreateUserPayload, UpdateUserPayload, UserListItem, UserRoleInput } from '../../types/iam'

export function UsersListPage() {
  const queryClient = useQueryClient()

  const [search, setSearch] = useState('')
  const [statusFilter, setStatusFilter] = useState<'true' | 'false' | ''>('')
  const [page, setPage] = useState(1)

  const [formModalOpen, setFormModalOpen] = useState(false)
  const [editingUserId, setEditingUserId] = useState<string | null>(null)
  const [sessionsUser, setSessionsUser] = useState<UserListItem | null>(null)
  const [bannerMsg, setBannerMsg] = useState<{ type: 'success' | 'error'; text: string } | null>(null)

  const usersQuery = useQuery({
    queryKey: ['iam-users', search, statusFilter, page],
    queryFn: () => iamUsersApi.listUsers({ search, is_active: statusFilter, page, limit: 10 }),
  })

  const rolesQuery = useQuery({
    queryKey: ['iam-roles'],
    queryFn: iamRolesApi.listRoles,
  })

  const outletsQuery = useQuery({
    queryKey: ['iam-outlets'],
    queryFn: iamUsersApi.listOutlets,
  })

  const forceLogoutMutation = useMutation({
    mutationFn: (userId: string) => iamUsersApi.revokeAllUserSessions(userId),
    onSuccess: (res) => {
      setBannerMsg({
        type: 'success',
        text: `Berhasil memutus paksa ${res.revoked_count} sesi login aktif.`,
      })
      void queryClient.invalidateQueries({ queryKey: ['iam-users'] })
      if (sessionsUser) {
        void queryClient.invalidateQueries({ queryKey: ['iam-user-sessions', sessionsUser.id] })
      }
    },
    onError: (err) => {
      setBannerMsg({
        type: 'error',
        text: extractErrorMessage(err, 'Gagal memutus sesi aktif pengguna'),
      })
    },
  })

  const meta = usersQuery.data?.meta

  return (
    <div className="space-y-6">
      <div className="flex flex-col gap-3 sm:flex-row sm:items-center sm:justify-between">
        <div>
          <h1 className="text-2xl font-bold tracking-tight text-[var(--text-primary)]">
            Manajemen Pengguna
          </h1>
          <p className="text-sm text-[var(--text-secondary)]">
            Kelola akun staf, penugasan role multi-cabang, dan pantau sesi login aktif.
          </p>
        </div>

        <PermissionGuard permission="iam:user:create">
          <button
            type="button"
            onClick={() => {
              setEditingUserId(null)
              setFormModalOpen(true)
            }}
            className="inline-flex items-center gap-2 self-start rounded-xl bg-[var(--primary)] px-4 py-2.5 text-sm font-semibold text-white shadow-sm transition hover:bg-[var(--primary-hover)]"
          >
            <UserPlus className="h-4 w-4" />
            <span>Tambah Pengguna</span>
          </button>
        </PermissionGuard>
      </div>

      {bannerMsg && (
        <div
          className={`flex items-center justify-between rounded-xl border px-4 py-3 text-sm ${
            bannerMsg.type === 'success'
              ? 'border-emerald-500/30 bg-emerald-500/10 text-emerald-600 dark:text-emerald-400'
              : 'border-rose-500/30 bg-rose-500/10 text-rose-600 dark:text-rose-400'
          }`}
        >
          <span>{bannerMsg.text}</span>
          <button type="button" onClick={() => setBannerMsg(null)} className="ml-4 opacity-70 hover:opacity-100">
            <X className="h-4 w-4" />
          </button>
        </div>
      )}

      {/* Search & Filter Toolbar */}
      <div className="flex flex-col gap-3 rounded-2xl border border-[var(--border-card)] bg-[var(--bg-surface)] p-4 sm:flex-row sm:items-center sm:justify-between">
        <div className="relative flex-1 sm:max-w-sm">
          <Search className="pointer-events-none absolute left-3.5 top-1/2 h-4 w-4 -translate-y-1/2 text-[var(--text-secondary)]" />
          <input
            type="text"
            value={search}
            onChange={(e) => {
              setSearch(e.target.value)
              setPage(1)
            }}
            placeholder="Cari nama, username, atau email..."
            className="w-full rounded-xl border border-[var(--border-card)] bg-[var(--bg-app-alt)] py-2 pl-10 pr-4 text-sm text-[var(--text-primary)] focus:border-[var(--primary)] focus:outline-none"
          />
        </div>

        <div className="flex items-center gap-2">
          <label htmlFor="user-status-filter" className="text-xs font-semibold text-[var(--text-secondary)]">
            Status:
          </label>
          <select
            id="user-status-filter"
            value={statusFilter}
            onChange={(e) => {
              setStatusFilter(e.target.value as 'true' | 'false' | '')
              setPage(1)
            }}
            className="rounded-xl border border-[var(--border-card)] bg-[var(--bg-app-alt)] px-3 py-2 text-xs font-semibold text-[var(--text-primary)] focus:border-[var(--primary)] focus:outline-none"
          >
            <option value="">Semua Status</option>
            <option value="true">Aktif</option>
            <option value="false">Nonaktif</option>
          </select>
        </div>
      </div>

      {/* Users Table */}
      <div className="overflow-hidden rounded-2xl border border-[var(--border-card)] bg-[var(--bg-surface)] shadow-xs">
        <div className="overflow-x-auto">
          <table className="w-full border-collapse text-left text-sm">
            <thead>
              <tr className="border-b border-[var(--border-card)] bg-[var(--bg-muted)]/60 text-xs font-semibold uppercase tracking-wider text-[var(--text-secondary)]">
                <th className="px-5 py-3.5">Pengguna</th>
                <th className="px-5 py-3.5">Penugasan Role &amp; Cabang</th>
                <th className="px-5 py-3.5">Status</th>
                <th className="px-5 py-3.5">Login Terakhir</th>
                <th className="px-5 py-3.5">Sesi Aktif</th>
                <th className="px-5 py-3.5 text-right">Aksi</th>
              </tr>
            </thead>
            <tbody className="divide-y divide-[var(--border-card)]">
              {usersQuery.isLoading && (
                <tr>
                  <td colSpan={6} className="px-5 py-8 text-center text-[var(--text-secondary)]">
                    Memuat daftar pengguna...
                  </td>
                </tr>
              )}
              {!usersQuery.isLoading && usersQuery.data?.data?.length === 0 && (
                <tr>
                  <td colSpan={6} className="px-5 py-8 text-center text-[var(--text-secondary)]">
                    Tidak ada data pengguna yang sesuai filter.
                  </td>
                </tr>
              )}
              {usersQuery.data?.data?.map((u) => (
                <tr key={u.id} className="transition hover:bg-[var(--bg-muted)]/40">
                  <td className="px-5 py-4">
                    <div className="flex items-center gap-3">
                      <div className="flex h-9 w-9 shrink-0 items-center justify-center rounded-full bg-[var(--primary-soft-bg)] text-xs font-bold text-[var(--primary-soft-text)]">
                        {u.full_name.slice(0, 2).toUpperCase()}
                      </div>
                      <div>
                        <div className="font-semibold text-[var(--text-primary)]">{u.full_name}</div>
                        <div className="text-xs text-[var(--text-secondary)]">
                          @{u.username} &bull; {u.email}
                        </div>
                      </div>
                    </div>
                  </td>

                  <td className="px-5 py-4">
                    <div className="flex flex-wrap gap-1.5">
                      {u.roles.length === 0 && (
                        <span className="text-xs italic text-[var(--text-secondary)]">Belum ada role</span>
                      )}
                      {u.roles.map((r, idx) => (
                        <span
                          key={`${r.role_id}-${r.outlet_id ?? 'hq'}-${idx}`}
                          className="inline-flex items-center gap-1 rounded-lg border border-[var(--border-card)] bg-[var(--bg-app-alt)] px-2 py-1 text-[11px] font-semibold text-[var(--text-primary)]"
                        >
                          <span className="text-[var(--primary-soft-text)]">{r.role_name}</span>
                          <span className="text-[var(--text-secondary)]">@</span>
                          <span>{r.outlet_code ? r.outlet_code : 'Pusat / Global'}</span>
                        </span>
                      ))}
                    </div>
                  </td>

                  <td className="px-5 py-4">
                    {u.is_active ? (
                      <span className="inline-flex rounded-full bg-emerald-500/15 px-2.5 py-0.5 text-xs font-semibold text-emerald-600 dark:text-emerald-400">
                        Aktif
                      </span>
                    ) : (
                      <span className="inline-flex rounded-full bg-rose-500/15 px-2.5 py-0.5 text-xs font-semibold text-rose-600 dark:text-rose-400">
                        Nonaktif
                      </span>
                    )}
                  </td>

                  <td className="px-5 py-4 text-xs text-[var(--text-secondary)]">
                    {u.last_login_at ? new Date(u.last_login_at).toLocaleString('id-ID') : 'Belum pernah'}
                  </td>

                  <td className="px-5 py-4">
                    <button
                      type="button"
                      onClick={() => setSessionsUser(u)}
                      className="inline-flex items-center gap-1.5 rounded-lg bg-[var(--bg-muted)] px-2.5 py-1 text-xs font-semibold text-[var(--text-primary)] transition hover:bg-[var(--primary-soft-bg)] hover:text-[var(--primary-soft-text)]"
                    >
                      <Laptop className="h-3.5 w-3.5" />
                      <span>{u.active_session_count} sesi</span>
                    </button>
                  </td>

                  <td className="px-5 py-4">
                    <div className="flex items-center justify-end gap-2">
                      <PermissionGuard permission="iam:user:update">
                        <button
                          type="button"
                          onClick={() => {
                            setEditingUserId(u.id)
                            setFormModalOpen(true)
                          }}
                          className="inline-flex items-center gap-1 rounded-lg border border-[var(--border-card)] px-2.5 py-1.5 text-xs font-semibold text-[var(--text-primary)] transition hover:border-[var(--primary)] hover:text-[var(--primary)]"
                        >
                          <Pencil className="h-3.5 w-3.5" />
                          <span>Edit</span>
                        </button>
                      </PermissionGuard>

                      <PermissionGuard permission="iam:user:revoke_session">
                        <button
                          type="button"
                          disabled={u.active_session_count === 0 || forceLogoutMutation.isPending}
                          onClick={() => forceLogoutMutation.mutate(u.id)}
                          title="Putus Paksa Semua Sesi"
                          className="inline-flex items-center gap-1 rounded-lg border border-[var(--border-card)] px-2.5 py-1.5 text-xs font-semibold text-rose-600 transition hover:bg-rose-500/10 disabled:cursor-not-allowed disabled:opacity-40 dark:text-rose-400"
                        >
                          <LogOut className="h-3.5 w-3.5" />
                          <span>Force Logout</span>
                        </button>
                      </PermissionGuard>
                    </div>
                  </td>
                </tr>
              ))}
            </tbody>
          </table>
        </div>

        {/* Pagination */}
        {meta && (
          <div className="flex items-center justify-between border-t border-[var(--border-card)] px-5 py-3 text-xs text-[var(--text-secondary)]">
            <span>
              Halaman <strong>{meta.page}</strong> dari <strong>{meta.total_pages}</strong> ({meta.total_items} pengguna)
            </span>
            <div className="flex items-center gap-2">
              <button
                type="button"
                disabled={page <= 1}
                onClick={() => setPage((p) => Math.max(1, p - 1))}
                className="inline-flex items-center gap-1 rounded-lg border border-[var(--border-card)] px-2.5 py-1.5 font-semibold hover:bg-[var(--bg-muted)] disabled:opacity-40"
              >
                <ChevronLeft className="h-3.5 w-3.5" /> Prev
              </button>
              <button
                type="button"
                disabled={page >= meta.total_pages}
                onClick={() => setPage((p) => p + 1)}
                className="inline-flex items-center gap-1 rounded-lg border border-[var(--border-card)] px-2.5 py-1.5 font-semibold hover:bg-[var(--bg-muted)] disabled:opacity-40"
              >
                Next <ChevronRight className="h-3.5 w-3.5" />
              </button>
            </div>
          </div>
        )}
      </div>

      {/* Create / Edit User Modal */}
      {formModalOpen && (
        <UserFormModal
          userId={editingUserId}
          roles={rolesQuery.data ?? []}
          outlets={outletsQuery.data ?? []}
          onClose={() => setFormModalOpen(false)}
          onSaved={(msg) => {
            setFormModalOpen(false)
            setBannerMsg({ type: 'success', text: msg })
            void queryClient.invalidateQueries({ queryKey: ['iam-users'] })
          }}
        />
      )}

      {/* User Active Sessions Drawer/Modal */}
      {sessionsUser && (
        <UserSessionsModal
          user={sessionsUser}
          onClose={() => setSessionsUser(null)}
          onForceLogout={() => forceLogoutMutation.mutate(sessionsUser.id)}
          isRevoking={forceLogoutMutation.isPending}
        />
      )}
    </div>
  )
}

interface UserFormModalProps {
  userId: string | null
  roles: Array<{ id: number; name: string; code: string; is_active: boolean }>
  outlets: Array<{ id: number; code: string; name: string }>
  onClose: () => void
  onSaved: (message: string) => void
}

function UserFormModal({ userId, roles, outlets, onClose, onSaved }: UserFormModalProps) {
  const isEdit = Boolean(userId)

  const detailQuery = useQuery({
    queryKey: ['iam-user-detail', userId],
    queryFn: () => iamUsersApi.getUser(userId as string),
    enabled: isEdit,
  })

  const [initializedFor, setInitializedFor] = useState<string | null>(null)
  const [fullName, setFullName] = useState('')
  const [username, setUsername] = useState('')
  const [email, setEmail] = useState('')
  const [phone, setPhone] = useState('')
  const [password, setPassword] = useState('')
  const [isActive, setIsActive] = useState(true)
  const [mustChangePassword, setMustChangePassword] = useState(true)
  const [roleRows, setRoleRows] = useState<UserRoleInput[]>(() =>
    roles.length > 0 ? [{ role_id: roles[0].id, outlet_id: null }] : [],
  )
  const [error, setError] = useState<string | null>(null)

  if (isEdit && detailQuery.data && initializedFor !== userId) {
    const d = detailQuery.data
    setInitializedFor(userId)
    setFullName(d.profile.full_name)
    setUsername(d.profile.username)
    setEmail(d.profile.email)
    setPhone(d.profile.phone ?? '')
    setIsActive(d.profile.is_active)
    setMustChangePassword(d.profile.must_change_password)
    setRoleRows(
      d.roles.length > 0
        ? d.roles.map((r) => ({ role_id: r.role_id, outlet_id: r.outlet_id }))
        : [],
    )
  }

  const saveMutation = useMutation({
    mutationFn: async () => {
      if (isEdit && userId) {
        const payload: UpdateUserPayload = {
          email: email.trim(),
          phone: phone.trim() || null,
          full_name: fullName.trim(),
          is_active: isActive,
          must_change_password: mustChangePassword,
          roles: roleRows,
        }
        if (password) {
          payload.password = password
        }
        return iamUsersApi.updateUser(userId, payload)
      }
      const payload: CreateUserPayload = {
        username: username.trim(),
        email: email.trim(),
        phone: phone.trim() || null,
        password,
        full_name: fullName.trim(),
        is_active: isActive,
        must_change_password: mustChangePassword,
        roles: roleRows,
      }
      return iamUsersApi.createUser(payload)
    },
    onSuccess: () => {
      onSaved(isEdit ? 'Data pengguna dan penugasan role berhasil diperbarui.' : 'Akun pengguna baru berhasil dibuat.')
    },
    onError: (err) => {
      setError(extractErrorMessage(err, 'Gagal menyimpan data pengguna'))
    },
  })

  const addRoleRow = () => {
    const defaultRoleId = roles[0]?.id ?? 0
    if (defaultRoleId === 0) return
    setRoleRows((prev) => [...prev, { role_id: defaultRoleId, outlet_id: null }])
  }

  const handleSubmit = (e: FormEvent) => {
    e.preventDefault()
    setError(null)
    saveMutation.mutate()
  }

  return (
    <div className="fixed inset-0 z-50 flex items-center justify-center bg-slate-950/60 p-4 backdrop-blur-xs">
      <div className="max-h-[90vh] w-full max-w-2xl overflow-y-auto rounded-2xl border border-[var(--border-card)] bg-[var(--bg-surface)] p-6 shadow-2xl">
        <div className="mb-5 flex items-center justify-between border-b border-[var(--border-card)] pb-4">
          <h2 className="text-lg font-bold text-[var(--text-primary)]">
            {isEdit ? 'Edit Pengguna & Penugasan Cabang' : 'Tambah Pengguna Baru'}
          </h2>
          <button type="button" onClick={onClose} className="rounded-lg p-1.5 text-[var(--text-secondary)] hover:bg-[var(--bg-muted)]">
            <X className="h-5 w-5" />
          </button>
        </div>

        {error && (
          <div className="mb-4 rounded-xl border border-rose-500/30 bg-rose-500/10 px-4 py-3 text-sm text-rose-600 dark:text-rose-400">
            {error}
          </div>
        )}

        {isEdit && detailQuery.isLoading ? (
          <div className="py-10 text-center text-sm text-[var(--text-secondary)]">Memuat data pengguna...</div>
        ) : (
          <form onSubmit={handleSubmit} className="space-y-5">
            <div className="grid gap-4 sm:grid-cols-2">
              <div>
                <label className="mb-1 block text-xs font-semibold uppercase tracking-wider text-[var(--text-secondary)]">
                  Nama Lengkap
                </label>
                <input
                  type="text"
                  required
                  value={fullName}
                  onChange={(e) => setFullName(e.target.value)}
                  className="w-full rounded-xl border border-[var(--border-card)] bg-[var(--bg-app-alt)] px-3.5 py-2 text-sm text-[var(--text-primary)] focus:border-[var(--primary)] focus:outline-none"
                />
              </div>

              <div>
                <label className="mb-1 block text-xs font-semibold uppercase tracking-wider text-[var(--text-secondary)]">
                  Username
                </label>
                <input
                  type="text"
                  required
                  disabled={isEdit}
                  value={username}
                  onChange={(e) => setUsername(e.target.value)}
                  className="w-full rounded-xl border border-[var(--border-card)] bg-[var(--bg-app-alt)] px-3.5 py-2 text-sm text-[var(--text-primary)] focus:border-[var(--primary)] focus:outline-none disabled:opacity-60"
                />
              </div>

              <div>
                <label className="mb-1 block text-xs font-semibold uppercase tracking-wider text-[var(--text-secondary)]">
                  Email
                </label>
                <input
                  type="email"
                  required
                  value={email}
                  onChange={(e) => setEmail(e.target.value)}
                  className="w-full rounded-xl border border-[var(--border-card)] bg-[var(--bg-app-alt)] px-3.5 py-2 text-sm text-[var(--text-primary)] focus:border-[var(--primary)] focus:outline-none"
                />
              </div>

              <div>
                <label className="mb-1 block text-xs font-semibold uppercase tracking-wider text-[var(--text-secondary)]">
                  No. Telepon / WhatsApp
                </label>
                <input
                  type="text"
                  value={phone}
                  onChange={(e) => setPhone(e.target.value)}
                  placeholder="0812..."
                  className="w-full rounded-xl border border-[var(--border-card)] bg-[var(--bg-app-alt)] px-3.5 py-2 text-sm text-[var(--text-primary)] focus:border-[var(--primary)] focus:outline-none"
                />
              </div>
            </div>

            <div>
              <label className="mb-1 block text-xs font-semibold uppercase tracking-wider text-[var(--text-secondary)]">
                {isEdit ? 'Reset Password (Opsional, kosongkan jika tidak diubah)' : 'Password (Min. 8 karakter)'}
              </label>
              <input
                type="password"
                required={!isEdit}
                minLength={password ? 8 : undefined}
                value={password}
                onChange={(e) => setPassword(e.target.value)}
                placeholder="••••••••"
                className="w-full rounded-xl border border-[var(--border-card)] bg-[var(--bg-app-alt)] px-3.5 py-2 text-sm text-[var(--text-primary)] focus:border-[var(--primary)] focus:outline-none"
              />
            </div>

            <div className="flex flex-wrap gap-6 rounded-xl border border-[var(--border-card)] bg-[var(--bg-app-alt)] px-4 py-3">
              <label className="inline-flex cursor-pointer items-center gap-2 text-xs font-semibold text-[var(--text-primary)]">
                <input
                  type="checkbox"
                  checked={isActive}
                  onChange={(e) => setIsActive(e.target.checked)}
                  className="h-4 w-4 rounded accent-[var(--primary)]"
                />
                <span>Akun Aktif</span>
              </label>

              <label className="inline-flex cursor-pointer items-center gap-2 text-xs font-semibold text-[var(--text-primary)]">
                <input
                  type="checkbox"
                  checked={mustChangePassword}
                  onChange={(e) => setMustChangePassword(e.target.checked)}
                  className="h-4 w-4 rounded accent-[var(--primary)]"
                />
                <span>Wajib Ganti Password Saat Login</span>
              </label>
            </div>

            {/* Multi-Outlet Role Repeater */}
            <div className="space-y-3 rounded-2xl border border-[var(--border-card)] bg-[var(--bg-app-alt)] p-4">
              <div className="flex items-center justify-between">
                <div>
                  <h3 className="text-sm font-bold text-[var(--text-primary)]">Penugasan Role &amp; Cabang</h3>
                  <p className="text-xs text-[var(--text-secondary)]">
                    User dapat memiliki peran berbeda di cabang berbeda, atau peran Pusat (Global).
                  </p>
                </div>
                <button
                  type="button"
                  onClick={addRoleRow}
                  className="inline-flex items-center gap-1.5 rounded-xl border border-[var(--primary)] bg-[var(--primary-soft-bg)] px-3 py-1.5 text-xs font-semibold text-[var(--primary-soft-text)] transition hover:opacity-90"
                >
                  <Plus className="h-3.5 w-3.5" />
                  <span>Tambah Baris</span>
                </button>
              </div>

              {roleRows.length === 0 && (
                <p className="py-2 text-xs italic text-[var(--text-secondary)]">
                  Belum ada penugasan role. Klik &ldquo;Tambah Baris&rdquo; untuk menetapkan role.
                </p>
              )}

              <div className="space-y-2.5">
                {roleRows.map((row, idx) => (
                  <div key={idx} className="flex flex-col gap-2 rounded-xl border border-[var(--border-card)] bg-[var(--bg-surface)] p-3 sm:flex-row sm:items-center">
                    <div className="flex-1">
                      <select
                        value={row.role_id}
                        onChange={(e) => {
                          const nextRoleId = Number(e.target.value)
                          setRoleRows((prev) => prev.map((item, i) => (i === idx ? { ...item, role_id: nextRoleId } : item)))
                        }}
                        className="w-full rounded-lg border border-[var(--border-card)] bg-[var(--bg-app-alt)] px-3 py-2 text-xs font-semibold text-[var(--text-primary)] focus:border-[var(--primary)] focus:outline-none"
                      >
                        {roles.map((r) => (
                          <option key={r.id} value={r.id}>
                            {r.name} ({r.code})
                          </option>
                        ))}
                      </select>
                    </div>

                    <div className="flex flex-1 items-center gap-2">
                      <Building2 className="hidden h-4 w-4 shrink-0 text-[var(--text-secondary)] sm:block" />
                      <select
                        value={row.outlet_id === null ? 'global' : String(row.outlet_id)}
                        onChange={(e) => {
                          const val = e.target.value
                          const nextOutletId = val === 'global' ? null : Number(val)
                          setRoleRows((prev) => prev.map((item, i) => (i === idx ? { ...item, outlet_id: nextOutletId } : item)))
                        }}
                        className="w-full rounded-lg border border-[var(--border-card)] bg-[var(--bg-app-alt)] px-3 py-2 text-xs font-medium text-[var(--text-primary)] focus:border-[var(--primary)] focus:outline-none"
                      >
                        <option value="global">Kantor Pusat / Semua Cabang (Global)</option>
                        {outlets.map((o) => (
                          <option key={o.id} value={o.id}>
                            [{o.code}] {o.name}
                          </option>
                        ))}
                      </select>
                    </div>

                    <button
                      type="button"
                      onClick={() => setRoleRows((prev) => prev.filter((_, i) => i !== idx))}
                      className="inline-flex items-center justify-center rounded-lg p-2 text-rose-500 hover:bg-rose-500/10"
                      title="Hapus baris role"
                    >
                      <Trash2 className="h-4 w-4" />
                    </button>
                  </div>
                ))}
              </div>
            </div>

            <div className="flex justify-end gap-2.5 pt-2">
              <button
                type="button"
                onClick={onClose}
                className="rounded-xl border border-[var(--border-card)] px-4 py-2 text-xs font-semibold text-[var(--text-secondary)] hover:bg-[var(--bg-muted)]"
              >
                Batal
              </button>
              <button
                type="submit"
                disabled={saveMutation.isPending}
                className="rounded-xl bg-[var(--primary)] px-5 py-2 text-xs font-semibold text-white hover:bg-[var(--primary-hover)] disabled:opacity-60"
              >
                {saveMutation.isPending ? 'Menyimpan...' : 'Simpan Pengguna'}
              </button>
            </div>
          </form>
        )}
      </div>
    </div>
  )
}

interface UserSessionsModalProps {
  user: UserListItem
  onClose: () => void
  onForceLogout: () => void
  isRevoking: boolean
}

function UserSessionsModal({ user, onClose, onForceLogout, isRevoking }: UserSessionsModalProps) {
  const sessionsQuery = useQuery({
    queryKey: ['iam-user-sessions', user.id],
    queryFn: () => iamUsersApi.listUserSessions(user.id),
  })

  return (
    <div className="fixed inset-0 z-50 flex items-center justify-center bg-slate-950/60 p-4 backdrop-blur-xs">
      <div className="max-h-[85vh] w-full max-w-xl overflow-y-auto rounded-2xl border border-[var(--border-card)] bg-[var(--bg-surface)] p-6 shadow-2xl">
        <div className="mb-4 flex items-center justify-between border-b border-[var(--border-card)] pb-4">
          <div>
            <h2 className="text-lg font-bold text-[var(--text-primary)]">Sesi Aktif: {user.full_name}</h2>
            <p className="text-xs text-[var(--text-secondary)]">@{user.username}</p>
          </div>
          <button type="button" onClick={onClose} className="rounded-lg p-1.5 text-[var(--text-secondary)] hover:bg-[var(--bg-muted)]">
            <X className="h-5 w-5" />
          </button>
        </div>

        <div className="divide-y divide-[var(--border-card)]">
          {sessionsQuery.isLoading && (
            <p className="py-6 text-center text-sm text-[var(--text-secondary)]">Memuat sesi perangkat...</p>
          )}
          {!sessionsQuery.isLoading && sessionsQuery.data?.length === 0 && (
            <p className="py-6 text-center text-sm text-[var(--text-secondary)]">Tidak ada sesi login aktif.</p>
          )}
          {sessionsQuery.data?.map((s) => (
            <div key={s.id} className="flex items-start gap-3 py-3.5">
              <div className="mt-0.5 flex h-9 w-9 shrink-0 items-center justify-center rounded-xl bg-[var(--bg-muted)] text-[var(--text-secondary)]">
                <Laptop className="h-4 w-4" />
              </div>
              <div className="min-w-0 flex-1">
                <div className="text-sm font-semibold text-[var(--text-primary)]">{s.device_info || 'Unknown Device'}</div>
                <div className="mt-0.5 text-xs text-[var(--text-secondary)]">
                  IP: {s.ip_address || '-'} &bull; Terakhir digunakan:{' '}
                  {new Date(s.last_used_at).toLocaleString('id-ID')}
                </div>
                {s.user_agent && (
                  <div className="mt-1 truncate text-[11px] text-[var(--text-secondary)]/80" title={s.user_agent}>
                    {s.user_agent}
                  </div>
                )}
              </div>
            </div>
          ))}
        </div>

        <div className="mt-6 flex items-center justify-between border-t border-[var(--border-card)] pt-4">
          <button
            type="button"
            onClick={onClose}
            className="rounded-xl border border-[var(--border-card)] px-4 py-2 text-xs font-semibold text-[var(--text-secondary)] hover:bg-[var(--bg-muted)]"
          >
            Tutup
          </button>

          <PermissionGuard permission="iam:user:revoke_session">
            <button
              type="button"
              disabled={!sessionsQuery.data?.length || isRevoking}
              onClick={onForceLogout}
              className="inline-flex items-center gap-1.5 rounded-xl bg-rose-600 px-4 py-2 text-xs font-semibold text-white transition hover:bg-rose-700 disabled:opacity-40"
            >
              <LogOut className="h-3.5 w-3.5" />
              <span>{isRevoking ? 'Memutus Sesi...' : 'Force Logout All Sessions'}</span>
            </button>
          </PermissionGuard>
        </div>
      </div>
    </div>
  )
}
