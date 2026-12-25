import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query'
import { AlertTriangle, Ban, ChevronDown, ChevronUp, ClipboardCheck, PackageCheck, Plus, Search } from 'lucide-react'
import { useEffect, useMemo, useRef, useState } from 'react'
import { Link, useSearchParams } from 'react-router-dom'
import { extractErrorMessage } from '../../api/client'
import { PermissionGuard } from '../../components/PermissionGuard'
import { DebouncedDocumentSelect, type DocumentSelectOption } from '../../components/ui/DebouncedDocumentSelect'
import { DebouncedCourierSelect, DebouncedOutletSelect, DebouncedVendorSelect } from '../../components/ui/DebouncedMasterSelect'
import { useAuth } from '../../contexts/auth-context'
import { formatDateTime, formatRupiah } from '../catalog/format'
import {
  Alert,
  Badge,
  Button,
  EmptyState,
  Field,
  LoadingBlock,
  PageHeader,
  SelectInput,
  StatCard,
  TextArea,
  TextInput,
} from '../catalog/ui'
import { nextSortState, SortableHeader } from '../inventory/SortableHeader'
import { deviceApi } from '../master/device/api'
import { deviceStatusLabel, deviceTypeLabel } from '../master/device/labels'
import { purchasingApi } from './api'
import { wasteApi } from '../waste/api'
import type { WasteType } from '../waste/types'
import { MetaItem, MetaList, Modal, Pagination } from './components'
import { ConfirmActionModal, type ConfirmActionTone } from './components/ConfirmActionModal'
import { PurchasingToastProvider, usePurchasingToast } from './components/ToastNotification'
import {
  ALLOCATION_LABELS,
  formatDateID,
  formatPct,
  formatQty,
  PAID_BY_LABELS,
  receiptStatusLabel,
  receiptStatusTone,
  toNumber,
} from './format'
import type {
  CostAllocationResult,
  GoodsReceiptFilter,
  GoodsReceiptItemPayload,
  GoodsReceiptPayload,
  GoodsReceiptRow,
  PurchaseOrderItem,
  PurchaseOrderRow,
} from './types'
import { LineageLinkButton } from '../supplychain/LineageLinkButton'
import { JournalEntriesPanel } from '../accounting/JournalEntriesPanel'
import { DocumentActionMenu } from '../documents'
import { EvidencePhotoUploader } from '../../components/ui/EvidencePhotoUploader'

const PAGE_SIZE = 20

type ReceiptAction = 'post' | 'cancel'

interface ReceiptConfirmCopy {
  title: string
  description: string
  confirmLabel: string
  tone: ConfirmActionTone
}

function purchaseOrderToOption(order: PurchaseOrderRow): DocumentSelectOption<PurchaseOrderRow> {
  const statusTone =
    order.status === 'RECEIVED' || order.status === 'CLOSED'
      ? 'success'
      : order.status === 'PARTIALLY_RECEIVED'
        ? 'warning'
        : order.status === 'CANCELLED'
          ? 'danger'
          : 'info'
  return {
    id: order.id,
    documentNumber: order.purchase_order_number,
    documentTypeLabel: 'Pesanan Pembelian',
    documentTypeTone: 'info',
    statusLabel: order.status_label ?? order.status.replaceAll('_', ' '),
    statusTone,
    partyOrRoute: [order.vendor_name, order.outlet_name].filter(Boolean).join(' · '),
    documentDate: order.created_at,
    itemCount: order.item_count ?? order.items?.length ?? null,
    totalAmount: order.total_amount,
    raw: order,
  }
}

function confirmCopy(action: ReceiptAction, row: GoodsReceiptRow): ReceiptConfirmCopy {
  const number = row.goods_receipt_number
  if (action === 'post') {
    return {
      title: `Posting ${number}?`,
      description:
        'Posting akan menambah stok cabang tujuan, membuat batch item beserta tanggal kedaluwarsa, dan membentuk lapisan HPP dari harga beli serta alokasi ongkos kirim. Setelah diposting, draf tidak dapat diubah maupun dibatalkan.',
      confirmLabel: 'Posting Penerimaan',
      tone: 'primary',
    }
  }
  return {
    title: `Batalkan draf ${number}?`,
    description:
      'Draf penerimaan akan dibatalkan tanpa mengubah stok, batch, maupun HPP karena belum diposting. Dokumen tetap tersimpan pada riwayat audit sebagai penerimaan yang dibatalkan.',
    confirmLabel: 'Batalkan Draf',
    tone: 'danger',
  }
}

export function GoodsReceiptsPage() {
  return (
    <PurchasingToastProvider>
      <GoodsReceiptsContent />
    </PurchasingToastProvider>
  )
}

