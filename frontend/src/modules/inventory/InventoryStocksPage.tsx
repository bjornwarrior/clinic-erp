import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query'
import {
  AlertTriangle,
  ArrowDown,
  ArrowLeftRight,
  ArrowUp,
  ArrowUpDown,
  Boxes,
  CalendarClock,
  ChevronDown,
  ChevronRight,
  History,
  Layers,
  Lock,
  PackagePlus,
  Pencil,
  RotateCcw,
  Search,
  ShieldAlert,
} from 'lucide-react'
import { useEffect, useMemo, useState } from 'react'
import { Link } from 'react-router-dom'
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
  SelectInput,
  StatCard,
  TextArea,
  TextInput,
} from '../catalog/ui'
import { inventoryApi } from './api'
import { expiryStatusLabel, expiryTone, itemTypeLabel, reservationStatusTone, RESERVATION_SOURCE_LABEL, RESERVATION_TYPE_LABEL } from './format'
import { DebouncedItemSelect } from './ItemPicker'
import { defaultUnitForItem, UnitQuantityFields } from './UnitInput'
import type {
  InventoryItemType,
  OpeningBalancePayload,
  ReservationRow,
  SearchItem,
  StockFilter,
  StockRow,
} from './types'

const PAGE_SIZE = 20

type SortDirection = 'asc' | 'desc'

/** Semantically coloured single-badge map for the most urgent stock status. */
const STOCK_STATUS_STYLE: Record<string, { label: string; className: string }> = {
  OUT_OF_STOCK: { label: 'Stok Habis', className: 'bg-rose-500/15 text-rose-600 dark:text-rose-400' },
  HAS_EXPIRED: { label: 'Ada Batch Kedaluwarsa', className: 'bg-rose-500/15 text-rose-600 dark:text-rose-400' },
  CRITICAL_EXPIRY: { label: 'Batch Kritis ED', className: 'bg-orange-500/15 text-orange-600 dark:text-orange-400' },
  LOW_STOCK: { label: 'Stok Menipis', className: 'bg-amber-500/15 text-amber-600 dark:text-amber-400' },
  NEAR_EXPIRY: { label: 'Mendekati ED', className: 'bg-yellow-500/15 text-yellow-600 dark:text-yellow-400' },
  SAFE: { label: 'Aman', className: 'bg-emerald-500/15 text-emerald-600 dark:text-emerald-400' },
}

function StockStatusBadge({
  code,
  label,
  note,
  testId,
}: {
  code: string
  label?: string
  note?: string | null
  testId?: string
}) {
  const style = STOCK_STATUS_STYLE[code] ?? STOCK_STATUS_STYLE.SAFE
  return (
    <span
      data-testid={testId}
      title={note ?? undefined}
      className={`inline-flex items-center gap-1 rounded-full px-2.5 py-0.5 text-[11px] font-semibold ${style.className}`}
    >
      {label || style.label}
    </span>
  )
}

/** Derives the single most urgent status for a nested outlet breakdown row. */
function breakdownStatus(outlet: StockRow['outlet_breakdowns'][number]): { code: string; note: string | null } {
  const lowStock = outlet.reorder_point > 0 && outlet.available_quantity <= outlet.reorder_point
  if (outlet.available_quantity <= 0 || outlet.quantity <= 0) {
    return { code: 'OUT_OF_STOCK', note: lowStock ? 'Stok juga di bawah batas minimum' : null }
  }
  if (outlet.expired_batch_count > 0) {
    return { code: 'HAS_EXPIRED', note: lowStock ? 'Stok juga di bawah batas minimum' : null }
  }
  if (outlet.critical_batch_count > 0) {
    return { code: 'CRITICAL_EXPIRY', note: lowStock ? 'Stok juga di bawah batas minimum' : null }
  }
  if (lowStock) return { code: 'LOW_STOCK', note: null }
  if (outlet.near_batch_count > 0) return { code: 'NEAR_EXPIRY', note: null }
  return { code: 'SAFE', note: null }
}

