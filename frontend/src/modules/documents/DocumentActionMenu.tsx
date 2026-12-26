import { ChevronDown, Copy, Download, Eye, FileText, Loader2, Printer } from 'lucide-react'
import { useEffect, useRef, useState } from 'react'
import { useToast } from '../../components/ui/ToastProvider'
import { Button } from '../catalog/ui'
import {
  documentsApi,
  extractPdfErrorMessage,
  triggerBlobDownload,
} from './api'
import { DocumentPreviewModal } from './DocumentPreviewModal'

type PreviewAction = 'preview' | 'print' | 'copy'

const PDF_WATERMARK_HINT =
  'PDF resmi otomatis memuat watermark SALINAN untuk salinan/unduhan ulang, DIBATALKAN untuk dokumen yang dibatalkan, dan DIGANTIKAN untuk versi yang telah digantikan.'

interface DocumentActionMenuProps {
  docType: string
  sourceRef: string
  documentNumber?: string
  label?: string
  variant?: 'primary' | 'secondary' | 'ghost'
  menuPosition?: 'top' | 'bottom'
  disabled?: boolean
}

/**
 * Menu aksi dokumen digital reusable: Pratinjau, Cetak / Simpan PDF, dan
 * Salin Teks. Dipasang pada modal detail transaksi Sprint 3.
 */
export function DocumentActionMenu({
  docType,
  sourceRef,
  documentNumber,
  label = 'Dokumen',
  variant = 'secondary',
  menuPosition = 'top',
  disabled = false,
}: DocumentActionMenuProps) {
  const [open, setOpen] = useState(false)
  const [previewAction, setPreviewAction] = useState<PreviewAction | null>(null)
  const [downloadingPdf, setDownloadingPdf] = useState(false)
  const toast = useToast()
  const containerRef = useRef<HTMLDivElement>(null)

  useEffect(() => {
    if (!open) return
    const handlePointerDown = (event: MouseEvent) => {
      if (containerRef.current && !containerRef.current.contains(event.target as Node)) {
        setOpen(false)
      }
    }
    const handleKeyDown = (event: KeyboardEvent) => {
      if (event.key === 'Escape') setOpen(false)
    }
    document.addEventListener('mousedown', handlePointerDown)
    document.addEventListener('keydown', handleKeyDown)
    return () => {
      document.removeEventListener('mousedown', handlePointerDown)
      document.removeEventListener('keydown', handleKeyDown)
    }
  }, [open])

  const selectAction = (action: PreviewAction) => {
    setOpen(false)
    setPreviewAction(action)
  }

  const handleDownloadPdf = async () => {
    if (downloadingPdf || !docType || !sourceRef) return
    setDownloadingPdf(true)
    try {
      const { blob, filename } = await documentsApi.downloadPdf(docType, sourceRef)
      triggerBlobDownload(blob, filename)
      setOpen(false)
      toast.success('PDF dokumen berhasil diunduh.')
    } catch (err) {
      const message = await extractPdfErrorMessage(err, 'Gagal mengunduh PDF dokumen.')
      toast.error(message)
    } finally {
      setDownloadingPdf(false)
    }
  }

  const positionClass =
    menuPosition === 'bottom' ? 'top-full mt-2 right-0' : 'bottom-full mb-2 right-0'

  return (
    <div ref={containerRef} className="relative inline-block text-left">
      <Button
        variant={variant}
        disabled={disabled || !sourceRef || downloadingPdf}
        aria-haspopup="menu"
        aria-expanded={open}
        data-testid="document-action-menu-trigger"
        onClick={() => setOpen((current) => !current)}
      >
        <FileText className="h-4 w-4" />
        {label}
        <ChevronDown className="h-3.5 w-3.5" />
      </Button>

      {open ? (
        <div
          role="menu"
          aria-label="Aksi dokumen digital"
          data-testid="document-action-menu"
          className={`absolute z-40 w-56 overflow-hidden rounded-xl border border-[var(--border-card)] bg-[var(--bg-surface)] py-1 shadow-xl ${positionClass}`}
        >
          <button
            type="button"
            role="menuitem"
            onClick={() => selectAction('preview')}
            className="flex w-full items-center gap-2 px-3 py-2 text-left text-xs font-semibold text-[var(--text-primary)] hover:bg-[var(--bg-muted)]"
          >
            <Eye className="h-3.5 w-3.5 text-[var(--primary)]" />
            Pratinjau Dokumen
          </button>
          <button
            type="button"
            role="menuitem"
            onClick={() => selectAction('print')}
            className="flex w-full items-center gap-2 px-3 py-2 text-left text-xs font-semibold text-[var(--text-primary)] hover:bg-[var(--bg-muted)]"
          >
            <Printer className="h-3.5 w-3.5 text-[var(--primary)]" />
            Cetak / Simpan PDF
          </button>
          <button
            type="button"
            role="menuitem"
            disabled={downloadingPdf || !sourceRef}
            title={PDF_WATERMARK_HINT}
            onClick={() => void handleDownloadPdf()}
            data-testid="document-download-pdf-menu-item"
            className="flex w-full items-center gap-2 px-3 py-2 text-left text-xs font-semibold text-[var(--text-primary)] hover:bg-[var(--bg-muted)] disabled:cursor-not-allowed disabled:opacity-60"
          >
            {downloadingPdf ? (
              <Loader2 className="h-3.5 w-3.5 animate-spin text-[var(--primary)]" />
            ) : (
              <Download className="h-3.5 w-3.5 text-[var(--primary)]" />
            )}
            {downloadingPdf ? 'Mengunduh PDF...' : 'Unduh PDF'}
          </button>
          <button
            type="button"
            role="menuitem"
            onClick={() => selectAction('copy')}
            className="flex w-full items-center gap-2 px-3 py-2 text-left text-xs font-semibold text-[var(--text-primary)] hover:bg-[var(--bg-muted)]"
          >
            <Copy className="h-3.5 w-3.5 text-[var(--primary)]" />
            Salin Teks Dokumen
          </button>
        </div>
      ) : null}

      {previewAction ? (
        <DocumentPreviewModal
          docType={docType}
          sourceRef={sourceRef}
          documentNumber={documentNumber}
          autoAction={previewAction === 'preview' ? null : previewAction}
          onClose={() => setPreviewAction(null)}
        />
      ) : null}
    </div>
  )
}
