import { CheckCircle2, X, XCircle } from 'lucide-react'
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

export type PurchasingToastTone = 'success' | 'error'

export const TOAST_AUTO_DISMISS_MS = 2500

interface ToastItem {
  id: number
  tone: PurchasingToastTone
  message: string
}

interface PurchasingToastContextValue {
  showToast: (tone: PurchasingToastTone, message: string) => void
  success: (message: string) => void
  error: (message: string) => void
}

const PurchasingToastContext = createContext<PurchasingToastContextValue | null>(null)

let toastSeq = 1

/**
 * Provider notifikasi pengadaan. Seluruh toast mengambang di kanan atas dan
 * menutup otomatis setelah 2,5 detik, baik berhasil maupun gagal.
 */
export function PurchasingToastProvider({ children }: { children: ReactNode }) {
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
    (tone: PurchasingToastTone, message: string) => {
      const id = toastSeq++
      setToasts((current) => [...current, { id, tone, message }])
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

  const value = useMemo<PurchasingToastContextValue>(
    () => ({
      showToast,
      success: (message: string) => showToast('success', message),
      error: (message: string) => showToast('error', message),
    }),
    [showToast],
  )

  return (
    <PurchasingToastContext.Provider value={value}>
      {children}
      <div
        className="pointer-events-none fixed top-5 right-5 z-[100] flex w-[min(92vw,22rem)] flex-col gap-2"
        role="status"
        aria-live="polite"
        data-testid="purchasing-toast-region"
      >
        {toasts.map((toast) => {
          const success = toast.tone === 'success'
          const Icon = success ? CheckCircle2 : XCircle
          return (
            <div
              key={toast.id}
              data-testid="purchasing-toast"
              data-tone={toast.tone}
              className={`pointer-events-auto flex items-start gap-2.5 rounded-xl border px-4 py-3 shadow-sm ${
                success
                  ? 'border-emerald-500/30 bg-emerald-500/10 text-emerald-700 dark:text-emerald-300'
                  : 'border-rose-500/30 bg-rose-500/10 text-rose-700 dark:text-rose-300'
              } bg-[var(--bg-surface)]`}
            >
              <Icon className="mt-0.5 h-4 w-4 shrink-0" aria-hidden="true" />
              <p className="flex-1 text-xs font-semibold leading-relaxed">{toast.message}</p>
              <button
                type="button"
                onClick={() => dismiss(toast.id)}
                aria-label="Tutup notifikasi"
                className="rounded-md p-0.5 text-[var(--text-secondary)] hover:bg-[var(--bg-muted)]"
              >
                <X className="h-3.5 w-3.5" />
              </button>
            </div>
          )
        })}
      </div>
    </PurchasingToastContext.Provider>
  )
}

export function usePurchasingToast(): PurchasingToastContextValue {
  const context = useContext(PurchasingToastContext)
  if (!context) {
    throw new Error('usePurchasingToast harus dipakai di dalam PurchasingToastProvider')
  }
  return context
}
