import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query'
import { PackageCheck, Plus, Search, Send, Trash2, Truck } from 'lucide-react'
import { useEffect, useMemo, useState } from 'react'
import { Link, useNavigate, useSearchParams } from 'react-router-dom'
import { extractErrorMessage } from '../../api/client'
import { PermissionGuard } from '../../components/PermissionGuard'
import { DebouncedDocumentSelect, type DocumentSelectOption } from '../../components/ui/DebouncedDocumentSelect'
import {
  DebouncedCourierSelect,
  DebouncedDeviceSelect,
  DebouncedOutletSelect,
  DebouncedVendorSelect,
} from '../../components/ui/DebouncedMasterSelect'
import { useAuth } from '../../contexts/auth-context'
import { DebouncedItemSelect } from '../inventory/ItemPicker'
import type { SearchItem } from '../inventory/types'
import type { Courier } from '../master/courier/types'
import type { Device } from '../master/device/types'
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
import { MetaItem, MetaList, Modal, Pagination } from '../purchasing/components'
import { ConfirmActionModal } from '../purchasing/components/ConfirmActionModal'
import { PurchasingToastProvider, usePurchasingToast } from '../purchasing/components/ToastNotification'
import { deliveryApi } from './api'
import {
  ALLOCATION_METHOD_LABELS,
  COST_TYPE_LABELS,
  COURIER_TYPE_LABELS,
  PAYMENT_BEARER_LABELS,
  PAYMENT_STATUS_LABELS,
  REFERENCE_TYPE_LABELS,
  SHIPMENT_SCOPE_LABELS,
  formatDateID,
  formatDateTimeID,
  formatPct,
  formatQty,
  formatRupiah,
  labelOf,
  shipmentStatusLabel,
  shipmentStatusTone,
  toNumber,
} from './format'
import type {
  AllocationResult,
  DeliveryOptions,
  DeliveryReferenceOption,
  FreightCostInput,
  ShipmentFilter,
  ShipmentItemInput,
  ShipmentRow,
  ShipmentSummary,
  ShipmentInput,
} from './types'
import { LineageLinkButton } from '../supplychain/LineageLinkButton'
import { EvidencePhotoUploader } from '../../components/ui/EvidencePhotoUploader'
import { fileUrl } from '../hr/utils/fileUrl'
import { JournalEntriesPanel } from '../accounting/JournalEntriesPanel'
import { DocumentActionMenu } from '../documents'

const PAGE_SIZE = 20

const STATUS_OPTIONS = ['DRAFT', 'MANIFESTED', 'IN_TRANSIT', 'DELIVERED', 'RETURNED', 'CANCELLED']
const REFERENCE_OPTIONS = ['PURCHASE_ORDER', 'GOODS_RECEIPT', 'STOCK_TRANSFER']

const ITEM_TYPE_LABELS: Record<string, string> = {
  PRODUCT: 'Produk',
  INGREDIENT: 'Bahan Baku',
  DEVICE: 'Perangkat',
}

function shipmentItemTypeLabel(itemType: string): string {
  return labelOf(ITEM_TYPE_LABELS, itemType)
}

function shipmentItemTypeTone(itemType: string): 'info' | 'success' | 'neutral' {
  if (itemType === 'PRODUCT') return 'info'
  if (itemType === 'DEVICE') return 'success'
  return 'neutral'
}

export function DeliveryShipmentsPage() {
  return (
    <PurchasingToastProvider>
      <DeliveryShipmentsContent />
    </PurchasingToastProvider>
  )
}

