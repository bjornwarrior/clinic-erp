import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query'
import {
  AlertTriangle,
  ArrowLeftRight,
  Boxes,
  CalendarClock,
  ChevronDown,
  ChevronRight,
  History,
  Layers,
  PackagePlus,
  Pencil,
  Search,
} from 'lucide-react'
import { useMemo, useState } from 'react'
import { Link } from 'react-router-dom'
import { extractErrorMessage } from '../../api/client'
import { PermissionGuard } from '../../components/PermissionGuard'
import { useAuth } from '../../contexts/auth-context'
import { formatDate, formatNumber } from '../catalog/format'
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
import { expiryStatusLabel, expiryTone, itemTypeLabel } from './format'
import { DebouncedItemSelect } from './ItemPicker'
import { defaultUnitForItem, UnitQuantityFields } from './UnitInput'
import type {
  InventoryItemType,
  OpeningBalancePayload,
  SearchItem,
  StockFilter,
  StockRow,
} from './types'

const PAGE_SIZE = 20

function qty(value: number, unitCode: string): string {
  return `${formatNumber(value)} ${unitCode}`.trim()
}

export function InventoryStocksPage() {
  const { activeOutletId } = useAuth()
  const [outletId, setOutletId] = useState<number | ''>(activeOutletId ?? '')
  const [itemType, setItemType] = useState<InventoryItemType | ''>('')
  const [lowStock, setLowStock] = useState(false)
  const [search, setSearch] = useState('')
  const [page, setPage] = useState(1)
  const [openingOpen, setOpeningOpen] = useState(false)
  const [expanded, setExpanded] = useState<Set<string>>(() => new Set())
  const [reorderTarget, setReorderTarget] = useState<StockRow | null>(null)

  const consolidated = outletId === ''
  const optionsQuery = useQuery({ queryKey: ['inventory-options'], queryFn: inventoryApi.options })

  const filter: StockFilter = {
    outlet_id: outletId,
    item_type: itemType,
    low_stock: lowStock,
    consolidated,
    search,
    page,
    limit: PAGE_SIZE,
  }

  const stocksQuery = useQuery({
    queryKey: ['inventory-stocks', filter],
    queryFn: () => inventoryApi.listStocks(filter),
  })
  const lowStockQuery = useQuery({
    queryKey: ['inventory-stocks-low', outletId, itemType, consolidated],
    queryFn: () =>
      inventoryApi.listStocks({
        outlet_id: outletId,
        item_type: itemType,
        low_stock: true,
        consolidated,
        page: 1,
        limit: 1,
      }),
  })
  const nearExpiryQuery = useQuery({
    queryKey: ['inventory-batches-near', outletId],
    queryFn: () => inventoryApi.listBatches({ outlet_id: outletId, expiry_status: 'CRITICAL', page: 1, limit: 1 }),
  })

  const rows = stocksQuery.data?.data ?? []
  const meta = stocksQuery.data?.meta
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

  return (
    <div className="space-y-6">
      <PageHeader
        eyebrow="Inventory"
        title="Saldo Stok"
        description="Pantau saldo, sebaran lot FEFO, status kedaluwarsa, dan batas minimum persediaan. Pilih Semua Cabang untuk mode konsolidasi nasional."
        actions={
          <PermissionGuard permission="inventory:stock:adjust">
            <Button variant="primary" onClick={() => setOpeningOpen(true)}>
              <PackagePlus className="h-4 w-4" />
              Catat Saldo Awal
            </Button>
          </PermissionGuard>
        }
      />

      <div className="grid gap-3 sm:grid-cols-3">
        <StatCard label="Total Baris Stok" value={formatNumber(meta?.total_items ?? 0)} subtext="Sesuai filter aktif" />
        <StatCard
          label="Stok Menipis"
          value={formatNumber(lowStockQuery.data?.meta?.total_items ?? 0)}
          subtext="Di bawah batas minimum"
          tone="warning"
        />
        <StatCard
          label="Batch Kritis"
          value={formatNumber(nearExpiryQuery.data?.meta?.total_items ?? 0)}
          subtext="Kedaluwarsa < 30 hari"
          tone="danger"
        />
      </div>

      <div className="rounded-2xl border border-[var(--border-card)] bg-[var(--bg-surface)] p-4">
        <div className="grid gap-3 md:grid-cols-2 lg:grid-cols-12 lg:items-end">
          <div className="lg:col-span-3">
            <Field label="Cabang">
              <SelectInput
                aria-label="Filter cabang"
                value={outletId}
                onChange={(event) => {
                  setOutletId(event.target.value === '' ? '' : Number(event.target.value))
                  setPage(1)
                }}
              >
                <option value="">Semua Cabang (Konsolidasi)</option>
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
                  setItemType(event.target.value as InventoryItemType | '')
                  setPage(1)
                }}
              >
                <option value="">Semua jenis</option>
                <option value="PRODUCT">Produk</option>
                <option value="INGREDIENT">Bahan Baku</option>
              </SelectInput>
            </Field>
          </div>
          <div className="lg:col-span-3">
            <Field label="Cari Item">
              <div className="relative">
                <Search className="pointer-events-none absolute left-3.5 top-1/2 h-4 w-4 -translate-y-1/2 text-[var(--text-secondary)]" />
                <TextInput
                  value={search}
                  onChange={(event) => {
                    setSearch(event.target.value)
                    setPage(1)
                  }}
                  placeholder="Nama atau kode item..."
                  className="pl-10"
                  aria-label="Cari stok"
                />
              </div>
            </Field>
          </div>
          <div className="lg:col-span-2">
            <Field label="Status">
              <Button
                className="w-full"
                variant={lowStock ? 'primary' : 'secondary'}
                onClick={() => {
                  setLowStock((prev) => !prev)
                  setPage(1)
                }}
              >
                <AlertTriangle className="h-3.5 w-3.5" />
                Stok Menipis
              </Button>
            </Field>
          </div>
          <div className="flex items-center justify-end lg:col-span-2">
            {consolidated ? (
              <Badge tone="info">Mode Konsolidasi</Badge>
            ) : (
              <Badge tone="neutral">Per Cabang</Badge>
            )}
          </div>
        </div>
      </div>

      {stocksQuery.isError && <Alert tone="error">{extractErrorMessage(stocksQuery.error, 'Gagal memuat saldo stok')}</Alert>}

      {stocksQuery.isLoading ? (
        <LoadingBlock label="Memuat saldo stok..." />
      ) : rows.length === 0 ? (
        <EmptyState
          icon={Boxes}
          title="Belum ada saldo stok"
          description="Catat saldo awal atau ubah filter untuk melihat persediaan pada cabang lain."
          action={
            <PermissionGuard permission="inventory:stock:adjust">
              <Button variant="primary" onClick={() => setOpeningOpen(true)}>
                <PackagePlus className="h-3.5 w-3.5" />
                Catat Saldo Awal
              </Button>
            </PermissionGuard>
          }
        />
      ) : (
        <div className="overflow-hidden rounded-2xl border border-[var(--border-card)] bg-[var(--bg-surface)] shadow-xs">
          <div className="overflow-x-auto">
            <table className="w-full min-w-[1180px] border-collapse text-left text-sm">
              <thead>
                <tr className="border-b border-[var(--border-card)] bg-[var(--bg-muted)]/60 text-[10px] font-bold uppercase tracking-wider text-[var(--text-secondary)]">
                  <th className="px-3 py-3" />
                  <th className="px-3 py-3">Item</th>
                  <th className="px-3 py-3">Jenis</th>
                  <th className="px-3 py-3">Cabang / Lokasi</th>
                  <th className="px-3 py-3 text-right">Saldo</th>
                  <th className="px-3 py-3 text-right">Tersedia</th>
                  <th className="px-3 py-3 text-right">Batas Minimum</th>
                  <th className="px-3 py-3">Kedaluwarsa Terdekat</th>
                  <th className="px-3 py-3 text-center">Batch</th>
                  <th className="px-3 py-3">Status</th>
                  <th className="px-3 py-3 text-right">Aksi</th>
                </tr>
              </thead>
              <tbody>
                {rows.map((row) => {
                  const isOpen = expanded.has(row.id)
                  const batchLabel = consolidated
                    ? `${formatNumber(row.outlet_breakdowns.length)} Cabang`
                    : `${formatNumber(row.batch_count)} Batch Aktif`
                  return (
                    <StockTableRow
                      key={row.id}
                      row={row}
                      isOpen={isOpen}
                      batchLabel={batchLabel}
                      onToggle={() => toggleExpanded(row.id)}
                      onEditReorder={() => setReorderTarget(row)}
                    />
                  )
                })}
              </tbody>
            </table>
          </div>
          <div className="flex flex-col items-center justify-between gap-2 border-t border-[var(--border-card)] px-5 py-3 text-xs text-[var(--text-secondary)] sm:flex-row">
            <span>
              Menampilkan {rows.length} dari {formatNumber(meta?.total_items ?? rows.length)} baris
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

      {openingOpen && (
        <OpeningBalanceDialog
          outletOptions={optionsQuery.data?.outlets ?? []}
          defaultOutletId={outletId}
          onClose={() => setOpeningOpen(false)}
        />
      )}

      {reorderTarget && <ReorderPointDialog stock={reorderTarget} onClose={() => setReorderTarget(null)} />}
    </div>
  )
}

