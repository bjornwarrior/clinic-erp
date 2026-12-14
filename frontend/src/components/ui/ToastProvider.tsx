import { AlertTriangle, CheckCircle2, Info, X, XCircle } from 'lucide-react'
import {
  createContext,
  useCallback,
  useContext,
  useEffect,
  useMemo,
  useRef,
  useState,
  type ReactNode,
} from 'react'

export type ToastTone = 'success' | 'error' | 'warning' | 'info'

export const TOAST_AUTO_DISMISS_MS = 2500

interface ToastItem {
  id: number
  tone: ToastTone
  message: string
}

interface ToastContextValue {
  showToast: (tone: ToastTone, message: string) => void
  success: (message: string) => void
  error: (message: string) => void
  warning: (message: string) => void
  info: (message: string) => void
}

const ToastContext = createContext<ToastContextValue | null>(null)

let toastSeq = 1

const toneStyles: Record<ToastTone, { border: string; icon: string; Icon: typeof CheckCircle2 }> = {
  success: { border: 'border-l-emerald-500', icon: 'text-emerald-600', Icon: CheckCircle2 },
  error: { border: 'border-l-rose-500', icon: 'text-rose-600', Icon: XCircle },
  warning: { border: 'border-l-amber-500', icon: 'text-amber-600', Icon: AlertTriangle },
  info: { border: 'border-l-sky-500', icon: 'text-sky-600', Icon: Info },
}

/**
 * Penyedia notifikasi global bergaya Filament: kartu putih solid, garis aksen
 * kiri sesuai jenis pesan, ikon, tombol tutup, dan hilang otomatis 2,5 detik.
 */
export function ToastProvider({ children }: { children: ReactNode }) {
  const [toasts, setToasts] = useState<ToastItem[]>([])
  const timers = useRef<Map<number, number>>(new Map())

  const dismiss = useCallback((id: number) => {
    const timer = timers.current.get(id)
    if (timer !== undefined) {
      window.clearTimeout(timer)
      timers.current.delete(id)
    }
    setToasts((current) => current.filter((toast) => toast.id !== id))
  }, [])

  const showToast = useCallback(
    (tone: ToastTone, message: string) => {
      const trimmed = message.trim()
      if (!trimmed) return
      const id = toastSeq++
      setToasts((current) => [...current, { id, tone, message: trimmed }])
      const timer = window.setTimeout(() => dismiss(id), TOAST_AUTO_DISMISS_MS)
      timers.current.set(id, timer)
    },
    [dismiss],
  )

  useEffect(() => {
    const activeTimers = timers.current
    return () => {
      activeTimers.forEach((timer) => window.clearTimeout(timer))
      activeTimers.clear()
    }
  }, [])

  const value = useMemo<ToastContextValue>(
    () => ({
      showToast,
      success: (message: string) => showToast('success', message),
      error: (message: string) => showToast('error', message),
      warning: (message: string) => showToast('warning', message),
      info: (message: string) => showToast('info', message),
    }),
    [showToast],
  )

  return (
    <ToastContext.Provider value={value}>
      {children}
      <div
        className="pointer-events-none fixed top-5 right-5 z-[100] flex w-[min(92vw,22rem)] flex-col gap-2"
        role="status"
        aria-live="polite"
        data-testid="purchasing-toast-region"
      >
        {toasts.map((toast) => {
          const tone = toneStyles[toast.tone]
          const Icon = tone.Icon
          return (
            <div
              key={toast.id}
              data-testid="purchasing-toast"
              data-tone={toast.tone}
              className={`pointer-events-auto flex items-start gap-2.5 rounded-lg border border-slate-200 border-l-4 bg-white px-4 py-3 shadow-lg ${tone.border}`}
            >
              <Icon className={`mt-0.5 h-4 w-4 shrink-0 ${tone.icon}`} aria-hidden="true" />
              <p className="flex-1 text-xs font-semibold leading-relaxed text-slate-700">{toast.message}</p>
              <button
                type="button"
                onClick={() => dismiss(toast.id)}
                aria-label="Tutup notifikasi"
                className="rounded-md p-0.5 text-slate-400 transition hover:bg-slate-100 hover:text-slate-600"
              >
                <X className="h-3.5 w-3.5" />
              </button>
            </div>
          )
        })}
      </div>
    </ToastContext.Provider>
  )
}

export function useToast(): ToastContextValue {
  const context = useContext(ToastContext)
  if (!context) {
    throw new Error('useToast harus dipakai di dalam ToastProvider')
  }
  return context
}