function DeliveryShipmentsContent() {
  const { activeOutletId } = useAuth()
  const queryClient = useQueryClient()
  const toast = usePurchasingToast()
  const [searchParams, setSearchParams] = useSearchParams()
  const referenceTypeParam = searchParams.get('reference_type') ?? ''
  const referenceIdParam = searchParams.get('reference_id') ?? ''
  const initialReferenceKey = referenceTypeParam && referenceIdParam ? `${referenceTypeParam}:${referenceIdParam}` : ''

  const [status, setStatus] = useState('')
  const [unbilledFreight, setUnbilledFreight] = useState('')
  const [referenceType, setReferenceType] = useState('')
  const [shipmentScope, setShipmentScope] = useState('')
  const [courierId, setCourierId] = useState<number | ''>('')
  const [dateFrom, setDateFrom] = useState('')
  const [dateTo, setDateTo] = useState('')
  const [searchInput, setSearchInput] = useState('')
  const [search, setSearch] = useState('')
  const [page, setPage] = useState(1)
  const [sortBy, setSortBy] = useState('')
  const [sortDir, setSortDir] = useState<'asc' | 'desc' | ''>('')
  const [detailId, setDetailId] = useState<string | null>(null)
  const [createOpen, setCreateOpen] = useState(false)
  const [cancelTarget, setCancelTarget] = useState<ShipmentRow | null>(null)

  const shipmentIdParam = searchParams.get('shipment_id') ?? ''

  useEffect(() => {
    if (shipmentIdParam) setDetailId(shipmentIdParam)
  }, [shipmentIdParam])

  useEffect(() => {
    const timer = window.setTimeout(() => {
      setSearch(searchInput.trim())
      setPage(1)
    }, 300)
    return () => window.clearTimeout(timer)
  }, [searchInput])

  const optionsQuery = useQuery({ queryKey: ['delivery-options'], queryFn: deliveryApi.options })
  const options = optionsQuery.data

  useEffect(() => {
    if (!initialReferenceKey || !optionsQuery.data) return
    const exists = optionsQuery.data.references.some(
      (reference) => `${reference.reference_type}:${reference.id}` === initialReferenceKey,
    )
    if (exists) setCreateOpen(true)
  }, [initialReferenceKey, optionsQuery.data])

  const filter: ShipmentFilter = {
    search,
    outlet_id: activeOutletId ?? '',
    status,
    unbilled_freight: unbilledFreight === 'unbilled',
    reference_type: referenceType,
    shipment_scope: shipmentScope,
    courier_id: courierId,
    date_from: dateFrom,
    date_to: dateTo,
    sort_by: sortBy || undefined,
    sort_dir: sortDir || undefined,
    page,
    limit: PAGE_SIZE,
  }

  const listQuery = useQuery({ queryKey: ['delivery-shipments', filter], queryFn: () => deliveryApi.listShipments(filter) })
  const rows = listQuery.data?.items ?? []
  const summary = listQuery.data?.summary as ShipmentSummary | undefined
  const totalPages = Math.max(1, Math.ceil((listQuery.data?.total ?? 0) / PAGE_SIZE))
  const currentPage = Math.min(page, totalPages)

  const detailQuery = useQuery({
    queryKey: ['delivery-shipment', detailId],
    queryFn: () => deliveryApi.getShipment(detailId as string),
    enabled: Boolean(detailId),
  })
  const detail = detailQuery.data ?? null

  const invalidate = () => {
    void queryClient.invalidateQueries({ queryKey: ['delivery-shipments'] })
    void queryClient.invalidateQueries({ queryKey: ['delivery-shipment'] })
    void queryClient.invalidateQueries({ queryKey: ['delivery-audit'] })
    void queryClient.invalidateQueries({ queryKey: ['inventory-transfers'] })
  }

  const cancelMutation = useMutation({
    mutationFn: ({ id, reason }: { id: string; reason: string }) => deliveryApi.cancel(id, reason),
    onSuccess: () => {
      toast.success('Pengiriman berhasil dibatalkan.')
      setCancelTarget(null)
      setDetailId(null)
      invalidate()
    },
    onError: (err) => toast.error(extractErrorMessage(err, 'Gagal membatalkan pengiriman')),
  })

  const changeSort = (column: string) => {
    const next = nextSortState(sortBy, sortDir, column)
    setSortBy(next.sortBy)
    setSortDir(next.sortDir)
    setPage(1)
  }

  const resetFilter = () => {
    setStatus('')
    setUnbilledFreight('')
    setReferenceType('')
    setShipmentScope('')
    setCourierId('')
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
        eyebrow="Logistik"
        title="Pengiriman & Surat Jalan"
        description="Kelola seluruh pergerakan fisik barang lintas cabang maupun dari pemasok, lengkap dengan biaya pengiriman, alokasi landed cost empat metode, dan bukti terima."
        actions={
          <PermissionGuard permission="delivery:shipment:create">
            <Button variant="primary" onClick={() => setCreateOpen(true)}>
              <Plus className="h-4 w-4" />
              Buat Surat Jalan
            </Button>
          </PermissionGuard>
        }
      />

      <div className="grid gap-3 sm:grid-cols-2 xl:grid-cols-4">
        <StatCard label="Siap Dikirim" value={formatQty(summary?.ready_to_ship ?? 0)} subtext="Draf & manifest" tone="warning" />
        <StatCard label="Dalam Perjalanan" value={formatQty(summary?.in_transit ?? 0)} subtext="Menuju tujuan" tone="info" />
        <StatCard label="Terkirim Bulan Ini" value={formatQty(summary?.delivered_this_month ?? 0)} subtext="Sudah ada bukti terima" tone="success" />
        <StatCard label="Total Ongkos Kirim" value={formatRupiah(summary?.total_freight_cost)} subtext="Ditanggung pembeli" tone="neutral" />
      </div>

      <div className="rounded-2xl border border-[var(--border-card)] bg-[var(--bg-surface)] p-4">
        <div className="grid gap-3 md:grid-cols-2 lg:grid-cols-12 lg:items-end">
          <div className="lg:col-span-2">
            <Field label="Status">
              <SelectInput
                aria-label="Filter status pengiriman"
                value={status}
                onChange={(event) => {
                  setStatus(event.target.value)
                  setPage(1)
                }}
              >
                <option value="">Semua status</option>
                {STATUS_OPTIONS.map((value) => (
                  <option key={value} value={value}>
                    {shipmentStatusLabel(value)}
                  </option>
                ))}
              </SelectInput>
            </Field>
          </div>
          <div className="lg:col-span-2">
            <Field label="Status Penagihan">
              <SelectInput
                aria-label="Filter status penagihan pengiriman"
                value={unbilledFreight}
                onChange={(event) => {
                  setUnbilledFreight(event.target.value)
                  setPage(1)
                }}
              >
                <option value="">Semua penagihan</option>
                <option value="unbilled">Belum Ditagih</option>
              </SelectInput>
            </Field>
          </div>
          <div className="lg:col-span-2">
            <Field label="Cakupan">
              <SelectInput
                aria-label="Filter cakupan pengiriman"
                value={shipmentScope}
                onChange={(event) => {
                  setShipmentScope(event.target.value)
                  setPage(1)
                }}
              >
                <option value="">Semua cakupan</option>
                <option value="INTERNAL_TRANSFER">Transfer Internal</option>
                <option value="EXTERNAL_INBOUND">Masuk dari Vendor</option>
                <option value="EXTERNAL_OUTBOUND">Keluar ke Eksternal</option>
              </SelectInput>
            </Field>
          </div>
          <div className="lg:col-span-2">
            <Field label="Jenis Referensi">
              <SelectInput
                aria-label="Filter jenis referensi pengiriman"
                value={referenceType}
                onChange={(event) => {
                  setReferenceType(event.target.value)
                  setPage(1)
                }}
              >
                <option value="">Semua referensi</option>
                {REFERENCE_OPTIONS.map((value) => (
                  <option key={value} value={value}>
                    {labelOf(REFERENCE_TYPE_LABELS, value)}
                  </option>
                ))}
              </SelectInput>
            </Field>
          </div>
          <div className="lg:col-span-2">
            <Field label="Kurir">
              <DebouncedCourierSelect
                valueId={courierId}
                onChange={(courier) => {
                  setCourierId(courier?.id ?? '')
                  setPage(1)
                }}
                placeholder="Semua Kurir"
                ariaLabel="Filter kurir pengiriman"
                testId="shipment-filter-courier"
              />
            </Field>
          </div>
          <div className="lg:col-span-2">
            <Field label="Dari Tanggal">
              <TextInput
                type="date"
                aria-label="Filter pengiriman dari tanggal"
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
                aria-label="Filter pengiriman sampai tanggal"
                value={dateTo}
                onChange={(event) => {
                  setDateTo(event.target.value)
                  setPage(1)
                }}
              />
            </Field>
          </div>
          <div className="lg:col-span-12">
            <Field label="Cari">
              <div className="relative">
                <Search className="pointer-events-none absolute left-3.5 top-1/2 h-4 w-4 -translate-y-1/2 text-[var(--text-secondary)]" />
                <TextInput
                  value={searchInput}
                  onChange={(event) => setSearchInput(event.target.value)}
                  placeholder="Nomor surat jalan / referensi / lacak..."
                  className="pl-10"
                  aria-label="Cari pengiriman"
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

      {listQuery.isError && <Alert tone="error">{extractErrorMessage(listQuery.error, 'Gagal memuat pengiriman')}</Alert>}

      {listQuery.isLoading ? (
        <LoadingBlock label="Memuat surat jalan..." />
      ) : rows.length === 0 ? (
        <EmptyState
          icon={Truck}
          title="Belum ada surat jalan"
          description="Buat surat jalan dari pesanan pembelian atau transfer antar-cabang untuk memulai pemantauan pengiriman."
          action={
            <PermissionGuard permission="delivery:shipment:create">
              <Button variant="primary" onClick={() => setCreateOpen(true)}>
                <Plus className="h-3.5 w-3.5" />
                Buat Surat Jalan
              </Button>
            </PermissionGuard>
          }
        />
      ) : (
        <div className="overflow-hidden rounded-2xl border border-[var(--border-card)] bg-[var(--bg-surface)] shadow-xs">
          <div className="overflow-x-auto">
            <table className="w-full min-w-[1260px] border-collapse text-left text-sm">
              <thead>
                <tr className="border-b border-[var(--border-card)] bg-[var(--bg-muted)]/60 text-[10px] font-bold uppercase tracking-wider text-[var(--text-secondary)]">
                  <SortableHeader column="shipment_number" label="Nomor Surat Jalan" sortBy={sortBy} sortDir={sortDir} onSort={changeSort} />
                  <SortableHeader column="reference_number" label="Referensi" sortBy={sortBy} sortDir={sortDir} onSort={changeSort} />
                  <SortableHeader column="courier_name" label="Kurir" sortBy={sortBy} sortDir={sortDir} onSort={changeSort} />
                  <SortableHeader column="target_outlet_name" label="Rute" sortBy={sortBy} sortDir={sortDir} onSort={changeSort} />
                  <SortableHeader column="shipped_at" label="Tanggal Kirim" sortBy={sortBy} sortDir={sortDir} onSort={changeSort} />
                  <SortableHeader column="status" label="Status" sortBy={sortBy} sortDir={sortDir} onSort={changeSort} />
                  <th className="px-3 py-3">Penagihan</th>
                  <SortableHeader column="total_shipping_cost" label="Ongkos Kirim" align="right" sortBy={sortBy} sortDir={sortDir} onSort={changeSort} />
                  <th className="px-3 py-3 text-right">Aksi</th>
                </tr>
              </thead>
              <tbody>
                {rows.map((row) => (
                  <tr key={row.id} className="border-b border-[var(--border-card)] last:border-b-0 hover:bg-[var(--bg-muted)]/30">
                    <td className="px-3 py-3">
                      <p className="font-mono text-xs font-semibold text-[var(--text-primary)]">{row.shipment_number}</p>
                      {row.tracking_number && <p className="mt-0.5 text-[11px] text-[var(--text-secondary)]">Lacak {row.tracking_number}</p>}
                      <p className="mt-0.5 text-[10px] text-[var(--text-secondary)]">{row.item_count} item</p>
                    </td>
                    <td className="px-3 py-3 text-xs text-[var(--text-secondary)]">
                      <span className="block font-mono text-[11px] text-[var(--text-primary)]">{row.reference_number}</span>
                      <span className="mt-0.5 block">{labelOf(REFERENCE_TYPE_LABELS, row.reference_type)}</span>
                      <Badge tone={row.shipment_scope === 'INTERNAL_TRANSFER' ? 'info' : row.shipment_scope === 'EXTERNAL_INBOUND' ? 'success' : 'warning'}>
                        {labelOf(SHIPMENT_SCOPE_LABELS, row.shipment_scope)}
                      </Badge>
                    </td>
                    <td className="px-3 py-3 text-xs text-[var(--text-secondary)]">
                      {row.courier_name}
                      <span className="mt-1 block">
                        <Badge tone={row.courier_type === 'INTERNAL' ? 'info' : 'neutral'}>
                          {labelOf(COURIER_TYPE_LABELS, row.courier_type)}
                        </Badge>
                      </span>
                      {row.driver_name && <span className="mt-0.5 block text-[10px]">{row.driver_name}</span>}
                      {row.vehicle_plate_number && <span className="mt-0.5 block font-mono text-[10px]">{row.vehicle_plate_number}</span>}
                    </td>
                    <td className="px-3 py-3 text-xs text-[var(--text-secondary)]">
                      {row.source_outlet_name ?? row.external_party_name ?? row.origin_city ?? 'Gudang Pemasok'}
                      <span className="mt-0.5 block text-[10px]">→ {row.target_outlet_name ?? row.destination_city ?? row.external_party_name ?? '-'}</span>
                    </td>
                    <td className="px-3 py-3 text-xs text-[var(--text-secondary)]">{formatDateID(row.shipped_at)}</td>
                    <td className="px-3 py-3">
                      <Badge tone={shipmentStatusTone(row.status)}>{shipmentStatusLabel(row.status)}</Badge>
                    </td>
                    <td className="px-3 py-3">
                      <Badge tone={(row.billing_status ?? 'UNBILLED') === 'BILLED' ? 'success' : 'warning'}>
                        {row.billing_status_label ?? ((row.billing_status ?? 'UNBILLED') === 'BILLED' ? 'Sudah Ditagih' : 'Belum Ditagih')}
                      </Badge>
                      {row.freight_bill_number && (
                        <Link
                          to={`/purchasing/bills?search=${encodeURIComponent(row.freight_bill_number)}`}
                          className="mt-1 block font-mono text-[10px] font-semibold text-[var(--accent-primary)] underline"
                        >
                          {row.freight_bill_number}
                        </Link>
                      )}
                    </td>
                    <td className="px-3 py-3 text-right text-xs font-semibold">{formatRupiah(row.total_shipping_cost)}</td>
                    <td className="px-3 py-3">
                      <div className="flex justify-end">
                        <Button variant="secondary" onClick={() => setDetailId(row.id)}>
                          Detail
                        </Button>
                      </div>
                    </td>
                  </tr>
                ))}
              </tbody>
            </table>
          </div>
          <Pagination page={currentPage} totalPages={totalPages} totalItems={listQuery.data?.total ?? rows.length} onChange={setPage} />
        </div>
      )}

      {createOpen && options && (
        <CreateShipmentModal
          options={options}
          initialReferenceKey={initialReferenceKey}
          initialScope={searchParams.get('shipment_scope') ?? searchParams.get('scope') ?? undefined}
          onClose={() => {
            setCreateOpen(false)
            if (initialReferenceKey) setSearchParams(new URLSearchParams(), { replace: true })
          }}
          onCreated={() => {
            setCreateOpen(false)
            if (initialReferenceKey) setSearchParams(new URLSearchParams(), { replace: true })
            invalidate()
            toast.success('Surat jalan berhasil dibuat.')
          }}
          onError={(message) => toast.error(message)}
        />
      )}

      {detailId && (
        <ShipmentDetailModal
          shipment={detail}
          loading={detailQuery.isLoading}
          onClose={() => setDetailId(null)}
          onCancel={() => detail && setCancelTarget(detail)}
          onChanged={() => {
            invalidate()
            void detailQuery.refetch()
          }}
          onToast={(message, tone) => (tone === 'error' ? toast.error(message) : toast.success(message))}
        />
      )}

      {cancelTarget && (
        <ConfirmActionModal
          title="Batalkan Surat Jalan"
          description={`Surat jalan ${cancelTarget.shipment_number} akan dibatalkan dan tidak dapat diproses lagi.`}
          confirmLabel="Batalkan Pengiriman"
          tone="danger"
          withReason
          reasonRequired
          reasonLabel="Alasan Pembatalan"
          reasonPlaceholder="Tuliskan alasan pembatalan surat jalan..."
          loading={cancelMutation.isPending}
          onCancel={() => setCancelTarget(null)}
          onConfirm={(reason) => cancelMutation.mutate({ id: cancelTarget.id, reason })}
        />
      )}
    </div>
  )
}

// --- Detail modal -----------------------------------------------------------