function StockTableRow({
  row,
  isOpen,
  batchLabel,
  onToggle,
  onEditReorder,
}: {
  row: StockRow
  isOpen: boolean
  batchLabel: string
  onToggle: () => void
  onEditReorder: () => void
}) {
  return (
    <>
      <tr className="border-b border-[var(--border-card)] last:border-b-0 hover:bg-[var(--bg-muted)]/30">
        <td className="px-3 py-3">
          <button
            type="button"
            onClick={onToggle}
            aria-label={isOpen ? 'Tutup rincian lot' : 'Buka rincian lot'}
            className="inline-flex h-7 w-7 items-center justify-center rounded-lg border border-[var(--border-card)] text-[var(--text-secondary)] hover:border-[var(--primary)] hover:text-[var(--primary)]"
          >
            {isOpen ? <ChevronDown className="h-4 w-4" /> : <ChevronRight className="h-4 w-4" />}
          </button>
        </td>
        <td className="px-3 py-3">
          <p className="text-sm font-semibold text-[var(--text-primary)]">{row.item_name}</p>
          <p className="mt-0.5 font-mono text-[11px] text-[var(--text-secondary)]">{row.item_code}</p>
        </td>
        <td className="px-3 py-3">
          <Badge tone={row.item_type === 'PRODUCT' ? 'info' : 'primary'}>{itemTypeLabel(row.item_type)}</Badge>
        </td>
        <td className="px-3 py-3 text-xs text-[var(--text-secondary)]">
          {row.consolidated ? (
            <Badge tone="info">Semua Cabang</Badge>
          ) : (
            <>
              {row.outlet_name}
              <span className="ml-1 rounded bg-[var(--bg-muted)] px-1.5 py-0.5 text-[10px] uppercase">{row.location_code}</span>
            </>
          )}
        </td>
        <td className="px-3 py-3 text-right text-sm font-semibold text-[var(--text-primary)]">{qty(row.quantity, row.unit_code)}</td>
        <td className="px-3 py-3 text-right text-sm text-[var(--text-primary)]">{qty(row.available_quantity, row.unit_code)}</td>
        <td className="px-3 py-3 text-right text-xs text-[var(--text-secondary)]">
          {qty(Math.max(row.reorder_point, row.min_stock_alert), row.unit_code)}
        </td>
        <td className="px-3 py-3 text-xs text-[var(--text-secondary)]">
          <span className="inline-flex items-center gap-1.5">
            <CalendarClock className="h-3.5 w-3.5" />
            {formatDate(row.nearest_expiry)}
          </span>
        </td>
        <td className="px-3 py-3 text-center">
          <button
            type="button"
            onClick={onToggle}
            className="inline-flex items-center gap-1 rounded-full bg-[var(--bg-muted)] px-2.5 py-1 text-[11px] font-semibold text-[var(--text-primary)] hover:bg-[var(--primary-soft-bg)] hover:text-[var(--primary)]"
          >
            <Layers className="h-3 w-3" />
            {batchLabel}
          </button>
        </td>
        <td className="px-3 py-3">
          <div className="flex flex-col items-start gap-1">
            <Badge tone={row.is_low_stock ? 'warning' : 'success'}>{row.is_low_stock ? 'Menipis' : 'Aman'}</Badge>
            {row.expired_batch_count > 0 && (
              <Badge tone="danger">{formatNumber(row.expired_batch_count)} Batch Kedaluwarsa</Badge>
            )}
            {row.expired_batch_count === 0 && row.critical_batch_count > 0 && (
              <Badge tone="warning">{formatNumber(row.critical_batch_count)} Batch Kritis ED</Badge>
            )}
          </div>
        </td>
        <td className="px-3 py-3">
          <div className="flex flex-col items-end gap-1.5">
            {!row.consolidated && (
              <PermissionGuard permission="inventory:stock:adjust">
                <Button variant="secondary" onClick={onEditReorder} aria-label={`Edit batas minimum ${row.item_name}`}>
                  <Pencil className="h-3.5 w-3.5" />
                  Batas Minimum
                </Button>
              </PermissionGuard>
            )}
            <Link
              to={`/inventory/movements?search=${encodeURIComponent(row.item_code)}`}
              className="inline-flex items-center gap-1.5 rounded-xl px-3.5 py-2 text-xs font-semibold text-[var(--text-secondary)] hover:bg-[var(--bg-muted)]"
            >
              <History className="h-3.5 w-3.5" />
              Kartu Stok
            </Link>
            <Link
              to={`/inventory/movements?item=${encodeURIComponent(row.item_code)}`}
              className="inline-flex items-center gap-1.5 rounded-xl px-3.5 py-2 text-xs font-semibold text-[var(--primary)] hover:bg-[var(--primary-soft-bg)]"
            >
              <ArrowLeftRight className="h-3.5 w-3.5" />
              Catat Mutasi
            </Link>
          </div>
        </td>
      </tr>
      {isOpen && (
        <tr className="border-b border-[var(--border-card)] bg-[var(--bg-app-alt)]/70">
          <td />
          <td colSpan={10} className="px-3 py-3">
            {row.consolidated ? (
              <OutletBreakdownTable row={row} />
            ) : row.batches.length === 0 ? (
              <p className="px-3 py-2 text-xs text-[var(--text-secondary)]">Tidak ada lot aktif untuk item ini.</p>
            ) : (
              <div className="overflow-hidden rounded-xl border border-[var(--border-card)] bg-[var(--bg-surface)]">
                <table className="w-full text-left text-xs">
                  <thead>
                    <tr className="border-b border-[var(--border-card)] bg-[var(--bg-muted)]/50 text-[10px] font-bold uppercase tracking-wider text-[var(--text-secondary)]">
                      <th className="px-3 py-2">Prioritas FEFO</th>
                      <th className="px-3 py-2">Nomor Batch</th>
                      <th className="px-3 py-2 text-right">Sisa Stok</th>
                      <th className="px-3 py-2">Tanggal Kedaluwarsa</th>
                      <th className="px-3 py-2 text-center">Status ED</th>
                    </tr>
                  </thead>
                  <tbody>
                    {row.batches.map((batch) => (
                      <tr key={batch.batch_id} className="border-b border-[var(--border-card)] last:border-b-0">
                        <td className="px-3 py-2">
                          <Badge tone={batch.priority === 1 ? 'primary' : 'neutral'}>#{batch.priority}</Badge>
                        </td>
                        <td className="px-3 py-2 font-mono text-[11px] font-semibold text-[var(--text-primary)]">
                          {batch.batch_number}
                        </td>
                        <td className="px-3 py-2 text-right font-semibold text-[var(--text-primary)]">
                          {qty(batch.quantity, row.unit_code)}
                        </td>
                        <td className="px-3 py-2 text-[var(--text-secondary)]">{formatDate(batch.expiry_date)}</td>
                        <td className="px-3 py-2 text-center">
                          <Badge tone={expiryTone(batch.expiry_status)}>{expiryStatusLabel(batch.expiry_status)}</Badge>
                        </td>
                      </tr>
                    ))}
                  </tbody>
                </table>
              </div>
            )}
          </td>
        </tr>
      )}
    </>
  )
}

