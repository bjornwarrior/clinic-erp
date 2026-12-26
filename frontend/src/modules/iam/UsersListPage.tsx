import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query'
import {
  Building2,
  ChevronLeft,
  ChevronRight,
  Laptop,
  LogOut,
  Pencil,
  Plus,
  RotateCcw,
  Search,
  Trash2,
  UserPlus,
  X,
} from 'lucide-react'
import { useEffect, useMemo, useRef, useState, type FormEvent } from 'react'
import { extractErrorMessage } from '../../api/client'
import { iamRolesApi, iamUsersApi } from '../../api/iam'
import { PermissionGuard } from '../../components/PermissionGuard'
import { DebouncedEmployeeSelect } from '../../components/ui/DebouncedEmployeeSelect'
import type {
  CreateUserPayload,
  EmployeeSearchItem,
  ExternalPartyType,
  LinkStatus,
  RoleScope,
  UpdateUserPayload,
  UserListItem,
  UserRoleInput,
  UserType,
} from '../../types/iam'

const EXTERNAL_PARTY_OPTIONS: Array<{ value: ExternalPartyType; label: string }> = [
  { value: 'VENDOR', label: 'Vendor' },
  { value: 'COURIER', label: 'Kurir' },
  { value: 'AUDITOR', label: 'Auditor' },
  { value: 'PATIENT', label: 'Pasien' },
  { value: 'OTHER', label: 'Lainnya' },
]

function humanizeLabel(raw?: string | null): string {
  const cleaned = (raw || '').replace(/_/g, ' ').trim()
  if (!cleaned) return ''
  return cleaned
    .toLowerCase()
    .replace(/\b\w/g, (char) => char.toUpperCase())
}

function externalPartyLabel(raw?: string | null): string {
  if (!raw) return ''
  const matched = EXTERNAL_PARTY_OPTIONS.find((item) => item.value === raw.toUpperCase())
  return matched ? matched.label : humanizeLabel(raw)
}

function formatDateTime(raw?: string | null): string {
  if (!raw) return 'Belum pernah'
  const date = new Date(raw)
  if (Number.isNaN(date.getTime())) return 'Belum pernah'
  return date.toLocaleString('id-ID', {
    day: '2-digit',
    month: 'short',
    year: 'numeric',
    hour: '2-digit',
    minute: '2-digit',
  })
}

function toDatetimeLocalValue(raw?: string | null): string {
  if (!raw) return ''
  const date = new Date(raw)
  if (Number.isNaN(date.getTime())) return ''
  const pad = (value: number) => String(value).padStart(2, '0')
  return `${date.getFullYear()}-${pad(date.getMonth() + 1)}-${pad(date.getDate())}T${pad(date.getHours())}:${pad(date.getMinutes())}`
}

function fromDatetimeLocalValue(value: string): string | null {
  if (!value) return null
  const date = new Date(value)
  if (Number.isNaN(date.getTime())) return null
  return date.toISOString()
}

function deriveUsername(fullName: string, email: string): string {
  const local = (email || '').split('@')[0].trim().toLowerCase().replace(/[^a-z0-9._-]/g, '')
  if (local.length >= 3) return local.slice(0, 50)
  return (fullName || '')
    .trim()
    .toLowerCase()
    .replace(/[^a-z0-9]+/g, '.')
    .replace(/^\.+|\.+$/g, '')
    .replace(/\.{2,}/g, '.')
    .slice(0, 50)
}

function isAccessExpired(raw?: string | null): boolean {
  if (!raw) return false
  const date = new Date(raw)
  return !Number.isNaN(date.getTime()) && date.getTime() <= Date.now()
}