function ShipmentDetailModal({
  shipment,
  loading,
  onClose,
  onCancel,
  onChanged,
  onToast,
}: {
  shipment: ShipmentRow | null
  loading: boolean
  onClose: () => void
  onCancel: () => void
  onChanged: () => void
  onToast: (message: string, tone: 'success' | 'error') => void
}) {
  const navigate = useNavigate()
  const [freightOpen, setFreightOpen] = useState(false)
  const [deliverOpen, setDeliverOpen] = useState(false)
  const [allocationOpen, setAllocationOpen] = useState(false)

  const actionMutation = useMutation({
    mutationFn: ({ action }: { action: 'manifest' | 'dispatch' }) =>
      action === 'manifest' ? deliveryApi.manifest(shipment?.id as string) : deliveryApi.dispatch(shipment?.id as string),
    onSuccess: (_res, variables) => {
      onToast(variables.action === 'manifest' ? 'Pengiriman ditandai siap kirim.' : 'Pengiriman berhasil diberangkatkan.', 'success')
      onChanged()
    },
    onError: (err) => onToast(extractErrorMessage(err, 'Gagal memproses pengiriman'), 'error'),
  })

  const freightTotal = useMemo(() => {
    return (shipment?.freight_costs ?? []).reduce((total, cost) => total + toNumber(cost.amount) * toNumber(cost.exchange_rate || 1), 0)
  }, [shipment])

  if (loading || !shipment) {
    return (
      <Modal title="Detail Pengiriman" onClose={onClose}>
        <LoadingBlock label="Memuat detail pengiriman..." />
      </Modal>
    )
  }

  const canManifest = shipment.status === 'DRAFT'
  const canDispatch = shipment.status === 'MANIFESTED'
  const canDeliver = shipment.status === 'IN_TRANSIT'
  const canCancel = shipment.status === 'DRAFT' || shipment.status === 'MANIFESTED'
  const canFreight = shipment.status !== 'DELIVERED' && shipment.status !== 'CANCELLED'

  return (
    <Modal
      title={shipment.shipment_number}
      description={`${labelOf(REFERENCE_TYPE_LABELS, shipment.reference_type)} ${shipment.reference_number}`}
      badge={
        <div className="flex flex-wrap items-center gap-1.5">
          <Badge tone={shipmentStatusTone(shipment.status)}>{shipmentStatusLabel(shipment.status)}</Badge>
          <Badge tone={(shipment.billing_status ?? 'UNBILLED') === 'BILLED' ? 'success' : 'warning'}>
            {shipment.billing_status_label ?? ((shipment.billing_status ?? 'UNBILLED') === 'BILLED' ? 'Sudah Ditagih' : 'Belum Ditagih')}
          </Badge>
        </div>
      }
      onClose={onClose}
      width="max-w-5xl"
      footer={
        <div className="flex flex-wrap justify-end gap-2">
          <LineageLinkButton documentType="SHIPMENT" documentId={shipment.id} />
          <DocumentActionMenu
            docType="DELIVERY_SHIPMENT"
            sourceRef={shipment.id}
            documentNumber={shipment.shipment_number}
          />
          {shipment.status === 'DELIVERED' && shipment.reference_type === 'PURCHASE_ORDER' && !shipment.has_active_grn && (
            <Link
              to={`/purchasing/receipts?purchase_order_id=${shipment.reference_id}&shipment_id=${shipment.id}`}
              className="inline-flex items-center justify-center gap-1.5 rounded-xl border border-[var(--primary)]/30 bg-[var(--primary-soft-bg)] px-3.5 py-2 text-xs font-semibold text-[var(--primary-soft-text)] transition hover:border-[var(--primary)]"
            >
              <PackageCheck className="h-4 w-4" />
              Lanjut Buat Penerimaan Barang (GRN)
            </Link>
          )}
          {shipment.status === 'DELIVERED' && shipment.reference_type === 'PURCHASE_ORDER' && shipment.has_active_grn && (
            <Link
              to={`/purchasing/receipts?search=${encodeURIComponent(shipment.grn_number ?? '')}`}
              className="inline-flex items-center justify-center gap-1.5 rounded-xl border border-emerald-500/30 bg-emerald-500/10 px-3.5 py-2 text-xs font-semibold text-emerald-700 dark:text-emerald-300"
            >
              <Badge tone="success">GRN Tercatat</Badge>
              <span className="font-mono">{shipment.grn_number ?? 'Lihat GRN'}</span>
            </Link>
          )}
          {shipment.courier_type === 'EXTERNAL' && shipment.status !== 'CANCELLED' && (shipment.billing_status ?? 'UNBILLED') !== 'BILLED' && freightTotal > 0 && (
            <PermissionGuard permission="purchasing:bill:create">
              <Button
                variant="secondary"
                onClick={() => navigate(`/purchasing/bills?create_freight_shipment_id=${shipment.id}`)}
              >
                <Truck className="h-4 w-4" />
                Buat Faktur Ekspedisi
              </Button>
            </PermissionGuard>
          )}
          {shipment.courier_type === 'EXTERNAL' && (shipment.billing_status ?? 'UNBILLED') === 'BILLED' && shipment.freight_bill_number && (
            <Link
              to={`/purchasing/bills?search=${encodeURIComponent(shipment.freight_bill_number)}`}
              className="inline-flex items-center justify-center gap-1.5 rounded-xl border border-[var(--border-card)] px-3.5 py-2 text-xs font-semibold text-[var(--text-primary)] hover:border-[var(--primary)]"
            >
              <Badge tone="success">Ditagih</Badge>
              <span className="font-mono">{shipment.freight_bill_number}</span>
            </Link>
          )}
          {canManifest && (
            <Button variant="secondary" disabled={actionMutation.isPending} onClick={() => actionMutation.mutate({ action: 'manifest' })}>
              <Send className="h-4 w-4" />
              Tandai Siap Kirim
            </Button>
          )}
          {canDispatch && (
            <Button variant="primary" disabled={actionMutation.isPending} onClick={() => actionMutation.mutate({ action: 'dispatch' })}>
              <Truck className="h-4 w-4" />
              Berangkatkan
            </Button>
          )}
          {canDeliver && (
            <Button variant="primary" onClick={() => setDeliverOpen(true)}>
              <PackageCheck className="h-4 w-4" />
              Catat Bukti Terima
            </Button>
          )}
          {canCancel && (
            <Button variant="ghost" onClick={onCancel}>
              Batalkan
            </Button>
          )}
          {canFreight && (
            <Button variant="secondary" onClick={() => setFreightOpen(true)}>
              Tambah Biaya
            </Button>
          )}
          {shipment.freight_costs && shipment.freight_costs.length > 0 && shipment.status !== 'CANCELLED' && (
            <Button variant="secondary" onClick={() => setAllocationOpen(true)}>
              Alokasi Ongkir
            </Button>
          )}
        </div>
      }
    >
      <div className="space-y-4">
        <section
          aria-label="Dokumen Terkait"
          className="rounded-xl border border-[var(--border-card)] bg-[var(--bg-muted)]/20 px-4 py-3"
        >
          <div className="mb-2 flex flex-wrap items-center justify-between gap-2">
            <h3 className="text-[10px] font-bold uppercase tracking-wider text-[var(--text-secondary)]">Dokumen Terkait</h3>
            <Link
              to={`/supply-chain/lineage?type=SHIPMENT&id=${shipment.id}`}
              className="text-[11px] font-semibold text-[var(--primary)] hover:underline"
            >
              Lihat Alur Dokumen
            </Link>
          </div>
          <div className="flex flex-wrap items-center gap-2 text-xs">
            {shipment.reference_type === 'PURCHASE_ORDER' && shipment.reference_number && (
              <Link
                to={`/purchasing/orders?search=${encodeURIComponent(shipment.reference_number)}`}
                className="inline-flex items-center gap-1 rounded-full border border-[var(--border-card)] bg-[var(--bg-surface)] px-2.5 py-1 font-mono text-[11px] font-semibold text-[var(--primary)]"
              >
                {shipment.reference_number}
              </Link>
            )}
            {shipment.has_active_grn && shipment.grn_number && (
              <Link
                to={`/purchasing/receipts?search=${encodeURIComponent(shipment.grn_number)}`}
                className="inline-flex items-center gap-1 rounded-full border border-emerald-500/30 bg-emerald-500/10 px-2.5 py-1 font-mono text-[11px] font-semibold text-emerald-700 dark:text-emerald-300"
              >
                {shipment.grn_number}
              </Link>
            )}
            {shipment.freight_bill_number && (
              <Link
                to={`/purchasing/bills?search=${encodeURIComponent(shipment.freight_bill_number)}`}
                className="inline-flex items-center gap-1 rounded-full border border-sky-500/30 bg-sky-500/10 px-2.5 py-1 font-mono text-[11px] font-semibold text-sky-700 dark:text-sky-300"
              >
                {shipment.freight_bill_number}
              </Link>
            )}
            {!shipment.grn_number && !shipment.freight_bill_number && shipment.reference_type !== 'PURCHASE_ORDER' && (
              <span className="text-[11px] text-[var(--text-secondary)]">Belum ada dokumen turunan yang tertaut.</span>
            )}
          </div>
        </section>

        <MetaList>
          <MetaItem label="Cakupan" value={labelOf(SHIPMENT_SCOPE_LABELS, shipment.shipment_scope)} />
          <MetaItem label="Referensi" value={`${labelOf(REFERENCE_TYPE_LABELS, shipment.reference_type)} · ${shipment.reference_number}`} />
          {shipment.shipment_scope === 'INTERNAL_TRANSFER' ? (
            <>
              <MetaItem label="Cabang Asal" value={shipment.source_outlet_name || shipment.origin_address} />
              <MetaItem label="Cabang Tujuan" value={shipment.target_outlet_name || shipment.destination_address} />
            </>
          ) : shipment.shipment_scope === 'EXTERNAL_INBOUND' ? (
            <>
              <MetaItem label="Vendor Asal" value={shipment.vendor_name || shipment.external_party_name || shipment.origin_address} />
              <MetaItem label="Cabang Tujuan" value={shipment.target_outlet_name || shipment.destination_address} />
            </>
          ) : (
            <>
              <MetaItem label="Cabang Asal" value={shipment.source_outlet_name || shipment.origin_address} />
              <MetaItem label="Penerima Eksternal" value={shipment.external_party_name || shipment.destination_address} />
              {shipment.external_party_address && <MetaItem label="Alamat Penerima" value={shipment.external_party_address} />}
              {shipment.external_party_phone && <MetaItem label="Telepon Penerima" value={shipment.external_party_phone} />}
            </>
          )}
          <MetaItem label="Kurir" value={`${shipment.courier_name}${shipment.driver_name ? ` · ${shipment.driver_name}` : ''}`} />
          <MetaItem label="Jenis Armada" value={labelOf(COURIER_TYPE_LABELS, shipment.courier_type)} />
          <MetaItem
            label="Status Penagihan"
            value={
              shipment.freight_bill_number
                ? `${shipment.billing_status_label ?? 'Sudah Ditagih'} · ${shipment.freight_bill_number}`
                : shipment.billing_status_label ?? 'Belum Ditagih'
            }
          />
          {shipment.vehicle_plate_number && (
            <MetaItem label="Kendaraan" value={`${shipment.vehicle_plate_number}${shipment.vehicle_type ? ` · ${shipment.vehicle_type}` : ''}`} />
          )}
          <MetaItem label="Nomor Lacak" value={shipment.tracking_number || '-'} />
          <MetaItem label="Rencana Tiba" value={formatDateTimeID(shipment.estimated_arrival_at)} />
          <MetaItem label="Terkirim Pada" value={formatDateTimeID(shipment.delivered_at)} />
        </MetaList>

        <section>
          <h3 className="mb-2 text-xs font-bold uppercase tracking-wider text-[var(--text-secondary)]">Rincian Barang</h3>
          <div className="overflow-x-auto rounded-xl border border-[var(--border-card)]">
            <table className="w-full min-w-[640px] text-left text-xs">
              <thead className="bg-[var(--bg-muted)]/60 text-[10px] font-bold uppercase tracking-wider text-[var(--text-secondary)]">
                <tr>
                  <th className="px-3 py-2">Item</th>
                  <th className="px-3 py-2">Batch</th>
                  <th className="px-3 py-2 text-right">Dikirim</th>
                  <th className="px-3 py-2 text-right">Diterima</th>
                  <th className="px-3 py-2 text-right">Rusak</th>
                  <th className="px-3 py-2 text-right">Nilai Satuan (Neto)</th>
                  <th className="px-3 py-2 text-right">Nilai Barang (Neto)</th>
                </tr>
              </thead>
              <tbody>
                {(shipment.items ?? []).map((item) => (
                  <tr key={item.id} className="border-t border-[var(--border-card)]">
                    <td className="px-3 py-2">
                      <span className="font-semibold text-[var(--text-primary)]">{item.item_name}</span>
                      <span className="mt-0.5 block font-mono text-[10px] text-[var(--text-secondary)]">{item.item_code}</span>
                      {item.item_type === 'DEVICE' && item.serial_number && (
                        <span className="mt-0.5 block font-mono text-[10px] text-[var(--text-secondary)]">SN: {item.serial_number}</span>
                      )}
                      <span className="mt-1 block">
                        <Badge tone={shipmentItemTypeTone(item.item_type)}>{shipmentItemTypeLabel(item.item_type)}</Badge>
                      </span>
                    </td>
                    <td className="px-3 py-2 font-mono text-[10px] text-[var(--text-secondary)]">{item.batch_number || '-'}</td>
                    <td className="px-3 py-2 text-right">{formatQty(item.quantity_shipped)} {item.unit_code}</td>
                    <td className="px-3 py-2 text-right">{formatQty(item.quantity_received)}</td>
                    <td className="px-3 py-2 text-right">{formatQty(item.quantity_damaged)}</td>
                    <td className="px-3 py-2 text-right">
                      {formatRupiah(item.unit_value_amount)}
                      <span className="mt-0.5 block text-[10px] text-[var(--text-secondary)]">Setelah diskon PO (tanpa PPN)</span>
                    </td>
                    <td className="px-3 py-2 text-right font-semibold">
                      {formatRupiah(toNumber(item.unit_value_amount) * toNumber(item.quantity_shipped))}
                    </td>
                  </tr>
                ))}
              </tbody>
              <tfoot>
                <tr className="border-t border-[var(--border-card)] bg-[var(--bg-muted)]/40 text-xs font-semibold">
                  <td colSpan={6} className="px-3 py-2 text-right text-[var(--text-secondary)]">Total Nilai Barang (Neto)</td>
                  <td className="px-3 py-2 text-right">
                    {formatRupiah(
                      (shipment.items ?? []).reduce(
                        (sum, item) => sum + toNumber(item.unit_value_amount) * toNumber(item.quantity_shipped),
                        0,
                      ),
                    )}
                  </td>
                </tr>
              </tfoot>
            </table>
          </div>
        </section>

        <section>
          <h3 className="mb-2 text-xs font-bold uppercase tracking-wider text-[var(--text-secondary)]">Biaya Pengiriman</h3>
          {(shipment.freight_costs ?? []).length === 0 ? (
            <p className="text-xs text-[var(--text-secondary)]">Belum ada komponen biaya pengiriman.</p>
          ) : (
            <div className="overflow-x-auto rounded-xl border border-[var(--border-card)]">
              <table className="w-full min-w-[640px] text-left text-xs">
                <thead className="bg-[var(--bg-muted)]/60 text-[10px] font-bold uppercase tracking-wider text-[var(--text-secondary)]">
                  <tr>
                    <th className="px-3 py-2">Komponen</th>
                    <th className="px-3 py-2">Penanggung</th>
                    <th className="px-3 py-2">Status Bayar</th>
                    <th className="px-3 py-2 text-right">Nominal</th>
                  </tr>
                </thead>
                <tbody>
                  {(shipment.freight_costs ?? []).map((cost) => (
                    <tr key={cost.id} className="border-t border-[var(--border-card)]">
                      <td className="px-3 py-2">{labelOf(COST_TYPE_LABELS, cost.cost_type)}</td>
                      <td className="px-3 py-2">{labelOf(PAYMENT_BEARER_LABELS, cost.payment_bearer)}</td>
                      <td className="px-3 py-2">
                        {labelOf(PAYMENT_STATUS_LABELS, cost.payment_status)}
                        {cost.vendor_bill_id && (
                          <span className="mt-0.5 block text-[10px] text-[var(--text-secondary)]">Tertaut faktur ekspedisi</span>
                        )}
                      </td>
                      <td className="px-3 py-2 text-right font-semibold">{formatRupiah(toNumber(cost.amount) * toNumber(cost.exchange_rate || 1))}</td>
                    </tr>
                  ))}
                </tbody>
                <tfoot>
                  <tr className="border-t border-[var(--border-card)] bg-[var(--bg-muted)]/40 font-semibold">
                    <td className="px-3 py-2" colSpan={3}>Total Biaya</td>
                    <td className="px-3 py-2 text-right">{formatRupiah(freightTotal)}</td>
                  </tr>
                </tfoot>
              </table>
            </div>
          )}
        </section>

        {(shipment.cost_allocations ?? []).length > 0 && (
          <section>
            <h3 className="mb-2 text-xs font-bold uppercase tracking-wider text-[var(--text-secondary)]">Alokasi Landed Cost</h3>
            <div className="overflow-x-auto rounded-xl border border-[var(--border-card)]">
              <table className="w-full min-w-[640px] text-left text-xs">
                <thead className="bg-[var(--bg-muted)]/60 text-[10px] font-bold uppercase tracking-wider text-[var(--text-secondary)]">
                  <tr>
                    <th className="px-3 py-2">Item</th>
                    <th className="px-3 py-2">Metode</th>
                    <th className="px-3 py-2 text-right">Nilai Dialokasikan</th>
                    <th className="px-3 py-2">Masuk HPP</th>
                  </tr>
                </thead>
                <tbody>
                  {(shipment.cost_allocations ?? []).map((allocation) => (
                    <tr key={allocation.id} className="border-t border-[var(--border-card)]">
                      <td className="px-3 py-2">{allocation.item_name}</td>
                      <td className="px-3 py-2">{labelOf(ALLOCATION_METHOD_LABELS, allocation.allocation_method)}</td>
                      <td className="px-3 py-2 text-right">{formatRupiah(allocation.allocated_cost_amount)}</td>
                      <td className="px-3 py-2">{allocation.is_applied_to_cost_of_goods_sold ? 'Sudah masuk HPP' : 'Menunggu HPP'}</td>
                    </tr>
                  ))}
                </tbody>
              </table>
            </div>
          </section>
        )}

        {shipment.proof_of_delivery && (
          <section>
            <h3 className="mb-2 text-xs font-bold uppercase tracking-wider text-[var(--text-secondary)]">Bukti Terima</h3>
            <MetaList>
              <MetaItem label="Penerima" value={shipment.proof_of_delivery.received_by_name} />
              <MetaItem label="Hubungan" value={shipment.proof_of_delivery.recipient_relation || '-'} />
              <MetaItem label="Waktu Terima" value={formatDateTimeID(shipment.proof_of_delivery.received_at)} />
              <MetaItem label="Koordinat" value={shipment.proof_of_delivery.latitude && shipment.proof_of_delivery.longitude ? `${shipment.proof_of_delivery.latitude}, ${shipment.proof_of_delivery.longitude}` : '-'} />
            </MetaList>
            {shipment.proof_of_delivery.notes && <p className="mt-2 text-xs text-[var(--text-secondary)]">{shipment.proof_of_delivery.notes}</p>}
            {shipment.proof_of_delivery.damage_evidence_photo_url && (
              <div className="mt-3 space-y-1">
                <p className="text-[10px] font-bold uppercase tracking-wider text-[var(--text-secondary)]">Foto Bukti Kerusakan</p>
                <img
                  src={fileUrl(shipment.proof_of_delivery.damage_evidence_photo_url)}
                  alt="Foto bukti kerusakan"
                  className="h-28 w-28 rounded-xl border border-[var(--border-card)] object-cover"
                />
              </div>
            )}
            {(shipment.write_offs ?? []).length > 0 && (
              <div className="mt-3 space-y-2">
                <p className="text-[10px] font-bold uppercase tracking-wider text-[var(--text-secondary)]">Pemusnahan Stok Terkait</p>
                <div className="flex flex-wrap gap-2">
                  {(shipment.write_offs ?? []).map((wof) => (
                    <Link
                      key={wof.id}
                      to={`/waste/write-offs?search=${encodeURIComponent(wof.write_off_number)}`}
                      className="inline-flex items-center gap-1 rounded-full border border-[var(--border-card)] bg-[var(--bg-muted)]/60 px-2.5 py-1 font-mono text-[10px] font-semibold text-[var(--accent-primary)]"
                    >
                      {wof.write_off_number}
                      <span className="font-sans font-normal text-[var(--text-secondary)]">· {wof.status_label}</span>
                    </Link>
                  ))}
                </div>
              </div>
            )}
          </section>
        )}

        <PermissionGuard permission="accounting:journal:read">
          <JournalEntriesPanel documentType="SHIPMENT" documentId={shipment.id} />
        </PermissionGuard>
      </div>

      {freightOpen && (
        <FreightCostModal
          shipment={shipment}
          onClose={() => setFreightOpen(false)}
          onSaved={() => {
            setFreightOpen(false)
            onChanged()
            onToast('Biaya pengiriman berhasil ditambahkan.', 'success')
          }}
          onError={(message) => onToast(message, 'error')}
        />
      )}

      {deliverOpen && (
        <DeliverModal
          shipment={shipment}
          onClose={() => setDeliverOpen(false)}
          onSaved={() => {
            setDeliverOpen(false)
            onChanged()
            onToast('Bukti terima berhasil disimpan.', 'success')
          }}
          onError={(message) => onToast(message, 'error')}
        />
      )}

      {allocationOpen && (
        <AllocationModal
          shipment={shipment}
          onClose={() => setAllocationOpen(false)}
          onApplied={() => {
            setAllocationOpen(false)
            onChanged()
            onToast('Alokasi biaya berhasil diterapkan ke HPP.', 'success')
          }}
          onError={(message) => onToast(message, 'error')}
        />
      )}
    </Modal>
  )
}

