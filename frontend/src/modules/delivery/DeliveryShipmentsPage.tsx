import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query'
import { CheckCircle2, FileBox, PackageCheck, Plus, Search, Send, Truck, XCircle } from 'lucide-react'
import { useEffect, useMemo, useState } from 'react'
import { useSearchParams } from 'react-router-dom'
import { extractErrorMessage } from '../../api/client'
import { PermissionGuard } from '../../components/PermissionGuard'
import { useAuth } from '../../contexts/auth-context'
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
import { inventoryApi } from '../inventory/api'
import { nextSortState, SortableHeader } from '../inventory/SortableHeader'
import { purchasingApi } from '../purchasing/api'
import { MetaItem, MetaList, Modal, Pagination } from '../purchasing/components'
import { ConfirmActionModal } from '../purchasing/components/ConfirmActionModal'
import { PurchasingToastProvider, usePurchasingToast } from '../purchasing/components/ToastNotification'
import { deliveryApi } from './api'
import {
  ALLOCATION_METHOD_LABELS,
  COST_TYPE_LABELS,
  PAYMENT_BEARER_LABELS,
  PAYMENT_STATUS_LABELS,
  REFERENCE_TYPE_LABELS,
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
  FreightCostInput,
  ShipmentFilter,
  ShipmentItemInput,
  ShipmentRow,
  ShipmentSummary,
  ShipmentInput,
} from './types'
import { LineageLinkButton } from '../supplychain/LineageLinkButton'

const PAGE_SIZE = 20

