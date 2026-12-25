import { useMutation, useQueries, useQuery, useQueryClient } from '@tanstack/react-query'
import { ArrowLeftRight, CheckCircle2, PackageCheck, PackageX, Plus, Search, Send, Trash2, Truck } from 'lucide-react'
import { useEffect, useState } from 'react'
import { Link, useSearchParams } from 'react-router-dom'
import { extractErrorMessage } from '../../api/client'
import { PermissionGuard } from '../../components/PermissionGuard'
import { DebouncedCourierSelect, DebouncedDeviceSelect, DebouncedOutletSelect } from '../../components/ui/DebouncedMasterSelect'
import { useAuth } from '../../contexts/auth-context'
import { formatDateTime, formatNumber, formatRupiah, todayDateInput } from '../catalog/format'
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
import { inventoryApi } from './api'
import { itemTypeLabel, transferStatusLabel, transferStatusTone } from './format'
import { DebouncedItemSelect } from './ItemPicker'
import { nextSortState, SortableHeader } from './SortableHeader'
import { TransferShipmentModal } from './TransferShipmentModal'
import { baseQuantity, defaultUnitForItem, unitFactor } from './UnitInput'
import type { Device } from '../master/device/types'
import { deviceApi } from '../master/device/api'
import type { Courier } from '../master/courier/types'
import { deviceTypeLabel } from '../master/device/labels'
import type {
  RequestItemType,
  SearchItem,
  TransferFilter,
  TransferItemPayload,
  TransferReceivePayload,
  TransferRow,
  TransferShipPayload,
} from './types'
import { LineageLinkButton } from '../supplychain/LineageLinkButton'
import { JournalEntriesPanel } from '../accounting/JournalEntriesPanel'
import { DocumentActionMenu } from '../documents'

const PAGE_SIZE = 20

export interface TransferCreateSeed {
  sourceId: number | ''
  targetId: number | ''
  deviceIds: number[]
  goodsReceiptId: string
  itemRequestId: string
}

function parsePositiveInt(value: string | null): number | '' {
  if (!value) return ''
  const parsed = Number(value)
  return Number.isInteger(parsed) && parsed > 0 ? parsed : ''
}

function parseUuid(value: string | null): string {
  const trimmed = (value ?? '').trim()
  return /^[0-9a-f]{8}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{12}$/i.test(trimmed) ? trimmed : ''
}

/**
 * Membaca query string hasil tautan "Kirim ke Cabang (Item Transit)" pada modal
 * penerimaan barang: `?create=1&goods_receipt_id=..&item_request_id=..&source_outlet_id=..&destination_outlet_id=..&device_ids=..`.
 */
function readTransferCreateSeed(params: URLSearchParams): TransferCreateSeed | null {
  if (params.get('create') !== '1') return null
  const deviceIds = (params.get('device_ids') ?? '')
    .split(',')
    .map((value) => Number(value.trim()))
    .filter((value) => Number.isInteger(value) && value > 0)
  return {
    sourceId: parsePositiveInt(params.get('source_outlet_id')),
    targetId: parsePositiveInt(params.get('destination_outlet_id')),
    deviceIds,
    goodsReceiptId: parseUuid(params.get('goods_receipt_id')),
    itemRequestId: parseUuid(params.get('item_request_id')),
  }
}

const TRANSFER_STATUS_TABS = [
  { id: '', label: 'Semua Status' },
  { id: 'REQUESTED', label: 'Menunggu Persetujuan' },
  { id: 'APPROVED', label: 'Disetujui' },
  { id: 'IN_TRANSIT', label: 'Dalam Pengiriman' },
  { id: 'PARTIALLY_RECEIVED', label: 'Diterima Sebagian' },
  { id: 'COMPLETED', label: 'Selesai' },
  { id: 'CANCELLED', label: 'Dibatalkan' },
]