// --- Freight cost modal -----------------------------------------------------

function FreightCostModal({
  shipment,
  onClose,
  onSaved,
  onError,
}: {
  shipment: ShipmentRow
  onClose: () => void
  onSaved: () => void
  onError: (message: string) => void
}) {
  const [costType, setCostType] = useState('BASE_FREIGHT')
  const [amount, setAmount] = useState('')
  const [bearer, setBearer] = useState('BUYER')
  const [notes, setNotes] = useState('')

  const mutation = useMutation({
    mutationFn: (payload: FreightCostInput) => deliveryApi.addFreightCost(shipment.id, payload),
    onSuccess: onSaved,
    onError: (err) => onError(extractErrorMessage(err, 'Gagal menambah biaya pengiriman')),
  })

  const submit = () => {
    mutation.mutate({
      cost_type: costType,
      amount: Number(amount) || 0,
      currency_code: 'IDR',
      exchange_rate: 1,
      payment_bearer: bearer,
      notes: notes.trim() || null,
    })
  }

  return (
    <Modal
      title="Tambah Biaya Pengiriman"
      description={`Surat jalan ${shipment.shipment_number}`}
      onClose={onClose}
      footer={
        <div className="flex justify-end gap-2">
          <Button variant="secondary" onClick={onClose}>Batal</Button>
          <Button variant="primary" disabled={mutation.isPending} onClick={submit}>Simpan Biaya</Button>
        </div>
      }
    >
      <div className="grid gap-3 sm:grid-cols-2">
        <Field label="Komponen Biaya" required>
          <SelectInput value={costType} onChange={(event) => setCostType(event.target.value)}>
            {Object.keys(COST_TYPE_LABELS).map((value) => (
              <option key={value} value={value}>{COST_TYPE_LABELS[value]}</option>
            ))}
          </SelectInput>
        </Field>
        <Field label="Nominal" required>
          <TextInput type="number" min={0} value={amount} onChange={(event) => setAmount(event.target.value)} placeholder="0" />
        </Field>
        <Field label="Penanggung Biaya" required>
          <SelectInput value={bearer} onChange={(event) => setBearer(event.target.value)}>
            {Object.keys(PAYMENT_BEARER_LABELS).map((value) => (
              <option key={value} value={value}>{PAYMENT_BEARER_LABELS[value]}</option>
            ))}
          </SelectInput>
        </Field>
        <Field label="Catatan">
          <TextInput value={notes} onChange={(event) => setNotes(event.target.value)} placeholder="Opsional" />
        </Field>
      </div>
    </Modal>
  )
}

