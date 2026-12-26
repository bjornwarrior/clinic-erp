import {
  AlarmClockCheck,
  ArrowLeftRight,
  BadgePercent,
  Boxes,
  Building2,
  CalendarCheck2,
  CalendarClock,
  CalendarHeart,
  CalendarRange,
  ChevronDown,
  ChevronLeft,
  ChevronRight,
  ClipboardEdit,
  ClipboardList,
  Coins,
  Database,
  GitBranch,
  History,
  KeyRound,
  Layers,
  LayoutDashboard,
  LogOut,
  Menu,
  Moon,
  PackageCheck,
  ReceiptText,
  ScrollText,
  Send,
  Settings2,
  Shield,
  ShoppingCart,
  Sparkles,
  Stethoscope,
  Sun,
  Truck,
  Undo2,
  UserCheck,
  FlaskConical,
  Trash2,
  FileText,
  FileWarning,
  Users,
  Wallet,
  X,
} from 'lucide-react'
import { useMemo, useState, type ReactNode } from 'react'
import { Link, NavLink, useLocation, useNavigate } from 'react-router-dom'
import { APP_NAME } from '../api/client'
import { PermissionGuard } from '../components/PermissionGuard'
import { useAuth } from '../contexts/auth-context'
import { useTheme } from '../contexts/theme-context'
import { generatedMasterNav } from '../routes/generatedNav'

interface SidebarItem {
  to: string
  label: string
  icon: typeof LayoutDashboard
  permission?: string
  disabled?: boolean
}

interface SidebarSubGroup {
  id: string
  label: string
  items: SidebarItem[]
}

interface SidebarGroup {
  id: string
  label: string
  anyOf?: string[]
  items?: SidebarItem[]
  subGroups?: SidebarSubGroup[]
}

const MASTER_GROUP_ORDER = [
  'Organization',
  'Catalog',
  'Catalog (Support)',
  'Parties',
  'Clinical & Legal',
  'Finance & Tax',
  'Geography',
  'System & Ops',
  'General',
]

function formatMasterSubGroupLabel(rawGroup: string): string {
  const cleaned = rawGroup.replace(/^Master:\s*/i, '').trim()
  if (!cleaned || cleaned.toLowerCase() === 'master data') {
    return 'General'
  }
  return cleaned
}

function buildMasterSubGroups(): SidebarSubGroup[] {
  if (generatedMasterNav.length === 0) return []

  const grouped = new Map<string, SidebarItem[]>()
  for (const item of generatedMasterNav) {
    const label = formatMasterSubGroupLabel(item.group || 'Master Data')
    const list = grouped.get(label) ?? []
    list.push({
      to: item.to,
      label: item.label,
      icon: item.icon,
      permission: item.permission,
    })
    grouped.set(label, list)
  }

  const orderedLabels = [
    ...MASTER_GROUP_ORDER.filter((label) => grouped.has(label)),
    ...Array.from(grouped.keys())
      .filter((label) => !MASTER_GROUP_ORDER.includes(label))
      .sort((a, b) => a.localeCompare(b)),
  ]

  return orderedLabels.map((label) => {
    const slug = label
      .toLowerCase()
      .replace(/[^a-z0-9]+/g, '-')
      .replace(/(^-|-$)/g, '')

    return {
      id: `master-sub-${slug}`,
      label,
      items: (grouped.get(label) ?? []).sort((a, b) => a.label.localeCompare(b.label)),
    }
  })
}