const STATUS_OPTIONS = ['DRAFT', 'MANIFESTED', 'IN_TRANSIT', 'DELIVERED', 'RETURNED', 'CANCELLED']
const REFERENCE_OPTIONS = ['PURCHASE_ORDER', 'GOODS_RECEIPT', 'STOCK_TRANSFER']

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
  const [referenceType, setReferenceType] = useState('')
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
    reference_type: referenceType,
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
    setReferenceType('')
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
              <SelectInput
                aria-label="Filter kurir pengiriman"
                value={courierId}
                onChange={(event) => {
                  setCourierId(event.target.value === '' ? '' : Number(event.target.value))
                  setPage(1)
                }}
              >
                <option value="">Semua kurir</option>
                {(options?.couriers ?? []).map((courier) => (
                  <option key={courier.id} value={courier.id}>
                    {courier.name}
                  </option>
                ))}
              </SelectInput>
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
          <div className="lg:col-span-2">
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
            <table className="w-full min-w-[1120px] border-collapse text-left text-sm">
              <thead>
                <tr className="border-b border-[var(--border-card)] bg-[var(--bg-muted)]/60 text-[10px] font-bold uppercase tracking-wider text-[var(--text-secondary)]">
                  <SortableHeader column="shipment_number" label="Nomor Surat Jalan" sortBy={sortBy} sortDir={sortDir} onSort={changeSort} />
                  <SortableHeader column="reference_number" label="Referensi" sortBy={sortBy} sortDir={sortDir} onSort={changeSort} />
                  <SortableHeader column="courier_name" label="Kurir" sortBy={sortBy} sortDir={sortDir} onSort={changeSort} />
                  <SortableHeader column="target_outlet_name" label="Rute" sortBy={sortBy} sortDir={sortDir} onSort={changeSort} />
                  <SortableHeader column="shipped_at" label="Tanggal Kirim" sortBy={sortBy} sortDir={sortDir} onSort={changeSort} />
                  <SortableHeader column="status" label="Status" sortBy={sortBy} sortDir={sortDir} onSort={changeSort} />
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
                      {labelOf(REFERENCE_TYPE_LABELS, row.reference_type)}
                    </td>
                    <td className="px-3 py-3 text-xs text-[var(--text-secondary)]">
                      {row.courier_name}
                      {row.driver_name && <span className="mt-0.5 block text-[10px]">{row.driver_name}</span>}
                    </td>
                    <td className="px-3 py-3 text-xs text-[var(--text-secondary)]">
                      {row.source_outlet_name ?? row.origin_city ?? 'Gudang Pemasok'}
                      <span className="mt-0.5 block text-[10px]">→ {row.target_outlet_name ?? row.destination_city ?? '-'}</span>
                    </td>
                    <td className="px-3 py-3 text-xs text-[var(--text-secondary)]">{formatDateID(row.shipped_at)}</td>
                    <td className="px-3 py-3">
                      <Badge tone={shipmentStatusTone(row.status)}>{shipmentStatusLabel(row.status)}</Badge>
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
      badge={<Badge tone={shipmentStatusTone(shipment.status)}>{shipmentStatusLabel(shipment.status)}</Badge>}
      onClose={onClose}
      width="max-w-5xl"
      footer={
        <div className="flex flex-wrap justify-end gap-2">
          <LineageLinkButton documentType="SHIPMENT" documentId={shipment.id} />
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
        <MetaList>
          <MetaItem label="Referensi" value={`${labelOf(REFERENCE_TYPE_LABELS, shipment.reference_type)} · ${shipment.reference_number}`} />
          <MetaItem label="Kurir" value={`${shipment.courier_name}${shipment.driver_name ? ` / ${shipment.driver_name}` : ''}`} />
          <MetaItem label="Kendaraan" value={shipment.vehicle_plate_number || '-'} />
          <MetaItem label="Nomor Lacak" value={shipment.tracking_number || '-'} />
          <MetaItem label="Asal" value={shipment.source_outlet_name || shipment.origin_city || shipment.origin_address} />
          <MetaItem label="Tujuan" value={shipment.target_outlet_name || shipment.destination_city || shipment.destination_address} />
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
                  <th className="px-3 py-2 text-right">Nilai Satuan</th>
                </tr>
              </thead>
              <tbody>
                {(shipment.items ?? []).map((item) => (
                  <tr key={item.id} className="border-t border-[var(--border-card)]">
                    <td className="px-3 py-2">
                      <span className="font-semibold text-[var(--text-primary)]">{item.item_name}</span>
                      <span className="mt-0.5 block font-mono text-[10px] text-[var(--text-secondary)]">{item.item_code}</span>
                    </td>
                    <td className="px-3 py-2 font-mono text-[10px] text-[var(--text-secondary)]">{item.batch_number || '-'}</td>
                    <td className="px-3 py-2 text-right">{formatQty(item.quantity_shipped)} {item.unit_code}</td>
                    <td className="px-3 py-2 text-right">{formatQty(item.quantity_received)}</td>
                    <td className="px-3 py-2 text-right">{formatQty(item.quantity_damaged)}</td>
                    <td className="px-3 py-2 text-right">{formatRupiah(item.unit_value_amount)}</td>
                  </tr>
                ))}
              </tbody>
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
                      <td className="px-3 py-2">{labelOf(PAYMENT_STATUS_LABELS, cost.payment_status)}</td>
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
          </section>
        )}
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

  const mutation = useMutation({
    mutationFn: () =>
      deliveryApi.deliver(shipment.id, {
        received_by_name: receivedBy.trim(),
        recipient_relation: relation.trim() || null,
        signature_image_url: null,
        photo_proof_url: null,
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
          <Button variant="primary" disabled={mutation.isPending || receivedBy.trim() === ''} onClick={() => mutation.mutate()}>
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

function CreateShipmentModal({
  options,
  initialReferenceKey = '',
  onClose,
  onCreated,
  onError,
}: {
  options: DeliveryOptions
  initialReferenceKey?: string
  onClose: () => void
  onCreated: () => void
  onError: (message: string) => void
}) {
  const creatableReferences = useMemo(
    () =>
      options.references.filter(
        (reference) =>
          reference.reference_type === 'PURCHASE_ORDER' ||
          reference.reference_type === 'GOODS_RECEIPT' ||
          reference.reference_type === 'STOCK_TRANSFER',
      ),
    [options.references],
  )
  const [referenceKey, setReferenceKey] = useState(() =>
    creatableReferences.some((reference) => `${reference.reference_type}:${reference.id}` === initialReferenceKey)
      ? initialReferenceKey
      : '',
  )
  const [courierId, setCourierId] = useState<number | ''>('')
  const [companyId, setCompanyId] = useState<number | ''>(options.companies[0]?.id ?? '')
  const [sourceOutletId, setSourceOutletId] = useState<number | ''>('')
  const [targetOutletId, setTargetOutletId] = useState<number | ''>('')
  const [originAddress, setOriginAddress] = useState('')
  const [destinationAddress, setDestinationAddress] = useState('')
  const [driverName, setDriverName] = useState('')
  const [vehiclePlate, setVehiclePlate] = useState('')
  const [trackingNumber, setTrackingNumber] = useState('')
  const [estimatedArrival, setEstimatedArrival] = useState('')
  const [totalPackages, setTotalPackages] = useState('1')
  const [notes, setNotes] = useState('')
  const [freightAmount, setFreightAmount] = useState('')
  const [items, setItems] = useState<ShipmentItemInput[]>([])

  const selectedReference = creatableReferences.find((reference) => `${reference.reference_type}:${reference.id}` === referenceKey)

  const referenceQuery = useQuery({
    queryKey: ['delivery-reference-items', selectedReference?.reference_type, selectedReference?.id],
    queryFn: async (): Promise<{
      items: ShipmentItemInput[]
      sourceOutletId: number | null
      targetOutletId: number | null
    }> => {
      if (!selectedReference) return { items: [], sourceOutletId: null, targetOutletId: null }
      if (selectedReference.reference_type === 'STOCK_TRANSFER') {
        const transfer = await inventoryApi.getTransfer(selectedReference.id)
        return {
          sourceOutletId: transfer.source_outlet_id,
          targetOutletId: transfer.target_outlet_id,
          items: (transfer.items ?? []).map<ShipmentItemInput>((item) => ({
            item_type: item.item_type,
            product_id: item.product_id,
            ingredient_id: item.ingredient_id,
            unit_id: item.unit_id,
            batch_id: item.batch_id,
            quantity_shipped:
              toNumber(item.quantity_requested) - toNumber(item.quantity_sent) > 0
                ? toNumber(item.quantity_requested) - toNumber(item.quantity_sent)
                : toNumber(item.quantity_requested),
            unit_value_amount: toNumber(item.unit_cost),
            weight_gram: 0,
            volume_cubic_centimeter: 0,
          })),
        }
      }
      if (selectedReference.reference_type === 'PURCHASE_ORDER') {
        const order = await purchasingApi.getOrder(selectedReference.id)
        return {
          sourceOutletId: null,
          targetOutletId: order.destination_outlet_id,
          items: (order.items ?? []).map<ShipmentItemInput>((item) => ({
            item_type: item.item_type,
            product_id: item.product_id,
            ingredient_id: item.ingredient_id,
            unit_id: item.unit_id,
            batch_id: null,
            quantity_shipped: toNumber(item.remaining_quantity) > 0 ? toNumber(item.remaining_quantity) : toNumber(item.quantity_ordered),
            unit_value_amount: toNumber(item.unit_price),
            weight_gram: toNumber(item.weight_gram),
            volume_cubic_centimeter: toNumber(item.volume_cubic_centimeter),
          })),
        }
      }
      const receipt = await purchasingApi.getReceipt(selectedReference.id)
      return {
        sourceOutletId: null,
        targetOutletId: receipt.destination_outlet_id,
        items: (receipt.items ?? []).map<ShipmentItemInput>((item) => ({
          item_type: item.item_type,
          product_id: item.product_id,
          ingredient_id: item.ingredient_id,
          unit_id: item.unit_id,
          batch_id: item.batch_id,
          quantity_shipped: toNumber(item.quantity_accepted),
          unit_value_amount: toNumber(item.base_unit_cost) || toNumber(item.unit_price),
          weight_gram: toNumber(item.weight_gram),
          volume_cubic_centimeter: toNumber(item.volume_cubic_centimeter),
        })),
      }
    },
    enabled: Boolean(selectedReference),
  })

  useEffect(() => {
    if (!selectedReference) {
      setItems([])
      return
    }
    const referenceData = referenceQuery.data
    setItems(referenceData?.items ?? [])
    const targetId = referenceData?.targetOutletId ?? selectedReference.outlet_id
    setTargetOutletId(targetId)
    const outlet = options.outlets.find((item) => item.id === targetId)
    if (outlet) setDestinationAddress(outlet.address || outlet.city || outlet.name)
    const central = options.central_warehouse ?? options.outlets.find((item) => item.is_central_warehouse)
    const sourceId = referenceData?.sourceOutletId ?? central?.id
    if (sourceId) {
      setSourceOutletId(sourceId)
      const sourceOutlet = options.outlets.find((item) => item.id === sourceId)
      if (sourceOutlet) setOriginAddress(sourceOutlet.address || sourceOutlet.city || sourceOutlet.name)
      else if (central) setOriginAddress(central.address || central.city || central.name)
    }
  }, [referenceQuery.data, selectedReference, options])

  const mutation = useMutation({
    mutationFn: (payload: ShipmentInput) => deliveryApi.createShipment(payload),
    onSuccess: onCreated,
    onError: (err) => onError(extractErrorMessage(err, 'Gagal membuat surat jalan')),
  })

  const submit = () => {
    if (!selectedReference) {
      onError('Pilih dokumen referensi terlebih dahulu.')
      return
    }
    if (!courierId || !companyId) {
      onError('Perusahaan dan kurir wajib dipilih.')
      return
    }
    if (items.length === 0) {
      onError('Surat jalan minimal memiliki satu item.')
      return
    }
    const payload: ShipmentInput = {
      reference_type: selectedReference.reference_type,
      reference_id: selectedReference.id,
      courier_id: Number(courierId),
      company_id: Number(companyId),
      driver_name: driverName.trim() || null,
      vehicle_plate_number: vehiclePlate.trim() || null,
      source_outlet_id: sourceOutletId === '' ? null : Number(sourceOutletId),
      target_outlet_id: targetOutletId === '' ? null : Number(targetOutletId),
      origin_address: originAddress.trim(),
      origin_city: null,
      destination_address: destinationAddress.trim(),
      destination_city: null,
      estimated_arrival_at: estimatedArrival || null,
      total_packages: Number(totalPackages) || 1,
      tracking_number: trackingNumber.trim() || null,
      notes: notes.trim() || null,
      items,
      freight_costs:
        freightAmount && Number(freightAmount) > 0
          ? [{ cost_type: 'BASE_FREIGHT', amount: Number(freightAmount), currency_code: 'IDR', exchange_rate: 1, payment_bearer: 'BUYER', notes: null }]
          : [],
    }
    mutation.mutate(payload)
  }

  return (
    <Modal
      title="Buat Surat Jalan"
      description="Pilih dokumen referensi; rincian barang akan terisi otomatis dari pesanan atau penerimaan."
      onClose={onClose}
      width="max-w-5xl"
      footer={
        <div className="flex justify-end gap-2">
          <Button variant="secondary" onClick={onClose}>Batal</Button>
          <Button variant="primary" disabled={mutation.isPending} onClick={submit}>Simpan Surat Jalan</Button>
        </div>
      }
    >
      <div className="space-y-4">
        <div className="grid gap-3 sm:grid-cols-2">
          <Field label="Dokumen Referensi" required>
            <SelectInput value={referenceKey} onChange={(event) => setReferenceKey(event.target.value)}>
              <option value="">Pilih referensi</option>
              {creatableReferences.map((reference) => (
                <option key={`${reference.reference_type}:${reference.id}`} value={`${reference.reference_type}:${reference.id}`}>
                  {labelOf(REFERENCE_TYPE_LABELS, reference.reference_type)} · {reference.number} · {reference.outlet_name}
                </option>
              ))}
            </SelectInput>
          </Field>
          <Field label="Kurir" required>
            <SelectInput value={courierId} onChange={(event) => setCourierId(event.target.value === '' ? '' : Number(event.target.value))}>
              <option value="">Pilih kurir</option>
              {options.couriers.map((courier) => (
                <option key={courier.id} value={courier.id}>{courier.name}</option>
              ))}
            </SelectInput>
          </Field>
          <Field label="PT Pengirim" required>
            <SelectInput value={companyId} onChange={(event) => setCompanyId(event.target.value === '' ? '' : Number(event.target.value))}>
              <option value="">Pilih PT</option>
              {options.companies.map((company) => (
                <option key={company.id} value={company.id}>{company.name}</option>
              ))}
            </SelectInput>
          </Field>
          <Field label="Cabang Asal">
            <SelectInput
              value={sourceOutletId}
              onChange={(event) => {
                const value = event.target.value === '' ? '' : Number(event.target.value)
                setSourceOutletId(value)
                const outlet = options.outlets.find((item) => item.id === value)
                if (outlet) setOriginAddress(outlet.address || outlet.city || outlet.name)
              }}
            >
              <option value="">Pilih asal</option>
              {options.outlets.map((outlet) => (
                <option key={outlet.id} value={outlet.id}>{outlet.name}</option>
              ))}
            </SelectInput>
          </Field>
          <Field label="Cabang Tujuan">
            <SelectInput
              value={targetOutletId}
              onChange={(event) => {
                const value = event.target.value === '' ? '' : Number(event.target.value)
                setTargetOutletId(value)
                const outlet = options.outlets.find((item) => item.id === value)
                if (outlet) setDestinationAddress(outlet.address || outlet.city || outlet.name)
              }}
            >
              <option value="">Pilih tujuan</option>
              {options.outlets.map((outlet) => (
                <option key={outlet.id} value={outlet.id}>{outlet.name}</option>
              ))}
            </SelectInput>
          </Field>
          <Field label="Rencana Tiba">
            <TextInput type="date" value={estimatedArrival} onChange={(event) => setEstimatedArrival(event.target.value)} />
          </Field>
          <Field label="Alamat Asal" required>
            <TextInput value={originAddress} onChange={(event) => setOriginAddress(event.target.value)} />
          </Field>
          <Field label="Alamat Tujuan" required>
            <TextInput value={destinationAddress} onChange={(event) => setDestinationAddress(event.target.value)} />
          </Field>
          <Field label="Nama Pengemudi">
            <TextInput value={driverName} onChange={(event) => setDriverName(event.target.value)} />
          </Field>
          <Field label="Nomor Polisi">
            <TextInput value={vehiclePlate} onChange={(event) => setVehiclePlate(event.target.value)} />
          </Field>
          <Field label="Nomor Lacak">
            <TextInput value={trackingNumber} onChange={(event) => setTrackingNumber(event.target.value)} />
          </Field>
          <Field label="Jumlah Koli">
            <TextInput type="number" min={1} value={totalPackages} onChange={(event) => setTotalPackages(event.target.value)} />
          </Field>
          <Field label="Ongkos Kirim Awal">
            <TextInput type="number" min={0} value={freightAmount} onChange={(event) => setFreightAmount(event.target.value)} placeholder="0" />
          </Field>
          <Field label="Catatan">
            <TextInput value={notes} onChange={(event) => setNotes(event.target.value)} placeholder="Opsional" />
          </Field>
        </div>

        <section>
          <h3 className="mb-2 text-xs font-bold uppercase tracking-wider text-[var(--text-secondary)]">Rincian Barang</h3>
          {referenceQuery.isLoading ? (
            <LoadingBlock label="Memuat rincian referensi..." />
          ) : items.length === 0 ? (
            <p className="text-xs text-[var(--text-secondary)]">Pilih dokumen referensi untuk memuat rincian barang.</p>
          ) : (
            <div className="overflow-x-auto rounded-xl border border-[var(--border-card)]">
              <table className="w-full min-w-[560px] text-left text-xs">
                <thead className="bg-[var(--bg-muted)]/60 text-[10px] font-bold uppercase tracking-wider text-[var(--text-secondary)]">
                  <tr>
                    <th className="px-3 py-2">Jenis</th>
                    <th className="px-3 py-2 text-right">Kuantitas</th>
                    <th className="px-3 py-2 text-right">Nilai Satuan</th>
                    <th className="px-3 py-2 text-right">Berat / Volume</th>
                  </tr>
                </thead>
                <tbody>
                  {items.map((item, index) => (
                    <tr key={`${item.item_type}-${item.product_id ?? item.ingredient_id}-${index}`} className="border-t border-[var(--border-card)]">
                      <td className="px-3 py-2">{item.item_type === 'PRODUCT' ? 'Produk' : 'Bahan Baku'}</td>
                      <td className="px-3 py-2 text-right">
                        <TextInput
                          type="number"
                          min={0}
                          value={item.quantity_shipped}
                          onChange={(event) =>
                            setItems((current) =>
                              current.map((row, i) => (i === index ? { ...row, quantity_shipped: Number(event.target.value) || 0 } : row)),
                            )
                          }
                        />
                      </td>
                      <td className="px-3 py-2 text-right">{formatRupiah(item.unit_value_amount)}</td>
                      <td className="px-3 py-2 text-right">{formatQty(item.weight_gram)} g / {formatQty(item.volume_cubic_centimeter)} cm³</td>
                    </tr>
                  ))}
                </tbody>
              </table>
            </div>
          )}
        </section>

        {selectedReference && (
          <div className="flex flex-wrap gap-2">
            <Badge tone="info"><FileBox className="mr-1 inline h-3 w-3" />{selectedReference.number}</Badge>
            <Badge tone="neutral"><CheckCircle2 className="mr-1 inline h-3 w-3" />{selectedReference.status.replaceAll('_', ' ')}</Badge>
            {selectedReference.status === 'CANCELLED' && <Badge tone="danger"><XCircle className="mr-1 inline h-3 w-3" />Dokumen dibatalkan</Badge>}
          </div>
        )}
      </div>
    </Modal>
  )
}
