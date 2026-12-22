import type { BadgeTone } from '../catalog/ui'

export const MOVEMENT_TYPE_LABEL: Record<string, string> = {
  PURCHASE_RECEIPT: 'Penerimaan Pembelian',
  TRANSFER_IN: 'Transfer Masuk',
  TRANSFER_OUT: 'Transfer Keluar',
  RETURN_IN: 'Retur Masuk',
  SALE: 'Penjualan',
  WASTE: 'Barang Rusak / Waste',
  RECIPE_DEDUCT: 'Pemakaian Racikan',
  BOM_DEDUCT: 'Pemakaian BOM Tindakan',
  ADJUSTMENT: 'Penyesuaian',
  OPNAME: 'Stok Opname',
  ROOM_RELOCATION: 'Pindah Ruangan',
  MAINTENANCE_OUT: 'Masuk Perawatan',
  MAINTENANCE_IN: 'Selesai Perawatan',
  ADJUSTMENT_IN: 'Penyesuaian Masuk',
  PURCHASE_RETURN: 'Retur Pembelian',
  PURCHASE_RETURN_REVERSAL: 'Pembalik Retur Pembelian',
}

export const EXPIRY_STATUS_LABEL: Record<string, string> = {
  EXPIRED: 'Kedaluwarsa',
  CRITICAL: 'Kritis (< 30 hari)',
  WARNING: 'Peringatan (31-60 hari)',
  NEAR: 'Mendekati (61-90 hari)',
  SAFE: 'Aman',
  NO_EXPIRY: 'Tanpa Kedaluwarsa',
}

export function expiryTone(status: string): BadgeTone {
  switch (status) {
    case 'EXPIRED':
      return 'danger'
    case 'CRITICAL':
      return 'danger'
    case 'WARNING':
      return 'warning'
    case 'NEAR':
      return 'warning'
    case 'SAFE':
      return 'success'
    default:
      return 'neutral'
  }
}

export function itemTypeLabel(itemType: string): string {
  if (itemType === 'PRODUCT') return 'Produk'
  if (itemType === 'DEVICE') return 'Perangkat'
  return 'Bahan Baku'
}

export function movementTypeLabel(value: string | null | undefined): string {
  if (!value) return '-'
  return MOVEMENT_TYPE_LABEL[value] ?? humanize(value)
}

export function expiryStatusLabel(value: string | null | undefined): string {
  if (!value) return '-'
  return EXPIRY_STATUS_LABEL[value] ?? humanize(value)
}

export function humanize(value: string | null | undefined): string {
  if (!value) return '-'
  return value
    .toLowerCase()
    .split('_')
    .filter(Boolean)
    .map((part) => part.charAt(0).toUpperCase() + part.slice(1))
    .join(' ')
}

const AUDIT_KEY_LABEL: Record<string, string> = {
  item_type: 'Jenis Item',
  item_name: 'Nama Item',
  item_code: 'Kode Item',
  product_id: 'Produk',
  ingredient_id: 'Bahan Baku',
  device_id: 'Perangkat',
  device_code: 'Kode Perangkat',
  device_name: 'Nama Perangkat',
  device_type: 'Jenis Perangkat',
  room_id: 'Ruangan',
  room_name: 'Ruangan',
  action: 'Tindakan',
  from_unit_id: 'Satuan Kemasan',
  from_unit_code: 'Kode Satuan Kemasan',
  from_unit_name: 'Satuan Kemasan',
  to_unit_id: 'Satuan Dasar',
  to_unit_code: 'Kode Satuan Dasar',
  to_unit_name: 'Satuan Dasar',
  conversion_factor: 'Rasio Konversi',
  is_default_purchase: 'Default Pembelian',
  is_default_sales: 'Default Penjualan',
  quantity: 'Jumlah',
  document_number: 'Nomor Dokumen',
  transfer_number: 'Nomor Transfer',
  count_number: 'Nomor Opname',
  adjustment_number: 'Nomor Penyesuaian',
  batch_number: 'Nomor Batch',
  serial_number: 'Nomor Seri',
  reference_number: 'Nomor Referensi',
  movement_number: 'Nomor Mutasi',
  expiry_date: 'Tanggal Kedaluwarsa',
  expiry_days: 'Sisa Hari Kedaluwarsa',
  manufactured_date: 'Tanggal Produksi',
  location: 'Lokasi',
  location_code: 'Lokasi',
  movement_type: 'Jenis Mutasi',
  direction: 'Arah',
  reference: 'Referensi',
  reason: 'Alasan',
  is_active: 'Status Aktif',
  reorder_point: 'Batas Minimum',
  unit_cost: 'Harga Satuan',
  fefo_allocations: 'Jumlah Batch FEFO',
  items: 'Rincian Item',
  supplier_id: 'Pemasok',
  source_outlet_name: 'Cabang Asal',
  target_outlet_name: 'Cabang Tujuan',
  courier_name: 'Kurir',
  tracking_number: 'Nomor Resi',
  shipping_cost: 'Ongkos Kirim',
  quantity_requested: 'Jumlah Diminta',
  quantity_sent: 'Jumlah Dikirim',
  quantity_received: 'Jumlah Diterima Baik',
  quantity_damaged: 'Jumlah Rusak',
  system_qty: 'Stok Sistem',
  physical_qty: 'Stok Fisik',
  variance_qty: 'Selisih Kuantitas',
  variance_value: 'Selisih Nilai',
  reservation_type: 'Jenis Kunci',
  expires_at: 'Batas Waktu Kunci',
  warranty_start: 'Mulai Garansi',
  warranty_end: 'Akhir Garansi',
  old_values: 'Sebelum',
  new_values: 'Sesudah',
}

