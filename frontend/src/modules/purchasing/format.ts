import type { BadgeTone } from '../catalog/ui'
import { decimalNumber } from './api'
import type { DecimalValue } from './types'

export function toNumber(value: DecimalValue | null | undefined): number {
  return decimalNumber(value)
}

export function formatQty(value: DecimalValue | null | undefined): string {
  return new Intl.NumberFormat('id-ID', { maximumFractionDigits: 4 }).format(toNumber(value))
}

export function formatPct(value: DecimalValue | null | undefined): string {
  return `${new Intl.NumberFormat('id-ID', { maximumFractionDigits: 2 }).format(toNumber(value))}%`
}

/** Tanggal hari ini pada zona waktu lokal dalam format YYYY-MM-DD (untuk atribut `min`). */
export function todayISO(): string {
  const now = new Date()
  const local = new Date(now.getTime() - now.getTimezoneOffset() * 60_000)
  return local.toISOString().slice(0, 10)
}

export function formatDateID(value: string | null | undefined): string {
  if (!value) return '-'
  const date = new Date(value)
  if (Number.isNaN(date.getTime())) return '-'
  return new Intl.DateTimeFormat('id-ID', { day: '2-digit', month: 'short', year: 'numeric' }).format(date)
}

export function formatDateTimeID(value: string | null | undefined): string {
  if (!value) return '-'
  const date = new Date(value)
  if (Number.isNaN(date.getTime())) return '-'
  return new Intl.DateTimeFormat('id-ID', {
    day: '2-digit',
    month: 'short',
    year: 'numeric',
    hour: '2-digit',
    minute: '2-digit',
  }).format(date)
}

/** Waktu audit operasional dengan penanda zona waktu WIB. */
export function formatDateTimeWIB(value: string | null | undefined): string {
  const formatted = formatDateTimeID(value)
  return formatted === '-' ? '-' : `${formatted} WIB`
}

// --- Kamus status & aksi ----------------------------------------------------

const REQUEST_STATUS: Record<string, { label: string; tone: BadgeTone }> = {
  DRAFT: { label: 'Draf', tone: 'neutral' },
  SUBMITTED: { label: 'Menunggu Persetujuan', tone: 'warning' },
  APPROVED: { label: 'Disetujui', tone: 'success' },
  PARTIALLY_ORDERED: { label: 'Dipesan Sebagian', tone: 'info' },
  ORDERED: { label: 'Sudah Dipesan', tone: 'primary' },
  REJECTED: { label: 'Ditolak', tone: 'danger' },
  CANCELLED: { label: 'Dibatalkan', tone: 'neutral' },
}

const ORDER_STATUS: Record<string, { label: string; tone: BadgeTone }> = {
  DRAFT: { label: 'Draf', tone: 'neutral' },
  SUBMITTED: { label: 'Menunggu Persetujuan', tone: 'warning' },
  APPROVED: { label: 'Disetujui', tone: 'success' },
  PARTIALLY_RECEIVED: { label: 'Diterima Sebagian', tone: 'info' },
  RECEIVED: { label: 'Diterima Penuh', tone: 'success' },
  CANCELLED: { label: 'Dibatalkan', tone: 'neutral' },
  CLOSED: { label: 'Ditutup', tone: 'neutral' },
}

const RECEIPT_STATUS: Record<string, { label: string; tone: BadgeTone }> = {
  DRAFT: { label: 'Draf', tone: 'neutral' },
  RECEIVED: { label: 'Diterima', tone: 'success' },
  INSPECTED: { label: 'Diperiksa', tone: 'info' },
  RETURNED_PARTIAL: { label: 'Retur Sebagian', tone: 'warning' },
  CANCELLED: { label: 'Dibatalkan', tone: 'neutral' },
}

const BILL_PAYMENT_STATUS: Record<string, { label: string; tone: BadgeTone }> = {
  UNPAID: { label: 'Belum Lunas', tone: 'warning' },
  PARTIALLY_PAID: { label: 'Dibayar Sebagian', tone: 'info' },
  PAID: { label: 'Lunas', tone: 'success' },
  CANCELLED: { label: 'Dibatalkan', tone: 'neutral' },
}

const PAYMENT_RECORD_STATUS: Record<string, { label: string; tone: BadgeTone }> = {
  POSTED: { label: 'Tercatat', tone: 'success' },
  VOIDED: { label: 'Dibatalkan', tone: 'neutral' },
}

