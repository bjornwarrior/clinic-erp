import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query'
import {
  CheckCircle2,
  ClipboardCheck,
  FileText,
  PackageCheck,
  PackageSearch,
  Plus,
  Search,
  Send,
  ShoppingCart,
  Trash2,
  XCircle,
} from 'lucide-react'
import { useEffect, useMemo, useState } from 'react'
import { Link, useSearchParams } from 'react-router-dom'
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
import { DebouncedDeviceSelect, DebouncedOutletSelect, DebouncedVendorSelect } from '../../components/ui/DebouncedMasterSelect'
import { DEVICE_TYPE_OPTIONS, deviceTypeLabel } from '../master/device/labels'
import type { SearchItem } from '../inventory/types'
import { purchasingApi } from './api'
import { MetaItem, MetaList, Modal, Pagination } from './components'
import { ConfirmActionModal, type ConfirmActionTone } from './components/ConfirmActionModal'
import { PurchasingToastProvider, usePurchasingToast } from './components/ToastNotification'
import { formatDateID, formatDateTimeWIB, formatQty, orderStatusLabel, orderStatusTone, todayISO, toNumber } from './format'
import type {
  ItemType,
  PurchaseOrderFilter,
  PurchaseOrderItemPayload,
  PurchaseOrderPayload,
  PurchaseOrderRow,
  PurchaseRequestItem,
} from './types'
import { LineageLinkButton } from '../supplychain/LineageLinkButton'
import { DocumentActionMenu } from '../documents'

const PAGE_SIZE = 20

type OrderAction = 'submit' | 'approve' | 'cancel' | 'close'

interface OrderConfirmCopy {
  title: string
  description: string
  confirmLabel: string
  tone: ConfirmActionTone
  withReason: boolean
  reasonRequired: boolean
  reasonLabel?: string
}

function confirmCopy(action: OrderAction, row: PurchaseOrderRow): OrderConfirmCopy {
  const number = row.purchase_order_number
  switch (action) {
    case 'submit':
      return {
        title: `Ajukan ${number}?`,
        description:
          'Pesanan akan dikirim ke penyetuju. Setelah diajukan, rincian item dan harga tidak dapat diubah sampai dokumen dikembalikan menjadi draf.',
        confirmLabel: 'Ajukan Pesanan',
        tone: 'primary',
        withReason: false,
        reasonRequired: false,
      }
    case 'approve':
      return {
        title: `Setujui ${number}?`,
        description:
          'Pesanan berstatus disetujui dan siap dikirimkan ke pemasok. Penerimaan barang dapat dicatat di gudang cabang tujuan saat barang tiba.',
        confirmLabel: 'Setujui Pesanan',
        tone: 'primary',
        withReason: false,
        reasonRequired: false,
      }
    case 'cancel':
      return {
        title: `Batalkan ${number}?`,
        description:
          'Pesanan akan dibatalkan dan tidak dapat menerima barang. Alasan pembatalan wajib diisi agar riwayat pengadaan tetap jelas bagi tim gudang dan keuangan.',
        confirmLabel: 'Batalkan Pesanan',
        tone: 'danger',
        withReason: true,
        reasonRequired: true,
        reasonLabel: 'Alasan Pembatalan',
      }
    default:
      return {
        title: `Tutup ${number}?`,
        description:
          'Pesanan akan ditutup dan tidak menerima penerimaan barang tambahan. Gunakan tindakan ini bila sisa kuantitas tidak akan dikirim oleh pemasok.',
        confirmLabel: 'Tutup Pesanan',
        tone: 'warning',
        withReason: false,
        reasonRequired: false,
      }
  }
}

interface OrderDeviceSpec {
  reference_device_id: number | null
  device_type: string
  device_name: string
  device_brand: string
  device_model: string
}

interface OrderLine {
  key: string
  purchaseRequestItemId: string | null
  item: SearchItem | null
  itemName: string
  itemCode: string
  itemType: ItemType
  productId: number | null
  ingredientId: number | null
  unitId: string
  unitName: string
  quantity: string
  unitPrice: string
  discount: string
  taxRate: string
  device: OrderDeviceSpec
}

let orderLineSeq = 1

function emptyOrderDeviceSpec(): OrderDeviceSpec {
  return { reference_device_id: null, device_type: 'MEDICAL', device_name: '', device_brand: '', device_model: '' }
}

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
    device: emptyOrderDeviceSpec(),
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
    device: {
      reference_device_id: item.reference_device_id ?? null,
      device_type: item.device_type ?? 'MEDICAL',
      device_name: item.device_name ?? item.item_name ?? '',
      device_brand: item.device_brand ?? '',
      device_model: item.device_model ?? '',
    },
  }
}


export function PurchaseOrdersPage() {
  return (
    <PurchasingToastProvider>
      <PurchaseOrdersContent />
    </PurchasingToastProvider>
  )
}