function OutletBreakdownTable({ row }: { row: StockRow }) {
  if (row.outlet_breakdowns.length === 0) {
    return <p className="px-3 py-2 text-xs text-[var(--text-secondary)]">Belum ada saldo pada cabang mana pun.</p>
  }
  return (
    <div className="overflow-hidden rounded-xl border border-[var(--border-card)] bg-[var(--bg-surface)]">
      <table className="w-full text-left text-xs">
        <thead>
          <tr className="border-b border-[var(--border-card)] bg-[var(--bg-muted)]/50 text-[10px] font-bold uppercase tracking-wider text-[var(--text-secondary)]">
            <th className="px-3 py-2">Cabang</th>
            <th className="px-3 py-2">Lokasi</th>
            <th className="px-3 py-2 text-right">Saldo</th>
            <th className="px-3 py-2 text-right">Tersedia</th>
            <th className="px-3 py-2 text-right">Batas Minimum</th>
            <th className="px-3 py-2">Kedaluwarsa Terdekat</th>
            <th className="px-3 py-2 text-center">Status</th>
          </tr>
        </thead>
        <tbody>
          {row.outlet_breakdowns.map((outlet) => (
            <tr key={outlet.stock_id} className="border-b border-[var(--border-card)] last:border-b-0">
              <td className="px-3 py-2 font-semibold text-[var(--text-primary)]">{outlet.outlet_name}</td>
              <td className="px-3 py-2">
                <span className="rounded bg-[var(--bg-muted)] px-1.5 py-0.5 text-[10px] uppercase">{outlet.location_code}</span>
              </td>
              <td className="px-3 py-2 text-right font-semibold text-[var(--text-primary)]">
                {qty(outlet.quantity, row.unit_code)}
              </td>
              <td className="px-3 py-2 text-right text-[var(--text-primary)]">{qty(outlet.available_quantity, row.unit_code)}</td>
              <td className="px-3 py-2 text-right text-[var(--text-secondary)]">
                {qty(Math.max(outlet.reorder_point, outlet.min_stock_alert), row.unit_code)}
              </td>
              <td className="px-3 py-2 text-[var(--text-secondary)]">{formatDate(outlet.nearest_expiry)}</td>
              <td className="px-3 py-2 text-center">
                <div className="flex flex-col items-center gap-1">
                  <Badge tone={outlet.is_low_stock ? 'warning' : 'success'}>{outlet.is_low_stock ? 'Menipis' : 'Aman'}</Badge>
                  {outlet.expired_batch_count > 0 && (
                    <Badge tone="danger">{formatNumber(outlet.expired_batch_count)} Kedaluwarsa</Badge>
                  )}
                  {outlet.expired_batch_count === 0 && outlet.critical_batch_count > 0 && (
                    <Badge tone="warning">{formatNumber(outlet.critical_batch_count)} Kritis ED</Badge>
                  )}
                </div>
              </td>
            </tr>
          ))}
        </tbody>
      </table>
    </div>
  )
}

