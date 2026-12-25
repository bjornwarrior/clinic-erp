import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query'
import { Ban, CheckCircle2, FileWarning, Plus, ReceiptText, RotateCcw, Search, ShieldCheck, Wallet } from 'lucide-react'
import { useEffect, useMemo, useState } from 'react'
import { useSearchParams } from 'react-router-dom'
import { extractErrorMessage } from '../../api/client'
import { PermissionGuard } from '../../components/PermissionGuard'
import { DebouncedDocumentSelect, type DocumentSelectOption } from '../../components/ui/DebouncedDocumentSelect'
import { DebouncedOutletSelect, DebouncedVendorSelect } from '../../components/ui/DebouncedMasterSelect'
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
import { nextSortState, SortableHeader } from '../inventory/SortableHeader'
import { purchasingApi } from './api'
import { MetaItem, MetaList, Modal, Pagination } from './components'
import { ConfirmActionModal } from './components/ConfirmActionModal'
import { PurchasingToastProvider, usePurchasingToast } from './components/ToastNotification'
import {
  billPaymentStatusLabel,
  billPaymentStatusTone,
  billTypeLabel,
  billTypeTone,
  formatDateID,
  formatDateTimeID,
  formatQty,
  labelOf,
  matchStatusLabel,
  matchStatusTone,
  paymentRecordStatusLabel,
  paymentRecordStatusTone,
  toNumber,
  todayISO,
} from './format'
import type {
  BillingOrderOption,
  PurchasingOptions,
  VendorBillFilter,
  VendorBillPaymentRow,
  VendorBillPayload,
  VendorBillRow,
  VendorBillShipmentRow,
  VendorBillSummary,
} from './types'
import { LineageLinkButton } from '../supplychain/LineageLinkButton'
import { JournalEntriesPanel } from '../accounting/JournalEntriesPanel'
import { DocumentActionMenu } from '../documents'
import { deliveryApi } from '../delivery/api'
import { COURIER_TYPE_LABELS, REFERENCE_TYPE_LABELS, shipmentStatusLabel } from '../delivery/format'
import type { ShipmentRow } from '../delivery/types'

const PAGE_SIZE = 20

function billingOrderToOption(order: BillingOrderOption): DocumentSelectOption<BillingOrderOption> {
  return {
    id: order.purchase_order_id,
    documentNumber: order.purchase_order_number,
    documentTypeLabel: 'Pesanan Pembelian',
    documentTypeTone: 'info',
    statusLabel: order.status_label ?? order.status.replaceAll('_', ' '),
    statusTone: order.status === 'RECEIVED' ? 'success' : order.status === 'PARTIALLY_RECEIVED' ? 'warning' : 'info',
    partyOrRoute: [order.vendor_name, order.outlet_name].filter(Boolean).join(' · '),
    documentDate: order.created_at,
    itemCount: order.item_count ?? null,
    totalAmount: order.total_amount,
    subtitleNote: `${order.goods_receipt_count ?? order.grn_count ?? 0} GRN terposting`,
    raw: order,
  }
}

export function VendorBillsPage() {
  return (
    <PurchasingToastProvider>
      <VendorBillsContent />
    </PurchasingToastProvider>
  )
}

