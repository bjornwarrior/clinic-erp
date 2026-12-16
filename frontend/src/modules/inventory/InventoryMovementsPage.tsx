import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query'
import { ArrowLeftRight, ChevronDown, ChevronRight, Plus, Search, Sparkles, Trash2 } from 'lucide-react'
import { useState } from 'react'
import { useSearchParams } from 'react-router-dom'
import { extractErrorMessage } from '../../api/client'
import { PermissionGuard } from '../../components/PermissionGuard'
import { useAuth } from '../../contexts/auth-context'
import { formatDate, formatDateTime, formatNumber } from '../catalog/format'
import {
  Alert,
  Badge,
  Button,
  EmptyState,
  Field,
  LoadingBlock,
  PageHeader,
  SectionCard,
  SelectInput,
  TextArea,
  TextInput,
} from '../catalog/ui'
import { inventoryApi } from './api'
import { formatAuditValue, itemTypeLabel, movementTypeLabel } from './format'
import { DebouncedItemSelect } from './ItemPicker'
import { baseQuantity, defaultUnitForItem, unitFactor } from './UnitInput'
import { deviceApi } from '../master/device/api'
import { deviceTypeLabel } from '../master/device/labels'
import type {
  FEFORequestPayload,
  FEFOResult,
  InventoryItemType,
  ManualMovementItemPayload,
  ManualMovementPayload,
  MovementFilter,
  MovementRow,
  RequestItemType,
  SearchItem,
} from './types'

const PAGE_SIZE = 20

const MOVEMENT_TYPES = [
  'PURCHASE_RECEIPT',
  'RETURN_IN',
  'ADJUSTMENT',
  'TRANSFER_IN',
  'TRANSFER_OUT',
  'SALE',
  'WASTE',
  'RECIPE_DEDUCT',
  'BOM_DEDUCT',
  'OPNAME',
]

const DEVICE_MOVEMENT_TYPES = ['ROOM_RELOCATION', 'MAINTENANCE_OUT', 'MAINTENANCE_IN', 'ADJUSTMENT_IN']

const SUGGESTED_DIRECTION: Record<string, 'IN' | 'OUT'> = {
  PURCHASE_RECEIPT: 'IN',
  RETURN_IN: 'IN',
  TRANSFER_IN: 'IN',
  TRANSFER_OUT: 'OUT',
  SALE: 'OUT',
  WASTE: 'OUT',
  RECIPE_DEDUCT: 'OUT',
  BOM_DEDUCT: 'OUT',
  ADJUSTMENT: 'IN',
  OPNAME: 'OUT',
  ROOM_RELOCATION: 'OUT',
  MAINTENANCE_OUT: 'OUT',
  MAINTENANCE_IN: 'IN',
  ADJUSTMENT_IN: 'IN',
}

function directionTone(direction: string): 'success' | 'danger' {
  return direction === 'IN' ? 'success' : 'danger'
}