export function auditKeyLabel(key: string): string {
  return AUDIT_KEY_LABEL[key] ?? humanize(key)
}

export function formatAuditValue(value: unknown): string {
  if (value === null || value === undefined || value === '') return '—'
  if (typeof value === 'boolean') return value ? 'Ya' : 'Tidak'
  if (typeof value === 'number') {
    return new Intl.NumberFormat('id-ID', { maximumFractionDigits: 4 }).format(value)
  }
  if (typeof value === 'string') {
    if (/^\d{4}-\d{2}-\d{2}T/.test(value)) {
      const parsed = new Date(value)
      if (!Number.isNaN(parsed.getTime())) {
        return new Intl.DateTimeFormat('id-ID', { dateStyle: 'medium', timeStyle: 'short' }).format(parsed)
      }
    }
    if (/^\d{4}-\d{2}-\d{2}$/.test(value)) {
      const parsed = new Date(`${value}T00:00:00`)
      if (!Number.isNaN(parsed.getTime())) {
        return new Intl.DateTimeFormat('id-ID', { dateStyle: 'medium' }).format(parsed)
      }
    }
    return value
  }
  if (Array.isArray(value)) {
    return `${value.length} baris`
  }
  if (typeof value === 'object') {
    return `${Object.keys(value as Record<string, unknown>).length} atribut`
  }
  return String(value)
}

export function auditEntries(values: Record<string, unknown> | null | undefined): Array<[string, unknown]> {
  if (!values) return []
  return Object.entries(values).filter(([key, value]) => {
    if (value === null || value === undefined || value === '') return false
    // Never surface raw foreign keys/UUIDs in the audit UI; resolved names and
    // human-readable codes are stored alongside them when available.
    if (key.endsWith('_id') || key === 'id') return false
    return true
  })
}

export const TRANSFER_STATUS_LABEL: Record<string, string> = {
  DRAFT: 'Draf',
  REQUESTED: 'Menunggu Persetujuan',
  APPROVED: 'Disetujui',
  IN_TRANSIT: 'Dalam Pengiriman',
  PARTIALLY_RECEIVED: 'Diterima Sebagian',
  COMPLETED: 'Selesai',
  REJECTED: 'Ditolak',
  CANCELLED: 'Dibatalkan',
}

export function transferStatusLabel(value: string | null | undefined): string {
  if (!value) return '-'
  return TRANSFER_STATUS_LABEL[value] ?? humanize(value)
}

export function transferStatusTone(value: string): BadgeTone {
  switch (value) {
    case 'COMPLETED':
      return 'success'
    case 'IN_TRANSIT':
      return 'info'
    case 'APPROVED':
      return 'primary'
    case 'REQUESTED':
      return 'warning'
    case 'PARTIALLY_RECEIVED':
      return 'warning'
    case 'CANCELLED':
      return 'danger'
    default:
      return 'neutral'
  }
}

