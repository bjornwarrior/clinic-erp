import {
  AlertTriangle,
  Clock,
  Eye,
  EyeOff,
  Globe,
  Laptop,
  Loader2,
  Lock,
  LogIn,
  Moon,
  ShieldCheck,
  Smartphone,
  Sun,
  User,
  X,
} from 'lucide-react'
import { useEffect, useState, type FormEvent } from 'react'
import { Navigate, useLocation, useNavigate, useSearchParams } from 'react-router-dom'
import {
  APP_NAME,
  extractErrorMessage,
  extractHttpStatus,
  extractSessionLimitPayload,
} from '../../api/client'
import { useAuth } from '../../contexts/auth-context'
import { useTheme } from '../../contexts/theme-context'
import type { ActiveSessionInfo, SessionLimitPayload } from '../../types/iam'

function isMobileDevice(session: ActiveSessionInfo): boolean {
  const fingerprint = `${session.device_info ?? ''} ${session.user_agent ?? ''}`.toLowerCase()
  return /android|iphone|ipad|ipod|mobile|windows phone/.test(fingerprint)
}

function summarizeUserAgent(userAgent?: string | null): string {
  if (!userAgent) return ''

  const lower = userAgent.toLowerCase()
  let browser = ''
  if (lower.includes('edg/')) browser = 'Microsoft Edge'
  else if (lower.includes('opr/') || lower.includes('opera')) browser = 'Opera'
  else if (lower.includes('chrome/') || lower.includes('crios/')) browser = 'Google Chrome'
  else if (lower.includes('firefox/') || lower.includes('fxios/')) browser = 'Mozilla Firefox'
  else if (lower.includes('safari/')) browser = 'Safari'

  let os = ''
  if (lower.includes('android')) os = 'Android'
  else if (/iphone|ipad|ipod/.test(lower)) os = 'iOS'
  else if (lower.includes('windows')) os = 'Windows'
  else if (/mac os|macintosh/.test(lower)) os = 'macOS'
  else if (lower.includes('linux')) os = 'Linux'

  const summary = [browser, os].filter(Boolean).join(' · ')
  if (summary) return summary

  return userAgent.length > 64 ? `${userAgent.slice(0, 61)}...` : userAgent
}

function displaySessionName(session: ActiveSessionInfo): string {
  const deviceInfo = session.device_info?.trim()
  if (deviceInfo && !/^unknown device$/i.test(deviceInfo)) {
    return deviceInfo
  }

  return summarizeUserAgent(session.user_agent) || 'Perangkat Tidak Dikenal'
}

function formatRelativeTime(value: string): string {
  const date = new Date(value)
  if (Number.isNaN(date.getTime())) return 'Waktu tidak tersedia'

  const diffMinutes = Math.floor((Date.now() - date.getTime()) / 60_000)
  if (diffMinutes < 1) return 'Baru saja'
  if (diffMinutes < 60) return `${diffMinutes} menit lalu`

  const diffHours = Math.floor(diffMinutes / 60)
  if (diffHours < 24) return `${diffHours} jam lalu`

  const diffDays = Math.floor(diffHours / 24)
  if (diffDays < 7) return `${diffDays} hari lalu`

  return new Intl.DateTimeFormat('id-ID', {
    dateStyle: 'medium',
    timeStyle: 'short',
  }).format(date)
}

function formatExactTime(value: string): string {
  const date = new Date(value)
  if (Number.isNaN(date.getTime())) return 'Waktu tidak tersedia'

  return new Intl.DateTimeFormat('id-ID', {
    dateStyle: 'full',
    timeStyle: 'short',
  }).format(date)
}