export function InventoryTransfersPage() {
  const { activeOutletId } = useAuth()
  const [searchParams, setSearchParams] = useSearchParams()
  const [sourceOutletId, setSourceOutletId] = useState<number | ''>('')
  const [targetOutletId, setTargetOutletId] = useState<number | ''>('')
  const [status, setStatus] = useState('')
  const [dateFrom, setDateFrom] = useState('')
  const [dateTo, setDateTo] = useState('')
  const [search, setSearch] = useState('')
  const [page, setPage] = useState(1)
  const [sortBy, setSortBy] = useState('')
  const [sortDir, setSortDir] = useState<'asc' | 'desc' | ''>('')
  const [createSeed, setCreateSeed] = useState<TransferCreateSeed | null>(() => readTransferCreateSeed(searchParams))
  const [createOpen, setCreateOpen] = useState(() => searchParams.get('create') === '1')
  const [detailId, setDetailId] = useState<string | null>(null)

  useEffect(() => {
    if (searchParams.get('create') === '1') {
      setSearchParams({}, { replace: true })
    }
  }, [searchParams, setSearchParams])


  const filter: TransferFilter = {
    search,
    outlet_id: activeOutletId ?? '',
    source_outlet_id: sourceOutletId,
    target_outlet_id: targetOutletId,
    status,
    date_from: dateFrom,
    date_to: dateTo,
    sort_by: sortBy || undefined,
    sort_dir: sortDir || undefined,
    page,
    limit: PAGE_SIZE,
  }
  const transfersQuery = useQuery({
    queryKey: ['inventory-transfers', filter],
    queryFn: () => inventoryApi.listTransfers(filter),
  })

  const rows = transfersQuery.data?.data ?? []
  const meta = transfersQuery.data?.meta
  const summary = meta?.summary
  const totalPages = meta?.total_pages ?? 1
  const currentPage = Math.min(page, Math.max(1, totalPages))

  const changeSort = (column: string) => {
    const next = nextSortState(sortBy, sortDir, column)
    setSortBy(next.sortBy)
    setSortDir(next.sortDir)
    setPage(1)
  }

  const resetFilter = () => {
    setSourceOutletId('')
    setTargetOutletId('')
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
        eyebrow="Inventory"
        title="Transfer Antar-Cabang"
        description="Ajukan, setujui, kirim, dan terima perpindahan stok antar cabang dengan penguncian stok, pemotongan FEFO, dan pencatatan barang rusak dalam satu transaksi atomik."
        actions={
          <PermissionGuard permission="inventory:transfer:request">
            <Button variant="primary" onClick={() => setCreateOpen(true)}>
              <Plus className="h-4 w-4" />
              Buat Pengajuan Transfer
            </Button>
          </PermissionGuard>
        }
      />

      <div className="grid gap-3 sm:grid-cols-3">
        <StatCard
          label="Menunggu Persetujuan"
          value={formatNumber(summary?.pending_approval ?? 0)}
          subtext="Perlu persetujuan"
          tone="warning"
        />
        <StatCard
          label="Dalam Pengiriman"
          value={formatNumber(summary?.in_transit ?? 0)}
          subtext="Stok asal telah dipotong"
          tone="info"
        />
        <StatCard
          label="Selesai Bulan Ini"
          value={formatNumber(summary?.completed_this_month ?? 0)}
          subtext="Transfer diterima"
          tone="success"
        />
      </div>

      <div className="rounded-2xl border border-[var(--border-card)] bg-[var(--bg-surface)] p-4">
        <div className="grid gap-3 md:grid-cols-2 lg:grid-cols-12 lg:items-end">
          <div className="lg:col-span-2">
            <Field label="Cabang Asal">
              <DebouncedOutletSelect
                valueId={sourceOutletId}
                onChange={(outlet) => {
                  setSourceOutletId(outlet?.id ?? '')
                  setPage(1)
                }}
                placeholder="Semua Cabang Asal"
                ariaLabel="Filter cabang asal"
                testId="transfer-filter-source-outlet"
              />
            </Field>
          </div>
          <div className="lg:col-span-2">
            <Field label="Cabang Tujuan">
              <DebouncedOutletSelect
                valueId={targetOutletId}
                onChange={(outlet) => {
                  setTargetOutletId(outlet?.id ?? '')
                  setPage(1)
                }}
                placeholder="Semua Cabang Tujuan"
                ariaLabel="Filter cabang tujuan"
                testId="transfer-filter-target-outlet"
              />
            </Field>
          </div>
          <div className="lg:col-span-2">
            <Field label="Status">
              <SelectInput
                aria-label="Filter status transfer"
                value={status}
                onChange={(event) => {
                  setStatus(event.target.value)
                  setPage(1)
                }}
              >
                {TRANSFER_STATUS_TABS.map((tab) => (
                  <option key={tab.id || 'all'} value={tab.id}>
                    {tab.label}
                  </option>
                ))}
              </SelectInput>
            </Field>
          </div>
          <div className="lg:col-span-2">
            <Field label="Dari Tanggal">
              <TextInput
                type="date"
                aria-label="Filter transfer dari tanggal"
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
                aria-label="Filter transfer sampai tanggal"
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
                  value={search}
                  onChange={(event) => {
                    setSearch(event.target.value)
                    setPage(1)
                  }}
                  placeholder="Nomor transfer / catatan..."
                  className="pl-10"
                  aria-label="Cari transfer"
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

      {transfersQuery.isError && (
        <Alert tone="error">{extractErrorMessage(transfersQuery.error, 'Gagal memuat transfer antar-cabang')}</Alert>
      )}

      {transfersQuery.isLoading ? (
        <LoadingBlock label="Memuat transfer antar-cabang..." />
      ) : rows.length === 0 ? (
        <EmptyState
          icon={ArrowLeftRight}
          title="Belum ada transfer antar-cabang"
          description="Buat pengajuan transfer untuk memindahkan stok dari cabang asal ke cabang tujuan."
          action={
            <PermissionGuard permission="inventory:transfer:request">
              <Button variant="primary" onClick={() => setCreateOpen(true)}>
                <Plus className="h-3.5 w-3.5" />
                Buat Pengajuan Transfer
              </Button>
            </PermissionGuard>
          }
        />
      ) : (
        <div className="overflow-hidden rounded-2xl border border-[var(--border-card)] bg-[var(--bg-surface)] shadow-xs">
          <div className="overflow-x-auto">
            <table className="w-full min-w-[1020px] border-collapse text-left text-sm">
              <thead>
                <tr className="border-b border-[var(--border-card)] bg-[var(--bg-muted)]/60 text-[10px] font-bold uppercase tracking-wider text-[var(--text-secondary)]">
                  <SortableHeader column="transfer_number" label="Nomor Transfer" sortBy={sortBy} sortDir={sortDir} onSort={changeSort} />
                  <SortableHeader column="source_outlet_name" label="Cabang Asal" sortBy={sortBy} sortDir={sortDir} onSort={changeSort} />
                  <SortableHeader column="target_outlet_name" label="Cabang Tujuan" sortBy={sortBy} sortDir={sortDir} onSort={changeSort} />
                  <SortableHeader column="requested_at" label="Diajukan" sortBy={sortBy} sortDir={sortDir} onSort={changeSort} />
                  <SortableHeader column="estimated_arrival" label="Estimasi Tiba" sortBy={sortBy} sortDir={sortDir} onSort={changeSort} />
                  <SortableHeader column="item_count" label="Item" align="center" sortBy={sortBy} sortDir={sortDir} onSort={changeSort} />
                  <SortableHeader column="status" label="Status" sortBy={sortBy} sortDir={sortDir} onSort={changeSort} />
                  <th className="px-3 py-3">Kurir / Resi</th>
                  <th className="px-3 py-3 text-right">Aksi</th>
                </tr>
              </thead>
              <tbody>
                {rows.map((row) => (
                  <tr key={row.id} className="border-b border-[var(--border-card)] last:border-b-0 hover:bg-[var(--bg-muted)]/30">
                    <td className="px-3 py-3">
                      <p className="font-mono text-xs font-semibold text-[var(--text-primary)]">{row.transfer_number}</p>
                      <p className="mt-0.5 text-[11px] text-[var(--text-secondary)]">{row.requested_by_name || 'Sistem'}</p>
                    </td>
                    <td className="px-3 py-3 text-xs text-[var(--text-secondary)]">{row.source_outlet_name}</td>
                    <td className="px-3 py-3 text-xs text-[var(--text-secondary)]">{row.target_outlet_name}</td>
                    <td className="px-3 py-3 text-xs text-[var(--text-secondary)]">{formatDateTime(row.requested_at)}</td>
                    <td className="px-3 py-3 text-xs text-[var(--text-secondary)]">
                      {row.shipment?.estimated_arrival ? formatDateTime(row.shipment.estimated_arrival) : '—'}
                    </td>
                    <td className="px-3 py-3 text-center text-xs font-semibold text-[var(--text-primary)]">{row.items.length}</td>
                    <td className="px-3 py-3">
                      <Badge tone={transferStatusTone(row.status)}>{transferStatusLabel(row.status)}</Badge>
                    </td>
                    <td className="px-3 py-3 text-xs text-[var(--text-secondary)]">
                      {row.shipment ? (
                        <>
                          <span className="block">{row.shipment.courier_name || 'Kurir internal'}</span>
                          <span className="font-mono text-[10px]">{row.shipment.tracking_number || 'Tanpa resi'}</span>
                          {row.shipment.shipping_cost > 0 && (
                            <span className="mt-0.5 block text-[10px] text-[var(--text-secondary)]">
                              Ongkir {formatRupiah(row.shipment.shipping_cost)}
                            </span>
                          )}
                        </>
                      ) : (
                        '—'
                      )}
                    </td>
                    <td className="px-3 py-3 text-right">
                      <Button variant="secondary" onClick={() => setDetailId(row.id)}>
                        Detail
                      </Button>
                    </td>
                  </tr>
                ))}
              </tbody>
            </table>
          </div>
          <div className="flex flex-col items-center justify-between gap-2 border-t border-[var(--border-card)] px-5 py-3 text-xs text-[var(--text-secondary)] sm:flex-row">
            <span>
              Menampilkan {rows.length} dari {formatNumber(meta?.total_items ?? rows.length)} transfer
            </span>
            <div className="flex items-center gap-2">
              <Button variant="ghost" onClick={() => setPage((p) => Math.max(1, p - 1))} disabled={currentPage <= 1}>
                Sebelumnya
              </Button>
              <span className="font-semibold text-[var(--text-primary)]">
                {currentPage} / {Math.max(1, totalPages)}
              </span>
              <Button
                variant="ghost"
                onClick={() => setPage((p) => Math.min(totalPages, p + 1))}
                disabled={currentPage >= totalPages}
              >
                Berikutnya
              </Button>
            </div>
          </div>
        </div>
      )}

      {createOpen && (
        <CreateTransferDialog
          defaultSourceId={sourceOutletId === '' ? activeOutletId ?? '' : sourceOutletId}
          seed={createSeed}
          onClose={() => {
            setCreateSeed(null)
            setCreateOpen(false)
          }}
        />
      )}

      {detailId && <TransferDetailDialog transferId={detailId} onClose={() => setDetailId(null)} />}
    </div>
  )
}