// --- Deliver modal ----------------------------------------------------------

function DeliverModal({
  shipment,
  onClose,
  onSaved,
  onError,
}: {
  shipment: ShipmentRow
  onClose: () => void
  onSaved: () => void
  onError: (message: string) => void
}) {
  const [receivedBy, setReceivedBy] = useState('')
  const [relation, setRelation] = useState('')
  const [notes, setNotes] = useState('')
  const [damagePhoto, setDamagePhoto] = useState('')
  const [items, setItems] = useState(
    (shipment.items ?? []).map((item) => ({
      id: item.id,
      name: item.item_name,
      unit: item.unit_code,
      shipped: toNumber(item.quantity_shipped),
      received: toNumber(item.quantity_shipped),
      damaged: 0,
    })),
  )
  const anyDamaged = items.some((item) => item.damaged > 0)
  const damagePhotoMissing = anyDamaged && damagePhoto.trim() === ''

  const mutation = useMutation({
    mutationFn: () =>
      deliveryApi.deliver(shipment.id, {
        received_by_name: receivedBy.trim(),
        recipient_relation: relation.trim() || null,
        signature_image_url: null,
        photo_proof_url: null,
        damage_evidence_photo_url: damagePhoto.trim() || null,
        latitude: null,
        longitude: null,
        notes: notes.trim() || null,
        items: items.map((item) => ({ id: item.id, quantity_received: item.received, quantity_damaged: item.damaged })),
      }),
    onSuccess: onSaved,
    onError: (err) => onError(extractErrorMessage(err, 'Gagal menyimpan bukti terima')),
  })

  return (
    <Modal
      title="Catat Bukti Terima"
      description={`Penerimaan fisik untuk ${shipment.shipment_number}`}
      onClose={onClose}
      width="max-w-4xl"
      footer={
        <div className="flex justify-end gap-2">
          <Button variant="secondary" onClick={onClose}>Batal</Button>
          <Button variant="primary" disabled={mutation.isPending || receivedBy.trim() === '' || damagePhotoMissing} onClick={() => mutation.mutate()}>
            Simpan Bukti Terima
          </Button>
        </div>
      }
    >
      <div className="space-y-4">
        <div className="grid gap-3 sm:grid-cols-2">
          <Field label="Nama Penerima" required>
            <TextInput value={receivedBy} onChange={(event) => setReceivedBy(event.target.value)} placeholder="Nama lengkap penerima" />
          </Field>
          <Field label="Hubungan / Jabatan">
            <TextInput value={relation} onChange={(event) => setRelation(event.target.value)} placeholder="Contoh: Apoteker Cabang" />
          </Field>
        </div>
        <div className="overflow-x-auto rounded-xl border border-[var(--border-card)]">
          <table className="w-full min-w-[560px] text-left text-xs">
            <thead className="bg-[var(--bg-muted)]/60 text-[10px] font-bold uppercase tracking-wider text-[var(--text-secondary)]">
              <tr>
                <th className="px-3 py-2">Item</th>
                <th className="px-3 py-2 text-right">Dikirim</th>
                <th className="px-3 py-2 text-right">Diterima</th>
                <th className="px-3 py-2 text-right">Rusak</th>
              </tr>
            </thead>
            <tbody>
              {items.map((item, index) => (
                <tr key={item.id} className="border-t border-[var(--border-card)]">
                  <td className="px-3 py-2">{item.name}</td>
                  <td className="px-3 py-2 text-right">{formatQty(item.shipped)} {item.unit}</td>
                  <td className="px-3 py-2">
                    <TextInput
                      type="number"
                      min={0}
                      value={item.received}
                      onChange={(event) =>
                        setItems((current) =>
                          current.map((row, i) => (i === index ? { ...row, received: Number(event.target.value) || 0 } : row)),
                        )
                      }
                    />
                  </td>
                  <td className="px-3 py-2">
                    <TextInput
                      type="number"
                      min={0}
                      value={item.damaged}
                      onChange={(event) =>
                        setItems((current) =>
                          current.map((row, i) => (i === index ? { ...row, damaged: Number(event.target.value) || 0 } : row)),
                        )
                      }
                    />
                  </td>
                </tr>
              ))}
            </tbody>
          </table>
        </div>
        <Field label="Catatan Penerimaan">
          <TextArea rows={2} value={notes} onChange={(event) => setNotes(event.target.value)} placeholder="Kondisi barang saat diterima..." />
        </Field>
        {anyDamaged && (
          <Alert tone="warning">
            Terdapat barang rusak. Foto bukti kerusakan wajib diunggah, dan sistem akan otomatis membuat dokumen
            pemusnahan stok di lokasi tujuan.
          </Alert>
        )}
        <EvidencePhotoUploader
          label="Foto Bukti Kerusakan"
          value={damagePhoto}
          onChange={setDamagePhoto}
          required={anyDamaged}
          hint={anyDamaged ? 'Unggah foto barang rusak (JPG/PNG/WEBP, maks. 5MB).' : 'Opsional bila tidak ada barang rusak.'}
        />
      </div>
    </Modal>
  )
}

// --- Allocation modal -------------------------------------------------------

function AllocationModal({
  shipment,
  onClose,
  onApplied,
  onError,
}: {
  shipment: ShipmentRow
  onClose: () => void
  onApplied: () => void
  onError: (message: string) => void
}) {
  const [method, setMethod] = useState('BY_QUANTITY')
  const [preview, setPreview] = useState<AllocationResult | null>(null)

  const freightCosts = shipment.freight_costs ?? []
  const freightAmount = freightCosts.reduce((total, cost) => total + toNumber(cost.amount) * toNumber(cost.exchange_rate || 1), 0)
  const payload = {
    method,
    freight_amount: freightAmount,
    freight_cost_ids: freightCosts.map((cost) => cost.id),
  }

  const previewMutation = useMutation({
    mutationFn: () => deliveryApi.previewAllocation(shipment.id, payload),
    onSuccess: (data) => setPreview(data),
    onError: (err) => onError(extractErrorMessage(err, 'Gagal menghitung pratinjau alokasi')),
  })

  const applyMutation = useMutation({
    mutationFn: () => deliveryApi.applyAllocation(shipment.id, payload),
    onSuccess: onApplied,
    onError: (err) => onError(extractErrorMessage(err, 'Gagal menerapkan alokasi biaya')),
  })

  return (
    <Modal
      title="Alokasi Ongkos Kirim"
      description={`Distribusikan ${formatRupiah(freightAmount)} ke nilai persediaan ${shipment.shipment_number}`}
      onClose={onClose}
      width="max-w-4xl"
      footer={
        <div className="flex justify-end gap-2">
          <Button variant="secondary" onClick={onClose}>Tutup</Button>
          <Button variant="secondary" disabled={previewMutation.isPending} onClick={() => previewMutation.mutate()}>
            Hitung Pratinjau
          </Button>
          <Button variant="primary" disabled={applyMutation.isPending || !preview} onClick={() => applyMutation.mutate()}>
            Terapkan ke HPP
          </Button>
        </div>
      }
    >
      <div className="space-y-4">
        <Field label="Metode Alokasi" required>
          <SelectInput value={method} onChange={(event) => { setMethod(event.target.value); setPreview(null) }}>
            {Object.keys(ALLOCATION_METHOD_LABELS).map((value) => (
              <option key={value} value={value}>{ALLOCATION_METHOD_LABELS[value]}</option>
            ))}
          </SelectInput>
        </Field>
        {preview ? (
          <div className="overflow-x-auto rounded-xl border border-[var(--border-card)]">
            <table className="w-full min-w-[640px] text-left text-xs">
              <thead className="bg-[var(--bg-muted)]/60 text-[10px] font-bold uppercase tracking-wider text-[var(--text-secondary)]">
                <tr>
                  <th className="px-3 py-2">Item</th>
                  <th className="px-3 py-2 text-right">Porsi</th>
                  <th className="px-3 py-2 text-right">Nilai Dialokasikan</th>
                  <th className="px-3 py-2 text-right">Kenaikan HPP / Satuan</th>
                </tr>
              </thead>
              <tbody>
                {preview.lines.map((line) => (
                  <tr key={line.shipment_item_id} className="border-t border-[var(--border-card)]">
                    <td className="px-3 py-2">{line.item_name}</td>
                    <td className="px-3 py-2 text-right">{formatPct(line.portion_percent)}</td>
                    <td className="px-3 py-2 text-right">{formatRupiah(line.allocated_cost_amount)}</td>
                    <td className="px-3 py-2 text-right">{formatRupiah(line.unit_cost_increase)}</td>
                  </tr>
                ))}
              </tbody>
              <tfoot>
                <tr className="border-t border-[var(--border-card)] bg-[var(--bg-muted)]/40 font-semibold">
                  <td className="px-3 py-2" colSpan={2}>Total</td>
                  <td className="px-3 py-2 text-right">{formatRupiah(preview.freight_amount)}</td>
                  <td className="px-3 py-2" />
                </tr>
              </tfoot>
            </table>
          </div>
        ) : (
          <p className="text-xs text-[var(--text-secondary)]">Pilih metode lalu tekan Hitung Pratinjau untuk melihat distribusi biaya sebelum diterapkan.</p>
        )}
      </div>
    </Modal>
  )
}

// --- Create modal -----------------------------------------------------------

type ShipmentScope = 'INTERNAL_TRANSFER' | 'EXTERNAL_INBOUND' | 'EXTERNAL_OUTBOUND'

interface DraftShipmentItem extends ShipmentItemInput {
  item_code: string
  item_name: string
  unit_code: string
  batch_number: string | null
  expiry_date: string | null
  quantity_reference: number
  remaining_quantity: number
}

function scopeOfReference(referenceType: string): ShipmentScope {
  if (referenceType === 'STOCK_TRANSFER') return 'INTERNAL_TRANSFER'
  if (referenceType === 'PURCHASE_ORDER' || referenceType === 'GOODS_RECEIPT') return 'EXTERNAL_INBOUND'
  return 'EXTERNAL_OUTBOUND'
}

function referenceKeyOf(reference: { reference_type: string; id: string }): string {
  return `${reference.reference_type}:${reference.id}`
}