function PurchaseOrdersContent() {
  const { activeOutletId } = useAuth()
  const queryClient = useQueryClient()
  const toast = usePurchasingToast()
  const [searchParams] = useSearchParams()
  const searchParam = searchParams.get('search') ?? ''

  const [vendorId, setVendorId] = useState<number | ''>('')
  const [companyId, setCompanyId] = useState<number | ''>('')
  const [outletFilter, setOutletFilter] = useState<number | ''>(activeOutletId ?? '')
  const [status, setStatus] = useState('')
  const [dateFrom, setDateFrom] = useState('')
  const [dateTo, setDateTo] = useState('')
  const [search, setSearch] = useState(searchParam)
  useEffect(() => {
    if (searchParam) setSearch(searchParam)
  }, [searchParam])
  const [page, setPage] = useState(1)
  const [sortBy, setSortBy] = useState('')
  const [sortDir, setSortDir] = useState<'asc' | 'desc' | ''>('')
  const [formOpen, setFormOpen] = useState(false)
  const [detail, setDetail] = useState<PurchaseOrderRow | null>(null)
  const [confirm, setConfirm] = useState<{ action: OrderAction; row: PurchaseOrderRow } | null>(null)

  const optionsQuery = useQuery({ queryKey: ['purchasing-options'], queryFn: purchasingApi.options })
  const options = optionsQuery.data

  useEffect(() => {
    setOutletFilter(activeOutletId ?? '')
  }, [activeOutletId])

  const filter: PurchaseOrderFilter = {
    search,
    outlet_id: outletFilter,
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

  const actionMutation = useMutation({
    mutationFn: async ({ action, row, reason }: { action: OrderAction; row: PurchaseOrderRow; reason: string }) => {
      switch (action) {
        case 'submit':
          return purchasingApi.submitOrder(row.id)
        case 'approve':
          return purchasingApi.approveOrder(row.id)
        case 'close':
          return purchasingApi.closeOrder(row.id)
        default:
          return purchasingApi.cancelOrder(row.id, reason)
      }
    },
    onSuccess: (_res, variables) => {
      const labels: Record<OrderAction, string> = {
        submit: 'diajukan untuk persetujuan',
        approve: 'disetujui dan siap dikirim ke pemasok',
        cancel: 'dibatalkan dengan alasan tercatat',
        close: 'ditutup',
      }
      toast.success(`Pesanan ${variables.row.purchase_order_number} berhasil ${labels[variables.action]}.`)
      setConfirm(null)
      invalidate()
    },
    onError: (err) => toast.error(extractErrorMessage(err, 'Aksi pesanan pembelian gagal')),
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
    setOutletFilter(activeOutletId ?? '')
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
                ariaLabel="Filter pemasok"
                testId="po-filter-vendor"
              />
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
            <Field label="Cabang Tujuan">
              <DebouncedOutletSelect
                valueId={outletFilter}
                onChange={(outlet) => {
                  setOutletFilter(outlet?.id ?? '')
                  setPage(1)
                }}
                placeholder="Semua Cabang"
                ariaLabel="Filter cabang pesanan"
                testId="po-filter-outlet"
              />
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
            <table className="w-full min-w-[1280px] border-collapse text-left text-sm">
              <thead>
                <tr className="border-b border-[var(--border-card)] bg-[var(--bg-muted)]/60 text-[10px] font-bold uppercase tracking-wider text-[var(--text-secondary)]">
                  <SortableHeader column="purchase_order_number" label="Nomor PO" sortBy={sortBy} sortDir={sortDir} onSort={changeSort} />
                  <SortableHeader column="vendor_name" label="Pemasok & PT Pembeli" sortBy={sortBy} sortDir={sortDir} onSort={changeSort} />
                  <SortableHeader column="outlet_name" label="Cabang Tujuan" sortBy={sortBy} sortDir={sortDir} onSort={changeSort} />
                  <SortableHeader column="total_amount" label="Ringkasan Nilai" align="right" sortBy={sortBy} sortDir={sortDir} onSort={changeSort} />
                  <SortableHeader column="created_at" label="Dibuat" sortBy={sortBy} sortDir={sortDir} onSort={changeSort} />
                  <SortableHeader column="submitted_at" label="Diajukan" sortBy={sortBy} sortDir={sortDir} onSort={changeSort} />
                  <SortableHeader column="approved_at" label="Disetujui" sortBy={sortBy} sortDir={sortDir} onSort={changeSort} />
                  <SortableHeader column="status" label="Status" sortBy={sortBy} sortDir={sortDir} onSort={changeSort} />
                  <th className="px-3 py-3 text-right">Aksi</th>
                </tr>
              </thead>
              <tbody>
                {rows.map((row) => {
                  const prNumbers = row.purchase_request_numbers ?? []
                  const irNumbers = row.item_request_numbers ?? []
                  const totalDiscount = toNumber(row.discount_amount)
                  const sourceLabel =
                    prNumbers.length === 0
                      ? 'PO Langsung'
                      : `Dari ${prNumbers[0]}${prNumbers.length > 1 ? ` +${prNumbers.length - 1} PR` : ''}`
                  return (
                    <tr key={row.id} className="border-b border-[var(--border-card)] last:border-b-0 hover:bg-[var(--bg-muted)]/30">
                      <td className="px-3 py-3 align-top">
                        <p className="font-mono text-xs font-semibold text-[var(--text-primary)]">{row.purchase_order_number}</p>
                        <p className="mt-0.5 text-[11px] text-[var(--text-secondary)]">{sourceLabel}</p>
                        {irNumbers.length > 0 && (
                          <p className="mt-0.5 text-[10px] text-[var(--text-secondary)]">
                            Barang: {irNumbers[0]}
                            {irNumbers.length > 1 ? ` +${irNumbers.length - 1}` : ''}
                          </p>
                        )}
                      </td>
                      <td className="px-3 py-3 align-top">
                        <p className="text-xs font-semibold text-[var(--text-primary)]">{row.vendor_name}</p>
                        <p className="mt-0.5 text-[11px] text-[var(--text-secondary)]">{row.company_name}</p>
                      </td>
                      <td className="px-3 py-3 align-top">
                        <p className="text-xs text-[var(--text-secondary)]">{row.outlet_name}</p>
                        <p className="mt-0.5 text-[10px] text-[var(--text-secondary)]">
                          Perlu tiba {formatDateID(row.expected_delivery_date)}
                        </p>
                      </td>
                      <td className="px-3 py-3 text-right align-top">
                        <p className="text-xs font-semibold text-[var(--text-primary)]">
                          {formatRupiah(toNumber(row.total_amount), row.currency_code)}
                        </p>
                        <p className="mt-0.5 text-[10px] font-normal text-[var(--text-secondary)]">{row.item_count} item</p>
                        {totalDiscount > 0 && (
                          <p className="mt-0.5 text-[10px] font-normal text-[var(--text-secondary)]">
                            Diskon {formatRupiah(totalDiscount, row.currency_code)}
                          </p>
                        )}
                        {row.payment_terms && (
                          <p className="mt-0.5 max-w-[190px] truncate text-[10px] font-normal text-[var(--text-secondary)]" title={row.payment_terms}>
                            {row.payment_terms}
                          </p>
                        )}
                      </td>
                      <td className="px-3 py-3 align-top">
                        <p className="text-[11px] text-[var(--text-primary)]">{formatDateTimeWIB(row.created_at)}</p>
                        <p className="mt-0.5 text-[10px] text-[var(--text-secondary)]">{row.created_by_name ?? '-'}</p>
                      </td>
                      <td className="px-3 py-3 align-top">
                        <p className={`text-[11px] ${row.submitted_at ? 'text-[var(--text-primary)]' : 'text-[var(--text-secondary)]'}`}>
                          {row.submitted_at ? formatDateTimeWIB(row.submitted_at) : 'Belum diajukan'}
                        </p>
                        <p className="mt-0.5 text-[10px] text-[var(--text-secondary)]">{row.submitted_by_name ?? '-'}</p>
                      </td>
                      <td className="px-3 py-3 align-top">
                        <p className={`text-[11px] ${row.approved_at ? 'text-[var(--text-primary)]' : 'text-[var(--text-secondary)]'}`}>
                          {row.approved_at ? formatDateTimeWIB(row.approved_at) : 'Belum disetujui'}
                        </p>
                        <p className="mt-0.5 text-[10px] text-[var(--text-secondary)]">{row.approved_by_name ?? '-'}</p>
                        {row.cancelled_at && (
                          <p className="mt-1 text-[10px] text-[var(--text-secondary)]">
                            Dibatalkan {formatDateTimeWIB(row.cancelled_at)}
                          </p>
                        )}
                        {row.rejected_reason && (
                          <p className="mt-1 text-[10px] text-[var(--text-secondary)]">Alasan: {row.rejected_reason}</p>
                        )}
                      </td>
                      <td className="px-3 py-3 align-top">
                        <Badge tone={orderStatusTone(row.status)}>{orderStatusLabel(row.status)}</Badge>
                      </td>
                      <td className="px-3 py-3 align-top">
                        <div className="flex flex-wrap items-center justify-end gap-1.5">
                          <Button variant="secondary" onClick={() => setDetail(row)}>
                            Detail
                          </Button>
                          {row.status === 'DRAFT' && (
                            <PermissionGuard permission="purchasing:order:create">
                              <Button
                                variant="primary"
                                disabled={actionMutation.isPending}
                                onClick={() => setConfirm({ action: 'submit', row })}
                              >
                                <Send className="h-3.5 w-3.5" />
                                Ajukan
                              </Button>
                            </PermissionGuard>
                          )}
                          {row.status === 'SUBMITTED' && (
                            <PermissionGuard permission="purchasing:order:approve">
                              <Button
                                variant="primary"
                                disabled={actionMutation.isPending}
                                onClick={() => setConfirm({ action: 'approve', row })}
                              >
                                <CheckCircle2 className="h-3.5 w-3.5" />
                                Setujui
                              </Button>
                            </PermissionGuard>
                          )}
                          {(row.status === 'DRAFT' || row.status === 'SUBMITTED') && (
                            <PermissionGuard permission="purchasing:order:approve">
                              <Button variant="danger" disabled={actionMutation.isPending} onClick={() => setConfirm({ action: 'cancel', row })}>
                                <XCircle className="h-3.5 w-3.5" />
                                Batalkan
                              </Button>
                            </PermissionGuard>
                          )}
                          {row.status === 'RECEIVED' && (
                            <PermissionGuard permission="purchasing:order:approve">
                              <Button
                                variant="secondary"
                                disabled={actionMutation.isPending}
                                onClick={() => setConfirm({ action: 'close', row })}
                              >
                                <ClipboardCheck className="h-3.5 w-3.5" />
                                Tutup
                              </Button>
                            </PermissionGuard>
                          )}
                        </div>
                      </td>
                    </tr>
                  )
                })}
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
            toast.success(text)
            invalidate()
          }}
        />
      )}

      {detail && <OrderDetailModal row={detail} onClose={() => setDetail(null)} />}

      {confirm && resolvedCopy && (
        <ConfirmActionModal
          title={resolvedCopy.title}
          description={resolvedCopy.description}
          confirmLabel={resolvedCopy.confirmLabel}
          tone={resolvedCopy.tone}
          withReason={resolvedCopy.withReason}
          reasonRequired={resolvedCopy.reasonRequired}
          reasonLabel={resolvedCopy.reasonLabel}
          loading={actionMutation.isPending}
          onCancel={() => setConfirm(null)}
          onConfirm={(reason) => actionMutation.mutate({ action: confirm.action, row: confirm.row, reason })}
        />
      )}
    </div>
  )
}

