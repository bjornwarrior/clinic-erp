export const SIGNER_SOURCE_LABELS: Record<string, string> = {
  CREATOR: 'Pembuat Dokumen',
  APPROVER: 'Penyetuju',
  VENDOR: 'Pihak Vendor',
  COURIER: 'Kurir',
  AUDITOR: 'Auditor',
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

export const SIGNING_MODE_LABELS: Record<string, string> = {
  SELF_DEVICE: 'Perangkat Sendiri',
  SHARED_DEVICE: 'Perangkat Bersama',
}

export const SIGNATURE_STATUS_LABELS: Record<string, string> = {
  PENDING: 'Menunggu',
  SIGNED: 'Ditandatangani',
  REFUSED_TO_SIGN: 'Menolak Menandatangani',
}

export const DOCUMENT_MODULE_LABELS: Record<string, string> = {
  accounting: 'Akuntansi',
  attendance: 'Kehadiran',
  delivery: 'Pengiriman',
  hr: 'Kepegawaian',
  inventory: 'Inventaris',
  master: 'Master Data',
  pos: 'Kasir',
  purchasing: 'Pengadaan',
  waste: 'Limbah Medis',
}

export const DOCUMENT_TYPE_OPTIONS = [
  { value: 'ATTENDANCE_PERMIT', label: 'Formulir Izin Terlambat & Pulang Cepat', module: 'attendance' },
  { value: 'LEAVE_REQUEST', label: 'Formulir Pengajuan Cuti & Izin', module: 'attendance' },
  { value: 'DELIVERY_SHIPMENT', label: 'Surat Jalan Pengiriman', module: 'delivery' },
  { value: 'OFFBOARDING_CLEARANCE', label: 'Berita Acara Exit Clearance & Serah Terima', module: 'hr' },
  { value: 'EMPLOYEE_APPRAISAL', label: 'Formulir Evaluasi Kinerja (Appraisal)', module: 'hr' },
  { value: 'EMPLOYEE_PROFILE', label: 'Profil & Biodata Karyawan', module: 'hr' },
  { value: 'DISCIPLINARY_LETTER', label: 'Surat Disipliner / Peringatan', module: 'hr' },
  { value: 'EXPERIENCE_CERTIFICATE', label: 'Surat Keterangan Kerja / Paklaring', module: 'hr' },
  { value: 'TERMINATION_LETTER', label: 'Surat Pemutusan Hubungan Kerja / Resign', module: 'hr' },
  { value: 'ITEM_REQUEST', label: 'Permintaan Barang Cabang', module: 'inventory' },
  { value: 'STOCK_TRANSFER', label: 'Surat Transfer / Item Transit', module: 'inventory' },
  { value: 'JOURNAL_ENTRY', label: 'Bukti Jurnal Umum (JE)', module: 'accounting' },
  { value: 'CATALOG_PRICE_LIST', label: 'Daftar Harga & Ringkasan Katalog SKU', module: 'master' },
  { value: 'CATALOG_SKU_SHEET', label: 'Lembar Detail SKU, Bahan Pakai & Harga', module: 'master' },
  { value: 'VENDOR_BILL_PAYMENT', label: 'Bukti Pembayaran Faktur (BP)', module: 'purchasing' },
  { value: 'GOODS_RECEIPT', label: 'Bukti Penerimaan Barang (GRN)', module: 'purchasing' },
  { value: 'VENDOR_BILL_FREIGHT', label: 'Faktur Jasa Ekspedisi', module: 'purchasing' },
  { value: 'VENDOR_BILL_GOODS', label: 'Faktur Pemasok (Barang)', module: 'purchasing' },
  { value: 'DEBIT_NOTE', label: 'Nota Debit / Retur Pembelian', module: 'purchasing' },
  { value: 'PURCHASE_REQUEST', label: 'Permintaan Pembelian (PR)', module: 'purchasing' },
  { value: 'PURCHASE_ORDER', label: 'Pesanan Pembelian (PO)', module: 'purchasing' },
  { value: 'STOCK_WRITE_OFF', label: 'Berita Acara Pemusnahan Stok', module: 'waste' },
]

export function signingModeLabel(value: string | null | undefined): string {
  if (!value) return ''
  return SIGNING_MODE_LABELS[value.toUpperCase()] ?? value.replaceAll('_', ' ')
}

export function signatureStatusLabel(value: string | null | undefined): string {
  if (!value) return 'Belum ditandatangani'
  return SIGNATURE_STATUS_LABELS[value.toUpperCase()] ?? value.replaceAll('_', ' ')
}

export function documentModuleLabel(value: string | null | undefined): string {
  if (!value) return '-'
  const key = value.toLowerCase()
  if (DOCUMENT_MODULE_LABELS[key]) return DOCUMENT_MODULE_LABELS[key]
  return key
    .split(/[_\s]+/)
    .filter(Boolean)
    .map((part) => part.charAt(0).toUpperCase() + part.slice(1))
    .join(' ')
}
