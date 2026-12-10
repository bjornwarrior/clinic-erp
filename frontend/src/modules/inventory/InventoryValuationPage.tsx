import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query'
import { ChevronDown, ChevronRight, Coins, Layers, Plus, Search, Truck } from 'lucide-react'
import { useEffect, useState } from 'react'
import { extractErrorMessage } from '../../api/client'
import { PermissionGuard } from '../../components/PermissionGuard'
import { useAuth } from '../../contexts/auth-context'
import { formatDate, formatDateTime, formatNumber, formatRupiah } from '../catalog/format'
import {
  Alert,
  Badge,
  Button,
  EmptyState,
  Field,
  LoadingBlock,
  PageHeader,
  SelectInput,
  SectionCard,
  StatCard,
  TextArea,
  TextInput,
} from '../catalog/ui'
import { inventoryApi } from './api'
import { humanize, itemTypeLabel, LANDED_COST_TYPE_LABEL, sourceDocumentLabel } from './format'
import { DebouncedItemSelect } from './ItemPicker'
import { nextSortState, SortableHeader } from './SortableHeader'
import { defaultUnitForItem } from './UnitInput'
import type {
  BatchRow,
  CostAdjustmentFilter,
  InventoryItemType,
  InventoryOption,
  SearchItem,
  ValuationFilter,
  ValuationRow,
} from './types'

const PAGE_SIZE = 20

const LANDED_PERIOD_OPTIONS = [
  { value: '1w', label: '1 Minggu Ini' },
  { value: '2w', label: '2 Minggu Ini' },
  { value: '1m', label: '1 Bulan Ini' },
  { value: '3m', label: '3 Bulan Ini' },
  { value: '6m', label: '6 Bulan Ini' },
  { value: '1y', label: '1 Tahun Ini' },
  { value: 'custom', label: 'Kustom' },
]

function landedPeriodLabel(value: string): string {
  return LANDED_PERIOD_OPTIONS.find((option) => option.value === value)?.label ?? '1 Bulan Ini'
}

