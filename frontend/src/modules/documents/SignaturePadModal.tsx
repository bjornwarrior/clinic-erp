import { Eraser, ImageUp, Loader2, PenLine, RotateCcw, ShieldAlert, Signature, Undo2, Upload, X } from 'lucide-react'
import { useCallback, useEffect, useRef, useState, type ChangeEvent } from 'react'
import SignaturePad from 'signature_pad'
import { extractErrorMessage } from '../../api/client'
import { Alert, Badge, Button, Field, TextArea } from '../catalog/ui'
import { documentsApi } from './api'
import { signingModeLabel } from './format'
import type { RenderedSignatory, SignatureCaptureMethod } from './types'

type SignatureTab = 'draw' | 'upload' | 'refuse'

interface SignaturePadModalProps {
  snapshotId: string
  slot: RenderedSignatory
  signerName: string
  signerRole: string
  mode: 'SELF_DEVICE' | 'SHARED_DEVICE'
  initialTab?: SignatureTab
  needsConsent: boolean
  consentText?: string
  onClose: () => void
  onRecorded: (status: 'SIGNED' | 'REFUSED_TO_SIGN') => void
}

const MAX_UPLOAD_BYTES = 512 * 1024
const ACCEPTED_EXTENSIONS = ['.png', '.jpg', '.jpeg', '.webp']
const ACCEPTED_MIME = ['image/png', 'image/jpeg', 'image/webp']

function dataUrlToBlob(dataUrl: string): Blob {
  const [header, base64] = dataUrl.split(',')
  const mimeMatch = /:(.*?);/.exec(header)
  const mime = mimeMatch?.[1] || 'image/png'
  const binary = atob(base64)
  const bytes = new Uint8Array(binary.length)
  for (let i = 0; i < binary.length; i += 1) {
    bytes[i] = binary.charCodeAt(i)
  }
  return new Blob([bytes], { type: mime })
}

function formatFileSize(bytes: number): string {
  if (bytes < 1024) return `${bytes} B`
  return `${(bytes / 1024).toFixed(1)} KB`
}