export function UsersListPage() {
  const queryClient = useQueryClient()

  const [search, setSearch] = useState('')
  const [statusFilter, setStatusFilter] = useState<'true' | 'false' | ''>('')
  const [userTypeFilter, setUserTypeFilter] = useState<UserType | ''>('')
  const [linkStatusFilter, setLinkStatusFilter] = useState<LinkStatus | ''>('')
  const [expiredFilter, setExpiredFilter] = useState<'true' | 'false' | ''>('')
  const [page, setPage] = useState(1)

  const [formModalOpen, setFormModalOpen] = useState(false)
  const [editingUserId, setEditingUserId] = useState<string | null>(null)
  const [sessionsUser, setSessionsUser] = useState<UserListItem | null>(null)
  const [bannerMsg, setBannerMsg] = useState<{ type: 'success' | 'error'; text: string } | null>(null)

  const usersQuery = useQuery({
    queryKey: ['iam-users', search, statusFilter, userTypeFilter, linkStatusFilter, expiredFilter, page],
    queryFn: () =>
      iamUsersApi.listUsers({
        search,
        is_active: statusFilter,
        user_type: userTypeFilter,
        link_status: linkStatusFilter,
        expired: expiredFilter,
        page,
        limit: 10,
      }),
  })

  const rolesQuery = useQuery({
    queryKey: ['iam-roles'],
    queryFn: () => iamRolesApi.listRoles(),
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
  const hasActiveFilter = Boolean(search || statusFilter || userTypeFilter || linkStatusFilter || expiredFilter)

  const resetFilters = () => {
    setSearch('')
    setStatusFilter('')
    setUserTypeFilter('')
    setLinkStatusFilter('')
    setExpiredFilter('')
    setPage(1)
  }

  return (
    <div className="space-y-6">
      <div className="flex flex-col gap-3 sm:flex-row sm:items-center sm:justify-between">
        <div>
          <h1 className="text-2xl font-bold tracking-tight text-[var(--text-primary)]">
            Manajemen Pengguna
          </h1>
          <p className="text-sm text-[var(--text-secondary)]">
            Kelola akun staf internal dan pihak eksternal, penugasan peran multi-cabang, serta pantau sesi login aktif.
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
          <button type="button" onClick={() => setBannerMsg(null)} className="ml-4 opacity-70 hover:opacity-100" aria-label="Tutup pemberitahuan">
            <X className="h-4 w-4" />
          </button>
        </div>
      )}

      {/* Filter Bar */}
      <div className="rounded-2xl border border-[var(--border-card)] bg-[var(--bg-surface)] p-4">
        <div className="grid gap-3 md:grid-cols-2 lg:grid-cols-12 lg:items-end">
          <div className="lg:col-span-3">
            <label htmlFor="user-search" className="mb-1 block text-xs font-semibold text-[var(--text-secondary)]">
              Pencarian
            </label>
            <div className="relative">
              <Search className="pointer-events-none absolute left-3.5 top-1/2 h-4 w-4 -translate-y-1/2 text-[var(--text-secondary)]" />
              <input
                id="user-search"
                type="text"
                value={search}
                onChange={(e) => {
                  setSearch(e.target.value)
                  setPage(1)
                }}
                placeholder="Cari nama, username, email, atau NIP karyawan..."
                className="w-full rounded-xl border border-[var(--border-card)] bg-[var(--bg-app-alt)] py-2 pl-10 pr-3 text-sm text-[var(--text-primary)] focus:border-[var(--primary)] focus:outline-none"
              />
            </div>
          </div>

          <div className="lg:col-span-2">
            <label htmlFor="user-type-filter" className="mb-1 block text-xs font-semibold text-[var(--text-secondary)]">
              Tipe Akun
            </label>
            <select
              id="user-type-filter"
              value={userTypeFilter}
              onChange={(e) => {
                setUserTypeFilter(e.target.value as UserType | '')
                setPage(1)
              }}
              className="w-full rounded-xl border border-[var(--border-card)] bg-[var(--bg-app-alt)] px-3 py-2 text-sm font-medium text-[var(--text-primary)] focus:border-[var(--primary)] focus:outline-none"
            >
              <option value="">Semua Tipe Akun</option>
              <option value="INTERNAL">Internal</option>
              <option value="EXTERNAL">Eksternal</option>
            </select>
          </div>

          <div className="lg:col-span-2">
            <label htmlFor="user-link-filter" className="mb-1 block text-xs font-semibold text-[var(--text-secondary)]">
              Status Tautan
            </label>
            <select
              id="user-link-filter"
              value={linkStatusFilter}
              onChange={(e) => {
                setLinkStatusFilter(e.target.value as LinkStatus | '')
                setPage(1)
              }}
              className="w-full rounded-xl border border-[var(--border-card)] bg-[var(--bg-app-alt)] px-3 py-2 text-sm font-medium text-[var(--text-primary)] focus:border-[var(--primary)] focus:outline-none"
            >
              <option value="">Semua Status</option>
              <option value="LINKED">Sudah Tertaut</option>
              <option value="UNLINKED">Belum Tertaut</option>
            </select>
          </div>

          <div className="lg:col-span-2">
            <label htmlFor="user-status-filter" className="mb-1 block text-xs font-semibold text-[var(--text-secondary)]">
              Status Akun
            </label>
            <select
              id="user-status-filter"
              value={statusFilter}
              onChange={(e) => {
                setStatusFilter(e.target.value as 'true' | 'false' | '')
                setPage(1)
              }}
              className="w-full rounded-xl border border-[var(--border-card)] bg-[var(--bg-app-alt)] px-3 py-2 text-sm font-medium text-[var(--text-primary)] focus:border-[var(--primary)] focus:outline-none"
            >
              <option value="">Semua Status</option>
              <option value="true">Aktif</option>
              <option value="false">Nonaktif</option>
            </select>
          </div>

          <div className="lg:col-span-2">
            <label htmlFor="user-expired-filter" className="mb-1 block text-xs font-semibold text-[var(--text-secondary)]">
              Masa Berlaku
            </label>
            <select
              id="user-expired-filter"
              value={expiredFilter}
              onChange={(e) => {
                setExpiredFilter(e.target.value as 'true' | 'false' | '')
                setPage(1)
              }}
              className="w-full rounded-xl border border-[var(--border-card)] bg-[var(--bg-app-alt)] px-3 py-2 text-sm font-medium text-[var(--text-primary)] focus:border-[var(--primary)] focus:outline-none"
            >
              <option value="">Semua Masa Berlaku</option>
              <option value="false">Masih Berlaku</option>
              <option value="true">Kedaluwarsa</option>
            </select>
          </div>

          <div className="lg:col-span-1">
            <button
              type="button"
              onClick={resetFilters}
              disabled={!hasActiveFilter}
              className="inline-flex w-full items-center justify-center gap-1.5 rounded-xl border border-[var(--border-card)] px-3 py-2 text-xs font-semibold text-[var(--text-secondary)] transition hover:bg-[var(--bg-muted)] disabled:cursor-not-allowed disabled:opacity-45"
              title="Atur ulang filter"
            >
              <RotateCcw className="h-3.5 w-3.5" />
              <span>Atur Ulang</span>
            </button>
          </div>
        </div>
      </div>

      {/* Users Table */}
      <div className="overflow-hidden rounded-2xl border border-[var(--border-card)] bg-[var(--bg-surface)] shadow-xs">
        <table className="w-full table-fixed border-collapse text-left text-sm">
          <thead>
            <tr className="border-b border-[var(--border-card)] bg-[var(--bg-muted)]/60 text-xs font-semibold uppercase tracking-wider text-[var(--text-secondary)]">
              <th className="w-[25%] px-4 py-3.5">Pengguna</th>
              <th className="w-[10%] px-3 py-3.5">Tipe Akun</th>
              <th className="w-[21%] px-3 py-3.5">Karyawan Tertaut</th>
              <th className="w-[18%] px-3 py-3.5">Peran &amp; Cabang</th>
              <th className="w-[15%] px-3 py-3.5">Status &amp; Login</th>
              <th className="w-[11%] px-3 py-3.5 text-right">Aksi</th>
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
            {!usersQuery.isLoading && usersQuery.isError && (
              <tr>
                <td colSpan={6} className="px-5 py-8 text-center text-rose-600 dark:text-rose-400">
                  Gagal memuat daftar pengguna. Silakan periksa filter atau coba lagi.
                </td>
              </tr>
            )}
            {!usersQuery.isLoading && !usersQuery.isError && usersQuery.data?.data?.length === 0 && (
              <tr>
                <td colSpan={6} className="px-5 py-8 text-center text-[var(--text-secondary)]">
                  Tidak ada data pengguna yang sesuai filter.
                </td>
              </tr>
            )}
            {usersQuery.data?.data?.map((u) => {
              const isExternal = u.user_type === 'EXTERNAL'
              return (
                <tr key={u.id} className="align-top transition hover:bg-[var(--bg-muted)]/40">
                  <td className="px-4 py-4">
                    <div className="flex min-w-0 items-start gap-3">
                      <div className="flex h-9 w-9 shrink-0 items-center justify-center rounded-full bg-[var(--primary-soft-bg)] text-xs font-bold text-[var(--primary-soft-text)]">
                        {u.full_name.slice(0, 2).toUpperCase()}
                      </div>
                      <div className="min-w-0">
                        <div className="break-words font-semibold text-[var(--text-primary)]">{u.full_name}</div>
                        <div className="mt-0.5 break-words text-xs text-[var(--text-secondary)]">
                          @{u.username}
                        </div>
                        <div className="break-words text-xs text-[var(--text-secondary)]">{u.email}</div>
                      </div>
                    </div>
                  </td>

                  <td className="px-3 py-4">
                    <span
                      className={`inline-flex rounded-full border px-2.5 py-0.5 text-[11px] font-semibold ${
                        isExternal
                          ? 'border-amber-500/30 bg-amber-500/10 text-amber-700 dark:text-amber-300'
                          : 'border-sky-500/30 bg-sky-500/10 text-sky-700 dark:text-sky-300'
                      }`}
                    >
                      {isExternal ? 'Eksternal' : 'Internal'}
                    </span>
                    {isExternal && u.external_party_type && (
                      <div className="mt-1 text-[11px] text-[var(--text-secondary)]">
                        {externalPartyLabel(u.external_party_type)}
                      </div>
                    )}
                  </td>

                  <td className="px-3 py-4">
                    {isExternal ? (
                      <div className="space-y-1">
                        {u.external_party_type ? (
                          <div className="break-words text-xs font-semibold text-[var(--text-primary)]">
                            {externalPartyLabel(u.external_party_type)}
                          </div>
                        ) : (
                          <div className="text-xs italic text-[var(--text-secondary)]">Pihak eksternal</div>
                        )}
                        {u.external_party_ref && (
                          <div className="break-all text-[11px] text-[var(--text-secondary)]">
                            Referensi: {u.external_party_ref}
                          </div>
                        )}
                      </div>
                    ) : u.linked_employee ? (
                      <div className="space-y-1">
                        <div className="break-words text-xs font-semibold text-[var(--text-primary)]">
                          {u.linked_employee.full_name}
                        </div>
                        <div className="break-words text-[11px] text-[var(--text-secondary)]">
                          {u.linked_employee.employee_number}
                          {u.linked_employee.position_name ? ` · ${u.linked_employee.position_name}` : ''}
                        </div>
                        {!u.linked_employee.is_active && (
                          <span className="inline-flex rounded-full bg-rose-500/15 px-2 py-0.5 text-[10px] font-semibold text-rose-600 dark:text-rose-400">
                            Karyawan Nonaktif
                          </span>
                        )}
                      </div>
                    ) : (
                      <span className="inline-flex rounded-full border border-amber-500/30 bg-amber-500/10 px-2.5 py-0.5 text-[11px] font-semibold text-amber-700 dark:text-amber-300">
                        Belum tertaut
                      </span>
                    )}
                  </td>

                  <td className="px-3 py-4">
                    <div className="flex flex-wrap gap-1.5">
                      {u.roles.length === 0 && (
                        <span className="text-xs italic text-[var(--text-secondary)]">
                          {isExternal ? 'Tanpa peran internal' : 'Belum ada peran'}
                        </span>
                      )}
                      {u.roles.map((r, idx) => (
                        <span
                          key={`${r.role_id}-${r.outlet_id ?? 'pusat'}-${idx}`}
                          className="inline-flex max-w-full flex-wrap items-center gap-1 rounded-lg border border-[var(--border-card)] bg-[var(--bg-app-alt)] px-2 py-1 text-[11px] font-semibold text-[var(--text-primary)]"
                        >
                          <span className="break-words text-[var(--primary-soft-text)]">
                            {humanizeLabel(r.role_name)}
                          </span>
                          <span className="text-[var(--text-secondary)]">•</span>
                          <span className="break-words">
                            {r.outlet_name || r.outlet_code || 'Pusat / Semua Cabang'}
                          </span>
                        </span>
                      ))}
                    </div>
                  </td>

                  <td className="px-3 py-4">
                    <div className="space-y-1.5">
                      <div className="flex flex-wrap items-center gap-1.5">
                        {u.is_active ? (
                          <span className="inline-flex rounded-full bg-emerald-500/15 px-2.5 py-0.5 text-[11px] font-semibold text-emerald-600 dark:text-emerald-400">
                            Aktif
                          </span>
                        ) : (
                          <span className="inline-flex rounded-full bg-rose-500/15 px-2.5 py-0.5 text-[11px] font-semibold text-rose-600 dark:text-rose-400">
                            Nonaktif
                          </span>
                        )}
                        {u.access_expires_at && (
                          <span
                            data-testid={`user-expiry-badge-${u.id}`}
                            className={`inline-flex rounded-full px-2 py-0.5 text-[10px] font-semibold ${
                              isAccessExpired(u.access_expires_at)
                                ? 'bg-rose-500/15 text-rose-600 dark:text-rose-400'
                                : 'bg-sky-500/15 text-sky-700 dark:text-sky-300'
                            }`}
                          >
                            {isAccessExpired(u.access_expires_at)
                              ? 'Kedaluwarsa'
                              : `Berlaku s/d ${formatDateTime(u.access_expires_at)}`}
                          </span>
                        )}
                      </div>
                      <div className="text-[11px] text-[var(--text-secondary)]">
                        Masuk terakhir: {formatDateTime(u.last_login_at)}
                      </div>
                      <button
                        type="button"
                        onClick={() => setSessionsUser(u)}
                        className="inline-flex items-center gap-1.5 rounded-lg bg-[var(--bg-muted)] px-2.5 py-1 text-[11px] font-semibold text-[var(--text-primary)] transition hover:bg-[var(--primary-soft-bg)] hover:text-[var(--primary-soft-text)]"
                      >
                        <Laptop className="h-3.5 w-3.5" />
                        <span>{u.active_session_count} sesi aktif</span>
                      </button>
                    </div>
                  </td>

                  <td className="px-3 py-4">
                    <div className="flex flex-col items-end gap-1.5">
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
                          <span>Sunting</span>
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
                          <span>Putus Paksa</span>
                        </button>
                      </PermissionGuard>
                    </div>
                  </td>
                </tr>
              )
            })}
          </tbody>
        </table>

        {/* Pagination */}
        {meta && (
          <div className="flex flex-wrap items-center justify-between gap-2 border-t border-[var(--border-card)] px-5 py-3 text-xs text-[var(--text-secondary)]">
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
                <ChevronLeft className="h-3.5 w-3.5" /> Sebelumnya
              </button>
              <button
                type="button"
                disabled={page >= meta.total_pages}
                onClick={() => setPage((p) => p + 1)}
                className="inline-flex items-center gap-1 rounded-lg border border-[var(--border-card)] px-2.5 py-1.5 font-semibold hover:bg-[var(--bg-muted)] disabled:opacity-40"
              >
                Berikutnya <ChevronRight className="h-3.5 w-3.5" />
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

      {/* User Active Sessions Modal */}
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
  roles: Array<{ id: number; name: string; code: string; is_active: boolean; role_scope: RoleScope }>
  outlets: Array<{ id: number; code: string; name: string }>
  onClose: () => void
  onSaved: (message: string) => void
}

function mapLinkedEmployeeToSearchItem(
  linked: {
    id: string
    full_name: string
    employee_number: string
    position_name: string
    outlet_name: string
    email?: string | null
    is_active: boolean
  } | null,
  currentUserId: string | null,
): EmployeeSearchItem | null {
  if (!linked) return null
  return {
    employee_id: linked.id,
    full_name: linked.full_name,
    employee_number: linked.employee_number,
    position_name: linked.position_name || '',
    department_name: '',
    outlet_name: linked.outlet_name || '',
    email: linked.email || '',
    is_active: linked.is_active,
    linked_user_id: currentUserId,
    linked_username: null,
    linked_email: null,
  }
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
  const [accessExpiresAt, setAccessExpiresAt] = useState('')
  const [userType, setUserType] = useState<UserType>('INTERNAL')
  const [externalPartyType, setExternalPartyType] = useState<string>('')
  const [externalPartyRef, setExternalPartyRef] = useState('')
  const [selectedEmployee, setSelectedEmployee] = useState<EmployeeSearchItem | null>(null)
  const [roleRows, setRoleRows] = useState<UserRoleInput[]>([])
  const [error, setError] = useState<string | null>(null)
  const [dirtyFields, setDirtyFields] = useState({
    fullName: false,
    email: false,
    username: false,
  })
  const defaultRoleSeededRef = useRef(false)

  const availableRoles = useMemo(() => {
    const targetScope: RoleScope = userType === 'EXTERNAL' ? 'EXTERNAL' : 'INTERNAL'
    return roles.filter((role) => (role.role_scope ?? 'INTERNAL') === targetScope)
  }, [roles, userType])

  if (isEdit && detailQuery.data && initializedFor !== userId) {
    const d = detailQuery.data
    setInitializedFor(userId)
    setFullName(d.profile.full_name)
    setUsername(d.profile.username)
    setEmail(d.profile.email)
    setPhone(d.profile.phone ?? '')
    setIsActive(d.profile.is_active)
    setMustChangePassword(d.profile.must_change_password)
    setAccessExpiresAt(toDatetimeLocalValue(d.profile.access_expires_at))
    setDirtyFields({ fullName: false, email: false, username: false })
    setUserType(d.profile.user_type === 'EXTERNAL' ? 'EXTERNAL' : 'INTERNAL')
    setExternalPartyType(d.profile.external_party_type ?? '')
    setExternalPartyRef(d.profile.external_party_ref ?? '')
    setSelectedEmployee(
      mapLinkedEmployeeToSearchItem(d.linked_employee ?? d.profile.linked_employee ?? null, d.profile.id),
    )
    setRoleRows(
      d.roles.length > 0
        ? d.roles.map((r) => ({ role_id: r.role_id, outlet_id: r.outlet_id }))
        : [],
    )
  }

  useEffect(() => {
    if (isEdit || userType !== 'INTERNAL' || defaultRoleSeededRef.current) return
    const firstRole = availableRoles[0]
    if (!firstRole) return
    defaultRoleSeededRef.current = true
    setRoleRows((prev) => (prev.length === 0 ? [{ role_id: firstRole.id, outlet_id: null }] : prev))
  }, [availableRoles, isEdit, userType])

  const existingLinkedEmployee = detailQuery.data?.linked_employee ?? detailQuery.data?.profile.linked_employee ?? null

  const saveMutation = useMutation({
    mutationFn: async () => {
      const sharedPayload = {
        email: email.trim(),
        phone: phone.trim() || null,
        full_name: fullName.trim(),
        is_active: isActive,
        must_change_password: mustChangePassword,
        access_expires_at: fromDatetimeLocalValue(accessExpiresAt),
        user_type: userType,
        external_party_type:
          userType === 'EXTERNAL' && externalPartyType ? (externalPartyType as ExternalPartyType) : null,
        external_party_ref:
          userType === 'EXTERNAL' && externalPartyRef.trim() ? externalPartyRef.trim() : null,
        employee_id:
          userType === 'INTERNAL' && selectedEmployee ? selectedEmployee.employee_id : null,
        roles: roleRows,
      }
      if (isEdit && userId) {
        const payload: UpdateUserPayload = { ...sharedPayload }
        if (password) {
          payload.password = password
        }
        return iamUsersApi.updateUser(userId, payload)
      }
      const payload: CreateUserPayload = {
        ...sharedPayload,
        username: username.trim(),
        password,
      }
      return iamUsersApi.createUser(payload)
    },
    onSuccess: () => {
      onSaved(
        isEdit
          ? 'Data pengguna dan penugasan peran berhasil diperbarui.'
          : 'Akun pengguna baru berhasil dibuat.',
      )
    },
    onError: (err) => {
      setError(extractErrorMessage(err, 'Gagal menyimpan data pengguna'))
    },
  })

  const addRoleRow = () => {
    const defaultRoleId = availableRoles[0]?.id ?? 0
    if (defaultRoleId === 0) return
    setRoleRows((prev) => [...prev, { role_id: defaultRoleId, outlet_id: null }])
  }

  const handleUserTypeChange = (nextType: UserType) => {
    setUserType(nextType)
    setError(null)
    const targetScope: RoleScope = nextType === 'EXTERNAL' ? 'EXTERNAL' : 'INTERNAL'
    const matchingRoles = roles.filter((role) => (role.role_scope ?? 'INTERNAL') === targetScope)
    setRoleRows((prev) => {
      const filtered = prev.filter((row) => {
        const role = roles.find((item) => item.id === row.role_id)
        return role ? (role.role_scope ?? 'INTERNAL') === targetScope : false
      })
      if (nextType === 'INTERNAL' && filtered.length === 0 && matchingRoles[0]) {
        defaultRoleSeededRef.current = true
        return [{ role_id: matchingRoles[0].id, outlet_id: null }]
      }
      return filtered
    })
  }

  const handleEmployeeChange = (employee: EmployeeSearchItem | null) => {
    setSelectedEmployee(employee)
    if (isEdit || !employee) return
    if (!dirtyFields.fullName) {
      setFullName(employee.full_name)
    }
    const nextEmail = dirtyFields.email ? email : employee.email || ''
    if (!dirtyFields.email) {
      setEmail(nextEmail)
    }
    if (!dirtyFields.username) {
      setUsername(deriveUsername(employee.full_name, nextEmail))
    }
  }

  const handleCopyEmployeeToForm = () => {
    if (!selectedEmployee) return
    setFullName(selectedEmployee.full_name)
    setEmail(selectedEmployee.email || '')
  }

  const handleSubmit = (e: FormEvent) => {
    e.preventDefault()
    setError(null)
    saveMutation.mutate()
  }

  return (
    <div className="fixed inset-0 z-50 flex items-center justify-center bg-slate-950/60 p-4 backdrop-blur-xs">
      <div className="max-h-[90vh] w-full max-w-3xl overflow-y-auto rounded-2xl border border-[var(--border-card)] bg-[var(--bg-surface)] p-6 shadow-2xl">
        <div className="mb-5 flex items-center justify-between border-b border-[var(--border-card)] pb-4">
          <h2 className="text-lg font-bold text-[var(--text-primary)]">
            {isEdit ? 'Sunting Pengguna & Penugasan Cabang' : 'Tambah Pengguna Baru'}
          </h2>
          <button
            type="button"
            onClick={onClose}
            aria-label="Tutup formulir pengguna"
            className="rounded-lg p-1.5 text-[var(--text-secondary)] hover:bg-[var(--bg-muted)]"
          >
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
        ) : isEdit && detailQuery.isError ? (
          <div className="py-10 text-center text-sm text-rose-600 dark:text-rose-400">
            Gagal memuat data pengguna. Silakan tutup lalu coba lagi.
          </div>
        ) : (
          <form onSubmit={handleSubmit} className="space-y-5">
            <div className="grid gap-4 sm:grid-cols-2">
              <div>
                <label htmlFor="user-type-field" className="mb-1 block text-xs font-semibold uppercase tracking-wider text-[var(--text-secondary)]">
                  Tipe Akun
                </label>
                <select
                  id="user-type-field"
                  required
                  value={userType}
                  onChange={(e) => handleUserTypeChange(e.target.value as UserType)}
                  className="w-full rounded-xl border border-[var(--border-card)] bg-[var(--bg-app-alt)] px-3.5 py-2 text-sm text-[var(--text-primary)] focus:border-[var(--primary)] focus:outline-none"
                >
                  <option value="INTERNAL">Internal</option>
                  <option value="EXTERNAL">Eksternal</option>
                </select>
                <p className="mt-1 text-[11px] text-[var(--text-secondary)]">
                  {userType === 'INTERNAL'
                    ? 'Akun untuk staf atau pengguna internal perusahaan.'
                    : 'Akun untuk pihak luar tanpa akses role internal.'}
                </p>
              </div>

              {userType === 'INTERNAL' ? (
                <div>
                  <label className="mb-1 block text-xs font-semibold uppercase tracking-wider text-[var(--text-secondary)]">
                    Tautkan Karyawan
                  </label>
                  <DebouncedEmployeeSelect
                    value={selectedEmployee}
                    onChange={handleEmployeeChange}
                    currentUserId={userId}
                    ariaLabel="Tautkan Karyawan"
                    testId="employee-select"
                  />
                  <p className="mt-1 text-[11px] text-[var(--text-secondary)]">
                    Opsional. Kosongkan bila akun belum ditautkan ke karyawan (akan ditandai Belum tertaut).
                    {!isEdit ? ' Nama, email, dan username terisi otomatis dari data karyawan.' : ''}
                  </p>
                  {isEdit && selectedEmployee ? (
                    <button
                      type="button"
                      data-testid="copy-employee-to-form"
                      onClick={handleCopyEmployeeToForm}
                      className="mt-2 inline-flex items-center rounded-lg border border-[var(--primary)] bg-[var(--primary-soft-bg)] px-2.5 py-1.5 text-[11px] font-semibold text-[var(--primary-soft-text)] transition hover:opacity-90"
                    >
                      Salin nama &amp; email dari karyawan
                    </button>
                  ) : null}
                </div>
              ) : (
                <div className="rounded-xl border border-amber-500/30 bg-amber-500/10 px-3.5 py-2.5 text-[11px] text-amber-800 dark:text-amber-200">
                  {existingLinkedEmployee
                    ? `Akun ini masih tertaut ke karyawan ${existingLinkedEmployee.full_name} (${existingLinkedEmployee.employee_number}). Lepas tautan karyawan terlebih dahulu sebelum mengubah tipe akun menjadi Eksternal.`
                    : 'Akun Eksternal tidak dapat ditautkan ke karyawan dan tidak boleh diberi role internal.'}
                </div>
              )}
            </div>

            {userType === 'EXTERNAL' && (
              <div className="grid gap-4 rounded-2xl border border-[var(--border-card)] bg-[var(--bg-app-alt)] p-4 sm:grid-cols-2">
                <div>
                  <label htmlFor="external-party-type" className="mb-1 block text-xs font-semibold uppercase tracking-wider text-[var(--text-secondary)]">
                    Jenis Pihak Eksternal
                  </label>
                  <select
                    id="external-party-type"
                    value={externalPartyType}
                    onChange={(e) => setExternalPartyType(e.target.value)}
                    className="w-full rounded-xl border border-[var(--border-card)] bg-[var(--bg-surface)] px-3.5 py-2 text-sm text-[var(--text-primary)] focus:border-[var(--primary)] focus:outline-none"
                  >
                    <option value="">Tidak ditentukan</option>
                    {EXTERNAL_PARTY_OPTIONS.map((option) => (
                      <option key={option.value} value={option.value}>
                        {option.label}
                      </option>
                    ))}
                  </select>
                </div>
                <div>
                  <label htmlFor="external-party-ref" className="mb-1 block text-xs font-semibold uppercase tracking-wider text-[var(--text-secondary)]">
                    Referensi Pihak Eksternal
                  </label>
                  <input
                    id="external-party-ref"
                    type="text"
                    maxLength={64}
                    value={externalPartyRef}
                    onChange={(e) => setExternalPartyRef(e.target.value)}
                    placeholder="Contoh: nomor kontrak atau ID vendor (opsional)"
                    className="w-full rounded-xl border border-[var(--border-card)] bg-[var(--bg-surface)] px-3.5 py-2 text-sm text-[var(--text-primary)] focus:border-[var(--primary)] focus:outline-none"
                  />
                </div>
              </div>
            )}

            <div className="grid gap-4 sm:grid-cols-2">
              <div>
                <label htmlFor="user-full-name" className="mb-1 block text-xs font-semibold uppercase tracking-wider text-[var(--text-secondary)]">
                  Nama Lengkap
                </label>
                <input
                  id="user-full-name"
                  type="text"
                  required
                  value={fullName}
                  onChange={(e) => {
                    setFullName(e.target.value)
                    setDirtyFields((prev) => ({ ...prev, fullName: true }))
                  }}
                  className="w-full rounded-xl border border-[var(--border-card)] bg-[var(--bg-app-alt)] px-3.5 py-2 text-sm text-[var(--text-primary)] focus:border-[var(--primary)] focus:outline-none"
                />
              </div>

              <div>
                <label htmlFor="user-username" className="mb-1 block text-xs font-semibold uppercase tracking-wider text-[var(--text-secondary)]">
                  Username
                </label>
                <input
                  id="user-username"
                  type="text"
                  required
                  disabled={isEdit}
                  value={username}
                  onChange={(e) => {
                    setUsername(e.target.value)
                    setDirtyFields((prev) => ({ ...prev, username: true }))
                  }}
                  className="w-full rounded-xl border border-[var(--border-card)] bg-[var(--bg-app-alt)] px-3.5 py-2 text-sm text-[var(--text-primary)] focus:border-[var(--primary)] focus:outline-none disabled:opacity-60"
                />
              </div>

              <div>
                <label htmlFor="user-email" className="mb-1 block text-xs font-semibold uppercase tracking-wider text-[var(--text-secondary)]">
                  Email
                </label>
                <input
                  id="user-email"
                  type="email"
                  required
                  value={email}
                  onChange={(e) => {
                    setEmail(e.target.value)
                    setDirtyFields((prev) => ({ ...prev, email: true }))
                  }}
                  className="w-full rounded-xl border border-[var(--border-card)] bg-[var(--bg-app-alt)] px-3.5 py-2 text-sm text-[var(--text-primary)] focus:border-[var(--primary)] focus:outline-none"
                />
              </div>

              <div>
                <label htmlFor="user-phone" className="mb-1 block text-xs font-semibold uppercase tracking-wider text-[var(--text-secondary)]">
                  No. Telepon / WhatsApp
                </label>
                <input
                  id="user-phone"
                  type="text"
                  value={phone}
                  onChange={(e) => setPhone(e.target.value)}
                  placeholder="0812..."
                  className="w-full rounded-xl border border-[var(--border-card)] bg-[var(--bg-app-alt)] px-3.5 py-2 text-sm text-[var(--text-primary)] focus:border-[var(--primary)] focus:outline-none"
                />
              </div>
            </div>

            <div>
              <label htmlFor="user-password" className="mb-1 block text-xs font-semibold uppercase tracking-wider text-[var(--text-secondary)]">
                {isEdit ? 'Reset Password (Opsional, kosongkan jika tidak diubah)' : 'Password (Min. 8 karakter)'}
              </label>
              <input
                id="user-password"
                type="password"
                required={!isEdit}
                minLength={password ? 8 : undefined}
                value={password}
                onChange={(e) => setPassword(e.target.value)}
                placeholder="••••••••"
                className="w-full rounded-xl border border-[var(--border-card)] bg-[var(--bg-app-alt)] px-3.5 py-2 text-sm text-[var(--text-primary)] focus:border-[var(--primary)] focus:outline-none"
              />
            </div>

            <div>
              <label htmlFor="user-access-expires-at" className="mb-1 block text-xs font-semibold uppercase tracking-wider text-[var(--text-secondary)]">
                Masa Berlaku Akun (Opsional)
              </label>
              <input
                id="user-access-expires-at"
                type="datetime-local"
                value={accessExpiresAt}
                onChange={(e) => setAccessExpiresAt(e.target.value)}
                className="w-full rounded-xl border border-[var(--border-card)] bg-[var(--bg-app-alt)] px-3.5 py-2 text-sm text-[var(--text-primary)] focus:border-[var(--primary)] focus:outline-none sm:max-w-md"
              />
              <p className="mt-1 text-[11px] text-[var(--text-secondary)]">
                Kosongkan jika akun berlaku tanpa batas waktu. Akun yang melewati masa berlaku otomatis tidak dapat login dan seluruh sesinya dicabut saat masa berlaku diubah ke waktu lampau.
              </p>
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
              <div className="flex flex-wrap items-start justify-between gap-2">
                <div>
                  <h3 className="text-sm font-bold text-[var(--text-primary)]">Penugasan Peran &amp; Cabang</h3>
                  <p className="text-xs text-[var(--text-secondary)]">
                    Pengguna dapat memiliki peran berbeda di cabang berbeda, atau peran Pusat (Global).
                  </p>
                </div>
                <button
                  type="button"
                  onClick={addRoleRow}
                  disabled={availableRoles.length === 0}
                  className="inline-flex items-center gap-1.5 rounded-xl border border-[var(--primary)] bg-[var(--primary-soft-bg)] px-3 py-1.5 text-xs font-semibold text-[var(--primary-soft-text)] transition hover:opacity-90 disabled:cursor-not-allowed disabled:opacity-40"
                >
                  <Plus className="h-3.5 w-3.5" />
                  <span>Tambah Baris</span>
                </button>
              </div>

              {userType === 'EXTERNAL' && (
                <div className="rounded-xl border border-amber-500/30 bg-amber-500/10 px-3 py-2 text-[11px] text-amber-800 dark:text-amber-200">
                  Akun Eksternal hanya boleh diberi role Eksternal (hanya-baca) dan tetap dapat disimpan tanpa peran.
                  {availableRoles.length === 0
                    ? ' Saat ini tidak ada role Eksternal yang tersedia, sehingga akun disimpan tanpa peran.'
                    : ' Hanya role Eksternal yang ditampilkan di bawah ini.'}
                </div>
              )}

              {availableRoles.length === 0 && userType === 'INTERNAL' && (
                <p className="py-2 text-xs italic text-[var(--text-secondary)]">Belum ada peran yang dapat dipilih.</p>
              )}

              {roleRows.length === 0 && (
                <p className="py-2 text-xs italic text-[var(--text-secondary)]">
                  {userType === 'EXTERNAL'
                    ? 'Tidak ada penugasan peran untuk akun Eksternal.'
                    : 'Belum ada penugasan peran. Klik “Tambah Baris” untuk menetapkan peran.'}
                </p>
              )}

              <div className="space-y-2.5">
                {roleRows.map((row, idx) => (
                  <div key={idx} className="flex flex-col gap-2 rounded-xl border border-[var(--border-card)] bg-[var(--bg-surface)] p-3 sm:flex-row sm:items-center">
                    <div className="flex-1">
                      <select
                        aria-label={`Peran baris ${idx + 1}`}
                        value={row.role_id}
                        onChange={(e) => {
                          const nextRoleId = Number(e.target.value)
                          setRoleRows((prev) => prev.map((item, i) => (i === idx ? { ...item, role_id: nextRoleId } : item)))
                        }}
                        className="w-full rounded-lg border border-[var(--border-card)] bg-[var(--bg-app-alt)] px-3 py-2 text-xs font-semibold text-[var(--text-primary)] focus:border-[var(--primary)] focus:outline-none"
                      >
                        {availableRoles.map((r) => (
                          <option key={r.id} value={r.id}>
                            {humanizeLabel(r.name)}
                          </option>
                        ))}
                      </select>
                    </div>

                    <div className="flex flex-1 items-center gap-2">
                      <Building2 className="hidden h-4 w-4 shrink-0 text-[var(--text-secondary)] sm:block" />
                      <select
                        aria-label={`Cabang peran baris ${idx + 1}`}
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
                            {o.name}
                          </option>
                        ))}
                      </select>
                    </div>

                    <button
                      type="button"
                      onClick={() => setRoleRows((prev) => prev.filter((_, i) => i !== idx))}
                      className="inline-flex items-center justify-center rounded-lg p-2 text-rose-500 hover:bg-rose-500/10"
                      title="Hapus baris peran"
                      aria-label={`Hapus baris peran ${idx + 1}`}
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
          <button
            type="button"
            onClick={onClose}
            aria-label="Tutup daftar sesi"
            className="rounded-lg p-1.5 text-[var(--text-secondary)] hover:bg-[var(--bg-muted)]"
          >
            <X className="h-5 w-5" />
          </button>
        </div>

        <div className="divide-y divide-[var(--border-card)]">
          {sessionsQuery.isLoading && (
            <p className="py-6 text-center text-sm text-[var(--text-secondary)]">Memuat sesi perangkat...</p>
          )}
          {!sessionsQuery.isLoading && sessionsQuery.isError && (
            <p className="py-6 text-center text-sm text-rose-600 dark:text-rose-400">
              Gagal memuat sesi perangkat. Silakan coba lagi.
            </p>
          )}
          {!sessionsQuery.isLoading && !sessionsQuery.isError && sessionsQuery.data?.length === 0 && (
            <p className="py-6 text-center text-sm text-[var(--text-secondary)]">Tidak ada sesi login aktif.</p>
          )}
          {sessionsQuery.data?.map((s) => (
            <div key={s.id} className="flex items-start gap-3 py-3.5">
              <div className="mt-0.5 flex h-9 w-9 shrink-0 items-center justify-center rounded-xl bg-[var(--bg-muted)] text-[var(--text-secondary)]">
                <Laptop className="h-4 w-4" />
              </div>
              <div className="min-w-0 flex-1">
                <div className="break-words text-sm font-semibold text-[var(--text-primary)]">
                  {s.device_info || 'Perangkat Tidak Dikenal'}
                </div>
                <div className="mt-0.5 break-words text-xs text-[var(--text-secondary)]">
                  Alamat IP: {s.ip_address || '-'} • Terakhir digunakan: {formatDateTime(s.last_used_at)}
                </div>
              </div>
            </div>
          ))}
        </div>

        <div className="mt-6 flex flex-wrap items-center justify-between gap-2 border-t border-[var(--border-card)] pt-4">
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
              <span>{isRevoking ? 'Memutus Sesi...' : 'Putus Semua Sesi'}</span>
            </button>
          </PermissionGuard>
        </div>
      </div>
    </div>
  )
}