export const RESERVATION_TYPE_LABEL: Record<string, string> = {
  ORDER: 'Pesanan',
  HOLD: 'Kunci Kasir',
  PRE_ORDER: 'Pra-Pesan',
  TRANSFER: 'Transfer',
  TREATMENT: 'Tindakan',
}

export const RESERVATION_SOURCE_LABEL: Record<string, string> = {
  PENDING_TX: 'Transaksi Tertunda',
  FULFILLMENT: 'Pemenuhan Pesanan',
  TRANSFER: 'Transfer Antar-Cabang',
  TREATMENT: 'Tindakan Klinik',
  MANUAL: 'Manual',
}

export const RESERVATION_STATUS_LABEL: Record<string, string> = {
  ACTIVE: 'Aktif',
  RELEASED: 'Dilepas',
  EXPIRED: 'Kedaluwarsa',
  CONSUMED: 'Terpakai',
}

export function reservationStatusTone(value: string): BadgeTone {
  switch (value) {
    case 'ACTIVE':
      return 'warning'
    case 'CONSUMED':
      return 'success'
    case 'RELEASED':
      return 'neutral'
    case 'EXPIRED':
      return 'danger'
    default:
      return 'neutral'
  }
}

export const STOCK_COUNT_STATUS_LABEL: Record<string, string> = {
  DRAFT: 'Draf',
  IN_PROGRESS: 'Sedang Dihitung',
  DIFFERENCE_FOUND: 'Selisih Ditemukan',
  RECONCILED: 'Rekonsiliasi Selesai',
  CANCELLED: 'Dibatalkan',
}

export const STOCK_COUNT_TYPE_LABEL: Record<string, string> = {
  FULL: 'Opname Penuh',
  CYCLE: 'Siklus',
  SPOT: 'Spot',
  RECOUNT: 'Hitung Ulang',
}

export function stockCountStatusTone(value: string): BadgeTone {
  switch (value) {
    case 'RECONCILED':
      return 'success'
    case 'DIFFERENCE_FOUND':
      return 'warning'
    case 'IN_PROGRESS':
      return 'info'
    case 'CANCELLED':
      return 'danger'
    default:
      return 'neutral'
  }
}

export const ADJUSTMENT_TYPE_LABEL: Record<string, string> = {
  OPNAME_VARIANCE: 'Selisih Opname',
  DAMAGED: 'Barang Rusak',
  EXPIRED: 'Kedaluwarsa',
  FOUND: 'Ditemukan',
  LOST: 'Hilang',
  OTHER: 'Lainnya',
}

export const ADJUSTMENT_STATUS_LABEL: Record<string, string> = {
  DRAFT: 'Draf',
  APPROVED: 'Disetujui',
  POSTED: 'Diposting',
  REJECTED: 'Ditolak',
  CANCELLED: 'Dibatalkan',
}

export const LANDED_COST_TYPE_LABEL: Record<string, string> = {
  FREIGHT: 'Ongkos Kirim',
  DUTY_IMPORT: 'Bea Masuk',
  HANDLING: 'Biaya Handling',
  LANDED_COST: 'Landed Cost',
  OTHER: 'Lainnya',
}

export const SOURCE_DOCUMENT_LABELS: Record<string, string> = {
  MANUAL: 'Input Manual',
  OPENING_BALANCE: 'Saldo Awal',
  PURCHASE_RECEIPT: 'Penerimaan Barang (GRN)',
  PURCHASE_ORDER: 'Pesanan Pembelian (PO)',
  GRN: 'Penerimaan Barang (GRN)',
  SALE: 'Penjualan Kasir',
  SALES_INVOICE: 'Faktur Penjualan',
  INVOICE: 'Faktur Penjualan',
  STOCK_TRANSFER: 'Transfer Antar-Cabang',
  TRANSFER: 'Transfer Antar-Cabang',
  STOCK_COUNT: 'Stock Opname',
  STOCK_OPNAME: 'Stock Opname',
  OPNAME: 'Stock Opname',
  STOCK_ADJUSTMENT: 'Berita Acara Penyesuaian',
  ADJUSTMENT: 'Penyesuaian Stok',
  TREATMENT: 'Tindakan Medis (BOM)',
  TREATMENT_BOM: 'Tindakan Medis (BOM)',
  RECIPE: 'Formula Racikan',
  RECIPE_DEDUCT: 'Pemakaian Bahan Racikan',
  BOM_DEDUCT: 'Pemakaian Bahan Tindakan',
  RETURN: 'Retur Barang',
  RETURN_IN: 'Retur Masuk',
  WASTE: 'Barang Rusak / Kedaluwarsa',
  DELTA_SYNC: 'Sinkronisasi Offline',
}