function ReorderPointDialog({ stock, onClose }: { stock: StockRow; onClose: () => void }) {
  const queryClient = useQueryClient()
  const [value, setValue] = useState(String(Math.max(stock.reorder_point, stock.min_stock_alert)))
  const [reason, setReason] = useState('')
  const [error, setError] = useState<string | null>(null)

  const mutation = useMutation({
    mutationFn: () =>
      inventoryApi.setReorderPoint(stock.id, {
        reorder_point: Number(value),
        reason: reason.trim() ? reason.trim() : null,
      }),
    onSuccess: () => {
      void queryClient.invalidateQueries({ queryKey: ['inventory-stocks'] })
      void queryClient.invalidateQueries({ queryKey: ['inventory-stocks-low'] })
      void queryClient.invalidateQueries({ queryKey: ['inventory-audit'] })
      onClose()
    },
    onError: (err) => setError(extractErrorMessage(err, 'Gagal memperbarui batas minimum')),
  })

  return (
    <div className="fixed inset-0 z-50 flex items-center justify-center bg-slate-950/60 p-4 backdrop-blur-xs">
      <div className="w-full max-w-lg rounded-2xl border border-[var(--border-card)] bg-[var(--bg-surface)] p-6 shadow-2xl">
        <h2 className="text-lg font-bold text-[var(--text-primary)]">Edit Batas Minimum</h2>
        <p className="mt-1 text-xs text-[var(--text-secondary)]">
          {stock.item_name} · {stock.outlet_name} · saldo {qty(stock.quantity, stock.unit_code)}
        </p>
        {error && (
          <div className="mt-4">
            <Alert tone="error" onClose={() => setError(null)}>
              {error}
            </Alert>
          </div>
        )}
        <div className="mt-4 grid gap-4 sm:grid-cols-2">
          <Field label={`Batas Minimum (${stock.unit_code})`} required>
            <TextInput type="number" min="0" step="0.0001" value={value} onChange={(event) => setValue(event.target.value)} />
          </Field>
          <div className="rounded-xl border border-[var(--border-card)] bg-[var(--bg-app-alt)] px-3.5 py-2.5 text-[11px] text-[var(--text-secondary)]">
            Nilai sebelumnya {qty(Math.max(stock.reorder_point, stock.min_stock_alert), stock.unit_code)}.
          </div>
        </div>
        <div className="mt-4">
          <Field label="Alasan" hint="Alasan akan tersimpan pada audit inventory.">
            <TextArea rows={2} value={reason} onChange={(event) => setReason(event.target.value)} />
          </Field>
        </div>
        <div className="mt-5 flex justify-end gap-2">
          <Button variant="ghost" onClick={onClose} disabled={mutation.isPending}>
            Batal
          </Button>
          <Button
            variant="primary"
            disabled={mutation.isPending || value.trim() === '' || Number(value) < 0}
            onClick={() => {
              setError(null)
              mutation.mutate()
            }}
          >
            {mutation.isPending ? 'Menyimpan...' : 'Simpan Batas Minimum'}
          </Button>
        </div>
      </div>
    </div>
  )
}