export function DashboardLayout({ children }: { children: ReactNode }) {
  const { user, activeOutletId, setActiveOutletId, logout, hasPermission } = useAuth()
  const { theme, toggleTheme } = useTheme()
  const navigate = useNavigate()
  const location = useLocation()

  const isExternalUser = user?.profile.user_type === 'EXTERNAL'
  const [collapsed, setCollapsed] = useState(false)
  const [mobileOpen, setMobileOpen] = useState(false)
  const [openGroups, setOpenGroups] = useState<Set<string>>(() => new Set(['overview']))
  const [openSubGroups, setOpenSubGroups] = useState<Set<string>>(() => new Set())

  const masterSubGroups = useMemo(() => buildMasterSubGroups(), [])

  const groups: SidebarGroup[] = [
    {
      id: 'overview',
      label: 'Overview',
      items: [{ to: '/', label: 'Dashboard', icon: LayoutDashboard }],
    },
    {
      id: 'access',
      label: 'Access Control',
      anyOf: ['iam:role:read', 'iam:user:read'],
      items: [
        { to: '/iam/roles', label: 'Roles & Permissions', icon: KeyRound, permission: 'iam:role:read' },
        { to: '/iam/users', label: 'Users', icon: Users, permission: 'iam:user:read' },
      ],
    },
    {
      id: 'hr',
      label: 'HR',
      anyOf: ['hr:employee:read', 'hr:medical:read', 'hr:organization:read'],
      items: [
        { to: '/hr/employees', label: 'Employee Directory', icon: Users, permission: 'hr:employee:read' },
        { to: '/hr/medical-compliance', label: 'Medical Compliance (STR/SIP)', icon: Stethoscope, permission: 'hr:medical:read' },
        { to: '/hr/master', label: 'Master Data HR', icon: Database, permission: 'hr:organization:read' },
      ],
    },
    {
      id: 'attendance',
      label: 'Attendance',
      anyOf: [
        'attendance:self:read',
        'attendance:monthly:read',
        'attendance:correction:request',
        'attendance:audit:read',
      ],
      items: [
        { to: '/attendance/clock', label: 'Presensi Mandiri', icon: UserCheck, permission: 'attendance:self:read' },
        { to: '/attendance/daily', label: 'Rekap Harian', icon: CalendarCheck2, permission: 'attendance:self:read' },
        { to: '/attendance/monthly', label: 'Rekap Bulanan', icon: CalendarClock, permission: 'attendance:monthly:read' },
        { to: '/attendance/logs', label: 'Log Presensi', icon: ScrollText, permission: 'attendance:self:read' },
        { to: '/attendance/schedules', label: 'Roster & Jadwal', icon: CalendarRange, permission: 'attendance:self:read' },
        { to: '/attendance/leaves', label: 'Cuti & Izin', icon: CalendarHeart, permission: 'attendance:self:read' },
        { to: '/attendance/permits', label: 'Izin Terlambat & Pulang Cepat', icon: AlarmClockCheck, permission: 'attendance:self:read' },
        { to: '/attendance/corrections', label: 'Koreksi Absensi', icon: ClipboardEdit, permission: 'attendance:correction:request' },
        { to: '/attendance/master', label: 'Master Attendance', icon: Settings2, permission: 'attendance:self:read' },
        { to: '/attendance/audit-logs', label: 'Audit Log', icon: History, permission: 'attendance:audit:read' },
      ],
    },
    ...(masterSubGroups.length > 0
      ? [
          {
            id: 'master',
            label: 'Master',
            anyOf: generatedMasterNav.map((item) => item.permission),
            subGroups: masterSubGroups,
          },
        ]
      : []),
    {
      id: 'inventory',
      label: 'Inventory',
      anyOf: [
        'inventory:stock:read',
        'inventory:batch:read',
        'inventory:movement:read',
        'inventory:audit:read',
        'inventory:transfer:read',
        'inventory:opname:manage',
        'inventory:valuation:read',
        'inventory:item_request:read',
        'inventory:item_request:triage',
      ],
      items: [
        { to: '/inventory/stocks', label: 'Saldo Stok', icon: Boxes, permission: 'inventory:stock:read' },
        { to: '/inventory/item-requests', label: 'Permintaan Barang', icon: ClipboardList, permission: 'inventory:item_request:read' },
        { to: '/inventory/item-requests/triage', label: 'Triage Permintaan', icon: GitBranch, permission: 'inventory:item_request:triage' },
        { to: '/inventory/batches', label: 'Batch & Kedaluwarsa', icon: Layers, permission: 'inventory:batch:read' },
        { to: '/inventory/movements', label: 'Kartu Stok & Mutasi', icon: ArrowLeftRight, permission: 'inventory:movement:read' },
        { to: '/inventory/transfers', label: 'Transfer Antar-Cabang', icon: Send, permission: 'inventory:transfer:read' },
        { to: '/inventory/opname', label: 'Stock Opname', icon: ClipboardList, permission: 'inventory:opname:manage' },
        { to: '/inventory/valuation', label: 'Valuasi & HPP', icon: Coins, permission: 'inventory:valuation:read' },
        { to: '/inventory/audit-logs', label: 'Audit Inventory', icon: History, permission: 'inventory:audit:read' },
      ],
    },
    {
      id: 'purchasing',
      label: 'Pengadaan',
      anyOf: [
        'purchasing:request:read',
        'purchasing:order:read',
        'purchasing:receipt:read',
        'purchasing:bill:read',
        'purchasing:return:read',
        'purchasing:audit:read',
        'purchasing:discount:read',
      ],
      items: [
        { to: '/purchasing/requests', label: 'Permintaan Pembelian', icon: ClipboardEdit, permission: 'purchasing:request:read' },
        { to: '/purchasing/orders', label: 'Pesanan Pembelian', icon: ShoppingCart, permission: 'purchasing:order:read' },
        { to: '/purchasing/receipts', label: 'Penerimaan Barang', icon: PackageCheck, permission: 'purchasing:receipt:read' },
        { to: '/purchasing/bills', label: 'Faktur Pemasok', icon: ReceiptText, permission: 'purchasing:bill:read' },
        { to: '/purchasing/returns', label: 'Nota Debit & Retur', icon: Undo2, permission: 'purchasing:return:read' },
        { to: '/purchasing/discounts', label: 'Aturan Diskon Vendor', icon: BadgePercent, permission: 'purchasing:discount:read' },
        { to: '/purchasing/audit-logs', label: 'Jejak Audit Pengadaan', icon: ScrollText, permission: 'purchasing:audit:read' },
      ],
    },
    {
      id: 'logistics',
      label: 'Logistik & Rantai Pasok',
      anyOf: [
        'delivery:shipment:read',
        'delivery:audit:read',
        'supply_chain:lineage:read',
      ],
      items: [
        { to: '/logistics/shipments', label: 'Pengiriman & Surat Jalan', icon: Truck, permission: 'delivery:shipment:read' },
        { to: '/logistics/audit-logs', label: 'Jejak Audit Pengiriman', icon: ScrollText, permission: 'delivery:audit:read' },
        { to: '/supply-chain/lineage', label: 'Alur Dokumen', icon: GitBranch, permission: 'supply_chain:lineage:read' },
      ],
    },
    {
      id: 'waste',
      label: 'Limbah Medis & Pemusnahan',
      anyOf: [
        'waste:write_off:read',
        'waste:log:read',
        'waste:manifest:read',
        'waste:reconciliation:read',
        'waste:audit:read',
      ],
      items: [
        { to: '/waste/write-offs', label: 'Pemusnahan Stok', icon: Trash2, permission: 'waste:write_off:read' },
        { to: '/waste/tps-logs', label: 'Buku TPS Limbah', icon: FlaskConical, permission: 'waste:log:read' },
        { to: '/waste/manifests', label: 'Manifest Pengangkutan B3', icon: Truck, permission: 'waste:manifest:read' },
        { to: '/waste/reconciliations', label: 'Rekonsiliasi Vial Bekas', icon: FileWarning, permission: 'waste:reconciliation:read' },
        { to: '/waste/audit-logs', label: 'Jejak Audit Limbah', icon: ScrollText, permission: 'waste:audit:read' },
      ],
    },
    {
      id: 'documents',
      label: 'Dokumen Digital',
      items: [
        {
          to: '/documents/pending-signatures',
          label: 'Tanda Tangan Saya',
          icon: ClipboardList,
        },
        {
          to: '/settings/document-templates',
          label: 'Master Template Dokumen',
          icon: FileText,
          permission: 'documents:template:read',
        },
      ],
    },
    {
      id: 'operations',
      label: 'Operasional Klinik',
      items: [
        { to: '/queue', label: 'Antrean & Registrasi', icon: UserCheck, disabled: true },
        { to: '/emr', label: 'Rekam Medis & EMR', icon: Sparkles, disabled: true },
        { to: '/pos', label: 'Kasir & Billing POS', icon: Wallet, disabled: true },
      ],
    },
  ]

  const canSeeSidebarItem = (item: SidebarItem): boolean => {
    if (isExternalUser) {
      // External accounts only see their permitted read menus plus the
      // self-service "Tanda Tangan Saya" inbox (works even with zero roles).
      return (
        item.to === '/documents/pending-signatures' ||
        (Boolean(item.permission) && hasPermission(item.permission as string))
      )
    }
    return !item.permission || hasPermission(item.permission)
  }

  const visibleGroups = groups
    .map((group) => ({
      ...group,
      items: group.items?.filter(canSeeSidebarItem),
      subGroups: group.subGroups
        ?.map((sub) => ({
          ...sub,
          items: sub.items.filter(canSeeSidebarItem),
        }))
        .filter((sub) => sub.items.length > 0),
    }))
    .filter((group) => (group.items?.length ?? 0) > 0 || (group.subGroups?.length ?? 0) > 0)
    .filter((group) => !group.anyOf || group.anyOf.some((permission) => hasPermission(permission)))

  const isItemActive = (item: SidebarItem) => {
    if (item.disabled) return false
    if (item.to === '/') return location.pathname === '/'
    return location.pathname === item.to || location.pathname.startsWith(`${item.to}/`)
  }

  const activeGroup = visibleGroups.find(
    (group) =>
      group.items?.some(isItemActive) ||
      group.subGroups?.some((sub) => sub.items.some(isItemActive)),
  )
  const activeGroupId = activeGroup?.id
  const activeSubGroupId = activeGroup?.subGroups?.find((sub) => sub.items.some(isItemActive))?.id

  const activeRouteKey = `${activeGroupId ?? ''}|${activeSubGroupId ?? ''}`
  const [lastAutoOpenKey, setLastAutoOpenKey] = useState<string>('|')

  if (activeRouteKey !== '|' && activeRouteKey !== lastAutoOpenKey) {
    setLastAutoOpenKey(activeRouteKey)
    if (activeGroupId && !openGroups.has(activeGroupId)) {
      setOpenGroups((prev) => {
        const next = new Set(prev)
        next.add(activeGroupId)
        return next
      })
    }
    if (activeSubGroupId && !openSubGroups.has(activeSubGroupId)) {
      setOpenSubGroups((prev) => {
        const next = new Set(prev)
        next.add(activeSubGroupId)
        return next
      })
    }
  }

  const toggleGroup = (groupId: string) => {
    setOpenGroups((prev) => {
      const next = new Set(prev)
      if (next.has(groupId)) {
        next.delete(groupId)
      } else {
        next.add(groupId)
      }
      return next
    })
  }

  const toggleSubGroup = (subGroupId: string) => {
    setOpenSubGroups((prev) => {
      const next = new Set(prev)
      if (next.has(subGroupId)) {
        next.delete(subGroupId)
      } else {
        next.add(subGroupId)
      }
      return next
    })
  }

  const handleLogout = async () => {
    await logout()
    navigate('/login', { replace: true })
  }

  const navItemClass = ({ isActive }: { isActive: boolean }) =>
    `flex items-center gap-3 rounded-xl px-3 py-2 text-sm font-medium transition-colors ${
      isActive
        ? 'bg-[var(--primary-soft-bg)] text-[var(--primary-soft-text)]'
        : 'text-[var(--text-secondary)] hover:bg-[var(--bg-muted)] hover:text-[var(--text-primary)]'
    }`

  const pathname = location.pathname.replace(/\/+$/, '') || '/'
  const navTargets = groups.flatMap((group) => [
    ...(group.items?.map((item) => item.to) ?? []),
    ...(group.subGroups?.flatMap((subGroup) => subGroup.items.map((item) => item.to)) ?? []),
  ])
  const activeTarget = navTargets
    .filter((target) =>
      target === '/' ? pathname === '/' : pathname === target || pathname.startsWith(`${target}/`),
    )
    .sort((a, b) => b.length - a.length)[0]

  // Only the most specific menu (longest matching prefix) may appear active so
  // /inventory/item-requests/triage never lights up the parent list menu.
  const isNavActive = (to: string) => {
    if (to === '/') return pathname === '/'
    return activeTarget === to
  }

  const renderNavItem = (item: SidebarItem) => {
    const Icon = item.icon

    if (item.disabled) {
      return (
        <div
          key={item.to}
          className="flex cursor-not-allowed items-center justify-between rounded-xl px-3 py-2 text-sm text-[var(--text-secondary)]/60"
          title={collapsed ? `${item.label} (modul sprint berikutnya)` : 'Modul Sprint berikutnya'}
        >
          <div className="flex items-center gap-3 overflow-hidden">
            <Icon className="h-4 w-4 shrink-0" />
            {!collapsed && <span className="truncate">{item.label}</span>}
          </div>
          {!collapsed && (
            <span className="rounded-md bg-[var(--bg-muted)] px-1.5 py-0.5 text-[10px] font-medium">Soon</span>
          )}
        </div>
      )
    }

    return (
      <PermissionGuard key={item.to} permission={item.permission}>
        <NavLink
          to={item.to}
          end={item.to === '/'}
          className={({ isActive }) => navItemClass({ isActive: isNavActive(item.to) && isActive })}
          title={collapsed ? item.label : undefined}
          onClick={() => setMobileOpen(false)}
        >
          <Icon className="h-4 w-4 shrink-0" />
          {!collapsed && <span className="truncate">{item.label}</span>}
        </NavLink>
      </PermissionGuard>
    )
  }

  const sidebarContent = (
    <div className="flex h-full min-h-0 flex-col">
      <div className="flex h-16 shrink-0 items-center justify-between border-b border-[var(--border-subtle)] px-4">
        <Link to="/" className="flex items-center gap-2.5 overflow-hidden" onClick={() => setMobileOpen(false)}>
          <div className="flex h-9 w-9 shrink-0 items-center justify-center rounded-xl bg-[var(--primary)] text-white shadow-sm">
            <Shield className="h-5 w-5" />
          </div>
          {!collapsed && (
            <div className="min-w-0">
              <div className="truncate text-sm font-bold text-[var(--text-primary)]">{APP_NAME}</div>
              <div className="truncate text-[11px] text-[var(--text-secondary)]">Enterprise Information System</div>
            </div>
          )}
        </Link>
        <button
          type="button"
          onClick={() => setCollapsed((c) => !c)}
          className="hidden rounded-lg p-1.5 text-[var(--text-secondary)] hover:bg-[var(--bg-muted)] hover:text-[var(--text-primary)] lg:inline-flex"
          title={collapsed ? 'Perluas Sidebar' : 'Kecilkan Sidebar'}
        >
          {collapsed ? <ChevronRight className="h-4 w-4" /> : <ChevronLeft className="h-4 w-4" />}
        </button>
        <button
          type="button"
          onClick={() => setMobileOpen(false)}
          className="rounded-lg p-1.5 text-[var(--text-secondary)] hover:bg-[var(--bg-muted)] lg:hidden"
        >
          <X className="h-5 w-5" />
        </button>
      </div>

      <nav className="min-h-0 flex-1 space-y-2.5 overflow-y-auto px-3 py-4">
        {visibleGroups.map((group) => {
          const isOpen = collapsed || openGroups.has(group.id)
          const flatCollapsedItems = [
            ...(group.items ?? []),
            ...(group.subGroups?.flatMap((sub) => sub.items) ?? []),
          ]

          return (
            <PermissionGuard key={group.id} anyOf={group.anyOf}>
              <div>
                {!collapsed && (
                  <button
                    type="button"
                    onClick={() => toggleGroup(group.id)}
                    aria-expanded={isOpen}
                    className="mb-1 flex w-full items-center justify-between rounded-lg px-3 py-1.5 text-left text-[11px] font-semibold uppercase tracking-wider text-[var(--text-secondary)] transition hover:text-[var(--text-primary)]"
                  >
                    <span className="truncate">{group.label}</span>
                    <ChevronDown
                      className={`h-3.5 w-3.5 shrink-0 transition-transform duration-200 ${isOpen ? '' : '-rotate-90'}`}
                    />
                  </button>
                )}
                {collapsed && <div className="mx-3 mb-1.5 h-px bg-[var(--border-subtle)]" />}

                {collapsed ? (
                  <div className="space-y-1">{flatCollapsedItems.map(renderNavItem)}</div>
                ) : (
                  isOpen && (
                    <div className="space-y-1">
                      {group.items?.map(renderNavItem)}

                      {group.subGroups && group.subGroups.length > 0 && (
                        <div className="ml-2.5 space-y-1 border-l border-[var(--border-subtle)] pl-2">
                          {group.subGroups.map((sub) => {
                            const isSubOpen = openSubGroups.has(sub.id)
                            return (
                              <div key={sub.id}>
                                <button
                                  type="button"
                                  onClick={() => toggleSubGroup(sub.id)}
                                  aria-expanded={isSubOpen}
                                  className="flex w-full items-center justify-between rounded-lg px-2.5 py-1.5 text-left text-xs font-semibold text-[var(--text-secondary)] transition hover:bg-[var(--bg-muted)]/60 hover:text-[var(--text-primary)]"
                                >
                                  <span className="truncate">{sub.label}</span>
                                  <ChevronDown
                                    className={`h-3 w-3 shrink-0 transition-transform duration-200 ${isSubOpen ? '' : '-rotate-90'}`}
                                  />
                                </button>
                                {isSubOpen && (
                                  <div className="mt-0.5 space-y-0.5 pl-1">{sub.items.map(renderNavItem)}</div>
                                )}
                              </div>
                            )
                          })}
                        </div>
                      )}
                    </div>
                  )
                )}
              </div>
            </PermissionGuard>
          )
        })}
      </nav>

      <div className="shrink-0 border-t border-[var(--border-subtle)] p-3">
        {!collapsed && user && (
          <div className="mb-2 rounded-xl bg-[var(--bg-muted)] px-3 py-2.5">
            <div className="truncate text-xs font-semibold text-[var(--text-primary)]">{user.profile.full_name}</div>
            <div className="truncate text-[11px] text-[var(--text-secondary)]">
              @{user.profile.username} • Scope:{' '}
              <span className="font-semibold text-[var(--primary-soft-text)]">{user.effective_scope}</span>
            </div>
          </div>
        )}
        <button
          type="button"
          onClick={handleLogout}
          className="flex w-full items-center justify-center gap-2 rounded-xl border border-[var(--border-card)] px-3 py-2 text-xs font-semibold text-rose-600 transition hover:bg-rose-500/10 dark:text-rose-400"
          title="Keluar"
        >
          <LogOut className="h-4 w-4 shrink-0" />
          {!collapsed && <span>Keluar</span>}
        </button>
      </div>
    </div>
  )

  return (
    <div className="flex min-h-screen bg-[var(--bg-app)] text-[var(--text-primary)]">
      {/* Desktop Sidebar */}
      <aside
        className={`sticky top-0 hidden h-screen shrink-0 flex-col overflow-hidden border-r border-[var(--border-subtle)] bg-[var(--bg-surface)] transition-all duration-200 lg:flex ${
          collapsed ? 'w-20' : 'w-64'
        }`}
      >
        {sidebarContent}
      </aside>

      {/* Mobile Sidebar Overlay */}
      {mobileOpen && (
        <div className="fixed inset-0 z-50 flex lg:hidden">
          <div className="fixed inset-0 bg-slate-950/60 backdrop-blur-xs" onClick={() => setMobileOpen(false)} />
          <aside className="relative z-10 flex w-72 flex-col overflow-hidden border-r border-[var(--border-subtle)] bg-[var(--bg-surface)]">
            {sidebarContent}
          </aside>
        </div>
      )}

      {/* Main Content Area */}
      <div className="flex min-w-0 flex-1 flex-col">
        <header className="sticky top-0 z-30 flex h-16 items-center justify-between gap-2 border-b border-[var(--border-subtle)] bg-[var(--bg-surface)]/95 px-3 backdrop-blur-sm sm:gap-4 sm:px-6">
          <div className="flex min-w-0 flex-1 items-center gap-2 sm:gap-3">
            <button
              type="button"
              onClick={() => setMobileOpen(true)}
              className="shrink-0 rounded-lg p-2 text-[var(--text-secondary)] hover:bg-[var(--bg-muted)] lg:hidden"
              aria-label="Buka menu navigasi"
            >
              <Menu className="h-5 w-5" />
            </button>

            {/* Outlet Context Switcher */}
            {user && (
              <div className="flex min-w-0 flex-1 items-center gap-2">
                <Building2 className="hidden h-4 w-4 shrink-0 text-[var(--primary)] sm:block" />
                <label htmlFor="outlet-switcher" className="sr-only">
                  Pilih Cabang Aktif
                </label>
                <select
                  id="outlet-switcher"
                  value={activeOutletId === null ? 'global' : String(activeOutletId)}
                  onChange={(e) => {
                    const val = e.target.value
                    void setActiveOutletId(val === 'global' ? null : Number(val))
                  }}
                  className="min-w-0 max-w-[230px] flex-1 truncate rounded-xl border border-[var(--border-card)] bg-[var(--bg-app-alt)] px-3 py-1.5 text-xs font-medium text-[var(--text-primary)] focus:border-[var(--primary)] focus:outline-none sm:max-w-xs sm:flex-none"
                >
                  {user.has_global_role && <option value="global">Semua Cabang / Kantor Pusat (Global)</option>}
                  {user.accessible_outlets.map((outlet) => (
                    <option key={outlet.id} value={outlet.id}>
                      [{outlet.code}] {outlet.name}
                    </option>
                  ))}
                </select>
              </div>
            )}
          </div>

          <div className="flex shrink-0 items-center gap-1.5 sm:gap-2.5">
            <button
              type="button"
              onClick={toggleTheme}
              className="inline-flex items-center gap-2 rounded-xl border border-[var(--border-card)] bg-[var(--bg-app-alt)] px-3 py-1.5 text-xs font-medium text-[var(--text-secondary)] transition hover:border-[var(--primary)] hover:text-[var(--text-primary)]"
              title={theme === 'dark' ? 'Beralih ke Light Mode (Biru Muda & Putih)' : 'Beralih ke Dark Mode (Biru Hitam)'}
            >
              {theme === 'dark' ? (
                <>
                  <Sun className="h-4 w-4 text-sky-400" />
                  <span className="hidden sm:inline">Light</span>
                </>
              ) : (
                <>
                  <Moon className="h-4 w-4 text-sky-600" />
                  <span className="hidden sm:inline">Dark</span>
                </>
              )}
            </button>

            {user && (
              <div className="hidden items-center gap-2.5 rounded-xl border border-[var(--border-card)] bg-[var(--bg-app-alt)] px-3 py-1.5 sm:flex">
                <div className="flex h-6 w-6 items-center justify-center rounded-full bg-[var(--primary)] text-[11px] font-bold text-white">
                  {user.profile.full_name.slice(0, 2).toUpperCase()}
                </div>
                <div className="text-xs">
                  <span className="font-semibold text-[var(--text-primary)]">{user.profile.full_name}</span>
                </div>
              </div>
            )}

            <button
              type="button"
              onClick={handleLogout}
              className="inline-flex items-center gap-1.5 rounded-xl border border-[var(--border-card)] px-3 py-1.5 text-xs font-medium text-rose-600 transition hover:bg-rose-500/10 dark:text-rose-400"
              title="Logout"
            >
              <LogOut className="h-3.5 w-3.5" />
              <span className="hidden md:inline">Logout</span>
            </button>
          </div>
        </header>

        <main className="mx-auto w-full max-w-7xl flex-1 p-4 sm:p-6">{children}</main>
      </div>
    </div>
  )
}