export function sourceDocumentLabel(value: string | null | undefined): string {
  if (!value) return '—'
  const normalized = value.trim().toUpperCase()
  return SOURCE_DOCUMENT_LABELS[normalized] ?? humanize(normalized)
}

export const SERIAL_STATUS_LABEL: Record<string, string> = {
  IN_STOCK: 'Tersedia',
  RESERVED: 'Terkunci',
  SOLD: 'Terjual',
  RETURNED: 'Dikembalikan',
  SCRAPPED: 'Rusak / Afir',
  IN_TRANSIT: 'Dalam Pengiriman',
}

export function serialStatusTone(value: string): BadgeTone {
  switch (value) {
    case 'IN_STOCK':
      return 'success'
    case 'RESERVED':
      return 'warning'
    case 'IN_TRANSIT':
      return 'info'
    case 'SOLD':
      return 'primary'
    case 'SCRAPPED':
      return 'danger'
    default:
      return 'neutral'
  }
}

export const WARRANTY_STATE_LABEL: Record<string, string> = {
  ACTIVE: 'Garansi Aktif',
  EXPIRING: 'Garansi Hampir Habis',
  EXPIRED: 'Garansi Berakhir',
  NONE: 'Tanpa Garansi',
}

// --- Sprint 3.3: Status Permintaan Barang -----------------------------------

export const ITEM_REQUEST_STATUS_LABEL: Record<string, string> = {
  DRAFT: 'Draf',
  SUBMITTED: 'Menunggu Validasi Manajer',
  VALIDATED_BY_MANAGER: 'Menunggu Persetujuan HO',
  APPROVED: 'Disetujui',
  PROCESSING: 'Sedang Diproses',
  PARTIALLY_FULFILLED: 'Dipenuhi Sebagian',
  FULFILLED: 'Selesai Dipenuhi',
  REJECTED: 'Ditolak',
  CANCELLED: 'Dibatalkan',
}

export function itemRequestStatusLabel(value: string | null | undefined): string {
  if (!value) return '-'
  return ITEM_REQUEST_STATUS_LABEL[value] ?? humanize(value)
}

export function itemRequestStatusTone(value: string): BadgeTone {
  switch (value) {
    case 'APPROVED':
    case 'FULFILLED':
      return 'success'
    case 'SUBMITTED':
    case 'VALIDATED_BY_MANAGER':
    case 'PROCESSING':
      return 'warning'
    case 'PARTIALLY_FULFILLED':
      return 'orange'
    case 'REJECTED':
      return 'danger'
    default:
      return 'neutral'
  }
}

export const FULFILLMENT_CHANNEL_LABEL: Record<string, string> = {
  STOCK_TRANSFER: 'Transfer Stok',
  PURCHASE_REQUEST: 'Permintaan Pembelian',
}

export function fulfillmentChannelLabel(value: string | null | undefined): string {
  if (!value) return '-'
  return FULFILLMENT_CHANNEL_LABEL[value] ?? humanize(value)
}

export const ITEM_REQUEST_PURPOSE_LABEL: Record<string, string> = {
  OUTLET_REPLENISHMENT: 'Pengisian Ulang Stok Cabang',
  CLINICAL_SERVICE: 'Kebutuhan Layanan Klinis',
  URGENT_SHORTAGE: 'Kekurangan Mendesak',
  CAMPAIGN_EVENT: 'Kampanye atau Acara',
  OTHER: 'Lainnya',
}

export const ITEM_REQUEST_URGENCY_LABEL: Record<string, string> = {
  NORMAL: 'Normal',
  URGENT: 'Mendesak',
  EMERGENCY: 'Darurat',
}
