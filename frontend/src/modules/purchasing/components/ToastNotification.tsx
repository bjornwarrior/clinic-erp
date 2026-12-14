import type { ReactNode } from 'react'
import { TOAST_AUTO_DISMISS_MS, useToast } from '../../../components/ui/ToastProvider'

/**
 * Kompatibilitas modul pengadaan: notifikasi kini dikelola penyedia global di
 * App sehingga tetap tampil meskipun halaman berpindah.
 */
export type PurchasingToastTone = 'success' | 'error'

export const TOAST_AUTO_DISMISS_MS_COMPAT = TOAST_AUTO_DISMISS_MS

interface PurchasingToastContextValue {
  showToast: (tone: PurchasingToastTone, message: string) => void
  success: (message: string) => void
  error: (message: string) => void
}

export function PurchasingToastProvider({ children }: { children: ReactNode }) {
  return <>{children}</>
}

export function usePurchasingToast(): PurchasingToastContextValue {
  const toast = useToast()
  return {
    showToast: (tone, message) => toast.showToast(tone, message),
    success: toast.success,
    error: toast.error,
  }
}

export { TOAST_AUTO_DISMISS_MS }