function referenceToOption(reference: DeliveryReferenceOption): DocumentSelectOption<DeliveryReferenceOption> {
  const route =
    reference.source_outlet_name && reference.target_outlet_name
      ? `${reference.source_outlet_name} → ${reference.target_outlet_name}`
      : reference.vendor_name
        ? `${reference.vendor_name} → ${reference.target_outlet_name ?? reference.outlet_name}`
        : reference.partner_name
          ? `${reference.outlet_name} → ${reference.partner_name}`
          : reference.outlet_name
  const scope = reference.inferred_shipment_scope ?? scopeOfReference(reference.reference_type)
  return {
    id: referenceKeyOf(reference),
    documentNumber: reference.document_number ?? reference.number,
    documentTypeLabel: reference.reference_type_label ?? labelOf(REFERENCE_TYPE_LABELS, reference.reference_type),
    documentTypeTone: scope === 'INTERNAL_TRANSFER' ? 'info' : scope === 'EXTERNAL_INBOUND' ? 'success' : 'warning',
    statusLabel: reference.status_label ?? reference.status.replaceAll('_', ' '),
    statusTone:
      reference.status === 'APPROVED' || reference.status === 'RECEIVED' || reference.status === 'INSPECTED'
        ? 'success'
        : reference.status === 'PARTIALLY_RECEIVED' || reference.status === 'RETURNED_PARTIAL'
          ? 'warning'
          : 'neutral',
    partyOrRoute: route,
    documentDate: reference.document_date,
    itemCount: reference.item_count ?? null,
    totalAmount: reference.total_amount ?? null,
    subtitleNote: scope === 'INTERNAL_TRANSFER' ? 'Transfer Internal' : scope === 'EXTERNAL_INBOUND' ? 'Masuk dari Vendor' : 'Keluar ke Eksternal',
    raw: reference,
  }
}