function OpeningBalanceDialog({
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
  const [itemType, setItemType] = useState<InventoryItemType>('PRODUCT')
  const [item, setItem] = useState<SearchItem | null>(null)
  const [unitId, setUnitId] = useState<number | ''>('')
  const [quantity, setQuantity] = useState('')
  const [unitCost, setUnitCost] = useState('')
  const [batchNumber, setBatchNumber] = useState('')
  const [expiryDate, setExpiryDate] = useState('')
  const [reorderPoint, setReorderPoint] = useState('')
  const [reason, setReason] = useState('')
  const [error, setError] = useState<string | null>(null)

  const mutation = useMutation({
    mutationFn: () => {
      if (!item) throw new Error('Item belum dipilih')
      const payload: OpeningBalancePayload = {
        outlet_id: outletId === '' ? null : Number(outletId),
        item_type: item.item_type,
        product_id: item.product_id,
        ingredient_id: item.ingredient_id,
        quantity: Number(quantity),
        unit_cost: unitCost.trim() ? Number(unitCost) : null,
        input_unit_id: unitId === '' ? null : Number(unitId),
        batch_number: batchNumber.trim() ? batchNumber.trim() : null,
        expiry_date: expiryDate ? expiryDate : null,
        reorder_point: reorderPoint.trim() ? Number(reorderPoint) : null,
        reason: reason.trim() ? reason.trim() : null,
        location_code: 'MAIN',
      }
      return inventoryApi.openingBalance(payload)
    },
    onSuccess: () => {
      void queryClient.invalidateQueries({ queryKey: ['inventory-stocks'] })
      void queryClient.invalidateQueries({ queryKey: ['inventory-stocks-low'] })
      void queryClient.invalidateQueries({ queryKey: ['inventory-batches'] })
      void queryClient.invalidateQueries({ queryKey: ['inventory-batches-near'] })
      void queryClient.invalidateQueries({ queryKey: ['inventory-movements'] })
      void queryClient.invalidateQueries({ queryKey: ['inventory-audit'] })
      void queryClient.invalidateQueries({ queryKey: ['inventory-item-search'] })
      onClose()
    },
    onError: (err) => setError(extractErrorMessage(err, 'Gagal menyimpan saldo awal')),
  })

  const validation = useMemo(() => {
    if (outletId === '') return 'Cabang wajib dipilih.'
    if (!item) return 'Item wajib dipilih.'
    if (quantity.trim() === '' || Number(quantity) <= 0) return 'Kuantitas harus lebih besar dari 0.'
    return null
  }, [outletId, item, quantity])

  return (
    <div className="fixed inset-0 z-50 flex items-center justify-center bg-slate-950/60 p-4 backdrop-blur-xs">
      <div className="max-h-[92vh] w-full max-w-2xl overflow-y-auto rounded-2xl border border-[var(--border-card)] bg-[var(--bg-surface)] p-6 shadow-2xl">
        <div className="mb-4 flex items-start justify-between gap-3 border-b border-[var(--border-card)] pb-4">
          <div>
            <h2 className="text-lg font-bold text-[var(--text-primary)]">Catat Saldo Awal</h2>
            <p className="text-xs text-[var(--text-secondary)]">
              Pilih item lewat pencarian AJAX, lalu masukkan kuantitas dalam satuan kemasan. Konversi ke satuan dasar otomatis.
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
        <div className="grid gap-4 sm:grid-cols-2">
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
          <Field label="Jenis Item" required>
            <SelectInput
              value={itemType}
              onChange={(event) => {
                setItemType(event.target.value as InventoryItemType)
                setItem(null)
                setUnitId('')
              }}
            >
              <option value="PRODUCT">Produk</option>
              <option value="INGREDIENT">Bahan Baku</option>
            </SelectInput>
          </Field>
          <div className="sm:col-span-2">
            <Field label={itemType === 'PRODUCT' ? 'Produk' : 'Bahan Baku'} required>
              <DebouncedItemSelect
                outletId={outletId}
                itemType={itemType}
                value={item}
                onChange={(next) => {
                  setItem(next)
                  setUnitId(next ? defaultUnitForItem(next) : '')
                }}
                ariaLabel="Cari item saldo awal"
              />
            </Field>
          </div>
          <UnitQuantityFields
            item={item}
            unitId={unitId}
            onUnitIdChange={setUnitId}
            quantity={quantity}
            onQuantityChange={setQuantity}
            unitCost={unitCost}
            onUnitCostChange={setUnitCost}
          />
          <Field label="Nomor Batch" hint="Kosongkan untuk memakai nomor otomatis.">
            <TextInput value={batchNumber} onChange={(event) => setBatchNumber(event.target.value)} placeholder="Contoh: BTH-2026-001" />
          </Field>
          <Field label="Tanggal Kedaluwarsa">
            <TextInput type="date" value={expiryDate} onChange={(event) => setExpiryDate(event.target.value)} />
          </Field>
          <Field label="Batas Minimum Stok" hint={item ? `Dalam satuan dasar ${item.unit_code}.` : undefined}>
            <TextInput type="number" min="0" step="0.0001" value={reorderPoint} onChange={(event) => setReorderPoint(event.target.value)} />
          </Field>
          <div className="sm:col-span-2">
            <Field label="Alasan / Catatan">
              <TextArea rows={2} value={reason} onChange={(event) => setReason(event.target.value)} placeholder="Contoh: saldo awal persediaan cabang" />
            </Field>
          </div>
        </div>
        <div className="mt-5 flex justify-end gap-2">
          <Button variant="ghost" onClick={onClose} disabled={mutation.isPending}>
            Batal
          </Button>
          <Button
            variant="primary"
            disabled={mutation.isPending}
            onClick={() => {
              setError(validation)
              if (!validation) mutation.mutate()
            }}
          >
            {mutation.isPending ? 'Menyimpan...' : 'Simpan Saldo Awal'}
          </Button>
        </div>
      </div>
    </div>
  )
}
