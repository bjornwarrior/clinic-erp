import { ImagePlus, Loader2, Trash2, Upload } from 'lucide-react'
import { useRef, useState, type ChangeEvent } from 'react'
import { apiClient, extractErrorMessage, type ApiEnvelope } from '../../api/client'
import { fileUrl } from '../../modules/hr/utils/fileUrl'
import { Field } from '../../modules/catalog/ui'

const MAX_EVIDENCE_BYTES = 5 * 1024 * 1024
const ALLOWED_EVIDENCE_TYPES = ['image/jpeg', 'image/png', 'image/webp']

interface EvidencePhotoUploaderProps {
  label?: string
  value: string
  onChange: (url: string) => void
  required?: boolean
  disabled?: boolean
  hint?: string
}

/**
 * Unggah foto bukti langsung dari perangkat (JPEG/PNG/WEBP, maks. 5MB),
 * mengikuti pola media uploader DESIGN.md §6.13: live preview, tombol pilih
 * foto, ambil foto dari kamera, ganti/hapus, tanpa input URL teks.
 */
export function EvidencePhotoUploader({
  label = 'Foto Bukti',
  value,
  onChange,
  required = false,
  disabled = false,
  hint,
}: EvidencePhotoUploaderProps) {
  const pickRef = useRef<HTMLInputElement>(null)
  const cameraRef = useRef<HTMLInputElement>(null)
  const [uploading, setUploading] = useState(false)
  const [error, setError] = useState<string | null>(null)

  const handleFile = async (event: ChangeEvent<HTMLInputElement>) => {
    const file = event.target.files?.[0]
    event.target.value = ''
    if (!file) return
    setError(null)
    if (file.size > MAX_EVIDENCE_BYTES) {
      setError('Ukuran foto maksimal 5MB. Pilih file yang lebih kecil.')
      return
    }
    if (!ALLOWED_EVIDENCE_TYPES.includes(file.type)) {
      setError('Format foto harus JPG, PNG, atau WEBP.')
      return
    }
    setUploading(true)
    try {
      const fd = new FormData()
      fd.append('file', file)
      const res = await apiClient.post<ApiEnvelope<{ url: string }>>('/uploads/evidence', fd)
      const url = res.data.data?.url
      if (!url) throw new Error('URL hasil unggahan tidak ditemukan')
      onChange(url)
    } catch (err) {
      setError(extractErrorMessage(err, 'Gagal mengunggah foto bukti. Coba lagi.'))
    } finally {
      setUploading(false)
    }
  }

  const previewSrc = value ? fileUrl(value) : ''

  return (
    <Field label={label} required={required}>
      <div className="space-y-2">
        {previewSrc ? (
          <div className="flex flex-wrap items-start gap-3">
            <img
              src={previewSrc}
              alt="Pratinjau foto bukti"
              className="h-24 w-24 rounded-xl border border-[var(--border-card)] object-cover"
            />
            {!disabled && (
              <div className="flex flex-wrap items-center gap-2">
                <button
                  type="button"
                  disabled={uploading}
                  onClick={() => pickRef.current?.click()}
                  className="inline-flex items-center gap-1.5 rounded-lg border border-[var(--border-card)] bg-white px-3 py-2 text-xs font-medium text-[var(--text-primary)] hover:border-[var(--primary)] disabled:opacity-50"
                >
                  <Upload className="h-3.5 w-3.5" />
                  Ganti
                </button>
                <button
                  type="button"
                  disabled={uploading}
                  onClick={() => {
                    setError(null)
                    onChange('')
                  }}
                  className="inline-flex items-center gap-1.5 rounded-lg border border-rose-500/30 px-3 py-2 text-xs font-medium text-rose-600 hover:bg-rose-500/10 disabled:opacity-50"
                >
                  <Trash2 className="h-3.5 w-3.5" />
                  Hapus
                </button>
              </div>
            )}
          </div>
        ) : (
          <div className="flex flex-wrap items-center gap-3">
            <div className="flex h-24 w-24 items-center justify-center rounded-xl border border-dashed border-[var(--border-card)] bg-[var(--bg-subtle)] text-[10px] text-[var(--text-secondary)]">
              Belum ada foto
            </div>
            {!disabled && (
              <div className="flex flex-wrap items-center gap-2">
                <button
                  type="button"
                  disabled={uploading}
                  onClick={() => pickRef.current?.click()}
                  className="inline-flex items-center gap-1.5 rounded-lg border border-[var(--border-card)] bg-white px-3 py-2 text-xs font-medium text-[var(--text-primary)] hover:border-[var(--primary)] disabled:opacity-50"
                >
                  <ImagePlus className="h-3.5 w-3.5" />
                  Pilih Foto
                </button>
                <button
                  type="button"
                  disabled={uploading}
                  onClick={() => cameraRef.current?.click()}
                  className="inline-flex items-center gap-1.5 rounded-lg border border-[var(--border-card)] bg-white px-3 py-2 text-xs font-medium text-[var(--text-primary)] hover:border-[var(--primary)] disabled:opacity-50"
                >
                  <ImagePlus className="h-3.5 w-3.5" />
                  Ambil Foto
                </button>
              </div>
            )}
          </div>
        )}

        {uploading && (
          <p className="inline-flex items-center gap-1.5 text-xs text-[var(--text-secondary)]">
            <Loader2 className="h-3.5 w-3.5 animate-spin" />
            Mengunggah...
          </p>
        )}
        {hint && !error && <p className="text-[10px] text-[var(--text-secondary)]">{hint}</p>}
        {error && <p className="text-xs font-semibold text-rose-600 dark:text-rose-400">{error}</p>}
        {!disabled && (
          <>
            <input
              ref={pickRef}
              type="file"
              accept="image/jpeg,image/png,image/webp"
              aria-label={`Pilih ${label}`}
              className="hidden"
              onChange={(event) => void handleFile(event)}
            />
            <input
              ref={cameraRef}
              type="file"
              accept="image/jpeg,image/png,image/webp"
              capture="environment"
              aria-label={`Ambil ${label}`}
              className="hidden"
              onChange={(event) => void handleFile(event)}
            />
          </>
        )}
      </div>
    </Field>
  )
}
