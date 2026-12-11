import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query'
import {
  AlertTriangle,
  ClipboardCheck,
  PackageCheck,
  Plus,
  Search,
} from 'lucide-react'
import { useMemo, useState } from 'react'
import { extractErrorMessage } from '../../api/client'
import { PermissionGuard } from '../../components/PermissionGuard'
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
import { purchasingApi } from './api'
import { Modal, Pagination } from './components'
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

const PAGE_SIZE = 20

export function GoodsReceiptsPage() {
  const { activeOutletId } = useAuth()
  const queryClient = useQueryClient()

  const [vendorId, setVendorId] = useState<number | ''>('')
  const [method, setMethod] = useState('')
  const [status, setStatus] = useState('')
  const [dateFrom, setDateFrom] = useState('')
  const [dateTo, setDateTo] = useState('')
  const [search, setSearch] = useState('')
  const [page, setPage] = useState(1)
  const [sortBy, setSortBy] = useState('')
  const [sortDir, setSortDir] = useState<'asc' | 'desc' | ''>('')
  const [formOpen, setFormOpen] = useState(false)
  const [detail, setDetail] = useState<GoodsReceiptRow | null>(null)
  const [banner, setBanner] = useState<{ tone: 'success' | 'error'; text: string } | null>(null)

  const optionsQuery = useQuery({ queryKey: ['purchasing-options'], queryFn: purchasingApi.options })
  const options = optionsQuery.data

  const filter: GoodsReceiptFilter = {
    search,
    outlet_id: activeOutletId ?? '',
    vendor_id: vendorId,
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
  }

  const notify = (tone: 'success' | 'error', text: string) => setBanner({ tone, text })

  const postMutation = useMutation({
    mutationFn: (row: GoodsReceiptRow) => purchasingApi.postReceipt(row.id),
    onSuccess: (_res, row) => {
      notify('success', `Penerimaan ${row.goods_receipt_number} berhasil diposting ke stok, batch, dan valuasi.`)
      invalidate()
    },
    onError: (err) => notify('error', extractErrorMessage(err, 'Gagal memposting penerimaan barang')),
  })

  const changeSort = (column: string) => {
    const next = nextSortState(sortBy, sortDir, column)
    setSortBy(next.sortBy)
    setSortDir(next.sortDir)
    setPage(1)
  }

  const resetFilter = () => {
    setVendorId('')
    setMethod('')
    setStatus('')
    setDateFrom('')
    setDateTo('')
    setSearch('')
    setSortBy('')
    setSortDir('')
    setPage(1)
  }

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

      {banner && (
        <Alert tone={banner.tone} onClose={() => setBanner(null)}>
          {banner.text}
        </Alert>
      )}

      <div className="rounded-2xl border border-[var(--border-card)] bg-[var(--bg-surface)] p-4">
        <div className="grid gap-3 md:grid-cols-2 lg:grid-cols-12 lg:items-end">
          <div className="lg:col-span-3">
            <Field label="Pemasok">
              <SelectInput
                aria-label="Filter pemasok penerimaan"
                value={vendorId}
                onChange={(event) => {
                  setVendorId(event.target.value === '' ? '' : Number(event.target.value))
                  setPage(1)
                }}
              >
                <option value="">Semua pemasok</option>
                {(options?.vendors ?? []).map((vendor) => (
                  <option key={vendor.id} value={vendor.id}>
                    {vendor.name}
                  </option>
                ))}
              </SelectInput>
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
                            <Button variant="primary" disabled={postMutation.isPending} onClick={() => postMutation.mutate(row)}>
                              <ClipboardCheck className="h-3.5 w-3.5" />
                              Posting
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
          options={options}
          onClose={() => setFormOpen(false)}
          onSaved={(text) => {
            setFormOpen(false)
            notify('success', text)
            invalidate()
          }}
        />
      )}

      {detail && <ReceiptDetailModal row={detail} onClose={() => setDetail(null)} />}
    </div>
  )
}