function CreateShipmentModal({
  options,
  initialReferenceKey = '',
  initialScope,
  onClose,
  onCreated,
  onError,
}: {
  options: DeliveryOptions
  initialReferenceKey?: string
  initialScope?: string
  onClose: () => void
  onCreated: () => void
  onError: (message: string) => void
}) {
  const defaultScope: ShipmentScope = initialReferenceKey
    ? scopeOfReference(initialReferenceKey.split(':')[0])
    : initialScope === 'EXTERNAL_INBOUND' || initialScope === 'EXTERNAL_OUTBOUND'
      ? initialScope
      : 'INTERNAL_TRANSFER'

  const [scope, setScope] = useState<ShipmentScope>(defaultScope)
  const [selectedReferenceOption, setSelectedReferenceOption] =
    useState<DocumentSelectOption<DeliveryReferenceOption> | null>(null)
  const [manualMode, setManualMode] = useState(false)
  const [manualKind, setManualKind] = useState<'ITEM' | 'DEVICE'>('ITEM')
  const [manualItem, setManualItem] = useState<SearchItem | null>(null)
  const [manualDevice, setManualDevice] = useState<Device | null>(null)
  const [manualQuantity, setManualQuantity] = useState('1')
  const [selectedCourier, setSelectedCourier] = useState<Courier | null>(null)
  const [companyId, setCompanyId] = useState<number | ''>(options.companies[0]?.id ?? '')
  const [sourceOutletId, setSourceOutletId] = useState<number | ''>('')
  const [targetOutletId, setTargetOutletId] = useState<number | ''>('')
  const [originAddress, setOriginAddress] = useState('')
  const [destinationAddress, setDestinationAddress] = useState('')
  const [vendorId, setVendorId] = useState<number | null>(null)
  const [vendorName, setVendorName] = useState('')
  const [externalPartyName, setExternalPartyName] = useState('')
  const [externalPartyAddress, setExternalPartyAddress] = useState('')
  const [externalPartyPhone, setExternalPartyPhone] = useState('')
  const [driverName, setDriverName] = useState('')
  const [driverPhone, setDriverPhone] = useState('')
  const [vehiclePlate, setVehiclePlate] = useState('')
  const [vehicleType, setVehicleType] = useState('')
  const [trackingNumber, setTrackingNumber] = useState('')
  const [estimatedArrival, setEstimatedArrival] = useState('')
  const [totalPackages, setTotalPackages] = useState('1')
  const [notes, setNotes] = useState('')
  const [freightAmount, setFreightAmount] = useState('')
  const [startAction, setStartAction] = useState<'DRAFT' | 'MANIFESTED' | 'IN_TRANSIT'>('DRAFT')
  const [items, setItems] = useState<DraftShipmentItem[]>([])

  const fetchReferences = async (query: string) => {
    const rows = await deliveryApi.searchReferences('ALL', query, 15)
    return rows.map(referenceToOption)
  }

  // Saat halaman dibuka lewat tautan dokumen (mis. dari transfer atau PO),
  // pilih referensi secara otomatis begitu opsi selesai dimuat.
  useEffect(() => {
    if (!initialReferenceKey || selectedReferenceOption) return
    const found = options.references.find((reference) => referenceKeyOf(reference) === initialReferenceKey)
    if (!found) return
    setSelectedReferenceOption(referenceToOption(found))
    setScope((found.inferred_shipment_scope as ShipmentScope) ?? scopeOfReference(found.reference_type))
  }, [initialReferenceKey, options.references, selectedReferenceOption])

  const selectedReference = selectedReferenceOption?.raw ?? null

  const referenceDetailQuery = useQuery({
    queryKey: ['delivery-reference-detail', selectedReference?.reference_type, selectedReference?.id],
    queryFn: () => deliveryApi.getReferenceDetail(selectedReference?.reference_type as string, selectedReference?.id as string),
    enabled: Boolean(selectedReference),
  })

  const outletAddress = (id: number | null | undefined): string => {
    if (!id) return ''
    const outlet = options.outlets.find((item) => item.id === id)
    return outlet?.address || outlet?.city || outlet?.name || ''
  }

  useEffect(() => {
    const detail = referenceDetailQuery.data
    if (!detail) return
    if (detail.company_id) setCompanyId(detail.company_id)
    setItems(
      detail.items
        .filter((item) => {
          if (item.item_type !== 'DEVICE') return true
          // Unit perangkat yang sudah tercakup surat jalan aktif tidak boleh
          // ditawarkan ulang pada surat jalan baru.
          return toNumber(item.remaining_quantity) > 0
        })
        .map<DraftShipmentItem>((item) => {
          const remaining = toNumber(item.remaining_quantity)
          const isDevice = item.item_type === 'DEVICE'
          const lockedDevice = isDevice && item.device_id != null
          const itemName = item.item_name || item.device_name || (isDevice ? 'Perangkat' : '')
          return {
            item_type: item.item_type,
            product_id: item.product_id,
            ingredient_id: item.ingredient_id,
            device_id: item.device_id ?? null,
            device_type: item.device_type ?? null,
            device_name: item.device_name ?? (isDevice ? itemName : null),
            serial_number: item.serial_number ?? item.device_serial_number ?? null,
            unit_id: item.unit_id,
            batch_id: item.batch_id,
            quantity_shipped: lockedDevice ? 1 : remaining > 0 ? remaining : toNumber(item.quantity_reference),
            unit_value_amount: toNumber(item.unit_value_amount),
            weight_gram: toNumber(item.weight_gram),
            volume_cubic_centimeter: toNumber(item.volume_cubic_centimeter),
            item_code: item.item_code || (isDevice ? 'DEV' : ''),
            item_name: itemName,
            unit_code: item.unit_code || (isDevice ? 'PCS' : ''),
            batch_number: item.batch_number,
            expiry_date: item.expiry_date,
            quantity_reference: toNumber(item.quantity_reference),
            remaining_quantity: remaining,
          }
        }),
    )
    if (scope === 'INTERNAL_TRANSFER') {
      setSourceOutletId(detail.source_outlet_id ?? '')
      setTargetOutletId(detail.target_outlet_id ?? '')
      setOriginAddress(outletAddress(detail.source_outlet_id))
      setDestinationAddress(outletAddress(detail.target_outlet_id))
    } else if (scope === 'EXTERNAL_INBOUND') {
      setSourceOutletId('')
      setTargetOutletId(detail.target_outlet_id ?? '')
      setOriginAddress(detail.partner_address || detail.partner_name || '')
      setDestinationAddress(outletAddress(detail.target_outlet_id))
      setVendorId(detail.vendor_id ?? null)
      setVendorName(detail.vendor_name || detail.partner_name || '')
      setExternalPartyName(detail.partner_name || '')
      setExternalPartyAddress(detail.partner_address || '')
      setExternalPartyPhone(detail.partner_phone || '')
    } else {
      setSourceOutletId(detail.source_outlet_id ?? '')
      setTargetOutletId('')
      setOriginAddress(outletAddress(detail.source_outlet_id))
      setDestinationAddress(detail.partner_address || detail.partner_name || '')
      setVendorId(detail.vendor_id ?? null)
      setVendorName(detail.vendor_name || detail.partner_name || '')
      setExternalPartyName(detail.partner_name || '')
      setExternalPartyAddress(detail.partner_address || '')
      setExternalPartyPhone(detail.partner_phone || '')
    }
  }, [referenceDetailQuery.data, scope])

  useEffect(() => {
    if (!selectedCourier || selectedCourier.courier_type !== 'INTERNAL') return
    setDriverName(selectedCourier.driver_name ?? '')
    setDriverPhone(selectedCourier.driver_phone ?? '')
    setVehiclePlate(selectedCourier.vehicle_plate_number ?? '')
    setVehicleType(selectedCourier.vehicle_type ?? '')
  }, [selectedCourier])

  const handleSelectReference = (option: DocumentSelectOption<DeliveryReferenceOption> | null) => {
    setSelectedReferenceOption(option)
    setManualMode(false)
    setItems([])
    if (!option) return
    const inferred = option.raw.inferred_shipment_scope as ShipmentScope | undefined
    setScope(inferred ?? scopeOfReference(option.raw.reference_type))
  }

  const handleSelectManual = () => {
    setSelectedReferenceOption(null)
    setManualMode(true)
    setItems([])
    setVendorId(null)
    setVendorName('')
  }

  const manualOutletId =
    Number(sourceOutletId) || Number(targetOutletId) || options.central_warehouse?.id || options.outlets[0]?.id || ''

  const addManualItem = () => {
    if (manualKind === 'DEVICE') {
      const device = manualDevice
      if (!device) {
        onError('Pilih unit perangkat terlebih dahulu.')
        return
      }
      if (items.some((row) => row.item_type === 'DEVICE' && row.device_id === device.id)) {
        onError('Unit perangkat tersebut sudah ditambahkan pada surat jalan ini.')
        return
      }
      const deviceName = device.device_name || 'Perangkat'
      setItems((current) => [
        ...current,
        {
          item_type: 'DEVICE',
          product_id: null,
          ingredient_id: null,
          device_id: device.id,
          device_type: device.device_type,
          device_name: deviceName,
          serial_number: device.serial_number,
          unit_id: 0,
          batch_id: null,
          quantity_shipped: 1,
          unit_value_amount: 0,
          weight_gram: 0,
          volume_cubic_centimeter: 0,
          item_code: device.device_code || 'DEV',
          item_name: deviceName,
          unit_code: 'PCS',
          batch_number: null,
          expiry_date: null,
          quantity_reference: 1,
          remaining_quantity: 1,
        },
      ])
      setManualDevice(null)
      return
    }
    if (!manualItem) return
    const quantity = Number(manualQuantity)
    if (!Number.isFinite(quantity) || quantity <= 0) {
      onError('Kuantitas barang manual harus lebih dari 0.')
      return
    }
    setItems((current) => [
      ...current,
      {
        item_type: manualItem.item_type,
        product_id: manualItem.product_id,
        ingredient_id: manualItem.ingredient_id,
        unit_id: manualItem.unit_id,
        batch_id: null,
        quantity_shipped: quantity,
        unit_value_amount: 0,
        weight_gram: 0,
        volume_cubic_centimeter: 0,
        item_code: manualItem.item_code,
        item_name: manualItem.item_name,
        unit_code: manualItem.unit_code,
        batch_number: null,
        expiry_date: null,
        quantity_reference: quantity,
        remaining_quantity: quantity,
      },
    ])
    setManualItem(null)
    setManualQuantity('1')
  }

  const removeItem = (index: number) => {
    setItems((current) => current.filter((_, i) => i !== index))
  }

  const changeScope = (nextScope: ShipmentScope) => {
    setScope(nextScope)
    setSelectedReferenceOption(null)
    setManualMode(false)
    setItems([])
    setSourceOutletId('')
    setTargetOutletId('')
    setOriginAddress('')
    setDestinationAddress('')
    setVendorId(null)
    setVendorName('')
    setExternalPartyName('')
    setExternalPartyAddress('')
    setExternalPartyPhone('')
  }

  const updateItemQuantity = (index: number, value: number) => {
    setItems((current) =>
      current.map((row, i) => {
        if (i !== index) return row
        if (row.device_id != null) return { ...row, quantity_shipped: 1 }
        return { ...row, quantity_shipped: value }
      }),
    )
  }

  const mutation = useMutation({
    mutationFn: async ({ payload, action }: { payload: ShipmentInput; action: 'DRAFT' | 'MANIFESTED' | 'IN_TRANSIT' }) => {
      const created = await deliveryApi.createShipment(payload)
      if (action === 'MANIFESTED' || action === 'IN_TRANSIT') {
        await deliveryApi.manifest(created.id)
      }
      if (action === 'IN_TRANSIT') {
        await deliveryApi.dispatch(created.id)
      }
      return created
    },
    onSuccess: onCreated,
    onError: (err) => onError(extractErrorMessage(err, 'Gagal membuat surat jalan')),
  })

  const submit = () => {
    if (!manualMode && !selectedReference) {
      onError('Pilih dokumen referensi atau mode input manual terlebih dahulu.')
      return
    }
    if (!selectedCourier || !companyId) {
      onError('Perusahaan dan kurir wajib dipilih.')
      return
    }
    if (scope === 'INTERNAL_TRANSFER' && (!sourceOutletId || !targetOutletId)) {
      onError('Cabang asal dan tujuan transfer wajib terisi dari dokumen transfer.')
      return
    }
    if (scope === 'INTERNAL_TRANSFER' && sourceOutletId === targetOutletId) {
      onError('Cabang asal dan tujuan transfer tidak boleh sama.')
      return
    }
    if (scope === 'EXTERNAL_INBOUND' && !targetOutletId) {
      onError('Cabang tujuan pengiriman masuk wajib terisi.')
      return
    }
    if (scope === 'EXTERNAL_INBOUND' && !vendorId) {
      onError('Vendor asal pengiriman masuk wajib dipilih.')
      return
    }
    if (scope === 'EXTERNAL_OUTBOUND') {
      if (!sourceOutletId) {
        onError('Cabang asal pengiriman keluar wajib terisi.')
        return
      }
      if (!externalPartyName.trim() || !externalPartyAddress.trim()) {
        onError('Nama dan alamat penerima eksternal wajib diisi.')
        return
      }
    }
    if (items.length === 0 || items.every((item) => item.quantity_shipped <= 0)) {
      onError('Surat jalan minimal memiliki satu item dengan kuantitas kirim.')
      return
    }
    const payload: ShipmentInput = {
      reference_type: manualMode ? 'MANUAL' : (selectedReference as DeliveryReferenceOption).reference_type,
      reference_id: manualMode ? '' : (selectedReference as DeliveryReferenceOption).id,
      shipment_scope: scope,
      courier_id: selectedCourier.id,
      company_id: Number(companyId),
      driver_name: driverName.trim() || null,
      driver_phone: driverPhone.trim() || null,
      vehicle_plate_number: vehiclePlate.trim() || null,
      vehicle_type: vehicleType.trim() || null,
      source_outlet_id: scope === 'EXTERNAL_INBOUND' || sourceOutletId === '' ? null : Number(sourceOutletId),
      target_outlet_id: scope === 'EXTERNAL_OUTBOUND' || targetOutletId === '' ? null : Number(targetOutletId),
      vendor_id: vendorId,
      external_party_name: externalPartyName.trim() || null,
      external_party_address: externalPartyAddress.trim() || null,
      external_party_phone: externalPartyPhone.trim() || null,
      origin_address: originAddress.trim(),
      origin_city: null,
      destination_address: destinationAddress.trim(),
      destination_city: null,
      estimated_arrival_at: estimatedArrival || null,
      total_packages: Number(totalPackages) || 1,
      tracking_number: trackingNumber.trim() || null,
      notes: notes.trim() || null,
      items: items.map((item) => ({
        item_type: item.item_type,
        product_id: item.product_id,
        ingredient_id: item.ingredient_id,
        device_id: item.device_id ?? null,
        device_type: item.device_type ?? null,
        device_name: item.device_name ?? null,
        serial_number: item.serial_number ?? null,
        unit_id: item.unit_id,
        batch_id: item.batch_id,
        quantity_shipped: item.quantity_shipped,
        unit_value_amount: item.unit_value_amount,
        weight_gram: item.weight_gram,
        volume_cubic_centimeter: item.volume_cubic_centimeter,
      })),
      freight_costs:
        freightAmount && Number(freightAmount) > 0
          ? [{ cost_type: 'BASE_FREIGHT', amount: Number(freightAmount), currency_code: 'IDR', exchange_rate: 1, payment_bearer: 'BUYER', notes: null }]
          : [],
    }
    mutation.mutate({ payload, action: startAction })
  }

  return (
    <Modal
      title="Buat Surat Jalan"
      description="Pilih cakupan pengiriman lalu dokumen referensi; rincian barang, asal, dan tujuan terisi otomatis."
      onClose={onClose}
      width="max-w-6xl"
      footer={
        <div className="flex flex-wrap justify-end gap-2">
          <Button variant="secondary" onClick={onClose}>Batal</Button>
          <Button variant="primary" disabled={mutation.isPending} onClick={submit}>
            {mutation.isPending ? 'Memproses...' : startAction === 'DRAFT' ? 'Simpan Draf' : startAction === 'MANIFESTED' ? 'Simpan & Manifest' : 'Simpan & Berangkatkan'}
          </Button>
        </div>
      }
    >
      <div className="space-y-4">
        <div className="grid gap-3 md:grid-cols-2">
          <Field label="Cakupan Pengiriman" required>
            <SelectInput
              value={scope}
              disabled={Boolean(selectedReferenceOption)}
              onChange={(event) => changeScope(event.target.value as ShipmentScope)}
            >
              <option value="INTERNAL_TRANSFER">Transfer Internal Antar-Cabang</option>
              <option value="EXTERNAL_INBOUND">Masuk dari Vendor (Inbound)</option>
              <option value="EXTERNAL_OUTBOUND">Keluar ke Pihak Eksternal (Outbound)</option>
            </SelectInput>
          </Field>
          <Field label="Status Awal">
            <SelectInput value={startAction} onChange={(event) => setStartAction(event.target.value as 'DRAFT' | 'MANIFESTED' | 'IN_TRANSIT')}>
              <option value="DRAFT">Draf Surat Jalan</option>
              <option value="MANIFESTED">Siap Kirim (Manifest)</option>
              <option value="IN_TRANSIT">Langsung Berangkat (Dalam Perjalanan)</option>
            </SelectInput>
          </Field>
          <div className="md:col-span-2">
            <Field label="Dokumen Referensi" required={!manualMode}>
              <DebouncedDocumentSelect
                value={selectedReferenceOption}
                onChange={handleSelectReference}
                fetcher={fetchReferences}
                queryKeyPrefix={['delivery-references']}
                ariaLabel="Cari dokumen referensi pengiriman"
                placeholder="Cari nomor transfer, PO, GRN, atau nota debit..."
                manualOptionLabel="Tanpa Dokumen Referensi (Input Manual)"
                manualOptionDescription="Isi rute pengiriman dan tambahkan barang secara manual"
                isManualSelected={manualMode}
                onSelectManual={handleSelectManual}
                emptyTitle="Dokumen referensi tidak ditemukan"
                emptyDescription="Hanya dokumen yang siap dikirim (transfer disetujui, PO/GRN terposting, atau nota debit terbit) yang tampil."
              />
            </Field>
          </div>
          <Field label="Kurir" required>
            <DebouncedCourierSelect
              value={selectedCourier}
              onChange={setSelectedCourier}
              placeholder="Cari nama kurir, pengemudi, atau nomor polisi..."
              ariaLabel="Pilih kurir surat jalan"
              testId="shipment-courier-select"
            />
          </Field>
          <Field label={scope === 'EXTERNAL_INBOUND' ? 'PT Pembeli / Penerima' : 'PT Pengirim'} required>
            <SelectInput value={companyId} onChange={(event) => setCompanyId(event.target.value === '' ? '' : Number(event.target.value))}>
              <option value="">Pilih PT</option>
              {options.companies.map((company) => (
                <option key={company.id} value={company.id}>{company.name}</option>
              ))}
            </SelectInput>
          </Field>
          {scope === 'INTERNAL_TRANSFER' && (
            <>
              <Field label="Cabang Asal" required>
                {manualMode ? (
                  <DebouncedOutletSelect
                    valueId={sourceOutletId}
                    onChange={(outlet) => {
                      setSourceOutletId(outlet?.id ?? '')
                      setOriginAddress(outlet ? outlet.address || outlet.region_name || outlet.name : '')
                    }}
                    placeholder="Pilih cabang asal"
                    ariaLabel="Pilih cabang asal transfer manual"
                    testId="shipment-source-outlet-select"
                  />
                ) : (
                  <TextInput value={options.outlets.find((outlet) => outlet.id === sourceOutletId)?.name ?? ''} readOnly disabled />
                )}
              </Field>
              <Field label="Cabang Tujuan" required>
                {manualMode ? (
                  <DebouncedOutletSelect
                    valueId={targetOutletId}
                    onChange={(outlet) => {
                      setTargetOutletId(outlet?.id ?? '')
                      setDestinationAddress(outlet ? outlet.address || outlet.region_name || outlet.name : '')
                    }}
                    placeholder="Pilih cabang tujuan"
                    ariaLabel="Pilih cabang tujuan transfer manual"
                    testId="shipment-target-outlet-select"
                  />
                ) : (
                  <TextInput value={options.outlets.find((outlet) => outlet.id === targetOutletId)?.name ?? ''} readOnly disabled />
                )}
              </Field>
            </>
          )}
          {scope === 'EXTERNAL_INBOUND' && (
            <>
              <Field label="Vendor Asal" required={manualMode}>
                {manualMode ? (
                  <DebouncedVendorSelect
                    valueId={vendorId}
                    onChange={(vendor) => {
                      setVendorId(vendor?.id ?? null)
                      setVendorName(vendor?.name ?? '')
                    }}
                    placeholder="Pilih vendor asal"
                    ariaLabel="Pilih vendor asal pengiriman masuk"
                    testId="shipment-vendor-select"
                  />
                ) : (
                  <TextInput value={vendorName} readOnly disabled placeholder="Terisi dari dokumen pembelian" />
                )}
              </Field>
              <Field label="Cabang Tujuan" required>
                {manualMode ? (
                  <DebouncedOutletSelect
                    valueId={targetOutletId}
                    onChange={(outlet) => {
                      setTargetOutletId(outlet?.id ?? '')
                      setDestinationAddress(outlet ? outlet.address || outlet.region_name || outlet.name : '')
                    }}
                    placeholder="Pilih cabang tujuan"
                    ariaLabel="Pilih cabang tujuan pengiriman masuk"
                    testId="shipment-target-outlet-select"
                  />
                ) : (
                  <TextInput value={options.outlets.find((outlet) => outlet.id === targetOutletId)?.name ?? ''} readOnly disabled />
                )}
              </Field>
            </>
          )}
          {scope === 'EXTERNAL_OUTBOUND' && (
            <>
              <Field label="Cabang Asal" required>
                {manualMode ? (
                  <DebouncedOutletSelect
                    valueId={sourceOutletId}
                    onChange={(outlet) => {
                      setSourceOutletId(outlet?.id ?? '')
                      setOriginAddress(outlet ? outlet.address || outlet.region_name || outlet.name : '')
                    }}
                    placeholder="Pilih cabang asal"
                    ariaLabel="Pilih cabang asal pengiriman keluar"
                    testId="shipment-source-outlet-select"
                  />
                ) : (
                  <TextInput value={options.outlets.find((outlet) => outlet.id === sourceOutletId)?.name ?? ''} readOnly disabled />
                )}
              </Field>
              <Field label="Nama Penerima Eksternal" required>
                <TextInput value={externalPartyName} onChange={(event) => setExternalPartyName(event.target.value)} placeholder="Nama penerima / vendor" />
              </Field>
              <Field label="Alamat Penerima" required>
                <TextInput value={externalPartyAddress} onChange={(event) => setExternalPartyAddress(event.target.value)} placeholder="Alamat tujuan pengiriman" />
              </Field>
              <Field label="Telepon Penerima">
                <TextInput value={externalPartyPhone} onChange={(event) => setExternalPartyPhone(event.target.value)} placeholder="Opsional" />
              </Field>
            </>
          )}
          <Field label="Alamat Asal" required>
            <TextInput value={originAddress} onChange={(event) => setOriginAddress(event.target.value)} />
          </Field>
          <Field label="Alamat Tujuan" required>
            <TextInput value={destinationAddress} onChange={(event) => setDestinationAddress(event.target.value)} />
          </Field>
          <Field label="Rencana Tiba">
            <TextInput type="date" value={estimatedArrival} onChange={(event) => setEstimatedArrival(event.target.value)} />
          </Field>
          <Field label="Jumlah Koli">
            <TextInput type="number" min={1} value={totalPackages} onChange={(event) => setTotalPackages(event.target.value)} />
          </Field>
          <Field label="Ongkos Kirim Awal">
            <TextInput type="number" min={0} value={freightAmount} onChange={(event) => setFreightAmount(event.target.value)} placeholder="0" />
          </Field>
          <Field label="Nomor Lacak">
            <TextInput value={trackingNumber} onChange={(event) => setTrackingNumber(event.target.value)} />
          </Field>
          <Field label="Nama Pengemudi">
            <TextInput value={driverName} onChange={(event) => setDriverName(event.target.value)} placeholder={selectedCourier?.courier_type === 'INTERNAL' ? 'Terisi dari armada internal' : 'Opsional'} />
          </Field>
          <Field label="Telepon Pengemudi">
            <TextInput value={driverPhone} onChange={(event) => setDriverPhone(event.target.value)} />
          </Field>
          <Field label="Nomor Polisi">
            <TextInput value={vehiclePlate} onChange={(event) => setVehiclePlate(event.target.value)} />
          </Field>
          <Field label="Jenis Kendaraan">
            <TextInput value={vehicleType} onChange={(event) => setVehicleType(event.target.value)} />
          </Field>
          <Field label="Catatan">
            <TextInput value={notes} onChange={(event) => setNotes(event.target.value)} placeholder="Opsional" />
          </Field>
        </div>

        <section>
          <div className="mb-2 flex items-center justify-between">
            <h3 className="text-xs font-bold uppercase tracking-wider text-[var(--text-secondary)]">Rincian Barang</h3>
            {selectedReference && (
              <div className="flex flex-wrap gap-2">
                <Badge tone="info">{selectedReference.number}</Badge>
                <Badge tone="neutral">{labelOf(REFERENCE_TYPE_LABELS, selectedReference.reference_type)}</Badge>
                <Badge tone="neutral">{selectedReference.status.replaceAll('_', ' ')}</Badge>
              </div>
            )}
          </div>
          {manualMode && !selectedReference && (
            <div className="mb-3 rounded-xl border border-dashed border-[var(--border-card)] bg-[var(--bg-muted)]/30 p-3">
              <div className="grid items-end gap-3 md:grid-cols-2 lg:grid-cols-[180px_minmax(0,1fr)_140px_auto]">
                <Field label="Jenis Item Manual">
                  <SelectInput
                    value={manualKind}
                    onChange={(event) => {
                      setManualKind(event.target.value as 'ITEM' | 'DEVICE')
                      setManualItem(null)
                      setManualDevice(null)
                      setManualQuantity('1')
                    }}
                  >
                    <option value="ITEM">Produk / Bahan Baku</option>
                    <option value="DEVICE">Unit Perangkat</option>
                  </SelectInput>
                </Field>
                {manualKind === 'DEVICE' ? (
                  <Field label="Unit Perangkat">
                    <DebouncedDeviceSelect
                      value={manualDevice}
                      onChange={setManualDevice}
                      outletId={sourceOutletId}
                      operationalStatus="AVAILABLE"
                      excludeDeviceIds={items.filter((item) => item.item_type === 'DEVICE').map((item) => item.device_id)}
                      ariaLabel="Pilih unit perangkat untuk surat jalan manual"
                      testId="shipment-manual-device-select"
                    />
                  </Field>
                ) : (
                  <Field label="Tambah Barang Manual">
                    <DebouncedItemSelect
                      outletId={manualOutletId}
                      value={manualItem}
                      onChange={setManualItem}
                      ariaLabel="Cari barang untuk surat jalan manual"
                      placeholder="Cari nama atau kode barang..."
                    />
                  </Field>
                )}
                <Field label="Kuantitas">
                  <TextInput
                    type="number"
                    min={0}
                    step="any"
                    value={manualKind === 'DEVICE' ? '1' : manualQuantity}
                    disabled={manualKind === 'DEVICE'}
                    onChange={(event) => setManualQuantity(event.target.value)}
                  />
                </Field>
                <Button
                  type="button"
                  variant="secondary"
                  disabled={manualKind === 'DEVICE' ? !manualDevice : !manualItem}
                  onClick={addManualItem}
                >
                  <Plus className="h-3.5 w-3.5" />
                  Tambah Barang
                </Button>
              </div>
            </div>
          )}
          {referenceDetailQuery.isLoading ? (
            <LoadingBlock label="Memuat rincian referensi..." />
          ) : !selectedReference && !manualMode ? (
            <p className="text-xs text-[var(--text-secondary)]">Pilih dokumen referensi untuk memuat rincian barang.</p>
          ) : items.length === 0 ? (
            <p className="text-xs text-[var(--text-secondary)]">
              {manualMode
                ? 'Belum ada barang manual. Cari dan tambahkan barang di atas.'
                : 'Dokumen referensi tidak memiliki sisa barang yang dapat dikirim.'}
            </p>
          ) : (
            <div className="overflow-x-auto rounded-xl border border-[var(--border-card)]">
              <table className="w-full min-w-[980px] text-left text-xs">
                <thead className="bg-[var(--bg-muted)]/60 text-[10px] font-bold uppercase tracking-wider text-[var(--text-secondary)]">
                  <tr>
                    <th className="px-3 py-2">Barang</th>
                    <th className="px-3 py-2">Batch / Kedaluwarsa</th>
                    <th className="px-3 py-2">Satuan</th>
                    <th className="px-3 py-2 text-right">Referensi</th>
                    <th className="px-3 py-2 text-right">Sudah Dikirim</th>
                    <th className="px-3 py-2 text-right">Sisa</th>
                    <th className="px-3 py-2 text-right">Qty Kirim</th>
                    <th className="px-3 py-2 text-right">Berat / Volume</th>
                    <th className="px-3 py-2 text-right">Harga Satuan</th>
                    <th className="px-3 py-2 text-right">Subtotal</th>
                    {manualMode && <th className="px-3 py-2 text-right">Aksi</th>}
                  </tr>
                </thead>
                <tbody>
                  {items.map((item, index) => (
                    <tr key={`${item.item_type}-${item.product_id ?? item.ingredient_id}-${index}`} className="border-t border-[var(--border-card)]">
                      <td className="px-3 py-2">
                        <span className="font-semibold text-[var(--text-primary)]">{item.item_name}</span>
                        <span className="mt-0.5 block font-mono text-[10px] text-[var(--text-secondary)]">{item.item_code}</span>
                        {item.item_type === 'DEVICE' && item.serial_number && (
                          <span className="mt-0.5 block font-mono text-[10px] text-[var(--text-secondary)]">SN: {item.serial_number}</span>
                        )}
                        <span className="mt-1 block">
                          <Badge tone={shipmentItemTypeTone(item.item_type)}>{shipmentItemTypeLabel(item.item_type)}</Badge>
                        </span>
                      </td>
                      <td className="px-3 py-2 text-[11px] text-[var(--text-secondary)]">
                        <span className="block font-mono">{item.batch_number || '-'}</span>
                        <span>{item.expiry_date ? formatDateID(item.expiry_date) : 'Tanpa kedaluwarsa'}</span>
                      </td>
                      <td className="px-3 py-2">{item.unit_code || '-'}</td>
                      <td className="px-3 py-2 text-right">{formatQty(item.quantity_reference)}</td>
                      <td className="px-3 py-2 text-right">{formatQty(item.quantity_reference - item.remaining_quantity)}</td>
                      <td className="px-3 py-2 text-right font-semibold">{formatQty(item.remaining_quantity)}</td>
                      <td className="px-3 py-2 text-right">
                        <TextInput
                          type="number"
                          min={0}
                          max={item.device_id != null ? 1 : item.remaining_quantity || undefined}
                          value={item.quantity_shipped}
                          disabled={item.device_id != null}
                          onChange={(event) => updateItemQuantity(index, Number(event.target.value) || 0)}
                          className="min-w-[90px] text-right"
                        />
                      </td>
                      <td className="px-3 py-2 text-right text-[11px] text-[var(--text-secondary)]">
                        {formatQty(item.weight_gram)} g<br />{formatQty(item.volume_cubic_centimeter)} cm³
                      </td>
                      <td className="px-3 py-2 text-right">{formatRupiah(item.unit_value_amount)}</td>
                      <td className="px-3 py-2 text-right font-semibold">{formatRupiah(item.quantity_shipped * item.unit_value_amount)}</td>
                      {manualMode && (
                        <td className="px-3 py-2 text-right">
                          <Button type="button" variant="ghost" aria-label={`Hapus ${item.item_name}`} onClick={() => removeItem(index)}>
                            <Trash2 className="h-3.5 w-3.5" />
                          </Button>
                        </td>
                      )}
                    </tr>
                  ))}
                </tbody>
              </table>
            </div>
          )}
        </section>
      </div>
    </Modal>
  )
}