function SortableHeader({
  column,
  label,
  align = 'left',
  sortBy,
  sortDir,
  onSort,
}: {
  column: string
  label: string
  align?: 'left' | 'right' | 'center'
  sortBy: string
  sortDir: SortDirection | ''
  onSort: (column: string) => void
}) {
  const active = sortBy === column && sortDir !== ''
  const ariaSort = active ? (sortDir === 'asc' ? 'ascending' : 'descending') : 'none'
  const alignment = align === 'right' ? 'justify-end' : align === 'center' ? 'justify-center' : 'justify-start'
  return (
    <th aria-sort={ariaSort} className={`px-3 py-3 ${align === 'right' ? 'text-right' : align === 'center' ? 'text-center' : ''}`}>
      <button
        type="button"
        onClick={() => onSort(column)}
        className={`inline-flex w-full items-center gap-1 uppercase tracking-wider transition-colors hover:text-[var(--primary)] ${alignment} ${
          active ? 'text-[var(--primary)]' : ''
        }`}
      >
        <span>{label}</span>
        {active ? (
          sortDir === 'asc' ? (
            <ArrowUp className="h-3 w-3" />
          ) : (
            <ArrowDown className="h-3 w-3" />
          )
        ) : (
          <ArrowUpDown className="h-3 w-3 opacity-50" />
        )}
      </button>
    </th>
  )
}

function qty(value: number, unitCode: string): string {
  return `${formatNumber(value)} ${unitCode}`.trim()
}