function VendorBillsContent() {
  const { activeOutletId } = useAuth()
  const queryClient = useQueryClient()
  const toast = usePurchasingToast()

  const [searchParams, setSearchParams] = useSearchParams()
  const initialFreightShipmentId = searchParams.get('create_freight_shipment_id') ?? ''
  const searchParam = searchParams.get('search') ?? ''
  const [vendorId, setVendorId] = useState<number | ''>('')
  const [outletFilter, setOutletFilter] = useState<number | ''>(activeOutletId ?? '')
  const [companyId, setCompanyId] = useState<number | ''>('')
  const [billType, setBillType] = useState('')
  const [paymentStatus, setPaymentStatus] = useState('')
  const [matchStatus, setMatchStatus] = useState('')
  const [dateFrom, setDateFrom] = useState('')
  const [dateTo, setDateTo] = useState('')
  const [searchInput, setSearchInput] = useState(searchParam)
  const [search, setSearch] = useState(searchParam.trim())
  const [page, setPage] = useState(1)
  const [sortBy, setSortBy] = useState('')
  const [sortDir, setSortDir] = useState<'asc' | 'desc' | ''>('')
  const [formOpen, setFormOpen] = useState(false)
  const [freightPrefillId, setFreightPrefillId] = useState<string | null>(null)
  const [detail, setDetail] = useState<VendorBillRow | null>(null)
  const [rematchTarget, setRematchTarget] = useState<VendorBillRow | null>(null)

  useEffect(() => {
    const timer = window.setTimeout(() => {
      setSearch(searchInput.trim())
      setPage(1)
    }, 300)
    return () => window.clearTimeout(timer)
  }, [searchInput])

  useEffect(() => {
    if (searchParam) {
      setSearchInput(searchParam)
      setSearch(searchParam)
    }
  }, [searchParam])

  useEffect(() => {
    if (!initialFreightShipmentId) return
    setFreightPrefillId(initialFreightShipmentId)
    setFormOpen(true)
  }, [initialFreightShipmentId])

  const openForm = (freightShipmentId: string | null = null) => {
    setFreightPrefillId(freightShipmentId)
    setFormOpen(true)
  }

  const clearFreightPrefillParam = () => {
    if (!searchParams.has('create_freight_shipment_id')) return
    const next = new URLSearchParams(searchParams)
    next.delete('create_freight_shipment_id')
    setSearchParams(next, { replace: true })
  }

  const optionsQuery = useQuery({ queryKey: ['purchasing-options'], queryFn: purchasingApi.options })
  const options = optionsQuery.data

  useEffect(() => {
    setOutletFilter(activeOutletId ?? '')
  }, [activeOutletId])

  const filter: VendorBillFilter = {
    search,
    outlet_id: outletFilter,
    vendor_id: vendorId,
    buyer_company_id: companyId,
    bill_type: billType,
    payment_status: paymentStatus,
    match_status: matchStatus,
    date_from: dateFrom,
    date_to: dateTo,
    sort_by: sortBy || undefined,
    sort_dir: sortDir || undefined,
    page,
    limit: PAGE_SIZE,
  }

  const listQuery = useQuery({ queryKey: ['purchasing-bills', filter], queryFn: () => purchasingApi.listBills(filter) })
  const rows = listQuery.data?.data ?? []
  const meta = listQuery.data?.meta
  const summary = meta?.summary as unknown as VendorBillSummary | undefined
  const totalPages = meta?.total_pages ?? 1
  const currentPage = Math.min(page, Math.max(1, totalPages))

  const invalidate = () => {
    void queryClient.invalidateQueries({ queryKey: ['purchasing-bills'] })
    void queryClient.invalidateQueries({ queryKey: ['purchasing-bill'] })
    void queryClient.invalidateQueries({ queryKey: ['purchasing-audit'] })
    void queryClient.invalidateQueries({ queryKey: ['accounting-journal-entries'] })
    void queryClient.invalidateQueries({ queryKey: ['delivery-shipments'] })
    void queryClient.invalidateQueries({ queryKey: ['delivery-shipment'] })
  }

  const rematchMutation = useMutation({
    mutationFn: (row: VendorBillRow) => purchasingApi.rematchBill(row.id),
    onSuccess: (_res, row) => {
      toast.success(`Faktur ${row.vendor_bill_number} berhasil dicocokkan ulang.`)
      setRematchTarget(null)
      invalidate()
    },
    onError: (err) => toast.error(extractErrorMessage(err, 'Gagal mencocokkan ulang faktur')),
  })

  const changeSort = (column: string) => {
    const next = nextSortState(sortBy, sortDir, column)
    setSortBy(next.sortBy)
    setSortDir(next.sortDir)
    setPage(1)
  }

  const resetFilter = () => {
    setVendorId('')
    setOutletFilter(activeOutletId ?? '')
    setCompanyId('')
    setBillType('')
    setPaymentStatus('')
    setMatchStatus('')
    setDateFrom('')
    setDateTo('')
    setSearchInput('')
    setSearch('')
    setSortBy('')
    setSortDir('')
    setPage(1)
  }

  return (
    <div className="space-y-6">
      <PageHeader
        eyebrow="Pengadaan"
        title="Faktur Pemasok"
        description="Catat tagihan vendor dan validasi otomatis terhadap pesanan serta penerimaan barang melalui Three-Way Matching sebelum pembayaran."
        actions={
          <PermissionGuard permission="purchasing:bill:create">
            <Button variant="primary" onClick={() => openForm()}>
              <Plus className="h-4 w-4" />
              Catat Faktur
            </Button>
          </PermissionGuard>
        }
      />

      <div className="grid gap-3 sm:grid-cols-2 xl:grid-cols-5">
        <StatCard
          label="Faktur Belum Lunas"
          value={formatQty(summary?.unpaid_bill_count ?? 0)}
          subtext="Belum lunas / sebagian"
          tone="warning"
        />
        <StatCard
          label="Selisih / Menunggu Verifikasi"
          value={formatQty(summary?.discrepancy_or_pending_count ?? 0)}
          subtext="Perlu ditinjau Finance"
          tone="danger"
        />
        <StatCard
          label="Jatuh Tempo ≤ 7 Hari"
          value={formatQty(summary?.overdue_or_due_soon_count ?? 0)}
          subtext="Termasuk yang lewat jatuh tempo"
          tone="info"
        />
        <StatCard
          label="Total Utang Berjalan"
          value={formatRupiah(toNumber(summary?.total_payable_amount))}
          subtext="Sesuai filter aktif"
          tone="neutral"
        />
        <StatCard
          label="Total Dibayar Bulan Ini"
          value={formatRupiah(toNumber(summary?.total_paid_this_month_amount))}
          subtext="Pembayaran aktif bulan berjalan"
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
                ariaLabel="Filter pemasok faktur"
                testId="bill-filter-vendor"
              />
            </Field>
          </div>
          <div className="lg:col-span-2">
            <Field label="Cabang">
              <DebouncedOutletSelect
                valueId={outletFilter}
                onChange={(outlet) => {
                  setOutletFilter(outlet?.id ?? '')
                  setPage(1)
                }}
                placeholder="Semua Cabang"
                ariaLabel="Filter cabang faktur"
                testId="bill-filter-outlet"
              />
            </Field>
          </div>
          <div className="lg:col-span-2">
            <Field label="PT Pembayar">
              <SelectInput
                aria-label="Filter PT pembayar faktur"
                value={companyId}
                onChange={(event) => {
                  setCompanyId(event.target.value === '' ? '' : Number(event.target.value))
                  setPage(1)
                }}
              >
                <option value="">Semua PT</option>
                {(options?.companies ?? []).map((company) => (
                  <option key={company.id} value={company.id}>
                    {company.name}
                  </option>
                ))}
              </SelectInput>
            </Field>
          </div>
          <div className="lg:col-span-2">
            <Field label="Jenis Faktur">
              <SelectInput
                aria-label="Filter jenis faktur pemasok"
                value={billType}
                onChange={(event) => {
                  setBillType(event.target.value)
                  setPage(1)
                }}
              >
                <option value="">Semua jenis faktur</option>
                <option value="GOODS">Faktur Barang</option>
                <option value="FREIGHT">Faktur Ekspedisi</option>
              </SelectInput>
            </Field>
          </div>
          <div className="lg:col-span-2">
            <Field label="Status Bayar">
              <SelectInput
                aria-label="Filter status pembayaran faktur"
                value={paymentStatus}
                onChange={(event) => {
                  setPaymentStatus(event.target.value)
                  setPage(1)
                }}
              >
                <option value="">Semua status bayar</option>
                {['UNPAID', 'PARTIALLY_PAID', 'PAID', 'CANCELLED'].map((value) => (
                  <option key={value} value={value}>
                    {billPaymentStatusLabel(value)}
                  </option>
                ))}
              </SelectInput>
            </Field>
          </div>
          <div className="lg:col-span-2">
            <Field label="Status Pencocokan">
              <SelectInput
                aria-label="Filter status pencocokan faktur"
                value={matchStatus}
                onChange={(event) => {
                  setMatchStatus(event.target.value)
                  setPage(1)
                }}
              >
                <option value="">Semua status match</option>
                {['MATCHED', 'DISCREPANCY', 'FORCE_APPROVED', 'PENDING'].map((value) => (
                  <option key={value} value={value}>
                    {matchStatusLabel(value)}
                  </option>
                ))}
              </SelectInput>
            </Field>
          </div>
          <div className="lg:col-span-2">
            <Field label="Dari Tanggal">
              <TextInput
                type="date"
                aria-label="Filter faktur dari tanggal"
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
                aria-label="Filter faktur sampai tanggal"
                value={dateTo}
                onChange={(event) => {
                  setDateTo(event.target.value)
                  setPage(1)
                }}
              />
            </Field>
          </div>
          <div className="lg:col-span-5">
            <Field label="Cari">
              <div className="relative">
                <Search className="pointer-events-none absolute left-3.5 top-1/2 h-4 w-4 -translate-y-1/2 text-[var(--text-secondary)]" />
                <TextInput
                  value={searchInput}
                  onChange={(event) => setSearchInput(event.target.value)}
                  placeholder="Nomor faktur / faktur vendor / PO / surat jalan..."
                  className="pl-10"
                  aria-label="Cari faktur pemasok"
                />
              </div>
            </Field>
          </div>
          <div className="flex justify-end md:col-span-2 lg:col-span-7">
            <Button variant="ghost" onClick={resetFilter}>
              Reset Filter
            </Button>
          </div>
        </div>
      </div>

      {listQuery.isError && <Alert tone="error">{extractErrorMessage(listQuery.error, 'Gagal memuat faktur pemasok')}</Alert>}

      {listQuery.isLoading ? (
        <LoadingBlock label="Memuat faktur pemasok..." />
      ) : rows.length === 0 ? (
        <EmptyState
          icon={ReceiptText}
          title="Belum ada faktur pemasok"
          description="Catat faktur dari pesanan pembelian yang sudah diterima untuk memulai Three-Way Matching."
          action={
            <PermissionGuard permission="purchasing:bill:create">
              <Button variant="primary" onClick={() => openForm()}>
                <Plus className="h-3.5 w-3.5" />
                Catat Faktur
              </Button>
            </PermissionGuard>
          }
        />
      ) : (
        <div className="overflow-hidden rounded-2xl border border-[var(--border-card)] bg-[var(--bg-surface)] shadow-xs">
          <div className="overflow-x-auto">
            <table className="w-full min-w-[1360px] border-collapse text-left text-sm">
              <thead>
                <tr className="border-b border-[var(--border-card)] bg-[var(--bg-muted)]/60 text-[10px] font-bold uppercase tracking-wider text-[var(--text-secondary)]">
                  <SortableHeader column="vendor_bill_number" label="Nomor Faktur" sortBy={sortBy} sortDir={sortDir} onSort={changeSort} />
                  <SortableHeader column="vendor_name" label="Pemasok" sortBy={sortBy} sortDir={sortDir} onSort={changeSort} />
                  <SortableHeader column="bill_date" label="Tanggal Faktur" sortBy={sortBy} sortDir={sortDir} onSort={changeSort} />
                  <SortableHeader column="due_date" label="Jatuh Tempo" sortBy={sortBy} sortDir={sortDir} onSort={changeSort} />
                  <SortableHeader column="total_amount" label="Total Tagihan" align="right" sortBy={sortBy} sortDir={sortDir} onSort={changeSort} />
                  <SortableHeader column="paid_amount" label="Dibayar" align="right" sortBy={sortBy} sortDir={sortDir} onSort={changeSort} />
                  <SortableHeader column="remaining_amount" label="Sisa Tagihan" align="right" sortBy={sortBy} sortDir={sortDir} onSort={changeSort} />
                  <SortableHeader column="payment_status" label="Status Bayar" sortBy={sortBy} sortDir={sortDir} onSort={changeSort} />
                  <SortableHeader column="match_status" label="Three-Way Match" sortBy={sortBy} sortDir={sortDir} onSort={changeSort} />
                  <th className="px-3 py-3 text-right">Aksi</th>
                </tr>
              </thead>
              <tbody>
                {rows.map((row) => (
                  <tr key={row.id} className="border-b border-[var(--border-card)] last:border-b-0 hover:bg-[var(--bg-muted)]/30">
                    <td className="px-3 py-3">
                      <div className="flex flex-wrap items-center gap-1.5">
                        <p className="font-mono text-xs font-semibold text-[var(--text-primary)]">{row.vendor_bill_number}</p>
                        <Badge tone={billTypeTone(row.bill_type)}>{billTypeLabel(row.bill_type)}</Badge>
                      </div>
                      <p className="mt-0.5 text-[11px] text-[var(--text-secondary)]">{row.vendor_invoice_number}</p>
                      <p className="mt-0.5 font-mono text-[10px] text-[var(--text-secondary)]">
                        {row.bill_type === 'FREIGHT' ? 'Tagihan ekspedisi tanpa PO' : row.purchase_order_number}
                      </p>
                    </td>
                    <td className="px-3 py-3 text-xs text-[var(--text-secondary)]">
                      {row.vendor_name}
                      <span className="mt-0.5 block text-[10px]">{row.outlet_name}</span>
                    </td>
                    <td className="px-3 py-3 text-xs text-[var(--text-secondary)]">{formatDateID(row.bill_date)}</td>
                    <td className="px-3 py-3 text-xs text-[var(--text-secondary)]">{formatDateID(row.due_date)}</td>
                    <td className="px-3 py-3 text-right text-xs font-semibold">
                      {formatRupiah(toNumber(row.total_amount))}
                      {toNumber(row.credited_amount) > 0 && (
                        <span className="mt-0.5 block text-[10px] font-normal text-[var(--text-secondary)]">
                          Dikreditkan {formatRupiah(toNumber(row.credited_amount))}
                        </span>
                      )}
                    </td>
                    <td className="px-3 py-3 text-right text-xs font-semibold text-emerald-700 dark:text-emerald-400">
                      {formatRupiah(toNumber(row.paid_amount))}
                    </td>
                    <td className="px-3 py-3 text-right text-xs font-semibold text-[var(--text-primary)]">
                      {formatRupiah(toNumber(row.remaining_amount))}
                    </td>
                    <td className="px-3 py-3">
                      <Badge tone={billPaymentStatusTone(row.payment_status)}>{billPaymentStatusLabel(row.payment_status)}</Badge>
                    </td>
                    <td className="px-3 py-3">
                      <Badge tone={matchStatusTone(row.match_status)}>{matchStatusLabel(row.match_status)}</Badge>
                      {toNumber(row.quantity_variance) !== 0 && (
                        <span className="mt-1 block text-[10px] font-semibold text-rose-500">
                          Selisih qty {formatQty(row.quantity_variance)}
                        </span>
                      )}
                    </td>
                    <td className="px-3 py-3">
                      <div className="flex flex-wrap items-center justify-end gap-1.5">
                        <Button variant="secondary" onClick={() => setDetail(row)}>
                          Detail
                        </Button>
                        {row.match_status === 'DISCREPANCY' &&
                          row.payment_status !== 'CANCELLED' &&
                          row.payment_status !== 'PAID' && (
                          <PermissionGuard permission="purchasing:bill:create">
                            <Button variant="primary" disabled={rematchMutation.isPending} onClick={() => setRematchTarget(row)}>
                              <RotateCcw className="h-3.5 w-3.5" />
                              Cocokkan Ulang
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
        <BillFormModal
          outletId={activeOutletId}
          initialFreightShipmentId={freightPrefillId}
          onClose={() => {
            setFormOpen(false)
            setFreightPrefillId(null)
            clearFreightPrefillParam()
          }}
          onSaved={(text) => {
            setFormOpen(false)
            setFreightPrefillId(null)
            clearFreightPrefillParam()
            toast.success(text)
            invalidate()
          }}
        />
      )}

      {detail && <BillDetailModal bill={detail} options={options} onClose={() => setDetail(null)} />}

      {rematchTarget && (
        <ConfirmActionModal
          title={`Cocokkan ulang ${rematchTarget.vendor_bill_number}?`}
          description="Sistem akan membandingkan ulang kuantitas dan harga faktur vendor dengan pesanan pembelian serta penerimaan barang yang telah diposting. Status pencocokan dan catatan selisih akan diperbarui."
          confirmLabel="Cocokkan Ulang"
          tone="warning"
          loading={rematchMutation.isPending}
          onCancel={() => setRematchTarget(null)}
          onConfirm={() => rematchMutation.mutate(rematchTarget)}
        />
      )}
    </div>
  )
}

function MatchFlag({ label, matched }: { label: string; matched: boolean }) {
  return (
    <div
      className={`flex items-center gap-1.5 rounded-lg px-2.5 py-1.5 text-xs font-semibold ${
        matched ? 'bg-emerald-500/10 text-emerald-700 dark:text-emerald-300' : 'bg-rose-500/10 text-rose-700 dark:text-rose-300'
      }`}
    >
      {matched ? <CheckCircle2 className="h-3.5 w-3.5" /> : <FileWarning className="h-3.5 w-3.5" />}
      {label}
    </div>
  )
}

function BillDetailModal({
  bill,
  options,
  onClose,
}: {
  bill: VendorBillRow
  options?: PurchasingOptions
  onClose: () => void
}) {
  const queryClient = useQueryClient()
  const toast = usePurchasingToast()
  const detailQuery = useQuery({ queryKey: ['purchasing-bill', bill.id], queryFn: () => purchasingApi.getBill(bill.id) })
  const data = detailQuery.data ?? bill
  const [confirmAction, setConfirmAction] = useState<'rematch' | 'force' | null>(null)
  const [cancelOpen, setCancelOpen] = useState(false)
  const [paymentModalOpen, setPaymentModalOpen] = useState(false)
  const [voidTarget, setVoidTarget] = useState<VendorBillPaymentRow | null>(null)
  const isFreight = (data.bill_type ?? 'GOODS') === 'FREIGHT'
  const items = data.items ?? []
  const shipments = data.shipments ?? []
  const remainingAmount = toNumber(
    data.remaining_amount ??
      Math.max(toNumber(data.total_amount) - toNumber(data.credited_amount) - toNumber(data.paid_amount), 0),
  )

  const paymentsQuery = useQuery({
    queryKey: ['purchasing-bill-payments', bill.id],
    queryFn: () => purchasingApi.listBillPayments(bill.id),
  })
  const payments = paymentsQuery.data ?? []

  const refreshDetail = () => {
    void queryClient.invalidateQueries({ queryKey: ['purchasing-bills'] })
    void queryClient.invalidateQueries({ queryKey: ['purchasing-bill', bill.id] })
    void queryClient.invalidateQueries({ queryKey: ['purchasing-bill-payments', bill.id] })
    void queryClient.invalidateQueries({ queryKey: ['purchasing-audit'] })
    void queryClient.invalidateQueries({ queryKey: ['accounting-journal-entries'] })
    void queryClient.invalidateQueries({ queryKey: ['delivery-shipments'] })
    void queryClient.invalidateQueries({ queryKey: ['delivery-shipment'] })
  }

  const cancelMutation = useMutation({
    mutationFn: (reason: string) => purchasingApi.cancelBill(bill.id, reason),
    onSuccess: () => {
      toast.success(`Faktur ${data.vendor_bill_number} berhasil dibatalkan dan jurnal pembalik telah dicatat.`)
      setCancelOpen(false)
      refreshDetail()
    },
    onError: (err) => toast.error(extractErrorMessage(err, 'Gagal membatalkan faktur pemasok')),
  })

  const rematchMutation = useMutation({
    mutationFn: () => purchasingApi.rematchBill(bill.id),
    onSuccess: () => {
      toast.success(`Faktur ${data.vendor_bill_number} berhasil dicocokkan ulang.`)
      setConfirmAction(null)
      refreshDetail()
    },
    onError: (err) => toast.error(extractErrorMessage(err, 'Gagal mencocokkan ulang faktur')),
  })

  const forceMutation = useMutation({
    mutationFn: (notes: string) => purchasingApi.forceApproveBill(bill.id, notes),
    onSuccess: () => {
      toast.success(`Selisih faktur ${data.vendor_bill_number} disetujui dengan catatan.`)
      setConfirmAction(null)
      refreshDetail()
      onClose()
    },
    onError: (err) => toast.error(extractErrorMessage(err, 'Gagal menyetujui selisih faktur')),
  })

  const voidMutation = useMutation({
    mutationFn: ({ paymentId, reason }: { paymentId: string; reason: string }) =>
      purchasingApi.voidBillPayment(bill.id, paymentId, reason),
    onSuccess: (payment) => {
      toast.success(`Pembayaran ${payment.payment_number} berhasil dibatalkan dan jurnal pembalik telah dicatat.`)
      setVoidTarget(null)
      refreshDetail()
    },
    onError: (err) => toast.error(extractErrorMessage(err, 'Gagal membatalkan pembayaran faktur')),
  })

  const totalPO = items.reduce((sum, item) => sum + toNumber(item.purchase_order_value), 0)
  const totalGRN = items.reduce((sum, item) => sum + toNumber(item.received_value), 0)
  const totalVariance = items.reduce((sum, item) => sum + toNumber(item.value_variance), 0)
  const canRecordPayment = remainingAmount > 0 && data.payment_status !== 'CANCELLED'
  const canCancelBill =
    data.payment_status !== 'CANCELLED' &&
    toNumber(data.paid_amount) <= 0 &&
    toNumber(data.credited_amount) <= 0

  return (
    <Modal
      title={data.vendor_bill_number}
      badge={
        <div className="flex flex-wrap items-center gap-1.5">
          <Badge tone={billTypeTone(data.bill_type)}>{billTypeLabel(data.bill_type)}</Badge>
          {!isFreight && <Badge tone={matchStatusTone(data.match_status)}>{matchStatusLabel(data.match_status)}</Badge>}
          <Badge tone={billPaymentStatusTone(data.payment_status)}>{billPaymentStatusLabel(data.payment_status)}</Badge>
        </div>
      }
      description={`Faktur vendor ${data.vendor_invoice_number} · ${isFreight ? 'Faktur Ekspedisi' : `PO ${data.purchase_order_number}`} · ${data.vendor_name}`}
      onClose={onClose}
      width="max-w-5xl"
      footer={
        <>
          <LineageLinkButton documentType="VENDOR_BILL" documentId={data.id} />
          <DocumentActionMenu
            docType={isFreight ? 'VENDOR_BILL_FREIGHT' : 'VENDOR_BILL_GOODS'}
            sourceRef={data.id}
            documentNumber={data.vendor_bill_number}
          />
          <Button variant="secondary" onClick={onClose}>
            Tutup
          </Button>
          <PermissionGuard permission="purchasing:bill_payment:create">
            <Button
              variant="primary"
              disabled={!canRecordPayment || detailQuery.isLoading}
              onClick={() => setPaymentModalOpen(true)}
            >
              <Wallet className="h-4 w-4" />
              Catat Pembayaran
            </Button>
          </PermissionGuard>
          {!isFreight &&
            data.match_status === 'DISCREPANCY' &&
            data.payment_status !== 'CANCELLED' &&
            data.payment_status !== 'PAID' && (
            <PermissionGuard permission="purchasing:bill:create">
              <Button variant="secondary" disabled={rematchMutation.isPending} onClick={() => setConfirmAction('rematch')}>
                <RotateCcw className="h-4 w-4" />
                Cocokkan Ulang
              </Button>
            </PermissionGuard>
          )}
          {!isFreight &&
            data.match_status === 'DISCREPANCY' &&
            data.payment_status !== 'CANCELLED' &&
            data.payment_status !== 'PAID' && (
            <PermissionGuard permission="purchasing:bill:force_approve">
              <Button variant="primary" onClick={() => setConfirmAction('force')}>
                <ShieldCheck className="h-4 w-4" />
                Setujui Selisih
              </Button>
            </PermissionGuard>
          )}
          {canCancelBill && data.payment_status !== 'CANCELLED' && (
            <PermissionGuard permission="purchasing:bill:create">
              <Button variant="ghost" onClick={() => setCancelOpen(true)}>
                <Ban className="h-4 w-4" />
                Batalkan Faktur
              </Button>
            </PermissionGuard>
          )}
        </>
      }
    >
      <div className="space-y-4">
        <MetaList>
          <MetaItem label="Jenis Faktur" value={billTypeLabel(data.bill_type)} />
          <MetaItem label="Pemasok" value={data.vendor_name} />
          <MetaItem label="PT Pembayar" value={data.company_name} />
          <MetaItem label="Cabang Tujuan" value={data.outlet_name} />
          <MetaItem label="Tanggal Faktur" value={formatDateID(data.bill_date)} />
          <MetaItem label="Jatuh Tempo" value={formatDateID(data.due_date)} />
          {isFreight ? (
            <MetaItem label="Pengiriman Ditagihkan" value={`${shipments.length} surat jalan`} />
          ) : (
            <MetaItem label="Penerimaan Acuan" value={data.goods_receipt_number ?? 'Belum ada GRN terposting'} />
          )}
          <MetaItem label="Dibuat Oleh" value={data.created_by_name ?? '-'} />
          {!isFreight && (
            <MetaItem label="Diverifikasi Oleh" value={data.verified_by_name ?? 'Belum diverifikasi'} />
          )}
          <MetaItem label="Sudah Dibayar" value={formatRupiah(toNumber(data.paid_amount))} />
          <MetaItem label="Sisa Tagihan" value={formatRupiah(remainingAmount)} />
        </MetaList>

        {!isFreight && (
          <div className="grid gap-2 sm:grid-cols-3">
            <MatchFlag label={data.is_quantity_matched ? 'Kuantitas Sesuai' : 'Kuantitas Selisih'} matched={data.is_quantity_matched} />
            <MatchFlag label={data.is_price_matched ? 'Harga Sesuai' : 'Harga Selisih'} matched={data.is_price_matched} />
            <MatchFlag label={data.is_tax_matched ? 'Pajak Sesuai' : 'Pajak Selisih'} matched={data.is_tax_matched} />
          </div>
        )}

        {data.discrepancy_notes && (
          <p className="rounded-lg bg-amber-500/10 px-3 py-2 text-xs leading-relaxed text-amber-800 dark:text-amber-300">
            <span className="font-bold">Catatan selisih:</span> {data.discrepancy_notes}
            {data.verified_by_name && (
              <span className="mt-1 block text-[11px]">
                Disetujui oleh {data.verified_by_name} pada {formatDateTime(data.verified_at)}
              </span>
            )}
          </p>
        )}

        {detailQuery.isLoading ? (
          <LoadingBlock label={isFreight ? 'Memuat rincian pengiriman ekspedisi...' : 'Memuat perbandingan PO, GRN, dan faktur...'} />
        ) : isFreight ? (
          <FreightBillShipments bill={data} shipments={shipments} />
        ) : (
          <div className="overflow-x-auto rounded-xl border border-[var(--border-card)]">
            <table className="w-full min-w-[720px] text-left text-sm">
              <thead>
                <tr className="border-b border-[var(--border-card)] bg-[var(--bg-muted)]/60 text-[10px] font-bold uppercase tracking-wider text-[var(--text-secondary)]">
                  <th className="px-3 py-2.5">Item</th>
                  <th className="px-3 py-2.5 text-right">Qty</th>
                  <th className="px-3 py-2.5 text-right">Harga Satuan (Bruto)</th>
                  <th className="px-3 py-2.5 text-right">Diskon</th>
                  <th className="px-3 py-2.5 text-right">Subtotal (DPP)</th>
                  <th className="px-3 py-2.5 text-right">Pajak</th>
                  <th className="px-3 py-2.5 text-right">Total Baris</th>
                  <th className="px-3 py-2.5 text-right">Nilai PO (Neto)</th>
                  <th className="px-3 py-2.5 text-right">Nilai GRN</th>
                  <th className="px-3 py-2.5 text-right">Selisih</th>
                </tr>
              </thead>
              <tbody>
                {items.map((item) => (
                  <tr key={`${item.item_type}-${item.item_code}`} className="border-b border-[var(--border-card)] last:border-b-0">
                    <td className="px-3 py-2.5">
                      <p className="text-xs font-semibold text-[var(--text-primary)]">{item.item_name}</p>
                      <p className="font-mono text-[10px] text-[var(--text-secondary)]">
                        {item.item_code} · {item.unit_name}
                      </p>
                    </td>
                    <td className="px-3 py-2.5 text-right text-xs">
                      {formatQty(item.quantity_billed)} {item.unit_name}
                      <span className="mt-0.5 block text-[10px] text-[var(--text-secondary)]">
                        PO {formatQty(item.quantity_ordered)} · GRN {formatQty(item.quantity_accepted)}
                      </span>
                    </td>
                    <td className="px-3 py-2.5 text-right text-xs">{formatRupiah(toNumber(item.gross_unit_price ?? item.unit_price))}</td>
                    <td className="px-3 py-2.5 text-right text-xs">
                      {toNumber(item.discount_amount) > 0 ? (
                        <>
                          <span>{formatRupiah(toNumber(item.discount_amount))}</span>
                          {toNumber(item.discount_percent) > 0 && (
                            <span className="mt-0.5 block text-[10px] text-[var(--text-secondary)]">({toNumber(item.discount_percent)}%)</span>
                          )}
                        </>
                      ) : (
                        <span className="text-[var(--text-secondary)]">-</span>
                      )}
                    </td>
                    <td className="px-3 py-2.5 text-right text-xs font-semibold">
                      {formatRupiah(toNumber(item.line_subtotal ?? item.billed_value))}
                    </td>
                    <td className="px-3 py-2.5 text-right text-xs">
                      {formatRupiah(toNumber(item.tax_amount))}
                      {toNumber(item.tax_rate) > 0 && (
                        <span className="mt-0.5 block text-[10px] text-[var(--text-secondary)]">({toNumber(item.tax_rate)}%)</span>
                      )}
                    </td>
                    <td className="px-3 py-2.5 text-right text-xs font-semibold">
                      {formatRupiah(toNumber(item.line_total ?? toNumber(item.line_subtotal ?? item.billed_value) + toNumber(item.tax_amount)))}
                    </td>
                    <td className="px-3 py-2.5 text-right text-xs">{formatRupiah(toNumber(item.purchase_order_value))}</td>
                    <td className="px-3 py-2.5 text-right text-xs">{formatRupiah(toNumber(item.received_value))}</td>
                    <td
                      className={`px-3 py-2.5 text-right text-xs font-semibold ${
                        toNumber(item.value_variance) === 0 ? 'text-emerald-600 dark:text-emerald-400' : 'text-rose-600 dark:text-rose-400'
                      }`}
                    >
                      {toNumber(item.value_variance) > 0 ? '+' : ''}
                      {formatRupiah(toNumber(item.value_variance))}
                    </td>
                  </tr>
                ))}
                {items.length === 0 && (
                  <tr>
                    <td colSpan={10} className="px-3 py-6 text-center text-xs text-[var(--text-secondary)]">
                      Belum ada item yang dapat dibandingkan.
                    </td>
                  </tr>
                )}
              </tbody>
              {items.length > 0 && (
                <tfoot className="text-xs">
                  <tr className="border-t border-[var(--border-card)]">
                    <td colSpan={9} className="px-3 py-1.5 text-right text-[var(--text-secondary)]">
                      Total Nilai PO (Neto) / Nilai GRN / Selisih
                    </td>
                    <td className="px-3 py-1.5 text-right font-semibold text-[var(--text-primary)]">
                      {formatRupiah(totalPO)} / {formatRupiah(totalGRN)} /{' '}
                      <span className={totalVariance === 0 ? 'text-emerald-600 dark:text-emerald-400' : 'text-rose-600 dark:text-rose-400'}>
                        {totalVariance > 0 ? '+' : ''}
                        {formatRupiah(totalVariance)}
                      </span>
                    </td>
                  </tr>
                  <tr>
                    <td colSpan={9} className="px-3 py-1.5 text-right text-[var(--text-secondary)]">
                      Total Bruto
                    </td>
                    <td className="px-3 py-1.5 text-right font-semibold text-[var(--text-primary)]">
                      {formatRupiah(
                        toNumber(data.gross_amount) ||
                          items.reduce((sum, item) => sum + toNumber(item.gross_unit_price) * toNumber(item.quantity_billed), 0),
                      )}
                    </td>
                  </tr>
                  <tr>
                    <td colSpan={9} className="px-3 py-1.5 text-right text-[var(--text-secondary)]">
                      Total Diskon
                    </td>
                    <td className="px-3 py-1.5 text-right font-semibold text-[var(--text-primary)]">
                      {formatRupiah(toNumber(data.discount_amount))}
                    </td>
                  </tr>
                  <tr>
                    <td colSpan={9} className="px-3 py-1.5 text-right text-[var(--text-secondary)]">
                      Subtotal / DPP
                    </td>
                    <td className="px-3 py-1.5 text-right font-semibold text-[var(--text-primary)]">
                      {formatRupiah(toNumber(data.subtotal_amount))}
                    </td>
                  </tr>
                  <tr>
                    <td colSpan={9} className="px-3 py-1.5 text-right text-[var(--text-secondary)]">
                      Total PPN
                    </td>
                    <td className="px-3 py-1.5 text-right font-semibold text-[var(--text-primary)]">
                      {formatRupiah(toNumber(data.tax_amount))}
                    </td>
                  </tr>
                  <tr>
                    <td colSpan={9} className="px-3 py-1.5 text-right text-[var(--text-secondary)]">
                      Ongkos Kirim
                    </td>
                    <td className="px-3 py-1.5 text-right font-semibold text-[var(--text-primary)]">
                      {formatRupiah(toNumber(data.shipping_fee_amount))}
                    </td>
                  </tr>
                  <tr className="border-t border-[var(--border-card)] bg-[var(--bg-muted)]/40">
                    <td colSpan={9} className="px-3 py-2.5 text-right text-sm font-bold text-[var(--text-primary)]">
                      Total Tagihan
                    </td>
                    <td className="px-3 py-2.5 text-right text-sm font-bold text-[var(--text-primary)]">
                      {formatRupiah(toNumber(data.total_amount))}
                    </td>
                  </tr>
                </tfoot>
              )}
            </table>
          </div>
        )}

        {toNumber(data.credited_amount) > 0 && (
          <p className="text-xs text-[var(--text-secondary)]">
            <span className="font-semibold text-[var(--text-primary)]">Nilai dikreditkan oleh nota debit:</span>{' '}
            {formatRupiah(toNumber(data.credited_amount))}
          </p>
        )}

        <section aria-label="Riwayat Pembayaran Faktur" className="rounded-xl border border-[var(--border-card)]">
          <header className="flex flex-wrap items-center justify-between gap-2 border-b border-[var(--border-card)] px-4 py-3">
            <div>
              <h3 className="text-xs font-bold text-[var(--text-primary)]">Riwayat Pembayaran</h3>
              <p className="mt-0.5 text-[10px] text-[var(--text-secondary)]">
                Pembayaran parsial maupun penuh yang telah dicatat beserta status pembatalannya.
              </p>
            </div>
            <div className="flex flex-wrap items-center gap-2 text-[11px] text-[var(--text-secondary)]">
              <span>Dibayar: <strong className="text-[var(--text-primary)]">{formatRupiah(toNumber(data.paid_amount))}</strong></span>
              <span>·</span>
              <span>Sisa: <strong className="text-[var(--text-primary)]">{formatRupiah(remainingAmount)}</strong></span>
            </div>
          </header>

          <div className="p-4">
            {paymentsQuery.isLoading ? (
              <LoadingBlock label="Memuat riwayat pembayaran..." />
            ) : paymentsQuery.isError ? (
              <Alert tone="error">{extractErrorMessage(paymentsQuery.error, 'Gagal memuat riwayat pembayaran faktur')}</Alert>
            ) : payments.length === 0 ? (
              <div className="rounded-lg border border-dashed border-[var(--border-card)] px-4 py-5 text-center">
                <p className="text-xs font-semibold text-[var(--text-primary)]">Belum ada pembayaran tercatat</p>
                <p className="mt-1 text-[11px] text-[var(--text-secondary)]">
                  Gunakan tombol Catat Pembayaran untuk mencatat pelunasan atau pembayaran sebagian.
                </p>
              </div>
            ) : (
              <div className="overflow-x-auto rounded-lg border border-[var(--border-card)]">
                <table className="w-full min-w-[760px] text-left text-xs">
                  <thead>
                    <tr className="border-b border-[var(--border-card)] bg-[var(--bg-muted)]/60 text-[10px] font-bold uppercase tracking-wider text-[var(--text-secondary)]">
                      <th className="px-3 py-2">Nomor Pembayaran</th>
                      <th className="px-3 py-2">Tanggal Bayar</th>
                      <th className="px-3 py-2">Metode</th>
                      <th className="px-3 py-2">Bank / Gateway</th>
                      <th className="px-3 py-2 text-right">Nominal</th>
                      <th className="px-3 py-2">Nomor Referensi</th>
                      <th className="px-3 py-2">Status</th>
                      <th className="px-3 py-2 text-right">Aksi</th>
                    </tr>
                  </thead>
                  <tbody>
                    {payments.map((payment) => (
                      <tr key={payment.id} className="border-b border-[var(--border-card)] last:border-b-0">
                        <td className="px-3 py-2.5 font-mono text-[11px] font-semibold text-[var(--text-primary)]">
                          {payment.payment_number}
                        </td>
                        <td className="px-3 py-2.5 text-[var(--text-secondary)]">{formatDateID(payment.payment_date)}</td>
                        <td className="px-3 py-2.5 text-[var(--text-primary)]">{payment.payment_method_name || '-'}</td>
                        <td className="px-3 py-2.5 text-[var(--text-secondary)]">
                          {[payment.bank_name, payment.payment_gateway_name].filter(Boolean).join(' · ') || '-'}
                        </td>
                        <td className="px-3 py-2.5 text-right font-semibold tabular-nums text-[var(--text-primary)]">
                          {formatRupiah(toNumber(payment.amount))}
                        </td>
                        <td className="px-3 py-2.5 text-[var(--text-secondary)]">{payment.reference_number || '-'}</td>
                        <td className="px-3 py-2.5">
                          <Badge tone={paymentRecordStatusTone(payment.status)}>{paymentRecordStatusLabel(payment.status)}</Badge>
                          {payment.status === 'VOIDED' && payment.voided_at && (
                            <span className="mt-1 block text-[10px] text-[var(--text-secondary)]">
                              {formatDateTimeID(payment.voided_at)}
                            </span>
                          )}
                          {payment.status === 'VOIDED' && payment.void_reason && (
                            <span className="mt-0.5 block text-[10px] text-[var(--text-secondary)]">{payment.void_reason}</span>
                          )}
                        </td>
                        <td className="px-3 py-2.5 text-right">
                          <div className="flex flex-wrap items-center justify-end gap-1.5">
                            <DocumentActionMenu
                              docType="VENDOR_BILL_PAYMENT"
                              sourceRef={payment.id}
                              documentNumber={payment.payment_number}
                              variant="ghost"
                            />
                            {payment.status === 'POSTED' ? (
                              <PermissionGuard permission="purchasing:bill_payment:void">
                                <Button
                                  variant="secondary"
                                  disabled={voidMutation.isPending}
                                  onClick={() => setVoidTarget(payment)}
                                >
                                  <Ban className="h-3.5 w-3.5" />
                                  Batalkan (Void)
                                </Button>
                              </PermissionGuard>
                            ) : null}
                          </div>
                        </td>
                      </tr>
                    ))}
                  </tbody>
                </table>
              </div>
            )}
          </div>
        </section>

        <PermissionGuard permission="accounting:journal:read">
          <JournalEntriesPanel documentType="VENDOR_BILL" documentId={data.id} />
        </PermissionGuard>
      </div>

      {paymentModalOpen && (
        <BillPaymentModal
          bill={data}
          remainingAmount={remainingAmount}
          options={options}
          onClose={() => setPaymentModalOpen(false)}
          onSaved={(payment) => {
            setPaymentModalOpen(false)
            const remainingAfter = Math.max(remainingAmount - toNumber(payment.amount), 0)
            const nextStatus = remainingAfter <= 0 ? 'PAID' : 'PARTIALLY_PAID'
            toast.success(
              `Pembayaran ${payment.payment_number} berhasil dicatat. Status faktur kini ${billPaymentStatusLabel(nextStatus)}.`,
            )
            refreshDetail()
          }}
        />
      )}

      {voidTarget && (
        <ConfirmActionModal
          title={`Batalkan pembayaran ${voidTarget.payment_number}?`}
          description={`Pembayaran sebesar ${formatRupiah(toNumber(voidTarget.amount))} akan dibatalkan, sisa tagihan faktur dipulihkan, dan jurnal pembalik otomatis dicatat. Tindakan ini tidak dapat dibatalkan.`}
          confirmLabel="Batalkan (Void)"
          tone="danger"
          withReason
          reasonRequired
          reasonLabel="Alasan Pembatalan"
          reasonPlaceholder="Contoh: transfer ganda atau dana dikembalikan oleh bank."
          loading={voidMutation.isPending}
          onCancel={() => setVoidTarget(null)}
          onConfirm={(reason) => voidMutation.mutate({ paymentId: voidTarget.id, reason })}
        />
      )}

      {cancelOpen && (
        <ConfirmActionModal
          title={`Batalkan faktur ${data.vendor_bill_number}?`}
          description="Faktur akan dibatalkan, jurnal pencatatan dibalik secara otomatis, dan klaim pengiriman dilepas sehingga dapat ditagihkan ulang. Alasan pembatalan wajib diisi dan tercatat pada jejak audit."
          confirmLabel="Batalkan Faktur"
          tone="danger"
          withReason
          reasonRequired
          reasonLabel="Alasan Pembatalan Faktur"
          reasonPlaceholder="Contoh: faktur ekspedisi salah nominal dan akan diterbitkan ulang."
          loading={cancelMutation.isPending}
          onCancel={() => setCancelOpen(false)}
          onConfirm={(reason) => cancelMutation.mutate(reason)}
        />
      )}

      {confirmAction === 'rematch' && (
        <ConfirmActionModal
          title={`Cocokkan ulang ${data.vendor_bill_number}?`}
          description="Sistem akan membandingkan ulang kuantitas dan harga faktur vendor dengan pesanan pembelian serta penerimaan barang yang telah diposting. Status pencocokan dan catatan selisih akan diperbarui."
          confirmLabel="Cocokkan Ulang"
          tone="warning"
          loading={rematchMutation.isPending}
          onCancel={() => setConfirmAction(null)}
          onConfirm={() => rematchMutation.mutate()}
        />
      )}

      {confirmAction === 'force' && (
        <ConfirmActionModal
          title={`Setujui selisih ${data.vendor_bill_number}?`}
          description="Persetujuan paksa membuat faktur dapat dibayar meskipun kuantitas, harga, atau pajak tidak sepenuhnya cocok. Catatan alasan wajib diisi dan tersimpan pada jejak audit."
          confirmLabel="Setujui Selisih"
          tone="warning"
          withReason
          reasonRequired
          reasonLabel="Catatan Selisih"
          reasonPlaceholder="Contoh: selisih harga disetujui karena penyesuaian kurs vendor dan telah dikonfirmasi manajer keuangan."
          loading={forceMutation.isPending}
          onCancel={() => setConfirmAction(null)}
          onConfirm={(reason) => forceMutation.mutate(reason)}
        />
      )}
    </Modal>
  )
}

function FreightBillShipments({
  bill,
  shipments,
}: {
  bill: VendorBillRow
  shipments: VendorBillShipmentRow[]
}) {
  const totalAccrued = shipments.reduce((sum, row) => sum + toNumber(row.accrued_amount), 0)
  const totalBilled = shipments.reduce((sum, row) => sum + toNumber(row.billed_amount), 0)
  const totalVariance = shipments.reduce((sum, row) => sum + toNumber(row.variance_amount), 0)
  return (
    <div className="space-y-4">
      <div className="overflow-x-auto rounded-xl border border-[var(--border-card)]">
        <table className="w-full min-w-[820px] text-left text-sm">
          <thead>
            <tr className="border-b border-[var(--border-card)] bg-[var(--bg-muted)]/60 text-[10px] font-bold uppercase tracking-wider text-[var(--text-secondary)]">
              <th className="px-3 py-2.5">Surat Jalan</th>
              <th className="px-3 py-2.5">Referensi</th>
              <th className="px-3 py-2.5">Kurir</th>
              <th className="px-3 py-2.5">Rute</th>
              <th className="px-3 py-2.5 text-right">Akrual 2110</th>
              <th className="px-3 py-2.5 text-right">Nilai Ditagih</th>
              <th className="px-3 py-2.5 text-right">Selisih</th>
            </tr>
          </thead>
          <tbody>
            {shipments.map((row) => {
              const variance = toNumber(row.variance_amount)
              return (
                <tr key={row.id} className="border-b border-[var(--border-card)] last:border-b-0">
                  <td className="px-3 py-2.5 font-mono text-xs font-semibold text-[var(--text-primary)]">{row.shipment_number}</td>
                  <td className="px-3 py-2.5 text-xs text-[var(--text-secondary)]">
                    <span className="block font-mono text-[11px] text-[var(--text-primary)]">{row.reference_number}</span>
                    <span className="mt-0.5 block">{labelOf(REFERENCE_TYPE_LABELS, row.reference_type)}</span>
                  </td>
                  <td className="px-3 py-2.5 text-xs text-[var(--text-secondary)]">
                    {row.courier_name}
                    <span className="mt-0.5 block text-[10px]">{labelOf(COURIER_TYPE_LABELS, row.courier_type)}</span>
                  </td>
                  <td className="px-3 py-2.5 text-xs text-[var(--text-secondary)]">
                    {row.source_outlet_name ?? '-'}
                    <span className="block text-[10px]">→ {row.target_outlet_name ?? '-'}</span>
                  </td>
                  <td className="px-3 py-2.5 text-right text-xs font-semibold tabular-nums">{formatRupiah(toNumber(row.accrued_amount))}</td>
                  <td className="px-3 py-2.5 text-right text-xs font-semibold tabular-nums">{formatRupiah(toNumber(row.billed_amount))}</td>
                  <td className={`px-3 py-2.5 text-right text-xs font-semibold tabular-nums ${variance === 0 ? 'text-emerald-600 dark:text-emerald-400' : 'text-rose-600 dark:text-rose-400'}`}>
                    {variance > 0 ? '+' : ''}
                    {formatRupiah(variance)}
                  </td>
                </tr>
              )
            })}
            {shipments.length === 0 && (
              <tr>
                <td colSpan={7} className="px-3 py-6 text-center text-xs text-[var(--text-secondary)]">
                  Belum ada surat jalan yang tertaut pada faktur ekspedisi ini.
                </td>
              </tr>
            )}
          </tbody>
          {shipments.length > 0 && (
            <tfoot className="text-xs">
              <tr className="border-t border-[var(--border-card)] bg-[var(--bg-muted)]/40 font-semibold">
                <td colSpan={4} className="px-3 py-2 text-right text-[var(--text-secondary)]">Total Pengiriman</td>
                <td className="px-3 py-2 text-right tabular-nums text-[var(--text-primary)]">{formatRupiah(totalAccrued)}</td>
                <td className="px-3 py-2 text-right tabular-nums text-[var(--text-primary)]">{formatRupiah(totalBilled)}</td>
                <td className={`px-3 py-2 text-right tabular-nums ${totalVariance === 0 ? 'text-emerald-600 dark:text-emerald-400' : 'text-rose-600 dark:text-rose-400'}`}>
                  {totalVariance > 0 ? '+' : ''}
                  {formatRupiah(totalVariance)}
                </td>
              </tr>
            </tfoot>
          )}
        </table>
      </div>

      <div className="overflow-x-auto rounded-xl border border-[var(--border-card)]">
        <table className="w-full min-w-[520px] text-left text-sm">
          <tbody>
            <tr className="border-b border-[var(--border-card)]">
              <td className="px-3 py-2 text-xs text-[var(--text-secondary)]">Subtotal Faktur Ekspedisi</td>
              <td className="px-3 py-2 text-right text-xs font-semibold tabular-nums text-[var(--text-primary)]">{formatRupiah(toNumber(bill.subtotal_amount))}</td>
            </tr>
            <tr className="border-b border-[var(--border-card)]">
              <td className="px-3 py-2 text-xs text-[var(--text-secondary)]">PPN Masukan</td>
              <td className="px-3 py-2 text-right text-xs font-semibold tabular-nums text-[var(--text-primary)]">{formatRupiah(toNumber(bill.tax_amount))}</td>
            </tr>
            <tr className="border-b border-[var(--border-card)]">
              <td className="px-3 py-2 text-xs text-[var(--text-secondary)]">Nilai Akrual Ongkos Kirim (2110)</td>
              <td className="px-3 py-2 text-right text-xs font-semibold tabular-nums text-[var(--text-primary)]">{formatRupiah(totalAccrued)}</td>
            </tr>
            <tr className="bg-[var(--bg-muted)]/40">
              <td className="px-3 py-2.5 text-sm font-bold text-[var(--text-primary)]">Total Faktur</td>
              <td className="px-3 py-2.5 text-right text-sm font-bold tabular-nums text-[var(--text-primary)]">{formatRupiah(toNumber(bill.total_amount))}</td>
            </tr>
          </tbody>
        </table>
      </div>
    </div>
  )
}

function BillPaymentModal({
  bill,
  remainingAmount,
  options,
  onClose,
  onSaved,
}: {
  bill: VendorBillRow
  remainingAmount: number
  options?: PurchasingOptions
  onClose: () => void
  onSaved: (payment: VendorBillPaymentRow) => void
}) {
  const [paymentDate, setPaymentDate] = useState(() => todayISO())
  const [amount, setAmount] = useState(() => String(remainingAmount))
  const [paymentMethodId, setPaymentMethodId] = useState('')
  const [bankId, setBankId] = useState('')
  const [gatewayId, setGatewayId] = useState('')
  const [referenceNumber, setReferenceNumber] = useState('')
  const [notes, setNotes] = useState('')
  const [error, setError] = useState<string | null>(null)

  const paymentMethods = options?.payment_methods ?? []
  const banks = options?.banks ?? []
  const gateways = options?.payment_gateways ?? []

  const saveMutation = useMutation({
    mutationFn: () =>
      purchasingApi.createBillPayment(bill.id, {
        payment_date: paymentDate,
        amount: Number(amount),
        payment_method_id: paymentMethodId ? Number(paymentMethodId) : null,
        bank_id: bankId ? Number(bankId) : null,
        payment_gateway_id: gatewayId ? Number(gatewayId) : null,
        reference_number: referenceNumber.trim() || null,
        notes: notes.trim() || null,
      }),
    onSuccess: (payment) => onSaved(payment),
    onError: (err) => setError(extractErrorMessage(err, 'Gagal mencatat pembayaran faktur pemasok')),
  })

  const submit = () => {
    setError(null)
    const numericAmount = Number(amount)
    if (!paymentDate) return setError('Tanggal bayar wajib diisi.')
    if (!Number.isFinite(numericAmount) || numericAmount <= 0) return setError('Nominal pembayaran harus lebih besar dari nol.')
    if (numericAmount > remainingAmount + 0.0001) {
      return setError(`Nominal pembayaran tidak boleh melebihi sisa tagihan (${formatRupiah(remainingAmount)}).`)
    }
    if (!paymentMethodId) return setError('Metode pembayaran wajib dipilih.')
    saveMutation.mutate()
  }

  return (
    <Modal
      title="Catat Pembayaran Faktur"
      description={`${bill.vendor_bill_number} · ${bill.vendor_name} · Sisa tagihan ${formatRupiah(remainingAmount)}`}
      onClose={onClose}
      width="max-w-2xl"
      footer={
        <>
          <Button variant="secondary" onClick={onClose} disabled={saveMutation.isPending}>
            Batal
          </Button>
          <Button variant="primary" disabled={saveMutation.isPending} onClick={submit}>
            {saveMutation.isPending ? 'Menyimpan...' : 'Simpan Pembayaran'}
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

        <div className="grid gap-3 md:grid-cols-2">
          <Field label="Tanggal Bayar" required>
            <TextInput
              type="date"
              value={paymentDate}
              onChange={(event) => setPaymentDate(event.target.value)}
              aria-label="Tanggal bayar faktur"
            />
          </Field>
          <Field label="Nominal Pembayaran" required>
            <TextInput
              type="number"
              min="0.0001"
              max={remainingAmount}
              step="any"
              value={amount}
              onChange={(event) => setAmount(event.target.value)}
              aria-label="Nominal pembayaran faktur"
            />
          </Field>
          <Field label="Metode Pembayaran" required>
            <SelectInput
              aria-label="Metode pembayaran faktur"
              value={paymentMethodId}
              onChange={(event) => setPaymentMethodId(event.target.value)}
            >
              <option value="">Pilih metode pembayaran</option>
              {paymentMethods.map((method) => (
                <option key={method.id} value={method.id}>
                  {method.name}
                </option>
              ))}
            </SelectInput>
          </Field>
          <Field label="Bank (Opsional)">
            <SelectInput
              aria-label="Bank pembayaran faktur"
              value={bankId}
              onChange={(event) => setBankId(event.target.value)}
            >
              <option value="">Tanpa bank</option>
              {banks.map((bank) => (
                <option key={bank.id} value={bank.id}>
                  {bank.name}
                </option>
              ))}
            </SelectInput>
          </Field>
          <Field label="Gateway / EDC (Opsional)">
            <SelectInput
              aria-label="Gateway pembayaran faktur"
              value={gatewayId}
              onChange={(event) => setGatewayId(event.target.value)}
            >
              <option value="">Tanpa gateway</option>
              {gateways.map((gateway) => (
                <option key={gateway.id} value={gateway.id}>
                  {gateway.name}
                </option>
              ))}
            </SelectInput>
          </Field>
          <Field label="Nomor Referensi">
            <TextInput
              value={referenceNumber}
              onChange={(event) => setReferenceNumber(event.target.value)}
              placeholder="Nomor transfer / cek / giro"
              aria-label="Nomor referensi pembayaran faktur"
            />
          </Field>
        </div>

        <Field label="Catatan">
          <TextInput
            value={notes}
            onChange={(event) => setNotes(event.target.value)}
            placeholder="Catatan tambahan pembayaran (opsional)"
            aria-label="Catatan pembayaran faktur"
          />
        </Field>

        <p className="text-[11px] leading-relaxed text-[var(--text-secondary)]">
          Jurnal pembayaran (Utang Usaha lawan Kas/Bank) akan dicatat otomatis dan seimbang. Status faktur berubah menjadi
          Dibayar Sebagian atau Lunas sesuai nominal yang dibayarkan.
        </p>
      </div>
    </Modal>
  )
}

function shipmentToFreightOption(shipment: ShipmentRow): DocumentSelectOption<ShipmentRow> {
  const route = `${shipment.source_outlet_name ?? shipment.external_party_name ?? shipment.origin_city ?? 'Gudang'} → ${
    shipment.target_outlet_name ?? shipment.external_party_name ?? shipment.destination_city ?? '-'
  }`
  return {
    id: shipment.id,
    documentNumber: shipment.shipment_number,
    documentTypeLabel: 'Surat Jalan',
    documentTypeTone: 'info',
    statusLabel: shipmentStatusLabel(shipment.status),
    statusTone: shipment.status === 'DELIVERED' ? 'success' : shipment.status === 'CANCELLED' ? 'danger' : 'info',
    partyOrRoute: `${shipment.courier_name} · ${route}`,
    documentDate: shipment.created_at,
    totalAmount: shipment.total_shipping_cost,
    subtitleNote: `${shipment.reference_number} · Ongkos pembeli ${formatRupiah(toNumber(shipment.total_shipping_cost))}`,
    raw: shipment,
  }
}

function BillFormModal({
  outletId,
  initialFreightShipmentId,
  onClose,
  onSaved,
}: {
  outletId: number | null
  initialFreightShipmentId?: string | null
  onClose: () => void
  onSaved: (message: string) => void
}) {
  const [billType, setBillType] = useState<'GOODS' | 'FREIGHT'>(initialFreightShipmentId ? 'FREIGHT' : 'GOODS')
  const [orderId, setOrderId] = useState('')
  const [selectedOption, setSelectedOption] = useState<DocumentSelectOption<BillingOrderOption> | null>(null)
  const [freightVendorId, setFreightVendorId] = useState<number | ''>('')
  const [selectedShipments, setSelectedShipments] = useState<ShipmentRow[]>([])
  const [shipmentPickerValue, setShipmentPickerValue] = useState<DocumentSelectOption<ShipmentRow> | null>(null)
  const [freightPrefillLoading, setFreightPrefillLoading] = useState(false)
  const [invoiceNumber, setInvoiceNumber] = useState('')
  const [billDate, setBillDate] = useState(() => new Date().toISOString().slice(0, 10))
  const [dueDate, setDueDate] = useState(() => {
    const date = new Date()
    date.setDate(date.getDate() + 30)
    return date.toISOString().slice(0, 10)
  })
  const [subtotal, setSubtotal] = useState('0')
  const [tax, setTax] = useState('0')
  const [shipping, setShipping] = useState('0')
  const [error, setError] = useState<string | null>(null)

  const selected: BillingOrderOption | undefined = selectedOption?.raw
  const isFreight = billType === 'FREIGHT'

  useEffect(() => {
    if (!initialFreightShipmentId) return
    let active = true
    setBillType('FREIGHT')
    setFreightPrefillLoading(true)
    deliveryApi
      .getShipment(initialFreightShipmentId)
      .then((shipment) => {
        if (!active || !shipment) return
        setSelectedShipments((current) =>
          current.some((item) => item.id === shipment.id) ? current : [shipment, ...current],
        )
        if (shipment.vendor_id) setFreightVendorId(shipment.vendor_id)
        setSubtotal((current) => (Number(current) > 0 ? current : String(toNumber(shipment.total_shipping_cost))))
      })
      .catch(() => {
        if (active) setError('Gagal memuat data surat jalan yang dipilih untuk faktur ekspedisi.')
      })
      .finally(() => {
        if (active) setFreightPrefillLoading(false)
      })
    return () => {
      active = false
    }
  }, [initialFreightShipmentId])

  const orderDetailQuery = useQuery({
    queryKey: ['purchasing-billing-order-detail', orderId],
    queryFn: () => purchasingApi.getOrder(orderId),
    enabled: Boolean(orderId) && !isFreight,
  })
  const orderItems = orderDetailQuery.data?.items ?? []

  const fetchOrders = async (query: string) => {
    const rows = await purchasingApi.billingOptions(outletId, query, 15)
    return rows.map(billingOrderToOption)
  }

  const fetchShipments = async (query: string) => {
    const page = await deliveryApi.listShipments({ unbilled_freight: true, search: query, limit: 15 })
    return page.items
      .filter((shipment) => !selectedShipments.some((item) => item.id === shipment.id))
      .map(shipmentToFreightOption)
  }

  const totalAccrual = useMemo(
    () => selectedShipments.reduce((sum, shipment) => sum + toNumber(shipment.total_shipping_cost), 0),
    [selectedShipments],
  )
  const mixedCompany = useMemo(
    () => new Set(selectedShipments.map((shipment) => shipment.company_id)).size > 1,
    [selectedShipments],
  )
  const subtotalNumber = Number(subtotal || 0)
  const taxNumber = Number(tax || 0)
  const shippingNumber = Number(shipping || 0)
  const freightVariance = subtotalNumber - totalAccrual
  const total = useMemo(
    () =>
      (isFreight ? subtotalNumber + taxNumber : subtotalNumber + taxNumber + shippingNumber).toFixed(4),
    [isFreight, subtotalNumber, taxNumber, shippingNumber],
  )

  const selectOrder = (option: DocumentSelectOption<BillingOrderOption> | null) => {
    setSelectedOption(option)
    const order = option?.raw
    if (!order) {
      setOrderId('')
      return
    }
    setOrderId(order.purchase_order_id)
    setSubtotal(String(toNumber(order.received_value)))
    setTax(String(toNumber(order.expected_tax)))
    setShipping('0')
    const termDays = order.normal_payment_term_days ?? 30
    const base = billDate ? new Date(`${billDate}T00:00:00`) : new Date()
    base.setDate(base.getDate() + termDays)
    setDueDate(base.toISOString().slice(0, 10))
  }

  const addShipmentOption = (option: DocumentSelectOption<ShipmentRow> | null) => {
    if (!option) {
      setShipmentPickerValue(null)
      return
    }
    const shipment = option.raw
    if (selectedShipments.some((item) => item.id === shipment.id)) {
      setShipmentPickerValue(null)
      return
    }
    const next = [...selectedShipments, shipment]
    setSelectedShipments(next)
    setShipmentPickerValue(null)
    const nextAccrual = next.reduce((sum, item) => sum + toNumber(item.total_shipping_cost), 0)
    if (Number(subtotal) <= 0) setSubtotal(String(nextAccrual))
  }

  const removeShipment = (id: string) => {
    setSelectedShipments((current) => current.filter((item) => item.id !== id))
  }

  const saveMutation = useMutation({
    mutationFn: () => {
      const common = {
        vendor_invoice_number: invoiceNumber.trim(),
        bill_date: billDate,
        due_date: dueDate,
      }
      if (isFreight) {
        const payload: VendorBillPayload = {
          ...common,
          bill_type: 'FREIGHT',
          purchase_order_id: '',
          shipment_ids: selectedShipments.map((shipment) => shipment.id),
          vendor_id: freightVendorId === '' ? null : freightVendorId,
          buyer_company_id: selectedShipments[0]?.company_id ?? null,
          subtotal_amount: subtotalNumber,
          tax_amount: taxNumber,
          shipping_fee_amount: 0,
          total_amount: Number(total),
        }
        return purchasingApi.createBill(payload)
      }
      const payload: VendorBillPayload = {
        ...common,
        bill_type: 'GOODS',
        purchase_order_id: orderId,
        shipment_ids: [],
        vendor_id: selected?.vendor_id ?? null,
        buyer_company_id: selected?.buyer_company_id ?? null,
        subtotal_amount: subtotalNumber,
        tax_amount: taxNumber,
        shipping_fee_amount: shippingNumber,
        total_amount: Number(total),
      }
      return purchasingApi.createBill(payload)
    },
    onSuccess: () =>
      onSaved(
        isFreight
          ? 'Faktur ekspedisi berhasil dicatat dan jurnal akrual ongkos kirim telah dibentuk.'
          : 'Faktur pemasok berhasil dicatat dan Three-Way Matching telah dijalankan.',
      ),
    onError: (err) => setError(extractErrorMessage(err, 'Gagal menyimpan faktur pemasok')),
  })

  const submit = () => {
    setError(null)
    if (!invoiceNumber.trim()) return setError('Nomor faktur asli pemasok wajib diisi.')
    if (!billDate || !dueDate) return setError('Tanggal faktur dan jatuh tempo wajib diisi.')
    if (dueDate < billDate) return setError('Jatuh tempo tidak boleh lebih awal dari tanggal faktur.')
    if (isFreight) {
      if (freightVendorId === '') return setError('Pemasok ekspedisi wajib dipilih.')
      if (selectedShipments.length === 0) return setError('Minimal satu surat jalan wajib dipilih.')
      if (mixedCompany) return setError('Seluruh surat jalan harus berasal dari PT pembayar yang sama.')
      if (!(subtotalNumber > 0)) return setError('Nilai faktur ekspedisi harus lebih dari nol.')
      if (taxNumber < 0) return setError('Nilai PPN tidak boleh negatif.')
    } else {
      if (!orderId) return setError('Pilih pesanan pembelian terlebih dahulu.')
      if (subtotalNumber < 0 || taxNumber < 0 || shippingNumber < 0) return setError('Nilai faktur tidak boleh negatif.')
    }
    saveMutation.mutate()
  }

  return (
    <Modal
      title="Catat Faktur Pemasok"
      description={
        isFreight
          ? 'Tagihkan ongkos kirim ekspedisi berdasarkan surat jalan yang belum ditagih. Akrual 2110 dilunasi lebih dulu dan selisihnya dicatat ke 5400.'
          : 'Nilai tagihan ditarik otomatis dari barang yang telah diterima. Anda tetap dapat menyesuaikannya sebelum menyimpan.'
      }
      onClose={onClose}
      width="max-w-5xl"
      footer={
        <>
          <Button variant="secondary" onClick={onClose}>
            Batal
          </Button>
          <Button variant="primary" disabled={saveMutation.isPending} onClick={submit}>
            {isFreight ? 'Simpan Faktur Ekspedisi' : 'Simpan & Jalankan Three-Way Matching'}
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

        <div className="grid gap-2 sm:grid-cols-2">
          <button
            type="button"
            aria-pressed={!isFreight}
            onClick={() => {
              setBillType('GOODS')
              setError(null)
            }}
            className={`rounded-xl border px-4 py-3 text-left transition ${
              !isFreight
                ? 'border-[var(--primary)] bg-[var(--primary-soft-bg)] text-[var(--primary-soft-text)]'
                : 'border-[var(--border-card)] bg-[var(--bg-surface)] text-[var(--text-secondary)] hover:border-[var(--primary)]/50'
            }`}
          >
            <span className="block text-xs font-bold">Faktur Barang (GOODS)</span>
            <span className="mt-0.5 block text-[11px] opacity-80">Tagihan barang dari PO dengan Three-Way Matching.</span>
          </button>
          <button
            type="button"
            aria-pressed={isFreight}
            onClick={() => {
              setBillType('FREIGHT')
              setError(null)
            }}
            className={`rounded-xl border px-4 py-3 text-left transition ${
              isFreight
                ? 'border-[var(--primary)] bg-[var(--primary-soft-bg)] text-[var(--primary-soft-text)]'
                : 'border-[var(--border-card)] bg-[var(--bg-surface)] text-[var(--text-secondary)] hover:border-[var(--primary)]/50'
            }`}
          >
            <span className="block text-xs font-bold">Faktur Ekspedisi (FREIGHT)</span>
            <span className="mt-0.5 block text-[11px] opacity-80">Tagihan ongkos kirim ekspedisi untuk surat jalan tanpa PO.</span>
          </button>
        </div>

        <div className="grid gap-3 md:grid-cols-2">
          {isFreight ? (
            <Field label="Pemasok Ekspedisi" required>
              <DebouncedVendorSelect
                valueId={freightVendorId}
                onChange={(vendor) => setFreightVendorId(vendor?.id ?? '')}
                placeholder="Cari pemasok ekspedisi..."
                ariaLabel="Pilih pemasok ekspedisi"
                testId="bill-form-freight-vendor"
              />
            </Field>
          ) : (
            <Field label="Pesanan Pembelian" required>
              <DebouncedDocumentSelect
                value={selectedOption}
                onChange={selectOrder}
                fetcher={fetchOrders}
                queryKeyPrefix={['purchasing-billing-options', outletId]}
                placeholder="Cari nomor PO, pemasok, cabang, atau GRN..."
                ariaLabel="Cari pesanan pembelian yang dapat ditagih"
                emptyTitle="Pesanan pembelian tidak ditemukan"
                emptyDescription="Pastikan PO sudah disetujui dan memiliki penerimaan barang terposting."
              />
            </Field>
          )}
          <Field label="Nomor Faktur Pemasok" required>
            <TextInput
              value={invoiceNumber}
              onChange={(event) => setInvoiceNumber(event.target.value)}
              placeholder="Nomor faktur asli dari vendor"
              aria-label="Nomor faktur asli pemasok"
            />
          </Field>
          <Field label="Tanggal Faktur" required>
            <TextInput type="date" value={billDate} onChange={(event) => setBillDate(event.target.value)} aria-label="Tanggal faktur" />
          </Field>
          <Field label="Jatuh Tempo" required>
            <TextInput type="date" value={dueDate} onChange={(event) => setDueDate(event.target.value)} aria-label="Tanggal jatuh tempo" />
          </Field>
        </div>

        {isFreight ? (
          <>
            <Field label="Surat Jalan yang Ditagihkan" required>
              <DebouncedDocumentSelect
                value={shipmentPickerValue}
                onChange={addShipmentOption}
                fetcher={fetchShipments}
                queryKeyPrefix={['freight-billable-shipments', outletId, selectedShipments.map((item) => item.id).join(',')]}
                placeholder="Cari nomor surat jalan, referensi, atau kurir ekspedisi..."
                ariaLabel="Tambah surat jalan ke faktur ekspedisi"
                emptyTitle="Surat jalan belum ditagih tidak ditemukan"
                emptyDescription="Pastikan surat jalan memakai ekspedisi eksternal, belum ditagih, dan memiliki ongkos kirim ditanggung pembeli."
              />
            </Field>

            {freightPrefillLoading && <LoadingBlock label="Memuat surat jalan yang dipilih..." />}

            {selectedShipments.length > 0 && (
              <div className="overflow-x-auto rounded-xl border border-[var(--border-card)]">
                <table className="w-full min-w-[760px] text-left text-xs">
                  <thead className="bg-[var(--bg-muted)]/60 text-[10px] font-bold uppercase tracking-wider text-[var(--text-secondary)]">
                    <tr>
                      <th className="px-3 py-2">Surat Jalan</th>
                      <th className="px-3 py-2">Referensi</th>
                      <th className="px-3 py-2">Kurir</th>
                      <th className="px-3 py-2">Rute</th>
                      <th className="px-3 py-2 text-right">Estimasi Akrual 2110</th>
                      <th className="px-3 py-2 text-right">Aksi</th>
                    </tr>
                  </thead>
                  <tbody>
                    {selectedShipments.map((shipment) => (
                      <tr key={shipment.id} className="border-t border-[var(--border-card)]">
                        <td className="px-3 py-2 font-mono font-semibold text-[var(--text-primary)]">{shipment.shipment_number}</td>
                        <td className="px-3 py-2 text-[var(--text-secondary)]">
                          <span className="block font-mono text-[11px] text-[var(--text-primary)]">{shipment.reference_number}</span>
                          <span className="mt-0.5 block text-[10px]">{labelOf(REFERENCE_TYPE_LABELS, shipment.reference_type)}</span>
                        </td>
                        <td className="px-3 py-2 text-[var(--text-secondary)]">
                          {shipment.courier_name}
                          <span className="mt-0.5 block text-[10px]">{labelOf(COURIER_TYPE_LABELS, shipment.courier_type)}</span>
                        </td>
                        <td className="px-3 py-2 text-[var(--text-secondary)]">
                          {shipment.source_outlet_name ?? shipment.external_party_name ?? shipment.origin_city ?? '-'}
                          <span className="block text-[10px]">
                            → {shipment.target_outlet_name ?? shipment.external_party_name ?? shipment.destination_city ?? '-'}
                          </span>
                        </td>
                        <td className="px-3 py-2 text-right font-semibold tabular-nums">{formatRupiah(toNumber(shipment.total_shipping_cost))}</td>
                        <td className="px-3 py-2 text-right">
                          <Button variant="ghost" type="button" onClick={() => removeShipment(shipment.id)}>
                            Hapus
                          </Button>
                        </td>
                      </tr>
                    ))}
                  </tbody>
                  <tfoot>
                    <tr className="border-t border-[var(--border-card)] bg-[var(--bg-muted)]/40 text-xs font-semibold">
                      <td colSpan={4} className="px-3 py-2 text-right text-[var(--text-secondary)]">Total Estimasi Akrual</td>
                      <td className="px-3 py-2 text-right tabular-nums text-[var(--text-primary)]">{formatRupiah(totalAccrual)}</td>
                      <td />
                    </tr>
                  </tfoot>
                </table>
              </div>
            )}

            {mixedCompany && (
              <Alert tone="error">Seluruh surat jalan yang dipilih harus berasal dari PT pembayar yang sama.</Alert>
            )}

            {selectedShipments.length > 0 && (
              <MetaList>
                <MetaItem label="PT Pembayar" value={selectedShipments[0].company_name} />
                <MetaItem label="Cabang Tujuan" value={selectedShipments[0].target_outlet_name ?? selectedShipments[0].source_outlet_name ?? '-'} />
                <MetaItem label="Jumlah Surat Jalan" value={`${selectedShipments.length} dokumen`} />
              </MetaList>
            )}

            <div className="grid gap-3 md:grid-cols-2">
              <Field label="Nilai Faktur Ekspedisi (Subtotal)" required>
                <TextInput
                  type="number"
                  min="0"
                  step="any"
                  value={subtotal}
                  onChange={(event) => setSubtotal(event.target.value)}
                  aria-label="Subtotal faktur ekspedisi"
                />
              </Field>
              <Field label="PPN Masukan (Opsional)">
                <TextInput
                  type="number"
                  min="0"
                  step="any"
                  value={tax}
                  onChange={(event) => setTax(event.target.value)}
                  aria-label="PPN faktur ekspedisi"
                />
              </Field>
            </div>

            <div className="grid gap-3 sm:grid-cols-2 lg:grid-cols-4">
              <div className="rounded-xl border border-[var(--border-card)] bg-[var(--bg-muted)]/30 px-3 py-2.5">
                <p className="text-[10px] font-bold uppercase tracking-wider text-[var(--text-secondary)]">Akrual 2110</p>
                <p className="mt-1 text-sm font-bold tabular-nums text-[var(--text-primary)]">{formatRupiah(totalAccrual)}</p>
              </div>
              <div className="rounded-xl border border-[var(--border-card)] bg-[var(--bg-muted)]/30 px-3 py-2.5">
                <p className="text-[10px] font-bold uppercase tracking-wider text-[var(--text-secondary)]">Selisih ke 5400</p>
                <p className={`mt-1 text-sm font-bold tabular-nums ${freightVariance === 0 ? 'text-[var(--text-primary)]' : 'text-rose-600 dark:text-rose-400'}`}>
                  {formatRupiah(freightVariance)}
                </p>
                <p className="mt-0.5 text-[10px] text-[var(--text-secondary)]">
                  {freightVariance > 0 ? 'Debit Beban Ongkos Kirim' : freightVariance < 0 ? 'Kredit Beban Ongkos Kirim' : 'Sesuai akrual'}
                </p>
              </div>
              <div className="rounded-xl border border-[var(--border-card)] bg-[var(--bg-muted)]/30 px-3 py-2.5">
                <p className="text-[10px] font-bold uppercase tracking-wider text-[var(--text-secondary)]">PPN Masukan</p>
                <p className="mt-1 text-sm font-bold tabular-nums text-[var(--text-primary)]">{formatRupiah(taxNumber)}</p>
              </div>
              <div className="rounded-xl border border-[var(--border-card)] bg-[var(--bg-muted)]/30 px-3 py-2.5">
                <p className="text-[10px] font-bold uppercase tracking-wider text-[var(--text-secondary)]">Total Faktur</p>
                <p className="mt-1 text-sm font-bold tabular-nums text-[var(--text-primary)]">{formatRupiah(Number(total))}</p>
              </div>
            </div>

            <p className="text-[11px] leading-relaxed text-[var(--text-secondary)]">
              Estimasi akrual mengikuti total ongkos kirim ditanggung pembeli pada surat jalan. Jurnal faktur ekspedisi mendebit akrual 2110,
              membebankan atau mengkredit selisih ke 5400, mendebit PPN Masukan bila diisi, dan mengkredit Utang Usaha sebesar total faktur.
            </p>
          </>
        ) : (
          <>
            {selected && (
              <>
                <MetaList>
                  <MetaItem label="Pemasok" value={selected.vendor_name} />
                  <MetaItem label="PT Pembayar" value={selected.company_name} />
                  <MetaItem label="Cabang" value={selected.outlet_name} />
                  <MetaItem label="Syarat Pembayaran" value={selected.payment_terms || `${selected.normal_payment_term_days ?? 30} hari`} />
                  <MetaItem
                    label="Diskon Pembayaran Dini"
                    value={
                      toNumber(selected.early_payment_discount_percentage) > 0
                        ? `${toNumber(selected.early_payment_discount_percentage)}% dalam ${selected.discount_payment_term_days ?? 0} hari`
                        : 'Tidak ada'
                    }
                  />
                  <MetaItem label="Jumlah Item" value={`${selected.item_count ?? orderItems.length} baris`} />
                  <MetaItem label="GRN Terposting" value={`${selected.goods_receipt_count} dokumen`} />
                  <MetaItem label="Kuantitas Diterima" value={formatQty(selected.quantity_accepted)} />
                  <MetaItem label="Nilai Barang Diterima" value={formatRupiah(toNumber(selected.received_value))} />
                  <MetaItem label="Estimasi Pajak" value={formatRupiah(toNumber(selected.expected_tax))} />
                  <MetaItem label="Total PO" value={formatRupiah(toNumber(selected.total_amount))} />
                </MetaList>

                {orderItems.length > 0 && (
                  <div className="overflow-x-auto rounded-xl border border-[var(--border-card)]">
                    <table className="w-full min-w-[640px] text-left text-xs">
                      <thead className="bg-[var(--bg-muted)]/60 text-[10px] font-bold uppercase tracking-wider text-[var(--text-secondary)]">
                        <tr>
                          <th className="px-3 py-2">Item</th>
                          <th className="px-3 py-2 text-right">Dipesan</th>
                          <th className="px-3 py-2 text-right">Diterima</th>
                          <th className="px-3 py-2 text-right">Harga Satuan (Bruto)</th>
                          <th className="px-3 py-2 text-right">Diskon</th>
                          <th className="px-3 py-2 text-right">Subtotal (DPP)</th>
                          <th className="px-3 py-2 text-right">Pajak</th>
                          <th className="px-3 py-2 text-right">Total Baris</th>
                        </tr>
                      </thead>
                      <tbody>
                        {orderItems.map((item) => (
                          <tr key={item.id} className="border-t border-[var(--border-card)]">
                            <td className="px-3 py-2">
                              <span className="font-semibold text-[var(--text-primary)]">{item.item_name}</span>
                              <span className="mt-0.5 block font-mono text-[10px] text-[var(--text-secondary)]">{item.item_code}</span>
                            </td>
                            <td className="px-3 py-2 text-right">{formatQty(item.quantity_ordered)} {item.unit_code}</td>
                            <td className="px-3 py-2 text-right">{formatQty(item.quantity_accepted ?? item.quantity_received)}</td>
                            <td className="px-3 py-2 text-right">{formatRupiah(toNumber(item.unit_price))}</td>
                            <td className="px-3 py-2 text-right">
                              {toNumber(item.discount_amount) > 0 ? (
                                <>
                                  {formatRupiah(toNumber(item.discount_amount))}
                                  {toNumber(item.discount_percent) > 0 && (
                                    <span className="mt-0.5 block text-[10px] text-[var(--text-secondary)]">({toNumber(item.discount_percent)}%)</span>
                                  )}
                                </>
                              ) : (
                                '-'
                              )}
                            </td>
                            <td className="px-3 py-2 text-right font-semibold">{formatRupiah(toNumber(item.subtotal_amount))}</td>
                            <td className="px-3 py-2 text-right">
                              {formatRupiah(toNumber(item.tax_amount))}
                              {toNumber(item.tax_rate) > 0 && (
                                <span className="mt-0.5 block text-[10px] text-[var(--text-secondary)]">({toNumber(item.tax_rate)}%)</span>
                              )}
                            </td>
                            <td className="px-3 py-2 text-right font-semibold">
                              {formatRupiah(toNumber(item.line_total ?? toNumber(item.subtotal_amount) + toNumber(item.tax_amount)))}
                            </td>
                          </tr>
                        ))}
                      </tbody>
                      <tfoot>
                        <tr className="border-t border-[var(--border-card)] bg-[var(--bg-muted)]/40 text-xs font-semibold">
                          <td className="px-3 py-2 text-right text-[var(--text-secondary)]">Total PO</td>
                          <td className="px-3 py-2 text-right">
                            {formatRupiah(orderItems.reduce((sum, item) => sum + toNumber(item.gross_amount ?? toNumber(item.quantity_ordered) * toNumber(item.unit_price)), 0))}
                          </td>
                          <td className="px-3 py-2 text-right text-[var(--text-secondary)]">Diskon</td>
                          <td className="px-3 py-2 text-right">{formatRupiah(orderItems.reduce((sum, item) => sum + toNumber(item.discount_amount), 0))}</td>
                          <td className="px-3 py-2 text-right">{formatRupiah(orderItems.reduce((sum, item) => sum + toNumber(item.subtotal_amount), 0))}</td>
                          <td className="px-3 py-2 text-right">{formatRupiah(orderItems.reduce((sum, item) => sum + toNumber(item.tax_amount), 0))}</td>
                          <td className="px-3 py-2 text-right" colSpan={2}>
                            {formatRupiah(orderItems.reduce((sum, item) => sum + toNumber(item.line_total ?? toNumber(item.subtotal_amount) + toNumber(item.tax_amount)), 0))}
                          </td>
                        </tr>
                      </tfoot>
                    </table>
                  </div>
                )}
              </>
            )}

            <div className="grid gap-3 md:grid-cols-3">
              <Field label="Subtotal Faktur">
                <TextInput type="number" min="0" step="any" value={subtotal} onChange={(event) => setSubtotal(event.target.value)} aria-label="Subtotal faktur" />
              </Field>
              <Field label="Pajak">
                <TextInput type="number" min="0" step="any" value={tax} onChange={(event) => setTax(event.target.value)} aria-label="Pajak faktur" />
              </Field>
              <Field label="Ongkos Kirim">
                <TextInput type="number" min="0" step="any" value={shipping} onChange={(event) => setShipping(event.target.value)} aria-label="Ongkos kirim faktur" />
              </Field>
            </div>

            <div className="flex items-center justify-between border-t border-[var(--border-card)] pt-3">
              <span className="text-xs font-bold uppercase tracking-wider text-[var(--text-secondary)]">Total Faktur</span>
              <span className="text-lg font-bold text-[var(--text-primary)]">{formatRupiah(Number(total))}</span>
            </div>

            <p className="text-[11px] leading-relaxed text-[var(--text-secondary)]">
              Varian harga dihitung dari subtotal faktur dikurangi nilai barang yang lolos QC. Ongkos kirim yang ditagihkan bersama faktur barang
              akan memakai akrual 2110 pengiriman terkait terlebih dahulu; selisihnya dibebankan atau dikreditkan ke 5400.
            </p>
          </>
        )}
      </div>
    </Modal>
  )
}
