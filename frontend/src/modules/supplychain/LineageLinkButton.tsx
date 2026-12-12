import { GitBranch } from 'lucide-react'
import { Link } from 'react-router-dom'
import type { LineageDocumentType } from './types'

/**
 * Tautan konsisten menuju halaman Alur Dokumen Terpadu dari detail dokumen
 * transaksi. Membuka graf dua arah dengan dokumen sumber sebagai akar.
 */
export function LineageLinkButton({
  documentType,
  documentId,
  label = 'Lihat Alur Dokumen',
}: {
  documentType: LineageDocumentType
  documentId: string
  label?: string
}) {
  return (
    <Link
      to={`/supply-chain/lineage?type=${documentType}&id=${documentId}`}
      className="inline-flex items-center justify-center gap-1.5 rounded-xl border border-[var(--border-card)] px-3.5 py-2 text-xs font-semibold text-[var(--text-primary)] transition hover:border-[var(--primary)] hover:text-[var(--primary)]"
    >
      <GitBranch className="h-4 w-4" />
      {label}
    </Link>
  )
}