function OrderDetailModal({ row, onClose }: { row: PurchaseOrderRow; onClose: () => void }) {
  const detailQuery = useQuery({ queryKey: ['purchasing-order', row.id], queryFn: () => purchasingApi.getOrder(row.id) })
  const order = detailQuery.data ?? row
  const items = order.items ?? []
  const currency = order.currency_code
  const totalOrdered = toNumber(order.total_ordered_qty ?? order.total_quantity_ordered)
  const totalReceived = toNumber(order.total_received_qty ?? order.total_quantity_received)
  const totalRemaining = toNumber(
    order.total_remaining_qty ?? Math.max(totalOrdered - totalReceived, 0),
  )
  const allReceived =
    items.length > 0
      ? totalRemaining <= 0
      : totalOrdered > 0 && totalRemaining <= 0
  const canCreateGRN =
    order.status !== 'CLOSED' &&
    order.status !== 'CANCELLED' &&
    !order.has_active_grn &&
    !allReceived &&
    totalRemaining > 0
  const itemDiscountTotal =
    order.item_discount_amount !== undefined
      ? toNumber(order.item_discount_amount)
      : Math.max(toNumber(order.discount_amount) - toNumber(order.order_discount_amount), 0)
  const orderDiscountTotal = toNumber(order.order_discount_amount)
  const grossTotal =
    order.gross_amount !== undefined
      ? toNumber(order.gross_amount)
      : toNumber(order.subtotal_amount) + toNumber(order.discount_amount)
  const footerColSpan = 8

  return (
    <Modal
      title={order.purchase_order_number}
      badge={<Badge tone={orderStatusTone(order.status)}>{orderStatusLabel(order.status)}</Badge>}
      description={`${order.vendor_name} · ${order.outlet_name} · ${order.company_name}`}
      onClose={onClose}
      width="max-w-5xl"
      footer={
        <>
          <LineageLinkButton documentType="PURCHASE_ORDER" documentId={order.id} />
          <DocumentActionMenu
            docType="PURCHASE_ORDER"
            sourceRef={order.id}
            documentNumber={order.purchase_order_number}
          />
          <Button variant="secondary" onClick={onClose}>
            Tutup
          </Button>
        </>
      }
    >
      <div className="space-y-4">
        <MetaList>
          <MetaItem label="Pemasok" value={order.vendor_name} />
          <MetaItem label="Cabang Tujuan" value={order.outlet_name} />
          <MetaItem label="Perlu Tiba" value={formatDateID(order.expected_delivery_date)} />
          <MetaItem label="Mata Uang" value={order.currency_code} />
          <MetaItem label="Disetujui Oleh" value={order.approved_by_name ?? 'Belum disetujui'} />
          <MetaItem label="Disetujui Pada" value={order.approved_at ? formatDateTime(order.approved_at) : '-'} />
          <MetaItem label="PR Terkait" value={(order.purchase_request_numbers ?? []).join(', ') || 'Pesanan langsung'} />
          <MetaItem label="Jumlah Item" value={`${items.length || order.item_count} baris`} />
        </MetaList>

        {order.notes && (
          <p className="text-xs leading-relaxed text-[var(--text-secondary)]">
            <span className="font-semibold text-[var(--text-primary)]">Catatan:</span> {order.notes}
          </p>
        )}

        {(order.linked_shipments ?? []).length > 0 && (
          <section>
            <h3 className="mb-2 text-xs font-bold uppercase tracking-wider text-[var(--text-secondary)]">Surat Jalan Terkait</h3>
            <div className="space-y-2">
              {(order.linked_shipments ?? []).map((shipment) => (
                <div
                  key={shipment.id}
                  className="flex flex-wrap items-center justify-between gap-2 rounded-xl border border-[var(--border-card)] bg-[var(--bg-muted)]/30 px-3 py-2"
                >
                  <div className="flex flex-wrap items-center gap-2 text-xs">
                    <span className="font-mono font-semibold text-[var(--text-primary)]">{shipment.shipment_number}</span>
                    <Badge tone={shipment.status === 'DELIVERED' ? 'success' : shipment.status === 'CANCELLED' ? 'danger' : 'info'}>
                      {shipment.status_label || shipment.status.replaceAll('_', ' ')}
                    </Badge>
                    <span className="text-[var(--text-secondary)]">
                      {shipment.courier_name}
                      {shipment.received_by_name ? ` · Diterima ${shipment.received_by_name}` : ''}
                    </span>
                  </div>
                  {shipment.status === 'DELIVERED' && canCreateGRN && (
                    <Link
                      to={`/purchasing/receipts?purchase_order_id=${order.id}&shipment_id=${shipment.id}`}
                      className="inline-flex items-center gap-1.5 rounded-xl border border-[var(--primary)]/30 bg-[var(--primary-soft-bg)] px-3 py-1.5 text-xs font-semibold text-[var(--primary-soft-text)] transition hover:border-[var(--primary)]"
                    >
                      <PackageCheck className="h-3.5 w-3.5" />
                      Lanjut Buat Penerimaan Barang (GRN)
                    </Link>
                  )}
                  {shipment.status === 'DELIVERED' && order.has_active_grn && order.grn_number && (
                    <Link
                      to={`/purchasing/receipts?search=${encodeURIComponent(order.grn_number)}`}
                      className="inline-flex items-center gap-1.5 rounded-xl border border-emerald-500/30 bg-emerald-500/10 px-3 py-1.5 text-xs font-semibold text-emerald-700 dark:text-emerald-300"
                    >
                      <Badge tone="success">GRN Tercatat</Badge>
                      <span className="font-mono">{order.grn_number}</span>
                    </Link>
                  )}
                  {shipment.status === 'DELIVERED' && allReceived && !order.has_active_grn && (
                    <Badge tone="success">Semua Barang Diterima</Badge>
                  )}
                </div>
              ))}
            </div>
          </section>
        )}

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
                  <th className="px-3 py-2.5 text-right">Harga Satuan (Bruto)</th>
                  <th className="px-3 py-2.5 text-right">Diskon</th>
                  <th className="px-3 py-2.5 text-right">Subtotal (DPP)</th>
                  <th className="px-3 py-2.5 text-right">Pajak</th>
                  <th className="px-3 py-2.5 text-right">Total Baris</th>
                </tr>
              </thead>
              <tbody>
                {items.map((item) => (
                  <tr key={item.id} className="border-b border-[var(--border-card)] last:border-b-0">
                    <td className="px-3 py-2.5">
                      <p className="text-xs font-semibold text-[var(--text-primary)]">{item.item_name}</p>
                      <p className="font-mono text-[10px] text-[var(--text-secondary)]">{item.item_code}</p>
                      {item.item_type === 'DEVICE' && (
                        <p className="text-[10px] text-[var(--text-secondary)]">
                          {[deviceTypeLabel(item.device_type), item.device_brand, item.device_model].filter(Boolean).join(' · ')}
                        </p>
                      )}
                    </td>
                    <td className="px-3 py-2.5 text-xs text-[var(--text-secondary)]">{item.unit_name}</td>
                    <td className="px-3 py-2.5 text-right text-xs">{formatQty(item.quantity_ordered)}</td>
                    <td className="px-3 py-2.5 text-right text-xs">{formatQty(item.quantity_received)}</td>
                    <td className="px-3 py-2.5 text-right text-xs">{formatRupiah(toNumber(item.unit_price), currency)}</td>
                    <td className="px-3 py-2.5 text-right text-xs">
                      {toNumber(item.discount_amount) > 0 ? (
                        <>
                          <span>{formatRupiah(toNumber(item.discount_amount), currency)}</span>
                          {toNumber(item.discount_percent) > 0 && (
                            <span className="mt-0.5 block text-[10px] text-[var(--text-secondary)]">
                              ({toNumber(item.discount_percent)}%)
                            </span>
                          )}
                        </>
                      ) : (
                        <span className="text-[var(--text-secondary)]">-</span>
                      )}
                    </td>
                    <td className="px-3 py-2.5 text-right text-xs font-semibold">{formatRupiah(toNumber(item.subtotal_amount), currency)}</td>
                    <td className="px-3 py-2.5 text-right text-xs">
                      {formatRupiah(toNumber(item.tax_amount), currency)}
                      {toNumber(item.tax_rate) > 0 && (
                        <span className="mt-0.5 block text-[10px] text-[var(--text-secondary)]">({toNumber(item.tax_rate)}%)</span>
                      )}
                    </td>
                    <td className="px-3 py-2.5 text-right text-xs font-semibold">
                      {formatRupiah(toNumber(item.line_total ?? toNumber(item.subtotal_amount) + toNumber(item.tax_amount)), currency)}
                    </td>
                  </tr>
                ))}
                {items.length === 0 && (
                  <tr>
                    <td colSpan={9} className="px-3 py-6 text-center text-xs text-[var(--text-secondary)]">
                      Belum ada item pada pesanan ini.
                    </td>
                  </tr>
                )}
              </tbody>
              {items.length > 0 && (
                <tfoot className="text-xs">
                  <tr className="border-t border-[var(--border-card)]">
                    <td colSpan={footerColSpan} className="px-3 py-1.5 text-right text-[var(--text-secondary)]">
                      Total Bruto
                    </td>
                    <td className="px-3 py-1.5 text-right font-semibold text-[var(--text-primary)]">
                      {formatRupiah(grossTotal, currency)}
                    </td>
                  </tr>
                  <tr>
                    <td colSpan={footerColSpan} className="px-3 py-1.5 text-right text-[var(--text-secondary)]">
                      Total Diskon
                      {itemDiscountTotal > 0 && orderDiscountTotal > 0 && (
                        <span className="ml-1 text-[10px]">
                          (Item {formatRupiah(itemDiscountTotal, currency)}
                          {orderDiscountTotal > 0 ? ` · PO ${formatRupiah(orderDiscountTotal, currency)}` : ''})
                        </span>
                      )}
                    </td>
                    <td className="px-3 py-1.5 text-right font-semibold text-[var(--text-primary)]">
                      {formatRupiah(toNumber(order.discount_amount), currency)}
                    </td>
                  </tr>
                  <tr>
                    <td colSpan={footerColSpan} className="px-3 py-1.5 text-right text-[var(--text-secondary)]">
                      Subtotal / DPP
                    </td>
                    <td className="px-3 py-1.5 text-right font-semibold text-[var(--text-primary)]">
                      {formatRupiah(toNumber(order.subtotal_amount), currency)}
                    </td>
                  </tr>
                  <tr>
                    <td colSpan={footerColSpan} className="px-3 py-1.5 text-right text-[var(--text-secondary)]">
                      Total PPN
                    </td>
                    <td className="px-3 py-1.5 text-right font-semibold text-[var(--text-primary)]">
                      {formatRupiah(toNumber(order.tax_amount), currency)}
                    </td>
                  </tr>
                  {toNumber(order.delivery_freight_total) > 0 && (
                    <tr>
                      <td colSpan={footerColSpan} className="px-3 py-1.5 text-right text-[var(--text-secondary)]">
                        Ongkos Kirim
                      </td>
                      <td className="px-3 py-1.5 text-right font-semibold text-[var(--text-primary)]">
                        {formatRupiah(toNumber(order.delivery_freight_total), currency)}
                      </td>
                    </tr>
                  )}
                  <tr className="border-t border-[var(--border-card)] bg-[var(--bg-muted)]/40">
                    <td colSpan={footerColSpan} className="px-3 py-2.5 text-right text-sm font-bold text-[var(--text-primary)]">
                      Grand Total
                    </td>
                    <td className="px-3 py-2.5 text-right text-sm font-bold text-[var(--text-primary)]">
                      {formatRupiah(toNumber(order.total_amount), currency)}
                    </td>
                  </tr>
                </tfoot>
              )}
            </table>
          </div>
        )}

        {(order.receipts ?? []).length > 0 && (
          <div>
            <h3 className="mb-2 text-xs font-bold uppercase tracking-wider text-[var(--text-secondary)]">
              Penerimaan Terkait
              {allReceived && <span className="ml-2"><Badge tone="success">Semua Barang Diterima</Badge></span>}
            </h3>
            <div className="divide-y divide-[var(--border-card)] rounded-xl border border-[var(--border-card)]">
              {(order.receipts ?? []).map((receipt) => (
                <div key={receipt.id} className="flex items-center justify-between gap-2 px-3 py-2 text-xs">
                  <Link
                    to={`/purchasing/receipts?search=${encodeURIComponent(receipt.goods_receipt_number)}`}
                    className="font-mono font-semibold text-[var(--primary)] hover:underline"
                  >
                    {receipt.goods_receipt_number}
                  </Link>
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
  const [destinationOutletId, setDestinationOutletId] = useState<number | ''>(outletId ?? '')
  const [companyId, setCompanyId] = useState('')
  const [expectedDate, setExpectedDate] = useState('')
  const [paymentTerms, setPaymentTerms] = useState('')
  const [notes, setNotes] = useState('')
  const [selectedRequestIds, setSelectedRequestIds] = useState<string[]>([])
  const [lines, setLines] = useState<OrderLine[]>([])
  const [error, setError] = useState<string | null>(null)

  const outletCompanyId = options?.outlets.find((outlet) => outlet.id === Number(destinationOutletId))?.company_id ?? null
  const defaultCompanyId = outletCompanyId ?? options?.default_company_id ?? null

  useEffect(() => {
    if (defaultCompanyId) setCompanyId(String(defaultCompanyId))
  }, [defaultCompanyId])

  const approvedQuery = useQuery({
    queryKey: ['purchasing-approved-requests', destinationOutletId],
    queryFn: () => purchasingApi.approvedRequests(destinationOutletId === '' ? null : destinationOutletId),
    enabled: mode === 'conversion' && destinationOutletId !== '',
  })
  const approvedRequests = approvedQuery.data ?? []

  const pcsUnit = (options?.units ?? []).find((unit) => unit.code.toUpperCase() === 'PCS') ?? (options?.units ?? [])[0]
  const pcsUnitId = pcsUnit?.id ?? 0
  const pcsUnitName = pcsUnit?.name ?? 'PCS'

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

  const toggleRequest = (requestId: string, checked: boolean) => {
    const nextIds = checked ? [...selectedRequestIds, requestId] : selectedRequestIds.filter((id) => id !== requestId)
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
      if (!destinationOutletId) throw new Error('Cabang tujuan wajib dipilih.')
      if (lines.length === 0) throw new Error('Pesanan minimal memiliki satu item.')
      if (expectedDate && expectedDate < todayISO()) {
        throw new Error('Tanggal perlu tiba tidak boleh lebih awal dari hari ini.')
      }
      const payload: PurchaseOrderPayload = {
        vendor_id: Number(vendorId),
        buyer_company_id: Number(companyId),
        destination_outlet_id: Number(destinationOutletId),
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
          if (line.itemType === 'DEVICE') {
            const deviceName = line.device.device_name.trim() || line.itemName.trim()
            if (!deviceName) throw new Error('Nama perangkat wajib diisi.')
            if (!Number.isInteger(quantity) || quantity < 1) throw new Error('Kuantitas perangkat harus bilangan bulat minimal 1.')
            const devicePayload: PurchaseOrderItemPayload = {
              purchase_request_item_id: line.purchaseRequestItemId,
              item_type: 'DEVICE',
              product_id: null,
              ingredient_id: null,
              device_type: line.device.device_type || 'OTHER',
              device_name: deviceName,
              device_brand: line.device.device_brand.trim() || null,
              device_model: line.device.device_model.trim() || null,
              reference_device_id: line.device.reference_device_id,
              unit_id: Number(line.unitId) || pcsUnitId,
              quantity_ordered: quantity,
              unit_price: price,
              discount_amount: Number(line.discount || 0),
              tax_rate: Number(line.taxRate || 0),
              buyer_company_id: Number(companyId),
            }
            return devicePayload
          }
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
        {error && (
          <p className="rounded-lg bg-rose-500/10 px-3 py-2 text-xs font-semibold leading-relaxed text-rose-700 dark:text-rose-300">
            {error}
          </p>
        )}

        <div className="flex flex-wrap gap-2">
          <Button
            variant={mode === 'conversion' ? 'primary' : 'secondary'}
            onClick={() => {
              setMode('conversion')
              setLines([])
              setSelectedRequestIds([])
            }}
          >
            <FileText className="h-3.5 w-3.5" />
            Konversi dari PR
          </Button>
          <Button
            variant={mode === 'direct' ? 'primary' : 'secondary'}
            onClick={() => {
              setMode('direct')
              setLines([])
              setSelectedRequestIds([])
            }}
          >
            <PackageSearch className="h-3.5 w-3.5" />
            Pesanan Langsung
          </Button>
        </div>

        <div className="grid gap-3 md:grid-cols-2 lg:grid-cols-3">
          <Field label="Pemasok" required>
            <DebouncedVendorSelect
              valueId={vendorId ? Number(vendorId) : null}
              onChange={(vendor) => setVendorId(vendor ? String(vendor.id) : '')}
              placeholder="Pilih pemasok"
              ariaLabel="Pemasok"
              required
              testId="po-form-vendor"
            />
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
          <Field label="Cabang Tujuan" required>
            <DebouncedOutletSelect
              valueId={destinationOutletId}
              onChange={(outlet) => setDestinationOutletId(outlet?.id ?? '')}
              placeholder="Pilih cabang tujuan"
              ariaLabel="Cabang Tujuan"
              required
              testId="po-form-outlet"
            />
          </Field>
          <Field label="Perlu Tiba" hint="Tidak boleh lebih awal dari hari ini.">
            <TextInput
              type="date"
              min={todayISO()}
              aria-label="Tanggal perlu tiba"
              value={expectedDate}
              onChange={(event) => setExpectedDate(event.target.value)}
            />
          </Field>
          <Field label="Termin Pembayaran">
            <TextInput value={paymentTerms} onChange={(event) => setPaymentTerms(event.target.value)} placeholder="Contoh: Net 30 hari" />
          </Field>
          <Field label="Catatan">
            <TextInput value={notes} onChange={(event) => setNotes(event.target.value)} placeholder="Keterangan tambahan (opsional)" />
          </Field>
        </div>

        {mode === 'conversion' && (
          <div className="rounded-xl border border-[var(--border-card)] p-3">
            <h3 className="mb-2 text-xs font-bold uppercase tracking-wider text-[var(--text-secondary)]">Pilih PR yang Disetujui</h3>
            {approvedQuery.isLoading ? (
              <LoadingBlock label="Memuat PR siap pesan..." />
            ) : approvedRequests.length === 0 ? (
              <p className="text-xs text-[var(--text-secondary)]">Belum ada PR berstatus Disetujui atau Dipesan Sebagian.</p>
            ) : (
              <div className="grid gap-2 sm:grid-cols-2 lg:grid-cols-3">
                {approvedRequests.map((request) => (
                  <label key={request.id} className="flex cursor-pointer items-start gap-2 rounded-lg border border-[var(--border-card)] px-3 py-2 text-xs">
                    <input
                      type="checkbox"
                      className="mt-0.5"
                      checked={selectedRequestIds.includes(request.id)}
                      onChange={(event) => toggleRequest(request.id, event.target.checked)}
                    />
                    <span>
                      <span className="block font-mono font-semibold text-[var(--text-primary)]">{request.purchase_request_number}</span>
                      <span className="text-[var(--text-secondary)]">
                        {request.department_name} · {request.item_count} item
                      </span>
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
              <div className="flex flex-wrap gap-2">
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
                  Tambah Barang
                </Button>
                <Button
                  variant="secondary"
                  onClick={() => {
                    const deviceLine = lineFromItem({
                      item_type: 'PRODUCT',
                      product_id: null,
                      ingredient_id: null,
                      item_code: 'DEV',
                      item_name: '',
                      unit_id: pcsUnitId,
                      unit_code: 'PCS',
                      unit_name: pcsUnitName,
                      quantity: 0,
                      available_quantity: 0,
                      conversions: [],
                    })
                    setLines((current) => [
                      ...current,
                      { ...deviceLine, item: null, itemType: 'DEVICE', itemName: '', itemCode: 'DEV', unitId: String(pcsUnitId), unitName: pcsUnitName },
                    ])
                  }}
                >
                  <Plus className="h-3.5 w-3.5" />
                  Tambah Perangkat
                </Button>
              </div>
            )}
          </div>

          {lines.length === 0 ? (
            <p className="rounded-xl border border-dashed border-[var(--border-card)] px-4 py-6 text-center text-xs text-[var(--text-secondary)]">
              {mode === 'conversion' ? 'Pilih satu atau beberapa PR di atas untuk memuat item.' : 'Tambahkan baris item pesanan langsung.'}
            </p>
          ) : (
            <div className="space-y-2">
              {lines.map((line, index) => (
                <div key={line.key} className="grid gap-2 border-b border-[var(--border-card)] pb-3 last:border-b-0 last:pb-0 md:grid-cols-12">
                  {line.itemType === 'DEVICE' && (
                    <div className="rounded-xl border border-[var(--border-card)] bg-[var(--bg-app-alt)]/40 p-3 md:col-span-12">
                      <div className="mb-2 flex items-center justify-between">
                        <Badge tone="info">Perangkat / Alat Klinik</Badge>
                        <span className="text-[10px] text-[var(--text-secondary)]">
                          {mode === 'conversion' ? 'Metadata disalin dari permintaan pembelian' : 'Satuan otomatis PCS'}
                        </span>
                      </div>
                      {mode === 'direct' ? (
                        <div className="grid gap-2 lg:grid-cols-12 lg:items-end">
                          <div className="lg:col-span-4">
                            <Field label="Spesifikasi Acuan">
                              <DebouncedDeviceSelect
                                mode="spec"
                                valueId={line.device.reference_device_id}
                                onChange={(reference) => {
                                  if (!reference) {
                                    updateLine(line.key, { device: { ...line.device, reference_device_id: null } })
                                    return
                                  }
                                  updateLine(line.key, {
                                    device: {
                                      reference_device_id: reference.id,
                                      device_type: reference.device_type || 'MEDICAL',
                                      device_name: reference.device_name || '',
                                      device_brand: reference.brand ?? '',
                                      device_model: reference.model_name ?? '',
                                    },
                                    itemName: reference.device_name || line.itemName,
                                  })
                                }}
                                placeholder="Tulis spesifikasi baru atau cari perangkat..."
                                ariaLabel={`Spesifikasi acuan perangkat baris ${index + 1}`}
                                testId={`po-device-ref-${index + 1}`}
                              />
                            </Field>
                          </div>
                          <div className="lg:col-span-2">
                            <Field label="Jenis Perangkat">
                              <SelectInput
                                aria-label={`Jenis perangkat baris ${index + 1}`}
                                value={line.device.device_type}
                                onChange={(event) => updateLine(line.key, { device: { ...line.device, device_type: event.target.value } })}
                              >
                                {DEVICE_TYPE_OPTIONS.map((option) => (
                                  <option key={option.value} value={option.value}>
                                    {option.label}
                                  </option>
                                ))}
                              </SelectInput>
                            </Field>
                          </div>
                          <div className="lg:col-span-3">
                            <Field label="Nama Perangkat" required>
                              <TextInput
                                aria-label={`Nama perangkat baris ${index + 1}`}
                                value={line.device.device_name}
                                onChange={(event) =>
                                  updateLine(line.key, {
                                    device: { ...line.device, device_name: event.target.value },
                                    itemName: event.target.value,
                                  })
                                }
                                placeholder="Contoh: USG Portable"
                              />
                            </Field>
                          </div>
                          <div className="lg:col-span-2">
                            <Field label="Merek">
                              <TextInput
                                aria-label={`Merek perangkat baris ${index + 1}`}
                                value={line.device.device_brand}
                                onChange={(event) => updateLine(line.key, { device: { ...line.device, device_brand: event.target.value } })}
                              />
                            </Field>
                          </div>
                          <div className="lg:col-span-1">
                            <Field label="Model">
                              <TextInput
                                aria-label={`Model perangkat baris ${index + 1}`}
                                value={line.device.device_model}
                                onChange={(event) => updateLine(line.key, { device: { ...line.device, device_model: event.target.value } })}
                              />
                            </Field>
                          </div>
                        </div>
                      ) : (
                        <div className="flex flex-wrap items-center gap-2 text-[11px] text-[var(--text-secondary)]">
                          <span className="font-semibold text-[var(--text-primary)]">{line.device.device_name || line.itemName}</span>
                          <Badge tone="neutral">{deviceTypeLabel(line.device.device_type)}</Badge>
                          {line.device.device_brand && <span>Merek {line.device.device_brand}</span>}
                          {line.device.device_model && <span>Model {line.device.device_model}</span>}
                          <span>Satuan {line.unitName || pcsUnitName}</span>
                        </div>
                      )}
                    </div>
                  )}
                  <div className="md:col-span-4">
                    {line.itemType === 'DEVICE' ? (
                      <div className="flex h-full flex-col justify-center">
                        <p className="text-[10px] font-bold uppercase tracking-wider text-[var(--text-secondary)]">Item {index + 1}</p>
                        <p className="text-xs font-semibold text-[var(--text-primary)]">{line.device.device_name || line.itemName || 'Perangkat baru'}</p>
                        <p className="font-mono text-[10px] text-[var(--text-secondary)]">{line.itemCode || 'DEV'}</p>
                      </div>
                    ) : mode === 'direct' ? (
                      <DebouncedItemSelect
                        outletId={destinationOutletId}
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
                        <p className="text-[10px] font-bold uppercase tracking-wider text-[var(--text-secondary)]">Item {index + 1}</p>
                        <p className="text-xs font-semibold text-[var(--text-primary)]">{line.itemName}</p>
                        <p className="font-mono text-[10px] text-[var(--text-secondary)]">{line.itemCode}</p>
                      </div>
                    )}
                  </div>
                  <div className="md:col-span-2">
                    <Field label="Satuan">
                      <SelectInput
                        aria-label={line.itemType === 'DEVICE' ? `Satuan perangkat baris ${index + 1}` : `Satuan item ${index + 1}`}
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
                            {line.unitId &&
                              line.unitName &&
                              String(line.item.unit_id) !== line.unitId &&
                              !(line.item.conversions ?? []).some((conversion) => String(conversion.unit_id) === line.unitId) && (
                                <option value={line.unitId}>{line.unitName}</option>
                              )}
                          </>
                        ) : (
                          <option value={line.unitId}>{line.unitName}</option>
                        )}
                      </SelectInput>
                    </Field>
                  </div>
                  <div className="md:col-span-2">
                    <Field label="Kuantitas">
                      <TextInput
                        type="number"
                        min="0"
                        step="any"
                        aria-label={line.itemType === 'DEVICE' ? `Kuantitas perangkat baris ${index + 1}` : `Kuantitas item ${index + 1}`}
                        value={line.quantity}
                        onChange={(event) => updateLine(line.key, { quantity: event.target.value })}
                      />
                    </Field>
                  </div>
                  <div className="md:col-span-2">
                    <Field label="Harga Satuan">
                      <TextInput
                        type="number"
                        min="0"
                        step="any"
                        aria-label={line.itemType === 'DEVICE' ? `Harga perangkat baris ${index + 1}` : `Harga item ${index + 1}`}
                        value={line.unitPrice}
                        onChange={(event) => updateLine(line.key, { unitPrice: event.target.value })}
                      />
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

        <div className="ml-auto w-full max-w-sm space-y-1 border-t border-[var(--border-card)] pt-3 text-xs">
          <Row label="Subtotal" value={formatRupiah(totals.subtotal)} />
          <Row label="Diskon" value={formatRupiah(totals.discount)} />
          <Row label="Pajak" value={formatRupiah(totals.tax)} />
          <div className="mt-1 flex justify-between border-t border-[var(--border-card)] pt-1.5 text-sm font-bold text-[var(--text-primary)]">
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