export function SignaturePadModal({
  snapshotId,
  slot,
  signerName,
  signerRole,
  mode,
  initialTab = 'draw',
  needsConsent,
  consentText,
  onClose,
  onRecorded,
}: SignaturePadModalProps) {
  const canvasRef = useRef<HTMLCanvasElement | null>(null)
  const padRef = useRef<SignaturePad | null>(null)
  const strokesRef = useRef<ReturnType<SignaturePad['toData']>>([])
  const [tab, setTab] = useState<SignatureTab>(initialTab)
  const [hasInk, setHasInk] = useState(strokesRef.current.length > 0)
  const [uploadFile, setUploadFile] = useState<File | null>(null)
  const [uploadPreview, setUploadPreview] = useState<string | null>(null)
  const [notes, setNotes] = useState('')
  const [consent, setConsent] = useState(false)
  const [error, setError] = useState<string | null>(null)
  const [validation, setValidation] = useState<string | null>(null)
  const [busy, setBusy] = useState(false)

  const revokeUploadPreview = useCallback(() => {
    setUploadPreview((current) => {
      if (current) URL.revokeObjectURL(current)
      return null
    })
  }, [])

  useEffect(() => {
    return () => {
      setUploadPreview((current) => {
        if (current) URL.revokeObjectURL(current)
        return null
      })
    }
  }, [])

  useEffect(() => {
    if (tab !== 'draw') return
    const canvas = canvasRef.current
    if (!canvas) return
    const pad = new SignaturePad(canvas, {
      penColor: '#0f172a',
      minWidth: 1.6,
      maxWidth: 3.6,
      dotSize: 2.2,
      minDistance: 2,
      throttle: 8,
      backgroundColor: 'rgba(0,0,0,0)',
    })
    padRef.current = pad

    const resizeCanvas = () => {
      const rect = canvas.getBoundingClientRect()
      if (rect.width <= 0 || rect.height <= 0) return
      const ratio = Math.min(Math.max(window.devicePixelRatio || 1, 1), 2)
      const targetWidth = Math.round(rect.width * ratio)
      const targetHeight = Math.round(rect.height * ratio)
      if (canvas.width === targetWidth && canvas.height === targetHeight) return
      const preserved = pad.toData()
      canvas.width = targetWidth
      canvas.height = targetHeight
      const context = canvas.getContext('2d')
      if (context) {
        context.setTransform(ratio, 0, 0, ratio, 0, 0)
      }
      pad.clear()
      if (preserved.length > 0) {
        pad.fromData(preserved, { clear: false })
      }
      strokesRef.current = pad.toData()
      setHasInk(pad.toData().length > 0)
    }

    const observer = new ResizeObserver(resizeCanvas)
    observer.observe(canvas)
    resizeCanvas()

    const handleStrokeEnd = () => {
      strokesRef.current = pad.toData()
      setHasInk(pad.toData().length > 0)
    }
    pad.addEventListener('endStroke', handleStrokeEnd)

    return () => {
      strokesRef.current = pad.toData()
      observer.disconnect()
      pad.removeEventListener('endStroke', handleStrokeEnd)
      pad.off()
      padRef.current = null
    }
  }, [tab])

  const clearCanvas = () => {
    const pad = padRef.current
    if (!pad) return
    pad.clear()
    strokesRef.current = []
    setHasInk(false)
    setValidation(null)
  }

  const undoStroke = () => {
    const pad = padRef.current
    if (!pad) return
    const next = pad.toData().slice(0, -1)
    pad.clear()
    if (next.length > 0) {
      pad.fromData(next, { clear: false })
    }
    strokesRef.current = pad.toData()
    setHasInk(next.length > 0)
  }

  const handleTabChange = (nextTab: SignatureTab) => {
    setError(null)
    setValidation(null)
    setTab(nextTab)
  }

  const handleUploadChange = (event: ChangeEvent<HTMLInputElement>) => {
    setError(null)
    setValidation(null)
    const file = event.target.files?.[0] ?? null
    setUploadFile(null)
    revokeUploadPreview()
    if (!file) return
    const lowerName = file.name.toLowerCase()
    const isSvg = lowerName.endsWith('.svg') || file.type.toLowerCase() === 'image/svg+xml'
    const hasAcceptedExtension = ACCEPTED_EXTENSIONS.some((ext) => lowerName.endsWith(ext))
    const hasAcceptedMime = ACCEPTED_MIME.includes(file.type.toLowerCase())
    if (isSvg || (!hasAcceptedExtension && !hasAcceptedMime)) {
      setValidation('Format gambar harus PNG, JPG, atau WebP. Berkas SVG tidak diperbolehkan.')
      event.target.value = ''
      return
    }
    if (!hasAcceptedMime && hasAcceptedExtension) {
      setValidation('Format gambar harus PNG, JPG, atau WebP yang valid.')
      event.target.value = ''
      return
    }
    if (file.size > MAX_UPLOAD_BYTES) {
      setValidation('Ukuran gambar melebihi batas 512 KB. Pilih berkas yang lebih kecil.')
      event.target.value = ''
      return
    }
    setUploadFile(file)
    setUploadPreview(URL.createObjectURL(file))
  }

  const clearUpload = () => {
    setUploadFile(null)
    revokeUploadPreview()
    const input = document.getElementById('signature-upload-input') as HTMLInputElement | null
    if (input) input.value = ''
  }

  const submit = async () => {
    setError(null)
    setValidation(null)
    if (tab === 'refuse') {
      if (!notes.trim()) {
        setValidation('Alasan penolakan wajib diisi.')
        return
      }
    } else {
      if (needsConsent && !consent) {
        setValidation('Persetujuan penanda tangan wajib dicentang sebelum menandatangani.')
        return
      }
      if (tab === 'draw' && !hasInk) {
        setValidation('Silakan gambar tanda tangan terlebih dahulu pada kanvas.')
        return
      }
      if (tab === 'upload' && !uploadFile) {
        setValidation('Pilih berkas gambar tanda tangan terlebih dahulu.')
        return
      }
    }
    setBusy(true)
    try {
      let image: Blob | File | null = null
      let captureMethod: SignatureCaptureMethod = 'NONE'
      if (tab === 'draw') {
        const pad = padRef.current
        if (!pad || pad.toData().length === 0) {
          setValidation('Silakan gambar tanda tangan terlebih dahulu pada kanvas.')
          return
        }
        const blob = dataUrlToBlob(pad.toDataURL('image/png'))
        if (blob.size > MAX_UPLOAD_BYTES) {
          setValidation('Ukuran gambar tanda tangan melebihi batas 512 KB. Gunakan goresan yang lebih ringkas.')
          return
        }
        image = blob
        captureMethod = 'DRAW'
      } else if (tab === 'upload' && uploadFile) {
        image = uploadFile
        captureMethod = 'UPLOAD'
      }
      const status = tab === 'refuse' ? 'REFUSED_TO_SIGN' : 'SIGNED'
      await documentsApi.recordSignature(snapshotId, {
        slot_key: slot.slot_key,
        signature_status: status,
        signing_mode: mode,
        capture_method: captureMethod,
        signer_name: signerName || undefined,
        signer_role: signerRole || undefined,
        consent_accepted: status === 'SIGNED' ? (needsConsent ? consent : true) : false,
        notes: notes.trim() || undefined,
        image,
      })
      onRecorded(status)
    } catch (err) {
      setError(extractErrorMessage(err, 'Gagal menyimpan tanda tangan dokumen'))
    } finally {
      setBusy(false)
    }
  }

  return (
    <div
      className="fixed inset-0 z-[90] flex items-start justify-center overflow-y-auto bg-slate-950/70 p-4 backdrop-blur-xs"
      role="dialog"
      aria-modal="true"
      aria-label="Tanda Tangan Dokumen"
      data-testid="signature-pad-modal"
    >
      <div className="my-4 flex w-full max-w-2xl flex-col overflow-hidden rounded-2xl border border-[var(--border-card)] bg-[var(--bg-surface)] shadow-2xl">
        <header className="flex shrink-0 items-start justify-between gap-3 border-b border-[var(--border-card)] px-5 py-4">
          <div className="min-w-0">
            <div className="flex flex-wrap items-center gap-2">
              <span className="flex h-8 w-8 items-center justify-center rounded-lg bg-[var(--primary-soft-bg)] text-[var(--primary-soft-text)]">
                <Signature className="h-4 w-4" />
              </span>
              <div className="min-w-0">
                <h2 className="truncate text-base font-bold text-[var(--text-primary)]">Tanda Tangan Dokumen</h2>
                <p className="mt-0.5 truncate text-xs text-[var(--text-secondary)]">
                  {slot.label}
                  {signerRole ? ` · ${signerRole}` : ''}
                </p>
              </div>
              <Badge tone={mode === 'SELF_DEVICE' ? 'primary' : 'warning'}>
                {signingModeLabel(mode)}
              </Badge>
            </div>
            <div className="mt-2 flex flex-wrap items-center gap-1.5 text-[11px] text-[var(--text-secondary)]">
              <span className="font-semibold text-[var(--text-primary)]">
                {signerName || 'Nama penanda tangan belum tersedia'}
              </span>
              <span>·</span>
              <span>
                {mode === 'SELF_DEVICE'
                  ? 'Anda menandatangani atas nama sendiri'
                  : `Merekam atas nama: ${signerName || 'penanda tangan terpilih'}`}
              </span>
            </div>
            <p className="mt-1 text-[11px] text-[var(--text-secondary)]">
              Tanda tangan ini hanya berlaku untuk 1 dokumen pada snapshot resmi ini dan tidak dapat digunakan ulang
              untuk dokumen lain.
            </p>
          </div>
          <button
            type="button"
            onClick={onClose}
            disabled={busy}
            className="rounded-lg p-1 text-[var(--text-secondary)] hover:bg-[var(--bg-muted)] disabled:opacity-50"
            aria-label="Tutup formulir tanda tangan"
            data-testid="signature-modal-close"
          >
            <X className="h-4 w-4" />
          </button>
        </header>

        <div className="min-h-0 flex-1 overflow-y-auto px-5 py-4">
          <div
            className="grid grid-cols-1 gap-1 rounded-xl border border-[var(--border-card)] bg-[var(--bg-muted)]/40 p-1 sm:grid-cols-3"
            role="tablist"
            aria-label="Metode tanda tangan"
          >
            <button
              type="button"
              role="tab"
              aria-selected={tab === 'draw'}
              data-testid="signature-tab-draw"
              onClick={() => handleTabChange('draw')}
              className={`flex items-center justify-center gap-1.5 rounded-lg px-3 py-2 text-xs font-semibold transition ${
                tab === 'draw'
                  ? 'bg-[var(--primary)] text-white shadow-sm'
                  : 'text-[var(--text-secondary)] hover:text-[var(--text-primary)]'
              }`}
            >
              <PenLine className="h-3.5 w-3.5" />
              Gambar Langsung
            </button>
            <button
              type="button"
              role="tab"
              aria-selected={tab === 'upload'}
              data-testid="signature-tab-upload"
              onClick={() => handleTabChange('upload')}
              className={`flex items-center justify-center gap-1.5 rounded-lg px-3 py-2 text-xs font-semibold transition ${
                tab === 'upload'
                  ? 'bg-[var(--primary)] text-white shadow-sm'
                  : 'text-[var(--text-secondary)] hover:text-[var(--text-primary)]'
              }`}
            >
              <ImageUp className="h-3.5 w-3.5" />
              Unggah Gambar
            </button>
            <button
              type="button"
              role="tab"
              aria-selected={tab === 'refuse'}
              data-testid="signature-tab-refuse"
              onClick={() => handleTabChange('refuse')}
              className={`flex items-center justify-center gap-1.5 rounded-lg px-3 py-2 text-xs font-semibold transition ${
                tab === 'refuse'
                  ? 'bg-rose-600 text-white shadow-sm'
                  : 'text-[var(--text-secondary)] hover:text-[var(--text-primary)]'
              }`}
            >
              <ShieldAlert className="h-3.5 w-3.5" />
              Menolak Menandatangani
            </button>
          </div>

          <div className="mt-4 space-y-3">
            {tab === 'draw' ? (
              <div data-testid="signature-draw-panel">
                <div className="mb-2 flex flex-wrap items-center justify-between gap-2">
                  <p className="text-xs font-semibold text-[var(--text-primary)]">Kanvas Tanda Tangan</p>
                  <div className="flex flex-wrap items-center gap-1.5">
                    <Button
                      variant="secondary"
                      disabled={!hasInk || busy}
                      onClick={undoStroke}
                      data-testid="signature-undo"
                    >
                      <Undo2 className="h-3.5 w-3.5" />
                      Urungkan
                    </Button>
                    <Button
                      variant="secondary"
                      disabled={!hasInk || busy}
                      onClick={clearCanvas}
                      data-testid="signature-clear"
                    >
                      <Eraser className="h-3.5 w-3.5" />
                      Bersihkan
                    </Button>
                  </div>
                </div>
                <div className="overflow-hidden rounded-xl border border-[var(--border-card)] bg-white">
                  <canvas
                    ref={canvasRef}
                    className="block h-[200px] w-full touch-none bg-white"
                    aria-label="Kanvas tanda tangan"
                    data-testid="signature-canvas"
                  />
                </div>
                <p className="mt-1.5 flex items-center gap-1.5 text-[10px] text-[var(--text-secondary)]">
                  <RotateCcw className="h-3 w-3" />
                  Gunakan mouse, pena, atau jari untuk menggambar tanda tangan pada kanvas di atas.
                </p>
              </div>
            ) : null}

            {tab === 'upload' ? (
              <div className="space-y-3" data-testid="signature-upload-panel">
                <div className="rounded-xl border border-dashed border-[var(--border-card)] bg-[var(--bg-muted)]/30 p-4">
                  <div className="flex flex-col items-center gap-2 text-center">
                    <span className="flex h-10 w-10 items-center justify-center rounded-full bg-[var(--primary-soft-bg)] text-[var(--primary-soft-text)]">
                      <Upload className="h-4 w-4" />
                    </span>
                    <div>
                      <p className="text-xs font-semibold text-[var(--text-primary)]">
                        Unggah Berkas Gambar Tanda Tangan
                      </p>
                      <p className="mt-0.5 text-[10px] text-[var(--text-secondary)]">
                        Format PNG, JPG, atau WebP. Ukuran maksimal 512 KB. Berkas SVG dan format lain akan ditolak.
                      </p>
                    </div>
                    <input
                      id="signature-upload-input"
                      type="file"
                      accept=".png,.jpg,.jpeg,.webp,image/png,image/jpeg,image/webp"
                      onChange={handleUploadChange}
                      disabled={busy}
                      className="block w-full max-w-sm cursor-pointer rounded-lg border border-[var(--border-card)] bg-[var(--bg-surface)] px-2 py-1.5 text-[11px] text-[var(--text-secondary)] file:mr-2 file:rounded-md file:border-0 file:bg-[var(--primary)] file:px-2.5 file:py-1 file:text-[10px] file:font-semibold file:text-white"
                      data-testid="signature-upload-input"
                    />
                  </div>
                </div>
                {uploadFile && uploadPreview ? (
                  <div className="rounded-xl border border-[var(--border-card)] bg-[var(--bg-muted)]/20 p-3">
                    <div className="flex flex-wrap items-center justify-between gap-2">
                      <div className="min-w-0">
                        <p className="truncate text-xs font-semibold text-[var(--text-primary)]">{uploadFile.name}</p>
                        <p className="text-[10px] text-[var(--text-secondary)]">
                          {formatFileSize(uploadFile.size)} · pratinjau gambar
                        </p>
                      </div>
                      <Button
                        variant="ghost"
                        disabled={busy}
                        onClick={clearUpload}
                        data-testid="signature-upload-clear"
                      >
                        <X className="h-3.5 w-3.5" />
                        Hapus Gambar
                      </Button>
                    </div>
                    <div className="mt-2 flex items-center justify-center rounded-lg border border-[var(--border-card)] bg-white p-3">
                      <img
                        src={uploadPreview}
                        alt="Pratinjau gambar tanda tangan"
                        className="max-h-32 max-w-full object-contain"
                        data-testid="signature-upload-preview"
                      />
                    </div>
                  </div>
                ) : null}
              </div>
            ) : null}

            {tab === 'refuse' ? (
              <div
                className="flex items-start gap-2 rounded-xl border border-rose-500/30 bg-rose-500/10 px-3 py-2.5 text-[11px] text-[var(--text-secondary)]"
                data-testid="signature-refuse-panel"
              >
                <ShieldAlert className="mt-0.5 h-4 w-4 shrink-0 text-rose-500" />
                <p>
                  Penanda tangan menolak menandatangani dokumen ini. Status tanda tangan akan terkunci sebagai{' '}
                  <span className="font-semibold text-[var(--text-primary)]">Menolak Menandatangani</span> dan alasan
                  penolakan wajib dicatat.
                </p>
              </div>
            ) : null}

            {tab !== 'refuse' && needsConsent ? (
              <label className="flex items-start gap-2 rounded-lg border border-[var(--border-card)] bg-[var(--bg-muted)]/30 px-3 py-2.5 text-[11px] text-[var(--text-secondary)]">
                <input
                  type="checkbox"
                  className="mt-0.5 h-3.5 w-3.5 accent-[var(--primary)]"
                  checked={consent}
                  onChange={(event) => setConsent(event.target.checked)}
                  disabled={busy}
                  data-testid="signature-consent"
                />
                <span>
                  {consentText ||
                    'Penanda tangan menyetujui pernyataan persetujuan dokumen ini dan memahami tanda tangan elektronik ini mengikat secara hukum.'}
                </span>
              </label>
            ) : null}

            <Field
              label={tab === 'refuse' ? 'Alasan Penolakan' : 'Catatan (opsional)'}
              required={tab === 'refuse'}
            >
              <TextArea
                rows={2}
                value={notes}
                onChange={(event) => setNotes(event.target.value)}
                disabled={busy}
                placeholder={
                  tab === 'refuse'
                    ? 'Tuliskan alasan penolakan penanda tangan...'
                    : 'Tambahkan catatan bila diperlukan...'
                }
                data-testid="signature-notes"
              />
            </Field>

            {validation ? (
              <p className="text-[11px] font-semibold text-rose-500" data-testid="signature-modal-validation">
                {validation}
              </p>
            ) : null}
            {error ? (
              <div data-testid="signature-modal-error">
                <Alert tone="error" onClose={() => setError(null)}>
                  {error}
                </Alert>
              </div>
            ) : null}
          </div>
        </div>

        <footer className="flex shrink-0 flex-wrap items-center justify-end gap-2 border-t border-[var(--border-card)] bg-[var(--bg-surface)] px-5 py-3">
          <Button variant="ghost" disabled={busy} onClick={onClose} data-testid="signature-cancel">
            Batal
          </Button>
          <Button
            variant={tab === 'refuse' ? 'danger' : 'primary'}
            disabled={busy}
            onClick={() => void submit()}
            data-testid="signature-submit"
          >
            {busy ? (
              <Loader2 className="h-3.5 w-3.5 animate-spin" />
            ) : tab === 'refuse' ? (
              <ShieldAlert className="h-3.5 w-3.5" />
            ) : (
              <Signature className="h-3.5 w-3.5" />
            )}
            {tab === 'refuse' ? 'Catat Penolakan' : 'Simpan Tanda Tangan'}
          </Button>
        </footer>
      </div>
    </div>
  )
}