export function LoginPage() {
  const { isAuthenticated, login, logoutReason } = useAuth()
  const { theme, toggleTheme } = useTheme()
  const navigate = useNavigate()
  const location = useLocation()
  const [searchParams] = useSearchParams()

  const [identifier, setIdentifier] = useState('')
  const [password, setPassword] = useState('')
  const [showPassword, setShowPassword] = useState(false)
  const [error, setError] = useState<string | null>(null)
  const [submitting, setSubmitting] = useState(false)
  const [sessionLimit, setSessionLimit] = useState<SessionLimitPayload | null>(null)
  const [takeoverLoading, setTakeoverLoading] = useState(false)
  const [takeoverError, setTakeoverError] = useState<string | null>(null)
  const [bannerDismissed, setBannerDismissed] = useState(false)

  const showRevokedBanner =
    !bannerDismissed &&
    (searchParams.get('reason') === 'session_revoked' || logoutReason === 'session_revoked')
  const showExpiredBanner =
    !bannerDismissed &&
    (searchParams.get('reason') === 'account_expired' || logoutReason === 'account_expired')

  useEffect(() => {
    if (!sessionLimit) return

    const handleKeyDown = (event: KeyboardEvent) => {
      if (event.key === 'Escape' && !takeoverLoading) {
        setSessionLimit(null)
        setTakeoverError(null)
      }
    }

    window.addEventListener('keydown', handleKeyDown)
    return () => window.removeEventListener('keydown', handleKeyDown)
  }, [sessionLimit, takeoverLoading])

  if (isAuthenticated) {
    const redirectTo = (location.state as { from?: { pathname?: string } } | null)?.from?.pathname || '/'
    return <Navigate to={redirectTo} replace />
  }

  const redirectAfterLogin = () => {
    const redirectTo = (location.state as { from?: { pathname?: string } } | null)?.from?.pathname || '/'
    navigate(redirectTo, { replace: true })
  }

  const performLogin = async (forceTakeover: boolean) => {
    await login({
      identifier: identifier.trim(),
      password,
      force_takeover: forceTakeover,
    })
    redirectAfterLogin()
  }

  const applyLoginError = (err: unknown, fromTakeover: boolean) => {
    const limitPayload = extractSessionLimitPayload(err)
    if (limitPayload) {
      setSessionLimit(limitPayload)
      if (fromTakeover) {
        setTakeoverError('Batas sesi masih tercapai. Silakan coba lagi atau tutup dialog ini.')
      }
      return
    }

    const status = extractHttpStatus(err)
    const message = extractErrorMessage(
      err,
      status === 429
        ? 'Terlalu banyak percobaan masuk. Silakan tunggu 1 menit lalu coba lagi.'
        : 'Login gagal. Periksa kembali kredensial Anda.',
    )

    if (fromTakeover) {
      setTakeoverError(message)
    } else {
      setError(message)
    }
  }

  const handleSubmit = async (e: FormEvent) => {
    e.preventDefault()
    setError(null)
    setTakeoverError(null)
    setSubmitting(true)
    try {
      await performLogin(false)
    } catch (err) {
      applyLoginError(err, false)
    } finally {
      setSubmitting(false)
    }
  }

  const closeSessionModal = () => {
    if (takeoverLoading) return
    setSessionLimit(null)
    setTakeoverError(null)
  }

  const handleTakeover = async () => {
    setError(null)
    setTakeoverError(null)
    setTakeoverLoading(true)
    try {
      await performLogin(true)
    } catch (err) {
      applyLoginError(err, true)
    } finally {
      setTakeoverLoading(false)
    }
  }

  return (
    <div className="relative flex min-h-screen flex-col items-center justify-center bg-[var(--bg-app)] px-4 py-12 transition-colors">
      <button
        type="button"
        onClick={toggleTheme}
        title={theme === 'dark' ? 'Beralih ke Light Mode' : 'Beralih ke Dark Mode'}
        className="absolute right-6 top-6 inline-flex items-center gap-2 rounded-xl border border-[var(--border-card)] bg-[var(--bg-surface)] px-3.5 py-2 text-xs font-medium text-[var(--text-secondary)] shadow-sm transition hover:border-[var(--primary)] hover:text-[var(--text-primary)]"
      >
        {theme === 'dark' ? <Sun className="h-4 w-4 text-sky-400" /> : <Moon className="h-4 w-4 text-sky-600" />}
        <span>{theme === 'dark' ? 'Biru Hitam' : 'Biru Muda'}</span>
      </button>

      <div className="w-full max-w-md rounded-2xl border border-[var(--border-subtle)] bg-[var(--bg-surface)] p-8 shadow-xl shadow-sky-950/5 dark:shadow-black/40">
        <div className="mb-8 flex flex-col items-center text-center">
          <div className="mb-4 flex h-14 w-14 items-center justify-center rounded-2xl bg-[var(--primary-soft-bg)] text-[var(--primary-soft-text)]">
            <ShieldCheck className="h-7 w-7" />
          </div>
          <h1 className="text-2xl font-bold tracking-tight text-[var(--text-primary)]">{APP_NAME}</h1>
          <p className="mt-1.5 text-sm text-[var(--text-secondary)]">
            Masuk ke portal manajemen klinik &amp; kontrol akses terpadu
          </p>
        </div>

        {showRevokedBanner && (
          <div
            role="status"
            className="mb-5 flex items-start gap-3 rounded-xl border border-amber-400/40 bg-amber-400/10 px-4 py-3 text-sm text-amber-800 dark:border-amber-400/30 dark:text-amber-200"
          >
            <AlertTriangle className="mt-0.5 h-4 w-4 shrink-0" />
            <p className="flex-1 leading-relaxed">
              <span className="font-semibold">Sesi Berakhir:</span> Sesi Anda pada perangkat ini telah diakhiri
              karena akun digunakan untuk masuk di perangkat lain atau diputus oleh administrator.
            </p>
            <button
              type="button"
              onClick={() => setBannerDismissed(true)}
              className="shrink-0 rounded-md p-0.5 transition hover:bg-amber-500/15"
              aria-label="Tutup notifikasi sesi berakhir"
            >
              <X className="h-4 w-4" />
            </button>
          </div>
        )}

        {showExpiredBanner && (
          <div
            role="alert"
            data-testid="account-expired-banner"
            className="mb-5 flex items-start gap-3 rounded-xl border border-rose-400/40 bg-rose-400/10 px-4 py-3 text-sm text-rose-700 dark:border-rose-400/30 dark:text-rose-200"
          >
            <Clock className="mt-0.5 h-4 w-4 shrink-0" />
            <p className="flex-1 leading-relaxed">
              <span className="font-semibold">Masa Berlaku Akun Berakhir:</span> Masa berlaku akun ini telah berakhir. Silakan hubungi administrator.
            </p>
            <button
              type="button"
              onClick={() => setBannerDismissed(true)}
              className="shrink-0 rounded-md p-0.5 transition hover:bg-rose-500/15"
              aria-label="Tutup notifikasi masa berlaku akun"
            >
              <X className="h-4 w-4" />
            </button>
          </div>
        )}

        {error && (
          <div
            role="alert"
            className="mb-5 flex items-start gap-2 rounded-xl border border-rose-500/30 bg-rose-500/10 px-4 py-3 text-sm text-rose-600 dark:text-rose-400"
          >
            <AlertTriangle className="mt-0.5 h-4 w-4 shrink-0" />
            <span>{error}</span>
          </div>
        )}

        <form onSubmit={handleSubmit} className="space-y-5">
          <div>
            <label htmlFor="identifier" className="mb-1.5 block text-xs font-semibold uppercase tracking-wider text-[var(--text-secondary)]">
              Username atau Email
            </label>
            <div className="relative">
              <User className="pointer-events-none absolute left-3.5 top-1/2 h-4 w-4 -translate-y-1/2 text-[var(--text-secondary)]" />
              <input
                id="identifier"
                type="text"
                autoComplete="username"
                required
                value={identifier}
                onChange={(e) => setIdentifier(e.target.value)}
                placeholder="superadmin atau email@klinik.id"
                className="w-full rounded-xl border border-[var(--border-card)] bg-[var(--bg-app-alt)] py-2.5 pl-10 pr-4 text-sm text-[var(--text-primary)] placeholder:text-[var(--text-secondary)]/60 focus:border-[var(--primary)] focus:outline-none focus:ring-2 focus:ring-[var(--primary)]/20"
              />
            </div>
          </div>

          <div>
            <label htmlFor="password" className="mb-1.5 block text-xs font-semibold uppercase tracking-wider text-[var(--text-secondary)]">
              Password
            </label>
            <div className="relative">
              <Lock className="pointer-events-none absolute left-3.5 top-1/2 h-4 w-4 -translate-y-1/2 text-[var(--text-secondary)]" />
              <input
                id="password"
                type={showPassword ? 'text' : 'password'}
                autoComplete="current-password"
                required
                value={password}
                onChange={(e) => setPassword(e.target.value)}
                placeholder="••••••••"
                className="w-full rounded-xl border border-[var(--border-card)] bg-[var(--bg-app-alt)] py-2.5 pl-10 pr-10 text-sm text-[var(--text-primary)] placeholder:text-[var(--text-secondary)]/60 focus:border-[var(--primary)] focus:outline-none focus:ring-2 focus:ring-[var(--primary)]/20"
              />
              <button
                type="button"
                onClick={() => setShowPassword((prev) => !prev)}
                className="absolute right-3 top-1/2 -translate-y-1/2 text-[var(--text-secondary)] hover:text-[var(--text-primary)]"
                aria-label={showPassword ? 'Sembunyikan password' : 'Tampilkan password'}
              >
                {showPassword ? <EyeOff className="h-4 w-4" /> : <Eye className="h-4 w-4" />}
              </button>
            </div>
          </div>

          <button
            type="submit"
            disabled={submitting}
            className="flex w-full items-center justify-center gap-2 rounded-xl bg-[var(--primary)] px-4 py-2.5 text-sm font-semibold text-white shadow-sm transition hover:bg-[var(--primary-hover)] disabled:cursor-not-allowed disabled:opacity-60"
          >
            {submitting ? (
              <>
                <span className="h-4 w-4 animate-spin rounded-full border-2 border-white border-t-transparent" />
                <span>Memverifikasi Sesi...</span>
              </>
            ) : (
              <span>Masuk ke Sistem</span>
            )}
          </button>
        </form>

        <div className="mt-6 border-t border-[var(--border-card)] pt-4 text-center text-xs text-[var(--text-secondary)]">
          Dilindungi Dual-Token JWT &amp; Refresh Token Rotation
        </div>
      </div>

      {sessionLimit && (
        <div
          className="fixed inset-0 z-50 flex items-end justify-center bg-slate-950/60 p-0 backdrop-blur-sm sm:items-center sm:p-4"
          onClick={(event) => {
            if (event.target === event.currentTarget) closeSessionModal()
          }}
        >
          <div
            role="dialog"
            aria-modal="true"
            aria-labelledby="session-limit-title"
            aria-describedby="session-limit-description"
            className="max-h-[92vh] w-full max-w-lg overflow-y-auto rounded-t-2xl border border-[var(--border-card)] bg-[var(--bg-surface)] p-5 shadow-2xl shadow-black/30 sm:rounded-2xl sm:p-6"
          >
            <div className="flex items-start gap-3">
              <div className="flex h-11 w-11 shrink-0 items-center justify-center rounded-xl bg-amber-500/15 text-amber-600 dark:text-amber-400">
                <AlertTriangle className="h-5 w-5" />
              </div>
              <div className="min-w-0 flex-1">
                <h2 id="session-limit-title" className="text-lg font-bold tracking-tight text-[var(--text-primary)]">
                  Batas Perangkat Aktif Tercapai
                </h2>
                <p
                  id="session-limit-description"
                  className="mt-1 text-sm leading-relaxed text-[var(--text-secondary)]"
                >
                  Akun Anda hanya mengizinkan maksimal{' '}
                  <span className="font-semibold text-[var(--text-primary)]">
                    {sessionLimit.max_active_sessions}
                  </span>{' '}
                  perangkat aktif secara bersamaan. Sesi berikut sedang aktif:
                </p>
              </div>
              <button
                type="button"
                onClick={closeSessionModal}
                disabled={takeoverLoading}
                className="shrink-0 rounded-lg p-1 text-[var(--text-secondary)] transition hover:bg-[var(--bg-muted)] hover:text-[var(--text-primary)] disabled:cursor-not-allowed disabled:opacity-50"
                aria-label="Tutup dialog batas perangkat"
              >
                <X className="h-4 w-4" />
              </button>
            </div>

            <div className="mt-4 max-h-64 space-y-2 overflow-y-auto pr-1">
              {sessionLimit.active_sessions.length === 0 ? (
                <div className="rounded-xl border border-dashed border-[var(--border-card)] bg-[var(--bg-app-alt)] px-4 py-5 text-center text-xs text-[var(--text-secondary)]">
                  Tidak ada detail perangkat yang dapat ditampilkan.
                </div>
              ) : (
                sessionLimit.active_sessions.map((session) => (
                  <div
                    key={session.id}
                    className="flex items-start gap-3 rounded-xl border border-[var(--border-card)] bg-[var(--bg-app-alt)] px-3.5 py-3"
                  >
                    <div className="flex h-9 w-9 shrink-0 items-center justify-center rounded-lg bg-[var(--primary-soft-bg)] text-[var(--primary-soft-text)]">
                      {isMobileDevice(session) ? (
                        <Smartphone className="h-4 w-4" />
                      ) : (
                        <Laptop className="h-4 w-4" />
                      )}
                    </div>
                    <div className="min-w-0 flex-1">
                      <p className="truncate text-sm font-semibold text-[var(--text-primary)]">
                        {displaySessionName(session)}
                      </p>
                      <div className="mt-1 flex flex-wrap items-center gap-x-3 gap-y-1 text-xs text-[var(--text-secondary)]">
                        <span className="inline-flex items-center gap-1">
                          <Globe className="h-3.5 w-3.5" />
                          {session.ip_address || 'IP tidak tersedia'}
                        </span>
                        <span
                          className="inline-flex items-center gap-1"
                          title={formatExactTime(session.last_used_at)}
                        >
                          <Clock className="h-3.5 w-3.5" />
                          {formatRelativeTime(session.last_used_at)}
                        </span>
                      </div>
                    </div>
                  </div>
                ))
              )}
            </div>

            {takeoverError && (
              <div
                role="alert"
                className="mt-4 flex items-start gap-2 rounded-xl border border-rose-500/30 bg-rose-500/10 px-3.5 py-2.5 text-xs text-rose-600 dark:text-rose-400"
              >
                <AlertTriangle className="mt-0.5 h-3.5 w-3.5 shrink-0" />
                <span>{takeoverError}</span>
              </div>
            )}

            <div className="mt-5 flex flex-col-reverse gap-2.5 sm:flex-row sm:justify-end">
              <button
                type="button"
                onClick={closeSessionModal}
                disabled={takeoverLoading}
                className="inline-flex items-center justify-center rounded-xl border border-[var(--border-card)] bg-[var(--bg-app-alt)] px-4 py-2.5 text-sm font-semibold text-[var(--text-primary)] transition hover:bg-[var(--bg-muted)] disabled:cursor-not-allowed disabled:opacity-50"
              >
                Batal
              </button>
              <button
                type="button"
                onClick={handleTakeover}
                disabled={takeoverLoading}
                className="inline-flex items-center justify-center gap-2 rounded-xl bg-[var(--primary)] px-4 py-2.5 text-sm font-semibold text-white shadow-sm transition hover:bg-[var(--primary-hover)] disabled:cursor-not-allowed disabled:opacity-60"
              >
                {takeoverLoading ? (
                  <>
                    <Loader2 className="h-4 w-4 animate-spin" />
                    <span>Memutuskan sesi lama...</span>
                  </>
                ) : (
                  <>
                    <LogIn className="h-4 w-4" />
                    <span>Putuskan Sesi Lama &amp; Masuk</span>
                  </>
                )}
              </button>
            </div>

            <p className="mt-3 text-center text-[11px] leading-relaxed text-[var(--text-secondary)]">
              Sesi terlama akan diputus otomatis agar perangkat ini dapat masuk.
            </p>
          </div>
        </div>
      )}
    </div>
  )
}