export function InventoryStocksPage() {
  const { activeOutletId } = useAuth()
  const [outletId, setOutletId] = useState<number | ''>(activeOutletId ?? '')
  const [itemType, setItemType] = useState<InventoryItemType | ''>('')
  const [lowStock, setLowStock] = useState(false)
  const [expiryUrgency, setExpiryUrgency] = useState('')
  const [search, setSearch] = useState('')
  const [page, setPage] = useState(1)
  const [sortBy, setSortBy] = useState('')
  const [sortDir, setSortDir] = useState<SortDirection | ''>('')
  const [openingOpen, setOpeningOpen] = useState(false)
  const [expanded, setExpanded] = useState<Set<string>>(() => new Set())
  const [reorderTarget, setReorderTarget] = useState<StockRow | null>(null)
  const [lockTarget, setLockTarget] = useState<{ row: StockRow; outletId: number; outletName: string } | null>(null)

  const consolidated = outletId === ''
  const optionsQuery = useQuery({ queryKey: ['inventory-options'], queryFn: inventoryApi.options })

  const filter: StockFilter = {
    outlet_id: outletId,
    item_type: itemType,
    low_stock: lowStock,
    expiry_urgency: expiryUrgency || undefined,
    consolidated,
    search,
    page,
    limit: PAGE_SIZE,
    sort_by: sortBy || undefined,
    sort_dir: sortDir || undefined,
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

  // First click sorts ascending, second descending, third restores the
  // server-side default urgency order.
  const toggleSort = (column: string) => {
    if (sortBy !== column) {
      setSortBy(column)
      setSortDir('asc')
    } else if (sortDir === 'asc') {
      setSortDir('desc')
    } else {
      setSortBy('')
      setSortDir('')
    }
    setPage(1)
  }

  // Keep the stock list scoped to the outlet selected in the header, including
  // when the session/outlet resolves after the first render.
  useEffect(() => {
    setOutletId(activeOutletId ?? '')
    setPage(1)
  }, [activeOutletId])

  const resetFilters = () => {
    setOutletId(activeOutletId ?? '')
    setItemType('')
    setLowStock(false)
    setExpiryUrgency('')
    setSearch('')
    setSortBy('')
    setSortDir('')
    setPage(1)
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
            <Field label="Urgensi Kedaluwarsa">
              <SelectInput
                aria-label="Filter urgensi kedaluwarsa"
                value={expiryUrgency}
                onChange={(event) => {
                  setExpiryUrgency(event.target.value)
                  setPage(1)
                }}
              >
                <option value="">Semua Urgensi ED</option>
                <option value="EXPIRED">Ada Batch Kedaluwarsa</option>
                <option value="CRITICAL_30">Kritis (&lt;= 30 Hari)</option>
                <option value="WARNING_60">Peringatan (31–60 Hari)</option>
                <option value="NOTICE_90">Perhatian (61–90 Hari)</option>
                <option value="SAFE_OR_NONE">Aman (&gt; 90 Hari / Non-ED)</option>
              </SelectInput>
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
          <div className="flex items-center justify-between gap-2 lg:col-span-12">
            {consolidated ? (
              <Badge tone="info">Mode Konsolidasi</Badge>
            ) : (
              <Badge tone="neutral">Per Cabang</Badge>
            )}
            <Button
              variant="ghost"
              onClick={resetFilters}
              aria-label="Reset Filter"
            >
              <RotateCcw className="h-3.5 w-3.5" />
              Reset Filter
            </Button>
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
                  <SortableHeader column="item_name" label="Item" sortBy={sortBy} sortDir={sortDir} onSort={toggleSort} />
                  <SortableHeader column="item_type" label="Jenis" sortBy={sortBy} sortDir={sortDir} onSort={toggleSort} />
                  <SortableHeader column="outlet_name" label="Cabang / Lokasi" sortBy={sortBy} sortDir={sortDir} onSort={toggleSort} />
                  <SortableHeader column="quantity" label="Saldo" align="right" sortBy={sortBy} sortDir={sortDir} onSort={toggleSort} />
                  <SortableHeader
                    column="available_quantity"
                    label="Tersedia"
                    align="right"
                    sortBy={sortBy}
                    sortDir={sortDir}
                    onSort={toggleSort}
                  />
                  <SortableHeader
                    column="reorder_point"
                    label="Batas Minimum"
                    align="right"
                    sortBy={sortBy}
                    sortDir={sortDir}
                    onSort={toggleSort}
                  />
                  <SortableHeader
                    column="nearest_expiry_date"
                    label="Kedaluwarsa Terdekat"
                    sortBy={sortBy}
                    sortDir={sortDir}
                    onSort={toggleSort}
                  />
                  <SortableHeader
                    column="batch_count"
                    label="Batch"
                    align="center"
                    sortBy={sortBy}
                    sortDir={sortDir}
                    onSort={toggleSort}
                  />
                  <SortableHeader
                    column="status_priority"
                    label="Status"
                    sortBy={sortBy}
                    sortDir={sortDir}
                    onSort={toggleSort}
                  />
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
                      onShowLocks={(outletId, outletName) => setLockTarget({ row, outletId, outletName })}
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

      {lockTarget && (
        <StockLocksDialog
          row={lockTarget.row}
          outletId={lockTarget.outletId}
          outletName={lockTarget.outletName}
          onClose={() => setLockTarget(null)}
        />
      )}
    </div>
  )
}

function StockTableRow({
  row,
  isOpen,
  batchLabel,
  onToggle,
  onEditReorder,
  onShowLocks,
}: {
  row: StockRow
  isOpen: boolean
  batchLabel: string
  onToggle: () => void
  onEditReorder: () => void
  onShowLocks: (outletId: number, outletName: string) => void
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
        <td className="px-3 py-3 text-right whitespace-nowrap text-sm font-semibold text-[var(--text-primary)]">{qty(row.quantity, row.unit_code)}</td>
        <td className="px-3 py-3 text-right whitespace-nowrap">
          <span className="block text-sm font-semibold text-[var(--text-primary)]" data-testid="stock-effective-available">
            {qty(row.effective_available_quantity, row.unit_code)}
          </span>
          {row.consolidated ? (
            <span className="mt-0.5 block text-[10px] text-[var(--text-secondary)]">Total seluruh cabang</span>
          ) : (
            <span className="mt-1 flex flex-col items-end gap-0.5 text-[10px]">
              {row.reserved_quantity > 0 && (
                <button
                  type="button"
                  data-testid="stock-locked-indicator"
                  onClick={() => onShowLocks(row.outlet_id, row.outlet_name)}
                  className="inline-flex items-center gap-1 rounded-full bg-amber-500/15 px-2 py-0.5 font-semibold text-amber-600 hover:bg-amber-500/25 dark:text-amber-400"
                >
                  <Lock className="h-3 w-3" />
                  {formatNumber(row.reserved_quantity)} {row.unit_code} Terkunci
                </button>
              )}
              {row.unavailable_batch_qty > 0 && (
                <span
                  data-testid="stock-quarantine-indicator"
                  className="inline-flex items-center gap-1 rounded-full bg-rose-500/15 px-2 py-0.5 font-semibold text-rose-600 dark:text-rose-400"
                >
                  <ShieldAlert className="h-3 w-3" />
                  {formatNumber(row.unavailable_batch_qty)} {row.unit_code} Karantina/ED
                </span>
              )}
            </span>
          )}
        </td>
        <td className="px-3 py-3 text-right whitespace-nowrap text-xs text-[var(--text-secondary)]">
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
          <StockStatusBadge
            testId="stock-status-badge"
            code={row.status_code}
            label={row.status_label}
            note={row.secondary_status_note}
          />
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
              <OutletBreakdownTable row={row} onShowLocks={onShowLocks} />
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

function OutletBreakdownTable({ row, onShowLocks }: { row: StockRow; onShowLocks: (outletId: number, outletName: string) => void }) {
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
              <td className="px-3 py-2 text-right text-[var(--text-primary)]">
                <span className="block font-semibold">{qty(outlet.effective_available_quantity, row.unit_code)}</span>
                <span className="mt-0.5 flex flex-col items-end gap-0.5 text-[10px]">
                  {outlet.reserved_quantity > 0 && (
                    <button
                      type="button"
                      onClick={() => onShowLocks(outlet.outlet_id, outlet.outlet_name)}
                      className="inline-flex items-center gap-1 rounded-full bg-amber-500/15 px-2 py-0.5 font-semibold text-amber-600 hover:bg-amber-500/25 dark:text-amber-400"
                    >
                      <Lock className="h-3 w-3" />
                      {formatNumber(outlet.reserved_quantity)} {row.unit_code} Terkunci
                    </button>
                  )}
                  {outlet.unavailable_batch_qty > 0 && (
                    <span className="inline-flex items-center gap-1 rounded-full bg-rose-500/15 px-2 py-0.5 font-semibold text-rose-600 dark:text-rose-400">
                      <ShieldAlert className="h-3 w-3" />
                      {formatNumber(outlet.unavailable_batch_qty)} {row.unit_code} Karantina/ED
                    </span>
                  )}
                </span>
              </td>
              <td className="px-3 py-2 text-right text-[var(--text-secondary)]">
                {qty(Math.max(outlet.reorder_point, outlet.min_stock_alert), row.unit_code)}
              </td>
              <td className="px-3 py-2 text-[var(--text-secondary)]">{formatDate(outlet.nearest_expiry)}</td>
              <td className="px-3 py-2 text-center">
                {(() => {
                  const status = breakdownStatus(outlet)
                  return <StockStatusBadge code={status.code} note={status.note} />
                })()}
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

function StockLocksDialog({
  row,
  outletId,
  outletName,
  onClose,
}: {
  row: StockRow
  outletId: number
  outletName: string
  onClose: () => void
}) {
  const queryClient = useQueryClient()
  const [error, setError] = useState<string | null>(null)
  const [releasing, setReleasing] = useState<string | null>(null)

  const reservationsQuery = useQuery({
    queryKey: ['inventory-reservations', outletId, row.item_type, row.product_id ?? row.ingredient_id],
    queryFn: () =>
      inventoryApi.listReservations({
        outlet_id: outletId,
        item_type: row.item_type,
        product_id: row.product_id ?? '',
        ingredient_id: row.ingredient_id ?? '',
        status: 'ACTIVE',
        limit: 50,
      }),
  })

  const lockMutation = useMutation({
    mutationFn: (reservationId: string) => {
      setReleasing(reservationId)
      return inventoryApi.releaseReservation(reservationId, 'Dilepas dari halaman saldo stok')
    },
    onSuccess: () => {
      setError(null)
      setReleasing(null)
      void queryClient.invalidateQueries({ queryKey: ['inventory-reservations'] })
      void queryClient.invalidateQueries({ queryKey: ['inventory-stocks'] })
      void queryClient.invalidateQueries({ queryKey: ['inventory-stocks-low'] })
      void queryClient.invalidateQueries({ queryKey: ['inventory-item-search'] })
      void queryClient.invalidateQueries({ queryKey: ['inventory-audit'] })
    },
    onError: (err) => {
      setReleasing(null)
      setError(extractErrorMessage(err, 'Gagal melepas kunci stok'))
    },
  })

  const reservations: ReservationRow[] = reservationsQuery.data?.data ?? []

  return (
    <div className="fixed inset-0 z-50 flex items-center justify-center bg-slate-950/60 p-4 backdrop-blur-xs">
      <div className="max-h-[92vh] w-full max-w-3xl overflow-y-auto rounded-2xl border border-[var(--border-card)] bg-[var(--bg-surface)] p-6 shadow-2xl">
        <div className="flex items-start justify-between gap-3 border-b border-[var(--border-card)] pb-4">
          <div>
            <h2 className="text-lg font-bold text-[var(--text-primary)]">Kunci Stok Aktif</h2>
            <p className="mt-1 text-xs text-[var(--text-secondary)]">
              {row.item_name} · {row.item_code} · {outletName}
            </p>
          </div>
          <Button variant="ghost" onClick={onClose} aria-label="Tutup">
            Tutup
          </Button>
        </div>

        <div className="mt-4 grid gap-3 sm:grid-cols-3">
          <div className="rounded-xl border border-[var(--border-card)] bg-[var(--bg-app-alt)] px-3.5 py-2.5">
            <p className="text-[10px] font-bold uppercase tracking-wider text-[var(--text-secondary)]">Saldo</p>
            <p className="mt-1 text-sm font-semibold text-[var(--text-primary)]">{qty(row.quantity, row.unit_code)}</p>
          </div>
          <div className="rounded-xl border border-[var(--border-card)] bg-[var(--bg-app-alt)] px-3.5 py-2.5">
            <p className="text-[10px] font-bold uppercase tracking-wider text-[var(--text-secondary)]">Tersedia (Real ATP)</p>
            <p className="mt-1 text-sm font-semibold text-[var(--text-primary)]">{qty(row.effective_available_quantity, row.unit_code)}</p>
          </div>
          <div className="rounded-xl border border-[var(--border-card)] bg-[var(--bg-app-alt)] px-3.5 py-2.5">
            <p className="text-[10px] font-bold uppercase tracking-wider text-[var(--text-secondary)]">Terkunci</p>
            <p className="mt-1 text-sm font-semibold text-amber-600 dark:text-amber-400">{qty(row.reserved_quantity, row.unit_code)}</p>
          </div>
        </div>

        {error && (
          <div className="mt-4">
            <Alert tone="error" onClose={() => setError(null)}>
              {error}
            </Alert>
          </div>
        )}

        {reservationsQuery.isLoading ? (
          <div className="mt-4">
            <LoadingBlock label="Memuat dokumen pengunci..." />
          </div>
        ) : reservations.length === 0 ? (
          <div className="mt-4">
            <EmptyState
              icon={Lock}
              title="Tidak ada kunci stok aktif"
              description="Kunci stok dibuat otomatis oleh transaksi tertunda, pesanan, tindakan, atau pengajuan transfer."
            />
          </div>
        ) : (
          <div className="mt-4 overflow-hidden rounded-xl border border-[var(--border-card)]">
            <table className="w-full text-left text-xs">
              <thead>
                <tr className="border-b border-[var(--border-card)] bg-[var(--bg-muted)]/50 text-[10px] font-bold uppercase tracking-wider text-[var(--text-secondary)]">
                  <th className="px-3 py-2">Referensi</th>
                  <th className="px-3 py-2">Jenis</th>
                  <th className="px-3 py-2 text-right">Kuantitas</th>
                  <th className="px-3 py-2">Batch</th>
                  <th className="px-3 py-2">Berlaku Sampai</th>
                  <th className="px-3 py-2 text-right">Aksi</th>
                </tr>
              </thead>
              <tbody>
                {reservations.map((reservation) => (
                  <tr key={reservation.id} className="border-b border-[var(--border-card)] last:border-b-0">
                    <td className="px-3 py-2">
                      <p className="font-semibold text-[var(--text-primary)]">{reservation.reference_number || 'Tanpa referensi'}</p>
                      <p className="mt-0.5 text-[10px] text-[var(--text-secondary)]">
                        {RESERVATION_SOURCE_LABEL[reservation.source_type] ?? reservation.source_type} · {reservation.created_by_name || 'Sistem'}
                      </p>
                    </td>
                    <td className="px-3 py-2">
                      <Badge tone={reservationStatusTone(reservation.status)}>
                        {RESERVATION_TYPE_LABEL[reservation.reservation_type] ?? reservation.reservation_type}
                      </Badge>
                    </td>
                    <td className="px-3 py-2 text-right font-semibold text-[var(--text-primary)]">
                      {qty(reservation.quantity, row.unit_code)}
                    </td>
                    <td className="px-3 py-2 font-mono text-[10px] text-[var(--text-secondary)]">
                      {reservation.batch_number || '—'}
                    </td>
                    <td className="px-3 py-2 text-[var(--text-secondary)]">
                      {reservation.expires_at ? formatDateTime(reservation.expires_at) : 'Tanpa batas'}
                    </td>
                    <td className="px-3 py-2 text-right">
                      <PermissionGuard permission="inventory:reservation:manage">
                        <Button
                          variant="danger"
                          disabled={lockMutation.isPending}
                          onClick={() => lockMutation.mutate(reservation.id)}
                        >
                          {releasing === reservation.id ? 'Melepas...' : 'Lepas Kunci'}
                        </Button>
                      </PermissionGuard>
                    </td>
                  </tr>
                ))}
              </tbody>
            </table>
          </div>
        )}
      </div>
    </div>
  )
}