function GoodsReceiptsContent() {
  const { activeOutletId } = useAuth()
  const queryClient = useQueryClient()
  const toast = usePurchasingToast()
  const [searchParams, setSearchParams] = useSearchParams()
  const initialOrderId = searchParams.get('purchase_order_id') ?? ''
  const initialShipmentId = searchParams.get('shipment_id') ?? ''
  const initialSearch = searchParams.get('search') ?? ''

  const [vendorId, setVendorId] = useState<number | ''>('')
  const [courierFilterId, setCourierFilterId] = useState<number | ''>('')
  const [outletFilter, setOutletFilter] = useState<number | ''>(activeOutletId ?? '')
  const [method, setMethod] = useState('')
  const [status, setStatus] = useState('')
  const [dateFrom, setDateFrom] = useState('')
  const [dateTo, setDateTo] = useState('')
  const [search, setSearch] = useState(initialSearch)
  const [page, setPage] = useState(1)
  const [sortBy, setSortBy] = useState('')
  const [sortDir, setSortDir] = useState<'asc' | 'desc' | ''>('')
  const [formOpen, setFormOpen] = useState(false)
  const [detail, setDetail] = useState<GoodsReceiptRow | null>(null)
  const [confirm, setConfirm] = useState<{ action: ReceiptAction; row: GoodsReceiptRow } | null>(null)

  // Tombol pintas "Lanjut Buat Penerimaan Barang" dari Surat Jalan membuka
  // modal GRN otomatis dengan PO dan shipment POD yang sudah dipilih.
  useEffect(() => {
    if (initialOrderId) {
      setFormOpen(true)
    }
  }, [initialOrderId])

  useEffect(() => {
    if (initialSearch) setSearch(initialSearch)
  }, [initialSearch])

  useEffect(() => {
    setOutletFilter(activeOutletId ?? '')
  }, [activeOutletId])

  const filter: GoodsReceiptFilter = {
    search,
    outlet_id: outletFilter,
    vendor_id: vendorId,
    courier_id: courierFilterId,
    cost_allocation_method: method,
    status,
    date_from: dateFrom,
    date_to: dateTo,
    sort_by: sortBy || undefined,
    sort_dir: sortDir || undefined,
    page,
    limit: PAGE_SIZE,
  }

  const listQuery = useQuery({ queryKey: ['purchasing-receipts', filter], queryFn: () => purchasingApi.listReceipts(filter) })
  const rows = listQuery.data?.data ?? []
  const meta = listQuery.data?.meta
  const summary = meta?.summary as unknown as Record<string, string | number> | undefined
  const totalPages = meta?.total_pages ?? 1
  const currentPage = Math.min(page, Math.max(1, totalPages))

  const invalidate = () => {
    void queryClient.invalidateQueries({ queryKey: ['purchasing-receipts'] })
    void queryClient.invalidateQueries({ queryKey: ['purchasing-orders'] })
    void queryClient.invalidateQueries({ queryKey: ['purchasing-audit'] })
  }

  const actionMutation = useMutation({
    mutationFn: ({ action, row }: { action: ReceiptAction; row: GoodsReceiptRow }) =>
      action === 'post' ? purchasingApi.postReceipt(row.id) : purchasingApi.cancelReceipt(row.id),
    onSuccess: (_res, variables) => {
      toast.success(
        variables.action === 'post'
          ? `Penerimaan ${variables.row.goods_receipt_number} berhasil diposting ke stok, batch, dan valuasi.`
          : `Draf penerimaan ${variables.row.goods_receipt_number} berhasil dibatalkan tanpa mengubah stok.`,
      )
      setConfirm(null)
      invalidate()
    },
    onError: (err) => toast.error(extractErrorMessage(err, 'Aksi penerimaan barang gagal')),
  })

  const changeSort = (column: string) => {
    const next = nextSortState(sortBy, sortDir, column)
    setSortBy(next.sortBy)
    setSortDir(next.sortDir)
    setPage(1)
  }

  const resetFilter = () => {
    setVendorId('')
    setCourierFilterId('')
    setOutletFilter(activeOutletId ?? '')
    setMethod('')
    setStatus('')
    setDateFrom('')
    setDateTo('')
    setSearch('')
    setSortBy('')
    setSortDir('')
    setPage(1)
  }

  const resolvedCopy = confirm ? confirmCopy(confirm.action, confirm.row) : null

  return (
    <div className="space-y-6">
      <PageHeader
        eyebrow="Pengadaan"
        title="Penerimaan Barang"
        description="Catat penerimaan fisik, kontrol kualitas, batch, dan alokasi ongkos kirim. Posting GRN menambah stok dan lapisan HPP secara atomik."
        actions={
          <PermissionGuard permission="purchasing:receipt:create">
            <Button variant="primary" onClick={() => setFormOpen(true)}>
              <Plus className="h-4 w-4" />
              Buat Penerimaan
            </Button>
          </PermissionGuard>
        }
      />

      <div className="grid gap-3 sm:grid-cols-2 xl:grid-cols-4">
        <StatCard label="Total Penerimaan" value={formatQty(summary?.total_receipts ?? 0)} subtext="Sesuai filter" tone="neutral" />
        <StatCard label="Draf Belum Posting" value={formatQty(summary?.draft_receipts ?? 0)} subtext="Perlu diselesaikan" tone="warning" />
        <StatCard label="Penerimaan Ada Retur" value={formatQty(summary?.receipts_with_reject ?? 0)} subtext="Barang ditolak" tone="danger" />
        <StatCard
          label="Ongkos Kirim"
          value={formatRupiah(toNumber(summary?.total_shipping_cost))}
          subtext="Ditanggung pembeli"
          tone="info"
        />
      </div>

      <div className="rounded-2xl border border-[var(--border-card)] bg-[var(--bg-surface)] p-4">
        <div className="grid gap-3 md:grid-cols-2 lg:grid-cols-12 lg:items-end">
          <div className="lg:col-span-3">
            <Field label="Pemasok">
              <DebouncedVendorSelect
                valueId={vendorId}
                onChange={(vendor) => {
                  setVendorId(vendor?.id ?? '')
                  setPage(1)
                }}
                placeholder="Semua Pemasok"
                ariaLabel="Filter pemasok penerimaan"
                testId="grn-filter-vendor"
              />
            </Field>
          </div>
          <div className="lg:col-span-2">
            <Field label="Cabang Penerima">
              <DebouncedOutletSelect
                valueId={outletFilter}
                onChange={(outlet) => {
                  setOutletFilter(outlet?.id ?? '')
                  setPage(1)
                }}
                placeholder="Semua Cabang"
                ariaLabel="Filter cabang penerimaan"
                testId="grn-filter-outlet"
              />
            </Field>
          </div>
          <div className="lg:col-span-2">
            <Field label="Kurir">
              <DebouncedCourierSelect
                valueId={courierFilterId}
                onChange={(courier) => {
                  setCourierFilterId(courier?.id ?? '')
                  setPage(1)
                }}
                placeholder="Semua Kurir"
                ariaLabel="Filter kurir penerimaan"
                testId="grn-filter-courier"
              />
            </Field>
          </div>
          <div className="lg:col-span-2">
            <Field label="Metode Alokasi">
              <SelectInput
                aria-label="Filter metode alokasi"
                value={method}
                onChange={(event) => {
                  setMethod(event.target.value)
                  setPage(1)
                }}
              >
                <option value="">Semua metode</option>
                {Object.entries(ALLOCATION_LABELS).map(([value, label]) => (
                  <option key={value} value={value}>
                    {label}
                  </option>
                ))}
              </SelectInput>
            </Field>
          </div>
          <div className="lg:col-span-2">
            <Field label="Status">
              <SelectInput
                aria-label="Filter status penerimaan"
                value={status}
                onChange={(event) => {
                  setStatus(event.target.value)
                  setPage(1)
                }}
              >
                <option value="">Semua status</option>
                {['DRAFT', 'RECEIVED', 'INSPECTED', 'RETURNED_PARTIAL', 'CANCELLED'].map((value) => (
                  <option key={value} value={value}>
                    {receiptStatusLabel(value)}
                  </option>
                ))}
              </SelectInput>
            </Field>
          </div>
          <div className="lg:col-span-2">
            <Field label="Dari Tanggal">
              <TextInput
                type="date"
                aria-label="Filter penerimaan dari tanggal"
                value={dateFrom}
                onChange={(event) => {
                  setDateFrom(event.target.value)
                  setPage(1)
                }}
              />
            </Field>
          </div>
          <div className="lg:col-span-2">
            <Field label="Sampai Tanggal">
              <TextInput
                type="date"
                aria-label="Filter penerimaan sampai tanggal"
                value={dateTo}
                onChange={(event) => {
                  setDateTo(event.target.value)
                  setPage(1)
                }}
              />
            </Field>
          </div>
          <div className="lg:col-span-3">
            <Field label="Cari">
              <div className="relative">
                <Search className="pointer-events-none absolute left-3.5 top-1/2 h-4 w-4 -translate-y-1/2 text-[var(--text-secondary)]" />
                <TextInput
                  value={search}
                  onChange={(event) => {
                    setSearch(event.target.value)
                    setPage(1)
                  }}
                  placeholder="Nomor GRN / PO / resi / batch..."
                  className="pl-10"
                  aria-label="Cari penerimaan barang"
                />
              </div>
            </Field>
          </div>
          <div className="flex justify-end md:col-span-2 lg:col-span-12">
            <Button variant="ghost" onClick={resetFilter}>
              Reset Filter
            </Button>
          </div>
        </div>
      </div>

      {listQuery.isError && <Alert tone="error">{extractErrorMessage(listQuery.error, 'Gagal memuat penerimaan barang')}</Alert>}

      {listQuery.isLoading ? (
        <LoadingBlock label="Memuat penerimaan barang..." />
      ) : rows.length === 0 ? (
        <EmptyState
          icon={PackageCheck}
          title="Belum ada penerimaan barang"
          description="Buat penerimaan dari pesanan pembelian yang telah disetujui."
          action={
            <PermissionGuard permission="purchasing:receipt:create">
              <Button variant="primary" onClick={() => setFormOpen(true)}>
                <Plus className="h-3.5 w-3.5" />
                Buat Penerimaan
              </Button>
            </PermissionGuard>
          }
        />
      ) : (
        <div className="overflow-hidden rounded-2xl border border-[var(--border-card)] bg-[var(--bg-surface)] shadow-xs">
          <div className="overflow-x-auto">
            <table className="w-full min-w-[1120px] border-collapse text-left text-sm">
              <thead>
                <tr className="border-b border-[var(--border-card)] bg-[var(--bg-muted)]/60 text-[10px] font-bold uppercase tracking-wider text-[var(--text-secondary)]">
                  <SortableHeader column="goods_receipt_number" label="Nomor GRN" sortBy={sortBy} sortDir={sortDir} onSort={changeSort} />
                  <SortableHeader column="purchase_order_number" label="Nomor PO" sortBy={sortBy} sortDir={sortDir} onSort={changeSort} />
                  <SortableHeader column="vendor_name" label="Pemasok" sortBy={sortBy} sortDir={sortDir} onSort={changeSort} />
                  <SortableHeader column="received_at" label="Diterima" sortBy={sortBy} sortDir={sortDir} onSort={changeSort} />
                  <SortableHeader column="shipping_cost" label="Ongkir" align="right" sortBy={sortBy} sortDir={sortDir} onSort={changeSort} />
                  <SortableHeader column="status" label="Status" sortBy={sortBy} sortDir={sortDir} onSort={changeSort} />
                  <th className="px-3 py-3 text-right">Aksi</th>
                </tr>
              </thead>
              <tbody>
                {rows.map((row) => (
                  <tr key={row.id} className="border-b border-[var(--border-card)] last:border-b-0 hover:bg-[var(--bg-muted)]/30">
                    <td className="px-3 py-3">
                      <p className="font-mono text-xs font-semibold text-[var(--text-primary)]">{row.goods_receipt_number}</p>
                      <p className="mt-0.5 text-[11px] text-[var(--text-secondary)]">{row.item_count} item · {formatQty(row.total_accepted)} diterima baik</p>
                    </td>
                    <td className="px-3 py-3 font-mono text-xs text-[var(--text-secondary)]">{row.purchase_order_number}</td>
                    <td className="px-3 py-3 text-xs text-[var(--text-secondary)]">{row.vendor_name}</td>
                    <td className="px-3 py-3 text-xs text-[var(--text-secondary)]">{formatDateTime(row.received_at)}</td>
                    <td className="px-3 py-3 text-right text-xs font-semibold">
                      {formatRupiah(toNumber(row.shipping_cost))}
                      <span className="mt-0.5 block text-[10px] font-normal text-[var(--text-secondary)]">
                        {ALLOCATION_LABELS[row.cost_allocation_method] ?? row.cost_allocation_method}
                      </span>
                    </td>
                    <td className="px-3 py-3">
                      <Badge tone={receiptStatusTone(row.status)}>{receiptStatusLabel(row.status)}</Badge>
                      {toNumber(row.total_rejected) > 0 && (
                        <span className="mt-1 block text-[10px] font-semibold text-rose-500">
                          Ditolak {formatQty(row.total_rejected)}
                        </span>
                      )}
                    </td>
                    <td className="px-3 py-3">
                      <div className="flex flex-wrap items-center justify-end gap-1.5">
                        <Button variant="secondary" onClick={() => setDetail(row)}>
                          Detail
                        </Button>
                        {row.status === 'DRAFT' && (
                          <PermissionGuard permission="purchasing:receipt:post">
                            <Button
                              variant="primary"
                              disabled={actionMutation.isPending}
                              onClick={() => setConfirm({ action: 'post', row })}
                            >
                              <ClipboardCheck className="h-3.5 w-3.5" />
                              Posting
                            </Button>
                          </PermissionGuard>
                        )}
                        {row.status === 'DRAFT' && (
                          <PermissionGuard permission="purchasing:receipt:create">
                            <Button variant="ghost" disabled={actionMutation.isPending} onClick={() => setConfirm({ action: 'cancel', row })}>
                              <Ban className="h-3.5 w-3.5" />
                              Batalkan Draf
                            </Button>
                          </PermissionGuard>
                        )}
                      </div>
                    </td>
                  </tr>
                ))}
              </tbody>
            </table>
          </div>
          <Pagination page={currentPage} totalPages={totalPages} totalItems={meta?.total_items ?? rows.length} onChange={setPage} />
        </div>
      )}

      {formOpen && (
        <ReceiptFormModal
          outletId={activeOutletId}
          initialOrderId={initialOrderId}
          initialShipmentId={initialShipmentId}
          onClose={() => {
            setFormOpen(false)
            if (initialOrderId || initialShipmentId) {
              setSearchParams({}, { replace: true })
            }
          }}
          onSaved={(text) => {
            setFormOpen(false)
            setSearchParams({}, { replace: true })
            toast.success(text)
            invalidate()
          }}
        />
      )}

      {detail && <ReceiptDetailModal row={detail} onClose={() => setDetail(null)} />}

      {confirm && resolvedCopy && (
        <ConfirmActionModal
          title={resolvedCopy.title}
          description={resolvedCopy.description}
          confirmLabel={resolvedCopy.confirmLabel}
          tone={resolvedCopy.tone}
          loading={actionMutation.isPending}
          onCancel={() => setConfirm(null)}
          onConfirm={() => actionMutation.mutate({ action: confirm.action, row: confirm.row })}
        />
      )}
    </div>
  )
}

