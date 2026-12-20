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

export function formatRupiah(value: DecimalValue | null | undefined): string {
  return new Intl.NumberFormat('id-ID', {
    style: 'currency',
    currency: 'IDR',
    maximumFractionDigits: 0,
  }).format(toNumber(value))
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

const SHIPMENT_STATUS: Record<string, { label: string; tone: BadgeTone }> = {
  DRAFT: { label: 'Draf Surat Jalan', tone: 'neutral' },
  MANIFESTED: { label: 'Siap Kirim', tone: 'warning' },
  IN_TRANSIT: { label: 'Dalam Perjalanan', tone: 'info' },
  DELIVERED: { label: 'Terkirim', tone: 'success' },
  RETURNED: { label: 'Dikembalikan', tone: 'danger' },
  CANCELLED: { label: 'Dibatalkan', tone: 'neutral' },
}

export function shipmentStatusLabel(status: string): string {
  return SHIPMENT_STATUS[status]?.label ?? status.replaceAll('_', ' ')
}
export function shipmentStatusTone(status: string): BadgeTone {
  return SHIPMENT_STATUS[status]?.tone ?? 'neutral'
}

export const REFERENCE_TYPE_LABELS: Record<string, string> = {
  PURCHASE_ORDER: 'Pesanan Pembelian',
  GOODS_RECEIPT: 'Penerimaan Barang',
  STOCK_TRANSFER: 'Transfer Antar-Cabang',
  DEBIT_NOTE: 'Nota Retur Vendor',
  SALES_ORDER: 'Pesanan Penjualan',
  FULFILLMENT_ORDER: 'Pesanan Fulfillment',
  MANUAL: 'Pengiriman Manual',
  ITEM_REQUEST: 'Permintaan Barang',
  OUTBOUND_SALES: 'Penjualan Keluar',
}

export const SHIPMENT_SCOPE_LABELS: Record<string, string> = {
  INTERNAL_TRANSFER: 'Transfer Internal',
  EXTERNAL_INBOUND: 'Masuk dari Vendor',
  EXTERNAL_OUTBOUND: 'Keluar ke Pihak Eksternal',
}

export const COURIER_TYPE_LABELS: Record<string, string> = {
  INTERNAL: 'Armada Internal',
  EXTERNAL: 'Ekspedisi Eksternal',
}

export const COST_TYPE_LABELS: Record<string, string> = {
  FREIGHT: 'Ongkos Angkut',
  INSURANCE: 'Asuransi',
  HANDLING: 'Penanganan',
  TOLL: 'Tol & Perjalanan',
  OTHER: 'Biaya Lainnya',
}

export const PAYMENT_BEARER_LABELS: Record<string, string> = {
  BUYER: 'Ditanggung Pembeli',
  SUPPLIER: 'Ditanggung Pemasok',
  SHARED: 'Ditanggung Bersama',
}

export const PAYMENT_STATUS_LABELS: Record<string, string> = {
  UNPAID: 'Belum Dibayar',
  PAID: 'Sudah Dibayar',
  BILLED: 'Sudah Ditagih',
  INCLUDED_IN_BILL: 'Sudah Ditagihkan',
}

export const ALLOCATION_METHOD_LABELS: Record<string, string> = {
  BY_VOLUME: 'Berdasarkan Volume',
  BY_WEIGHT: 'Berdasarkan Berat',
  BY_QUANTITY: 'Berdasarkan Kuantitas',
  BY_VALUE: 'Berdasarkan Nilai',
}

export function labelOf(dictionary: Record<string, string>, value: string | null | undefined): string {
  if (!value) return '-'
  return dictionary[value] ?? value.replaceAll('_', ' ')
}

export const DELIVERY_ACTION_LABELS: Record<string, string> = {
  CREATED: 'Dibuat',
  UPDATED: 'Diubah',
  MANIFESTED: 'Siap Kirim',
  DISPATCHED: 'Diberangkatkan',
  DELIVERED: 'Diterima',
  CANCELLED: 'Dibatalkan',
  FREIGHT_ADDED: 'Biaya Ditambahkan',
  ALLOCATED: 'Biaya Dialokasikan',
}

export const DELIVERY_ENTITY_LABELS: Record<string, string> = {
  SHIPMENT: 'Surat Jalan',
  FREIGHT_COST: 'Biaya Pengiriman',
  COST_ALLOCATION: 'Alokasi Biaya',
  PROOF_OF_DELIVERY: 'Bukti Terima',
}

export const DELIVERY_FIELD_LABELS: Record<string, string> = {
  status: 'Status',
  shipment_number: 'Nomor Surat Jalan',
  reference_number: 'Nomor Referensi',
  courier_name: 'Kurir',
  tracking_number: 'Nomor Lacak',
  total_shipping_cost: 'Total Ongkos Kirim',
  total_weight_gram: 'Total Berat',
  total_volume_cubic_centimeter: 'Total Volume',
  payment_bearer: 'Penanggung Biaya',
  allocation_method: 'Metode Alokasi',
  allocated_cost_amount: 'Nilai Dialokasikan',
  received_by_name: 'Nama Penerima',
  item_name: 'Nama Item',
  item_code: 'Kode Item',
  document_number: 'Nomor Dokumen',
  notes: 'Catatan',
  reason: 'Alasan',
}

export function fieldLabel(key: string): string {
  if (DELIVERY_FIELD_LABELS[key]) return DELIVERY_FIELD_LABELS[key]
  return key
    .replaceAll('_', ' ')
    .replace(/\b\w/g, (char) => char.toUpperCase())
}

const MONEY_KEYS = new Set([
  'total_shipping_cost',
  'total_amount',
  'amount',
  'allocated_cost_amount',
  'unit_value_amount',
  'unit_cost_increase',
  'shipping_cost',
])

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
    if (key && MONEY_KEYS.has(key)) return formatRupiah(value)
    return new Intl.NumberFormat('id-ID', { maximumFractionDigits: 4 }).format(value)
  }
  if (typeof value === 'string') {
    if (/^\d{4}-\d{2}-\d{2}T/.test(value)) {
      const parsed = new Date(value)
      if (!Number.isNaN(parsed.getTime())) return formatDateTimeID(value)
    }
    if (/^\d{4}-\d{2}-\d{2}$/.test(value)) return formatDateID(value)
    if (key && MONEY_KEYS.has(key) && /^-?\d+(\.\d+)?$/.test(value)) return formatRupiah(Number(value))
    return value
  }
  if (Array.isArray(value)) return `${value.length} baris`
  if (typeof value === 'object') return `${Object.keys(value as Record<string, unknown>).length} atribut`
  return String(value)
}