interface TransferItemForm {
  key: string
  itemType: RequestItemType
  item: SearchItem | null
  deviceId: number | ''
  device: Device | null
  unitId: number | ''
  quantity: string
}

function emptyTransferItem(index: number): TransferItemForm {
  return { key: `trf-${Date.now()}-${index}`, itemType: 'PRODUCT', item: null, deviceId: '', device: null, unitId: '', quantity: '' }
}

function CreateTransferDialog({
  defaultSourceId,
  seed,
  onClose,
}: {
  defaultSourceId: number | ''
  seed?: TransferCreateSeed | null
  onClose: () => void
}) {
  const queryClient = useQueryClient()
  const [sourceOutletId, setSourceOutletId] = useState<number | ''>(seed?.sourceId ?? defaultSourceId)
  const [targetOutletId, setTargetOutletId] = useState<number | ''>(seed?.targetId ?? '')
  const [notes, setNotes] = useState(
    seed && seed.deviceIds.length > 0 ? 'Distribusi unit perangkat hasil penerimaan barang.' : '',
  )
  const [rows, setRows] = useState<TransferItemForm[]>(() =>
    seed && seed.deviceIds.length > 0
      ? seed.deviceIds.map((deviceId, index) => ({
          key: `trf-${Date.now()}-${index}`,
          itemType: 'DEVICE' as const,
          item: null,
          deviceId,
          device: null,
          unitId: '',
          quantity: '1',
        }))
      : [emptyTransferItem(0)],
  )
  const [error, setError] = useState<string | null>(null)
  const goodsReceiptId = seed?.goodsReceiptId ?? ''
  const itemRequestId = seed?.itemRequestId ?? ''

  // Tautan "Kirim ke Cabang" hanya membawa device_ids; lengkapi objek perangkat
  // agar ringkasan pratinjau baris menampilkan kode, nama, dan nomor seri unit.
  const pendingDeviceIds = Array.from(
    new Set(
      rows
        .filter((row) => row.itemType === 'DEVICE' && row.deviceId !== '' && !row.device)
        .map((row) => Number(row.deviceId)),
    ),
  )
  const pendingDevices = useQueries({
    queries: pendingDeviceIds.map((deviceId) => ({
      queryKey: ['master-device-transfer-seed', deviceId],
      queryFn: () => deviceApi.getById(deviceId),
      staleTime: 15_000,
    })),
  })
  const hydratedDevices = pendingDevices
    .map((query) => query.data)
    .filter((device): device is Device => Boolean(device))
  const hydratedDeviceSignature = hydratedDevices.map((device) => `${device.id}:${device.device_code}`).join('|')
  useEffect(() => {
    if (!hydratedDevices.length) return
    setRows((prev) => {
      let changed = false
      const next = prev.map((row) => {
        if (row.itemType !== 'DEVICE' || row.deviceId === '' || row.device) return row
        const found = hydratedDevices.find((device) => device.id === Number(row.deviceId))
        if (!found) return row
        changed = true
        return { ...row, device: found }
      })
      return changed ? next : prev
    })
    // hydratedDeviceSignature mewakili perubahan data hasil hidrasi perangkat.
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [hydratedDeviceSignature])

  const mutation = useMutation({
    mutationFn: () => {
      const items: TransferItemPayload[] = rows.map((row) => {
        if (row.itemType === 'DEVICE') {
          return {
            item_type: 'DEVICE',
            product_id: null,
            ingredient_id: null,
            device_id: row.deviceId === '' ? null : Number(row.deviceId),
            quantity: 1,
            input_unit_id: null,
            batch_id: null,
          }
        }
        const quantity = baseQuantity(row.item, row.unitId, row.quantity)
        return {
          item_type: row.item?.item_type ?? row.itemType,
          product_id: row.item?.product_id ?? null,
          ingredient_id: row.item?.ingredient_id ?? null,
          quantity,
          input_unit_id: row.unitId === '' ? null : Number(row.unitId),
          batch_id: null,
        }
      })
      return inventoryApi.createTransfer({
        source_outlet_id: sourceOutletId === '' ? null : Number(sourceOutletId),
        target_outlet_id: Number(targetOutletId),
        goods_receipt_id: goodsReceiptId || null,
        item_request_id: itemRequestId || null,
        status: 'REQUESTED',
        notes: notes.trim() ? notes.trim() : null,
        items,
      })
    },
    onSuccess: () => {
      void queryClient.invalidateQueries({ queryKey: ['inventory-transfers'] })
      void queryClient.invalidateQueries({ queryKey: ['inventory-transfers-kpi'] })
      void queryClient.invalidateQueries({ queryKey: ['inventory-audit'] })
      onClose()
    },
    onError: (err) => setError(extractErrorMessage(err, 'Gagal membuat pengajuan transfer')),
  })

  const validate = (): string | null => {
    if (sourceOutletId === '') return 'Cabang asal wajib dipilih.'
    if (targetOutletId === '') return 'Cabang tujuan wajib dipilih.'
    if (Number(sourceOutletId) === Number(targetOutletId)) return 'Cabang asal dan tujuan tidak boleh sama.'
    const deviceIds = new Set<number>()
    for (let i = 0; i < rows.length; i += 1) {
      if (rows[i].itemType === 'DEVICE') {
        if (rows[i].deviceId === '') return `Perangkat pada baris ${i + 1} belum dipilih.`
        const deviceId = Number(rows[i].deviceId)
        if (deviceIds.has(deviceId)) return 'Perangkat yang sama tidak boleh dipilih lebih dari sekali.'
        deviceIds.add(deviceId)
        continue
      }
      if (!rows[i].item) return `Item pada baris ${i + 1} belum dipilih.`
      if (baseQuantity(rows[i].item, rows[i].unitId, rows[i].quantity) <= 0) {
        return `Kuantitas pada baris ${i + 1} harus lebih besar dari 0.`
      }
    }
    return null
  }

  const updateRow = (key: string, patch: Partial<TransferItemForm>) => {
    setRows((prev) => prev.map((row) => (row.key === key ? { ...row, ...patch } : row)))
  }

  return (
    <div className="fixed inset-0 z-50 flex items-center justify-center bg-slate-950/60 p-4 backdrop-blur-xs" role="dialog" aria-modal="true">
      <div className="max-h-[92vh] w-full max-w-5xl overflow-y-auto rounded-2xl border border-[var(--border-card)] bg-[var(--bg-surface)] p-6 shadow-2xl">
        <div className="mb-4 flex items-start justify-between gap-3 border-b border-[var(--border-card)] pb-4">
          <div>
            <h2 className="text-lg font-bold text-[var(--text-primary)]">Buat Pengajuan Transfer</h2>
            <p className="text-xs text-[var(--text-secondary)]">
              Stok baru dikunci setelah pengajuan disetujui, lalu dipotong FEFO saat pengiriman.
            </p>
          </div>
          <Button variant="ghost" onClick={onClose} aria-label="Tutup">
            Tutup
          </Button>
        </div>

        {error && (
          <div className="mb-4">
            <Alert tone="error" onClose={() => setError(null)}>
              {error}
            </Alert>
          </div>
        )}

        <div className="grid gap-4 lg:grid-cols-12">
          <div className="lg:col-span-4">
            <Field label="Cabang Asal" htmlFor="transfer-source-outlet" required>
              <DebouncedOutletSelect
                valueId={sourceOutletId}
                onChange={(outlet) => {
                  setSourceOutletId(outlet?.id ?? '')
                  setRows((prev) => prev.map((row) => (row.itemType === 'DEVICE' ? { ...row, deviceId: '', device: null } : row)))
                }}
                placeholder="Pilih cabang asal..."
                ariaLabel="Cabang asal transfer"
                required
                testId="transfer-form-source-outlet"
              />
            </Field>
          </div>
          <div className="lg:col-span-4">
            <Field label="Cabang Tujuan" htmlFor="transfer-target-outlet" required>
              <DebouncedOutletSelect
                valueId={targetOutletId}
                onChange={(outlet) => setTargetOutletId(outlet?.id ?? '')}
                placeholder="Pilih cabang tujuan..."
                ariaLabel="Cabang tujuan transfer"
                required
                testId="transfer-form-target-outlet"
              />
            </Field>
          </div>
          <div className="lg:col-span-4">
            <Field label="Catatan" htmlFor="transfer-notes">
              <TextInput id="transfer-notes" value={notes} onChange={(event) => setNotes(event.target.value)} placeholder="Contoh: kebutuhan stok mingguan" />
            </Field>
          </div>
        </div>

        <div className="mt-4 space-y-3">
          {rows.map((row, index) => {
            const factor = unitFactor(row.item, row.unitId)
            const baseQty = baseQuantity(row.item, row.unitId, row.quantity)
            const selectedDevice = row.device
            return (
              <div key={row.key} className="rounded-xl border border-[var(--border-card)] bg-[var(--bg-app-alt)] p-3.5">
                <div className="grid gap-3 lg:grid-cols-12 lg:items-end">
                  <div className="lg:col-span-2">
                    <Field label={`Jenis #${index + 1}`}>
                      <SelectInput
                        value={row.itemType}
                        onChange={(event) =>
                          updateRow(row.key, {
                            itemType: event.target.value as RequestItemType,
                            item: null,
                            deviceId: '',
                            device: null,
                            unitId: '',
                            quantity: event.target.value === 'DEVICE' ? '1' : '',
                          })
                        }
                      >
                        <option value="PRODUCT">Produk</option>
                        <option value="INGREDIENT">Bahan Baku</option>
                        <option value="DEVICE">Perangkat</option>
                      </SelectInput>
                    </Field>
                  </div>
                  <div className="lg:col-span-5">
                    {row.itemType === 'DEVICE' ? (
                      <Field label="Perangkat (Unit Tersedia di Cabang Asal)" required>
                        <DebouncedDeviceSelect
                          mode="unit"
                          value={row.device}
                          valueId={row.deviceId}
                          outletId={sourceOutletId}
                          operationalStatus="AVAILABLE"
                          excludeDeviceIds={rows
                            .filter((other) => other.key !== row.key && other.deviceId !== '')
                            .map((other) => Number(other.deviceId))}
                          onChange={(device) => updateRow(row.key, { deviceId: device?.id ?? '', device })}
                          placeholder={sourceOutletId === '' ? 'Pilih cabang asal dahulu' : 'Pilih unit perangkat...'}
                          ariaLabel={`Pilih perangkat baris ${index + 1}`}
                          disabled={sourceOutletId === ''}
                          testId={`transfer-device-select-${index + 1}`}
                        />
                      </Field>
                    ) : (
                      <Field label="Item" required>
                        <DebouncedItemSelect
                          outletId={sourceOutletId}
                          itemType={row.itemType}
                          value={row.item}
                          onChange={(next) => updateRow(row.key, { item: next, unitId: next ? defaultUnitForItem(next) : '' })}
                          ariaLabel={`Cari item transfer baris ${index + 1}`}
                        />
                      </Field>
                    )}
                  </div>
                  <div className="lg:col-span-2">
                    <Field label="Kuantitas" required>
                      <TextInput
                        type="number"
                        min={row.itemType === 'DEVICE' ? 1 : 0}
                        step={row.itemType === 'DEVICE' ? 1 : 0.0001}
                        value={row.itemType === 'DEVICE' ? '1' : row.quantity}
                        disabled={row.itemType === 'DEVICE'}
                        onChange={(event) => updateRow(row.key, { quantity: event.target.value })}
                      />
                    </Field>
                  </div>
                  <div className="lg:col-span-2">
                    <Field label="Satuan">
                      {row.itemType === 'DEVICE' ? (
                        <TextInput value="PCS" disabled />
                      ) : (
                        <SelectInput
                          value={row.unitId}
                          onChange={(event) => updateRow(row.key, { unitId: event.target.value === '' ? '' : Number(event.target.value) })}
                          disabled={!row.item}
                        >
                          <option value="">Satuan...</option>
                          {(row.item?.conversions ?? []).map((conversion) => (
                            <option key={conversion.unit_id} value={conversion.unit_id}>
                              {conversion.unit_code}
                            </option>
                          ))}
                        </SelectInput>
                      )}
                    </Field>
                  </div>
                  <div className="flex justify-end lg:col-span-1">
                    <Button
                      variant="danger"
                      aria-label="Hapus baris"
                      disabled={rows.length === 1}
                      onClick={() => setRows((prev) => prev.filter((item) => item.key !== row.key))}
                    >
                      <Trash2 className="h-3.5 w-3.5" />
                    </Button>
                  </div>
                  <div className="lg:col-span-12">
                    <div className="rounded-xl border border-[var(--border-card)] bg-[var(--bg-surface)] px-3 py-2 text-[11px] text-[var(--text-secondary)]">
                      {row.itemType === 'DEVICE' ? (
                        selectedDevice ? (
                          <p className="flex flex-wrap items-center gap-2">
                            <Badge tone="info">{deviceTypeLabel(selectedDevice.device_type)}</Badge>
                            <span className="font-mono font-semibold text-[var(--text-primary)]">{selectedDevice.device_code}</span>
                            <span>{selectedDevice.device_name}</span>
                            {(selectedDevice.brand || selectedDevice.model_name) && (
                              <span>· {[selectedDevice.brand, selectedDevice.model_name].filter(Boolean).join(' ')}</span>
                            )}
                            {selectedDevice.serial_number && <span>· S/N {selectedDevice.serial_number}</span>}
                            {selectedDevice.room_name && <span>· Ruang {selectedDevice.room_name}</span>}
                            <span>· 1 unit</span>
                          </p>
                        ) : (
                          <p>Pilih unit perangkat berstatus tersedia di cabang asal. Kuantitas terkunci 1 unit per perangkat.</p>
                        )
                      ) : row.item ? (
                        <p>
                          Konversi: <span className="font-semibold text-[var(--text-primary)]">{formatNumber(Number(row.quantity) || 0)} {row.item.conversions.find((c) => c.unit_id === row.unitId)?.unit_code ?? row.item.unit_code}</span>{' '}
                          → <span className="font-semibold text-[var(--text-primary)]">{formatNumber(baseQty)} {row.item.unit_code}</span>{' '}
                          (rasio ×{formatNumber(factor)}).
                        </p>
                      ) : (
                        <p>Pilih item untuk melihat konversi ke satuan dasar.</p>
                      )}
                    </div>
                  </div>
                </div>
              </div>
            )
          })}
          <div className="flex flex-wrap gap-2">
            <Button variant="secondary" onClick={() => setRows((prev) => [...prev, emptyTransferItem(prev.length)])}>
              <Plus className="h-3.5 w-3.5" />
              Tambah Barang
            </Button>
            <Button
              variant="secondary"
              onClick={() =>
                setRows((prev) => [
                  ...prev,
                  { ...emptyTransferItem(prev.length), itemType: 'DEVICE', quantity: '1' },
                ])
              }
            >
              <Plus className="h-3.5 w-3.5" />
              Tambah Perangkat
            </Button>
          </div>
        </div>

        <div className="mt-5 flex justify-end gap-2 border-t border-[var(--border-card)] pt-4">
          <Button variant="ghost" onClick={onClose} disabled={mutation.isPending}>
            Batal
          </Button>
          <Button
            variant="primary"
            disabled={mutation.isPending}
            onClick={() => {
              const nextError = validate()
              setError(nextError)
              if (!nextError) mutation.mutate()
            }}
          >
            {mutation.isPending ? 'Menyimpan...' : 'Simpan Pengajuan'}
          </Button>
        </div>
      </div>
    </div>
  )
}

function TransferDetailDialog({ transferId, onClose }: { transferId: string; onClose: () => void }) {
  const queryClient = useQueryClient()
  const [mode, setMode] = useState<'view' | 'ship' | 'receive'>('view')
  const [shipOpen, setShipOpen] = useState(false)
  const [error, setError] = useState<string | null>(null)

  const transferQuery = useQuery({
    queryKey: ['inventory-transfer-detail', transferId],
    queryFn: () => inventoryApi.getTransfer(transferId),
  })
  const transfer = transferQuery.data

  const refresh = () => {
    setError(null)
    setMode('view')
    void queryClient.invalidateQueries({ queryKey: ['inventory-transfer-detail', transferId] })
    void queryClient.invalidateQueries({ queryKey: ['inventory-transfers'] })
    void queryClient.invalidateQueries({ queryKey: ['inventory-transfers-kpi'] })
    void queryClient.invalidateQueries({ queryKey: ['inventory-stocks'] })
    void queryClient.invalidateQueries({ queryKey: ['inventory-stocks-low'] })
    void queryClient.invalidateQueries({ queryKey: ['inventory-movements'] })
    void queryClient.invalidateQueries({ queryKey: ['inventory-batches'] })
    void queryClient.invalidateQueries({ queryKey: ['inventory-audit'] })
  }

  const approveMutation = useMutation({
    mutationFn: () => inventoryApi.approveTransfer(transferId),
    onSuccess: refresh,
    onError: (err) => setError(extractErrorMessage(err, 'Gagal menyetujui transfer')),
  })
  const cancelMutation = useMutation({
    mutationFn: () => inventoryApi.cancelTransfer(transferId, 'Dibatalkan dari halaman transfer'),
    onSuccess: refresh,
    onError: (err) => setError(extractErrorMessage(err, 'Gagal membatalkan transfer')),
  })

  const canApprove = transfer?.status === 'REQUESTED'
  const canShip = transfer?.status === 'APPROVED'
  const canReceive = transfer?.status === 'IN_TRANSIT'
  const canCancel = transfer?.status === 'REQUESTED' || transfer?.status === 'APPROVED'

  return (
    <div className="fixed inset-0 z-50 flex items-center justify-center bg-slate-950/60 p-4 backdrop-blur-xs">
      <div className="max-h-[92vh] w-full max-w-4xl overflow-y-auto rounded-2xl border border-[var(--border-card)] bg-[var(--bg-surface)] p-6 shadow-2xl">
        <div className="mb-4 flex items-start justify-between gap-3 border-b border-[var(--border-card)] pb-4">
          <div>
            <h2 className="text-lg font-bold text-[var(--text-primary)]">
              {transfer ? transfer.transfer_number : 'Detail Transfer'}
            </h2>
            <p className="mt-1 text-xs text-[var(--text-secondary)]">
              {transfer ? `${transfer.source_outlet_name} → ${transfer.target_outlet_name}` : 'Memuat detail...'}
            </p>
          </div>
          <Button variant="ghost" onClick={onClose} aria-label="Tutup">
            Tutup
          </Button>
        </div>

        {error && (
          <div className="mb-4">
            <Alert tone="error" onClose={() => setError(null)}>
              {error}
            </Alert>
          </div>
        )}

        {transferQuery.isLoading || !transfer ? (
          <LoadingBlock label="Memuat detail transfer..." />
        ) : (
          <div className="space-y-4">
            <div className="flex flex-wrap items-center gap-2">
              <Badge tone={transferStatusTone(transfer.status)}>{transferStatusLabel(transfer.status)}</Badge>
              <LineageLinkButton documentType="STOCK_TRANSFER" documentId={transfer.id} />
              <DocumentActionMenu
                docType="STOCK_TRANSFER"
                sourceRef={transfer.id}
                documentNumber={transfer.transfer_number}
              />
              {transfer.shipment && (
                <>
                  <Badge tone="info">SHP {transfer.shipment.shipment_number}</Badge>
                  <Link
                    to={`/delivery/shipments?shipment_id=${transfer.shipment.id}`}
                    className="inline-flex items-center gap-1.5 rounded-xl border border-[var(--border-card)] px-3.5 py-2 text-xs font-semibold text-[var(--text-primary)] transition hover:border-[var(--primary)] hover:text-[var(--primary)]"
                  >
                    <Truck className="h-4 w-4" />
                    Lihat Surat Jalan
                  </Link>
                  <LineageLinkButton documentType="SHIPMENT" documentId={transfer.shipment.id} />
                </>
              )}
              <span className="text-xs text-[var(--text-secondary)]">
                Diajukan {formatDateTime(transfer.requested_at)} oleh {transfer.requested_by_name || 'Sistem'}
              </span>
              {transfer.approved_by_name && (
                <span className="text-xs text-[var(--text-secondary)]">· Disetujui {transfer.approved_by_name}</span>
              )}
            </div>

            <div className="grid gap-3 sm:grid-cols-2 lg:grid-cols-5">
              <div className="rounded-xl border border-[var(--border-card)] bg-[var(--bg-app-alt)] px-3.5 py-2.5">
                <p className="text-[10px] font-bold uppercase tracking-wider text-[var(--text-secondary)]">Total Item</p>
                <p className="mt-1 text-sm font-semibold text-[var(--text-primary)]">{transfer.items.length} baris</p>
              </div>
              <div className="rounded-xl border border-[var(--border-card)] bg-[var(--bg-app-alt)] px-3.5 py-2.5">
                <p className="text-[10px] font-bold uppercase tracking-wider text-[var(--text-secondary)]">Kurir</p>
                <p className="mt-1 text-sm font-semibold text-[var(--text-primary)]">
                  {transfer.shipment?.courier_name || '—'}
                </p>
                {transfer.shipment?.driver_name && (
                  <p className="mt-0.5 text-[11px] text-[var(--text-secondary)]">
                    {transfer.shipment.driver_name}
                    {transfer.shipment.vehicle_plate_number ? ` · ${transfer.shipment.vehicle_plate_number}` : ''}
                  </p>
                )}
              </div>
              <div className="rounded-xl border border-[var(--border-card)] bg-[var(--bg-app-alt)] px-3.5 py-2.5">
                <p className="text-[10px] font-bold uppercase tracking-wider text-[var(--text-secondary)]">Nomor Resi</p>
                <p className="mt-1 font-mono text-sm font-semibold text-[var(--text-primary)]">
                  {transfer.shipment?.tracking_number || '—'}
                </p>
              </div>
              <div className="rounded-xl border border-[var(--border-card)] bg-[var(--bg-app-alt)] px-3.5 py-2.5">
                <p className="text-[10px] font-bold uppercase tracking-wider text-[var(--text-secondary)]">Estimasi Tiba</p>
                <p className="mt-1 text-sm font-semibold text-[var(--text-primary)]">
                  {transfer.shipment?.estimated_arrival ? formatDateTime(transfer.shipment.estimated_arrival) : '—'}
                </p>
              </div>
              <div className="rounded-xl border border-[var(--border-card)] bg-[var(--bg-app-alt)] px-3.5 py-2.5">
                <p className="text-[10px] font-bold uppercase tracking-wider text-[var(--text-secondary)]">Ongkos Kirim</p>
                <p className="mt-1 text-sm font-semibold text-[var(--text-primary)]">
                  {formatRupiah(transfer.shipment?.shipping_cost ?? 0)}
                </p>
              </div>
            </div>

            <div className="overflow-hidden rounded-xl border border-[var(--border-card)]">
              <table className="w-full text-left text-xs">
                <thead>
                  <tr className="border-b border-[var(--border-card)] bg-[var(--bg-muted)]/50 text-[10px] font-bold uppercase tracking-wider text-[var(--text-secondary)]">
                    <th className="px-3 py-2">Item</th>
                    <th className="px-3 py-2">Batch / ED</th>
                    <th className="px-3 py-2 text-right">Diminta</th>
                    <th className="px-3 py-2 text-right">Dikirim</th>
                    <th className="px-3 py-2 text-right">Diterima</th>
                    <th className="px-3 py-2 text-right">Rusak</th>
                  </tr>
                </thead>
                <tbody>
                  {transfer.items.map((item) => (
                    <tr key={item.id} className="border-b border-[var(--border-card)] last:border-b-0">
                      <td className="px-3 py-2">
                        <p className="font-semibold text-[var(--text-primary)]">{item.item_name}</p>
                        <p className="mt-0.5 font-mono text-[10px] text-[var(--text-secondary)]">
                          {item.item_code} · {itemTypeLabel(item.item_type)}
                        </p>
                        {item.item_type === 'DEVICE' && (
                          <p className="mt-0.5 text-[10px] text-[var(--text-secondary)]">
                            {[item.device_code, deviceTypeLabel(item.device_type ?? 'OTHER'), item.serial_number ? `S/N ${item.serial_number}` : null]
                              .filter(Boolean)
                              .join(' · ')}
                          </p>
                        )}
                      </td>
                      <td className="px-3 py-2 text-[var(--text-secondary)]">
                        {item.item_type === 'DEVICE' ? (
                          <span className="font-mono text-[10px]">{item.serial_number || 'Tanpa nomor seri'}</span>
                        ) : (
                          <>
                            <span className="block font-mono text-[10px]">{item.batch_number || 'FEFO otomatis'}</span>
                            <span>{item.expiry_date ? formatDateTime(item.expiry_date) : '—'}</span>
                          </>
                        )}
                      </td>
                      <td className="px-3 py-2 text-right font-semibold text-[var(--text-primary)]">
                        {formatNumber(item.quantity_requested)} {item.unit_code}
                      </td>
                      <td className="px-3 py-2 text-right text-[var(--text-primary)]">
                        {formatNumber(item.quantity_sent)} {item.unit_code}
                      </td>
                      <td className="px-3 py-2 text-right text-[var(--text-primary)]">
                        {formatNumber(item.quantity_received)} {item.unit_code}
                      </td>
                      <td className="px-3 py-2 text-right text-rose-600 dark:text-rose-400">
                        {formatNumber(item.quantity_damaged)} {item.unit_code}
                      </td>
                    </tr>
                  ))}
                </tbody>
              </table>
            </div>

            {transfer.notes && <p className="text-xs text-[var(--text-secondary)]">Catatan: {transfer.notes}</p>}

            <PermissionGuard permission="accounting:journal:read">
              <JournalEntriesPanel documentType="STOCK_TRANSFER" documentId={transfer.id} />
            </PermissionGuard>

            {mode === 'ship' && (
              <ShipTransferForm
                transfer={transfer}
                onCancel={() => setMode('view')}
                onSuccess={refresh}
              />
            )}
            {mode === 'receive' && (
              <ReceiveTransferForm transfer={transfer} onCancel={() => setMode('view')} onSuccess={refresh} />
            )}

            {mode === 'view' && (
              <div className="flex flex-wrap justify-end gap-2 border-t border-[var(--border-card)] pt-4">
                {canCancel && (
                  <PermissionGuard permission="inventory:transfer:request">
                    <Button variant="danger" disabled={cancelMutation.isPending} onClick={() => cancelMutation.mutate()}>
                      <PackageX className="h-3.5 w-3.5" />
                      Batalkan Transfer
                    </Button>
                  </PermissionGuard>
                )}
                {canApprove && (
                  <PermissionGuard permission="inventory:transfer:approve">
                    <Button variant="primary" disabled={approveMutation.isPending} onClick={() => approveMutation.mutate()}>
                      <CheckCircle2 className="h-3.5 w-3.5" />
                      {approveMutation.isPending ? 'Menyetujui...' : 'Setujui Transfer'}
                    </Button>
                  </PermissionGuard>
                )}
                {canShip && (
                  <PermissionGuard permission="delivery:shipment:create">
                    <Button variant="primary" onClick={() => setShipOpen(true)}>
                      <Truck className="h-3.5 w-3.5" />
                      Proses Pengiriman (Surat Jalan)
                    </Button>
                  </PermissionGuard>
                )}
                {canReceive && (
                  <PermissionGuard permission="inventory:transfer:request">
                    <Button variant="primary" onClick={() => setMode('receive')}>
                      <PackageCheck className="h-3.5 w-3.5" />
                      Verifikasi Penerimaan
                    </Button>
                  </PermissionGuard>
                )}
              </div>
            )}
          </div>
        )}
        {shipOpen && transfer && (
          <TransferShipmentModal transfer={transfer} onClose={() => setShipOpen(false)} onCreated={refresh} />
        )}
      </div>
    </div>
  )
}

function ShipTransferForm({
  transfer,
  onCancel,
  onSuccess,
}: {
  transfer: TransferRow
  onCancel: () => void
  onSuccess: () => void
}) {
  const [selectedCourier, setSelectedCourier] = useState<Courier | null>(null)
  const courierId = selectedCourier?.id ?? ''
  const [trackingNumber, setTrackingNumber] = useState('')
  const [estimatedArrival, setEstimatedArrival] = useState('')
  const [shippingCost, setShippingCost] = useState('0')
  const [notes, setNotes] = useState('')
  const [quantities, setQuantities] = useState<Record<string, string>>(() =>
    Object.fromEntries(transfer.items.map((item) => [item.id, String(item.quantity_requested)])),
  )
  const [error, setError] = useState<string | null>(null)

  const mutation = useMutation({
    mutationFn: () => {
      const payload: TransferShipPayload = {
        courier_id: courierId === '' ? null : Number(courierId),
        tracking_number: trackingNumber.trim() ? trackingNumber.trim() : null,
        estimated_arrival: estimatedArrival ? `${estimatedArrival}T00:00:00` : null,
        shipping_cost: Number(shippingCost) > 0 ? Number(shippingCost) : 0,
        notes: notes.trim() ? notes.trim() : null,
        items: transfer.items.map((item) => ({
          id: item.id,
          quantity_sent: Number(quantities[item.id] ?? item.quantity_requested),
          serial_ids: [],
        })),
      }
      return inventoryApi.shipTransfer(transfer.id, payload)
    },
    onSuccess,
    onError: (err) => setError(extractErrorMessage(err, 'Gagal mengirim transfer')),
  })

  return (
    <div className="rounded-xl border border-[var(--border-card)] bg-[var(--bg-app-alt)] p-4">
      <h3 className="flex items-center gap-2 text-sm font-bold text-[var(--text-primary)]">
        <Send className="h-4 w-4" />
        Pengiriman Transfer
      </h3>
      <p className="mt-1 text-[11px] text-[var(--text-secondary)]">
        Stok cabang asal akan dipotong otomatis mengikuti FEFO saat pengiriman dicatat.
      </p>

      {error && (
        <div className="mt-3">
          <Alert tone="error" onClose={() => setError(null)}>
            {error}
          </Alert>
        </div>
      )}

      <div className="mt-3 grid gap-3 lg:grid-cols-12 lg:items-end">
        <div className="lg:col-span-3">
          <Field label="Kurir">
            <DebouncedCourierSelect
              value={selectedCourier}
              onChange={setSelectedCourier}
              placeholder="Tanpa kurir"
              ariaLabel="Kurir pengiriman transfer"
              testId="transfer-ship-courier"
            />
          </Field>
        </div>
        <div className="lg:col-span-3">
          <Field label="Nomor Resi">
            <TextInput value={trackingNumber} onChange={(event) => setTrackingNumber(event.target.value)} placeholder="Contoh: JNE-00123" />
          </Field>
        </div>
        <div className="lg:col-span-2">
          <Field label="Estimasi Tiba">
            <TextInput type="date" min={todayDateInput()} value={estimatedArrival} onChange={(event) => setEstimatedArrival(event.target.value)} />
          </Field>
        </div>
        <div className="lg:col-span-2">
          <Field label="Ongkos Kirim (Rp)" hint="Dibebankan otomatis sebagai landed cost saat barang diterima.">
            <TextInput
              type="number"
              min="0"
              step="0.01"
              value={shippingCost}
              onChange={(event) => setShippingCost(event.target.value)}
              aria-label="Ongkos kirim transfer"
            />
          </Field>
        </div>
        <div className="lg:col-span-2">
          <Field label="Catatan">
            <TextInput value={notes} onChange={(event) => setNotes(event.target.value)} />
          </Field>
        </div>
      </div>

      <div className="mt-3 space-y-2">
        {transfer.items.map((item) => (
          <div key={item.id} className="grid gap-2 rounded-lg border border-[var(--border-card)] bg-[var(--bg-surface)] px-3 py-2 lg:grid-cols-12 lg:items-center">
            <div className="lg:col-span-7">
              <p className="text-xs font-semibold text-[var(--text-primary)]">{item.item_name}</p>
              <p className="text-[10px] text-[var(--text-secondary)]">
                Diminta {formatNumber(item.quantity_requested)} {item.unit_code} · {item.batch_number || 'Batch FEFO'}
              </p>
            </div>
            <div className="lg:col-span-5">
              <Field label={`Kuantitas Kirim (${item.unit_code})`}>
                <TextInput
                  type="number"
                  min="0"
                  step="0.0001"
                  value={quantities[item.id] ?? ''}
                  onChange={(event) => setQuantities((prev) => ({ ...prev, [item.id]: event.target.value }))}
                />
              </Field>
            </div>
          </div>
        ))}
      </div>

      <div className="mt-3 flex justify-end gap-2">
        <Button variant="ghost" onClick={onCancel} disabled={mutation.isPending}>
          Kembali
        </Button>
        <Button variant="primary" disabled={mutation.isPending} onClick={() => mutation.mutate()}>
          {mutation.isPending ? 'Mengirim...' : 'Kirim Transfer'}
        </Button>
      </div>
    </div>
  )
}

function ReceiveTransferForm({
  transfer,
  onCancel,
  onSuccess,
}: {
  transfer: TransferRow
  onCancel: () => void
  onSuccess: () => void
}) {
  const [notes, setNotes] = useState('')
  const [received, setReceived] = useState<Record<string, string>>(() =>
    Object.fromEntries(transfer.items.map((item) => [item.id, String(Math.max(0, item.quantity_sent - item.quantity_received))])),
  )
  const [damaged, setDamaged] = useState<Record<string, string>>(() =>
    Object.fromEntries(transfer.items.map((item) => [item.id, '0'])),
  )
  const [deviceCondition, setDeviceCondition] = useState<Record<string, 'GOOD' | 'DAMAGED'>>(() =>
    Object.fromEntries(transfer.items.map((item) => [item.id, 'GOOD'])),
  )
  const [error, setError] = useState<string | null>(null)

  const mutation = useMutation({
    mutationFn: () => {
      const payload: TransferReceivePayload = {
        notes: notes.trim() ? notes.trim() : null,
        items: transfer.items.map((item) => {
          if (item.item_type === 'DEVICE') {
            const remaining = Math.max(0, item.quantity_sent - item.quantity_received - item.quantity_damaged)
            const condition = deviceCondition[item.id] ?? 'GOOD'
            return {
              id: item.id,
              quantity_received: condition === 'GOOD' ? remaining : 0,
              quantity_damaged: condition === 'DAMAGED' ? remaining : 0,
              serial_ids: [],
            }
          }
          return {
            id: item.id,
            quantity_received: Number(received[item.id] ?? 0),
            quantity_damaged: Number(damaged[item.id] ?? 0),
            serial_ids: [],
          }
        }),
      }
      return inventoryApi.receiveTransfer(transfer.id, payload)
    },
    onSuccess,
    onError: (err) => setError(extractErrorMessage(err, 'Gagal mencatat penerimaan transfer')),
  })

  return (
    <div className="rounded-xl border border-[var(--border-card)] bg-[var(--bg-app-alt)] p-4">
      <h3 className="flex items-center gap-2 text-sm font-bold text-[var(--text-primary)]">
        <PackageCheck className="h-4 w-4" />
        Verifikasi Penerimaan
      </h3>
      <p className="mt-1 text-[11px] text-[var(--text-secondary)]">
        Barang baik masuk ke batch cabang tujuan dengan tanggal kedaluwarsa yang sama; barang rusak dicatat sebagai Waste.
      </p>

      {error && (
        <div className="mt-3">
          <Alert tone="error" onClose={() => setError(null)}>
            {error}
          </Alert>
        </div>
      )}

      <div className="mt-3 space-y-2">
        {transfer.items.map((item) => (
          <div key={item.id} className="grid gap-2 rounded-lg border border-[var(--border-card)] bg-[var(--bg-surface)] px-3 py-2 lg:grid-cols-12 lg:items-center">
            <div className="lg:col-span-6">
              <p className="text-xs font-semibold text-[var(--text-primary)]">{item.item_name}</p>
              <p className="text-[10px] text-[var(--text-secondary)]">
                {item.item_type === 'DEVICE'
                  ? [item.device_code, deviceTypeLabel(item.device_type ?? 'OTHER'), item.serial_number ? `S/N ${item.serial_number}` : null]
                      .filter(Boolean)
                      .join(' · ')
                  : `Dikirim ${formatNumber(item.quantity_sent)} ${item.unit_code} · ${item.batch_number || '—'}`}
              </p>
              {item.item_type === 'DEVICE' && (
                <p className="text-[10px] text-[var(--text-secondary)]">Dikirim 1 {item.unit_code || 'PCS'}</p>
              )}
            </div>
            {item.item_type === 'DEVICE' ? (
              <div className="lg:col-span-6">
                <Field label="Kondisi Saat Diterima">
                  <SelectInput
                    aria-label={`Kondisi perangkat ${item.item_name}`}
                    value={deviceCondition[item.id] ?? 'GOOD'}
                    onChange={(event) =>
                      setDeviceCondition((prev) => ({ ...prev, [item.id]: event.target.value as 'GOOD' | 'DAMAGED' }))
                    }
                  >
                    <option value="GOOD">Baik (tersedia untuk digunakan)</option>
                    <option value="DAMAGED">Rusak (masuk perawatan & pemusnahan otomatis)</option>
                  </SelectInput>
                </Field>
              </div>
            ) : (
              <>
                <div className="lg:col-span-3">
                  <Field label={`Baik (${item.unit_code})`}>
                    <TextInput
                      type="number"
                      min="0"
                      step="0.0001"
                      value={received[item.id] ?? ''}
                      onChange={(event) => setReceived((prev) => ({ ...prev, [item.id]: event.target.value }))}
                    />
                  </Field>
                </div>
                <div className="lg:col-span-3">
                  <Field label={`Rusak (${item.unit_code})`}>
                    <TextInput
                      type="number"
                      min="0"
                      step="0.0001"
                      value={damaged[item.id] ?? ''}
                      onChange={(event) => setDamaged((prev) => ({ ...prev, [item.id]: event.target.value }))}
                    />
                  </Field>
                </div>
              </>
            )}
          </div>
        ))}
      </div>

      <div className="mt-3">
        <Field label="Catatan Penerimaan">
          <TextArea rows={2} value={notes} onChange={(event) => setNotes(event.target.value)} />
        </Field>
      </div>

      <div className="mt-3 flex justify-end gap-2">
        <Button variant="ghost" onClick={onCancel} disabled={mutation.isPending}>
          Kembali
        </Button>
        <Button variant="primary" disabled={mutation.isPending} onClick={() => mutation.mutate()}>
          {mutation.isPending ? 'Menyimpan...' : 'Simpan Penerimaan'}
        </Button>
      </div>
    </div>
  )
}