export function InventoryMovementsPage() {
  const { activeOutletId } = useAuth()
  const [searchParams] = useSearchParams()
  const quickItem = searchParams.get('item')
  const [outletId, setOutletId] = useState<number | ''>(activeOutletId ?? '')
  const [itemType, setItemType] = useState<InventoryItemType | 'DEVICE' | ''>('')
  const [movementType, setMovementType] = useState('')
  const [startDate, setStartDate] = useState('')
  const [endDate, setEndDate] = useState('')
  const [search, setSearch] = useState(searchParams.get('search') ?? quickItem ?? '')
  const [page, setPage] = useState(1)
  const [movementOpen, setMovementOpen] = useState(Boolean(quickItem))
  const [expanded, setExpanded] = useState<Set<string>>(() => new Set())

  const optionsQuery = useQuery({ queryKey: ['inventory-options'], queryFn: inventoryApi.options })
  const filter: MovementFilter = {
    outlet_id: outletId,
    item_type: itemType,
    movement_type: movementType,
    start_date: startDate,
    end_date: endDate,
    search,
    page,
    limit: PAGE_SIZE,
  }
  const movementsQuery = useQuery({
    queryKey: ['inventory-movements', filter],
    queryFn: () => inventoryApi.listMovements(filter),
  })

  const rows = movementsQuery.data?.data ?? []
  const meta = movementsQuery.data?.meta
  const totalPages = meta?.total_pages ?? 1
  const currentPage = Math.min(page, Math.max(1, totalPages))

  const toggleExpanded = (id: string) => {
    setExpanded((prev) => {
      const next = new Set(prev)
      if (next.has(id)) next.delete(id)
      else next.add(id)
      return next
    })
  }

  const resetFilter = () => {
    setOutletId(activeOutletId ?? '')
    setItemType('')
    setMovementType('')
    setStartDate('')
    setEndDate('')
    setSearch('')
    setPage(1)
  }

  return (
    <div className="space-y-6">
      <PageHeader
        eyebrow="Inventory"
        title="Kartu Stok & Mutasi"
        description="Ledger mutasi persediaan append-only. Mutasi keluar otomatis memotong batch sesuai FEFO di dalam satu transaksi atomik."
        actions={
          <PermissionGuard permission="inventory:movement:create">
            <Button variant="primary" onClick={() => setMovementOpen(true)}>
              <ArrowLeftRight className="h-4 w-4" />
              Catat Mutasi
            </Button>
          </PermissionGuard>
        }
      />

      <FEFOPreviewCard outletOptions={optionsQuery.data?.outlets ?? []} defaultOutletId={outletId} />

      <SectionCard
        title="Filter Kartu Stok"
        description="Telusuri riwayat mutasi masuk dan keluar persediaan berdasarkan cabang, item, jenis transaksi, serta rentang tanggal."
      >
        <div className="grid gap-3 md:grid-cols-2 lg:grid-cols-12 lg:items-end">
          <div className="lg:col-span-2">
            <Field label="Cabang">
              <SelectInput
                aria-label="Filter cabang"
                value={outletId}
                onChange={(event) => {
                  setOutletId(event.target.value === '' ? '' : Number(event.target.value))
                  setPage(1)
                }}
              >
                <option value="">Semua cabang</option>
                {(optionsQuery.data?.outlets ?? []).map((outlet) => (
                  <option key={outlet.id} value={outlet.id}>
                    {outlet.name}
                  </option>
                ))}
              </SelectInput>
            </Field>
          </div>
          <div className="lg:col-span-2">
            <Field label="Jenis Item">
              <SelectInput
                aria-label="Filter jenis item"
                value={itemType}
                onChange={(event) => {
                  setItemType(event.target.value as InventoryItemType | 'DEVICE' | '')
                  setPage(1)
                }}
              >
                <option value="">Semua jenis item</option>
                <option value="PRODUCT">Produk</option>
                <option value="INGREDIENT">Bahan Baku</option>
                <option value="DEVICE">Perangkat</option>
              </SelectInput>
            </Field>
          </div>
          <div className="lg:col-span-2">
            <Field label="Jenis Mutasi">
              <SelectInput
                aria-label="Filter jenis mutasi"
                value={movementType}
                onChange={(event) => {
                  setMovementType(event.target.value)
                  setPage(1)
                }}
              >
                <option value="">Semua jenis mutasi</option>
                {[...MOVEMENT_TYPES, ...DEVICE_MOVEMENT_TYPES].map((type) => (
                  <option key={type} value={type}>
                    {movementTypeLabel(type)}
                  </option>
                ))}
              </SelectInput>
            </Field>
          </div>
          <div className="lg:col-span-2">
            <Field label="Dari Tanggal">
              <TextInput
                type="date"
                aria-label="Tanggal awal"
                value={startDate}
                onChange={(event) => {
                  setStartDate(event.target.value)
                  setPage(1)
                }}
              />
            </Field>
          </div>
          <div className="lg:col-span-2">
            <Field label="Sampai Tanggal">
              <TextInput
                type="date"
                aria-label="Tanggal akhir"
                value={endDate}
                onChange={(event) => {
                  setEndDate(event.target.value)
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
                  placeholder="Nomor / referensi..."
                  className="pl-10"
                  aria-label="Cari mutasi"
                />
              </div>
            </Field>
          </div>
          <div className="flex items-end justify-end lg:col-span-12">
            <Button variant="ghost" onClick={resetFilter}>
              Reset Filter
            </Button>
          </div>
        </div>

    </SectionCard>

      {movementsQuery.isError && (
        <Alert tone="error">{extractErrorMessage(movementsQuery.error, 'Gagal memuat kartu stok')}</Alert>
      )}

      {movementsQuery.isLoading ? (
        <LoadingBlock label="Memuat kartu stok..." />
      ) : rows.length === 0 ? (
        <EmptyState
          icon={ArrowLeftRight}
          title="Belum ada mutasi stok"
          description="Mutasi muncul setelah saldo awal, penerimaan, penjualan, atau penyesuaian dicatat."
        />
      ) : (
        <div className="overflow-hidden rounded-2xl border border-[var(--border-card)] bg-[var(--bg-surface)] shadow-xs">
          <div className="overflow-x-auto">
            <table className="w-full min-w-[1040px] border-collapse text-left text-sm">
              <thead>
                <tr className="border-b border-[var(--border-card)] bg-[var(--bg-muted)]/60 text-[10px] font-bold uppercase tracking-wider text-[var(--text-secondary)]">
                  <th className="px-3 py-3" />
                  <th className="px-3 py-3">Nomor Mutasi</th>
                  <th className="px-3 py-3">Waktu</th>
                  <th className="px-3 py-3">Jenis</th>
                  <th className="px-3 py-3">Cabang</th>
                  <th className="px-3 py-3">Sumber / Referensi</th>
                  <th className="px-3 py-3">Dicatat Oleh</th>
                  <th className="px-3 py-3 text-center">Item</th>
                </tr>
              </thead>
              <tbody>
                {rows.map((row) => {
                  const isOpen = expanded.has(row.id)
                  return (
                    <MovementTableRow
                      key={row.id}
                      row={row}
                      isOpen={isOpen}
                      onToggle={() => toggleExpanded(row.id)}
                    />
                  )
                })}
              </tbody>
            </table>
          </div>
          <div className="flex flex-col items-center justify-between gap-2 border-t border-[var(--border-card)] px-5 py-3 text-xs text-[var(--text-secondary)] sm:flex-row">
            <span>
              Menampilkan {rows.length} dari {formatNumber(meta?.total_items ?? rows.length)} mutasi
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

      {movementOpen && (
        <MovementDialog
          outletOptions={optionsQuery.data?.outlets ?? []}
          defaultOutletId={outletId}
          onClose={() => setMovementOpen(false)}
        />
      )}
    </div>
  )
}

function MovementTableRow({ row, isOpen, onToggle }: { row: MovementRow; isOpen: boolean; onToggle: () => void }) {
  return (
    <>
      <tr className="border-b border-[var(--border-card)] last:border-b-0 hover:bg-[var(--bg-muted)]/30">
        <td className="px-3 py-3">
          <button
            type="button"
            onClick={onToggle}
            aria-label={isOpen ? 'Tutup rincian mutasi' : 'Buka rincian mutasi'}
            className="inline-flex h-7 w-7 items-center justify-center rounded-lg border border-[var(--border-card)] text-[var(--text-secondary)] hover:border-[var(--primary)] hover:text-[var(--primary)]"
          >
            {isOpen ? <ChevronDown className="h-4 w-4" /> : <ChevronRight className="h-4 w-4" />}
          </button>
        </td>
        <td className="px-3 py-3">
          <p className="font-mono text-xs font-semibold text-[var(--text-primary)]">{row.movement_number}</p>
          <p className="mt-0.5 text-[11px] text-[var(--text-secondary)]">
  {formatSourceDocumentType(row.source_document_type)}
          </p>
        </td>
        <td className="px-3 py-3 text-xs text-[var(--text-secondary)]">{formatDateTime(row.posted_at)}</td>
        <td className="px-3 py-3">
          <div className="flex flex-col items-start gap-1">
            <Badge tone="primary">{movementTypeLabel(row.movement_type)}</Badge>
            <Badge tone={directionTone(directionFromType(row.movement_type))}>
              {directionFromType(row.movement_type) === 'IN' ? 'Masuk' : 'Keluar'}
            </Badge>
          </div>
        </td>
        <td className="px-3 py-3 text-xs text-[var(--text-secondary)]">{row.outlet_name}</td>
        <td className="px-3 py-3 text-xs text-[var(--text-secondary)]">
          {row.reference_number || row.notes || '—'}
        </td>
        <td className="px-3 py-3 text-xs text-[var(--text-secondary)]">{row.created_by_name || 'Sistem'}</td>
        <td className="px-3 py-3 text-center text-xs font-semibold text-[var(--text-primary)]">{row.details.length}</td>
      </tr>
      {isOpen && (
        <tr className="border-b border-[var(--border-card)] bg-[var(--bg-app-alt)]/70">
          <td />
          <td colSpan={7} className="px-3 py-3">
            <div className="overflow-hidden rounded-xl border border-[var(--border-card)] bg-[var(--bg-surface)]">
              <table className="w-full text-left text-xs">
                <thead>
                  <tr className="border-b border-[var(--border-card)] bg-[var(--bg-muted)]/50 text-[10px] font-bold uppercase tracking-wider text-[var(--text-secondary)]">
                    <th className="px-3 py-2">Item</th>
                    <th className="px-3 py-2">Jenis</th>
                    <th className="px-3 py-2">Perangkat / Ruangan</th>
                    <th className="px-3 py-2 text-right">Kuantitas</th>
                    <th className="px-3 py-2 text-right">Harga Satuan</th>
                    <th className="px-3 py-2">Batch</th>
                    <th className="px-3 py-2">Kedaluwarsa</th>
                  </tr>
                </thead>
                <tbody>
                  {row.details.map((detail) => (
                    <tr key={detail.id} className="border-b border-[var(--border-card)] last:border-b-0">
                      <td className="px-3 py-2">
                        <span className="font-semibold text-[var(--text-primary)]">{detail.item_name}</span>
                        <span className="ml-2 font-mono text-[10px] text-[var(--text-secondary)]">{detail.item_code}</span>
                      </td>
                      <td className="px-3 py-2 text-[var(--text-secondary)]">{itemTypeLabel(detail.item_type)}</td>
                      <td className="px-3 py-2 text-[var(--text-secondary)]">
                        {detail.item_type === 'DEVICE' ? (
                          <div className="space-y-0.5">
                            <span className="block font-mono text-[10px] font-semibold text-[var(--text-primary)]">{detail.device_code || detail.item_code}</span>
                            <span className="block">{deviceTypeLabel(detail.device_type ?? 'OTHER')}</span>
                            {detail.serial_number && <span className="block">S/N {detail.serial_number}</span>}
                            {detail.room_name && <span className="block">Ruang {detail.room_name}</span>}
                          </div>
                        ) : (
                          <span>—</span>
                        )}
                      </td>
                      <td className="px-3 py-2 text-right font-semibold text-[var(--text-primary)]">
                        {formatNumber(detail.quantity)}
                      </td>
                      <td className="px-3 py-2 text-right text-[var(--text-secondary)]">
                        {detail.unit_cost === null ? '—' : formatAuditValue(detail.unit_cost)}
                      </td>
                      <td className="px-3 py-2 font-mono text-[10px] text-[var(--text-secondary)]">
                        {detail.batch_number || '—'}
                      </td>
                      <td className="px-3 py-2 text-[var(--text-secondary)]">{formatDate(detail.expiry_date)}</td>
                    </tr>
                  ))}
                </tbody>
              </table>
            </div>
          </td>
        </tr>
      )}
    </>
  )
}

function directionFromType(type: string): 'IN' | 'OUT' {
  return SUGGESTED_DIRECTION[type] ?? 'OUT'
}

function FEFOPreviewCard({
  outletOptions,
  defaultOutletId,
}: {
  outletOptions: Array<{ id: number; name: string }>
  defaultOutletId: number | ''
}) {
  const [outletId, setOutletId] = useState<number | ''>(defaultOutletId)
  const [itemType, setItemType] = useState<InventoryItemType>('PRODUCT')
  const [item, setItem] = useState<SearchItem | null>(null)
  const [unitId, setUnitId] = useState<number | ''>('')
  const [quantity, setQuantity] = useState('')
  const [result, setResult] = useState<FEFOResult | null>(null)
  const [error, setError] = useState<string | null>(null)

  const convertedQty = baseQuantity(item, unitId, quantity)
  const factor = unitFactor(item, unitId)

  const mutation = useMutation({
    mutationFn: () => {
      if (!item) throw new Error('Item belum dipilih')
      const payload: FEFORequestPayload = {
        outlet_id: outletId === '' ? null : Number(outletId),
        item_type: item.item_type,
        product_id: item.product_id,
        ingredient_id: item.ingredient_id,
        quantity: convertedQty,
      }
      return inventoryApi.previewFEFO(payload)
    },
    onSuccess: (data) => {
      setError(null)
      setResult(data)
    },
    onError: (err) => setError(extractErrorMessage(err, 'Gagal menghitung alokasi FEFO')),
  })

  return (
    <SectionCard
      title="Simulasi Alokasi FEFO"
      description="Perkirakan batch mana yang akan dipotong lebih dulu tanpa mengubah saldo. Urutan: kedaluwarsa terdekat, lalu batch terlama."
    >
      <div className="grid gap-3 lg:grid-cols-12 lg:items-end">
        <div className="lg:col-span-3">
          <Field label="Cabang">
            <SelectInput value={outletId} onChange={(event) => setOutletId(event.target.value === '' ? '' : Number(event.target.value))}>
              <option value="">Pilih cabang...</option>
              {outletOptions.map((outlet) => (
                <option key={outlet.id} value={outlet.id}>
                  {outlet.name}
                </option>
              ))}
            </SelectInput>
          </Field>
        </div>
        <div className="lg:col-span-2">
          <Field label="Jenis Item">
            <SelectInput
              value={itemType}
              onChange={(event) => {
                setItemType(event.target.value as InventoryItemType)
                setItem(null)
                setUnitId('')
                setResult(null)
              }}
            >
              <option value="PRODUCT">Produk</option>
              <option value="INGREDIENT">Bahan Baku</option>
            </SelectInput>
          </Field>
        </div>
        <div className="lg:col-span-4">
          <Field label="Item">
            <DebouncedItemSelect
              outletId={outletId}
              itemType={itemType}
              value={item}
              onChange={(next) => {
                setItem(next)
                setUnitId(next ? defaultUnitForItem(next) : '')
                setResult(null)
              }}
              ariaLabel="Cari item simulasi FEFO"
            />
          </Field>
        </div>
        <div className="lg:col-span-3">
          <Field label="Kuantitas">
            <TextInput type="number" min="0" step="0.0001" value={quantity} onChange={(event) => setQuantity(event.target.value)} />
          </Field>
        </div>
        <div className="lg:col-span-3">
          <Field label="Satuan Input">
            <SelectInput
              value={unitId}
              onChange={(event) => {
                setUnitId(event.target.value === '' ? '' : Number(event.target.value))
                setResult(null)
              }}
              disabled={!item}
            >
              <option value="">Pilih satuan...</option>
              {(item?.conversions ?? []).map((conversion) => (
                <option key={conversion.unit_id} value={conversion.unit_id}>
                  {conversion.unit_name} ({conversion.unit_code})
                </option>
              ))}
            </SelectInput>
          </Field>
        </div>
        <div className="lg:col-span-2">
          <Button
            variant="secondary"
            disabled={mutation.isPending}
            onClick={() => {
              if (!item || convertedQty <= 0) {
                setError('Pilih item dan isi kuantitas lebih dari 0.')
                return
              }
              mutation.mutate()
            }}
          >
            <Sparkles className="h-3.5 w-3.5" />
            Hitung
          </Button>
        </div>
        <div className="lg:col-span-7 rounded-xl border border-[var(--border-card)] bg-[var(--bg-app-alt)] px-3.5 py-2.5 text-[11px] text-[var(--text-secondary)]">
          {item ? (
            <p>
              Konversi: <span className="font-semibold text-[var(--text-primary)]">{formatNumber(Number(quantity) || 0)} {item.conversions.find((conversion) => conversion.unit_id === unitId)?.unit_code ?? item.unit_code}</span>{' '}
              setara <span className="font-semibold text-[var(--text-primary)]">{formatNumber(convertedQty)} {item.unit_code}</span>{' '}
              (rasio ×{formatNumber(factor)}). Simulasi dihitung dalam satuan dasar.
            </p>
          ) : (
            <p>Pilih item untuk melihat preview konversi ke satuan dasar.</p>
          )}
        </div>
      </div>

      {error && (
        <div className="mt-3">
          <Alert tone="error" onClose={() => setError(null)}>
            {error}
          </Alert>
        </div>
      )}

      {result && (
        <div className="mt-4 space-y-3">
          <div className="flex flex-wrap items-center gap-2 text-xs text-[var(--text-secondary)]">
            <Badge tone={result.shortage > 0 ? 'danger' : 'success'}>
              {result.shortage > 0 ? 'Stok kurang' : 'Stok cukup'}
            </Badge>
            <span>Diminta {formatNumber(result.requested)} {item?.unit_code ?? ''}</span>
            <span>· Teralokasi {formatNumber(result.allocated)} {item?.unit_code ?? ''}</span>
            {result.shortage > 0 && <span className="font-semibold text-rose-500">· Kurang {formatNumber(result.shortage)}</span>}
          </div>
          <div className="overflow-hidden rounded-xl border border-[var(--border-card)]">
            <table className="w-full text-left text-xs">
              <thead>
                <tr className="border-b border-[var(--border-card)] bg-[var(--bg-muted)]/50 text-[10px] font-bold uppercase tracking-wider text-[var(--text-secondary)]">
                  <th className="px-3 py-2">Batch</th>
                  <th className="px-3 py-2">Kedaluwarsa</th>
                  <th className="px-3 py-2 text-right">Diambil</th>
                  <th className="px-3 py-2 text-right">Sisa Batch</th>
                </tr>
              </thead>
              <tbody>
                {result.allocations.map((allocation) => (
                  <tr key={allocation.batch_id} className="border-b border-[var(--border-card)] last:border-b-0">
                    <td className="px-3 py-2 font-mono text-[11px] text-[var(--text-primary)]">{allocation.batch_number}</td>
                    <td className="px-3 py-2 text-[var(--text-secondary)]">{formatDate(allocation.expiry_date)}</td>
                    <td className="px-3 py-2 text-right font-semibold text-[var(--text-primary)]">
                      {formatNumber(allocation.quantity)} {item?.unit_code ?? ''}
                    </td>
                    <td className="px-3 py-2 text-right text-[var(--text-secondary)]">{formatNumber(allocation.remaining)}</td>
                  </tr>
                ))}
              </tbody>
            </table>
          </div>
        </div>
      )}
    </SectionCard>
  )
}

interface MovementRowForm {
  key: string
  itemType: RequestItemType
  item: SearchItem | null
  deviceId: number | ''
  roomId: number | ''
  unitId: number | ''
  quantity: string
  unitCost: string
  batchNumber: string
  expiryDate: string
}

function emptyMovementRow(index: number): MovementRowForm {
  return {
    key: `row-${Date.now()}-${index}`,
    itemType: 'PRODUCT',
    item: null,
    deviceId: '',
    roomId: '',
    unitId: '',
    quantity: '',
    unitCost: '',
    batchNumber: '',
    expiryDate: '',
  }
}

function MovementDialog({
  outletOptions,
  defaultOutletId,
  onClose,
}: {
  outletOptions: Array<{ id: number; name: string }>
  defaultOutletId: number | ''
  onClose: () => void
}) {
  const queryClient = useQueryClient()
  const [outletId, setOutletId] = useState<number | ''>(defaultOutletId)
  const [movementType, setMovementType] = useState('ADJUSTMENT')
  const [direction, setDirection] = useState<'IN' | 'OUT'>('IN')
  const [reference, setReference] = useState('')
  const [notes, setNotes] = useState('')
  const [reason, setReason] = useState('')
  const [rows, setRows] = useState<MovementRowForm[]>([emptyMovementRow(0)])
  const [error, setError] = useState<string | null>(null)

  const hasDevice = rows.some((row) => row.itemType === 'DEVICE')
  const movementTypeOptions = hasDevice ? DEVICE_MOVEMENT_TYPES : MOVEMENT_TYPES

  const deviceStatusFilter = movementType === 'MAINTENANCE_IN' ? 'MAINTENANCE' : 'AVAILABLE'
  const deviceQuery = useQuery({
    queryKey: ['inventory-movement-devices', outletId, deviceStatusFilter],
    queryFn: () =>
      deviceApi.list({
        outlet_id: outletId === '' ? '' : Number(outletId),
        operational_status: deviceStatusFilter,
        limit: 100,
      }),
    enabled: outletId !== '',
    staleTime: 15_000,
  })
  const availableDevices = deviceQuery.data?.data ?? []

  const roomQuery = useQuery({
    queryKey: ['inventory-movement-rooms', outletId],
    queryFn: () => deviceApi.options(outletId === '' ? '' : Number(outletId)),
    enabled: outletId !== '' && movementType === 'ROOM_RELOCATION',
    staleTime: 60_000,
  })
  const roomOptions = roomQuery.data?.rooms ?? []

  const mutation = useMutation({
    mutationFn: () => {
      const items: ManualMovementItemPayload[] = rows.map((row) => {
        if (row.itemType === 'DEVICE') {
          return {
            item_type: 'DEVICE',
            product_id: null,
            ingredient_id: null,
            device_id: row.deviceId === '' ? null : Number(row.deviceId),
            room_id: row.roomId === '' ? null : Number(row.roomId),
            quantity: 1,
          }
        }
        return {
          item_type: row.item?.item_type ?? row.itemType,
          product_id: row.item?.product_id ?? null,
          ingredient_id: row.item?.ingredient_id ?? null,
          quantity: Number(row.quantity),
          unit_cost: row.unitCost.trim() ? Number(row.unitCost) : null,
          input_unit_id: row.unitId === '' ? null : Number(row.unitId),
          batch_number: direction === 'IN' && row.batchNumber.trim() ? row.batchNumber.trim() : null,
          expiry_date: direction === 'IN' && row.expiryDate ? row.expiryDate : null,
        }
      })
      const payload: ManualMovementPayload = {
        outlet_id: outletId === '' ? null : Number(outletId),
        movement_type: movementType,
        direction,
        reference_number: reference.trim() ? reference.trim() : null,
        notes: notes.trim() ? notes.trim() : null,
        reason: reason.trim() ? reason.trim() : null,
        items,
      }
      return inventoryApi.createMovement(payload)
    },
    onSuccess: () => {
      void queryClient.invalidateQueries({ queryKey: ['inventory-movements'] })
      void queryClient.invalidateQueries({ queryKey: ['inventory-stocks'] })
      void queryClient.invalidateQueries({ queryKey: ['inventory-stocks-low'] })
      void queryClient.invalidateQueries({ queryKey: ['inventory-batches'] })
      void queryClient.invalidateQueries({ queryKey: ['inventory-batches-near'] })
      void queryClient.invalidateQueries({ queryKey: ['inventory-audit'] })
      void queryClient.invalidateQueries({ queryKey: ['inventory-item-search'] })
      onClose()
    },
    onError: (err) => setError(extractErrorMessage(err, 'Gagal mencatat mutasi stok')),
  })

  const validate = (): string | null => {
    if (outletId === '') return 'Cabang wajib dipilih.'
    if (rows.length === 0) return 'Minimal satu item mutasi.'
    const deviceRows = rows.filter((row) => row.itemType === 'DEVICE')
    if (deviceRows.length > 0 && deviceRows.length !== rows.length) {
      return 'Mutasi perangkat tidak dapat dicampur dengan produk atau bahan baku dalam satu dokumen.'
    }
    if (deviceRows.length > 0 && !DEVICE_MOVEMENT_TYPES.includes(movementType)) {
      return 'Pilih jenis aksi perangkat yang sesuai.'
    }
    for (let i = 0; i < rows.length; i += 1) {
      if (rows[i].itemType === 'DEVICE') {
        if (rows[i].deviceId === '') return `Perangkat pada baris ${i + 1} belum dipilih.`
        if (movementType === 'ROOM_RELOCATION' && rows[i].roomId === '') {
          return `Ruangan tujuan pada baris ${i + 1} wajib dipilih.`
        }
        continue
      }
      if (!rows[i].item) return `Item pada baris ${i + 1} belum dipilih.`
      if (Number(rows[i].quantity) <= 0) return `Kuantitas pada baris ${i + 1} harus lebih besar dari 0.`
    }
    return null
  }

  const updateRow = (key: string, patch: Partial<MovementRowForm>) => {
    setRows((prev) => prev.map((row) => (row.key === key ? { ...row, ...patch } : row)))
  }

  return (
    <div className="fixed inset-0 z-50 flex items-center justify-center bg-slate-950/60 p-4 backdrop-blur-xs">
      <div className="max-h-[92vh] w-full max-w-5xl overflow-y-auto rounded-2xl border border-[var(--border-card)] bg-[var(--bg-surface)] p-6 shadow-2xl">
        <div className="mb-4 flex items-start justify-between gap-3 border-b border-[var(--border-card)] pb-4">
          <div>
            <h2 className="text-lg font-bold text-[var(--text-primary)]">Catat Mutasi Stok</h2>
            <p className="text-xs text-[var(--text-secondary)]">
              Pilih item lewat pencarian AJAX, masukkan kuantitas dalam satuan kemasan, dan konversi ke satuan dasar dihitung otomatis.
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
          <div className="lg:col-span-3">
            <Field label="Cabang" required>
              <SelectInput value={outletId} onChange={(event) => setOutletId(event.target.value === '' ? '' : Number(event.target.value))}>
                <option value="">Pilih cabang...</option>
                {outletOptions.map((outlet) => (
                  <option key={outlet.id} value={outlet.id}>
                    {outlet.name}
                  </option>
                ))}
              </SelectInput>
            </Field>
          </div>
          <div className="lg:col-span-3">
            <Field label="Jenis Mutasi" required>
              <SelectInput
                value={movementType}
                onChange={(event) => {
                  const next = event.target.value
                  setMovementType(next)
                  setDirection(SUGGESTED_DIRECTION[next] ?? 'IN')
                }}
              >
                {movementTypeOptions.map((type) => (
                  <option key={type} value={type}>
                    {movementTypeLabel(type)}
                  </option>
                ))}
              </SelectInput>
            </Field>
          </div>
          <div className="lg:col-span-2">
            <Field label="Arah" required>
              <SelectInput value={direction} onChange={(event) => setDirection(event.target.value as 'IN' | 'OUT')}>
                <option value="IN">Masuk</option>
                <option value="OUT">Keluar</option>
              </SelectInput>
            </Field>
          </div>
          <div className="lg:col-span-4">
            <Field label="Referensi">
              <TextInput value={reference} onChange={(event) => setReference(event.target.value)} placeholder="Contoh: PO-2026-001" />
            </Field>
          </div>
        </div>

        <div className="mt-4 space-y-3">
          {rows.map((row, index) => {
            const baseQty = baseQuantity(row.item, row.unitId, row.quantity)
            const factor = unitFactor(row.item, row.unitId)
            const unitCode =
              row.item?.conversions.find((conversion) => conversion.unit_id === row.unitId)?.unit_code ??
              row.item?.unit_code ??
              ''
            return (
              <div key={row.key} className="rounded-xl border border-[var(--border-card)] bg-[var(--bg-app-alt)] p-3.5">
                <div className="grid gap-3 lg:grid-cols-12 lg:items-end">
                  <div className="lg:col-span-2">
                    <Field label={`Jenis #${index + 1}`}>
                      <SelectInput
                        value={row.itemType}
                        onChange={(event) => {
                          const nextType = event.target.value as RequestItemType
                          const nextRows = rows.map((candidate) =>
                            candidate.key === row.key
                              ? { ...candidate, itemType: nextType, item: null, deviceId: '' as const, roomId: '' as const, unitId: '' as const, quantity: nextType === 'DEVICE' ? '1' : '' }
                              : candidate,
                          )
                          setRows(nextRows)
                          const anyDevice = nextRows.some((candidate) => candidate.itemType === 'DEVICE')
                          const allDevice = nextRows.every((candidate) => candidate.itemType === 'DEVICE')
                          if (nextType === 'DEVICE') {
                            if (!DEVICE_MOVEMENT_TYPES.includes(movementType)) {
                              setMovementType('ROOM_RELOCATION')
                              setDirection('OUT')
                            }
                          } else if (!anyDevice) {
                            setMovementType('ADJUSTMENT')
                            setDirection('IN')
                          } else if (!allDevice && DEVICE_MOVEMENT_TYPES.includes(movementType)) {
                            setMovementType('ADJUSTMENT')
                            setDirection('IN')
                          }
                        }}
                      >
                        <option value="PRODUCT">Produk</option>
                        <option value="INGREDIENT">Bahan Baku</option>
                        <option value="DEVICE">Perangkat</option>
                      </SelectInput>
                    </Field>
                  </div>
                  <div className="lg:col-span-5">
                    {row.itemType === 'DEVICE' ? (
                      <Field label="Perangkat" required>
                        <SelectInput
                          aria-label={`Pilih perangkat baris ${index + 1}`}
                          value={row.deviceId}
                          onChange={(event) => updateRow(row.key, { deviceId: event.target.value === '' ? '' : Number(event.target.value) })}
                          disabled={outletId === ''}
                        >
                          <option value="">{outletId === '' ? 'Pilih cabang dahulu' : 'Pilih unit perangkat...'}</option>
                          {availableDevices
                            .filter((device) => rows.every((other) => other.key === row.key || other.deviceId !== device.id))
                            .map((device) => (
                              <option key={device.id} value={device.id}>
                                {[device.device_code, device.device_name, device.serial_number, deviceTypeLabel(device.device_type)]
                                  .filter(Boolean)
                                  .join(' · ')}
                              </option>
                            ))}
                        </SelectInput>
                      </Field>
                    ) : (
                      <Field label="Item" required>
                        <DebouncedItemSelect
                          outletId={outletId}
                          itemType={row.itemType}
                          value={row.item}
                          onChange={(next) =>
                            updateRow(row.key, {
                              item: next,
                              unitId: next ? defaultUnitForItem(next) : '',
                            })
                          }
                          ariaLabel={`Cari item baris ${index + 1}`}
                        />
                      </Field>
                    )}
                  </div>
                  {row.itemType === 'DEVICE' && movementType === 'ROOM_RELOCATION' && (
                    <div className="lg:col-span-3">
                      <Field label="Ruangan Tujuan" required>
                        <SelectInput
                          aria-label={`Ruangan tujuan baris ${index + 1}`}
                          value={row.roomId}
                          onChange={(event) => updateRow(row.key, { roomId: event.target.value === '' ? '' : Number(event.target.value) })}
                          disabled={outletId === ''}
                        >
                          <option value="">Pilih ruangan...</option>
                          {roomOptions.map((room) => (
                            <option key={room.id} value={room.id}>
                              {room.name}
                            </option>
                          ))}
                        </SelectInput>
                      </Field>
                    </div>
                  )}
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
                    <Field label="Satuan Input">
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
                      onClick={() => setRows((prev) => prev.filter((item) => item.key !== row.key))}
                      disabled={rows.length === 1}
                    >
                      <Trash2 className="h-3.5 w-3.5" />
                    </Button>
                  </div>

                  {row.itemType !== 'DEVICE' && (
                    <>
                      <div className="lg:col-span-2">
                        <Field label="Harga Satuan">
                          <TextInput
                            type="number"
                            min="0"
                            step="0.01"
                            value={row.unitCost}
                            onChange={(event) => updateRow(row.key, { unitCost: event.target.value })}
                          />
                        </Field>
                      </div>
                      {direction === 'IN' ? (
                        <>
                          <div className="lg:col-span-3">
                            <Field label="Nomor Batch">
                              <TextInput
                                value={row.batchNumber}
                                onChange={(event) => updateRow(row.key, { batchNumber: event.target.value })}
                                placeholder="Otomatis bila kosong"
                              />
                            </Field>
                          </div>
                          <div className="lg:col-span-3">
                            <Field label="Kedaluwarsa">
                              <TextInput
                                type="date"
                                value={row.expiryDate}
                                onChange={(event) => updateRow(row.key, { expiryDate: event.target.value })}
                              />
                            </Field>
                          </div>
                        </>
                      ) : null}
                    </>
                  )}
                  <div className={row.itemType === 'DEVICE' ? 'lg:col-span-12' : direction === 'IN' ? 'lg:col-span-4' : 'lg:col-span-10'}>
                    <div className="rounded-xl border border-[var(--border-card)] bg-[var(--bg-surface)] px-3 py-2 text-[11px] text-[var(--text-secondary)]">
                      {row.itemType === 'DEVICE' ? (
                        <p>
                          {movementType === 'ROOM_RELOCATION'
                            ? 'Perangkat dipindahkan ke ruangan tujuan tanpa mengubah saldo stok.'
                            : movementType === 'MAINTENANCE_OUT'
                              ? 'Status perangkat diubah menjadi Dalam Perawatan.'
                              : movementType === 'MAINTENANCE_IN'
                                ? 'Perawatan selesai dan perangkat kembali Tersedia.'
                                : 'Perangkat dicatat sebagai penyesuaian masuk dan kembali Tersedia.'}{' '}
                          Kuantitas tetap 1 unit dan tidak memotong batch atau saldo.
                        </p>
                      ) : row.item ? (
                        <p>
                          Konversi: <span className="font-semibold text-[var(--text-primary)]">{formatNumber(Number(row.quantity) || 0)} {unitCode}</span>{' '}
                          → <span className="font-semibold text-[var(--text-primary)]">{formatNumber(baseQty)} {row.item.unit_code}</span>{' '}
                          (rasio ×{formatNumber(factor)}).{direction === 'OUT' ? ' Batch dipotong otomatis mengikuti FEFO.' : ''}
                        </p>
                      ) : (
                        <p>{direction === 'OUT' ? 'Pilih item; batch keluar dipotong otomatis mengikuti FEFO.' : 'Pilih item untuk melihat konversi satuan.'}</p>
                      )}
                    </div>
                  </div>
                </div>
              </div>
            )
          })}
          <div className="flex flex-wrap gap-2">
            <Button variant="secondary" onClick={() => setRows((prev) => [...prev, emptyMovementRow(prev.length)])}>
              <Plus className="h-3.5 w-3.5" />
              Tambah Barang
            </Button>
            <Button
              variant="secondary"
              onClick={() => {
                setRows((prev) => [
                  ...prev,
                  { ...emptyMovementRow(prev.length), itemType: 'DEVICE', quantity: '1' },
                ])
                if (!DEVICE_MOVEMENT_TYPES.includes(movementType)) {
                  setMovementType('ROOM_RELOCATION')
                  setDirection('OUT')
                }
              }}
            >
              <Plus className="h-3.5 w-3.5" />
              Tambah Perangkat
            </Button>
          </div>
        </div>

        <div className="mt-4 grid gap-4 lg:grid-cols-2">
          <Field label="Catatan">
            <TextArea rows={2} value={notes} onChange={(event) => setNotes(event.target.value)} />
          </Field>
          <Field label="Alasan">
            <TextArea rows={2} value={reason} onChange={(event) => setReason(event.target.value)} />
          </Field>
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
            {mutation.isPending ? 'Menyimpan...' : 'Simpan Mutasi'}
          </Button>
        </div>
      </div>
    </div>
  )
}

const SOURCE_DOCUMENT_LABELS: Record<string, string> = {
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
};

function formatSourceDocumentType(rawType?: string | null): string {
  const normalized = (rawType || 'MANUAL').trim().toUpperCase();
  if (SOURCE_DOCUMENT_LABELS[normalized]) {
    return SOURCE_DOCUMENT_LABELS[normalized];
  }
  // Fallback aman: hilangkan seluruh '_' agar kode baru dari backend tetap rapi
  return normalized
    .replace(/_/g, ' ')
    .toLowerCase()
    .replace(/\b\w/g, (char) => char.toUpperCase());
}