function ReceiptDetailModal({ row, onClose }: { row: GoodsReceiptRow; onClose: () => void }) {
  const detailQuery = useQuery({ queryKey: ['purchasing-receipt', row.id], queryFn: () => purchasingApi.getReceipt(row.id) })
  const receipt = detailQuery.data ?? row
  return (
    <Modal
      title={receipt.goods_receipt_number}
      description={`PO ${receipt.purchase_order_number} · ${receipt.vendor_name} · ${receipt.outlet_name}`}
      onClose={onClose}
      width="max-w-5xl"
      footer={<Button variant="secondary" onClick={onClose}>Tutup</Button>}
    >
      <div className="space-y-4">
        <div className="grid gap-3 sm:grid-cols-2 lg:grid-cols-4">
          <Info label="Status" value={receiptStatusLabel(receipt.status)} />
          <Info label="Metode Alokasi" value={ALLOCATION_LABELS[receipt.cost_allocation_method] ?? receipt.cost_allocation_method} />
          <Info label="Ongkos Kirim" value={formatRupiah(toNumber(receipt.shipping_cost))} />
          <Info label="Penanggung Ongkir" value={PAID_BY_LABELS[receipt.shipping_cost_paid_by] ?? receipt.shipping_cost_paid_by} />
          <Info label="Kurir" value={receipt.courier_name ?? receipt.shipping_carrier_name ?? 'Internal'} />
          <Info label="Nomor Resi" value={receipt.tracking_number ?? '-'} />
          <Info label="Diterima Oleh" value={receipt.received_by_name ?? '-'} />
          <Info label="Waktu Terima" value={formatDateTime(receipt.received_at)} />
        </div>
        {receipt.notes && <p className="text-xs text-[var(--text-secondary)]">Catatan: {receipt.notes}</p>}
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
                {(receipt.items ?? []).map((item) => (
                  <tr key={item.id} className="border-b border-[var(--border-card)] last:border-b-0">
                    <td className="px-3 py-2.5">
                      <p className="text-xs font-semibold text-[var(--text-primary)]">{item.item_name}</p>
                      <p className="font-mono text-[10px] text-[var(--text-secondary)]">{item.item_code} · {item.unit_name}</p>
                      {item.rejection_reason && <p className="mt-0.5 text-[10px] text-rose-500">Alasan tolak: {item.rejection_reason}</p>}
                    </td>
                    <td className="px-3 py-2.5 font-mono text-xs text-[var(--text-secondary)]">{item.batch_number ?? '-'}</td>
                    <td className="px-3 py-2.5 text-xs text-[var(--text-secondary)]">{formatDateID(item.expiry_date)}</td>
                    <td className="px-3 py-2.5 text-right text-xs">{formatQty(item.quantity_received)}</td>
                    <td className="px-3 py-2.5 text-right text-xs font-semibold">{formatQty(item.quantity_accepted)}</td>
                    <td className="px-3 py-2.5 text-right text-xs">{formatQty(item.quantity_rejected)}</td>
                  </tr>
                ))}
              </tbody>
            </table>
          </div>
        )}
      </div>
    </Modal>
  )
}

function Info({ label, value }: { label: string; value: string }) {
  return (
    <div className="rounded-xl border border-[var(--border-card)] bg-[var(--bg-app-alt)] px-3 py-2">
      <p className="text-[10px] font-bold uppercase tracking-wider text-[var(--text-secondary)]">{label}</p>
      <p className="mt-0.5 text-xs font-semibold text-[var(--text-primary)]">{value}</p>
    </div>
  )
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
}