const MATCH_STATUS: Record<string, { label: string; tone: BadgeTone }> = {
  FREIGHT: { label: 'Faktur Ekspedisi', tone: 'info' },
  PENDING: { label: 'Menunggu Verifikasi', tone: 'warning' },
  MATCHED: { label: 'Sesuai (Three-Way Match)', tone: 'success' },
  DISCREPANCY: { label: 'Selisih Ditemukan', tone: 'danger' },
  FORCE_APPROVED: { label: 'Disetujui Paksa', tone: 'primary' },
  REJECTED: { label: 'Ditolak', tone: 'neutral' },
}

const DEBIT_NOTE_STATUS: Record<string, { label: string; tone: BadgeTone }> = {
  DRAFT: { label: 'Draf Retur', tone: 'neutral' },
  ISSUED_TO_VENDOR: { label: 'Menunggu Konfirmasi Vendor', tone: 'warning' },
  ACCEPTED_BY_VENDOR: { label: 'Disetujui Vendor', tone: 'success' },
  DISPUTED: { label: 'Sengketa', tone: 'warning' },
  REJECTED_BY_VENDOR: { label: 'Ditolak Vendor', tone: 'danger' },
  REFUNDED: { label: 'Sudah Dikembalikan', tone: 'primary' },
  CANCELLED: { label: 'Dibatalkan', tone: 'neutral' },
}

export const RETURN_REASON_LABELS: Record<string, string> = {
  DAMAGED_GOODS: 'Barang Rusak',
  WRONG_ITEM: 'Salah Kirim',
  OVER_BILLED: 'Kelebihan Tagih',
  EXPIRED: 'Kedaluwarsa',
  OTHER: 'Lainnya',
}

export function debitNoteStatusLabel(status: string): string {
  return DEBIT_NOTE_STATUS[status]?.label ?? status.replaceAll('_', ' ')
}
export function debitNoteStatusTone(status: string): BadgeTone {
  return DEBIT_NOTE_STATUS[status]?.tone ?? 'neutral'
}

export function requestStatusLabel(status: string): string {
  return REQUEST_STATUS[status]?.label ?? status
}
export function requestStatusTone(status: string): BadgeTone {
  return REQUEST_STATUS[status]?.tone ?? 'neutral'
}
export function orderStatusLabel(status: string): string {
  return ORDER_STATUS[status]?.label ?? status
}
export function orderStatusTone(status: string): BadgeTone {
  return ORDER_STATUS[status]?.tone ?? 'neutral'
}
export function receiptStatusLabel(status: string): string {
  return RECEIPT_STATUS[status]?.label ?? status
}
export function receiptStatusTone(status: string): BadgeTone {
  return RECEIPT_STATUS[status]?.tone ?? 'neutral'
}
export function billPaymentStatusLabel(status: string): string {
  return BILL_PAYMENT_STATUS[status]?.label ?? status.replaceAll('_', ' ')
}
export function billPaymentStatusTone(status: string): BadgeTone {
  return BILL_PAYMENT_STATUS[status]?.tone ?? 'neutral'
}
export function paymentRecordStatusLabel(status: string): string {
  return PAYMENT_RECORD_STATUS[status]?.label ?? status.replaceAll('_', ' ')
}
export function paymentRecordStatusTone(status: string): BadgeTone {
  return PAYMENT_RECORD_STATUS[status]?.tone ?? 'neutral'
}
const BILL_TYPE: Record<string, { label: string; tone: BadgeTone }> = {
  GOODS: { label: 'Faktur Barang', tone: 'neutral' },
  FREIGHT: { label: 'Faktur Ekspedisi', tone: 'info' },
}

export function billTypeLabel(value: string | null | undefined): string {
  return BILL_TYPE[value ?? 'GOODS']?.label ?? (value ?? 'GOODS').replaceAll('_', ' ')
}
export function billTypeTone(value: string | null | undefined): BadgeTone {
  return BILL_TYPE[value ?? 'GOODS']?.tone ?? 'neutral'
}
export function matchStatusLabel(status: string): string {
  return MATCH_STATUS[status]?.label ?? status.replaceAll('_', ' ')
}
export function matchStatusTone(status: string): BadgeTone {
  return MATCH_STATUS[status]?.tone ?? 'neutral'
}

