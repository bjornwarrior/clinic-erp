import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query'
import { ArrowLeft, Check, Lock, Minus, Save, Search, ShieldCheck } from 'lucide-react'
import { useEffect, useMemo, useState, type FormEvent } from 'react'
import { Link, useNavigate, useParams } from 'react-router-dom'
import { extractErrorMessage, extractHttpStatus } from '../../api/client'
import { iamRolesApi } from '../../api/iam'
import type {
  DataScope,
  ModulePermissionGroup,
  ResourcePermissionGroup,
  RoleDetail,
  RoleFormPayload,
  RoleScope,
} from '../../types/iam'

const SCOPE_OPTIONS: Array<{ value: DataScope; label: string; desc: string }> = [
  { value: 'GLOBAL', label: 'GLOBAL', desc: 'Akses seluruh data lintas cabang dan kantor pusat.' },
  { value: 'OUTLET', label: 'OUTLET', desc: 'Terbatas hanya pada cabang klinik yang ditugaskan.' },
  { value: 'SELF', label: 'SELF', desc: 'Terbatas hanya pada jadwal & data milik sendiri.' },
]

function toUpperSnake(input: string): string {
  return input
    .trim()
    .toUpperCase()
    .replace(/[^A-Z0-9]+/g, '_')
    .replace(/^_+|_+$/g, '')
    .slice(0, 30)
}

interface ToggleSwitchProps {
  checked: boolean
  indeterminate?: boolean
  disabled?: boolean
  onChange: () => void
  label?: string
}

function ShieldToggleSwitch({ checked, indeterminate = false, disabled = false, onChange, label }: ToggleSwitchProps) {
  return (
    <button
      type="button"
      role="switch"
      aria-checked={indeterminate ? 'mixed' : checked}
      aria-label={label}
      disabled={disabled}
      onClick={onChange}
      className={`relative inline-flex h-6 w-11 shrink-0 items-center rounded-full border transition-colors focus:outline-none focus:ring-2 focus:ring-[var(--primary)]/30 disabled:cursor-not-allowed disabled:opacity-50 ${
        checked || indeterminate
          ? 'border-[var(--primary)] bg-[var(--primary)]'
          : 'border-[var(--border-card)] bg-[var(--bg-muted)]'
      }`}
    >
      <span
        className={`inline-flex h-4 w-4 items-center justify-center rounded-full bg-white text-[var(--primary)] shadow-xs transition-transform ${
          checked || indeterminate ? 'translate-x-5' : 'translate-x-1'
        }`}
      >
        {indeterminate && <Minus className="h-2.5 w-2.5 stroke-[3]" />}
        {!indeterminate && checked && <Check className="h-2.5 w-2.5 stroke-[3]" />}
      </span>
    </button>
  )
}

export function RoleFormPage() {
  const { id } = useParams<{ id: string }>()
  const isEdit = Boolean(id)
  const roleId = id ? Number(id) : 0

  const groupedQuery = useQuery({
    queryKey: ['iam-permissions-grouped'],
    queryFn: iamRolesApi.getGroupedPermissions,
  })

  const roleQuery = useQuery({
    queryKey: ['iam-role', roleId],
    queryFn: () => iamRolesApi.getRole(roleId),
    enabled: isEdit && roleId > 0,
  })

  if (isEdit && roleQuery.isLoading) {
    return <div className="py-12 text-center text-sm text-[var(--text-secondary)]">Memuat detail role...</div>
  }

  return (
    <RoleFormInner
      key={roleQuery.data?.id ?? 'new'}
      isEdit={isEdit}
      roleId={roleId}
      initialRole={roleQuery.data}
      groupedPermissions={groupedQuery.data}
      isPermissionsLoading={groupedQuery.isLoading}
    />
  )
}

interface RoleFormInnerProps {
  isEdit: boolean
  roleId: number
  initialRole: RoleDetail | undefined
  groupedPermissions: ModulePermissionGroup[] | undefined
  isPermissionsLoading: boolean
}

