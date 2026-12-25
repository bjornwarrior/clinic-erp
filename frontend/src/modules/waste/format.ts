import type { BadgeTone } from '../catalog/ui'
import type { DecimalValue } from './types'

export function toNumber(value: DecimalValue | null | undefined): number {
  if (value === null || value === undefined || value === '') return 0
  const n = typeof value === 'number' ? value : Number(value)
  return Number.isFinite(n) ? n : 0
}

export function formatQty(value: DecimalValue | null | undefined): string {
  return new Intl.NumberFormat('id-ID', { maximumFractionDigits: 4 }).format(toNumber(value))
}

export function formatKg(value: DecimalValue | null | undefined): string {
  return `${formatQty(value)} kg`
}

export function formatRupiah(value: DecimalValue | null | undefined): string {
  if (value === null || value === undefined || Number.isNaN(Number(value))) return '-'
  return new Intl.NumberFormat('id-ID', {
    style: 'currency',
    currency: 'IDR',
    maximumFractionDigits: 0,
  }).format(toNumber(value))
}

export function formatDateID(value: string | null | undefined): string {
  if (!value) return '-'
  const date = new Date(value.length === 10 ? `${value}T00:00:00` : value)
  if (Number.isNaN(date.getTime())) return '-'
  return new Intl.DateTimeFormat('id-ID', { day: '2-digit', month: 'short', year: 'numeric' }).format(date)
}

export function formatDateTimeID(value: string | null | undefined): string {
  if (!value) return '-'
  const date = new Date(value)
  if (Number.isNaN(date.getTime())) return '-'
  return new Intl.DateTimeFormat('id-ID', { dateStyle: 'medium', timeStyle: 'short' }).format(date)
}

export function humanizeCode(raw?: string | null): string {
  if (!raw) return '-'
  return raw
    .trim()
    .replaceAll('_', ' ')
    .toLowerCase()
    .replace(/\b\w/g, (char) => char.toUpperCase())
}

export function labelOf(dict: Record<string, string>, value: string | null | undefined): string {
  if (!value) return '-'
  return dict[value] ?? humanizeCode(value)
}

export const WRITE_OFF_REASON_LABELS: Record<string, string> = {
  EXPIRED: 'Kedaluwarsa',
  DAMAGED_IN_STORAGE: 'Rusak di Penyimpanan',
  CONTAMINATED: 'Terkontaminasi',
  OPENED_VIAL_LEFTOVER: 'Sisa Vial Terbuka',
  RECALLED_NON_RETURNABLE: 'Penarikan Peredaran',
  OTHER: 'Alasan Lain',
}

export const WRITE_OFF_STATUS_LABELS: Record<string, string> = {
  DRAFT: 'Draf',
  SUBMITTED: 'Menunggu Persetujuan',
  APPROVED: 'Disetujui & Dimusnahkan',
  REJECTED: 'Ditolak',
  CANCELLED: 'Dibatalkan',
}

export const CLINICAL_STATUS_LABELS: Record<string, string> = {
  STORED_IN_TPS: 'Tersimpan di TPS',
  SCHEDULED_FOR_PICKUP: 'Dijadwalkan Angkut',
  HANDED_OVER: 'Diserahterimakan',
  CERTIFIED_DESTROYED: 'Sertifikat Dimusnahkan',
}

export const SOURCE_TYPE_LABELS: Record<string, string> = {
  STOCK_WRITE_OFF: 'Pemusnahan Stok',
  CLINICAL_TREATMENT: 'Tindakan Klinis',
  MANUAL_TPS_ENTRY: 'Input Manual TPS',
  EMPTY_VIAL_COLLECTION: 'Pengumpulan Vial Bekas',
  DEVICE_RETIREMENT: 'Pensiun Perangkat / E-Waste',
}

export const CONTAINER_TYPE_LABELS: Record<string, string> = {
  KANTONG_KUNING: 'Kantong Plastik Kuning Medis',
  SAFETY_BOX: 'Safety Box Benda Tajam',
  JERIGEN_KIMIA: 'Jerigen Limbah Kimia',
  KONTAINER_TERTUTUP: 'Kontainer Tertutup Vials',
}

export const MANIFEST_STATUS_LABELS: Record<string, string> = {
  DRAFT: 'Draf',
  HANDED_OVER: 'Diserahterimakan',
  CERTIFIED_DESTROYED: 'Sertifikat Pemusnahan Terbit',
  CANCELLED: 'Dibatalkan',
}

export const ITEM_TYPE_LABELS: Record<string, string> = {
  PRODUCT: 'Produk',
  INGREDIENT: 'Bahan Baku',
}

export const ENTITY_TYPE_LABELS: Record<string, string> = {
  STOCK_WRITE_OFF: 'Pemusnahan Stok',
  CLINICAL_WASTE_LOG: 'Buku TPS Limbah',
  WASTE_MANIFEST: 'Manifest Pengangkutan B3',
  EMPTY_CONTAINER_RECONCILIATION: 'Rekonsiliasi Vial Bekas',
  WASTE_TYPE: 'Jenis Limbah B3',
}

export const WASTE_ACTION_LABELS: Record<string, string> = {
  CREATE: 'Dibuat',
  UPDATE: 'Diubah',
  DELETE: 'Dihapus',
  SUBMIT: 'Diajukan',
  APPROVE: 'Disetujui',
  REJECT: 'Ditolak',
  CANCEL: 'Dibatalkan',
  HANDOVER: 'Serah Terima',
  CERTIFY: 'Sertifikat Terbit',
}

