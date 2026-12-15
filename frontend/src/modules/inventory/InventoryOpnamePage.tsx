import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query'
import { ClipboardCheck, ClipboardList, Plus, Search, Send, ShieldCheck } from 'lucide-react'
import { useState } from 'react'
import { Link } from 'react-router-dom'
import { extractErrorMessage } from '../../api/client'
import { PermissionGuard } from '../../components/PermissionGuard'
import { useAuth } from '../../contexts/auth-context'
import { formatDate, formatDateTime, formatNumber, formatRupiah, todayDateInput } from '../catalog/format'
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
  TabBar,
  TextInput,
} from '../catalog/ui'
import { inventoryApi } from './api'
import {
  ADJUSTMENT_STATUS_LABEL,
  ADJUSTMENT_TYPE_LABEL,
  humanize,
  itemTypeLabel,
  STOCK_COUNT_STATUS_LABEL,
  STOCK_COUNT_TYPE_LABEL,
  stockCountStatusTone,
} from './format'
import { nextSortState, SortableHeader } from './SortableHeader'
import type {
  AdjustmentFilter,
  InventoryItemType,
  InventoryOption,
  OpnameSummary,
  StockCountFilter,
} from './types'

const PAGE_SIZE = 20

function quantityValue(map: Record<string, string>, id: string, fallback: number): number {
  const raw = map[id]
  if (raw === undefined) {
    return fallback
  }
  const parsed = Number(raw)
  return Number.isFinite(parsed) ? parsed : 0
}

const COUNT_TYPE_OPTIONS = [
  { value: 'FULL', label: 'Opname Penuh' },
  { value: 'CYCLE', label: 'Siklus' },
  { value: 'SPOT', label: 'Spot' },
  { value: 'RECOUNT', label: 'Hitung Ulang' },
]

function UnitVarianceText({ summary, net }: { summary: string; net: number }) {
  const tone = net > 0 ? 'text-emerald-600 dark:text-emerald-400' : net < 0 ? 'text-rose-600 dark:text-rose-400' : 'text-[var(--text-secondary)]'
  return <span className={`text-xs font-semibold ${tone}`}>{summary || '0 (Sesuai)'}</span>
}

export function InventoryOpnamePage() {
  const [tab, setTab] = useState('sessions')

  return (
    <div className="space-y-6">
      <PageHeader
        eyebrow="Inventory"
        title="Stock Opname & Penyesuaian"
        description="Hitung fisik persediaan terhadap saldo sistem yang dibekukan, selisihkan otomatis, lalu setujui dan posting berita acara penyesuaian secara atomik."
      />
      <TabBar
        active={tab}
        onChange={setTab}
        tabs={[
          { id: 'sessions', label: 'Sesi Stock Opname', icon: ClipboardList },
          { id: 'adjustments', label: 'Berita Acara Penyesuaian', icon: ClipboardCheck },
        ]}
      />
      {tab === 'sessions' ? <StockCountTab /> : <AdjustmentTab />}
    </div>
  )
}

