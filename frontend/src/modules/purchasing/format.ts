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
}

export const ENTITY_LABELS: Record<string, string> = {
  PURCHASE_REQUEST: 'Permintaan Pembelian',
  PURCHASE_ORDER: 'Pesanan Pembelian',
  GOODS_RECEIPT: 'Penerimaan Barang',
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
}

export function fieldLabel(key: string): string {
  if (FIELD_LABELS[key]) return FIELD_LABELS[key]
  return key
    .replaceAll('_', ' ')
    .replace(/\b\w/g, (char) => char.toUpperCase())
}
