import { AlertTriangle, Loader2, ShieldCheck, X } from 'lucide-react'
import { useState, type ReactNode } from 'react'
import { Button, Field, TextArea } from '../../catalog/ui'

export type ConfirmActionTone = 'primary' | 'danger' | 'warning'

interface ConfirmActionModalProps {
  title: string
  /** Penjelasan dampak aksi dalam Bahasa Indonesia yang jelas. */
  description: string
  confirmLabel: string
  cancelLabel?: string
  tone?: ConfirmActionTone
  /** Tampilkan input alasan/catatan. */
  withReason?: boolean
  reasonRequired?: boolean
  reasonLabel?: string
  reasonPlaceholder?: string
  loading?: boolean
  icon?: ReactNode
  onCancel: () => void
  onConfirm: (reason: string) => void
}

const TONE_BUTTON: Record<ConfirmActionTone, string> = {
  primary: 'bg-[var(--primary)] text-white hover:bg-[var(--primary-hover)]',
  danger: 'bg-rose-600 text-white hover:bg-rose-700',
  warning: 'bg-amber-500 text-white hover:bg-amber-600',
}

const TONE_ICON: Record<ConfirmActionTone, string> = {
  primary: 'bg-[var(--primary-soft-bg)] text-[var(--primary-soft-text)]',
  danger: 'bg-rose-500/10 text-rose-600 dark:text-rose-400',
  warning: 'bg-amber-500/10 text-amber-600 dark:text-amber-400',
}

/**
 * Modal konfirmasi reusable untuk seluruh aksi krusial modul pengadaan.
 * Tampilan sengaja datar tanpa kotak-kotak berlebih: ikon, judul, penjelasan
 * dampak, input alasan opsional/wajib, lalu pasangan tombol Batal/Konfirmasi.
 */
export function ConfirmActionModal({
  title,
  description,
  confirmLabel,
  cancelLabel = 'Batal',
  tone = 'primary',
  withReason = false,
  reasonRequired = false,
  reasonLabel = 'Alasan / Catatan',
  reasonPlaceholder = 'Tuliskan alasan atau catatan tindakan ini...',
  loading = false,
  icon,
  onCancel,
  onConfirm,
}: ConfirmActionModalProps) {
  const [reason, setReason] = useState('')
  const blocked = reasonRequired && reason.trim() === ''

  return (
    <div
      className="fixed inset-0 z-[90] flex items-center justify-center bg-slate-950/60 p-4 backdrop-blur-xs"
      role="dialog"
      aria-modal="true"
      aria-label={title}
    >
      <div className="w-full max-w-lg overflow-hidden rounded-2xl border border-[var(--border-card)] bg-[var(--bg-surface)] shadow-2xl">
        <div className="flex items-start gap-3 px-5 pt-5">
          <span className={`flex h-10 w-10 shrink-0 items-center justify-center rounded-xl ${TONE_ICON[tone]}`}>
            {icon ?? (tone === 'danger' ? <AlertTriangle className="h-5 w-5" /> : <ShieldCheck className="h-5 w-5" />)}
          </span>
          <div className="min-w-0 flex-1">
            <h2 className="text-base font-bold text-[var(--text-primary)]">{title}</h2>
            <p className="mt-1 text-xs leading-relaxed text-[var(--text-secondary)]">{description}</p>
          </div>
          <button
            type="button"
            onClick={onCancel}
            aria-label="Tutup konfirmasi"
            className="rounded-lg p-1 text-[var(--text-secondary)] hover:bg-[var(--bg-muted)]"
          >
            <X className="h-4 w-4" />
          </button>
        </div>

        {withReason && (
          <div className="px-5 pt-4">
            <Field label={reasonLabel} required={reasonRequired}>
              <TextArea
                rows={3}
                value={reason}
                onChange={(event) => setReason(event.target.value)}
                placeholder={reasonPlaceholder}
                aria-label={reasonLabel}
                autoFocus
              />
            </Field>
          </div>
        )}

        <div className="flex flex-wrap justify-end gap-2 px-5 py-4">
          <Button variant="secondary" onClick={onCancel} disabled={loading}>
            {cancelLabel}
          </Button>
          <button
            type="button"
            onClick={() => onConfirm(reason.trim())}
            disabled={loading || blocked}
            className={`inline-flex items-center justify-center gap-1.5 rounded-xl px-3.5 py-2 text-xs font-semibold transition disabled:cursor-not-allowed disabled:opacity-50 ${TONE_BUTTON[tone]}`}
          >
            {loading && <Loader2 className="h-3.5 w-3.5 animate-spin" />}
            {loading ? 'Memproses...' : confirmLabel}
          </button>
        </div>
      </div>
    </div>
  )
}