function StockCountTab() {
  const { activeOutletId } = useAuth()
  const [outletId, setOutletId] = useState<number | ''>(activeOutletId ?? '')
  const [countType, setCountType] = useState('')
  const [status, setStatus] = useState('')
  const [dateFrom, setDateFrom] = useState('')
  const [dateTo, setDateTo] = useState('')
  const [search, setSearch] = useState('')
  const [page, setPage] = useState(1)
  const [sortBy, setSortBy] = useState('')
  const [sortDir, setSortDir] = useState<'asc' | 'desc' | ''>('')
  const [createOpen, setCreateOpen] = useState(false)
  const [detailId, setDetailId] = useState<string | null>(null)

  const optionsQuery = useQuery({ queryKey: ['inventory-options'], queryFn: inventoryApi.options })
  const filter: StockCountFilter = {
    outlet_id: outletId,
    count_type: countType,
    status,
    date_from: dateFrom,
    date_to: dateTo,
    search,
    sort_by: sortBy || undefined,
    sort_dir: sortDir || undefined,
    page,
    limit: PAGE_SIZE,
  }
  const countsQuery = useQuery({
    queryKey: ['inventory-stock-counts', filter],
    queryFn: () => inventoryApi.listStockCounts(filter),
  })

  const rows = countsQuery.data?.data ?? []
  const meta = countsQuery.data?.meta
  const summary: Partial<OpnameSummary> = meta?.summary ?? {}
  const totalPages = meta?.total_pages ?? 1
  const currentPage = Math.min(page, Math.max(1, totalPages))

  const changeSort = (column: string) => {
    const next = nextSortState(sortBy, sortDir, column)
    setSortBy(next.sortBy)
    setSortDir(next.sortDir)
    setPage(1)
  }

  const resetFilter = () => {
    setOutletId(activeOutletId ?? '')
    setCountType('')
    setStatus('')
    setDateFrom('')
    setDateTo('')
    setSearch('')
    setSortBy('')
    setSortDir('')
    setPage(1)
  }

  return (
    <div className="space-y-4">
      <div className="grid gap-3 sm:grid-cols-2 lg:grid-cols-4">
        <StatCard
          label="Total Sesi Opname"
          value={formatNumber(summary.total_sessions ?? 0)}
          subtext="Sesuai cabang & filter aktif"
          tone="primary"
        />
        <StatCard
          label="Sedang Dihitung"
          value={formatNumber(summary.in_progress_count ?? 0)}
          subtext="Draf & proses hitung"
          tone="info"
        />
        <StatCard
          label="Ditemukan Selisih"
          value={formatNumber(summary.difference_found_count ?? 0)}
          subtext="Perlu rekonsiliasi"
          tone="warning"
        />
        <StatCard
          label="Total Selisih Nilai"
          value={formatRupiah(summary.total_variance_value ?? 0)}
          subtext="Akumulasi nilai selisih"
          tone="danger"
        />
      </div>

      <div className="rounded-2xl border border-[var(--border-card)] bg-[var(--bg-surface)] p-4">
        <div className="grid gap-3 md:grid-cols-2 lg:grid-cols-12 lg:items-end">
          <div className="lg:col-span-2">
            <Field label="Cabang">
              <SelectInput
                aria-label="Filter cabang opname"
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
            <Field label="Tipe Opname">
              <SelectInput
                aria-label="Filter tipe opname"
                value={countType}
                onChange={(event) => {
                  setCountType(event.target.value)
                  setPage(1)
                }}
              >
                <option value="">Semua tipe</option>
                {COUNT_TYPE_OPTIONS.map((option) => (
                  <option key={option.value} value={option.value}>
                    {option.label}
                  </option>
                ))}
              </SelectInput>
            </Field>
          </div>
          <div className="lg:col-span-2">
            <Field label="Status">
              <SelectInput
                aria-label="Filter status opname"
                value={status}
                onChange={(event) => {
                  setStatus(event.target.value)
                  setPage(1)
                }}
              >
                <option value="">Semua status</option>
                {Object.entries(STOCK_COUNT_STATUS_LABEL).map(([value, label]) => (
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
                aria-label="Filter opname dari tanggal"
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
                aria-label="Filter opname sampai tanggal"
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
                  placeholder="Nomor opname..."
                  className="pl-10"
                  aria-label="Cari sesi opname"
                />
              </div>
            </Field>
          </div>
          <div className="flex items-center justify-end gap-2 md:col-span-2 lg:col-span-12">
            <Button variant="ghost" onClick={resetFilter}>
              Reset Filter
            </Button>
            <PermissionGuard permission="inventory:opname:manage">
              <Button variant="primary" onClick={() => setCreateOpen(true)}>
                <Plus className="h-3.5 w-3.5" />
                Mulai Sesi
              </Button>
            </PermissionGuard>
          </div>
        </div>
      </div>

      {countsQuery.isError && <Alert tone="error">{extractErrorMessage(countsQuery.error, 'Gagal memuat sesi opname')}</Alert>}

      {countsQuery.isLoading ? (
        <LoadingBlock label="Memuat sesi opname..." />
      ) : rows.length === 0 ? (
        <EmptyState
          icon={ClipboardList}
          title="Belum ada sesi opname"
          description="Mulai sesi opname untuk membekukan saldo sistem dan mencatat hasil hitung fisik."
        />
      ) : (
        <div className="overflow-hidden rounded-2xl border border-[var(--border-card)] bg-[var(--bg-surface)] shadow-xs">
          <div className="overflow-x-auto">
            <table className="w-full min-w-[980px] border-collapse text-left text-sm">
              <thead>
                <tr className="border-b border-[var(--border-card)] bg-[var(--bg-muted)]/60 text-[10px] font-bold uppercase tracking-wider text-[var(--text-secondary)]">
                  <SortableHeader column="count_number" label="Nomor Opname" sortBy={sortBy} sortDir={sortDir} onSort={changeSort} />
                  <SortableHeader column="outlet_name" label="Cabang / Lokasi" sortBy={sortBy} sortDir={sortDir} onSort={changeSort} />
                  <SortableHeader column="count_type" label="Tipe" sortBy={sortBy} sortDir={sortDir} onSort={changeSort} />
                  <SortableHeader column="scheduled_date" label="Jadwal" sortBy={sortBy} sortDir={sortDir} onSort={changeSort} />
                  <SortableHeader column="item_count" label="Baris" align="center" sortBy={sortBy} sortDir={sortDir} onSort={changeSort} />
                  <SortableHeader column="variance_value" label="Selisih Nilai" align="right" sortBy={sortBy} sortDir={sortDir} onSort={changeSort} />
                  <SortableHeader column="net_variance_qty" label="Selisih Satuan" align="right" sortBy={sortBy} sortDir={sortDir} onSort={changeSort} />
                  <SortableHeader column="status" label="Status" sortBy={sortBy} sortDir={sortDir} onSort={changeSort} />
                  <th className="px-3 py-3 text-right">Aksi</th>
                </tr>
              </thead>
              <tbody>
                {rows.map((row) => (
                  <tr key={row.id} className="border-b border-[var(--border-card)] last:border-b-0 hover:bg-[var(--bg-muted)]/30">
                    <td className="px-3 py-3">
                      <p className="font-mono text-xs font-semibold text-[var(--text-primary)]">{row.count_number}</p>
                      <p className="mt-0.5 text-[11px] text-[var(--text-secondary)]">{row.counted_by_name || 'Sistem'}</p>
                    </td>
                    <td className="px-3 py-3 text-xs text-[var(--text-secondary)]">
                      {row.outlet_name}
                      <span className="ml-1 rounded bg-[var(--bg-muted)] px-1.5 py-0.5 text-[10px] uppercase">
                        {row.location_code || 'MAIN'}
                      </span>
                    </td>
                    <td className="px-3 py-3 text-xs text-[var(--text-secondary)]">
                      {STOCK_COUNT_TYPE_LABEL[row.count_type] ?? humanize(row.count_type)}
                    </td>
                    <td className="px-3 py-3 text-xs text-[var(--text-secondary)]">{formatDate(row.scheduled_date)}</td>
                    <td className="px-3 py-3 text-center text-xs font-semibold text-[var(--text-primary)]">{formatNumber(row.item_count)}</td>
                    <td className="px-3 py-3 text-right text-xs font-semibold text-[var(--text-primary)]">
                      {formatRupiah(row.total_variance_value ?? row.variance_value)}
                    </td>
                    <td className="px-3 py-3 text-right">
                      <UnitVarianceText summary={row.unit_variance_summary} net={row.net_variance_qty} />
                    </td>
                    <td className="px-3 py-3">
                      <Badge tone={stockCountStatusTone(row.status)}>
                        {STOCK_COUNT_STATUS_LABEL[row.status] ?? humanize(row.status)}
                      </Badge>
                    </td>
                    <td className="px-3 py-3 text-right">
                      <Button variant="secondary" onClick={() => setDetailId(row.id)}>
                        Kertas Kerja
                      </Button>
                    </td>
                  </tr>
                ))}
              </tbody>
            </table>
          </div>
          <div className="flex flex-col items-center justify-between gap-2 border-t border-[var(--border-card)] px-5 py-3 text-xs text-[var(--text-secondary)] sm:flex-row">
            <span>
              Menampilkan {rows.length} dari {formatNumber(meta?.total_items ?? rows.length)} sesi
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
        <CreateStockCountDialog
          outlets={optionsQuery.data?.outlets ?? []}
          defaultOutletId={outletId === '' ? activeOutletId ?? '' : outletId}
          onClose={() => setCreateOpen(false)}
        />
      )}
      {detailId && <StockCountWorksheetDialog countId={detailId} onClose={() => setDetailId(null)} />}
    </div>
  )
}

function CreateStockCountDialog({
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
  const [countType, setCountType] = useState('FULL')
  const [locationCode, setLocationCode] = useState('MAIN')
  const [scheduledDate, setScheduledDate] = useState(todayDateInput())
  const [itemType, setItemType] = useState<InventoryItemType | ''>('')
  const [notes, setNotes] = useState('')
  const [error, setError] = useState<string | null>(null)

  const mutation = useMutation({
    mutationFn: () =>
      inventoryApi.createStockCount({
        outlet_id: outletId === '' ? null : Number(outletId),
        count_type: countType,
        location_code: locationCode.trim() ? locationCode.trim().toUpperCase() : null,
        scheduled_date: scheduledDate,
        item_type: itemType,
        notes: notes.trim() ? notes.trim() : null,
      }),
    onSuccess: () => {
      void queryClient.invalidateQueries({ queryKey: ['inventory-stock-counts'] })
      void queryClient.invalidateQueries({ queryKey: ['inventory-audit'] })
      onClose()
    },
    onError: (err) => setError(extractErrorMessage(err, 'Gagal membuat sesi opname')),
  })

  return (
    <div className="fixed inset-0 z-50 flex items-center justify-center bg-slate-950/60 p-4 backdrop-blur-xs">
      <div className="w-full max-w-2xl rounded-2xl border border-[var(--border-card)] bg-[var(--bg-surface)] p-6 shadow-2xl">
        <div className="mb-4 flex items-start justify-between gap-3 border-b border-[var(--border-card)] pb-4">
          <div>
            <h2 className="text-lg font-bold text-[var(--text-primary)]">Mulai Sesi Stock Opname</h2>
            <p className="text-xs text-[var(--text-secondary)]">
              Saldo sistem dibekukan saat sesi dibuat sehingga selisih dihitung terhadap kondisi awal.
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
              {outlets.map((outlet) => (
                <option key={outlet.id} value={outlet.id}>
                  {outlet.name}
                </option>
              ))}
            </SelectInput>
          </Field>
          <Field label="Tipe Opname" required>
            <SelectInput value={countType} onChange={(event) => setCountType(event.target.value)}>
              {COUNT_TYPE_OPTIONS.map((option) => (
                <option key={option.value} value={option.value}>
                  {option.label}
                </option>
              ))}
            </SelectInput>
          </Field>
          <Field label="Lokasi Rak" hint="Kode lokasi penyimpanan, contoh MAIN atau RAK-A.">
            <TextInput value={locationCode} onChange={(event) => setLocationCode(event.target.value)} />
          </Field>
          <Field label="Tanggal Jadwal" required>
            <TextInput type="date" value={scheduledDate} onChange={(event) => setScheduledDate(event.target.value)} />
          </Field>
          <Field label="Jenis Item">
            <SelectInput value={itemType} onChange={(event) => setItemType(event.target.value as InventoryItemType | '')}>
              <option value="">Semua jenis</option>
              <option value="PRODUCT">Produk</option>
              <option value="INGREDIENT">Bahan Baku</option>
            </SelectInput>
          </Field>
          <Field label="Catatan">
            <TextInput value={notes} onChange={(event) => setNotes(event.target.value)} placeholder="Contoh: opname spot rak A" />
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
              if (outletId === '') {
                setError('Cabang wajib dipilih.')
                return
              }
              mutation.mutate()
            }}
          >
            {mutation.isPending ? 'Menyimpan...' : 'Mulai Sesi'}
          </Button>
        </div>
      </div>
    </div>
  )
}

function StockCountWorksheetDialog({ countId, onClose }: { countId: string; onClose: () => void }) {
  const queryClient = useQueryClient()
  const [goodQty, setGoodQty] = useState<Record<string, string>>({})
  const [damagedQty, setDamagedQty] = useState<Record<string, string>>({})
  const [expiredQty, setExpiredQty] = useState<Record<string, string>>({})
  const [error, setError] = useState<string | null>(null)
  const [success, setSuccess] = useState<string | null>(null)

  const countQuery = useQuery({
    queryKey: ['inventory-stock-count-detail', countId],
    queryFn: () => inventoryApi.getStockCount(countId),
  })
  const count = countQuery.data

  const invalidate = () => {
    void queryClient.invalidateQueries({ queryKey: ['inventory-stock-count-detail', countId] })
    void queryClient.invalidateQueries({ queryKey: ['inventory-stock-counts'] })
    void queryClient.invalidateQueries({ queryKey: ['inventory-adjustments'] })
    void queryClient.invalidateQueries({ queryKey: ['inventory-stocks'] })
    void queryClient.invalidateQueries({ queryKey: ['inventory-stocks-low'] })
    void queryClient.invalidateQueries({ queryKey: ['inventory-movements'] })
    void queryClient.invalidateQueries({ queryKey: ['inventory-audit'] })
  }

  const saveMutation = useMutation({
    mutationFn: () => {
      if (!count) throw new Error('Sesi opname belum termuat')
      return inventoryApi.updateStockCountItems(count.id, {
        items: count.items.map((item) => ({
          id: item.id,
          good_quantity: quantityValue(goodQty, item.id, item.good_quantity),
          damaged_quantity: quantityValue(damagedQty, item.id, item.damaged_quantity),
          expired_quantity: quantityValue(expiredQty, item.id, item.expired_quantity),
          input_unit_id: null,
          note: item.note,
        })),
      })
    },
    onSuccess: (next) => {
      setError(null)
      setSuccess('Hitung fisik berhasil disimpan.')
      setGoodQty({})
      setDamagedQty({})
      setExpiredQty({})
      queryClient.setQueryData(['inventory-stock-count-detail', countId], next)
      void queryClient.invalidateQueries({ queryKey: ['inventory-stock-counts'] })
    },
    onError: (err) => {
      setSuccess(null)
      setError(extractErrorMessage(err, 'Gagal menyimpan hitung fisik'))
    },
  })

  const submitMutation = useMutation({
    mutationFn: async () => {
      if (!count) throw new Error('Sesi opname belum termuat')
      const hasPending =
        Object.keys(goodQty).length > 0 || Object.keys(damagedQty).length > 0 || Object.keys(expiredQty).length > 0
      if (hasPending) {
        await inventoryApi.updateStockCountItems(count.id, {
          items: count.items.map((item) => ({
            id: item.id,
            good_quantity: quantityValue(goodQty, item.id, item.good_quantity),
            damaged_quantity: quantityValue(damagedQty, item.id, item.damaged_quantity),
            expired_quantity: quantityValue(expiredQty, item.id, item.expired_quantity),
            input_unit_id: null,
            note: item.note,
          })),
        })
        setGoodQty({})
        setDamagedQty({})
        setExpiredQty({})
      }
      return inventoryApi.submitStockCount(count.id)
    },
    onSuccess: (next) => {
      setError(null)
      setSuccess(
        next.status === 'RECONCILED'
          ? 'Opname selesai tanpa selisih dan saldo sudah sesuai.'
          : 'Selisih ditemukan. Berita acara penyesuaian telah dibuat dan menunggu persetujuan.',
      )
      queryClient.setQueryData(['inventory-stock-count-detail', countId], next)
      invalidate()
    },
    onError: (err) => {
      setSuccess(null)
      setError(extractErrorMessage(err, 'Gagal finalisasi opname'))
    },
  })

  const editable = count ? count.status === 'IN_PROGRESS' || count.status === 'DRAFT' : false
  const totalVariance = count
    ? count.items.reduce((sum, item) => {
        const good = quantityValue(goodQty, item.id, item.good_quantity)
        const damaged = quantityValue(damagedQty, item.id, item.damaged_quantity)
        const expired = quantityValue(expiredQty, item.id, item.expired_quantity)
        const variance = good + damaged + expired - item.system_qty
        return sum + variance * (item.unit_cost ?? 0)
      }, 0)
    : 0
  const totalFindings = count
    ? count.items.reduce((sum, item) => {
        const damaged = quantityValue(damagedQty, item.id, item.damaged_quantity)
        const expired = quantityValue(expiredQty, item.id, item.expired_quantity)
        return sum + damaged + expired
      }, 0)
    : 0

  return (
    <div className="fixed inset-0 z-50 flex items-center justify-center bg-slate-950/60 p-4 backdrop-blur-xs">
      <div className="max-h-[92vh] w-full max-w-5xl overflow-y-auto rounded-2xl border border-[var(--border-card)] bg-[var(--bg-surface)] p-6 shadow-2xl">
        <div className="mb-4 flex items-start justify-between gap-3 border-b border-[var(--border-card)] pb-4">
          <div>
            <h2 className="text-lg font-bold text-[var(--text-primary)]">
              {count ? `Kertas Kerja ${count.count_number}` : 'Kertas Kerja Opname'}
            </h2>
            <p className="mt-1 text-xs text-[var(--text-secondary)]">
              {count ? `${count.outlet_name} · ${STOCK_COUNT_TYPE_LABEL[count.count_type] ?? humanize(count.count_type)} · ${formatDate(count.scheduled_date)}` : 'Memuat...'}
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
        {success && (
          <div className="mb-4">
            <Alert tone="success" onClose={() => setSuccess(null)}>
              {success}
            </Alert>
          </div>
        )}

        {countQuery.isLoading || !count ? (
          <LoadingBlock label="Memuat kertas kerja..." />
        ) : (
          <div className="space-y-4">
            <div className="flex flex-wrap items-center gap-2">
              <Badge tone={stockCountStatusTone(count.status)}>
                {STOCK_COUNT_STATUS_LABEL[count.status] ?? humanize(count.status)}
              </Badge>
              <span className="text-xs text-[var(--text-secondary)]">{count.items.length} baris hitung</span>
              <span className="text-xs font-semibold text-[var(--text-primary)]">
                Total selisih: {formatRupiah(totalVariance)}
              </span>
              <span className="text-xs font-semibold text-[var(--text-primary)]">
                Temuan pemusnahan: {formatNumber(totalFindings)}
              </span>
            </div>

            {count.write_offs && count.write_offs.length > 0 && (
              <Alert tone="info">
                <div className="flex flex-wrap items-center gap-2">
                  <span>Opname ini menghasilkan pemusnahan stok:</span>
                  {count.write_offs.map((wof) => (
                    <Link
                      key={wof.id}
                      to={`/waste/write-offs?search=${encodeURIComponent(wof.write_off_number)}`}
                      className="font-mono text-xs font-semibold text-[var(--accent-primary)] underline"
                    >
                      {wof.write_off_number}
                    </Link>
                  ))}
                </div>
              </Alert>
            )}

            {totalFindings > 0 && count.status !== 'IN_PROGRESS' && count.status !== 'DRAFT' && (
              <Alert tone="warning">
                Barang rusak dan kedaluwarsa telah dikarantina melalui pemusnahan stok berstatus diajukan. Setujui
                dokumen pemusnahan untuk menghapus saldo secara permanen.
              </Alert>
            )}

            <div className="overflow-hidden rounded-xl border border-[var(--border-card)]">
              <div className="overflow-x-auto">
                <table className="w-full min-w-[1100px] text-left text-xs">
                  <thead>
                    <tr className="border-b border-[var(--border-card)] bg-[var(--bg-muted)]/50 text-[10px] font-bold uppercase tracking-wider text-[var(--text-secondary)]">
                      <th className="px-3 py-2">Item</th>
                      <th className="px-3 py-2">Batch</th>
                      <th className="px-3 py-2 text-right">Stok Sistem (Frozen)</th>
                      <th className="px-3 py-2 text-right">Fisik Baik</th>
                      <th className="px-3 py-2 text-right">Rusak</th>
                      <th className="px-3 py-2 text-right">Kedaluwarsa</th>
                      <th className="px-3 py-2 text-right">Total Fisik</th>
                      <th className="px-3 py-2 text-right">Selisih Kuantitas</th>
                      <th className="px-3 py-2 text-right">Selisih Nilai</th>
                    </tr>
                  </thead>
                  <tbody>
                    {count.items.map((item) => {
                      const good = quantityValue(goodQty, item.id, item.good_quantity)
                      const damaged = quantityValue(damagedQty, item.id, item.damaged_quantity)
                      const expired = quantityValue(expiredQty, item.id, item.expired_quantity)
                      const physicalTotal = good + damaged + expired
                      const variance = physicalTotal - item.system_qty
                      const value = variance * (item.unit_cost ?? 0)
                      return (
                        <tr key={item.id} className="border-b border-[var(--border-card)] last:border-b-0">
                          <td className="px-3 py-2">
                            <p className="font-semibold text-[var(--text-primary)]">{item.item_name}</p>
                            <p className="mt-0.5 font-mono text-[10px] text-[var(--text-secondary)]">
                              {item.item_code} · {itemTypeLabel(item.item_type)}
                            </p>
                          </td>
                          <td className="px-3 py-2 font-mono text-[10px] text-[var(--text-secondary)]">{item.batch_number || '—'}</td>
                          <td className="px-3 py-2 text-right text-[var(--text-primary)]">
                            {formatNumber(item.system_qty)} {item.unit_code}
                          </td>
                          <td className="px-3 py-2 text-right">
                            {editable ? (
                              <TextInput
                                type="number"
                                min="0"
                                step="0.0001"
                                aria-label={`Fisik baik ${item.item_name}`}
                                className="ml-auto max-w-[100px] text-right"
                                value={goodQty[item.id] ?? String(item.good_quantity)}
                                onChange={(event) => setGoodQty((prev) => ({ ...prev, [item.id]: event.target.value }))}
                              />
                            ) : (
                              <span className="text-[var(--text-primary)]">{formatNumber(item.good_quantity)}</span>
                            )}
                          </td>
                          <td className="px-3 py-2 text-right">
                            {editable ? (
                              <TextInput
                                type="number"
                                min="0"
                                step="0.0001"
                                aria-label={`Barang rusak ${item.item_name}`}
                                className="ml-auto max-w-[100px] text-right"
                                value={damagedQty[item.id] ?? String(item.damaged_quantity)}
                                onChange={(event) => setDamagedQty((prev) => ({ ...prev, [item.id]: event.target.value }))}
                              />
                            ) : (
                              <span className="text-[var(--text-primary)]">{formatNumber(item.damaged_quantity)}</span>
                            )}
                          </td>
                          <td className="px-3 py-2 text-right">
                            {editable ? (
                              <TextInput
                                type="number"
                                min="0"
                                step="0.0001"
                                aria-label={`Barang kedaluwarsa ${item.item_name}`}
                                className="ml-auto max-w-[100px] text-right"
                                value={expiredQty[item.id] ?? String(item.expired_quantity)}
                                onChange={(event) => setExpiredQty((prev) => ({ ...prev, [item.id]: event.target.value }))}
                              />
                            ) : (
                              <span className="text-[var(--text-primary)]">{formatNumber(item.expired_quantity)}</span>
                            )}
                          </td>
                          <td className="px-3 py-2 text-right font-semibold text-[var(--text-primary)]">
                            {formatNumber(physicalTotal)} {item.unit_code}
                          </td>
                          <td className={`px-3 py-2 text-right font-semibold ${variance === 0 ? 'text-[var(--text-secondary)]' : variance > 0 ? 'text-emerald-600 dark:text-emerald-400' : 'text-rose-600 dark:text-rose-400'}`}>
                            {variance > 0 ? '+' : ''}
                            {formatNumber(variance)} {item.unit_code}
                          </td>
                          <td className="px-3 py-2 text-right text-[var(--text-primary)]">{formatRupiah(value)}</td>
                        </tr>
                      )
                    })}
                  </tbody>
                </table>
              </div>
            </div>

            <p className="text-[11px] text-[var(--text-secondary)]">
              Total fisik otomatis dihitung dari fisik baik + rusak + kedaluwarsa. Barang rusak dan kedaluwarsa akan
              otomatis membentuk dokumen pemusnahan stok berstatus diajukan saat opname difinalisasi.
            </p>

            <div className="flex flex-wrap justify-end gap-2 border-t border-[var(--border-card)] pt-4">
              <Button variant="ghost" onClick={onClose}>
                Tutup
              </Button>
              {editable && (
                <>
                  <PermissionGuard permission="inventory:opname:manage">
                    <Button variant="secondary" disabled={saveMutation.isPending} onClick={() => saveMutation.mutate()}>
                      {saveMutation.isPending ? 'Menyimpan...' : 'Simpan Hitung Fisik'}
                    </Button>
                  </PermissionGuard>
                  <PermissionGuard permission="inventory:opname:manage">
                    <Button
                      variant="primary"
                      disabled={submitMutation.isPending}
                      onClick={() => {
                        const nextError = count.items.some(
                          (item) =>
                            Number.isNaN(quantityValue(goodQty, item.id, item.good_quantity)) ||
                            Number.isNaN(quantityValue(damagedQty, item.id, item.damaged_quantity)) ||
                            Number.isNaN(quantityValue(expiredQty, item.id, item.expired_quantity)),
                        )
                          ? 'Ada nilai hitung fisik yang tidak valid.'
                          : null
                        setError(nextError)
                        if (!nextError) submitMutation.mutate()
                      }}
                    >
                      <Send className="h-3.5 w-3.5" />
                      {submitMutation.isPending ? 'Memproses...' : 'Setujui & Finalisasi Opname'}
                    </Button>
                  </PermissionGuard>
                </>
              )}
            </div>
          </div>
        )}
      </div>
    </div>
  )
}

function AdjustmentTab() {
  const { activeOutletId } = useAuth()
  const [outletId, setOutletId] = useState<number | ''>(activeOutletId ?? '')
  const [adjustmentType, setAdjustmentType] = useState('')
  const [status, setStatus] = useState('')
  const [dateFrom, setDateFrom] = useState('')
  const [dateTo, setDateTo] = useState('')
  const [search, setSearch] = useState('')
  const [page, setPage] = useState(1)
  const [sortBy, setSortBy] = useState('')
  const [sortDir, setSortDir] = useState<'asc' | 'desc' | ''>('')
  const [detailId, setDetailId] = useState<string | null>(null)

  const optionsQuery = useQuery({ queryKey: ['inventory-options'], queryFn: inventoryApi.options })
  const filter: AdjustmentFilter = {
    outlet_id: outletId,
    adjustment_type: adjustmentType,
    status,
    date_from: dateFrom,
    date_to: dateTo,
    search,
    sort_by: sortBy || undefined,
    sort_dir: sortDir || undefined,
    page,
    limit: PAGE_SIZE,
  }
  const adjustmentsQuery = useQuery({
    queryKey: ['inventory-adjustments', filter],
    queryFn: () => inventoryApi.listAdjustments(filter),
  })

  const rows = adjustmentsQuery.data?.data ?? []
  const meta = adjustmentsQuery.data?.meta
  const totalPages = meta?.total_pages ?? 1
  const currentPage = Math.min(page, Math.max(1, totalPages))

  const changeSort = (column: string) => {
    const next = nextSortState(sortBy, sortDir, column)
    setSortBy(next.sortBy)
    setSortDir(next.sortDir)
    setPage(1)
  }

  const resetFilter = () => {
    setOutletId(activeOutletId ?? '')
    setAdjustmentType('')
    setStatus('')
    setDateFrom('')
    setDateTo('')
    setSearch('')
    setSortBy('')
    setSortDir('')
    setPage(1)
  }

  return (
    <div className="space-y-4">
      <div className="rounded-2xl border border-[var(--border-card)] bg-[var(--bg-surface)] p-4">
        <div className="grid gap-3 md:grid-cols-2 lg:grid-cols-12 lg:items-end">
          <div className="lg:col-span-2">
            <Field label="Cabang">
              <SelectInput
                aria-label="Filter cabang penyesuaian"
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
            <Field label="Jenis Penyesuaian">
              <SelectInput
                aria-label="Filter jenis penyesuaian"
                value={adjustmentType}
                onChange={(event) => {
                  setAdjustmentType(event.target.value)
                  setPage(1)
                }}
              >
                <option value="">Semua jenis</option>
                {Object.entries(ADJUSTMENT_TYPE_LABEL).map(([value, label]) => (
                  <option key={value} value={value}>
                    {label}
                  </option>
                ))}
              </SelectInput>
            </Field>
          </div>
          <div className="lg:col-span-2">
            <Field label="Status">
              <SelectInput
                aria-label="Filter status penyesuaian"
                value={status}
                onChange={(event) => {
                  setStatus(event.target.value)
                  setPage(1)
                }}
              >
                <option value="">Semua status</option>
                {Object.entries(ADJUSTMENT_STATUS_LABEL).map(([value, label]) => (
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
                aria-label="Filter penyesuaian dari tanggal"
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
                aria-label="Filter penyesuaian sampai tanggal"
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
                  placeholder="Nomor / alasan..."
                  className="pl-10"
                  aria-label="Cari penyesuaian"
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

      {adjustmentsQuery.isError && (
        <Alert tone="error">{extractErrorMessage(adjustmentsQuery.error, 'Gagal memuat berita acara penyesuaian')}</Alert>
      )}

      {adjustmentsQuery.isLoading ? (
        <LoadingBlock label="Memuat berita acara penyesuaian..." />
      ) : rows.length === 0 ? (
        <EmptyState
          icon={ClipboardCheck}
          title="Belum ada berita acara penyesuaian"
          description="Berita acara dibuat otomatis saat opname menemukan selisih, atau dicatat manual untuk barang rusak dan hilang."
        />
      ) : (
        <div className="overflow-hidden rounded-2xl border border-[var(--border-card)] bg-[var(--bg-surface)] shadow-xs">
          <div className="overflow-x-auto">
            <table className="w-full min-w-[980px] border-collapse text-left text-sm">
              <thead>
                <tr className="border-b border-[var(--border-card)] bg-[var(--bg-muted)]/60 text-[10px] font-bold uppercase tracking-wider text-[var(--text-secondary)]">
                  <SortableHeader column="adjustment_number" label="Nomor" sortBy={sortBy} sortDir={sortDir} onSort={changeSort} />
                  <SortableHeader column="outlet_name" label="Cabang" sortBy={sortBy} sortDir={sortDir} onSort={changeSort} />
                  <SortableHeader column="adjustment_type" label="Jenis" sortBy={sortBy} sortDir={sortDir} onSort={changeSort} />
                  <th className="px-3 py-3">Alasan</th>
                  <SortableHeader column="item_count" label="Item" align="center" sortBy={sortBy} sortDir={sortDir} onSort={changeSort} />
                  <SortableHeader column="total_variance_value" label="Selisih Nilai" align="right" sortBy={sortBy} sortDir={sortDir} onSort={changeSort} />
                  <SortableHeader column="net_variance_qty" label="Selisih Satuan" align="right" sortBy={sortBy} sortDir={sortDir} onSort={changeSort} />
                  <SortableHeader column="status" label="Status" sortBy={sortBy} sortDir={sortDir} onSort={changeSort} />
                  <th className="px-3 py-3 text-right">Aksi</th>
                </tr>
              </thead>
              <tbody>
                {rows.map((row) => (
                  <tr key={row.id} className="border-b border-[var(--border-card)] last:border-b-0 hover:bg-[var(--bg-muted)]/30">
                    <td className="px-3 py-3">
                      <p className="font-mono text-xs font-semibold text-[var(--text-primary)]">{row.adjustment_number}</p>
                      <p className="mt-0.5 text-[11px] text-[var(--text-secondary)]">{formatDateTime(row.created_at)}</p>
                    </td>
                    <td className="px-3 py-3 text-xs text-[var(--text-secondary)]">{row.outlet_name}</td>
                    <td className="px-3 py-3 text-xs text-[var(--text-secondary)]">
                      {ADJUSTMENT_TYPE_LABEL[row.adjustment_type] ?? humanize(row.adjustment_type)}
                    </td>
                    <td className="px-3 py-3 text-xs text-[var(--text-secondary)]">{row.reason}</td>
                    <td className="px-3 py-3 text-center text-xs font-semibold text-[var(--text-primary)]">{formatNumber(row.item_count)}</td>
                    <td className="px-3 py-3 text-right text-xs font-semibold text-[var(--text-primary)]">
                      {formatRupiah(row.total_variance_value)}
                    </td>
                    <td className="px-3 py-3 text-right">
                      <UnitVarianceText summary={row.unit_variance_summary} net={row.net_variance_qty} />
                    </td>
                    <td className="px-3 py-3">
                      <Badge tone={row.status === 'POSTED' ? 'success' : row.status === 'DRAFT' ? 'warning' : 'neutral'}>
                        {ADJUSTMENT_STATUS_LABEL[row.status] ?? humanize(row.status)}
                      </Badge>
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
              Menampilkan {rows.length} dari {formatNumber(meta?.total_items ?? rows.length)} berita acara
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

      {detailId && <AdjustmentDetailDialog adjustmentId={detailId} onClose={() => setDetailId(null)} />}
    </div>
  )
}

function AdjustmentDetailDialog({ adjustmentId, onClose }: { adjustmentId: string; onClose: () => void }) {
  const queryClient = useQueryClient()
  const [error, setError] = useState<string | null>(null)
  const [success, setSuccess] = useState<string | null>(null)

  const adjustmentQuery = useQuery({
    queryKey: ['inventory-adjustment-detail', adjustmentId],
    queryFn: () => inventoryApi.getAdjustment(adjustmentId),
  })
  const adjustment = adjustmentQuery.data

  const postMutation = useMutation({
    mutationFn: () => inventoryApi.postAdjustment(adjustmentId),
    onSuccess: (next) => {
      setError(null)
      setSuccess('Penyesuaian berhasil diposting. Saldo stok, lapisan valuasi, dan kartu stok telah diperbarui.')
      queryClient.setQueryData(['inventory-adjustment-detail', adjustmentId], next)
      void queryClient.invalidateQueries({ queryKey: ['inventory-adjustments'] })
      void queryClient.invalidateQueries({ queryKey: ['inventory-stock-counts'] })
      void queryClient.invalidateQueries({ queryKey: ['inventory-stocks'] })
      void queryClient.invalidateQueries({ queryKey: ['inventory-stocks-low'] })
      void queryClient.invalidateQueries({ queryKey: ['inventory-movements'] })
      void queryClient.invalidateQueries({ queryKey: ['inventory-audit'] })
    },
    onError: (err) => {
      setSuccess(null)
      setError(extractErrorMessage(err, 'Gagal memposting penyesuaian'))
    },
  })

  const totalValue = adjustment
    ? adjustment.items.reduce((sum, item) => sum + item.quantity_delta * (item.unit_cost ?? 0), 0)
    : 0

  return (
    <div className="fixed inset-0 z-50 flex items-center justify-center bg-slate-950/60 p-4 backdrop-blur-xs">
      <div className="max-h-[92vh] w-full max-w-3xl overflow-y-auto rounded-2xl border border-[var(--border-card)] bg-[var(--bg-surface)] p-6 shadow-2xl">
        <div className="mb-4 flex items-start justify-between gap-3 border-b border-[var(--border-card)] pb-4">
          <div>
            <h2 className="text-lg font-bold text-[var(--text-primary)]">
              {adjustment ? adjustment.adjustment_number : 'Detail Penyesuaian'}
            </h2>
            <p className="mt-1 text-xs text-[var(--text-secondary)]">
              {adjustment ? `${adjustment.outlet_name} · ${ADJUSTMENT_TYPE_LABEL[adjustment.adjustment_type] ?? humanize(adjustment.adjustment_type)}` : 'Memuat...'}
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
        {success && (
          <div className="mb-4">
            <Alert tone="success" onClose={() => setSuccess(null)}>
              {success}
            </Alert>
          </div>
        )}

        {adjustmentQuery.isLoading || !adjustment ? (
          <LoadingBlock label="Memuat detail penyesuaian..." />
        ) : (
          <div className="space-y-4">
            <div className="flex flex-wrap items-center gap-2">
              <Badge tone={adjustment.status === 'POSTED' ? 'success' : 'warning'}>
                {ADJUSTMENT_STATUS_LABEL[adjustment.status] ?? humanize(adjustment.status)}
              </Badge>
              <span className="text-xs text-[var(--text-secondary)]">{adjustment.reason}</span>
              <span className="text-xs font-semibold text-[var(--text-primary)]">Nilai: {formatRupiah(totalValue)}</span>
            </div>

            <div className="overflow-hidden rounded-xl border border-[var(--border-card)]">
              <table className="w-full text-left text-xs">
                <thead>
                  <tr className="border-b border-[var(--border-card)] bg-[var(--bg-muted)]/50 text-[10px] font-bold uppercase tracking-wider text-[var(--text-secondary)]">
                    <th className="px-3 py-2">Item</th>
                    <th className="px-3 py-2">Batch</th>
                    <th className="px-3 py-2 text-right">Selisih</th>
                    <th className="px-3 py-2 text-right">Harga Satuan</th>
                    <th className="px-3 py-2">Catatan</th>
                  </tr>
                </thead>
                <tbody>
                  {adjustment.items.map((item) => (
                    <tr key={item.id} className="border-b border-[var(--border-card)] last:border-b-0">
                      <td className="px-3 py-2">
                        <p className="font-semibold text-[var(--text-primary)]">{item.item_name}</p>
                        <p className="mt-0.5 font-mono text-[10px] text-[var(--text-secondary)]">{item.item_code}</p>
                      </td>
                      <td className="px-3 py-2 font-mono text-[10px] text-[var(--text-secondary)]">{item.batch_number || '—'}</td>
                      <td className={`px-3 py-2 text-right font-semibold ${item.quantity_delta >= 0 ? 'text-emerald-600 dark:text-emerald-400' : 'text-rose-600 dark:text-rose-400'}`}>
                        {item.quantity_delta > 0 ? '+' : ''}
                        {formatNumber(item.quantity_delta)} {item.unit_code}
                      </td>
                      <td className="px-3 py-2 text-right text-[var(--text-primary)]">{formatRupiah(item.unit_cost)}</td>
                      <td className="px-3 py-2 text-[var(--text-secondary)]">{item.note || '—'}</td>
                    </tr>
                  ))}
                </tbody>
              </table>
            </div>

            <div className="flex flex-wrap justify-end gap-2 border-t border-[var(--border-card)] pt-4">
              <Button variant="ghost" onClick={onClose}>
                Tutup
              </Button>
              {adjustment.status === 'DRAFT' && (
                <PermissionGuard permission="inventory:opname:approve">
                  <Button variant="primary" disabled={postMutation.isPending} onClick={() => postMutation.mutate()}>
                    <ShieldCheck className="h-3.5 w-3.5" />
                    {postMutation.isPending ? 'Memposting...' : 'Setujui & Posting Penyesuaian'}
                  </Button>
                </PermissionGuard>
              )}
            </div>
          </div>
        )}
      </div>
    </div>
  )
}
