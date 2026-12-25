import { useQuery, useQueryClient } from '@tanstack/react-query'
import { Copy, FileCheck2, FileText, Loader2, Printer, RefreshCw, X } from 'lucide-react'
import { useCallback, useEffect, useMemo, useRef, useState } from 'react'
import { useReactToPrint } from 'react-to-print'
import { extractErrorMessage } from '../../api/client'
import { useToast } from '../../components/ui/ToastProvider'
import { useAuth } from '../../contexts/auth-context'
import { formatDateTime } from '../catalog/format'
import { Alert, Badge, Button, LoadingBlock } from '../catalog/ui'
import { documentsApi } from './api'
import { DocumentSheet, DocumentSheetFrame } from './DocumentSheet'
import { verificationStatusLabel } from './format'
import type { RenderResponse, RenderedSignatory } from './types'

interface DocumentPreviewModalProps {
  docType: string
  sourceRef: string
  documentNumber?: string
  autoAction?: 'print' | 'copy' | null
  onClose: () => void
}

function verificationCopyUrl(url: string | undefined): string {
  if (!url) return ''
  if (/^https?:\/\//i.test(url)) return url
  if (typeof window === 'undefined') return url
  return `${window.location.origin}${url.startsWith('/') ? '' : '/'}${url}`
}

async function writeClipboard(text: string): Promise<boolean> {
  try {
    if (navigator.clipboard?.writeText) {
      await navigator.clipboard.writeText(text)
      return true
    }
  } catch {
    // fall through to legacy copy
  }
  try {
    const textarea = document.createElement('textarea')
    textarea.value = text
    textarea.style.position = 'fixed'
    textarea.style.opacity = '0'
    document.body.appendChild(textarea)
    textarea.focus()
    textarea.select()
    const ok = document.execCommand('copy')
    document.body.removeChild(textarea)
    return ok
  } catch {
    return false
  }
}

export function DocumentPreviewModal({
  docType,
  sourceRef,
  documentNumber,
  autoAction = null,
  onClose,
}: DocumentPreviewModalProps) {
  const toast = useToast()
  const queryClient = useQueryClient()
  const { hasPermission } = useAuth()
  const canManageSignature = hasPermission('documents:signature:manage')
  const contentRef = useRef<HTMLDivElement>(null)
  const autoHandledRef = useRef(false)
  const previewAuditedRef = useRef(false)
  const printingRef = useRef(false)

  const [viewMode, setViewMode] = useState<'live' | 'archive'>('live')
  const [overrideData, setOverrideData] = useState<RenderResponse | null>(null)
  const [printCopy, setPrintCopy] = useState(false)
  const [pendingPrint, setPendingPrint] = useState(false)
  const [busyAction, setBusyAction] = useState<'print' | 'copy' | 'snapshot' | null>(null)
  const [actionError, setActionError] = useState<string | null>(null)
  const [signatureError, setSignatureError] = useState<string | null>(null)
  const [signatureBusy, setSignatureBusy] = useState<string | null>(null)

  const renderQuery = useQuery({
    queryKey: ['document-render', docType, sourceRef, viewMode],
    queryFn: () => documentsApi.render(docType, sourceRef, viewMode),
    enabled: Boolean(docType && sourceRef),
    retry: false,
  })

  const display = overrideData ?? renderQuery.data ?? null
  const snapshotMeta = display?.snapshot_meta ?? null
  const hasSnapshot = Boolean(snapshotMeta)
  const isLiveType = display?.document_type?.default_render_mode === 'LIVE'
  const isCopy = printCopy || Boolean(display?.is_copy)
  const verificationUrl = display?.verification_url || snapshotMeta?.verification_url || ''

  const handlePrint = useReactToPrint({
    contentRef,
    documentTitle: documentNumber || display?.data.document_number || 'Dokumen',
    onAfterPrint: () => {
      printingRef.current = false
      setBusyAction(null)
      void queryClient.invalidateQueries({ queryKey: ['document-render', docType, sourceRef] })
    },
    onPrintError: (location) => {
      printingRef.current = false
      setBusyAction(null)
      setActionError(`Gagal mencetak dokumen (${location}). Silakan coba lagi.`)
    },
  })

  // Audit preview once after the first successful render.
  useEffect(() => {
    if (!display || previewAuditedRef.current) return
    previewAuditedRef.current = true
    void documentsApi
      .auditAccess(docType, sourceRef, {
        action: 'PREVIEW',
        snapshot_id: display.snapshot_meta?.id,
      })
      .catch(() => undefined)
  }, [display, docType, sourceRef])

  const refreshRender = useCallback(() => {
    void queryClient.invalidateQueries({ queryKey: ['document-render', docType, sourceRef] })
  }, [queryClient, docType, sourceRef])

  const performPrint = useCallback(async () => {
    if (!display || busyAction === 'print') return
    setActionError(null)
    setBusyAction('print')
    try {
      let nextData: RenderResponse
      let copy: boolean
      if (isLiveType) {
        // LIVE document types are rendered on demand and never forced into a
        // snapshot. Printing uses the current live data without QR/snapshot.
        await documentsApi.auditAccess(docType, sourceRef, {
          action: 'PRINT',
          snapshot_id: display.snapshot_meta?.id,
        })
        nextData = display
        copy = false
      } else if (display.snapshot_meta) {
        // Reprinting an existing snapshot always uses the frozen archive and
        // marks the output as a copy (SALINAN).
        nextData =
          display.is_copy && viewMode === 'archive'
            ? display
            : await documentsApi.render(docType, sourceRef, 'archive')
        copy = true
      } else {
        nextData = await documentsApi.snapshot(docType, sourceRef)
        copy = false
        toast.success('Snapshot resmi dokumen berhasil dibekukan.')
      }
      const snapId = nextData.snapshot_meta?.id
      if (!isLiveType) {
        await documentsApi.auditAccess(docType, sourceRef, {
          action: 'PRINT',
          snapshot_id: snapId,
        })
      }
      setOverrideData(nextData)
      setPrintCopy(copy)
      setPendingPrint(true)
      if (!isLiveType) refreshRender()
    } catch (err) {
      setBusyAction(null)
      setActionError(extractErrorMessage(err, 'Gagal menyiapkan dokumen untuk dicetak'))
    }
  }, [display, busyAction, viewMode, docType, sourceRef, toast, refreshRender, isLiveType])

  const performCopy = useCallback(async () => {
    if (!display || busyAction === 'copy') return
    setActionError(null)
    if (display.document_type && !display.document_type.supports_copy_text) {
      setActionError('Salin teks tidak tersedia untuk jenis dokumen ini.')
      return
    }
    setBusyAction('copy')
    try {
      await documentsApi.auditAccess(docType, sourceRef, {
        action: 'COPY_TEXT',
        snapshot_id: display.snapshot_meta?.id,
      })
      const ok = await writeClipboard(display.copy_text || '')
      if (!ok) {
        setActionError('Browser tidak mengizinkan penyalinan otomatis. Silakan salin teks secara manual.')
      } else {
        toast.success('Teks dokumen berhasil disalin.')
      }
    } catch (err) {
      setActionError(extractErrorMessage(err, 'Gagal menyalin teks dokumen'))
    } finally {
      setBusyAction(null)
    }
  }, [display, busyAction, docType, sourceRef, toast])

  // Trigger print after the updated sheet (with verification QR / watermark)
  // has been committed to the DOM.
  useEffect(() => {
    if (!pendingPrint || !display) return
    if (printingRef.current) return
    printingRef.current = true
    setPendingPrint(false)
    void handlePrint()
  }, [pendingPrint, display, handlePrint])

  // Auto-run the action requested from the action menu once.
  useEffect(() => {
    if (!display || !autoAction || autoHandledRef.current) return
    autoHandledRef.current = true
    if (autoAction === 'print') {
      void performPrint()
    } else if (autoAction === 'copy') {
      void performCopy()
    }
  }, [display, autoAction, performPrint, performCopy])

  const switchView = async (nextMode: 'live' | 'archive') => {
    if (nextMode === viewMode && !overrideData) return
    setActionError(null)
    setOverrideData(null)
    setPrintCopy(nextMode === 'archive')
    if (nextMode === viewMode) {
      refreshRender()
    } else {
      setViewMode(nextMode)
    }
  }

  const copyVerificationUrl = async () => {
    const url = verificationCopyUrl(verificationUrl)
    if (!url) return
    const ok = await writeClipboard(url)
    if (ok) toast.success('Tautan verifikasi publik berhasil disalin.')
    else toast.error('Gagal menyalin tautan verifikasi.')
  }

  const recordSignature = useCallback(
    async (slot: RenderedSignatory, status: 'SIGNED' | 'REFUSED_TO_SIGN' | 'PENDING') => {
      if (!display?.snapshot_meta) return
      setSignatureError(null)
      setSignatureBusy(slot.slot_key)
      try {
        const signerName =
          display.signatures?.find((item) => item.slot_key === slot.slot_key)?.signer_name ||
          slot.signer_name ||
          display.data.signatories?.[slot.slot_key] ||
          ''
        await documentsApi.recordSignature(display.snapshot_meta.id, {
          slot_key: slot.slot_key,
          signature_status: status,
          signer_name: signerName || undefined,
          signer_role: slot.role_hint || undefined,
          consent_accepted: status === 'SIGNED',
          notes: status === 'REFUSED_TO_SIGN' ? 'Menolak menandatangani' : undefined,
        })
        const refreshed = await documentsApi.render(docType, sourceRef, viewMode)
        queryClient.setQueryData(['document-render', docType, sourceRef, viewMode], refreshed)
        setOverrideData(refreshed)
        toast.success(
          status === 'REFUSED_TO_SIGN'
            ? 'Status menolak menandatangani berhasil dicatat.'
            : 'Status tanda tangan berhasil dicatat.',
        )
      } catch (err) {
        setSignatureError(extractErrorMessage(err, 'Gagal mencatat status tanda tangan'))
      } finally {
        setSignatureBusy(null)
      }
    },
    [display, docType, sourceRef, viewMode, queryClient, toast],
  )

  const title = documentNumber || display?.data.document_number || 'Pratinjau Dokumen'
  const statusTone = isLiveType
    ? 'info'
    : snapshotMeta
      ? snapshotMeta.verification_status === 'ACTIVE'
        ? 'success'
        : snapshotMeta.verification_status === 'REVOKED'
          ? 'danger'
          : 'warning'
      : 'neutral'

  const snapshotLabel = useMemo(() => {
    if (isLiveType) return 'Tampilan Langsung'
    if (!snapshotMeta) return 'Belum Dibekukan'
    return snapshotMeta.verification_status === 'ACTIVE'
      ? 'Snapshot Resmi'
      : verificationStatusLabel(snapshotMeta.verification_status)
  }, [isLiveType, snapshotMeta])

  const signatureSlots = useMemo(
    () =>
      display?.resolved_template?.is_need_sign
        ? [...display.resolved_template.signatories].sort((a, b) => a.sort_order - b.sort_order)
        : [],
    [display?.resolved_template],
  )

  return (
    <div
      className="fixed inset-0 z-[80] flex items-start justify-center overflow-y-auto bg-slate-950/70 p-4 backdrop-blur-xs"
      role="dialog"
      aria-modal="true"
      aria-label="Pratinjau Dokumen Digital"
      data-testid="document-preview-modal"
    >
      <div className="mt-4 flex max-h-[92vh] w-full max-w-5xl flex-col overflow-hidden rounded-2xl border border-[var(--border-card)] bg-[var(--bg-surface)] shadow-2xl">
        <header className="flex shrink-0 items-start justify-between gap-4 border-b border-[var(--border-card)] px-5 py-4">
          <div className="min-w-0">
            <div className="flex flex-wrap items-center gap-2">
              <span className="flex h-8 w-8 items-center justify-center rounded-lg bg-[var(--primary-soft-bg)] text-[var(--primary-soft-text)]">
                <FileText className="h-4 w-4" />
              </span>
              <div>
                <h2 className="truncate text-base font-bold text-[var(--text-primary)]">{title}</h2>
                <p className="mt-0.5 text-xs text-[var(--text-secondary)]">
                  {display?.document_type?.name || 'Dokumen Digital'}
                  {snapshotMeta ? ` · Versi template ${snapshotMeta.template_version}` : ''}
                </p>
              </div>
              <Badge tone={statusTone}>{snapshotLabel}</Badge>
              {isCopy ? <Badge tone="warning">Salinan</Badge> : null}
            </div>
            {snapshotMeta ? (
              <p className="mt-1.5 text-[11px] text-[var(--text-secondary)]">
                Dibekukan {formatDateTime(snapshotMeta.issued_at)}
                {snapshotMeta.print_count > 0 ? ` · Dicetak ${snapshotMeta.print_count} kali` : ''}
              </p>
            ) : null}
          </div>
          <button
            type="button"
            onClick={onClose}
            className="rounded-lg p-1 text-[var(--text-secondary)] hover:bg-[var(--bg-muted)]"
            aria-label="Tutup pratinjau dokumen"
          >
            <X className="h-4 w-4" />
          </button>
        </header>

        <div className="min-h-0 flex-1 overflow-y-auto px-5 py-4">
          {actionError ? (
            <div className="mb-3">
              <Alert tone="error" onClose={() => setActionError(null)}>
                {actionError}
              </Alert>
            </div>
          ) : null}

          {renderQuery.isLoading && !display ? (
            <LoadingBlock label="Memuat pratinjau dokumen..." />
          ) : renderQuery.isError && !display ? (
            <Alert tone="error">
              {extractErrorMessage(renderQuery.error, 'Gagal memuat dokumen. Pastikan Anda memiliki akses ke dokumen ini.')}
            </Alert>
          ) : display ? (
            <>
              {hasSnapshot && !isLiveType ? (
                <div className="mb-3 flex flex-wrap items-center justify-between gap-2 rounded-xl border border-[var(--border-card)] bg-[var(--bg-muted)]/40 px-3 py-2">
                  <div className="flex flex-wrap items-center gap-2">
                    <Button
                      variant={viewMode === 'live' && !display.is_copy ? 'primary' : 'secondary'}
                      onClick={() => void switchView('live')}
                    >
                      Tampilan Langsung
                    </Button>
                    <Button
                      variant={viewMode === 'archive' || display.is_copy ? 'primary' : 'secondary'}
                      onClick={() => void switchView('archive')}
                    >
                      <FileCheck2 className="h-3.5 w-3.5" />
                      Salinan Tersimpan
                    </Button>
                  </div>
                  {verificationUrl ? (
                    <div className="flex items-center gap-2 text-[11px] text-[var(--text-secondary)]">
                      <span className="max-w-[260px] truncate font-mono">{verificationCopyUrl(verificationUrl)}</span>
                      <Button variant="ghost" onClick={() => void copyVerificationUrl()}>
                        <Copy className="h-3.5 w-3.5" />
                        Salin Tautan
                      </Button>
                    </div>
                  ) : null}
                </div>
              ) : null}

              {hasSnapshot && signatureSlots.length > 0 ? (
                <div className="mb-3 rounded-xl border border-[var(--border-card)] bg-[var(--bg-muted)]/30 px-3 py-2.5">
                  <div className="flex flex-wrap items-center justify-between gap-2">
                    <p className="text-[11px] font-bold uppercase tracking-wider text-[var(--text-secondary)]">
                      Status Tanda Tangan
                    </p>
                    <span className="text-[10px] text-[var(--text-secondary)]">
                      Tercatat pada snapshot resmi dokumen
                    </span>
                  </div>
                  {signatureError ? (
                    <div className="mt-2">
                      <Alert tone="error" onClose={() => setSignatureError(null)}>
                        {signatureError}
                      </Alert>
                    </div>
                  ) : null}
                  <div className="mt-2 space-y-2">
                    {signatureSlots.map((slot) => {
                      const signature = display.signatures?.find((item) => item.slot_key === slot.slot_key)
                      const status = signature?.signature_status
                      const signerName =
                        signature?.signer_name ||
                        slot.signer_name ||
                        display.data.signatories?.[slot.slot_key] ||
                        ''
                      const label =
                        status === 'REFUSED_TO_SIGN'
                          ? 'Menolak Menandatangani'
                          : status === 'SIGNED'
                            ? 'Ditandatangani'
                            : status === 'PENDING'
                              ? 'Menunggu'
                              : 'Belum ditandatangani'
                      return (
                        <div
                          key={slot.slot_key}
                          className="flex flex-wrap items-center justify-between gap-2 rounded-lg border border-[var(--border-card)] bg-[var(--bg-surface)] px-2.5 py-2"
                        >
                          <div className="min-w-0">
                            <p className="text-xs font-semibold text-[var(--text-primary)]">
                              {slot.label}
                              {slot.role_hint ? ` · ${slot.role_hint}` : ''}
                            </p>
                            <p className="mt-0.5 text-[10px] text-[var(--text-secondary)]">
                              {signerName || 'Nama penanda tangan belum tersedia'}
                              {signature?.notes ? ` · ${signature.notes}` : ''}
                            </p>
                          </div>
                          <div className="flex flex-wrap items-center gap-1.5">
                            <Badge
                              tone={
                                status === 'REFUSED_TO_SIGN'
                                  ? 'danger'
                                  : status === 'SIGNED'
                                    ? 'success'
                                    : 'neutral'
                              }
                            >
                              {label}
                            </Badge>
                            {canManageSignature && status !== 'REFUSED_TO_SIGN' ? (
                              <Button
                                variant="secondary"
                                disabled={signatureBusy !== null}
                                data-testid={`record-refuse-signature-${slot.slot_key}`}
                                onClick={() => void recordSignature(slot, 'REFUSED_TO_SIGN')}
                              >
                                {signatureBusy === slot.slot_key ? (
                                  <Loader2 className="h-3.5 w-3.5 animate-spin" />
                                ) : null}
                                Menolak Menandatangani
                              </Button>
                            ) : null}
                            {canManageSignature && status !== 'SIGNED' ? (
                              <Button
                                variant="secondary"
                                disabled={signatureBusy !== null}
                                data-testid={`record-signed-signature-${slot.slot_key}`}
                                onClick={() => void recordSignature(slot, 'SIGNED')}
                              >
                                Tandai Ditandatangani
                              </Button>
                            ) : null}
                          </div>
                        </div>
                      )
                    })}
                  </div>
                </div>
              ) : null}

              <DocumentSheetFrame>
                <div ref={contentRef}>
                  <DocumentSheet
                    data={display.data}
                    template={display.resolved_template}
                    documentType={display.document_type}
                    snapshotMeta={display.snapshot_meta}
                    verificationUrl={verificationUrl}
                    signatures={display.signatures}
                    isCopy={isCopy}
                  />
                </div>
              </DocumentSheetFrame>
            </>
          ) : null}
        </div>

        <footer className="flex shrink-0 flex-wrap items-center justify-between gap-2 border-t border-[var(--border-card)] bg-[var(--bg-surface)] px-5 py-3">
          <div className="flex flex-wrap items-center gap-2">
            {hasSnapshot && !display?.is_copy && !isLiveType ? (
              <Button variant="secondary" disabled={busyAction !== null} onClick={() => void performPrint()}>
                <RefreshCw className="h-3.5 w-3.5" />
                Cetak Salinan
              </Button>
            ) : null}
          </div>
          <div className="flex flex-wrap items-center justify-end gap-2">
            <Button variant="secondary" onClick={onClose}>
              Tutup
            </Button>
            <Button
              variant="secondary"
              disabled={!display || busyAction !== null}
              onClick={() => void performCopy()}
            >
              {busyAction === 'copy' ? <Loader2 className="h-3.5 w-3.5 animate-spin" /> : <Copy className="h-3.5 w-3.5" />}
              Salin Teks
            </Button>
            <Button variant="primary" disabled={!display || busyAction !== null} onClick={() => void performPrint()}>
              {busyAction === 'print' ? <Loader2 className="h-3.5 w-3.5 animate-spin" /> : <Printer className="h-3.5 w-3.5" />}
              {busyAction === 'print' ? 'Menyiapkan...' : 'Cetak / Simpan PDF'}
            </Button>
          </div>
        </footer>
      </div>
    </div>
  )
}