export const PURPOSE_LABELS: Record<string, string> = {
  STOCK_REPLENISHMENT: 'Pengisian Ulang Stok',
  OUTLET_REQUISITION: 'Permintaan Cabang',
  PROJECT: 'Proyek',
  MAINTENANCE: 'Perawatan',
  OTHER: 'Lainnya',
}

export const URGENCY_LABELS: Record<string, string> = {
  NORMAL: 'Normal',
  URGENT: 'Mendesak',
  EMERGENCY: 'Darurat',
}

export const PRIORITY_LABELS: Record<string, string> = {
  LOW: 'Rendah',
  MEDIUM: 'Sedang',
  HIGH: 'Tinggi',
  CRITICAL: 'Kritis',
}

export const ALLOCATION_LABELS: Record<string, string> = {
  BY_VOLUME: 'Berdasarkan Volume',
  BY_WEIGHT: 'Berdasarkan Berat',
  BY_QUANTITY: 'Berdasarkan Kuantitas',
  BY_VALUE: 'Berdasarkan Nilai',
}

export const PAID_BY_LABELS: Record<string, string> = {
  BUYER: 'Ditanggung Pembeli',
  SUPPLIER: 'Ditanggung Pemasok',
  SHARED: 'Ditanggung Bersama',
}

export const ACTION_LABELS: Record<string, string> = {
  CREATED: 'Dibuat',
  UPDATED: 'Diubah',
  SUBMITTED: 'Diajukan',
  APPROVED: 'Disetujui',
  REJECTED: 'Ditolak',
  CANCELLED: 'Dibatalkan',
  POSTED: 'Diposting',
  CLOSED: 'Ditutup',
  MATCHED: 'Sesuai Pencocokan',
  REMATCHED: 'Dicocokkan Ulang',
  DISCREPANCY: 'Selisih Ditemukan',
  FORCE_APPROVED: 'Disetujui Paksa',
  ISSUED_TO_VENDOR: 'Diterbitkan ke Vendor',
  ACCEPTED_BY_VENDOR: 'Disetujui Vendor',
  PAYMENT_RECORDED: 'Pembayaran Dicatat',
  PAYMENT_VOIDED: 'Pembayaran Dibatalkan',
}

export const ENTITY_LABELS: Record<string, string> = {
  PURCHASE_REQUEST: 'Permintaan Pembelian',
  PURCHASE_ORDER: 'Pesanan Pembelian',
  GOODS_RECEIPT: 'Penerimaan Barang',
  VENDOR_BILL: 'Faktur Pemasok',
  DEBIT_NOTE: 'Nota Debit / Retur',
  VENDOR_BILL_PAYMENT: 'Pembayaran Faktur Pemasok',
  ITEM_BATCH: 'Batch Item',
}

export function labelOf(dictionary: Record<string, string>, value: string | null | undefined): string {
  if (!value) return '-'
  return dictionary[value] ?? value.replaceAll('_', ' ')
}

// Field dictionary for human-readable audit comparison (no raw snake_case).
export const FIELD_LABELS: Record<string, string> = {
  status: 'Status',
  purpose: 'Tujuan',
  urgency: 'Urgensi',
  priority: 'Prioritas',
  item_count: 'Jumlah Item',
  total_amount: 'Total Nilai',
  shipping_cost: 'Ongkos Kirim',
  cost_allocation_method: 'Metode Alokasi Biaya',
  purchase_order_number: 'Nomor Pesanan Pembelian',
  purchase_request_count: 'Jumlah PR Terkait',
  rejection_reason: 'Alasan Penolakan',
  quantity_accepted: 'Kuantitas Diterima Baik',
  batch_id: 'Batch',
  item_type: 'Jenis Item',
  approval_level: 'Tingkat Persetujuan',
  vendor_id: 'Pemasok',
  document_number: 'Nomor Dokumen',
  batch_number: 'Nomor Batch',
  item_name: 'Nama Item',
  item_code: 'Kode Item',
  vendor_name: 'Nama Pemasok',
  vendor_invoice_number: 'Nomor Faktur Pemasok',
  match_status: 'Status Pencocokan',
  bill_type: 'Jenis Faktur',
  shipment_count: 'Jumlah Pengiriman',
  shipment_numbers: 'Nomor Surat Jalan',
  total_accrued_amount: 'Total Akrual Ongkos Kirim',
  variance_amount: 'Selisih Akrual',
  cancel_reason: 'Alasan Pembatalan',
  payment_status: 'Status Pembayaran',
  due_date: 'Jatuh Tempo',
  bill_date: 'Tanggal Faktur',
  price_variance_amount: 'Selisih Harga',
  quantity_variance: 'Selisih Kuantitas',
  discrepancy_notes: 'Catatan Selisih',
  subtotal_amount: 'Subtotal',
  tax_amount: 'Pajak',
  shipping_fee_amount: 'Ongkos Kirim',
  credited_amount: 'Nilai Dikreditkan',
  return_reason: 'Alasan Retur',
  goods_receipt_number: 'Nomor Penerimaan (GRN)',
  vendor_bill_number: 'Nomor Faktur Pemasok',
  quantity_returned: 'Kuantitas Diretur',
  bill_credited: 'Tagihan Dikreditkan',
  stock_reduced: 'Stok Dikurangi',
  physical_items: 'Item Fisik',
}