export function writeOffStatusTone(status: string): BadgeTone {
  switch (status) {
    case 'APPROVED':
      return 'success'
    case 'SUBMITTED':
      return 'warning'
    case 'REJECTED':
      return 'danger'
    case 'CANCELLED':
      return 'neutral'
    default:
      return 'info'
  }
}

export function clinicalStatusTone(status: string, daysRemaining: number): BadgeTone {
  if (status === 'HANDED_OVER' || status === 'CERTIFIED_DESTROYED') return 'success'
  if (status === 'SCHEDULED_FOR_PICKUP') return 'info'
  if (daysRemaining <= 0) return 'danger'
  if (daysRemaining <= 3) return 'warning'
  return 'success'
}

export function manifestStatusTone(status: string): BadgeTone {
  switch (status) {
    case 'CERTIFIED_DESTROYED':
      return 'success'
    case 'HANDED_OVER':
      return 'info'
    case 'CANCELLED':
      return 'neutral'
    default:
      return 'warning'
  }
}

export function entityTone(entityType: string): BadgeTone {
  switch (entityType) {
    case 'STOCK_WRITE_OFF':
      return 'warning'
    case 'CLINICAL_WASTE_LOG':
      return 'success'
    case 'WASTE_MANIFEST':
      return 'info'
    case 'EMPTY_CONTAINER_RECONCILIATION':
      return 'primary'
    default:
      return 'neutral'
  }
}

export function actionTone(action: string): BadgeTone {
  switch (action) {
    case 'CREATE':
    case 'APPROVE':
    case 'CERTIFY':
    case 'HANDOVER':
      return 'success'
    case 'REJECT':
    case 'DELETE':
    case 'CANCEL':
      return 'danger'
    case 'SUBMIT':
    case 'UPDATE':
      return 'warning'
    default:
      return 'info'
  }
}

export const FIELD_LABELS: Record<string, string> = {
  status: 'Status',
  document_number: 'Nomor Dokumen',
  batch_number: 'Nomor Batch',
  item_name: 'Nama Item',
  item_code: 'Kode Item',
  item_count: 'Jumlah Baris',
  item_type: 'Jenis Item',
  write_off_reason: 'Alasan Pemusnahan',
  reason_notes: 'Catatan Alasan',
  rejection_reason: 'Alasan Penolakan',
  total_cost_of_goods_sold_loss: 'Total Kerugian Persediaan',
  total_estimated_weight_kilogram: 'Perkiraan Berat Limbah',
  total_weight_kilogram: 'Total Berat Limbah',
  weight_kilogram: 'Berat Limbah',
  container_count: 'Jumlah Kemasan',
  container_type: 'Jenis Kemasan',
  source_type: 'Sumber Timbulan',
  storage_location_code: 'Lokasi Penyimpanan TPS',
  festronik_manifest_number: 'Nomor Manifest Festronik',
  vehicle_plate_number: 'Nomor Polisi Kendaraan',
  driver_name: 'Nama Pengemudi',
  internal_witness_name: 'Nama Saksi Internal',
  destruction_certificate_number: 'Nomor Sertifikat Pemusnahan',
  expected_consumed_quantity: 'Pemakaian Seharusnya',
  returned_empty_quantity: 'Vial Kosong Kembali',
  variance_quantity: 'Selisih',
  discrepancy_notes: 'Catatan Investigasi',
  code: 'Kode',
  name: 'Nama',
  kode: 'Kode',
  nama: 'Nama',
  waste_class: 'Kelas Limbah',
  hazard_classification: 'Klasifikasi Bahaya',
  max_storage_days: 'Maksimal Hari Simpan',
  default_unit_code: 'Satuan Default',
  handling_instructions: 'Instruksi Penanganan',
  is_active: 'Status Aktif',
  maksimal_hari_simpan: 'Maksimal Hari Simpan',
  aktif: 'Status Aktif',
  stock_movement_number: 'Nomor Mutasi Stok',
  clinical_waste_log_number: 'Nomor Buku TPS',
}

export function auditKeyLabel(key: string): string {
  if (FIELD_LABELS[key]) return FIELD_LABELS[key]
  return humanizeCode(key)
}

export function auditEntries(values: Record<string, unknown> | null | undefined): Array<[string, unknown]> {
  if (!values) return []
  return Object.entries(values).filter(([key, value]) => {
    if (value === null || value === undefined || value === '') return false
    if (key.endsWith('_id') || key === 'id') return false
    return true
  })
}

export function formatAuditValue(value: unknown, key?: string): string {
  if (value === null || value === undefined || value === '') return '—'
  if (typeof value === 'boolean') return value ? 'Ya' : 'Tidak'
  if (typeof value === 'number') {
    if (key && (key.includes('loss') || key.includes('cost') || key.includes('amount'))) return formatRupiah(value)
    return new Intl.NumberFormat('id-ID', { maximumFractionDigits: 4 }).format(value)
  }
  if (typeof value === 'string') {
    if (/^\d{4}-\d{2}-\d{2}T/.test(value)) return formatDateTimeID(value)
    if (/^\d{4}-\d{2}-\d{2}$/.test(value)) return formatDateID(value)
    if (key && (key.includes('loss') || key.includes('cost') || key.includes('amount')) && /^-?\d+(\.\d+)?$/.test(value)) {
      return formatRupiah(Number(value))
    }
    if (key === 'status' && WRITE_OFF_STATUS_LABELS[value]) return WRITE_OFF_STATUS_LABELS[value]
    return value.replaceAll('_', ' ')
  }
  if (Array.isArray(value)) return `${value.length} baris`
  if (typeof value === 'object') return `${Object.keys(value as Record<string, unknown>).length} atribut`
  return String(value)
}
