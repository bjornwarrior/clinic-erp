import {
  Building2,
  ChevronLeft,
  ChevronRight,
  KeyRound,
  LayoutDashboard,
  LogOut,
  Menu,
  Moon,
  Package,
  Shield,
  Sparkles,
  Sun,
  UserCheck,
  Users,
  Wallet,
  X,
} from 'lucide-react'
import { useState, type ReactNode } from 'react'
import { Link, NavLink, useNavigate } from 'react-router-dom'
import { APP_NAME } from '../api/client'
import { PermissionGuard } from '../components/PermissionGuard'
import { useAuth } from '../contexts/auth-context'
import { useTheme } from '../contexts/theme-context'

export function DashboardLayout({ children }: { children: ReactNode }) {
  const { user, activeOutletId, setActiveOutletId, logout } = useAuth()
  const { theme, toggleTheme } = useTheme()
  const navigate = useNavigate()

  const [collapsed, setCollapsed] = useState(false)
  const [mobileOpen, setMobileOpen] = useState(false)

  const handleLogout = async () => {
    await logout()
    navigate('/login', { replace: true })
  }

  const navItemClass = ({ isActive }: { isActive: boolean }) =>
    `flex items-center gap-3 rounded-xl px-3 py-2.5 text-sm font-medium transition-colors ${
      isActive
        ? 'bg-[var(--primary-soft-bg)] text-[var(--primary-soft-text)]'
        : 'text-[var(--text-secondary)] hover:bg-[var(--bg-muted)] hover:text-[var(--text-primary)]'
    }`

  const sidebarContent = (
    <div className="flex h-full flex-col">
      <div className="flex h-16 items-center justify-between border-b border-[var(--border-subtle)] px-4">
        <Link to="/" className="flex items-center gap-2.5 overflow-hidden">
          <div className="flex h-9 w-9 shrink-0 items-center justify-center rounded-xl bg-[var(--primary)] text-white shadow-sm">
            <Shield className="h-5 w-5" />
          </div>
          {!collapsed && (
            <div className="min-w-0">
              <div className="truncate text-sm font-bold text-[var(--text-primary)]">{APP_NAME}</div>
              <div className="truncate text-[11px] text-[var(--text-secondary)]">Enterprise Shield IAM</div>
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

      <nav className="flex-1 space-y-6 overflow-y-auto px-3 py-5">
        <div>
          {!collapsed && (
            <div className="mb-2 px-3 text-[11px] font-semibold uppercase tracking-wider text-[var(--text-secondary)]">
              Overview
            </div>
          )}
          <NavLink to="/" end className={navItemClass} onClick={() => setMobileOpen(false)}>
            <LayoutDashboard className="h-4 w-4 shrink-0" />
            {!collapsed && <span>Dashboard</span>}
          </NavLink>
        </div>

        <PermissionGuard anyOf={['iam:role:read', 'iam:user:read']}>
          <div>
            {!collapsed && (
              <div className="mb-2 px-3 text-[11px] font-semibold uppercase tracking-wider text-[var(--text-secondary)]">
                Access Control
              </div>
            )}
            <div className="space-y-1">
              <PermissionGuard permission="iam:role:read">
                <NavLink to="/iam/roles" className={navItemClass} onClick={() => setMobileOpen(false)}>
                  <KeyRound className="h-4 w-4 shrink-0" />
                  {!collapsed && <span>Roles & Permissions</span>}
                </NavLink>
              </PermissionGuard>
              <PermissionGuard permission="iam:user:read">
                <NavLink to="/iam/users" className={navItemClass} onClick={() => setMobileOpen(false)}>
                  <Users className="h-4 w-4 shrink-0" />
                  {!collapsed && <span>Users</span>}
                </NavLink>
              </PermissionGuard>
            </div>
          </div>
        </PermissionGuard>

        <div>
          {!collapsed && (
            <div className="mb-2 px-3 text-[11px] font-semibold uppercase tracking-wider text-[var(--text-secondary)]">
              Operasional Klinik
            </div>
          )}
          <div className="space-y-1">
            {[
              { label: 'Cabang & Ruangan', icon: Building2 },
              { label: 'Pasien & CRM', icon: UserCheck },
              { label: 'Katalog Produk', icon: Package },
              { label: 'Tindakan Medis', icon: Sparkles },
              { label: 'Akuntansi (COA)', icon: Wallet },
            ].map((item) => {
              const Icon = item.icon
              return (
                <div
                  key={item.label}
                  className="flex cursor-not-allowed items-center justify-between rounded-xl px-3 py-2 text-sm text-[var(--text-secondary)]/60"
                  title="Modul Sprint berikutnya"
                >
                  <div className="flex items-center gap-3 overflow-hidden">
                    <Icon className="h-4 w-4 shrink-0" />
                    {!collapsed && <span className="truncate">{item.label}</span>}
                  </div>
                  {!collapsed && (
                    <span className="rounded-md bg-[var(--bg-muted)] px-1.5 py-0.5 text-[10px] font-medium">
                      Soon
                    </span>
                  )}
                </div>
              )
            })}
          </div>
        </div>
      </nav>

      <div className="border-t border-[var(--border-subtle)] p-3">
        {!collapsed && user && (
          <div className="mb-2 rounded-xl bg-[var(--bg-muted)] px-3 py-2.5">
            <div className="truncate text-xs font-semibold text-[var(--text-primary)]">{user.profile.full_name}</div>
            <div className="truncate text-[11px] text-[var(--text-secondary)]">
              @{user.profile.username} &bull; Scope: <span className="font-semibold text-[var(--primary-soft-text)]">{user.effective_scope}</span>
            </div>
          </div>
        )}
        <button
          type="button"
          onClick={handleLogout}
          className="flex w-full items-center justify-center gap-2 rounded-xl border border-[var(--border-card)] px-3 py-2 text-xs font-semibold text-rose-600 transition hover:bg-rose-500/10 dark:text-rose-400"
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
        className={`hidden shrink-0 border-r border-[var(--border-subtle)] bg-[var(--bg-surface)] transition-all duration-200 lg:block ${
          collapsed ? 'w-20' : 'w-64'
        }`}
      >
        {sidebarContent}
      </aside>

      {/* Mobile Sidebar Overlay */}
      {mobileOpen && (
        <div className="fixed inset-0 z-50 flex lg:hidden">
          <div className="fixed inset-0 bg-slate-950/60 backdrop-blur-xs" onClick={() => setMobileOpen(false)} />
          <aside className="relative z-10 w-72 border-r border-[var(--border-subtle)] bg-[var(--bg-surface)]">
            {sidebarContent}
          </aside>
        </div>
      )}

      {/* Main Content Area */}
      <div className="flex min-w-0 flex-1 flex-col">
        <header className="sticky top-0 z-30 flex h-16 items-center justify-between gap-4 border-b border-[var(--border-subtle)] bg-[var(--bg-surface)]/95 px-4 backdrop-blur-sm sm:px-6">
          <div className="flex items-center gap-3">
            <button
              type="button"
              onClick={() => setMobileOpen(true)}
              className="rounded-lg p-2 text-[var(--text-secondary)] hover:bg-[var(--bg-muted)] lg:hidden"
              aria-label="Buka menu navigasi"
            >
              <Menu className="h-5 w-5" />
            </button>

            {/* Outlet Context Switcher */}
            {user && (
              <div className="flex items-center gap-2">
                <Building2 className="hidden h-4 w-4 text-[var(--primary)] sm:block" />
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
                  className="max-w-[230px] rounded-xl border border-[var(--border-card)] bg-[var(--bg-app-alt)] px-3 py-1.5 text-xs font-medium text-[var(--text-primary)] focus:border-[var(--primary)] focus:outline-none sm:max-w-xs"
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

          <div className="flex items-center gap-2.5">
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