function RoleFormInner({
  isEdit,
  roleId,
  initialRole,
  groupedPermissions,
  isPermissionsLoading,
}: RoleFormInnerProps) {
  const navigate = useNavigate()
  const queryClient = useQueryClient()

  const [name, setName] = useState(initialRole?.name ?? '')
  const [code, setCode] = useState(initialRole?.code ?? '')
  const [codeManuallyEdited, setCodeManuallyEdited] = useState(Boolean(initialRole))
  const [dataScope, setDataScope] = useState<DataScope>(initialRole?.data_scope ?? 'OUTLET')
  const [roleScope, setRoleScope] = useState<RoleScope>(initialRole?.role_scope ?? 'INTERNAL')
  const [unlimitedSessions, setUnlimitedSessions] = useState(
    initialRole ? initialRole.max_active_sessions === null : true,
  )
  const [maxActiveSessions, setMaxActiveSessions] = useState<number>(initialRole?.max_active_sessions ?? 3)
  const [description, setDescription] = useState(initialRole?.description ?? '')
  const [isActive, setIsActive] = useState(initialRole?.is_active ?? true)
  const [selectedPermIds, setSelectedPermIds] = useState<Set<number>>(
    () => new Set(initialRole?.permission_ids ?? []),
  )

  const [activeModuleTab, setActiveModuleTab] = useState<string>('ALL')
  const [permSearch, setPermSearch] = useState('')
  const [formError, setFormError] = useState<string | null>(null)

  const isSystemRole = initialRole?.is_system ?? false
  const isSuperAdmin = initialRole?.code === 'SUPER_ADMIN'
  const isRoleScopeLocked =
    isSuperAdmin || (isSystemRole && (initialRole?.role_scope ?? 'INTERNAL') === 'INTERNAL')
  const isExternalRole = roleScope === 'EXTERNAL'

  const readPermissionIdSet = useMemo(() => {
    const ids = new Set<number>()
    groupedPermissions?.forEach((mod) =>
      mod.resources.forEach((res) =>
        res.permissions.forEach((perm) => {
          if (perm.action.toLowerCase() === 'read') ids.add(perm.id)
        }),
      ),
    )
    return ids
  }, [groupedPermissions])

  const lockedSuperAdminPermIds = useMemo(() => {
    const locked = new Set<number>()
    if (!isSuperAdmin || !groupedPermissions) return locked
    for (const mod of groupedPermissions) {
      if (mod.module !== 'iam') continue
      for (const res of mod.resources) {
        if (res.resource !== 'role') continue
        res.permissions.forEach((p) => locked.add(p.id))
      }
    }
    return locked
  }, [isSuperAdmin, groupedPermissions])

  const allPermissionIds = useMemo(() => {
    const ids: number[] = []
    groupedPermissions?.forEach((mod) =>
      mod.resources.forEach((res) =>
        res.permissions.forEach((p) => {
          if (isExternalRole && p.action.toLowerCase() !== 'read') return
          ids.push(p.id)
        }),
      ),
    )
    return ids
  }, [groupedPermissions, isExternalRole])

  const selectablePermissionIdSet = useMemo(() => new Set(allPermissionIds), [allPermissionIds])

  useEffect(() => {
    if (!isExternalRole || !groupedPermissions) return
    setSelectedPermIds((prev) => {
      const next = new Set<number>()
      prev.forEach((pid) => {
        if (readPermissionIdSet.has(pid)) next.add(pid)
      })
      return next.size === prev.size ? prev : next
    })
  }, [isExternalRole, groupedPermissions, readPermissionIdSet])

  const allSelected = allPermissionIds.length > 0 && allPermissionIds.every((pid) => selectedPermIds.has(pid))
  const someSelected = allPermissionIds.some((pid) => selectedPermIds.has(pid)) && !allSelected

  const handleToggleAllGlobal = () => {
    if (allSelected) {
      setSelectedPermIds(new Set(lockedSuperAdminPermIds))
    } else {
      setSelectedPermIds(new Set(allPermissionIds))
    }
  }

  const handleToggleResource = (res: ResourcePermissionGroup) => {
    const resIds = res.permissions.map((p) => p.id)
    const allResSelected = resIds.every((pid) => selectedPermIds.has(pid))
    setSelectedPermIds((prev) => {
      const next = new Set(prev)
      if (allResSelected) {
        resIds.forEach((pid) => {
          if (!lockedSuperAdminPermIds.has(pid) && selectablePermissionIdSet.has(pid)) {
            next.delete(pid)
          }
        })
      } else {
        resIds.forEach((pid) => {
          if (selectablePermissionIdSet.has(pid)) next.add(pid)
        })
      }
      return next
    })
  }

  const handleToggleModule = (mod: ModulePermissionGroup) => {
    const modIds = mod.resources.flatMap((res) => res.permissions.map((p) => p.id))
    const allModSelected = modIds.length > 0 && modIds.every((pid) => selectedPermIds.has(pid))
    setSelectedPermIds((prev) => {
      const next = new Set(prev)
      if (allModSelected) {
        modIds.forEach((pid) => {
          if (!lockedSuperAdminPermIds.has(pid) && selectablePermissionIdSet.has(pid)) {
            next.delete(pid)
          }
        })
      } else {
        modIds.forEach((pid) => {
          if (selectablePermissionIdSet.has(pid)) next.add(pid)
        })
      }
      return next
    })
  }

  const handleTogglePermission = (permId: number) => {
    if (lockedSuperAdminPermIds.has(permId) || !selectablePermissionIdSet.has(permId)) return
    setSelectedPermIds((prev) => {
      const next = new Set(prev)
      if (next.has(permId)) {
        next.delete(permId)
      } else {
        next.add(permId)
      }
      return next
    })
  }

  const filteredModules = useMemo(() => {
    if (!groupedPermissions) return []
    const q = permSearch.trim().toLowerCase()

    return groupedPermissions
      .filter((mod) => activeModuleTab === 'ALL' || mod.module === activeModuleTab)
      .map((mod): ModulePermissionGroup | null => {
        const filteredResources = mod.resources
          .map((res): ResourcePermissionGroup | null => {
            const scopedPermissions = isExternalRole
              ? res.permissions.filter((p) => p.action.toLowerCase() === 'read')
              : res.permissions
            if (scopedPermissions.length === 0) return null
            if (!q) return { ...res, permissions: scopedPermissions }
            const matchesRes = res.label.toLowerCase().includes(q) || res.resource.toLowerCase().includes(q)
            const perms = matchesRes
              ? scopedPermissions
              : scopedPermissions.filter(
                  (p) =>
                    p.name.toLowerCase().includes(q) ||
                    p.code.toLowerCase().includes(q) ||
                    p.action.toLowerCase().includes(q),
                )
            if (perms.length === 0) return null
            return { ...res, permissions: perms }
          })
          .filter((r): r is ResourcePermissionGroup => r !== null)

        if (filteredResources.length === 0) return null
        return { ...mod, resources: filteredResources }
      })
      .filter((m): m is ModulePermissionGroup => m !== null)
  }, [groupedPermissions, activeModuleTab, permSearch, isExternalRole])

  const saveMutation = useMutation({
    mutationFn: (payload: RoleFormPayload) =>
      isEdit ? iamRolesApi.updateRole(roleId, payload) : iamRolesApi.createRole(payload),
    onSuccess: () => {
      void queryClient.invalidateQueries({ queryKey: ['iam-roles'] })
      if (isEdit) {
        void queryClient.invalidateQueries({ queryKey: ['iam-role', roleId] })
      }
      navigate('/iam/roles')
    },
    onError: (err) => {
      const status = extractHttpStatus(err)
      const message = extractErrorMessage(
        err,
        status === 409
          ? 'Cakupan role tidak dapat diubah karena masih ditugaskan kepada pengguna dengan tipe akun yang tidak sesuai.'
          : 'Gagal menyimpan role dan matriks permission',
      )
      setFormError(message)
    },
  })

  const handleSubmit = (e: FormEvent) => {
    e.preventDefault()
    setFormError(null)

    const requestedPermissionIds = Array.from(selectedPermIds).filter((pid) =>
      selectablePermissionIdSet.has(pid),
    )
    const payload: RoleFormPayload = {
      code: code.trim().toUpperCase(),
      name: name.trim(),
      data_scope: dataScope,
      role_scope: roleScope,
      max_active_sessions: unlimitedSessions ? null : Math.max(1, Number(maxActiveSessions) || 1),
      description: description.trim() || null,
      is_active: isActive,
      permission_ids: requestedPermissionIds,
    }

    saveMutation.mutate(payload)
  }

  return (
    <form onSubmit={handleSubmit} className="space-y-6">
      <div className="flex flex-col gap-3 sm:flex-row sm:items-center sm:justify-between">
        <div className="flex items-center gap-3">
          <Link
            to="/iam/roles"
            className="inline-flex h-10 w-10 items-center justify-center rounded-xl border border-[var(--border-card)] bg-[var(--bg-surface)] text-[var(--text-secondary)] transition hover:border-[var(--primary)] hover:text-[var(--text-primary)]"
          >
            <ArrowLeft className="h-4 w-4" />
          </Link>
          <div>
            <div className="flex items-center gap-2">
              <h1 className="text-2xl font-bold tracking-tight text-[var(--text-primary)]">
                {isEdit ? `Edit Role: ${initialRole?.name ?? ''}` : 'Buat Role Baru'}
              </h1>
              {isSystemRole && (
                <span className="inline-flex items-center gap-1 rounded-md bg-[var(--primary-soft-bg)] px-2.5 py-0.5 text-xs font-semibold text-[var(--primary-soft-text)]">
                  <ShieldCheck className="h-3.5 w-3.5" />
                  System Role
                </span>
              )}
            </div>
            <p className="text-sm text-[var(--text-secondary)]">
              Konfigurasi identitas peran, cakupan data, batas sesi, dan matriks izin Shield.
            </p>
          </div>
        </div>

        <button
          type="submit"
          disabled={saveMutation.isPending}
          className="inline-flex items-center gap-2 self-start rounded-xl bg-[var(--primary)] px-5 py-2.5 text-sm font-semibold text-white shadow-sm transition hover:bg-[var(--primary-hover)] disabled:opacity-60"
        >
          <Save className="h-4 w-4" />
          <span>{saveMutation.isPending ? 'Menyimpan...' : 'Simpan Role & Permissions'}</span>
        </button>
      </div>

      {formError && (
        <div className="rounded-xl border border-rose-500/30 bg-rose-500/10 px-4 py-3 text-sm text-rose-600 dark:text-rose-400">
          {formError}
        </div>
      )}

      {/* Top Card: Role Details */}
      <div className="rounded-2xl border border-[var(--border-card)] bg-[var(--bg-surface)] p-6 shadow-xs">
        <h2 className="mb-5 text-base font-bold text-[var(--text-primary)]">Detail Role</h2>

        <div className="grid gap-5 md:grid-cols-2">
          <div>
            <label htmlFor="role-name" className="mb-1.5 block text-xs font-semibold uppercase tracking-wider text-[var(--text-secondary)]">
              Nama Role
            </label>
            <input
              id="role-name"
              type="text"
              required
              value={name}
              onChange={(e) => {
                const nextName = e.target.value
                setName(nextName)
                if (!isEdit && !codeManuallyEdited) {
                  setCode(toUpperSnake(nextName))
                }
              }}
              placeholder="Contoh: Supervisor Klinik"
              className="w-full rounded-xl border border-[var(--border-card)] bg-[var(--bg-app-alt)] px-3.5 py-2.5 text-sm text-[var(--text-primary)] focus:border-[var(--primary)] focus:outline-none focus:ring-2 focus:ring-[var(--primary)]/20"
            />
          </div>

          <div>
            <label htmlFor="role-code" className="mb-1.5 flex items-center gap-1.5 text-xs font-semibold uppercase tracking-wider text-[var(--text-secondary)]">
              <span>Kode Role</span>
              {isSystemRole && <Lock className="h-3.5 w-3.5 text-amber-500" />}
            </label>
            <input
              id="role-code"
              type="text"
              required
              disabled={isSystemRole}
              value={code}
              onChange={(e) => {
                setCodeManuallyEdited(true)
                setCode(toUpperSnake(e.target.value))
              }}
              placeholder="SUPERVISOR_KLINIK"
              className="w-full rounded-xl border border-[var(--border-card)] bg-[var(--bg-app-alt)] px-3.5 py-2.5 font-mono text-sm uppercase text-[var(--text-primary)] focus:border-[var(--primary)] focus:outline-none focus:ring-2 focus:ring-[var(--primary)]/20 disabled:cursor-not-allowed disabled:opacity-60"
            />
            {isSystemRole && (
              <p className="mt-1 text-xs text-[var(--text-secondary)]">
                Kode role bawaan sistem dikunci untuk menjaga integritas otorisasi.
              </p>
            )}
          </div>
        </div>

        <div className="mt-5">
          <div className="mb-2 text-xs font-semibold uppercase tracking-wider text-[var(--text-secondary)]">
            Data Scope
          </div>
          <div className="grid gap-3 md:grid-cols-3">
            {SCOPE_OPTIONS.map((opt) => {
              const selected = dataScope === opt.value
              return (
                <button
                  key={opt.value}
                  type="button"
                  onClick={() => setDataScope(opt.value)}
                  className={`rounded-xl border p-3.5 text-left transition ${
                    selected
                      ? 'border-[var(--primary)] bg-[var(--primary-soft-bg)]/60'
                      : 'border-[var(--border-card)] bg-[var(--bg-app-alt)] hover:border-[var(--primary)]/50'
                  }`}
                >
                  <div className="flex items-center justify-between">
                    <span className="text-xs font-bold tracking-wider text-[var(--text-primary)]">{opt.label}</span>
                    <span
                      className={`h-3.5 w-3.5 rounded-full border-2 ${
                        selected ? 'border-[var(--primary)] bg-[var(--primary)]' : 'border-[var(--text-secondary)]/40'
                      }`}
                    />
                  </div>
                  <p className="mt-1.5 text-xs text-[var(--text-secondary)]">{opt.desc}</p>
                </button>
              )
            })}
          </div>
        </div>

        <div className="mt-5">
          <div className="mb-2 text-xs font-semibold uppercase tracking-wider text-[var(--text-secondary)]">
            Cakupan Role (Internal / Eksternal)
          </div>
          <div className="grid gap-3 md:grid-cols-2">
            <button
              type="button"
              data-testid="role-scope-INTERNAL"
              disabled={isRoleScopeLocked}
              onClick={() => setRoleScope('INTERNAL')}
              className={`rounded-xl border p-3.5 text-left transition disabled:cursor-not-allowed disabled:opacity-65 ${
                roleScope === 'INTERNAL'
                  ? 'border-[var(--primary)] bg-[var(--primary-soft-bg)]/60'
                  : 'border-[var(--border-card)] bg-[var(--bg-app-alt)] hover:border-[var(--primary)]/50'
              }`}
            >
              <div className="flex items-center justify-between">
                <span className="text-xs font-bold tracking-wider text-[var(--text-primary)]">Internal</span>
                {roleScope === 'INTERNAL' && (
                  <span className="h-3.5 w-3.5 rounded-full border-2 border-[var(--primary)] bg-[var(--primary)]" />
                )}
              </div>
              <p className="mt-1.5 text-xs text-[var(--text-secondary)]">
                Untuk staf internal dengan izin operasional sesuai matriks Shield.
              </p>
            </button>
            <button
              type="button"
              data-testid="role-scope-EXTERNAL"
              disabled={isRoleScopeLocked}
              onClick={() => setRoleScope('EXTERNAL')}
              className={`rounded-xl border p-3.5 text-left transition disabled:cursor-not-allowed disabled:opacity-65 ${
                roleScope === 'EXTERNAL'
                  ? 'border-amber-500 bg-amber-500/10'
                  : 'border-[var(--border-card)] bg-[var(--bg-app-alt)] hover:border-amber-500/50'
              }`}
            >
              <div className="flex items-center justify-between">
                <span className="text-xs font-bold tracking-wider text-[var(--text-primary)]">Eksternal</span>
                {roleScope === 'EXTERNAL' && (
                  <span className="h-3.5 w-3.5 rounded-full border-2 border-amber-500 bg-amber-500" />
                )}
              </div>
              <p className="mt-1.5 text-xs text-[var(--text-secondary)]">
                Hanya-baca untuk vendor, kurir, auditor, atau pihak luar lain.
              </p>
            </button>
          </div>
          {isRoleScopeLocked && (
            <p className="mt-2 text-xs text-[var(--text-secondary)]">
              Cakupan role bawaan sistem internal dan SUPER_ADMIN dikunci agar integritas otorisasi tetap terjaga.
            </p>
          )}
          {isExternalRole && (
            <div
              data-testid="external-readonly-banner"
              className="mt-3 rounded-xl border border-amber-500/30 bg-amber-500/10 px-4 py-3 text-xs leading-relaxed text-amber-800 dark:text-amber-200"
            >
              <strong>Role Eksternal bersifat hanya-baca.</strong> Hanya izin baca (read) yang dapat dipilih pada matriks di bawah ini; izin perubahan data disembunyikan dan ditolak oleh backend.
            </div>
          )}
        </div>

        <div className="mt-5 grid gap-5 md:grid-cols-2">
          <div className="rounded-xl border border-[var(--border-card)] bg-[var(--bg-app-alt)] p-4">
            <div className="flex items-center justify-between">
              <div>
                <div className="text-sm font-semibold text-[var(--text-primary)]">Batas Sesi Aktif Per User</div>
                <div className="text-xs text-[var(--text-secondary)]">
                  Menerapkan auto-revoke FIFO saat batas perangkat tercapai.
                </div>
              </div>
              <label className="inline-flex cursor-pointer items-center gap-2 text-xs font-semibold text-[var(--text-primary)]">
                <input
                  type="checkbox"
                  checked={unlimitedSessions}
                  onChange={(e) => setUnlimitedSessions(e.target.checked)}
                  className="h-4 w-4 rounded accent-[var(--primary)]"
                />
                <span>Unlimited</span>
              </label>
            </div>
            {!unlimitedSessions && (
              <div className="mt-3">
                <input
                  type="number"
                  min={1}
                  max={50}
                  value={maxActiveSessions}
                  onChange={(e) => setMaxActiveSessions(Math.max(1, Number(e.target.value) || 1))}
                  className="w-36 rounded-lg border border-[var(--border-card)] bg-[var(--bg-surface)] px-3 py-1.5 text-sm font-semibold text-[var(--text-primary)] focus:border-[var(--primary)] focus:outline-none"
                />
                <span className="ml-2 text-xs text-[var(--text-secondary)]">perangkat aktif maksimal</span>
              </div>
            )}
          </div>

          <div className="flex flex-col justify-between rounded-xl border border-[var(--border-card)] bg-[var(--bg-app-alt)] p-4">
            <div className="flex items-center justify-between">
              <div>
                <div className="text-sm font-semibold text-[var(--text-primary)]">Status Aktif Role</div>
                <div className="text-xs text-[var(--text-secondary)]">
                  {isSuperAdmin
                    ? 'Role SUPER_ADMIN selalu aktif dan dilindungi.'
                    : 'Nonaktifkan untuk membekukan seluruh izin dari role ini.'}
                </div>
              </div>
              <ShieldToggleSwitch
                checked={isActive}
                disabled={isSuperAdmin}
                label="Aktifkan Role"
                onChange={() => setIsActive((v) => !v)}
              />
            </div>
          </div>
        </div>

        <div className="mt-5">
          <label htmlFor="role-desc" className="mb-1.5 block text-xs font-semibold uppercase tracking-wider text-[var(--text-secondary)]">
            Deskripsi
          </label>
          <textarea
            id="role-desc"
            rows={2}
            value={description}
            onChange={(e) => setDescription(e.target.value)}
            placeholder="Jelaskan tanggung jawab dan batasan role ini..."
            className="w-full rounded-xl border border-[var(--border-card)] bg-[var(--bg-app-alt)] px-3.5 py-2.5 text-sm text-[var(--text-primary)] focus:border-[var(--primary)] focus:outline-none focus:ring-2 focus:ring-[var(--primary)]/20"
          />
        </div>
      </div>

      {/* Filament Shield Permission Matrix Section */}
      <div className="rounded-2xl border border-[var(--border-card)] bg-[var(--bg-surface)] p-6 shadow-xs">
        <div className="flex flex-col gap-4 border-b border-[var(--border-card)] pb-5 lg:flex-row lg:items-center lg:justify-between">
          <div>
            <h2 className="text-base font-bold text-[var(--text-primary)]">Matriks Permission (Filament Shield)</h2>
            <p className="text-xs text-[var(--text-secondary)]">
              Terpilih <strong className="text-[var(--primary-soft-text)]">{selectedPermIds.size}</strong> dari{' '}
              <strong>{allPermissionIds.length}</strong> permission sistem.
            </p>
          </div>

          <div className="flex flex-col gap-3 sm:flex-row sm:items-center">
            <div className="relative">
              <Search className="pointer-events-none absolute left-3 top-1/2 h-4 w-4 -translate-y-1/2 text-[var(--text-secondary)]" />
              <input
                type="text"
                value={permSearch}
                onChange={(e) => setPermSearch(e.target.value)}
                placeholder="Cari permission / resource..."
                className="w-full rounded-xl border border-[var(--border-card)] bg-[var(--bg-app-alt)] py-2 pl-9 pr-3 text-xs text-[var(--text-primary)] focus:border-[var(--primary)] focus:outline-none sm:w-64"
              />
            </div>

            <div className="flex items-center gap-2.5 rounded-xl border border-[var(--border-card)] bg-[var(--bg-app-alt)] px-3.5 py-2">
              <span className="text-xs font-semibold text-[var(--text-primary)]">Select All</span>
              <ShieldToggleSwitch
                checked={allSelected}
                indeterminate={someSelected}
                label="Pilih Semua Permission"
                onChange={handleToggleAllGlobal}
              />
            </div>
          </div>
        </div>

        {isExternalRole && (
          <div className="mt-4 rounded-xl border border-amber-500/30 bg-amber-500/10 px-4 py-3 text-xs leading-relaxed text-amber-800 dark:text-amber-200">
            Mode hanya-baca: hanya izin <strong>read</strong> yang ditampilkan dan dapat dipilih untuk role Eksternal.
          </div>
        )}

        {groupedPermissions && (
          <div className="mt-4 flex flex-wrap gap-2">
            <button
              type="button"
              onClick={() => setActiveModuleTab('ALL')}
              className={`inline-flex items-center gap-2 rounded-xl px-3.5 py-1.5 text-xs font-semibold transition ${
                activeModuleTab === 'ALL'
                  ? 'bg-[var(--primary)] text-white shadow-xs'
                  : 'border border-[var(--border-card)] bg-[var(--bg-app-alt)] text-[var(--text-secondary)] hover:text-[var(--text-primary)]'
              }`}
            >
              <span>All Modules</span>
              <span
                className={`rounded-md px-1.5 py-0.5 text-[10px] ${
                  activeModuleTab === 'ALL'
                    ? 'bg-white/20 text-white'
                    : 'bg-[var(--bg-muted)] text-[var(--text-primary)]'
                }`}
              >
                {selectedPermIds.size} / {allPermissionIds.length}
              </span>
            </button>

            {groupedPermissions.map((mod) => {
              const modIds = mod.resources.flatMap((r) => r.permissions.map((p) => p.id))
              const modSelectedCount = modIds.filter((pid) => selectedPermIds.has(pid)).length
              const active = activeModuleTab === mod.module
              return (
                <button
                  key={mod.module}
                  type="button"
                  onClick={() => setActiveModuleTab(mod.module)}
                  className={`inline-flex items-center gap-2 rounded-xl px-3.5 py-1.5 text-xs font-semibold transition ${
                    active
                      ? 'bg-[var(--primary)] text-white shadow-xs'
                      : 'border border-[var(--border-card)] bg-[var(--bg-app-alt)] text-[var(--text-secondary)] hover:text-[var(--text-primary)]'
                  }`}
                >
                  <span>{mod.label}</span>
                  <span
                    className={`rounded-md px-1.5 py-0.5 text-[10px] ${
                      active ? 'bg-white/20 text-white' : 'bg-[var(--bg-muted)] text-[var(--text-primary)]'
                    }`}
                  >
                    {modSelectedCount} / {modIds.length}
                  </span>
                </button>
              )
            })}
          </div>
        )}

        <div className="mt-6 space-y-6">
          {isPermissionsLoading && (
            <p className="py-6 text-center text-sm text-[var(--text-secondary)]">Memuat matriks permission...</p>
          )}
          {!isPermissionsLoading && filteredModules.length === 0 && (
            <p className="py-8 text-center text-sm text-[var(--text-secondary)]">
              Tidak ada permission yang cocok dengan pencarian &ldquo;{permSearch}&rdquo;.
            </p>
          )}

          {filteredModules.map((mod) => {
            const modIds = mod.resources.flatMap((res) => res.permissions.map((p) => p.id))
            const modSelectedCount = modIds.filter((pid) => selectedPermIds.has(pid)).length
            const allModSelected = modIds.length > 0 && modSelectedCount === modIds.length
            const someModSelected = modSelectedCount > 0 && !allModSelected

            return (
            <div key={mod.module} className="space-y-3">
              <div className="flex items-center gap-2">
                <span className="text-xs font-bold uppercase tracking-wider text-[var(--primary-soft-text)]">
                  {mod.label}
                </span>
                <span className="text-[11px] font-medium text-[var(--text-secondary)]">
                  {modSelectedCount}/{modIds.length}
                </span>
                <div className="h-px flex-1 bg-[var(--border-card)]" />
                <span className="text-[11px] font-semibold text-[var(--text-secondary)]">Pilih Modul</span>
                <ShieldToggleSwitch
                  checked={allModSelected}
                  indeterminate={someModSelected}
                  label={`Pilih semua izin modul ${mod.label}`}
                  onChange={() => handleToggleModule(mod)}
                />
              </div>

              <div className="grid gap-4 md:grid-cols-2 xl:grid-cols-3">
                {mod.resources.map((res) => {
                  const resIds = res.permissions.map((p) => p.id)
                  const selectedInRes = resIds.filter((pid) => selectedPermIds.has(pid)).length
                  const allResSelected = resIds.length > 0 && selectedInRes === resIds.length
                  const someResSelected = selectedInRes > 0 && !allResSelected

                  return (
                    <div
                      key={`${mod.module}:${res.resource}`}
                      className="flex flex-col rounded-2xl border border-[var(--border-card)] bg-[var(--bg-app-alt)] transition hover:border-[var(--primary)]/50"
                    >
                      <div className="flex items-center justify-between border-b border-[var(--border-card)] px-4 py-3">
                        <div>
                          <h3 className="text-sm font-bold text-[var(--text-primary)]">{res.label}</h3>
                          <span className="font-mono text-[11px] text-[var(--text-secondary)]">
                            {mod.module}:{res.resource} &bull; {selectedInRes}/{resIds.length}
                          </span>
                        </div>
                        <ShieldToggleSwitch
                          checked={allResSelected}
                          indeterminate={someResSelected}
                          label={`Pilih semua izin ${res.label}`}
                          onChange={() => handleToggleResource(res)}
                        />
                      </div>

                      <div className="divide-y divide-[var(--border-card)]/60 p-2">
                        {res.permissions.map((perm) => {
                          const checked = selectedPermIds.has(perm.id)
                          const locked = lockedSuperAdminPermIds.has(perm.id)
                          return (
                            <label
                              key={perm.id}
                              className={`flex items-start gap-3 rounded-xl px-2.5 py-2 transition ${
                                locked
                                  ? 'cursor-not-allowed opacity-80'
                                  : 'cursor-pointer hover:bg-[var(--bg-surface)]'
                              }`}
                            >
                              <input
                                type="checkbox"
                                checked={checked}
                                disabled={locked}
                                onChange={() => handleTogglePermission(perm.id)}
                                className="mt-0.5 h-4 w-4 rounded accent-[var(--primary)]"
                              />
                              <div className="min-w-0 flex-1">
                                <div className="flex items-center justify-between gap-2">
                                  <span className="text-xs font-semibold text-[var(--text-primary)]">{perm.name}</span>
                                  {locked && <Lock className="h-3 w-3 shrink-0 text-amber-500" />}
                                </div>
                                <div className="truncate font-mono text-[11px] text-[var(--text-secondary)]">
                                  {perm.code}
                                </div>
                              </div>
                            </label>
                          )
                        })}
                      </div>
                    </div>
                  )
                })}
              </div>
            </div>
            )
          })}
        </div>
      </div>
    </form>
  )
}
