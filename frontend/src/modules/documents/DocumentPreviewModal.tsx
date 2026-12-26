import { useQuery, useQueryClient } from '@tanstack/react-query'
import { Copy, FileCheck2, FileText, Loader2, PenLine, Printer, RefreshCw, Save, UserCheck, X } from 'lucide-react'
import { useCallback, useEffect, useMemo, useRef, useState } from 'react'
import { useReactToPrint } from 'react-to-print'
import { extractErrorMessage } from '../../api/client'
import { DebouncedSignerSelect } from '../../components/ui/DebouncedSignerSelect'
import { useToast } from '../../components/ui/ToastProvider'
import { useAuth } from '../../contexts/auth-context'
import { formatDateTime } from '../catalog/format'
import { Alert, Badge, Button, Field, LoadingBlock, TextArea, TextInput } from '../catalog/ui'
import { documentsApi } from './api'
import { DocumentSheet, DocumentSheetFrame } from './DocumentSheet'
import { signatureStatusLabel, signingModeLabel, verificationStatusLabel } from './format'
import type { AssignSignatoryPayload, RenderResponse, RenderedSignatory, SignerOption } from './types'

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
  const { user, hasPermission } = useAuth()
  const currentUserId = user?.profile?.id ?? ''
  const roleCodes = useMemo(
    () => (user?.roles ?? []).map((role) => (role.role_code || '').toUpperCase()),
    [user],
  )
  const isAdminOrHRD = roleCodes.some(
    (code) => code === 'SUPER_ADMIN' || code === 'HR_MGR' || code === 'HRD' || code === 'HO_MANAGER' || code.startsWith('HR_'),
  )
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
  const [assignSlotKey, setAssignSlotKey] = useState<string | null>(null)
  const [assignMode, setAssignMode] = useState<'search' | 'manual'>('search')
  const [assignSelected, setAssignSelected] = useState<SignerOption | null>(null)
  const [assignManual, setAssignManual] = useState({ name: '', role: '' })
  const [assignBusy, setAssignBusy] = useState(false)
  const [assignError, setAssignError] = useState<string | null>(null)
  const [actionPanel, setActionPanel] = useState<{
    slotKey: string
    mode: 'SELF_DEVICE' | 'SHARED_DEVICE'
    status: 'SIGNED' | 'REFUSED_TO_SIGN'
  } | null>(null)
  const [actionNotes, setActionNotes] = useState('')
  const [actionConsent, setActionConsent] = useState(false)
  const [actionValidation, setActionValidation] = useState<string | null>(null)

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

  const openAssignPanel = (slot: RenderedSignatory) => {
    setSignatureError(null)
    setAssignError(null)
    setActionPanel(null)
    setAssignSlotKey(slot.slot_key)
    setAssignSelected(null)
    setAssignManual({ name: '', role: slot.role_hint || '' })
    const source = (slot.signer_source || '').toUpperCase()
    setAssignMode(['VENDOR', 'COURIER', 'PATIENT'].includes(source) ? 'manual' : 'search')
  }

  const submitAssign = async () => {
    if (!display?.snapshot_meta || !assignSlotKey) return
    const slot = signatureSlots.find((item) => item.slot_key === assignSlotKey)
    if (!slot) return
    const source = (slot.signer_source || '').toUpperCase()
    const allowManual = ['VENDOR', 'COURIER', 'PATIENT', 'WITNESS', 'MANUAL', 'RECEIVER'].includes(source)
    setAssignError(null)
    let payload: AssignSignatoryPayload
    if (assignMode === 'manual') {
      if (!allowManual) {
        setAssignError('Slot ini wajib memilih penanda tangan dari daftar karyawan internal.')
        return
      }
      if (!assignManual.name.trim()) {
        setAssignError('Nama penanda tangan wajib diisi.')
        return
      }
      payload = {
        signer_name: assignManual.name.trim(),
        signer_role: assignManual.role.trim() || undefined,
        assigned_user_id: null,
        employee_id: null,
      }
    } else {
      if (!assignSelected) {
        setAssignError('Pilih penanda tangan dari daftar terlebih dahulu.')
        return
      }
      payload = {
        employee_id: assignSelected.employee_id,
        assigned_user_id: assignSelected.user_id ?? null,
        signer_name: assignSelected.full_name,
        signer_role: assignSelected.position_name || assignSelected.role_badge || undefined,
      }
    }
    setAssignBusy(true)
    try {
      await documentsApi.assignSignatory(display.snapshot_meta.id, slot.slot_key, payload)
      const refreshed = await documentsApi.render(docType, sourceRef, viewMode)
      queryClient.setQueryData(['document-render', docType, sourceRef, viewMode], refreshed)
      setOverrideData(refreshed)
      setAssignSlotKey(null)
      setAssignSelected(null)
      setAssignError(null)
      void queryClient.invalidateQueries({ queryKey: ['document-pending-signatures'] })
      toast.success('Penanda tangan berhasil ditetapkan.')
    } catch (err) {
      setAssignError(extractErrorMessage(err, 'Gagal menetapkan penanda tangan'))
    } finally {
      setAssignBusy(false)
    }
  }

  const openActionPanel = (
    slotKey: string,
    mode: 'SELF_DEVICE' | 'SHARED_DEVICE',
    status: 'SIGNED' | 'REFUSED_TO_SIGN',
  ) => {
    setSignatureError(null)
    setActionValidation(null)
    setAssignSlotKey(null)
    setActionPanel({ slotKey, mode, status })
    setActionNotes('')
    setActionConsent(false)
  }

  const submitSignature = async () => {
    if (!display?.snapshot_meta || !actionPanel) return
    const { slotKey, mode, status } = actionPanel
    const slot = signatureSlots.find((item) => item.slot_key === slotKey)
    if (!slot) return
    const needsConsent = Boolean(display.resolved_template?.is_need_consent)
    if (status === 'SIGNED' && needsConsent && !actionConsent) {
      setActionValidation('Persetujuan penanda tangan wajib dicentang sebelum menandatangani.')
      return
    }
    if (status === 'REFUSED_TO_SIGN' && !actionNotes.trim()) {
      setActionValidation('Alasan penolakan wajib diisi.')
      return
    }
    setSignatureBusy(slotKey)
    setSignatureError(null)
    setActionValidation(null)
    try {
      const signature = display.signatures?.find((item) => item.slot_key === slotKey)
      await documentsApi.recordSignature(display.snapshot_meta.id, {
        slot_key: slotKey,
        signature_status: status,
        signing_mode: mode,
        signer_name:
          signature?.signer_name ||
          slot.signer_name ||
          display.data.signatories?.[slotKey] ||
          undefined,
        signer_role: signature?.signer_role || slot.role_hint || undefined,
        consent_accepted: status === 'SIGNED' ? (needsConsent ? actionConsent : true) : false,
        notes: actionNotes.trim() || undefined,
      })
      const refreshed = await documentsApi.render(docType, sourceRef, viewMode)
      queryClient.setQueryData(['document-render', docType, sourceRef, viewMode], refreshed)
      setOverrideData(refreshed)
      setActionPanel(null)
      setActionNotes('')
      setActionConsent(false)
      setActionValidation(null)
      void queryClient.invalidateQueries({ queryKey: ['document-pending-signatures'] })
      toast.success(
        status === 'REFUSED_TO_SIGN'
          ? 'Penolakan tanda tangan berhasil dicatat.'
          : 'Tanda tangan berhasil dicatat.',
      )
    } catch (err) {
      setSignatureError(extractErrorMessage(err, 'Gagal mencatat status tanda tangan'))
    } finally {
      setSignatureBusy(null)
    }
  }

  const issueSnapshot = useCallback(async () => {
    if (!display || busyAction !== null) return
    setActionError(null)
    setBusyAction('snapshot')
    try {
      const next = await documentsApi.snapshot(docType, sourceRef)
      setOverrideData(next)
      refreshRender()
      toast.success('Snapshot resmi dokumen berhasil dibekukan. Penanda tangan kini dapat ditetapkan.')
    } catch (err) {
      setActionError(extractErrorMessage(err, 'Gagal menerbitkan snapshot dokumen'))
    } finally {
      setBusyAction(null)
    }
  }, [display, busyAction, docType, sourceRef, toast, refreshRender])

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

  const isSnapshotActive = snapshotMeta?.verification_status === 'ACTIVE'
  const requiredPermission = display?.document_type?.required_permission || ''
  const canOperateShared =
    canManageSignature || isAdminOrHRD || (requiredPermission ? hasPermission(requiredPermission) : false)
  const canAssign =
    canOperateShared ||
    Boolean(currentUserId && snapshotMeta?.issued_by && snapshotMeta.issued_by === currentUserId)
  const completion = display?.completion_summary ?? null
  const needsConsent = Boolean(display?.resolved_template?.is_need_consent)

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

              {!hasSnapshot && !isLiveType && signatureSlots.length > 0 ? (
                <div className="mb-3 flex flex-wrap items-center justify-between gap-2 rounded-xl border border-amber-500/30 bg-amber-500/10 px-3 py-2.5">
                  <div>
                    <p className="text-xs font-semibold text-[var(--text-primary)]">
                      Dokumen belum memiliki snapshot resmi
                    </p>
                    <p className="mt-0.5 text-[11px] text-[var(--text-secondary)]">
                      Terbitkan snapshot terlebih dahulu sebelum menetapkan penanda tangan atau merekam tanda tangan.
                    </p>
                  </div>
                  <Button
                    variant="primary"
                    disabled={busyAction !== null}
                    data-testid="issue-snapshot-button"
                    onClick={() => void issueSnapshot()}
                  >
                    {busyAction === 'snapshot' ? (
                      <Loader2 className="h-3.5 w-3.5 animate-spin" />
                    ) : (
                      <FileCheck2 className="h-3.5 w-3.5" />
                    )}
                    Terbitkan Snapshot
                  </Button>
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

                  {completion ? (
                    <div className="mt-2 flex flex-wrap items-center gap-1.5" data-testid="signature-completion-summary">
                      <Badge tone="neutral">Menunggu {completion.pending_count}</Badge>
                      <Badge tone="success">Ditandatangani {completion.signed_count}</Badge>
                      <Badge tone="danger">Ditolak {completion.refused_count}</Badge>
                      <Badge tone={completion.required_remaining > 0 ? 'warning' : 'success'}>
                        Wajib tersisa {completion.required_remaining}
                      </Badge>
                      <Badge
                        tone={
                          completion.completion_status === 'COMPLETE'
                            ? 'success'
                            : completion.completion_status === 'PARTIAL'
                              ? 'warning'
                              : 'info'
                        }
                      >
                        {completion.completion_status === 'COMPLETE'
                          ? 'Lengkap'
                          : completion.completion_status === 'PARTIAL'
                            ? 'Sebagian'
                            : 'Menunggu'}
                      </Badge>
                    </div>
                  ) : null}

                  {!isSnapshotActive ? (
                    <div className="mt-2">
                      <Alert tone="warning">
                        Snapshot dokumen tidak berstatus ACTIVE sehingga penanda tangan tidak dapat diubah atau ditandatangani ulang.
                      </Alert>
                    </div>
                  ) : null}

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
                      const status = signature?.signature_status || 'PENDING'
                      const signerName =
                        signature?.signer_name ||
                        slot.signer_name ||
                        display.data.signatories?.[slot.slot_key] ||
                        ''
                      const signerRole = signature?.signer_role || slot.role_hint || ''
                      const isTerminal = status === 'SIGNED' || status === 'REFUSED_TO_SIGN'
                      const assignedUserId = signature?.assigned_user_id || null
                      const signerUserId = signature?.signer_user_id || null
                      const isAssignedToCurrent = Boolean(currentUserId && assignedUserId === currentUserId)
                      const referenceSignerId = assignedUserId || signerUserId
                      const recordedByOther = Boolean(
                        signature?.captured_by_user_id &&
                          (!referenceSignerId || signature.captured_by_user_id !== referenceSignerId),
                      )
                      const source = (slot.signer_source || '').toUpperCase()
                      const allowManual = ['VENDOR', 'COURIER', 'PATIENT', 'WITNESS', 'MANUAL', 'RECEIVER'].includes(
                        source,
                      )
                      return (
                        <div
                          key={slot.slot_key}
                          data-testid={`signature-slot-${slot.slot_key}`}
                          className="space-y-2 rounded-lg border border-[var(--border-card)] bg-[var(--bg-surface)] px-2.5 py-2"
                        >
                          <div className="flex flex-wrap items-start justify-between gap-2">
                            <div className="min-w-0">
                              <p className="text-xs font-semibold text-[var(--text-primary)]">
                                {slot.label}
                                {signerRole ? ` · ${signerRole}` : ''}
                              </p>
                              <p className="mt-0.5 text-[10px] text-[var(--text-secondary)]">
                                {signerName || 'Nama penanda tangan belum tersedia'}
                                {signature?.notes ? ` · ${signature.notes}` : ''}
                              </p>
                              <div className="mt-1 flex flex-wrap items-center gap-1.5">
                                <Badge
                                  tone={
                                    status === 'REFUSED_TO_SIGN'
                                      ? 'danger'
                                      : status === 'SIGNED'
                                        ? 'success'
                                        : 'neutral'
                                  }
                                >
                                  {signatureStatusLabel(status)}
                                </Badge>
                                {signature?.signing_mode ? (
                                  <Badge tone={signature.signing_mode === 'SELF_DEVICE' ? 'primary' : 'warning'}>
                                    {signingModeLabel(signature.signing_mode)}
                                  </Badge>
                                ) : null}
                                <Badge tone={slot.is_required ? 'warning' : 'neutral'}>
                                  {slot.is_required ? 'Wajib' : 'Opsional'}
                                </Badge>
                                {recordedByOther ? (
                                  <span className="text-[10px] text-[var(--text-secondary)]">
                                    Dicatat oleh: {signature?.captured_by_name || 'Petugas lain'}
                                  </span>
                                ) : null}
                              </div>
                            </div>
                            <div className="flex flex-wrap items-center gap-1.5">
                              {isSnapshotActive && !isTerminal && canAssign ? (
                                <Button
                                  variant="secondary"
                                  disabled={assignBusy || signatureBusy !== null}
                                  data-testid={`assign-signatory-${slot.slot_key}`}
                                  onClick={() => openAssignPanel(slot)}
                                >
                                  <UserCheck className="h-3.5 w-3.5" />
                                  Tetapkan / Ganti Penanda Tangan
                                </Button>
                              ) : null}
                            </div>
                          </div>

                          {assignSlotKey === slot.slot_key && isSnapshotActive && !isTerminal ? (
                            <div
                              className="space-y-3 rounded-xl border border-[var(--border-card)] bg-[var(--bg-muted)]/30 p-3"
                              data-testid={`assign-panel-${slot.slot_key}`}
                            >
                              <div className="flex flex-wrap items-center justify-between gap-2">
                                <p className="text-xs font-semibold text-[var(--text-primary)]">
                                  Pilih Penanda Tangan · {slot.label}
                                </p>
                                {allowManual ? (
                                  <div className="inline-flex rounded-lg border border-[var(--border-card)] bg-[var(--bg-surface)] p-0.5">
                                    <button
                                      type="button"
                                      onClick={() => setAssignMode('search')}
                                      className={`rounded-md px-2.5 py-1 text-[11px] font-semibold transition ${
                                        assignMode === 'search'
                                          ? 'bg-[var(--primary)] text-white'
                                          : 'text-[var(--text-secondary)] hover:text-[var(--text-primary)]'
                                      }`}
                                    >
                                      Cari Karyawan
                                    </button>
                                    <button
                                      type="button"
                                      onClick={() => setAssignMode('manual')}
                                      className={`rounded-md px-2.5 py-1 text-[11px] font-semibold transition ${
                                        assignMode === 'manual'
                                          ? 'bg-[var(--primary)] text-white'
                                          : 'text-[var(--text-secondary)] hover:text-[var(--text-primary)]'
                                      }`}
                                      data-testid={`assign-manual-toggle-${slot.slot_key}`}
                                    >
                                      Input Manual
                                    </button>
                                  </div>
                                ) : null}
                              </div>

                              {assignError ? (
                                <Alert tone="error" onClose={() => setAssignError(null)}>
                                  {assignError}
                                </Alert>
                              ) : null}

                              {assignMode === 'search' ? (
                                <>
                                  <DebouncedSignerSelect
                                    value={assignSelected}
                                    onChange={setAssignSelected}
                                    signerSource={slot.signer_source}
                                    companyId={display.data.company_id}
                                    outletId={display.data.outlet_id}
                                    placeholder="Cari nama, NIP, atau jabatan penanda tangan..."
                                    ariaLabel={`Pilih penanda tangan untuk slot ${slot.label}`}
                                    testId={`signer-select-${slot.slot_key}`}
                                  />
                                  {assignSelected ? (
                                    <p className="text-[11px] text-[var(--text-secondary)]">
                                      Terpilih: <span className="font-semibold text-[var(--text-primary)]">{assignSelected.full_name}</span>
                                      {assignSelected.position_name ? ` · ${assignSelected.position_name}` : ''}
                                      {assignSelected.outlet_name ? ` · ${assignSelected.outlet_name}` : ''}
                                      {' · '}
                                      {assignSelected.has_erp_account ? 'Punya Akun ERP' : 'Tanpa Akun'}
                                    </p>
                                  ) : null}
                                </>
                              ) : (
                                <div className="grid gap-3 md:grid-cols-2">
                                  <Field label="Nama Penanda Tangan" required>
                                    <TextInput
                                      value={assignManual.name}
                                      onChange={(event) =>
                                        setAssignManual((prev) => ({ ...prev, name: event.target.value }))
                                      }
                                      placeholder="Nama lengkap penanda tangan"
                                      data-testid={`manual-signer-name-${slot.slot_key}`}
                                    />
                                  </Field>
                                  <Field label="Jabatan / Peran">
                                    <TextInput
                                      value={assignManual.role}
                                      onChange={(event) =>
                                        setAssignManual((prev) => ({ ...prev, role: event.target.value }))
                                      }
                                      placeholder="Contoh: Saksi, Kurir, Vendor"
                                      data-testid={`manual-signer-role-${slot.slot_key}`}
                                    />
                                  </Field>
                                </div>
                              )}

                              <div className="flex flex-wrap justify-end gap-2">
                                <Button
                                  variant="ghost"
                                  onClick={() => {
                                    setAssignSlotKey(null)
                                    setAssignError(null)
                                  }}
                                >
                                  Batal
                                </Button>
                                <Button
                                  variant="primary"
                                  disabled={assignBusy}
                                  data-testid={`save-assign-signatory-${slot.slot_key}`}
                                  onClick={() => void submitAssign()}
                                >
                                  {assignBusy ? (
                                    <Loader2 className="h-3.5 w-3.5 animate-spin" />
                                  ) : (
                                    <Save className="h-3.5 w-3.5" />
                                  )}
                                  Simpan Penanda Tangan
                                </Button>
                              </div>
                            </div>
                          ) : null}

                          {isSnapshotActive && !isTerminal ? (
                            <div className="flex flex-wrap items-center gap-1.5">
                              {isAssignedToCurrent ? (
                                <>
                                  <Button
                                    variant="primary"
                                    disabled={signatureBusy !== null || assignBusy}
                                    data-testid={`record-signed-signature-${slot.slot_key}`}
                                    data-signing-mode="SELF_DEVICE"
                                    onClick={() => openActionPanel(slot.slot_key, 'SELF_DEVICE', 'SIGNED')}
                                  >
                                    <PenLine className="h-3.5 w-3.5" />
                                    Tandai Ditandatangani · Perangkat Sendiri
                                  </Button>
                                  <Button
                                    variant="secondary"
                                    disabled={signatureBusy !== null || assignBusy}
                                    data-testid={`record-refuse-signature-${slot.slot_key}`}
                                    data-signing-mode="SELF_DEVICE"
                                    onClick={() => openActionPanel(slot.slot_key, 'SELF_DEVICE', 'REFUSED_TO_SIGN')}
                                  >
                                    Menolak Menandatangani · Perangkat Sendiri
                                  </Button>
                                </>
                              ) : canOperateShared ? (
                                <>
                                  <Button
                                    variant="secondary"
                                    disabled={signatureBusy !== null || assignBusy}
                                    data-testid={`record-signed-signature-${slot.slot_key}`}
                                    data-signing-mode="SHARED_DEVICE"
                                    onClick={() => openActionPanel(slot.slot_key, 'SHARED_DEVICE', 'SIGNED')}
                                  >
                                    <PenLine className="h-3.5 w-3.5" />
                                    Rekam di Perangkat Ini: Tandai Ditandatangani
                                  </Button>
                                  <Button
                                    variant="secondary"
                                    disabled={signatureBusy !== null || assignBusy}
                                    data-testid={`record-refuse-signature-${slot.slot_key}`}
                                    data-signing-mode="SHARED_DEVICE"
                                    onClick={() => openActionPanel(slot.slot_key, 'SHARED_DEVICE', 'REFUSED_TO_SIGN')}
                                  >
                                    Rekam di Perangkat Ini: Menolak Menandatangani
                                  </Button>
                                  <span className="text-[10px] text-[var(--text-secondary)]">
                                    Atas nama: {signerName || 'penanda tangan terpilih'}
                                  </span>
                                </>
                              ) : null}
                            </div>
                          ) : null}

                          {actionPanel && actionPanel.slotKey === slot.slot_key && isSnapshotActive && !isTerminal ? (
                            <div
                              className="space-y-2 rounded-xl border border-[var(--border-card)] bg-[var(--bg-muted)]/30 p-3"
                              data-testid={`signature-action-panel-${slot.slot_key}`}
                            >
                              <div className="flex flex-wrap items-center justify-between gap-2">
                                <p className="text-xs font-semibold text-[var(--text-primary)]">
                                  {actionPanel.status === 'SIGNED'
                                    ? 'Konfirmasi Tanda Tangan'
                                    : 'Konfirmasi Penolakan Tanda Tangan'}
                                  {' · '}
                                  {signingModeLabel(actionPanel.mode)}
                                </p>
                                <Badge tone={actionPanel.mode === 'SELF_DEVICE' ? 'primary' : 'warning'}>
                                  {actionPanel.mode === 'SELF_DEVICE'
                                    ? 'Anda menandatangani sendiri'
                                    : `Merekam atas nama: ${signerName || 'penanda tangan'}`}
                                </Badge>
                              </div>
                              {actionPanel.mode === 'SHARED_DEVICE' ? (
                                <p className="text-[11px] text-[var(--text-secondary)]">
                                  Tindakan ini dicatat atas nama{' '}
                                  <span className="font-semibold text-[var(--text-primary)]">
                                    {signerName || 'penanda tangan terpilih'}
                                  </span>
                                  , bukan nama operator yang login.
                                </p>
                              ) : null}
                              {actionPanel.status === 'SIGNED' && needsConsent ? (
                                <label className="flex items-start gap-2 rounded-lg border border-[var(--border-card)] bg-[var(--bg-surface)] px-2.5 py-2 text-[11px] text-[var(--text-secondary)]">
                                  <input
                                    type="checkbox"
                                    className="mt-0.5 h-3.5 w-3.5 accent-[var(--primary)]"
                                    checked={actionConsent}
                                    onChange={(event) => setActionConsent(event.target.checked)}
                                    data-testid={`consent-checkbox-${slot.slot_key}`}
                                  />
                                  <span>
                                    {display.resolved_template?.consent_text ||
                                      'Penanda tangan menyetujui pernyataan persetujuan dokumen ini.'}
                                  </span>
                                </label>
                              ) : null}
                              <Field
                                label={
                                  actionPanel.status === 'REFUSED_TO_SIGN'
                                    ? 'Alasan Penolakan'
                                    : 'Catatan (opsional)'
                                }
                                required={actionPanel.status === 'REFUSED_TO_SIGN'}
                              >
                                <TextArea
                                  rows={2}
                                  value={actionNotes}
                                  onChange={(event) => setActionNotes(event.target.value)}
                                  placeholder={
                                    actionPanel.status === 'REFUSED_TO_SIGN'
                                      ? 'Tuliskan alasan penolakan penanda tangan...'
                                      : 'Tambahkan catatan bila diperlukan...'
                                  }
                                  data-testid={`signature-notes-${slot.slot_key}`}
                                />
                              </Field>
                              {actionValidation ? (
                                <p className="text-[11px] font-semibold text-rose-500">{actionValidation}</p>
                              ) : null}
                              <div className="flex flex-wrap justify-end gap-2">
                                <Button
                                  variant="ghost"
                                  onClick={() => {
                                    setActionPanel(null)
                                    setActionValidation(null)
                                  }}
                                >
                                  Batal
                                </Button>
                                <Button
                                  variant={actionPanel.status === 'REFUSED_TO_SIGN' ? 'danger' : 'primary'}
                                  disabled={signatureBusy !== null}
                                  data-testid={`confirm-signature-${slot.slot_key}`}
                                  onClick={() => void submitSignature()}
                                >
                                  {signatureBusy === slot.slot_key ? (
                                    <Loader2 className="h-3.5 w-3.5 animate-spin" />
                                  ) : actionPanel.status === 'REFUSED_TO_SIGN' ? (
                                    <X className="h-3.5 w-3.5" />
                                  ) : (
                                    <PenLine className="h-3.5 w-3.5" />
                                  )}
                                  {actionPanel.status === 'REFUSED_TO_SIGN'
                                    ? 'Catat Penolakan'
                                    : 'Konfirmasi Tanda Tangan'}
                                </Button>
                              </div>
                            </div>
                          ) : null}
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
