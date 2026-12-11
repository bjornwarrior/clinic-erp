import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query'
import {
  CheckCircle2,
  ClipboardCheck,
  FileText,
  PackageSearch,
  Plus,
  Search,
  Send,
  ShoppingCart,
  Trash2,
  XCircle,
} from 'lucide-react'
import { useEffect, useMemo, useState } from 'react'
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
  TextInput,
} from '../catalog/ui'
import { DebouncedItemSelect } from '../inventory/ItemPicker'
import { nextSortState, SortableHeader } from '../inventory/SortableHeader'
import type { SearchItem } from '../inventory/types'
import { purchasingApi } from './api'
import { Modal, Pagination } from './components'
import { formatDateID, formatQty, orderStatusLabel, orderStatusTone, toNumber } from './format'
import type {
  PurchaseOrderFilter,
  PurchaseOrderItemPayload,
  PurchaseOrderPayload,
  PurchaseOrderRow,
  PurchaseRequestItem,
  PurchaseRequestRow,
} from './types'

const PAGE_SIZE = 20

interface OrderLine {
  key: string
  purchaseRequestItemId: string | null
  item: SearchItem | null
  itemName: string
  itemCode: string
  itemType: 'PRODUCT' | 'INGREDIENT'
  productId: number | null
  ingredientId: number | null
  unitId: string
  unitName: string
  quantity: string
  unitPrice: string
  discount: string
  taxRate: string
}

let orderLineSeq = 1

function lineFromItem(item: SearchItem): OrderLine {
  return {
    key: `i-${orderLineSeq++}`,
    purchaseRequestItemId: null,
    item,
    itemName: item.item_name,
    itemCode: item.item_code,
    itemType: item.item_type,
    productId: item.product_id,
    ingredientId: item.ingredient_id,
    unitId: String(item.unit_id),
    unitName: item.unit_name,
    quantity: '1',
    unitPrice: '',
    discount: '0',
    taxRate: '0',
  }
}

function lineFromRequestItem(item: PurchaseRequestItem): OrderLine {
  return {
    key: `p-${orderLineSeq++}`,
    purchaseRequestItemId: item.id,
    item: null,
    itemName: item.item_name,
    itemCode: item.item_code,
    itemType: item.item_type,
    productId: item.product_id,
    ingredientId: item.ingredient_id,
    unitId: String(item.unit_id),
    unitName: item.unit_name,
    quantity: String(toNumber(item.remaining_quantity)),
    unitPrice: '',
    discount: '0',
    taxRate: '0',
  }
}

