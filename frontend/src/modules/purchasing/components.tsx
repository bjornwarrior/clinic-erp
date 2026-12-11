import { ChevronLeft, ChevronRight, X } from 'lucide-react'
import type { ReactNode } from 'react'
import { Button } from '../catalog/ui'

export function Modal({
  title,
  description,
  onClose,
  children,
  footer,
  width = 'max-w-3xl',
}: {
  title: string
  description?: string
  onClose: () => void
  children: ReactNode
  footer?: ReactNode
  width?: string
}) {
  return (
    <div className="fixed inset-0 z-50 flex items-start justify-center overflow-y-auto bg-slate-950/50 p-4 backdrop-blur-sm">
      <div className={`mt-8 w-full ${width} rounded-2xl border border-[var(--border-card)] bg-[var(--bg-surface)] shadow-xl`}>
        <div className="flex items-start justify-between gap-4 border-b border-[var(--border-card)] px-5 py-4">
          <div>
            <h2 className="text-base font-bold text-[var(--text-primary)]">{title}</h2>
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
        <div className="max-h-[72vh] overflow-y-auto px-5 py-4">{children}</div>
        {footer && (
          <div className="flex flex-wrap justify-end gap-2 border-t border-[var(--border-card)] px-5 py-3">{footer}</div>
        )}
      </div>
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