function ReceiptDetailModal({ row, onClose }: { row: GoodsReceiptRow; onClose: () => void }) {
  const queryClient = useQueryClient()
  const { success: pushSuccess } = usePurchasingToast()
  const [destroyOpen, setDestroyOpen] = useState(false)
  const [notice, setNotice] = useState<string | null>(null)
  const detailQuery = useQuery({ queryKey: ['purchasing-receipt', row.id], queryFn: () => purchasingApi.getReceipt(row.id) })
  const receipt = detailQuery.data ?? row
  const items = receipt.items ?? []
  const totalReceived = items.reduce((sum, item) => sum + toNumber(item.quantity_received), 0)
  const totalAccepted = items.reduce((sum, item) => sum + toNumber(item.quantity_accepted), 0)
  const totalRejected = items.reduce((sum, item) => sum + toNumber(item.quantity_rejected), 0)
  const remainingRejected = items.reduce((sum, item) => sum + toNumber(item.rejected_remaining_quantity), 0)
  // Penerimaan khusus perangkat tidak memiliki alokasi FIFO barang habis pakai:
  // distribusinya dikelola per unit lewat Item Transit, bukan draf transfer otomatis.
  const hasOnlyDeviceItems = items.length > 0 && items.every((item) => item.item_type === 'DEVICE')
  const canDestroy =
    (receipt.status === 'RECEIVED' || receipt.status === 'INSPECTED' || receipt.status === 'RETURNED_PARTIAL') &&
    remainingRejected > 0

  return (
    <Modal
      title={receipt.goods_receipt_number}
      badge={<Badge tone={receiptStatusTone(receipt.status)}>{receiptStatusLabel(receipt.status)}</Badge>}
      description={`PO ${receipt.purchase_order_number} · ${receipt.vendor_name} · ${receipt.outlet_name}`}
      onClose={onClose}
      width="max-w-5xl"
      footer={
        <>
          <LineageLinkButton documentType="GOODS_RECEIPT" documentId={receipt.id} />
          <DocumentActionMenu
            docType="GOODS_RECEIPT"
            sourceRef={receipt.id}
            documentNumber={receipt.goods_receipt_number}
          />
          {canDestroy && (
            <Button variant="danger" onClick={() => setDestroyOpen(true)}>
              Musnahkan di Tempat
            </Button>
          )}
          <Button variant="secondary" onClick={onClose}>
            Tutup
          </Button>
        </>
      }
    >
      <div className="space-y-4">
        {notice && (
          <Alert tone="success" onClose={() => setNotice(null)}>
            {notice}
          </Alert>
        )}
        {canDestroy && (
          <Alert tone="warning">
            Penerimaan ini masih memiliki {formatQty(remainingRejected)} unit barang ditolak yang belum diselesaikan.
            Musnahkan di tempat jika barang tidak dikembalikan ke pemasok.
          </Alert>
        )}
        <MetaList>
          <MetaItem label="Pemasok" value={receipt.vendor_name} />
          <MetaItem label="Cabang Penerima" value={receipt.outlet_name} />
          <MetaItem label="Metode Alokasi" value={ALLOCATION_LABELS[receipt.cost_allocation_method] ?? receipt.cost_allocation_method} />
          <MetaItem label="Ongkos Kirim" value={formatRupiah(toNumber(receipt.shipping_cost))} />
          <MetaItem label="Penanggung Ongkir" value={PAID_BY_LABELS[receipt.shipping_cost_paid_by] ?? receipt.shipping_cost_paid_by} />
          <MetaItem label="Kurir" value={receipt.courier_name ?? receipt.shipping_carrier_name ?? 'Internal'} />
          <MetaItem label="Nomor Resi" value={receipt.tracking_number ?? '-'} />
          <MetaItem label="Diterima Oleh" value={receipt.received_by_name ?? '-'} />
        </MetaList>

        <p className="text-xs leading-relaxed text-[var(--text-secondary)]">
          <span className="font-semibold text-[var(--text-primary)]">Waktu terima:</span> {formatDateTime(receipt.received_at)}
        </p>
        {receipt.notes && (
          <p className="text-xs leading-relaxed text-[var(--text-secondary)]">
            <span className="font-semibold text-[var(--text-primary)]">Catatan:</span> {receipt.notes}
          </p>
        )}

        {detailQuery.isLoading || hasOnlyDeviceItems ? null : (
          <AutoDraftDistributionPanel purchaseOrderId={receipt.purchase_order_id} receiptStatus={receipt.status} />
        )}

        <RegisteredDevicesPanel receipt={receipt} />

        {detailQuery.isLoading ? (
          <LoadingBlock label="Memuat rincian penerimaan..." />
        ) : (
          <div className="overflow-x-auto rounded-xl border border-[var(--border-card)]">
            <table className="w-full min-w-[820px] text-left text-sm">
              <thead>
                <tr className="border-b border-[var(--border-card)] bg-[var(--bg-muted)]/60 text-[10px] font-bold uppercase tracking-wider text-[var(--text-secondary)]">
                  <th className="px-3 py-2.5">Item</th>
                  <th className="px-3 py-2.5">Batch</th>
                  <th className="px-3 py-2.5">Kedaluwarsa</th>
                  <th className="px-3 py-2.5 text-right">Diterima</th>
                  <th className="px-3 py-2.5 text-right">Baik</th>
                  <th className="px-3 py-2.5 text-right">Ditolak</th>
                </tr>
              </thead>
              <tbody>
                {items.map((item) => (
                  <tr key={item.id} className="border-b border-[var(--border-card)] last:border-b-0">
                    <td className="px-3 py-2.5">
                      <div className="flex items-center gap-1.5">
                        <p className="text-xs font-semibold text-[var(--text-primary)]">{item.item_name}</p>
                        {item.item_type === 'DEVICE' && <Badge tone="info">DEV</Badge>}
                      </div>
                      <p className="font-mono text-[10px] text-[var(--text-secondary)]">
                        {item.item_code} · {item.unit_name}
                      </p>
                      {item.item_type === 'DEVICE' && (
                        <p className="text-[10px] text-[var(--text-secondary)]">
                          {[deviceTypeLabel(item.device_type), item.device_brand, item.device_model].filter(Boolean).join(' · ')}
                        </p>
                      )}
                      {item.item_type === 'DEVICE' && (item.device_units?.length ?? 0) > 0 && (
                        <p className="mt-0.5 font-mono text-[10px] text-[var(--text-secondary)]">
                          SN: {item.device_units?.map((unit) => unit.serial_number).join(', ')}
                        </p>
                      )}
                      {item.rejection_reason && <p className="mt-0.5 text-[10px] text-rose-500">Alasan tolak: {item.rejection_reason}</p>}
                    </td>
                    <td className="px-3 py-2.5 font-mono text-xs text-[var(--text-secondary)]">{item.batch_number ?? '-'}</td>
                    <td className="px-3 py-2.5 text-xs text-[var(--text-secondary)]">{formatDateID(item.expiry_date)}</td>
                    <td className="px-3 py-2.5 text-right text-xs">{formatQty(item.quantity_received)}</td>
                    <td className="px-3 py-2.5 text-right text-xs font-semibold">{formatQty(item.quantity_accepted)}</td>
                    <td className="px-3 py-2.5 text-right text-xs">{formatQty(item.quantity_rejected)}</td>
                  </tr>
                ))}
                {items.length === 0 && (
                  <tr>
                    <td colSpan={6} className="px-3 py-6 text-center text-xs text-[var(--text-secondary)]">
                      Belum ada item pada penerimaan ini.
                    </td>
                  </tr>
                )}
              </tbody>
              {items.length > 0 && (
                <tfoot className="text-xs">
                  <tr className="border-t border-[var(--border-card)]">
                    <td colSpan={3} className="px-3 py-1.5 text-right text-[var(--text-secondary)]">
                      Total Kuantitas
                    </td>
                    <td className="px-3 py-1.5 text-right font-semibold text-[var(--text-primary)]">{formatQty(totalReceived)}</td>
                    <td className="px-3 py-1.5 text-right font-semibold text-[var(--text-primary)]">{formatQty(totalAccepted)}</td>
                    <td className="px-3 py-1.5 text-right font-semibold text-[var(--text-primary)]">{formatQty(totalRejected)}</td>
                  </tr>
                  <tr>
                    <td colSpan={5} className="px-3 py-1.5 text-right text-[var(--text-secondary)]">
                      Ongkos Kirim ({PAID_BY_LABELS[receipt.shipping_cost_paid_by] ?? receipt.shipping_cost_paid_by})
                    </td>
                    <td className="px-3 py-1.5 text-right font-semibold text-[var(--text-primary)]">
                      {formatRupiah(toNumber(receipt.shipping_cost))}
                    </td>
                  </tr>
                  <tr className="border-t border-[var(--border-card)] bg-[var(--bg-muted)]/40">
                    <td colSpan={5} className="px-3 py-2.5 text-right text-sm font-bold text-[var(--text-primary)]">
                      Total Diterima Baik
                    </td>
                    <td className="px-3 py-2.5 text-right text-sm font-bold text-[var(--text-primary)]">{formatQty(totalAccepted)}</td>
                  </tr>
                </tfoot>
              )}
            </table>
          </div>
        )}

        {(receipt.write_offs ?? []).length > 0 && (
          <div className="space-y-2 rounded-xl border border-[var(--border-card)] p-3">
            <p className="text-[10px] font-bold uppercase tracking-wider text-[var(--text-secondary)]">
              Pemusnahan di Tempat Terkait
            </p>
            <div className="flex flex-wrap gap-2">
              {(receipt.write_offs ?? []).map((wof) => (
                <Link
                  key={wof.id}
                  to={`/waste/write-offs?search=${encodeURIComponent(wof.write_off_number)}`}
                  className="inline-flex items-center gap-1 rounded-full border border-[var(--border-card)] bg-[var(--bg-muted)]/60 px-2.5 py-1 font-mono text-[10px] font-semibold text-[var(--accent-primary)]"
                >
                  {wof.write_off_number}
                  <span className="font-sans font-normal text-[var(--text-secondary)]">
                    · {wof.status_label}
                    {wof.settlement_scheme_label ? ` · ${wof.settlement_scheme_label}` : ''}
                  </span>
                </Link>
              ))}
            </div>
          </div>
        )}
        <PermissionGuard permission="accounting:journal:read">
          <JournalEntriesPanel documentType="GOODS_RECEIPT" documentId={receipt.id} />
        </PermissionGuard>
      </div>

      {destroyOpen && (
        <DestroyOnSiteModal
          receipt={receipt}
          onClose={() => setDestroyOpen(false)}
          onSaved={(number) => {
            setDestroyOpen(false)
            setNotice(`Pemusnahan ${number} berhasil dibuat dan menunggu persetujuan.`)
            void queryClient.invalidateQueries({ queryKey: ['purchasing-receipt', receipt.id] })
            void queryClient.invalidateQueries({ queryKey: ['purchasing-receipts'] })
            pushSuccess(`Dokumen ${number} menunggu persetujuan.`)
          }}
        />
      )}
    </Modal>
  )
}