export function InventoryValuationPage() {
  const { activeOutletId } = useAuth()
  const [outletId, setOutletId] = useState<number | ''>(activeOutletId ?? '')
  const [itemType, setItemType] = useState<InventoryItemType | ''>('')
  const [method, setMethod] = useState('')
  const [search, setSearch] = useState('')
  const [page, setPage] = useState(1)
  const [expanded, setExpanded] = useState<Set<string>>(() => new Set())
  const [landedOpen, setLandedOpen] = useState(false)
  const [landedPeriod, setLandedPeriod] = useState('1m')
  const [landedFrom, setLandedFrom] = useState('')
  const [landedTo, setLandedTo] = useState('')

  const [costOutletId, setCostOutletId] = useState<number | ''>(activeOutletId ?? '')
  const [costType, setCostType] = useState('')
  const [costDateFrom, setCostDateFrom] = useState('')
  const [costDateTo, setCostDateTo] = useState('')
  const [costSearchInput, setCostSearchInput] = useState('')
  const [costSearch, setCostSearch] = useState('')
  const [costPage, setCostPage] = useState(1)
  const [costSortBy, setCostSortBy] = useState('')
  const [costSortDir, setCostSortDir] = useState<'asc' | 'desc' | ''>('')

  useEffect(() => {
    const timer = window.setTimeout(() => {
      setCostSearch(costSearchInput)
      setCostPage(1)
    }, 300)
    return () => window.clearTimeout(timer)
  }, [costSearchInput])

  const optionsQuery = useQuery({ queryKey: ['inventory-options'], queryFn: inventoryApi.options })
  const filter: ValuationFilter = {
    outlet_id: outletId,
    item_type: itemType,
    method,
    search,
    landed_period: landedPeriod,
    landed_from: landedPeriod === 'custom' ? landedFrom : '',
    landed_to: landedPeriod === 'custom' ? landedTo : '',
    page,
    limit: PAGE_SIZE,
  }
  const valuationQuery = useQuery({
    queryKey: ['inventory-valuation', filter],
    queryFn: () => inventoryApi.getValuation(filter),
  })
  const costFilter: CostAdjustmentFilter = {
    outlet_id: costOutletId,
    adjustment_type: costType,
    date_from: costDateFrom,
    date_to: costDateTo,
    search: costSearch,
    sort_by: costSortBy || undefined,
    sort_dir: costSortDir || undefined,
    page: costPage,
    limit: PAGE_SIZE,
  }
  const costQuery = useQuery({
    queryKey: ['inventory-cost-adjustments', costFilter],
    queryFn: () => inventoryApi.listCostAdjustments(costFilter),
  })

  const report = valuationQuery.data
  const rows = report?.items ?? []
  const totalPages = report ? Math.max(1, Math.ceil(report.total / report.limit)) : 1
  const currentPage = Math.min(page, totalPages)

  const costData = costQuery.data
  const costRows = costData?.items ?? []
  const costTotalPages = costData ? Math.max(1, Math.ceil(costData.total / costData.limit)) : 1
  const costCurrentPage = Math.min(costPage, costTotalPages)

  const changeCostSort = (column: string) => {
    const next = nextSortState(costSortBy, costSortDir, column)
    setCostSortBy(next.sortBy)
    setCostSortDir(next.sortDir)
    setCostPage(1)
  }

  const resetCostFilter = () => {
    setCostOutletId(activeOutletId ?? '')
    setCostType('')
    setCostDateFrom('')
    setCostDateTo('')
    setCostSearchInput('')
    setCostSearch('')
    setCostSortBy('')
    setCostSortDir('')
    setCostPage(1)
  }

  const resetValuationFilter = () => {
    setOutletId(activeOutletId ?? '')
    setItemType('')
    setMethod('')
    setSearch('')
    setPage(1)
  }

  const toggle = (key: string) => {
    setExpanded((prev) => {
      const next = new Set(prev)
      if (next.has(key)) next.delete(key)
      else next.add(key)
      return next
    })
  }

  return (
    <div className="space-y-6">
      <PageHeader
        eyebrow="Inventory"
        title="Valuasi Persediaan"
        description="Nilai aset persediaan per item dan cabang berdasarkan lapisan HPP FIFO, lengkap dengan pembebanan landed cost dan riwayatnya."
        actions={
          <PermissionGuard permission="inventory:valuation:adjust">
            <Button variant="primary" onClick={() => setLandedOpen(true)}>
              <Plus className="h-4 w-4" />
              Catat Landed Cost
            </Button>
          </PermissionGuard>
        }
      />

      <div className="grid gap-3 sm:grid-cols-3">
        <StatCard
          label="Total Nilai Aset Persediaan"
          value={formatRupiah(report?.total_value ?? 0)}
          subtext={`${formatNumber(report?.total_sku ?? 0)} item tervaluasi`}
          tone="primary"
        />
        <StatCard
          label="Total Item Tervaluasi"
          value={formatNumber(report?.total_sku ?? 0)}
          subtext="Baris item per cabang"
          tone="info"
        />
        <div className="rounded-2xl border border-[var(--border-card)] bg-[var(--bg-surface)] px-4 py-3.5 shadow-xs">
          <div className="flex items-start justify-between gap-2">
            <p className="text-[11px] font-bold uppercase tracking-wider text-[var(--text-secondary)]">
              Landed Cost {landedPeriodLabel(landedPeriod)}
            </p>
            <select
              aria-label="Pilih periode landed cost"
              value={landedPeriod}
              onChange={(event) => {
                setLandedPeriod(event.target.value)
                if (event.target.value !== 'custom') {
                  setLandedFrom('')
                  setLandedTo('')
                }
              }}
              className="h-7 rounded-lg border border-[var(--border-card)] bg-[var(--bg-surface)] px-1.5 text-[10px] font-semibold text-[var(--text-primary)]"
            >
              {LANDED_PERIOD_OPTIONS.map((option) => (
                <option key={option.value} value={option.value}>
                  {option.label}
                </option>
              ))}
            </select>
          </div>
          <p className="mt-1 text-lg font-bold text-[var(--text-primary)]">
            {formatRupiah(report?.landed_cost_period_total ?? 0)}
          </p>
          <div className="mt-1">
            <Badge tone="warning">Biaya yang dibebankan</Badge>
          </div>
          {landedPeriod === 'custom' && (
            <div className="mt-2 grid grid-cols-2 gap-1.5">
              <TextInput
                type="date"
                aria-label="Landed cost dari tanggal"
                value={landedFrom}
                onChange={(event) => setLandedFrom(event.target.value)}
                className="h-8 text-[11px]"
              />
              <TextInput
                type="date"
                aria-label="Landed cost sampai tanggal"
                value={landedTo}
                onChange={(event) => setLandedTo(event.target.value)}
                className="h-8 text-[11px]"
              />
            </div>
          )}
        </div>
      </div>

      <div className="rounded-2xl border border-[var(--border-card)] bg-[var(--bg-surface)] p-4">
        <div className="grid gap-3 md:grid-cols-2 lg:grid-cols-12 lg:items-end">
          <div className="lg:col-span-3">
            <Field label="Cabang">
              <SelectInput
                aria-label="Filter cabang valuasi"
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
                aria-label="Filter jenis item valuasi"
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
          <div className="lg:col-span-2">
            <Field label="Metode">
              <SelectInput
                aria-label="Filter metode valuasi"
                value={method}
                onChange={(event) => {
                  setMethod(event.target.value)
                  setPage(1)
                }}
              >
                <option value="">Semua metode</option>
                <option value="FIFO">FIFO</option>
                <option value="MOVING_AVERAGE">Moving Average</option>
              </SelectInput>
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
                  placeholder="Nama atau kode item..."
                  className="pl-10"
                  aria-label="Cari valuasi"
                />
              </div>
            </Field>
          </div>
          <div className="flex justify-end lg:col-span-2">
            <Button variant="ghost" onClick={resetValuationFilter}>
              Reset Filter
            </Button>
          </div>
        </div>
      </div>

      {valuationQuery.isError && (
        <Alert tone="error">{extractErrorMessage(valuationQuery.error, 'Gagal memuat laporan valuasi')}</Alert>
      )}

      {valuationQuery.isLoading ? (
        <LoadingBlock label="Memuat laporan valuasi..." />
      ) : rows.length === 0 ? (
        <EmptyState
          icon={Coins}
          title="Belum ada lapisan valuasi"
          description="Lapisan valuasi terbentuk dari saldo awal, penerimaan pembelian, dan penyesuaian stok."
        />
      ) : (
        <div className="overflow-hidden rounded-2xl border border-[var(--border-card)] bg-[var(--bg-surface)] shadow-xs">
          <div className="overflow-x-auto">
            <table className="w-full min-w-[1040px] border-collapse text-left text-sm">
              <thead>
                <tr className="border-b border-[var(--border-card)] bg-[var(--bg-muted)]/60 text-[10px] font-bold uppercase tracking-wider text-[var(--text-secondary)]">
                  <th className="px-3 py-3" />
                  <th className="px-3 py-3">Item</th>
                  <th className="px-3 py-3">Cabang</th>
                  <th className="px-3 py-3 text-right">Kuantitas</th>
                  <th className="px-3 py-3 text-right">HPP Rata-rata</th>
                  <th className="px-3 py-3 text-right">Total Nilai</th>
                  <th className="px-3 py-3">Metode</th>
                  <th className="px-3 py-3 text-center">Lapisan</th>
                </tr>
              </thead>
              <tbody>
                {rows.map((row) => {
                  const key = `${row.item_type}-${row.product_id ?? row.ingredient_id}-${row.outlet_id}`
                  const isOpen = expanded.has(key)
                  return (
                    <ValuationTableRow
                      key={key}
                      row={row}
                      isOpen={isOpen}
                      onToggle={() => toggle(key)}
                    />
                  )
                })}
              </tbody>
            </table>
          </div>
          <div className="flex flex-col items-center justify-between gap-2 border-t border-[var(--border-card)] px-5 py-3 text-xs text-[var(--text-secondary)] sm:flex-row">
            <span>
              Menampilkan {rows.length} dari {formatNumber(report?.total ?? rows.length)} baris valuasi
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

      <SectionCard
        title="Riwayat Landed Cost"
        description="Biaya tambahan yang telah dibebankan ke lapisan valuasi beserta nominal dan penerimanya."
      >
        <div className="mb-4 rounded-xl border border-[var(--border-card)] bg-[var(--bg-surface)] p-3">
          <div className="grid gap-3 md:grid-cols-2 lg:grid-cols-12 lg:items-end">
            <div className="lg:col-span-3">
              <Field label="Cabang">
                <SelectInput
                  aria-label="Filter cabang riwayat landed cost"
                  value={costOutletId}
                  onChange={(event) => {
                    setCostOutletId(event.target.value === '' ? '' : Number(event.target.value))
                    setCostPage(1)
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
              <Field label="Jenis Biaya">
                <SelectInput
                  aria-label="Filter jenis biaya landed cost"
                  value={costType}
                  onChange={(event) => {
                    setCostType(event.target.value)
                    setCostPage(1)
                  }}
                >
                  <option value="">Semua jenis</option>
                  {Object.entries(LANDED_COST_TYPE_LABEL).map(([value, label]) => (
                    <option key={value} value={value}>
                      {label}
                    </option>
                  ))}
                </SelectInput>
              </Field>
            </div>
            <div className="lg:col-span-2">
              <Field label="Dari Tanggal">
                <TextInput
                  type="date"
                  aria-label="Filter landed cost dari tanggal"
                  value={costDateFrom}
                  onChange={(event) => {
                    setCostDateFrom(event.target.value)
                    setCostPage(1)
                  }}
                />
              </Field>
            </div>
            <div className="lg:col-span-2">
              <Field label="Sampai Tanggal">
                <TextInput
                  type="date"
                  aria-label="Filter landed cost sampai tanggal"
                  value={costDateTo}
                  onChange={(event) => {
                    setCostDateTo(event.target.value)
                    setCostPage(1)
                  }}
                />
              </Field>
            </div>
            <div className="lg:col-span-3">
              <Field label="Cari">
                <div className="relative">
                  <Search className="pointer-events-none absolute left-3.5 top-1/2 h-4 w-4 -translate-y-1/2 text-[var(--text-secondary)]" />
                  <TextInput
                    value={costSearchInput}
                    onChange={(event) => setCostSearchInput(event.target.value)}
                    placeholder="Item, batch, atau catatan..."
                    className="pl-10"
                    aria-label="Cari riwayat landed cost"
                  />
                </div>
              </Field>
            </div>
            <div className="flex justify-end md:col-span-2 lg:col-span-12">
              <Button variant="ghost" onClick={resetCostFilter}>
                Reset Filter
              </Button>
            </div>
          </div>
        </div>

        {costQuery.isLoading ? (
          <LoadingBlock label="Memuat riwayat landed cost..." />
        ) : costRows.length === 0 ? (
          <p className="text-xs text-[var(--text-secondary)]">Belum ada landed cost yang dicatat.</p>
        ) : (
          <div className="overflow-hidden rounded-xl border border-[var(--border-card)]">
            <div className="overflow-x-auto">
              <table className="w-full min-w-[860px] text-left text-xs">
                <thead>
                  <tr className="border-b border-[var(--border-card)] bg-[var(--bg-muted)]/50 text-[10px] font-bold uppercase tracking-wider text-[var(--text-secondary)]">
                    <SortableHeader column="posted_at" label="Waktu" sortBy={costSortBy} sortDir={costSortDir} onSort={changeCostSort} />
                    <SortableHeader column="item_name" label="Item" sortBy={costSortBy} sortDir={costSortDir} onSort={changeCostSort} />
                    <SortableHeader column="outlet_name" label="Cabang" sortBy={costSortBy} sortDir={costSortDir} onSort={changeCostSort} />
                    <SortableHeader column="adjustment_type" label="Jenis Biaya" sortBy={costSortBy} sortDir={costSortDir} onSort={changeCostSort} />
                    <SortableHeader column="amount" label="Nominal" align="right" sortBy={costSortBy} sortDir={costSortDir} onSort={changeCostSort} />
                    <SortableHeader column="posted_by_name" label="Dicatat Oleh" sortBy={costSortBy} sortDir={costSortDir} onSort={changeCostSort} />
                  </tr>
                </thead>
                <tbody>
                  {costRows.map((row) => (
                    <tr key={row.id} className="border-b border-[var(--border-card)] last:border-b-0">
                      <td className="px-3 py-2 text-[var(--text-secondary)]">{formatDateTime(row.posted_at)}</td>
                      <td className="px-3 py-2">
                        <p className="font-semibold text-[var(--text-primary)]">{row.item_name}</p>
                        <p className="mt-0.5 font-mono text-[10px] text-[var(--text-secondary)]">
                          {row.item_code}
                          {row.batch_number ? ` · ${row.batch_number}` : ''}
                        </p>
                      </td>
                      <td className="px-3 py-2 text-[var(--text-secondary)]">{row.outlet_name}</td>
                      <td className="px-3 py-2 text-[var(--text-secondary)]">
                        <span className="block">{LANDED_COST_TYPE_LABEL[row.adjustment_type] ?? humanize(row.adjustment_type)}</span>
                        {row.source_document_type && (
                          <span className="mt-0.5 block text-[10px] text-[var(--text-secondary)]">
                            Sumber: {sourceDocumentLabel(row.source_document_type)}
                          </span>
                        )}
                      </td>
                      <td className="px-3 py-2 text-right font-semibold text-[var(--text-primary)]">{formatRupiah(row.amount)}</td>
                      <td className="px-3 py-2 text-[var(--text-secondary)]">{row.posted_by_name || 'Sistem'}</td>
                    </tr>
                  ))}
                </tbody>
              </table>
            </div>
            <div className="flex flex-col items-center justify-between gap-2 border-t border-[var(--border-card)] px-4 py-3 text-xs text-[var(--text-secondary)] sm:flex-row">
              <span>
                Menampilkan {costRows.length} dari {formatNumber(costData?.total ?? costRows.length)} entri
              </span>
              <div className="flex items-center gap-2">
                <Button variant="ghost" onClick={() => setCostPage((p) => Math.max(1, p - 1))} disabled={costCurrentPage <= 1}>
                  Sebelumnya
                </Button>
                <span className="font-semibold text-[var(--text-primary)]">
                  Halaman {costCurrentPage} / {Math.max(1, costTotalPages)}
                </span>
                <Button
                  variant="ghost"
                  onClick={() => setCostPage((p) => Math.min(costTotalPages, p + 1))}
                  disabled={costCurrentPage >= costTotalPages}
                >
                  Berikutnya
                </Button>
              </div>
            </div>
          </div>
        )}
      </SectionCard>

      {landedOpen && (
        <LandedCostDialog
          outlets={optionsQuery.data?.outlets ?? []}
          defaultOutletId={outletId === '' ? activeOutletId ?? '' : outletId}
          onClose={() => setLandedOpen(false)}
        />
      )}
    </div>
  )
}

function ValuationTableRow({ row, isOpen, onToggle }: { row: ValuationRow; isOpen: boolean; onToggle: () => void }) {
  return (
    <>
      <tr className="border-b border-[var(--border-card)] last:border-b-0 hover:bg-[var(--bg-muted)]/30">
        <td className="px-3 py-3">
          <button
            type="button"
            onClick={onToggle}
            aria-label={isOpen ? 'Tutup rincian lapisan' : 'Buka rincian lapisan'}
            className="inline-flex h-7 w-7 items-center justify-center rounded-lg border border-[var(--border-card)] text-[var(--text-secondary)] hover:border-[var(--primary)] hover:text-[var(--primary)]"
          >
            {isOpen ? <ChevronDown className="h-4 w-4" /> : <ChevronRight className="h-4 w-4" />}
          </button>
        </td>
        <td className="px-3 py-3">
          <p className="text-sm font-semibold text-[var(--text-primary)]">{row.item_name}</p>
          <p className="mt-0.5 font-mono text-[11px] text-[var(--text-secondary)]">
            {row.item_code} · {itemTypeLabel(row.item_type)}
          </p>
        </td>
        <td className="px-3 py-3 text-xs text-[var(--text-secondary)]">{row.outlet_name}</td>
        <td className="px-3 py-3 text-right text-sm font-semibold text-[var(--text-primary)]">
          {formatNumber(row.total_quantity)} {row.unit_code}
        </td>
        <td className="px-3 py-3 text-right text-xs text-[var(--text-secondary)]">{formatRupiah(row.average_cost)}</td>
        <td className="px-3 py-3 text-right text-sm font-semibold text-[var(--text-primary)]">{formatRupiah(row.total_value)}</td>
        <td className="px-3 py-3">
          <Badge tone="info">{row.valuation_method === 'MOVING_AVERAGE' ? 'Moving Average' : row.valuation_method}</Badge>
        </td>
        <td className="px-3 py-3 text-center">
          <button
            type="button"
            onClick={onToggle}
            className="inline-flex items-center gap-1 rounded-full bg-[var(--bg-muted)] px-2.5 py-1 text-[11px] font-semibold text-[var(--text-primary)] hover:bg-[var(--primary-soft-bg)] hover:text-[var(--primary)]"
          >
            <Layers className="h-3 w-3" />
            {formatNumber(row.layers.length)} Lapisan
          </button>
        </td>
      </tr>
      {isOpen && (
        <tr className="border-b border-[var(--border-card)] bg-[var(--bg-app-alt)]/70">
          <td />
          <td colSpan={7} className="px-3 py-3">
            <div className="overflow-hidden rounded-xl border border-[var(--border-card)] bg-[var(--bg-surface)]">
              <table className="w-full text-left text-xs">
                <thead>
                  <tr className="border-b border-[var(--border-card)] bg-[var(--bg-muted)]/50 text-[10px] font-bold uppercase tracking-wider text-[var(--text-secondary)]">
                    <th className="px-3 py-2">Batch</th>
                    <th className="px-3 py-2 text-right">Sisa Kuantitas</th>
                    <th className="px-3 py-2 text-right">HPP per Satuan</th>
                    <th className="px-3 py-2 text-right">Subtotal</th>
                    <th className="px-3 py-2">Diterima</th>
                    <th className="px-3 py-2">Metode</th>
                  </tr>
                </thead>
                <tbody>
                  {row.layers.map((layer) => (
                    <tr key={layer.id} className="border-b border-[var(--border-card)] last:border-b-0">
                      <td className="px-3 py-2 font-mono text-[11px] text-[var(--text-primary)]">{layer.batch_number || 'Tanpa batch'}</td>
                      <td className="px-3 py-2 text-right text-[var(--text-primary)]">
                        {formatNumber(layer.quantity_remaining)} {row.unit_code}
                      </td>
                      <td className="px-3 py-2 text-right text-[var(--text-secondary)]">{formatRupiah(layer.unit_cost)}</td>
                      <td className="px-3 py-2 text-right font-semibold text-[var(--text-primary)]">{formatRupiah(layer.subtotal)}</td>
                      <td className="px-3 py-2 text-[var(--text-secondary)]">{formatDate(layer.received_at)}</td>
                      <td className="px-3 py-2 text-[var(--text-secondary)]">
                        {layer.valuation_method === 'MOVING_AVERAGE' ? 'Moving Average' : layer.valuation_method}
                      </td>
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

function LandedCostDialog({
  outlets,
  defaultOutletId,
  onClose,
}: {
  outlets: InventoryOption[]
  defaultOutletId: number | ''
  onClose: () => void
}) {
  const queryClient = useQueryClient()
  const [outletId, setOutletId] = useState<number | ''>(defaultOutletId)
  const [itemType, setItemType] = useState<InventoryItemType>('PRODUCT')
  const [item, setItem] = useState<SearchItem | null>(null)
  const [batchId, setBatchId] = useState('')
  const [adjustmentType, setAdjustmentType] = useState('FREIGHT')
  const [amount, setAmount] = useState('')
  const [notes, setNotes] = useState('')
  const [error, setError] = useState<string | null>(null)

  useEffect(() => {
    setBatchId('')
  }, [outletId, itemType, item?.product_id, item?.ingredient_id])

  const batchesQuery = useQuery({
    queryKey: [
      'inventory-batches-landed',
      outletId,
      itemType,
      item?.product_id ?? null,
      item?.ingredient_id ?? null,
    ],
    queryFn: () =>
      inventoryApi.listBatches({
        outlet_id: outletId === '' ? '' : Number(outletId),
        item_type: itemType,
        product_id: item?.product_id ?? '',
        ingredient_id: item?.ingredient_id ?? '',
        include_inactive: false,
        limit: 100,
      }),
    enabled: Boolean(item && outletId !== ''),
  })
  const batches: BatchRow[] = batchesQuery.data?.data ?? []

  const mutation = useMutation({
    mutationFn: () =>
      inventoryApi.createCostAdjustment({
        item_type: item?.item_type ?? itemType,
        product_id: item?.product_id ?? null,
        ingredient_id: item?.ingredient_id ?? null,
        outlet_id: outletId === '' ? null : Number(outletId),
        batch_id: batchId === '' ? null : batchId,
        adjustment_type: adjustmentType,
        amount: Number(amount),
        notes: notes.trim() ? notes.trim() : null,
      }),
    onSuccess: () => {
      void queryClient.invalidateQueries({ queryKey: ['inventory-valuation'] })
      void queryClient.invalidateQueries({ queryKey: ['inventory-cost-adjustments'] })
      void queryClient.invalidateQueries({ queryKey: ['inventory-audit'] })
      onClose()
    },
    onError: (err) => setError(extractErrorMessage(err, 'Gagal mencatat landed cost')),
  })

  const validate = (): string | null => {
    if (outletId === '') return 'Cabang wajib dipilih.'
    if (!item) return 'Item wajib dipilih.'
    if (Number(amount) <= 0) return 'Nominal landed cost harus lebih besar dari 0.'
    return null
  }

  return (
    <div className="fixed inset-0 z-50 flex items-center justify-center bg-slate-950/60 p-4 backdrop-blur-xs">
      <div className="w-full max-w-2xl rounded-2xl border border-[var(--border-card)] bg-[var(--bg-surface)] p-6 shadow-2xl">
        <div className="mb-4 flex items-start justify-between gap-3 border-b border-[var(--border-card)] pb-4">
          <div>
            <h2 className="text-lg font-bold text-[var(--text-primary)]">Catat Landed Cost</h2>
            <p className="text-xs text-[var(--text-secondary)]">
              Biaya tambahan dibebankan proporsional ke seluruh lapisan valuasi item pada cabang terpilih.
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
            <SelectInput
              value={outletId}
              onChange={(event) => {
                setOutletId(event.target.value === '' ? '' : Number(event.target.value))
                setItem(null)
              }}
            >
              <option value="">Pilih cabang...</option>
              {outlets.map((outlet) => (
                <option key={outlet.id} value={outlet.id}>
                  {outlet.name}
                </option>
              ))}
            </SelectInput>
          </Field>
          <Field label="Jenis Item">
            <SelectInput
              value={itemType}
              onChange={(event) => {
                setItemType(event.target.value as InventoryItemType)
                setItem(null)
              }}
            >
              <option value="PRODUCT">Produk</option>
              <option value="INGREDIENT">Bahan Baku</option>
            </SelectInput>
          </Field>
          <div className="sm:col-span-2">
            <Field label="Item" required hint="Item harus memiliki lapisan valuasi aktif pada cabang terpilih.">
              <DebouncedItemSelect
                outletId={outletId}
                itemType={itemType}
                value={item}
                onChange={(next) => {
                  setItem(next)
                  if (!next) setError(null)
                }}
                ariaLabel="Cari item landed cost"
              />
            </Field>
          </div>
          <div className="sm:col-span-2">
            <Field label="Batch (Opsional)" hint="Pilih batch tertentu agar biaya hanya dibebankan ke lapisan batch tersebut.">
              <SelectInput
                aria-label="Pilih batch landed cost"
                value={batchId}
                onChange={(event) => setBatchId(event.target.value)}
                disabled={!item || batchesQuery.isLoading}
              >
                <option value="">Semua batch aktif (dibagi proporsional)</option>
                {batches.map((batch) => (
                  <option key={batch.id} value={batch.id}>
                    {batch.batch_number} — {batch.expiry_date ? formatDate(batch.expiry_date) : 'Tanpa kedaluwarsa'} (Sisa:{' '}
                    {formatNumber(batch.quantity)} {item?.unit_code ?? ''})
                  </option>
                ))}
              </SelectInput>
            </Field>
          </div>
          <Field label="Jenis Biaya" required>
            <SelectInput value={adjustmentType} onChange={(event) => setAdjustmentType(event.target.value)}>
              {Object.entries(LANDED_COST_TYPE_LABEL).map(([value, label]) => (
                <option key={value} value={value}>
                  {label}
                </option>
              ))}
            </SelectInput>
          </Field>
          <Field label="Nominal (Rupiah)" required>
            <TextInput type="number" min="0" step="0.01" value={amount} onChange={(event) => setAmount(event.target.value)} />
          </Field>
          <div className="sm:col-span-2">
            <Field label="Catatan">
              <TextArea rows={2} value={notes} onChange={(event) => setNotes(event.target.value)} placeholder="Contoh: ongkos kirim pembelian serum batch Desember" />
            </Field>
          </div>
        </div>

        {item && (
          <div className="mt-3 rounded-xl border border-[var(--border-card)] bg-[var(--bg-app-alt)] px-3.5 py-2.5 text-[11px] text-[var(--text-secondary)]">
            <p>
              {item.item_name} · satuan dasar {item.unit_name} ({item.unit_code}) · unit default{' '}
              {item.conversions.find((conversion) => conversion.unit_id === defaultUnitForItem(item))?.unit_code ?? item.unit_code}
            </p>
          </div>
        )}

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
            <Truck className="h-3.5 w-3.5" />
            {mutation.isPending ? 'Menyimpan...' : 'Simpan Landed Cost'}
          </Button>
        </div>
      </div>
    </div>
  )
}