function ReceiptFormModal({
  outletId,
  options,
  onClose,
  onSaved,
}: {
  outletId: number | null
  options: import('./types').PurchasingOptions | undefined
  onClose: () => void
  onSaved: (message: string) => void
}) {
  const [orderId, setOrderId] = useState('')
  const [shippingCost, setShippingCost] = useState('0')
  const [paidBy, setPaidBy] = useState('BUYER')
  const [method, setMethod] = useState('BY_VALUE')
  const [courierId, setCourierId] = useState('')
  const [tracking, setTracking] = useState('')
  const [notes, setNotes] = useState('')
  const [lines, setLines] = useState<ReceiptLine[]>([])
  const [error, setError] = useState<string | null>(null)

  const availableQuery = useQuery({
    queryKey: ['purchasing-available-orders', outletId],
    queryFn: () => purchasingApi.availableOrders(outletId),
  })
  const orders = availableQuery.data ?? []

  const orderQuery = useQuery({
    queryKey: ['purchasing-order', orderId],
    queryFn: () => purchasingApi.getOrder(orderId),
    enabled: Boolean(orderId),
  })
  const order: PurchaseOrderRow | null = orderQuery.data ?? orders.find((item) => item.id === orderId) ?? null

  const loadOrderLines = (selected: PurchaseOrderRow) => {
    setLines(
      (selected.items ?? [])
        .filter((item) => toNumber(item.remaining_quantity) > 0)
        .map((item) => ({
          key: item.id,
          orderItem: item,
          quantityReceived: String(toNumber(item.remaining_quantity)),
          quantityAccepted: String(toNumber(item.remaining_quantity)),
          quantityRejected: '0',
          batchNumber: '',
          expiryDate: '',
          rejectionReason: '',
        })),
    )
  }

  const buildPayload = (): GoodsReceiptPayload => {
    if (!order) throw new Error('Pilih pesanan pembelian terlebih dahulu.')
    if (!outletId) throw new Error('Cabang penerima belum dipilih pada sesi aktif.')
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
      return {
        purchase_order_item_id: line.orderItem.id,
        item_type: line.orderItem.item_type,
        product_id: line.orderItem.product_id,
        ingredient_id: line.orderItem.ingredient_id,
        unit_id: line.orderItem.unit_id,
        quantity_received: received,
        quantity_accepted: accepted,
        quantity_rejected: rejected,
        batch_number: line.batchNumber.trim() || null,
        expiry_date: line.expiryDate || null,
        rejection_reason: line.rejectionReason.trim() || null,
        serial_numbers: [],
      }
    })
    return {
      purchase_order_id: order.id,
      receiver_company_id: order.buyer_company_id,
      destination_outlet_id: outletId,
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
        {error && <Alert tone="error">{error}</Alert>}

        <div className="grid gap-3 md:grid-cols-2 lg:grid-cols-3">
          <Field label="Pesanan Pembelian" required>
            <SelectInput
              value={orderId}
              onChange={(event) => {
                const id = event.target.value
                setOrderId(id)
                const selected = orders.find((item) => item.id === id)
                if (selected) loadOrderLines(selected)
                else setLines([])
              }}
            >
              <option value="">Pilih PO yang disetujui</option>
              {orders.map((item) => (
                <option key={item.id} value={item.id}>
                  {item.purchase_order_number} · {item.vendor_name}
                </option>
              ))}
            </SelectInput>
          </Field>
          <Field label="Kurir">
            <SelectInput value={courierId} onChange={(event) => setCourierId(event.target.value)}>
              <option value="">Tanpa kurir</option>
              {(options?.couriers ?? []).map((courier) => (
                <option key={courier.id} value={courier.id}>
                  {courier.name}
                </option>
              ))}
            </SelectInput>
          </Field>
          <Field label="Nomor Resi">
            <TextInput value={tracking} onChange={(event) => setTracking(event.target.value)} placeholder="Opsional" />
          </Field>
          <Field label="Ongkos Kirim">
            <TextInput type="number" min="0" step="any" value={shippingCost} onChange={(event) => setShippingCost(event.target.value)} />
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
            {lines.map((line) => (
              <div key={line.key} className="grid gap-2 rounded-xl border border-[var(--border-card)] bg-[var(--bg-app-alt)] p-3 md:grid-cols-12">
                <div className="md:col-span-3">
                  <p className="text-xs font-semibold text-[var(--text-primary)]">{line.orderItem.item_name}</p>
                  <p className="font-mono text-[10px] text-[var(--text-secondary)]">{line.orderItem.item_code} · {line.orderItem.unit_name}</p>
                  <p className="mt-1 text-[10px] text-[var(--text-secondary)]">Sisa pesanan {formatQty(line.orderItem.remaining_quantity)}</p>
                </div>
                <div className="md:col-span-1">
                  <Field label="Diterima">
                    <TextInput type="number" min="0" step="any" value={line.quantityReceived} onChange={(event) => {
                      const received = event.target.value
                      const rejectedNumber = Number(received || 0) - Number(line.quantityAccepted || 0)
                      setLines((current) => current.map((row) => row.key === line.key ? { ...row, quantityReceived: received, quantityRejected: String(Math.max(0, rejectedNumber)) } : row))
                    }} />
                  </Field>
                </div>
                <div className="md:col-span-1">
                  <Field label="Baik">
                    <TextInput type="number" min="0" step="any" value={line.quantityAccepted} onChange={(event) => {
                      const accepted = event.target.value
                      const rejectedNumber = Number(line.quantityReceived || 0) - Number(accepted || 0)
                      setLines((current) => current.map((row) => row.key === line.key ? { ...row, quantityAccepted: accepted, quantityRejected: String(Math.max(0, rejectedNumber)) } : row))
                    }} />
                  </Field>
                </div>
                <div className="md:col-span-1">
                  <Field label="Ditolak">
                    <TextInput type="number" min="0" step="any" value={line.quantityRejected} onChange={(event) => {
                      const rejected = event.target.value
                      const acceptedNumber = Number(line.quantityReceived || 0) - Number(rejected || 0)
                      setLines((current) => current.map((row) => row.key === line.key ? { ...row, quantityRejected: rejected, quantityAccepted: String(Math.max(0, acceptedNumber)) } : row))
                    }} />
                  </Field>
                </div>
                <div className="md:col-span-2">
                  <Field label="Nomor Batch">
                    <TextInput value={line.batchNumber} onChange={(event) => setLines((current) => current.map((row) => row.key === line.key ? { ...row, batchNumber: event.target.value } : row))} placeholder="Otomatis bila kosong" />
                  </Field>
                </div>
                <div className="md:col-span-2">
                  <Field label="Kedaluwarsa">
                    <TextInput type="date" value={line.expiryDate} onChange={(event) => setLines((current) => current.map((row) => row.key === line.key ? { ...row, expiryDate: event.target.value } : row))} />
                  </Field>
                </div>
                <div className="md:col-span-2">
                  <Field label="Alasan Tolak">
                    <TextInput value={line.rejectionReason} onChange={(event) => setLines((current) => current.map((row) => row.key === line.key ? { ...row, rejectionReason: event.target.value } : row))} placeholder="Wajib bila ada barang ditolak" />
                  </Field>
                </div>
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