const SETTLEMENT_SCHEME_OPTIONS = [
  { value: 'FINANCIAL_CREDIT', label: 'Kredit Finansial dari Pemasok' },
  { value: 'REPLACEMENT', label: 'Penggantian Barang oleh Pemasok' },
  { value: 'INTERNAL_LOSS', label: 'Kerugian Internal Klinik' },
]

interface DestroyRowState {
  quantity: string
  wasteTypeId: string
  weight: string
}

function DestroyOnSiteModal({
  receipt,
  onClose,
  onSaved,
}: {
  receipt: GoodsReceiptRow
  onClose: () => void
  onSaved: (writeOffNumber: string) => void
}) {
  const candidates = (receipt.items ?? []).filter((item) => toNumber(item.rejected_remaining_quantity) > 0)
  const [scheme, setScheme] = useState('FINANCIAL_CREDIT')
  const [photo, setPhoto] = useState('')
  const [notes, setNotes] = useState('')
  const [error, setError] = useState<string | null>(null)
  const [rows, setRows] = useState<Record<string, DestroyRowState>>(() => {
    const initial: Record<string, DestroyRowState> = {}
    for (const item of candidates) {
      initial[item.id] = {
        quantity: String(toNumber(item.rejected_remaining_quantity)),
        wasteTypeId: '',
        weight: '0',
      }
    }
    return initial
  })

  const wasteOptionsQuery = useQuery({ queryKey: ['waste-options'], queryFn: () => wasteApi.options() })
  const wasteTypes: WasteType[] = (wasteOptionsQuery.data?.waste_types ?? []).filter((wasteType) => wasteType.is_active)

  const mutation = useMutation({
    mutationFn: () => {
      const items = candidates
        .map((item) => {
          const row = rows[item.id]
          return {
            goods_receipt_item_id: item.id,
            quantity_to_destroy: Number(row?.quantity ?? 0),
            waste_type_id: Number(row?.wasteTypeId ?? 0),
            estimated_weight_kilogram: Number(row?.weight ?? 0),
          }
        })
        .filter((item) => item.quantity_to_destroy > 0)
      return purchasingApi.destroyOnSite(receipt.id, {
        settlement_scheme: scheme,
        evidence_photo_url: photo.trim(),
        notes: notes.trim(),
        items,
      })
    },
    onSuccess: (result) => onSaved(result.write_off_number),
    onError: (err) => setError(extractErrorMessage(err, 'Gagal membuat pemusnahan di tempat')),
  })

  const submitDisabled =
    mutation.isPending ||
    photo.trim() === '' ||
    candidates.length === 0 ||
    candidates.some((item) => {
      const row = rows[item.id]
      if (!row || Number(row.quantity || 0) <= 0) return false
      return row.wasteTypeId.trim() === ''
    })

  return (
    <Modal
      title="Musnahkan di Tempat"
      description={`Barang ditolak QC pada ${receipt.goods_receipt_number}`}
      onClose={onClose}
      width="max-w-4xl"
      footer={
        <div className="flex justify-end gap-2">
          <Button variant="secondary" onClick={onClose} disabled={mutation.isPending}>
            Batal
          </Button>
          <Button variant="danger" disabled={submitDisabled} onClick={() => mutation.mutate()}>
            Buat Pemusnahan
          </Button>
        </div>
      }
    >
      <div className="space-y-4">
        {error && (
          <Alert tone="error" onClose={() => setError(null)}>
            {error}
          </Alert>
        )}
        <Alert tone="warning">
          Barang ditolak QC tidak pernah masuk stok. Pemusnahan di tempat akan membuat dokumen pemusnahan non-stok dan
          menyelesaikan sisa kuantitas ditolak agar tidak dapat diretur dua kali.
        </Alert>
        <div className="grid gap-3 sm:grid-cols-2">
          <Field label="Skema Penyelesaian Pemasok" required>
            <SelectInput value={scheme} onChange={(event) => setScheme(event.target.value)}>
              {SETTLEMENT_SCHEME_OPTIONS.map((option) => (
                <option key={option.value} value={option.value}>
                  {option.label}
                </option>
              ))}
            </SelectInput>
          </Field>
          <EvidencePhotoUploader
            label="Foto Bukti Pemusnahan"
            value={photo}
            onChange={setPhoto}
            required
            hint="Unggah foto barang yang dimusnahkan di tempat (JPG/PNG/WEBP, maks. 5MB)."
          />
        </div>
        <div className="overflow-x-auto rounded-xl border border-[var(--border-card)]">
          <table className="w-full min-w-[720px] text-left text-xs">
            <thead className="bg-[var(--bg-muted)]/60 text-[10px] font-bold uppercase tracking-wider text-[var(--text-secondary)]">
              <tr>
                <th className="px-3 py-2">Item</th>
                <th className="px-3 py-2 text-right">Sisa Ditolak</th>
                <th className="px-3 py-2 text-right">Kuantitas Dimusnahkan</th>
                <th className="px-3 py-2">Jenis Limbah B3</th>
                <th className="px-3 py-2 text-right">Perkiraan Berat (Kg)</th>
              </tr>
            </thead>
            <tbody>
              {candidates.map((item) => {
                const row = rows[item.id]
                return (
                  <tr key={item.id} className="border-t border-[var(--border-card)]">
                    <td className="px-3 py-2">
                      <p className="font-semibold text-[var(--text-primary)]">{item.item_name}</p>
                      <p className="font-mono text-[10px] text-[var(--text-secondary)]">
                        {item.item_code} · {item.unit_name}
                      </p>
                    </td>
                    <td className="px-3 py-2 text-right">{formatQty(item.rejected_remaining_quantity)}</td>
                    <td className="px-3 py-2">
                      <TextInput
                        type="number"
                        min={0}
                        max={toNumber(item.rejected_remaining_quantity)}
                        step="0.0001"
                        value={row?.quantity ?? ''}
                        onChange={(event) =>
                          setRows((current) => ({
                            ...current,
                            [item.id]: { ...current[item.id], quantity: event.target.value },
                          }))
                        }
                      />
                    </td>
                    <td className="px-3 py-2">
                      <SelectInput
                        aria-label={`Jenis limbah ${item.item_name}`}
                        value={row?.wasteTypeId ?? ''}
                        onChange={(event) =>
                          setRows((current) => ({
                            ...current,
                            [item.id]: { ...current[item.id], wasteTypeId: event.target.value },
                          }))
                        }
                      >
                        <option value="">Pilih jenis limbah</option>
                        {wasteTypes.map((wasteType) => (
                          <option key={wasteType.id} value={wasteType.id}>
                            {wasteType.name}
                          </option>
                        ))}
                      </SelectInput>
                    </td>
                    <td className="px-3 py-2">
                      <TextInput
                        type="number"
                        min={0}
                        step="0.0001"
                        value={row?.weight ?? '0'}
                        onChange={(event) =>
                          setRows((current) => ({
                            ...current,
                            [item.id]: { ...current[item.id], weight: event.target.value },
                          }))
                        }
                      />
                    </td>
                  </tr>
                )
              })}
            </tbody>
          </table>
        </div>
        <Field label="Catatan">
          <TextArea rows={2} value={notes} onChange={(event) => setNotes(event.target.value)} placeholder="Kondisi barang, saksi, atau nomor berita acara..." />
        </Field>
      </div>
    </Modal>
  )
}

interface ReceiptDeviceUnit {
  serialNumber: string
  warrantyExpiresAt: string
  roomId: string
}

interface ReceiptLine {
  key: string
  orderItem: PurchaseOrderItem
  quantityReceived: string
  quantityAccepted: string
  quantityRejected: string
  batchNumber: string
  expiryDate: string
  rejectionReason: string
  deviceUnits: ReceiptDeviceUnit[]
}