export function PurchaseOrdersPage() {
  const { activeOutletId } = useAuth()
  const queryClient = useQueryClient()

  const [vendorId, setVendorId] = useState<number | ''>('')
  const [companyId, setCompanyId] = useState<number | ''>('')
  const [status, setStatus] = useState('')
  const [dateFrom, setDateFrom] = useState('')
  const [dateTo, setDateTo] = useState('')
  const [search, setSearch] = useState('')
  const [page, setPage] = useState(1)
  const [sortBy, setSortBy] = useState('')
  const [sortDir, setSortDir] = useState<'asc' | 'desc' | ''>('')
  const [formOpen, setFormOpen] = useState(false)
  const [detail, setDetail] = useState<PurchaseOrderRow | null>(null)
  const [banner, setBanner] = useState<{ tone: 'success' | 'error'; text: string } | null>(null)

  const optionsQuery = useQuery({ queryKey: ['purchasing-options'], queryFn: purchasingApi.options })
  const options = optionsQuery.data

  const filter: PurchaseOrderFilter = {
    search,
    outlet_id: activeOutletId ?? '',
    vendor_id: vendorId,
    buyer_company_id: companyId,
    status,
    date_from: dateFrom,
    date_to: dateTo,
    sort_by: sortBy || undefined,
    sort_dir: sortDir || undefined,
    page,
    limit: PAGE_SIZE,
  }

  const listQuery = useQuery({ queryKey: ['purchasing-orders', filter], queryFn: () => purchasingApi.listOrders(filter) })
  const rows = listQuery.data?.data ?? []
  const meta = listQuery.data?.meta
  const summary = meta?.summary as unknown as Record<string, string | number> | undefined
  const totalPages = meta?.total_pages ?? 1
  const currentPage = Math.min(page, Math.max(1, totalPages))

  const invalidate = () => {
    void queryClient.invalidateQueries({ queryKey: ['purchasing-orders'] })
    void queryClient.invalidateQueries({ queryKey: ['purchasing-requests'] })
  }

  const notify = (tone: 'success' | 'error', text: string) => setBanner({ tone, text })

  const actionMutation = useMutation({
    mutationFn: async (action: { type: 'submit' | 'approve' | 'cancel' | 'close'; row: PurchaseOrderRow }) => {
      switch (action.type) {
        case 'submit':
          return purchasingApi.submitOrder(action.row.id)
        case 'approve':
          return purchasingApi.approveOrder(action.row.id)
        case 'close':
          return purchasingApi.closeOrder(action.row.id)
        default:
          return purchasingApi.cancelOrder(action.row.id)
      }
    },
    onSuccess: (_res, action) => {
      const labels = { submit: 'diajukan', approve: 'disetujui', cancel: 'dibatalkan', close: 'ditutup' }
      notify('success', `Pesanan ${action.row.purchase_order_number} berhasil ${labels[action.type]}.`)
      invalidate()
    },
    onError: (err) => notify('error', extractErrorMessage(err, 'Aksi pesanan pembelian gagal')),
  })

  const changeSort = (column: string) => {
    const next = nextSortState(sortBy, sortDir, column)
    setSortBy(next.sortBy)
    setSortDir(next.sortDir)
    setPage(1)
  }

  const resetFilter = () => {
    setVendorId('')
    setCompanyId('')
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
        title="Pesanan Pembelian"
        description="Terbitkan pesanan ke pemasok secara langsung atau melalui konversi permintaan pembelian yang telah disetujui."
        actions={
          <PermissionGuard permission="purchasing:order:create">
            <Button variant="primary" onClick={() => setFormOpen(true)}>
              <Plus className="h-4 w-4" />
              Buat Pesanan
            </Button>
          </PermissionGuard>
        }
      />

      <div className="grid gap-3 sm:grid-cols-2 xl:grid-cols-4">
        <StatCard label="Total Pesanan" value={formatQty(summary?.total_orders ?? 0)} subtext="Sesuai filter" tone="neutral" />
        <StatCard label="Menunggu Persetujuan" value={formatQty(summary?.pending_approval ?? 0)} subtext="Perlu ditinjau" tone="warning" />
        <StatCard label="Menunggu Penerimaan" value={formatQty(summary?.pending_receipt ?? 0)} subtext="Disetujui / sebagian" tone="info" />
        <StatCard
          label="Nilai Pesanan"
          value={formatRupiah(toNumber(summary?.total_order_value))}
          subtext="Tidak termasuk batal"
          tone="success"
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
                aria-label="Filter pemasok"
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
            <Field label="PT Pembeli">
              <SelectInput
                aria-label="Filter PT pembeli"
                value={companyId}
                onChange={(event) => {
                  setCompanyId(event.target.value === '' ? '' : Number(event.target.value))
                  setPage(1)
                }}
              >
                <option value="">Semua perusahaan</option>
                {(options?.companies ?? []).map((company) => (
                  <option key={company.id} value={company.id}>
                    {company.name}
                  </option>
                ))}
              </SelectInput>
            </Field>
          </div>
          <div className="lg:col-span-2">
            <Field label="Status">
              <SelectInput
                aria-label="Filter status pesanan"
                value={status}
                onChange={(event) => {
                  setStatus(event.target.value)
                  setPage(1)
                }}
              >
                <option value="">Semua status</option>
                {['DRAFT', 'SUBMITTED', 'APPROVED', 'PARTIALLY_RECEIVED', 'RECEIVED', 'CANCELLED', 'CLOSED'].map((value) => (
                  <option key={value} value={value}>
                    {orderStatusLabel(value)}
                  </option>
                ))}
              </SelectInput>
            </Field>
          </div>
          <div className="lg:col-span-2">
            <Field label="Dari Tanggal">
              <TextInput
                type="date"
                aria-label="Filter pesanan dari tanggal"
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
                aria-label="Filter pesanan sampai tanggal"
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
                  placeholder="Nomor PO / pemasok / nomor PR..."
                  className="pl-10"
                  aria-label="Cari pesanan pembelian"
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

      {listQuery.isError && <Alert tone="error">{extractErrorMessage(listQuery.error, 'Gagal memuat pesanan pembelian')}</Alert>}

      {listQuery.isLoading ? (
        <LoadingBlock label="Memuat pesanan pembelian..." />
      ) : rows.length === 0 ? (
        <EmptyState
          icon={ShoppingCart}
          title="Belum ada pesanan pembelian"
          description="Buat pesanan langsung atau konversi dari permintaan pembelian yang telah disetujui."
          action={
            <PermissionGuard permission="purchasing:order:create">
              <Button variant="primary" onClick={() => setFormOpen(true)}>
                <Plus className="h-3.5 w-3.5" />
                Buat Pesanan
              </Button>
            </PermissionGuard>
          }
        />
      ) : (
        <div className="overflow-hidden rounded-2xl border border-[var(--border-card)] bg-[var(--bg-surface)] shadow-xs">
          <div className="overflow-x-auto">
            <table className="w-full min-w-[1100px] border-collapse text-left text-sm">
              <thead>
                <tr className="border-b border-[var(--border-card)] bg-[var(--bg-muted)]/60 text-[10px] font-bold uppercase tracking-wider text-[var(--text-secondary)]">
                  <SortableHeader column="purchase_order_number" label="Nomor PO" sortBy={sortBy} sortDir={sortDir} onSort={changeSort} />
                  <SortableHeader column="vendor_name" label="Pemasok" sortBy={sortBy} sortDir={sortDir} onSort={changeSort} />
                  <SortableHeader column="outlet_name" label="Cabang Tujuan" sortBy={sortBy} sortDir={sortDir} onSort={changeSort} />
                  <SortableHeader column="expected_delivery_date" label="Perlu Tiba" sortBy={sortBy} sortDir={sortDir} onSort={changeSort} />
                  <SortableHeader column="total_amount" label="Nilai" align="right" sortBy={sortBy} sortDir={sortDir} onSort={changeSort} />
                  <SortableHeader column="status" label="Status" sortBy={sortBy} sortDir={sortDir} onSort={changeSort} />
                  <th className="px-3 py-3 text-right">Aksi</th>
                </tr>
              </thead>
              <tbody>
                {rows.map((row) => (
                  <tr key={row.id} className="border-b border-[var(--border-card)] last:border-b-0 hover:bg-[var(--bg-muted)]/30">
                    <td className="px-3 py-3">
                      <p className="font-mono text-xs font-semibold text-[var(--text-primary)]">{row.purchase_order_number}</p>
                      <p className="mt-0.5 text-[11px] text-[var(--text-secondary)]">
                        {(row.purchase_request_numbers ?? []).join(', ') || 'Pesanan langsung'}
                      </p>
                    </td>
                    <td className="px-3 py-3 text-xs text-[var(--text-secondary)]">{row.vendor_name}</td>
                    <td className="px-3 py-3 text-xs text-[var(--text-secondary)]">{row.outlet_name}</td>
                    <td className="px-3 py-3 text-xs text-[var(--text-secondary)]">{formatDateID(row.expected_delivery_date)}</td>
                    <td className="px-3 py-3 text-right text-xs font-semibold text-[var(--text-primary)]">
                      {formatRupiah(toNumber(row.total_amount), row.currency_code)}
                      <span className="mt-0.5 block text-[10px] font-normal text-[var(--text-secondary)]">
                        Diterima {formatQty(row.total_quantity_received)} / {formatQty(row.total_quantity_ordered)}
                      </span>
                    </td>
                    <td className="px-3 py-3">
                      <Badge tone={orderStatusTone(row.status)}>{orderStatusLabel(row.status)}</Badge>
                    </td>
                    <td className="px-3 py-3">
                      <div className="flex flex-wrap items-center justify-end gap-1.5">
                        <Button variant="secondary" onClick={() => setDetail(row)}>
                          Detail
                        </Button>
                        {row.status === 'DRAFT' && (
                          <PermissionGuard permission="purchasing:order:create">
                            <Button variant="primary" disabled={actionMutation.isPending} onClick={() => actionMutation.mutate({ type: 'submit', row })}>
                              <Send className="h-3.5 w-3.5" />
                              Ajukan
                            </Button>
                          </PermissionGuard>
                        )}
                        {row.status === 'SUBMITTED' && (
                          <PermissionGuard permission="purchasing:order:approve">
                            <Button variant="primary" disabled={actionMutation.isPending} onClick={() => actionMutation.mutate({ type: 'approve', row })}>
                              <CheckCircle2 className="h-3.5 w-3.5" />
                              Setujui
                            </Button>
                          </PermissionGuard>
                        )}
                        {(row.status === 'DRAFT' || row.status === 'SUBMITTED') && (
                          <PermissionGuard permission="purchasing:order:approve">
                            <Button variant="danger" disabled={actionMutation.isPending} onClick={() => actionMutation.mutate({ type: 'cancel', row })}>
                              <XCircle className="h-3.5 w-3.5" />
                            </Button>
                          </PermissionGuard>
                        )}
                        {row.status === 'RECEIVED' && (
                          <PermissionGuard permission="purchasing:order:approve">
                            <Button variant="secondary" disabled={actionMutation.isPending} onClick={() => actionMutation.mutate({ type: 'close', row })}>
                              <ClipboardCheck className="h-3.5 w-3.5" />
                              Tutup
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
        <OrderFormModal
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

      {detail && <OrderDetailModal row={detail} onClose={() => setDetail(null)} />}
    </div>
  )
}

function OrderDetailModal({ row, onClose }: { row: PurchaseOrderRow; onClose: () => void }) {
  const detailQuery = useQuery({ queryKey: ['purchasing-order', row.id], queryFn: () => purchasingApi.getOrder(row.id) })
  const order = detailQuery.data ?? row
  return (
    <Modal
      title={order.purchase_order_number}
      description={`${order.vendor_name} · ${order.outlet_name} · ${order.company_name}`}
      onClose={onClose}
      width="max-w-5xl"
      footer={<Button variant="secondary" onClick={onClose}>Tutup</Button>}
    >
      <div className="space-y-4">
        <div className="grid gap-3 sm:grid-cols-2 lg:grid-cols-4">
          <Info label="Status" value={orderStatusLabel(order.status)} />
          <Info label="Mata Uang" value={order.currency_code} />
          <Info label="Kurs" value={formatQty(order.exchange_rate)} />
          <Info label="Perlu Tiba" value={formatDateID(order.expected_delivery_date)} />
          <Info label="Disetujui Oleh" value={order.approved_by_name ?? 'Belum disetujui'} />
          <Info label="Disetujui Pada" value={order.approved_at ? formatDateTime(order.approved_at) : '-'} />
          <Info label="PR Terkait" value={(order.purchase_request_numbers ?? []).join(', ') || 'Pesanan langsung'} />
          <Info label="Total" value={formatRupiah(toNumber(order.total_amount), order.currency_code)} />
        </div>
        {order.notes && <p className="text-xs text-[var(--text-secondary)]">Catatan: {order.notes}</p>}
        {detailQuery.isLoading ? (
          <LoadingBlock label="Memuat rincian pesanan..." />
        ) : (
          <div className="overflow-x-auto rounded-xl border border-[var(--border-card)]">
            <table className="w-full min-w-[760px] text-left text-sm">
              <thead>
                <tr className="border-b border-[var(--border-card)] bg-[var(--bg-muted)]/60 text-[10px] font-bold uppercase tracking-wider text-[var(--text-secondary)]">
                  <th className="px-3 py-2.5">Item</th>
                  <th className="px-3 py-2.5">Satuan</th>
                  <th className="px-3 py-2.5 text-right">Dipesan</th>
                  <th className="px-3 py-2.5 text-right">Diterima</th>
                  <th className="px-3 py-2.5 text-right">Harga Satuan</th>
                  <th className="px-3 py-2.5 text-right">Subtotal</th>
                </tr>
              </thead>
              <tbody>
                {(order.items ?? []).map((item) => (
                  <tr key={item.id} className="border-b border-[var(--border-card)] last:border-b-0">
                    <td className="px-3 py-2.5">
                      <p className="text-xs font-semibold text-[var(--text-primary)]">{item.item_name}</p>
                      <p className="font-mono text-[10px] text-[var(--text-secondary)]">{item.item_code}</p>
                    </td>
                    <td className="px-3 py-2.5 text-xs text-[var(--text-secondary)]">{item.unit_name}</td>
                    <td className="px-3 py-2.5 text-right text-xs">{formatQty(item.quantity_ordered)}</td>
                    <td className="px-3 py-2.5 text-right text-xs">{formatQty(item.quantity_received)}</td>
                    <td className="px-3 py-2.5 text-right text-xs">{formatRupiah(toNumber(item.unit_price), order.currency_code)}</td>
                    <td className="px-3 py-2.5 text-right text-xs font-semibold">{formatRupiah(toNumber(item.subtotal_amount), order.currency_code)}</td>
                  </tr>
                ))}
              </tbody>
            </table>
          </div>
        )}
        {(order.receipts ?? []).length > 0 && (
          <div>
            <h3 className="mb-2 text-xs font-bold uppercase tracking-wider text-[var(--text-secondary)]">Penerimaan Terkait</h3>
            <div className="divide-y divide-[var(--border-card)] rounded-xl border border-[var(--border-card)]">
              {(order.receipts ?? []).map((receipt) => (
                <div key={receipt.id} className="flex items-center justify-between px-3 py-2 text-xs">
                  <span className="font-mono font-semibold text-[var(--text-primary)]">{receipt.goods_receipt_number}</span>
                  <span className="text-[var(--text-secondary)]">{formatDateTime(receipt.received_at)}</span>
                  <Badge tone={receipt.status === 'RECEIVED' ? 'success' : 'neutral'}>{receipt.status === 'RECEIVED' ? 'Diterima' : 'Draf'}</Badge>
                </div>
              ))}
            </div>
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

function OrderFormModal({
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
  const [mode, setMode] = useState<'conversion' | 'direct'>('conversion')
  const [vendorId, setVendorId] = useState('')
  const [companyId, setCompanyId] = useState('')
  const [expectedDate, setExpectedDate] = useState('')
  const [paymentTerms, setPaymentTerms] = useState('')
  const [notes, setNotes] = useState('')
  const [selectedRequestIds, setSelectedRequestIds] = useState<string[]>([])
  const [lines, setLines] = useState<OrderLine[]>([])
  const [error, setError] = useState<string | null>(null)

  const outletCompanyId = options?.outlets.find((outlet) => outlet.id === outletId)?.company_id ?? null
  const defaultCompanyId = outletCompanyId ?? options?.default_company_id ?? null

  useEffect(() => {
    if (defaultCompanyId) setCompanyId(String(defaultCompanyId))
  }, [defaultCompanyId])

  const approvedQuery = useQuery({
    queryKey: ['purchasing-approved-requests', outletId],
    queryFn: () => purchasingApi.approvedRequests(outletId),
    enabled: mode === 'conversion',
  })
  const approvedRequests = approvedQuery.data ?? []

  const totals = useMemo(() => {
    let subtotal = 0
    let discount = 0
    let tax = 0
    for (const line of lines) {
      const gross = Number(line.quantity || 0) * Number(line.unitPrice || 0)
      const net = Math.max(0, gross - Number(line.discount || 0))
      subtotal += net
      discount += Number(line.discount || 0)
      tax += (net * Number(line.taxRate || 0)) / 100
    }
    return { subtotal, discount, tax, total: subtotal + tax }
  }, [lines])

  const toggleRequest = (request: PurchaseRequestRow, checked: boolean) => {
    const nextIds = checked ? [...selectedRequestIds, request.id] : selectedRequestIds.filter((id) => id !== request.id)
    setSelectedRequestIds(nextIds)
    const rebuilt: OrderLine[] = []
    for (const id of nextIds) {
      const source = approvedRequests.find((item) => item.id === id)
      if (!source) continue
      for (const item of source.items ?? []) {
        if (toNumber(item.remaining_quantity) <= 0) continue
        rebuilt.push(lineFromRequestItem(item))
      }
    }
    setLines(rebuilt)
  }

  const updateLine = (key: string, patch: Partial<OrderLine>) =>
    setLines((current) => current.map((line) => (line.key === key ? { ...line, ...patch } : line)))

  const saveMutation = useMutation({
    mutationFn: async () => {
      if (!vendorId) throw new Error('Pemasok wajib dipilih.')
      if (!companyId) throw new Error('PT pembeli wajib dipilih.')
      if (!outletId) throw new Error('Cabang tujuan belum dipilih pada sesi aktif.')
      if (lines.length === 0) throw new Error('Pesanan minimal memiliki satu item.')
      const payload: PurchaseOrderPayload = {
        vendor_id: Number(vendorId),
        buyer_company_id: Number(companyId),
        destination_outlet_id: outletId,
        purchase_request_ids: mode === 'conversion' ? selectedRequestIds : [],
        currency_code: 'IDR',
        exchange_rate: 1,
        expected_delivery_date: expectedDate || null,
        payment_terms: paymentTerms.trim() || null,
        notes: notes.trim() || null,
        items: lines.map((line) => {
          const quantity = Number(line.quantity)
          if (!Number.isFinite(quantity) || quantity <= 0) throw new Error(`Kuantitas ${line.itemName} harus lebih dari 0.`)
          if (!line.unitId) throw new Error(`Satuan ${line.itemName} wajib dipilih.`)
          const price = Number(line.unitPrice)
          if (!Number.isFinite(price) || price < 0) throw new Error(`Harga satuan ${line.itemName} tidak valid.`)
          const itemPayload: PurchaseOrderItemPayload = {
            purchase_request_item_id: line.purchaseRequestItemId,
            item_type: line.itemType,
            product_id: line.productId,
            ingredient_id: line.ingredientId,
            unit_id: Number(line.unitId),
            quantity_ordered: quantity,
            unit_price: price,
            discount_amount: Number(line.discount || 0),
            tax_rate: Number(line.taxRate || 0),
            buyer_company_id: Number(companyId),
          }
          return itemPayload
        }),
      }
      return purchasingApi.createOrder(payload)
    },
    onSuccess: () => onSaved('Pesanan pembelian berhasil dibuat sebagai draf.'),
    onError: (err) => setError(extractErrorMessage(err, 'Gagal menyimpan pesanan pembelian')),
  })

  return (
    <Modal
      title="Buat Pesanan Pembelian"
      description="Konversi dari PR yang disetujui atau susun pesanan langsung ke pemasok."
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
            Simpan Draf Pesanan
          </Button>
        </>
      }
    >
      <div className="space-y-4">
        {error && <Alert tone="error">{error}</Alert>}

        <div className="flex flex-wrap gap-2">
          <Button variant={mode === 'conversion' ? 'primary' : 'secondary'} onClick={() => { setMode('conversion'); setLines([]); setSelectedRequestIds([]) }}>
            <FileText className="h-3.5 w-3.5" />
            Konversi dari PR
          </Button>
          <Button variant={mode === 'direct' ? 'primary' : 'secondary'} onClick={() => { setMode('direct'); setLines([]); setSelectedRequestIds([]) }}>
            <PackageSearch className="h-3.5 w-3.5" />
            Pesanan Langsung
          </Button>
        </div>

        <div className="grid gap-3 md:grid-cols-2 lg:grid-cols-3">
          <Field label="Pemasok" required>
            <SelectInput value={vendorId} onChange={(event) => setVendorId(event.target.value)}>
              <option value="">Pilih pemasok</option>
              {(options?.vendors ?? []).map((vendor) => (
                <option key={vendor.id} value={vendor.id}>
                  {vendor.name}
                </option>
              ))}
            </SelectInput>
          </Field>
          <Field label="PT Pembeli" required>
            <SelectInput value={companyId} onChange={(event) => setCompanyId(event.target.value)}>
              <option value="">Pilih perusahaan</option>
              {(options?.companies ?? []).map((company) => (
                <option key={company.id} value={company.id}>
                  {company.name}
                </option>
              ))}
            </SelectInput>
          </Field>
          <Field label="Cabang Tujuan" hint="Mengikuti cabang aktif pada sesi Anda.">
            <TextInput value={(options?.outlets ?? []).find((outlet) => outlet.id === outletId)?.name ?? 'Cabang aktif'} disabled />
          </Field>
          <Field label="Perlu Tiba">
            <TextInput type="date" value={expectedDate} onChange={(event) => setExpectedDate(event.target.value)} />
          </Field>
          <Field label="Termin Pembayaran">
            <TextInput value={paymentTerms} onChange={(event) => setPaymentTerms(event.target.value)} placeholder="Contoh: Net 30 hari" />
          </Field>
          <Field label="Catatan">
            <TextInput value={notes} onChange={(event) => setNotes(event.target.value)} placeholder="Keterangan tambahan (opsional)" />
          </Field>
        </div>

        {mode === 'conversion' && (
          <div className="rounded-xl border border-[var(--border-card)] bg-[var(--bg-app-alt)] p-3">
            <h3 className="mb-2 text-xs font-bold uppercase tracking-wider text-[var(--text-secondary)]">Pilih PR yang Disetujui</h3>
            {approvedQuery.isLoading ? (
              <LoadingBlock label="Memuat PR siap pesan..." />
            ) : approvedRequests.length === 0 ? (
              <p className="text-xs text-[var(--text-secondary)]">Belum ada PR berstatus Disetujui atau Dipesan Sebagian.</p>
            ) : (
              <div className="grid gap-2 sm:grid-cols-2 lg:grid-cols-3">
                {approvedRequests.map((request) => (
                  <label key={request.id} className="flex cursor-pointer items-start gap-2 rounded-lg border border-[var(--border-card)] bg-[var(--bg-surface)] px-3 py-2 text-xs">
                    <input
                      type="checkbox"
                      className="mt-0.5"
                      checked={selectedRequestIds.includes(request.id)}
                      onChange={(event) => toggleRequest(request, event.target.checked)}
                    />
                    <span>
                      <span className="block font-mono font-semibold text-[var(--text-primary)]">{request.purchase_request_number}</span>
                      <span className="text-[var(--text-secondary)]">{request.department_name} · {request.item_count} item</span>
                    </span>
                  </label>
                ))}
              </div>
            )}
          </div>
        )}

        <div className="space-y-2">
          <div className="flex items-center justify-between">
            <h3 className="text-xs font-bold uppercase tracking-wider text-[var(--text-secondary)]">Item Pesanan</h3>
            {mode === 'direct' && (
              <Button
                variant="secondary"
                onClick={() => {
                  const item: SearchItem = {
                    item_type: 'PRODUCT',
                    product_id: null,
                    ingredient_id: null,
                    item_code: '',
                    item_name: '',
                    unit_id: 0,
                    unit_code: '',
                    unit_name: '',
                    quantity: 0,
                    available_quantity: 0,
                    conversions: [],
                  }
                  setLines((current) => [...current, lineFromItem(item)])
                }}
              >
                <Plus className="h-3.5 w-3.5" />
                Tambah Baris
              </Button>
            )}
          </div>

          {lines.length === 0 ? (
            <p className="rounded-xl border border-dashed border-[var(--border-card)] px-4 py-6 text-center text-xs text-[var(--text-secondary)]">
              {mode === 'conversion' ? 'Pilih satu atau beberapa PR di atas untuk memuat item.' : 'Tambahkan baris item pesanan langsung.'}
            </p>
          ) : (
            <div className="space-y-2">
              {lines.map((line, index) => (
                <div key={line.key} className="grid gap-2 rounded-xl border border-[var(--border-card)] bg-[var(--bg-app-alt)] p-3 md:grid-cols-12">
                  <div className="md:col-span-4">
                    {mode === 'direct' ? (
                      <DebouncedItemSelect
                        outletId={outletId ?? ''}
                        value={line.item && line.item.item_name ? line.item : null}
                        onChange={(item) => {
                          if (!item) {
                            updateLine(line.key, { item: null })
                            return
                          }
                          updateLine(line.key, {
                            item,
                            itemName: item.item_name,
                            itemCode: item.item_code,
                            itemType: item.item_type,
                            productId: item.product_id,
                            ingredientId: item.ingredient_id,
                            unitId: String(item.unit_id),
                            unitName: item.unit_name,
                          })
                        }}
                        ariaLabel={`Pilih item pesanan ${index + 1}`}
                      />
                    ) : (
                      <div className="flex h-full flex-col justify-center">
                        <p className="text-xs font-semibold text-[var(--text-primary)]">{line.itemName}</p>
                        <p className="font-mono text-[10px] text-[var(--text-secondary)]">{line.itemCode}</p>
                      </div>
                    )}
                  </div>
                  <div className="md:col-span-2">
                    <Field label="Satuan">
                      <SelectInput
                        value={line.unitId}
                        onChange={(event) => {
                          const selected = (line.item?.conversions ?? []).find((conversion) => String(conversion.unit_id) === event.target.value)
                          updateLine(line.key, { unitId: event.target.value, unitName: selected?.unit_name ?? line.item?.unit_name ?? line.unitName })
                        }}
                      >
                        {line.item ? (
                          <>
                            <option value={line.item.unit_id}>{line.item.unit_name}</option>
                            {(line.item.conversions ?? []).map((conversion) => (
                              <option key={conversion.unit_id} value={conversion.unit_id}>
                                {conversion.unit_name}
                              </option>
                            ))}
                          </>
                        ) : (
                          <option value={line.unitId}>{line.unitName}</option>
                        )}
                      </SelectInput>
                    </Field>
                  </div>
                  <div className="md:col-span-2">
                    <Field label="Kuantitas">
                      <TextInput type="number" min="0" step="any" value={line.quantity} onChange={(event) => updateLine(line.key, { quantity: event.target.value })} />
                    </Field>
                  </div>
                  <div className="md:col-span-2">
                    <Field label="Harga Satuan">
                      <TextInput type="number" min="0" step="any" value={line.unitPrice} onChange={(event) => updateLine(line.key, { unitPrice: event.target.value })} />
                    </Field>
                  </div>
                  <div className="md:col-span-1">
                    <Field label="Diskon">
                      <TextInput type="number" min="0" step="any" value={line.discount} onChange={(event) => updateLine(line.key, { discount: event.target.value })} />
                    </Field>
                  </div>
                  <div className="md:col-span-1">
                    <Field label="Pajak %">
                      <TextInput type="number" min="0" step="any" value={line.taxRate} onChange={(event) => updateLine(line.key, { taxRate: event.target.value })} />
                    </Field>
                  </div>
                  {mode === 'direct' && (
                    <div className="flex items-end md:col-span-12">
                      <Button variant="ghost" onClick={() => setLines((current) => current.filter((row) => row.key !== line.key))}>
                        <Trash2 className="h-3.5 w-3.5" />
                        Hapus Baris
                      </Button>
                    </div>
                  )}
                </div>
              ))}
            </div>
          )}
        </div>

        <div className="ml-auto w-full max-w-sm space-y-1 rounded-xl border border-[var(--border-card)] bg-[var(--bg-app-alt)] px-4 py-3 text-xs">
          <Row label="Subtotal" value={formatRupiah(totals.subtotal)} />
          <Row label="Diskon" value={formatRupiah(totals.discount)} />
          <Row label="Pajak" value={formatRupiah(totals.tax)} />
          <div className="mt-1 flex justify-between border-t border-[var(--border-card)] pt-1 text-sm font-bold text-[var(--text-primary)]">
            <span>Total</span>
            <span>{formatRupiah(totals.total)}</span>
          </div>
        </div>
      </div>
    </Modal>
  )
}

function Row({ label, value }: { label: string; value: string }) {
  return (
    <div className="flex justify-between text-[var(--text-secondary)]">
      <span>{label}</span>
      <span className="font-semibold text-[var(--text-primary)]">{value}</span>
    </div>
  )
}