export function fieldLabel(key: string): string {
  if (FIELD_LABELS[key]) return FIELD_LABELS[key]
  return key
    .replaceAll('_', ' ')
    .replace(/\b\w/g, (char) => char.toUpperCase())
}

// --- Perbandingan audit -----------------------------------------------------

const MONEY_KEYS = new Set([
  'total_amount',
  'subtotal_amount',
  'tax_amount',
  'shipping_cost',
  'shipping_fee_amount',
  'total_accrued_amount',
  'variance_amount',
  'credited_amount',
  'price_variance_amount',
  'unit_price',
  'unit_cost',
])

export function auditKeyLabel(key: string): string {
  return fieldLabel(key)
}

export function auditEntries(values: Record<string, unknown> | null | undefined): Array<[string, unknown]> {
  if (!values) return []
  return Object.entries(values).filter(([key, value]) => {
    if (value === null || value === undefined || value === '') return false
    // UUID/foreign key mentah tidak pernah ditampilkan di UI audit.
    if (key.endsWith('_id') || key === 'id') return false
    return true
  })
}

export function formatAuditValue(value: unknown, key?: string): string {
  if (value === null || value === undefined || value === '') return '—'
  if (typeof value === 'boolean') return value ? 'Ya' : 'Tidak'
  if (typeof value === 'number') {
    if (key && MONEY_KEYS.has(key)) return formatCurrency(value)
    return new Intl.NumberFormat('id-ID', { maximumFractionDigits: 4 }).format(value)
  }
  if (typeof value === 'string') {
    if (/^\d{4}-\d{2}-\d{2}T/.test(value)) {
      const parsed = new Date(value)
      if (!Number.isNaN(parsed.getTime())) return formatDateTimeID(value)
    }
    if (/^\d{4}-\d{2}-\d{2}$/.test(value)) {
      const parsed = new Date(`${value}T00:00:00`)
      if (!Number.isNaN(parsed.getTime())) return formatDateID(value)
    }
    if (key && MONEY_KEYS.has(key) && /^-?\d+(\.\d+)?$/.test(value)) {
      return formatCurrency(Number(value))
    }
    return value
  }
  if (Array.isArray(value)) return `${value.length} baris`
  if (typeof value === 'object') return `${Object.keys(value as Record<string, unknown>).length} atribut`
  return String(value)
}

function formatCurrency(value: number): string {
  return new Intl.NumberFormat('id-ID', {
    style: 'currency',
    currency: 'IDR',
    maximumFractionDigits: 0,
  }).format(value)
}

// --- Sprint 3.3: Diskon Vendor ----------------------------------------------

export const DISCOUNT_CATEGORY_LABEL: Record<string, string> = {
  ITEM_LINE_DISCOUNT: 'Diskon per Baris Item',
  MINIMUM_QUANTITY_TIER: 'Diskon Bertingkat Kuantitas',
  MINIMUM_ORDER_AMOUNT: 'Diskon Nilai Pesanan Minimum',
  EARLY_PAYMENT_TERM: 'Diskon Pembayaran Cepat',
}

export const DISCOUNT_VALUE_TYPE_LABEL: Record<string, string> = {
  PERCENTAGE: 'Persentase',
  FIXED_AMOUNT: 'Nominal Tetap',
}

export function discountCategoryLabel(value: string | null | undefined): string {
  if (!value) return '-'
  return DISCOUNT_CATEGORY_LABEL[value] ?? value.replaceAll('_', ' ')
}
