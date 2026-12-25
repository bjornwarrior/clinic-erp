export const SIGNER_SOURCE_LABELS: Record<string, string> = {
  CREATOR: 'Pembuat Dokumen',
  APPROVER: 'Penyetuju',
  VENDOR: 'Pihak Vendor',
  COURIER: 'Kurir',
  RECEIVER: 'Penerima Barang',
  EMPLOYEE: 'Karyawan',
  SUPERVISOR: 'Atasan',
  HRD: 'Tim HRD',
  WITNESS: 'Saksi',
  PATIENT: 'Pasien',
  MANUAL: 'Diisi Manual',
}

export const SIGNER_SOURCE_OPTIONS = Object.entries(SIGNER_SOURCE_LABELS).map(([value, label]) => ({
  value,
  label,
}))

export const PAPER_SIZE_OPTIONS = [
  { value: 'A4', label: 'A4' },
  { value: 'A5', label: 'A5' },
  { value: '80mm', label: 'Struk 80 mm' },
]

export const ORIENTATION_OPTIONS = [
  { value: 'portrait', label: 'Potret' },
  { value: 'landscape', label: 'Lanskap' },
]

export const VERIFICATION_STATUS_LABELS: Record<string, string> = {
  ACTIVE: 'Asli & Tercatat',
  REVOKED: 'Telah Dibatalkan',
  SUPERSEDED: 'Telah Digantikan',
}

export const MASKING_POLICY_LABELS: Record<string, string> = {
  NONE: 'Tanpa Verifikasi Publik',
  STANDARD: 'Ringkasan Standar',
  VENDOR_BILL_SUMMARY: 'Ringkasan Faktur',
  MINIMAL_LETTER: 'Minimal (Surat Resmi)',
}

export const DEFAULT_RENDER_MODE_LABELS: Record<string, string> = {
  LIVE: 'Tampilan Langsung',
  SNAPSHOT: 'Snapshot Resmi',
}

export function signerSourceLabel(value: string | null | undefined): string {
  if (!value) return 'Diisi Manual'
  return SIGNER_SOURCE_LABELS[value.toUpperCase()] ?? 'Diisi Manual'
}

export function verificationStatusLabel(value: string | null | undefined): string {
  if (!value) return 'Tidak Diketahui'
  return VERIFICATION_STATUS_LABELS[value.toUpperCase()] ?? 'Tidak Diketahui'
}

export function renderModeLabel(value: string | null | undefined): string {
  if (!value) return 'Tampilan Langsung'
  return DEFAULT_RENDER_MODE_LABELS[value.toUpperCase()] ?? 'Tampilan Langsung'
}

export function maskingPolicyLabel(value: string | null | undefined): string {
  if (!value) return 'Tanpa Verifikasi Publik'
  return MASKING_POLICY_LABELS[value.toUpperCase()] ?? 'Tanpa Verifikasi Publik'
}

export function templateScopeLabel(template: {
  company_id: number | null
  company_name?: string | null
  outlet_id: number | null
  outlet_name?: string | null
  is_system: boolean
}): string {
  if (template.is_system) return 'Global (Bawaan Sistem)'
  if (template.outlet_id !== null) {
    return `Cabang ${template.outlet_name || 'Terpilih'}`
  }
  if (template.company_id !== null) {
    return `Perusahaan ${template.company_name || 'Terpilih'}`
  }
  return 'Global (Kustom)'
}

export function safeText(value: string | null | undefined): string {
  if (!value) return ''
  return value
    .replaceAll('&lt;', '<')
    .replaceAll('&gt;', '>')
    .replaceAll('&quot;', '"')
    .replaceAll('&#39;', "'")
}

export function humanizeKey(value: string | null | undefined): string {
  if (!value) return '-'
  return value
    .replaceAll('_', ' ')
    .toLowerCase()
    .split(/\s+/)
    .filter(Boolean)
    .map((part) => part.charAt(0).toUpperCase() + part.slice(1))
    .join(' ')
}

export function formatCellValue(value: unknown): string {
  if (value === null || value === undefined || value === '') return '-'
  if (typeof value === 'number') {
    return new Intl.NumberFormat('id-ID', { maximumFractionDigits: 4 }).format(value)
  }
  if (typeof value === 'boolean') return value ? 'Ya' : 'Tidak'
  if (typeof value === 'object') return '-'
  return String(value)
}
