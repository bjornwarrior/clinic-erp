import { ChevronLeft, ChevronRight, X } from 'lucide-react'
import { useId, type ReactNode } from 'react'
import { Button } from '../catalog/ui'

export function Modal({
  title,
  description,
  badge,
  onClose,
  children,
  footer,
  width = 'max-w-3xl',
}: {
  title: string
  description?: string
  badge?: ReactNode
  onClose: () => void
  children: ReactNode
  footer?: ReactNode
  width?: string
}) {
  const titleId = useId()
  return (
    <div className="fixed inset-0 z-50 flex items-start justify-center overflow-y-auto bg-slate-950/60 p-4 backdrop-blur-xs">
      <div
        role="dialog"
        aria-modal="true"
        aria-labelledby={titleId}
        className={`mt-6 flex max-h-[90vh] w-full ${width} flex-col overflow-hidden rounded-2xl border border-[var(--border-card)] bg-[var(--bg-surface)] shadow-2xl`}
      >
        <div className="flex shrink-0 items-start justify-between gap-4 border-b border-[var(--border-card)] bg-[var(--bg-surface)] px-5 py-4">
          <div className="min-w-0">
            <div className="flex flex-wrap items-center gap-2">
              <h2 id={titleId} className="text-base font-bold text-[var(--text-primary)]">
                {title}
              </h2>
              {badge}
            </div>
            {description && <p className="mt-1 text-xs text-[var(--text-secondary)]">{description}</p>}
          </div>
          <button
            type="button"
            onClick={onClose}
            className="rounded-lg p-1 text-[var(--text-secondary)] hover:bg-[var(--bg-muted)]"
            aria-label="Tutup dialog"
          >
            <X className="h-4 w-4" />
          </button>
        </div>
        <div className="min-h-0 flex-1 overflow-y-auto px-5 py-4">{children}</div>
        {footer && (
          <div className="flex shrink-0 flex-wrap justify-end gap-2 border-t border-[var(--border-card)] bg-[var(--bg-surface)] px-5 py-3">
            {footer}
          </div>
        )}
      </div>
    </div>
  )
}

/**
 * Rangkaian metadata ringkas bergaya definition list: label kecil muted di atas,
 * nilai tebal di bawah, dipisahkan garis atas-bawah tanpa kotak per item.
 */
export function MetaList({ children, className = '' }: { children: ReactNode; className?: string }) {
  return (
    <dl
      className={`grid grid-cols-2 gap-x-6 gap-y-2.5 border-y border-[var(--border-card)] py-3 sm:grid-cols-4 ${className}`}
    >
      {children}
    </dl>
  )
}

export function MetaItem({ label, value }: { label: string; value: ReactNode }) {
  return (
    <div className="min-w-0">
      <dt className="text-[10px] font-bold uppercase tracking-wider text-[var(--text-secondary)]">{label}</dt>
      <dd className="mt-0.5 break-words text-xs font-semibold text-[var(--text-primary)]">{value}</dd>
    </div>
  )
}

export function Pagination({
  page,
  totalPages,
  totalItems,
  onChange,
}: {
  page: number
  totalPages: number
  totalItems: number
  onChange: (page: number) => void
}) {
  if (totalItems === 0) return null
  return (
    <div className="flex flex-col gap-2 border-t border-[var(--border-card)] px-4 py-3 text-xs text-[var(--text-secondary)] sm:flex-row sm:items-center sm:justify-between">
      <span>
        Menampilkan halaman <strong className="text-[var(--text-primary)]">{page}</strong> dari{' '}
        <strong className="text-[var(--text-primary)]">{Math.max(1, totalPages)}</strong> · {totalItems} dokumen
      </span>
      <div className="flex items-center gap-2">
        <Button variant="secondary" disabled={page <= 1} onClick={() => onChange(page - 1)}>
          <ChevronLeft className="h-4 w-4" />
          Sebelumnya
        </Button>
        <Button variant="secondary" disabled={page >= totalPages} onClick={() => onChange(page + 1)}>
          Berikutnya
          <ChevronRight className="h-4 w-4" />
        </Button>
      </div>
    </div>
  )
}