function ReceiptFormModal({
  outletId,
  initialOrderId = '',
  initialShipmentId = '',
  onClose,
  onSaved,
}: {
  outletId: number | null
  initialOrderId?: string
  initialShipmentId?: string
  onClose: () => void
  onSaved: (message: string) => void
}) {
  const [orderId, setOrderId] = useState(initialOrderId)
  const [destinationOutletId, setDestinationOutletId] = useState<number | ''>(outletId ?? '')
  const [selectedOption, setSelectedOption] = useState<DocumentSelectOption<PurchaseOrderRow> | null>(null)
  const [shippingCost, setShippingCost] = useState('0')
  const [paidBy, setPaidBy] = useState('BUYER')
  const [method, setMethod] = useState('BY_VALUE')
  const [courierId, setCourierId] = useState('')
  const [tracking, setTracking] = useState('')
  const [notes, setNotes] = useState('')
  const [lines, setLines] = useState<ReceiptLine[]>([])
  const [error, setError] = useState<string | null>(null)
  const loadedOrderRef = useRef('')

  const deviceOptionsQuery = useQuery({
    queryKey: ['master-device-options', destinationOutletId],
    queryFn: () => deviceApi.options(destinationOutletId === '' ? '' : destinationOutletId),
    enabled: destinationOutletId !== '',
  })
  const roomOptions = (deviceOptionsQuery.data?.rooms ?? []).filter(
    (room) => destinationOutletId === '' || room.outlet_id === Number(destinationOutletId),
  )

  const syncDeviceUnits = (units: ReceiptDeviceUnit[], count: number): ReceiptDeviceUnit[] => {
    const target = Math.max(0, count)
    const next = units.slice(0, target)
    while (next.length < target) {
      next.push({ serialNumber: '', warrantyExpiresAt: '', roomId: '' })
    }
    return next
  }

  const updateDeviceUnit = (lineKey: string, unitIndex: number, patch: Partial<ReceiptDeviceUnit>) => {
    setLines((current) =>
      current.map((row) =>
        row.key === lineKey
          ? {
              ...row,
              deviceUnits: row.deviceUnits.map((unit, index) => (index === unitIndex ? { ...unit, ...patch } : unit)),
            }
          : row,
      ),
    )
  }

  const orderQuery = useQuery({
    queryKey: ['purchasing-order', orderId],
    queryFn: () => purchasingApi.getOrder(orderId),
    enabled: Boolean(orderId),
  })
  const order: PurchaseOrderRow | null =
    (orderQuery.data && orderQuery.data.id === orderId ? orderQuery.data : null) ?? selectedOption?.raw ?? null
  const hasDeliveryFreight = order?.has_delivery_freight === true
  const linkedShipments = order?.linked_shipments ?? []

  const loadOrderLines = (selected: PurchaseOrderRow, preferredShipmentId = '') => {    const pod =
      (selected.linked_shipments ?? []).find((shipment) => shipment.id === preferredShipmentId) ??
      (selected.linked_shipments ?? [])[0]
    const podItems = new Map(
      (pod?.items ?? []).map((item) => [
        `${item.item_type}:${item.product_id ?? 0}:${item.ingredient_id ?? 0}:${item.unit_id}`,
        item,
      ]),
    )
    setLines(
      (selected.items ?? [])
        .filter((item) => toNumber(item.remaining_quantity) > 0)
        .map((item) => {
          const remaining = toNumber(item.remaining_quantity)
          const podItem = podItems.get(
            `${item.item_type}:${item.product_id ?? 0}:${item.ingredient_id ?? 0}:${item.unit_id}`,
          )
          let received = remaining
          let accepted = remaining
          let rejected = 0
          let rejectionReason = ''
          if (podItem) {
            const damaged = toNumber(podItem.quantity_damaged)
            const good = toNumber(podItem.quantity_received)
            received = Math.min(remaining, good + damaged)
            accepted = Math.min(received, good)
            rejected = Math.max(0, received - accepted)
            if (rejected > 0) {
              rejectionReason = `Barang rusak tercatat pada bukti terima ${pod?.shipment_number ?? 'Surat Jalan'}`
            }
          }
          return {
            key: item.id,
            orderItem: item,
            quantityReceived: String(received),
            quantityAccepted: String(accepted),
            quantityRejected: String(rejected),
            batchNumber: '',
            expiryDate: '',
            rejectionReason,
            deviceUnits:
              item.item_type === 'DEVICE'
                ? Array.from({ length: Math.max(0, Math.round(accepted)) }, () => ({
                    serialNumber: '',
                    warrantyExpiresAt: '',
                    roomId: '',
                  }))
                : [],
          }
        }),
    )
  }

  // Detail PO memuat tautan POD dari modul delivery; muat sekali per dokumen
  // agar isian pengguna tidak tertimpa saat query melakukan refetch.
  useEffect(() => {
    const selected = orderQuery.data
    if (!selected || loadedOrderRef.current === selected.id) return
    loadedOrderRef.current = selected.id
    setOrderId(selected.id)
    setSelectedOption(purchaseOrderToOption(selected))
    if (selected.has_delivery_freight) setShippingCost('0')
    loadOrderLines(selected, initialShipmentId)
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [orderQuery.data, initialShipmentId])

  useEffect(() => {
    if (hasDeliveryFreight) setShippingCost('0')
  }, [hasDeliveryFreight])

  const fetchOrders = async (query: string) => {
    const rows = await purchasingApi.availableOrders(destinationOutletId === '' ? null : destinationOutletId, query, 15)
    return rows.map(purchaseOrderToOption)
  }

  const handleSelectOrder = (option: DocumentSelectOption<PurchaseOrderRow> | null) => {
    setSelectedOption(option)
    setLines([])
    loadedOrderRef.current = ''
    setOrderId(option?.raw.id ?? '')
    if (option?.raw.has_delivery_freight) setShippingCost('0')
    if (option?.raw.items?.length) loadOrderLines(option.raw, initialShipmentId)
  }

  const buildPayload = (): GoodsReceiptPayload => {
    if (!order) throw new Error('Pilih pesanan pembelian terlebih dahulu.')
    if (!destinationOutletId) throw new Error('Cabang penerima wajib dipilih.')
    if (lines.length === 0) throw new Error('Tidak ada item yang dapat diterima dari pesanan ini.')
    const items: GoodsReceiptItemPayload[] = lines.map((line) => {
      const received = Number(line.quantityReceived || 0)
      const accepted = Number(line.quantityAccepted || 0)
      const rejected = Number(line.quantityRejected || 0)
      if (!Number.isFinite(received) || !Number.isFinite(accepted) || !Number.isFinite(rejected)) {
        throw new Error(`Kuantitas ${line.orderItem.item_name} tidak valid.`)
      }
      if (Math.abs(accepted + rejected - received) > 0.00005) {
        throw new Error(`Kuantitas baik + ditolak ${line.orderItem.item_name} harus sama dengan kuantitas diterima.`)
      }
      if (rejected > 0 && !line.rejectionReason.trim()) {
        throw new Error(`Alasan penolakan ${line.orderItem.item_name} wajib diisi.`)
      }
      if (received > toNumber(line.orderItem.remaining_quantity)) {
        throw new Error(`Kuantitas ${line.orderItem.item_name} melebihi sisa pesanan.`)
      }
      const isDevice = line.orderItem.item_type === 'DEVICE'
      if (isDevice) {
        if (!Number.isInteger(accepted)) {
          throw new Error(`Kuantitas baik perangkat ${line.orderItem.item_name} harus bilangan bulat.`)
        }
        if (line.deviceUnits.length !== accepted) {
          throw new Error(`Nomor seri perangkat ${line.orderItem.item_name} harus ${accepted} unit.`)
        }
        const seen = new Set<string>()
        for (const unit of line.deviceUnits) {
          const serial = unit.serialNumber.trim()
          if (!serial) {
            throw new Error(`Nomor seri perangkat ${line.orderItem.item_name} wajib diisi lengkap.`)
          }
          const key = serial.toLowerCase()
          if (seen.has(key)) {
            throw new Error(`Nomor seri ${serial} duplikat dalam penerimaan.`)
          }
          seen.add(key)
        }
      }
      return {
        purchase_order_item_id: line.orderItem.id,
        item_type: line.orderItem.item_type,
        product_id: line.orderItem.product_id,
        ingredient_id: line.orderItem.ingredient_id,
        device_type: line.orderItem.device_type ?? null,
        device_name: line.orderItem.device_name ?? null,
        device_brand: line.orderItem.device_brand ?? null,
        device_model: line.orderItem.device_model ?? null,
        reference_device_id: line.orderItem.reference_device_id ?? null,
        unit_id: line.orderItem.unit_id,
        quantity_received: received,
        quantity_accepted: accepted,
        quantity_rejected: rejected,
        batch_number: line.batchNumber.trim() || null,
        expiry_date: line.expiryDate || null,
        rejection_reason: line.rejectionReason.trim() || null,
        serial_numbers: isDevice ? line.deviceUnits.map((unit) => unit.serialNumber.trim()) : [],
        device_units: isDevice
          ? line.deviceUnits.map((unit) => ({
              serial_number: unit.serialNumber.trim(),
              warranty_expires_at: unit.warrantyExpiresAt || null,
              room_id: unit.roomId ? Number(unit.roomId) : null,
            }))
          : undefined,
      }
    })
    return {
      purchase_order_id: order.id,
      receiver_company_id: order.buyer_company_id,
      destination_outlet_id: Number(destinationOutletId),
      courier_id: courierId ? Number(courierId) : null,
      shipping_carrier_name: null,
      tracking_number: tracking.trim() || null,
      shipping_cost: Number(shippingCost || 0),
      shipping_cost_paid_by: paidBy,
      cost_allocation_method: method,
      notes: notes.trim() || null,
      items,
    }
  }

  const previewPayload = useMemo(() => {
    try {
      if (!order || toNumber(shippingCost) <= 0 || paidBy === 'SUPPLIER') return null
      return buildPayload()
    } catch {
      return null
    }
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [order, shippingCost, paidBy, method, lines])

  const previewQuery = useQuery({
    queryKey: ['purchasing-receipt-preview', previewPayload],
    queryFn: () => purchasingApi.previewAllocation(previewPayload as GoodsReceiptPayload),
    enabled: Boolean(previewPayload),
    retry: false,
  })
  const preview: CostAllocationResult | undefined = previewQuery.data

  const saveMutation = useMutation({
    mutationFn: () => purchasingApi.createReceipt(buildPayload()),
    onSuccess: () => onSaved('Penerimaan barang berhasil disimpan sebagai draf. Silakan posting dari daftar.'),
    onError: (err) => setError(extractErrorMessage(err, 'Gagal menyimpan penerimaan barang')),
  })

  const dimensionWarning =
    (method === 'BY_WEIGHT' || method === 'BY_VOLUME') &&
    lines.some((line) => (method === 'BY_WEIGHT' ? toNumber(line.orderItem.weight_gram) : toNumber(line.orderItem.volume_cubic_centimeter)) <= 0)

  return (
    <Modal
      title="Buat Penerimaan Barang"
      description="Isi kuantitas fisik, kontrol kualitas, dan ongkos kirim. Pratinjau alokasi HPP dihitung langsung."
      onClose={onClose}
      width="max-w-6xl"
      footer={
        <>
          <Button variant="secondary" onClick={onClose}>
            Batal
          </Button>
          <Button
            variant="primary"
            disabled={saveMutation.isPending}
            onClick={() => {
              setError(null)
              saveMutation.mutate()
            }}
          >
            Simpan Draf Penerimaan
          </Button>
        </>
      }
    >
      <div className="space-y-4">
        {error && (
          <p className="rounded-lg bg-rose-500/10 px-3 py-2 text-xs font-semibold leading-relaxed text-rose-700 dark:text-rose-300">
            {error}
          </p>
        )}

        <div className="grid gap-3 md:grid-cols-2 lg:grid-cols-3">
          <Field label="Pesanan Pembelian" required>
            <DebouncedDocumentSelect
              value={selectedOption}
              onChange={handleSelectOrder}
              fetcher={fetchOrders}
              queryKeyPrefix={['purchasing-available-orders', destinationOutletId]}
              placeholder="Cari nomor PO, pemasok, atau cabang..."
              ariaLabel="Cari pesanan pembelian"
              emptyTitle="Pesanan pembelian tidak ditemukan"
              emptyDescription="Hanya PO disetujui atau diterima sebagian yang dapat dipilih."
            />
          </Field>
          <Field label="Kurir">
            <DebouncedCourierSelect
              valueId={courierId ? Number(courierId) : null}
              onChange={(courier) => setCourierId(courier ? String(courier.id) : '')}
              placeholder="Pilih kurir (opsional)"
              ariaLabel="Kurir penerimaan barang"
              testId="grn-form-courier"
            />
          </Field>
          <Field label="Cabang Tujuan" required>
            <DebouncedOutletSelect
              valueId={destinationOutletId}
              onChange={(outlet) => setDestinationOutletId(outlet?.id ?? '')}
              placeholder="Pilih cabang penerima"
              ariaLabel="Cabang tujuan penerimaan"
              required
              testId="grn-form-outlet"
            />
          </Field>
          <Field label="Nomor Resi">
            <TextInput value={tracking} onChange={(event) => setTracking(event.target.value)} placeholder="Opsional" />
          </Field>
          <Field label="Ongkos Kirim">
            <TextInput
              type="number"
              min="0"
              step="any"
              value={hasDeliveryFreight ? '0' : shippingCost}
              disabled={hasDeliveryFreight}
              aria-label="Ongkos kirim penerimaan"
              onChange={(event) => setShippingCost(event.target.value)}
            />
          </Field>
          <Field label="Penanggung Ongkir">
            <SelectInput value={paidBy} onChange={(event) => setPaidBy(event.target.value)}>
              {Object.entries(PAID_BY_LABELS).map(([value, label]) => (
                <option key={value} value={value}>
                  {label}
                </option>
              ))}
            </SelectInput>
          </Field>
          <Field label="Metode Alokasi Biaya">
            <SelectInput value={method} onChange={(event) => setMethod(event.target.value)}>
              {Object.entries(ALLOCATION_LABELS).map(([value, label]) => (
                <option key={value} value={value}>
                  {label}
                </option>
              ))}
            </SelectInput>
          </Field>
          <div className="md:col-span-2 lg:col-span-3">
            <Field label="Catatan">
              <TextArea rows={2} value={notes} onChange={(event) => setNotes(event.target.value)} placeholder="Kondisi kemasan, catatan pemeriksaan, dsb." />
            </Field>
          </div>
        </div>

        {hasDeliveryFreight && (
          <Alert tone="info">
            <span className="block space-y-1">
              <span className="block font-semibold">
                Ongkos kirim sudah tercatat pada modul pengiriman sebesar {formatRupiah(toNumber(order?.delivery_freight_total))}.
              </span>
              <span className="block text-xs">
                {linkedShipments.length > 0
                  ? `Surat jalan terkait: ${linkedShipments.map((shipment) => shipment.shipment_number).join(', ')}. `
                  : ''}
                Input ongkos kirim GRN dikunci ke Rp 0 agar HPP tidak terbebani ganda.
              </span>
            </span>
          </Alert>
        )}

        {dimensionWarning && (
          <Alert tone="warning">
            <span className="flex items-center gap-2">
              <AlertTriangle className="h-4 w-4" />
              Sebagian item belum memiliki {method === 'BY_WEIGHT' ? 'berat' : 'volume'} pada master. Lengkapi dimensi item atau pilih metode alokasi lain.
            </span>
          </Alert>
        )}

        {orderQuery.isLoading && <LoadingBlock label="Memuat item pesanan..." />}

        {lines.length > 0 && (
          <div className="space-y-2">
            <h3 className="text-xs font-bold uppercase tracking-wider text-[var(--text-secondary)]">Item Diterima</h3>
            {lines.map((line, index) => (
              <div key={line.key} className="grid gap-2 border-b border-[var(--border-card)] pb-3 last:border-b-0 last:pb-0 md:grid-cols-12">
                <div className="md:col-span-3">
                  <p className="text-[10px] font-bold uppercase tracking-wider text-[var(--text-secondary)]">Item {index + 1}</p>
                  <p className="text-xs font-semibold text-[var(--text-primary)]">{line.orderItem.item_name}</p>
                  <p className="font-mono text-[10px] text-[var(--text-secondary)]">
                    {line.orderItem.item_code} · {line.orderItem.unit_name}
                  </p>
                  <p className="mt-1 text-[10px] text-[var(--text-secondary)]">Sisa pesanan {formatQty(line.orderItem.remaining_quantity)}</p>
                  {toNumber(line.orderItem.rejected_unsettled_qty) > 0 && (
                    <div className="mt-1 space-y-1">
                      <Badge tone="warning">Kirim Ulang / Pengganti QC</Badge>
                      <p className="text-[10px] text-[var(--text-secondary)]">
                        Sisa penolakan QC belum diselesaikan finansial: {formatQty(line.orderItem.rejected_unsettled_qty)} {line.orderItem.unit_name}
                      </p>
                    </div>
                  )}
                </div>
                <div className="md:col-span-1">
                  <Field label="Diterima">
                    <TextInput
                      type="number"
                      min="0"
                      step="any"
                      value={line.quantityReceived}
                      aria-label={`Kuantitas diterima ${line.orderItem.item_name}`}
                      onChange={(event) => {
                        const received = event.target.value
                        const rejectedNumber = Number(received || 0) - Number(line.quantityAccepted || 0)
                        setLines((current) =>
                          current.map((row) => (row.key === line.key ? { ...row, quantityReceived: received, quantityRejected: String(Math.max(0, rejectedNumber)) } : row)),
                        )
                      }}
                    />
                  </Field>
                </div>
                <div className="md:col-span-1">
                  <Field label="Baik">
                    <TextInput
                      type="number"
                      min="0"
                      step="any"
                      value={line.quantityAccepted}
                      aria-label={`Kuantitas baik ${line.orderItem.item_name}`}
                      onChange={(event) => {
                        const accepted = event.target.value
                        const rejectedNumber = Number(line.quantityReceived || 0) - Number(accepted || 0)
                        setLines((current) =>
                          current.map((row) =>
                            row.key === line.key
                              ? {
                                  ...row,
                                  quantityAccepted: accepted,
                                  quantityRejected: String(Math.max(0, rejectedNumber)),
                                  deviceUnits:
                                    row.orderItem.item_type === 'DEVICE'
                                      ? syncDeviceUnits(row.deviceUnits, Math.max(0, Math.round(Number(accepted || 0))))
                                      : row.deviceUnits,
                                }
                              : row,
                          ),
                        )
                      }}
                    />
                  </Field>
                </div>
                <div className="md:col-span-1">
                  <Field label="Ditolak">
                    <TextInput
                      type="number"
                      min="0"
                      step="any"
                      value={line.quantityRejected}
                      aria-label={`Kuantitas ditolak ${line.orderItem.item_name}`}
                      onChange={(event) => {
                        const rejected = event.target.value
                        const acceptedNumber = Number(line.quantityReceived || 0) - Number(rejected || 0)
                        setLines((current) =>
                          current.map((row) =>
                            row.key === line.key
                              ? {
                                  ...row,
                                  quantityRejected: rejected,
                                  quantityAccepted: String(Math.max(0, acceptedNumber)),
                                  deviceUnits:
                                    row.orderItem.item_type === 'DEVICE'
                                      ? syncDeviceUnits(row.deviceUnits, Math.max(0, Math.round(acceptedNumber)))
                                      : row.deviceUnits,
                                }
                              : row,
                          ),
                        )
                      }}
                    />
                  </Field>
                </div>
                {line.orderItem.item_type === 'DEVICE' ? (
                  <div className="md:col-span-4">
                    <Field label="Metadata Perangkat">
                      <div className="rounded-xl border border-[var(--border-card)] bg-[var(--bg-app-alt)] px-3 py-2 text-xs text-[var(--text-primary)]">
                        <span className="font-semibold">{line.orderItem.item_name}</span>
                        <span className="mt-0.5 block text-[10px] text-[var(--text-secondary)]">
                          {[deviceTypeLabel(line.orderItem.device_type), line.orderItem.device_brand, line.orderItem.device_model]
                            .filter(Boolean)
                            .join(' · ') || 'Perangkat'}
                        </span>
                        <span className="mt-1 block text-[10px] text-[var(--text-secondary)]">
                          Kode perangkat (DEV-) dibuat otomatis saat penerimaan diposting.
                        </span>
                      </div>
                    </Field>
                  </div>
                ) : (
                  <>
                    <div className="md:col-span-2">
                      <Field label="Nomor Batch">
                        <TextInput
                          value={line.batchNumber}
                          onChange={(event) => setLines((current) => current.map((row) => (row.key === line.key ? { ...row, batchNumber: event.target.value } : row)))}
                          placeholder="Otomatis bila kosong"
                        />
                      </Field>
                    </div>
                    <div className="md:col-span-2">
                      <Field label="Kedaluwarsa">
                        <TextInput
                          type="date"
                          value={line.expiryDate}
                          onChange={(event) => setLines((current) => current.map((row) => (row.key === line.key ? { ...row, expiryDate: event.target.value } : row)))}
                        />
                      </Field>
                    </div>
                  </>
                )}
                <div className="md:col-span-2">
                  <Field label="Alasan Tolak">
                    <TextInput
                      value={line.rejectionReason}
                      aria-label={`Alasan tolak ${line.orderItem.item_name}`}
                      onChange={(event) => setLines((current) => current.map((row) => (row.key === line.key ? { ...row, rejectionReason: event.target.value } : row)))}
                      placeholder="Wajib bila ada barang ditolak"
                    />
                  </Field>
                </div>
                {line.orderItem.item_type === 'DEVICE' && (
                  <div className="md:col-span-12">
                    <div className="rounded-xl border border-[var(--border-card)] bg-[var(--bg-app-alt)]/40 p-3">
                      <div className="mb-2 flex flex-wrap items-center justify-between gap-2">
                        <div className="flex items-center gap-2">
                          <Badge tone="info">DEV</Badge>
                          <span className="text-xs font-semibold text-[var(--text-primary)]">
                            Unit Perangkat Baik ({line.deviceUnits.length})
                          </span>
                        </div>
                        <span className="text-[10px] text-[var(--text-secondary)]">
                          Satu nomor seri per unit fisik, wajib unik.
                        </span>
                      </div>
                      {line.deviceUnits.length === 0 ? (
                        <p className="text-xs text-[var(--text-secondary)]">
                          Tidak ada unit baik untuk didaftarkan. Naikkan kuantitas baik untuk mengisi nomor seri.
                        </p>
                      ) : (
                        <div className="overflow-x-auto">
                          <table className="w-full min-w-[640px] text-left text-xs">
                            <thead>
                              <tr className="text-[10px] font-bold uppercase tracking-wider text-[var(--text-secondary)]">
                                <th className="px-2 py-1.5">#</th>
                                <th className="px-2 py-1.5">Nomor Seri</th>
                                <th className="px-2 py-1.5">Garansi Berakhir</th>
                                <th className="px-2 py-1.5">Ruangan</th>
                              </tr>
                            </thead>
                            <tbody>
                              {line.deviceUnits.map((unit, unitIndex) => (
                                <tr key={unitIndex} className="border-t border-[var(--border-card)]">
                                  <td className="px-2 py-1.5 text-[var(--text-secondary)]">{unitIndex + 1}</td>
                                  <td className="px-2 py-1.5">
                                    <TextInput
                                      value={unit.serialNumber}
                                      aria-label={`Nomor seri unit ${unitIndex + 1} ${line.orderItem.item_name}`}
                                      onChange={(event) => updateDeviceUnit(line.key, unitIndex, { serialNumber: event.target.value })}
                                      placeholder="SN perangkat"
                                    />
                                  </td>
                                  <td className="px-2 py-1.5">
                                    <TextInput
                                      type="date"
                                      value={unit.warrantyExpiresAt}
                                      aria-label={`Garansi unit ${unitIndex + 1} ${line.orderItem.item_name}`}
                                      onChange={(event) => updateDeviceUnit(line.key, unitIndex, { warrantyExpiresAt: event.target.value })}
                                    />
                                  </td>
                                  <td className="px-2 py-1.5">
                                    <SelectInput
                                      value={unit.roomId}
                                      aria-label={`Ruangan unit ${unitIndex + 1} ${line.orderItem.item_name}`}
                                      onChange={(event) => updateDeviceUnit(line.key, unitIndex, { roomId: event.target.value })}
                                    >
                                      <option value="">Belum ditentukan</option>
                                      {roomOptions.map((room) => (
                                        <option key={room.id} value={room.id}>{room.name}</option>
                                      ))}
                                    </SelectInput>
                                  </td>
                                </tr>
                              ))}
                            </tbody>
                          </table>
                        </div>
                      )}
                    </div>
                  </div>
                )}
              </div>
            ))}
          </div>
        )}

        {previewPayload && (
          <div className="space-y-2">
            <h3 className="text-xs font-bold uppercase tracking-wider text-[var(--text-secondary)]">Pratinjau Alokasi Ongkos Kirim</h3>
            {previewQuery.isError ? (
              <Alert tone="warning">{extractErrorMessage(previewQuery.error, 'Pratinjau alokasi belum dapat dihitung')}</Alert>
            ) : preview ? (
              <div className="overflow-x-auto rounded-xl border border-[var(--border-card)]">
                <table className="w-full min-w-[720px] text-left text-sm">
                  <thead>
                    <tr className="border-b border-[var(--border-card)] bg-[var(--bg-muted)]/60 text-[10px] font-bold uppercase tracking-wider text-[var(--text-secondary)]">
                      <th className="px-3 py-2.5">Item</th>
                      <th className="px-3 py-2.5 text-right">Porsi</th>
                      <th className="px-3 py-2.5 text-right">Alokasi Ongkir</th>
                      <th className="px-3 py-2.5 text-right">Kenaikan HPP / Satuan Dasar</th>
                      <th className="px-3 py-2.5 text-right">HPP Setelah Alokasi</th>
                    </tr>
                  </thead>
                  <tbody>
                    {preview.lines.map((line) => (
                      <tr key={`${line.item_code}-${line.item_name}`} className="border-b border-[var(--border-card)] last:border-b-0">
                        <td className="px-3 py-2.5">
                          <p className="text-xs font-semibold text-[var(--text-primary)]">{line.item_name}</p>
                          <p className="font-mono text-[10px] text-[var(--text-secondary)]">{line.item_code}</p>
                        </td>
                        <td className="px-3 py-2.5 text-right text-xs">{formatPct(line.portion_percent)}</td>
                        <td className="px-3 py-2.5 text-right text-xs font-semibold">{formatRupiah(toNumber(line.allocated_amount))}</td>
                        <td className="px-3 py-2.5 text-right text-xs text-sky-600">{formatRupiah(toNumber(line.unit_cost_increase))}</td>
                        <td className="px-3 py-2.5 text-right text-xs font-semibold">
                          {formatRupiah(toNumber(line.base_unit_cost) + toNumber(line.unit_cost_increase))}
                        </td>
                      </tr>
                    ))}
                  </tbody>
                  <tfoot>
                    <tr className="border-t border-[var(--border-card)] bg-[var(--bg-muted)]/40 text-xs font-bold text-[var(--text-primary)]">
                      <td className="px-3 py-2.5" colSpan={2}>
                        Total Alokasi Ongkos Kirim
                      </td>
                      <td className="px-3 py-2.5 text-right">{formatRupiah(toNumber(preview.shipping_cost))}</td>
                      <td className="px-3 py-2.5" colSpan={2} />
                    </tr>
                  </tfoot>
                </table>
              </div>
            ) : (
              <LoadingBlock label="Menghitung alokasi ongkos kirim..." />
            )}
          </div>
        )}
      </div>
    </Modal>
  )
}

/**
 * Panel distribusi alokasi FIFO: kepala inventori dapat menggeser prioritas
 * cabang peminta selama draf transfer belum disetujui. Total stok terkunci
 * tidak berubah; backend menghitung ulang pembagian kuota secara FIFO.
 */
function RegisteredDevicesPanel({ receipt }: { receipt: GoodsReceiptRow }) {
  const devices = receipt.registered_devices ?? []
  if (devices.length === 0) return null

  const sourceOutletId = receipt.destination_outlet_id
  const targetOutletId = devices.find((device) => device.target_ir_outlet_id !== null)?.target_ir_outlet_id ?? null
  const transferable = devices.filter(
    (device) => device.operational_status === 'AVAILABLE' && device.current_outlet_id === sourceOutletId,
  )
  const alreadyAtTarget = targetOutletId !== null && targetOutletId === sourceOutletId
  const linkedItemRequestIds = Array.from(
    new Set(devices.map((device) => device.item_request_id).filter((value): value is string => Boolean(value))),
  )
  const linkedItemRequestId = linkedItemRequestIds.length === 1 ? linkedItemRequestIds[0] : null
  const buildTransferHref = (deviceIds: number[]) => {
    const params = new URLSearchParams({
      create: '1',
      goods_receipt_id: receipt.id,
    })
    if (linkedItemRequestId) {
      params.set('item_request_id', linkedItemRequestId)
    }
    params.set('source_outlet_id', String(sourceOutletId))
    if (targetOutletId !== null && targetOutletId !== sourceOutletId) {
      params.set('destination_outlet_id', String(targetOutletId))
    }
    params.set('device_ids', deviceIds.join(','))
    return `/inventory/transfers?${params.toString()}`
  }
  const transferHref = buildTransferHref(transferable.map((device) => device.id))
  const transferableIds = new Set(transferable.map((device) => device.id))

  return (
    <section className="rounded-xl border border-[var(--border-card)] bg-[var(--bg-surface)]">
      <header className="flex flex-col gap-2 border-b border-[var(--border-card)] px-4 py-3 sm:flex-row sm:items-center sm:justify-between">
        <div>
          <p className="text-sm font-semibold text-[var(--text-primary)]">Unit Perangkat Terdaftar &amp; Distribusi Pasca-GRN</p>
          <p className="mt-0.5 text-xs leading-relaxed text-[var(--text-secondary)]">
            {devices.length} unit perangkat terdaftar atas penerimaan ini. Kirimkan unit yang masih tersedia di cabang
            penerima ke cabang peminta melalui Item Transit agar status unit berpindah secara tercatat.
          </p>
        </div>
        {alreadyAtTarget ? (
          <Badge tone="success">Sudah berada di cabang tujuan</Badge>
        ) : transferable.length === 0 ? (
          <Badge tone="neutral">Tidak ada unit tersedia untuk dikirim</Badge>
        ) : (
          <Link
            to={transferHref}
            className="inline-flex h-9 items-center gap-1.5 whitespace-nowrap rounded-lg bg-[var(--accent-primary)] px-4 text-xs font-semibold text-white transition hover:opacity-90"
          >
            Kirim ke Cabang (Item Transit)
          </Link>
        )}
      </header>
      <div className="overflow-x-auto">
        <table className="w-full min-w-[720px] text-left text-sm">
          <thead>
            <tr className="border-b border-[var(--border-card)] bg-[var(--bg-muted)]/60 text-[10px] font-bold uppercase tracking-wider text-[var(--text-secondary)]">
              <th className="px-4 py-2.5">Kode Unit</th>
              <th className="px-4 py-2.5">Perangkat</th>
              <th className="px-4 py-2.5">Nomor Seri</th>
              <th className="px-4 py-2.5">Status</th>
              <th className="px-4 py-2.5">Lokasi Saat Ini</th>
              <th className="px-4 py-2.5">Cabang Tujuan</th>
              <th className="px-4 py-2.5 text-right">Aksi</th>
            </tr>
          </thead>
          <tbody>
            {devices.map((device) => (
              <tr key={device.id} className="border-b border-[var(--border-card)] last:border-b-0">
                <td className="px-4 py-2.5 font-mono text-xs font-semibold text-[var(--text-primary)]">{device.device_code}</td>
                <td className="px-4 py-2.5 text-xs">
                  <p className="font-semibold text-[var(--text-primary)]">{device.device_name}</p>
                  <p className="text-[10px] text-[var(--text-secondary)]">{deviceTypeLabel(device.device_type)}</p>
                </td>
                <td className="px-4 py-2.5 font-mono text-xs text-[var(--text-secondary)]">{device.serial_number ?? '-'}</td>
                <td className="px-4 py-2.5">
                  <Badge tone={device.operational_status === 'AVAILABLE' ? 'success' : 'info'}>
                    {deviceStatusLabel(device.operational_status)}
                  </Badge>
                </td>
                <td className="px-4 py-2.5 text-xs text-[var(--text-secondary)]">{device.current_outlet_name}</td>
                <td className="px-4 py-2.5 text-xs text-[var(--text-secondary)]">
                  {device.target_ir_outlet_name ?? receipt.outlet_name}
                </td>
                <td className="px-4 py-2.5 text-right">
                  {transferableIds.has(device.id) ? (
                    <Link
                      to={buildTransferHref([device.id])}
                      className="inline-flex h-8 items-center whitespace-nowrap rounded-lg border border-[var(--border-card)] px-3 text-[11px] font-semibold text-[var(--accent-primary)] transition hover:bg-[var(--bg-muted)]"
                    >
                      Kirim Unit
                    </Link>
                  ) : (
                    <span className="text-[11px] text-[var(--text-secondary)]">-</span>
                  )}
                </td>
              </tr>
            ))}
          </tbody>
        </table>
      </div>
    </section>
  )
}

function AutoDraftDistributionPanel({
  purchaseOrderId,
  receiptStatus,
}: {
  purchaseOrderId: string
  receiptStatus: string
}) {
  const queryClient = useQueryClient()
  const toast = usePurchasingToast()
  const [order, setOrder] = useState<string[]>([])

  const distributionQuery = useQuery({
    queryKey: ['auto-draft-distribution', purchaseOrderId],
    queryFn: () => purchasingApi.getAutoDraftDistribution(purchaseOrderId),
    enabled: receiptStatus === 'RECEIVED',
  })
  const transfers = useMemo(() => distributionQuery.data?.transfers ?? [], [distributionQuery.data])

  useEffect(() => {
    setOrder(transfers.map((transfer) => transfer.transfer_id))
  }, [transfers])

  const mutation = useMutation({
    mutationFn: (transferIds: string[]) => purchasingApi.reprioritizeAutoDraftDistribution(purchaseOrderId, transferIds),
    onSuccess: (data) => {
      toast.success('Prioritas distribusi berhasil disimpan.')
      queryClient.setQueryData(['auto-draft-distribution', purchaseOrderId], data)
      void queryClient.invalidateQueries({ queryKey: ['purchasing-receipt'] })
      void queryClient.invalidateQueries({ queryKey: ['inventory-transfers'] })
    },
    onError: (error) => toast.error(extractErrorMessage(error, 'Gagal menyimpan prioritas distribusi')),
  })

  if (receiptStatus !== 'RECEIVED') return null

  const orderedTransfers = order
    .map((id) => transfers.find((transfer) => transfer.transfer_id === id))
    .filter((transfer): transfer is NonNullable<typeof transfer> => Boolean(transfer))
  const defaultOrder = transfers.map((transfer) => transfer.transfer_id)
  const isDirty = order.length > 0 && order.join('|') !== defaultOrder.join('|')

  const move = (index: number, direction: -1 | 1) => {
    const target = index + direction
    if (target < 0 || target >= order.length) return
    const next = [...order]
    ;[next[index], next[target]] = [next[target], next[index]]
    setOrder(next)
  }

  return (
    <section className="rounded-xl border border-[var(--border-card)] bg-[var(--bg-surface)]">
      <header className="flex flex-col gap-2 border-b border-[var(--border-card)] px-4 py-3 sm:flex-row sm:items-center sm:justify-between">
        <div>
          <p className="text-sm font-semibold text-[var(--text-primary)]">Distribusi Alokasi Otomatis</p>
          <p className="mt-0.5 text-xs leading-relaxed text-[var(--text-secondary)]">
            Kuota FIFO dari penerimaan gudang pusat. Geser prioritas cabang peminta selama draf transfer belum
            disetujui; total stok terkunci tetap sama.
          </p>
        </div>
        {isDirty && (
          <PermissionGuard permission="inventory:transfer:approve">
            <Button
              type="button"
              onClick={() => mutation.mutate(order)}
              disabled={mutation.isPending}
              className="whitespace-nowrap"
            >
              {mutation.isPending ? 'Menyimpan...' : 'Simpan Prioritas'}
            </Button>
          </PermissionGuard>
        )}
      </header>

      {distributionQuery.isLoading ? (
        <div className="px-4 py-4">
          <LoadingBlock label="Memuat distribusi alokasi..." />
        </div>
      ) : distributionQuery.isError ? (
        <div className="px-4 py-4">
          <Alert tone="error">{extractErrorMessage(distributionQuery.error, 'Gagal memuat distribusi alokasi')}</Alert>
        </div>
      ) : orderedTransfers.length === 0 ? (
        <p className="px-4 py-4 text-xs text-[var(--text-secondary)]">
          Belum ada draf transfer otomatis untuk pesanan ini. Distribusi terbentuk saat penerimaan gudang pusat
          diposting dan permintaan cabang masih menunggu.
        </p>
      ) : (
        <ol className="divide-y divide-[var(--border-card)]">
          {orderedTransfers.map((transfer, index) => (
            <li key={transfer.transfer_id} className="flex flex-col gap-2 px-4 py-3 sm:flex-row sm:items-center sm:justify-between">
              <div className="flex items-start gap-3">
                <span className="mt-0.5 inline-flex h-6 w-6 shrink-0 items-center justify-center rounded-full bg-[var(--bg-muted)] text-[11px] font-bold text-[var(--text-secondary)]">
                  {index + 1}
                </span>
                <div>
                  <p className="text-xs font-semibold text-[var(--text-primary)]">
                    {transfer.requesting_outlet_name} · {transfer.item_request_number}
                  </p>
                  <p className="mt-0.5 font-mono text-[10px] text-[var(--text-secondary)]">{transfer.transfer_number}</p>
                  <p className="mt-1 text-[11px] text-[var(--text-secondary)]">
                    {transfer.items
                      .map((item) => `${item.item_name} ${formatQty(item.quantity_allocated)} ${item.unit_name}`)
                      .join(' · ') || 'Tidak ada kuota'}
                  </p>
                </div>
              </div>
              <div className="flex items-center gap-1 self-end sm:self-auto">
                <Button
                  type="button"
                  variant="secondary"
                  onClick={() => move(index, -1)}
                  disabled={index === 0 || mutation.isPending}
                  aria-label={`Naikkan prioritas ${transfer.item_request_number}`}
                  className="px-2"
                >
                  <ChevronUp className="h-4 w-4" />
                </Button>
                <Button
                  type="button"
                  variant="secondary"
                  onClick={() => move(index, 1)}
                  disabled={index === orderedTransfers.length - 1 || mutation.isPending}
                  aria-label={`Turunkan prioritas ${transfer.item_request_number}`}
                  className="px-2"
                >
                  <ChevronDown className="h-4 w-4" />
                </Button>
              </div>
            </li>
          ))}
        </ol>
      )}
    </section>
  )
}
