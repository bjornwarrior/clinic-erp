import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query'
import { ChevronDown, ChevronRight, Coins, Layers, Plus, Search, Truck } from 'lucide-react'
import { useState } from 'react'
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
import { humanize, itemTypeLabel, LANDED_COST_TYPE_LABEL } from './format'
import { DebouncedItemSelect } from './ItemPicker'
import { defaultUnitForItem } from './UnitInput'
import type { InventoryItemType, InventoryOption, SearchItem, ValuationFilter, ValuationRow } from './types'

const PAGE_SIZE = 20

export function InventoryValuationPage() {
  const { activeOutletId } = useAuth()
  const [outletId, setOutletId] = useState<number | ''>(activeOutletId ?? '')
  const [itemType, setItemType] = useState<InventoryItemType | ''>('')
  const [method, setMethod] = useState('')
  const [search, setSearch] = useState('')
  const [page, setPage] = useState(1)
  const [expanded, setExpanded] = useState<Set<string>>(() => new Set())
  const [landedOpen, setLandedOpen] = useState(false)

  const optionsQuery = useQuery({ queryKey: ['inventory-options'], queryFn: inventoryApi.options })
  const filter: ValuationFilter = { outlet_id: outletId, item_type: itemType, method, search, page, limit: PAGE_SIZE }
  const valuationQuery = useQuery({
    queryKey: ['inventory-valuation', filter],
    queryFn: () => inventoryApi.getValuation(filter),
  })
  const costQuery = useQuery({ queryKey: ['inventory-cost-adjustments'], queryFn: inventoryApi.listCostAdjustments })

  const report = valuationQuery.data
  const rows = report?.items ?? []
  const totalPages = report ? Math.max(1, Math.ceil(report.total / report.limit)) : 1
  const currentPage = Math.min(page, totalPages)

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
        <StatCard
          label="Landed Cost Bulan Ini"
          value={formatRupiah(report?.landed_cost_this_month ?? 0)}
          subtext="Biaya yang dibebankan"
          tone="warning"
        />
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
          <div className="lg:col-span-5">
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
        {costQuery.isLoading ? (
          <LoadingBlock label="Memuat riwayat landed cost..." />
        ) : (costQuery.data ?? []).length === 0 ? (
          <p className="text-xs text-[var(--text-secondary)]">Belum ada landed cost yang dicatat.</p>
        ) : (
          <div className="overflow-hidden rounded-xl border border-[var(--border-card)]">
            <table className="w-full text-left text-xs">
              <thead>
                <tr className="border-b border-[var(--border-card)] bg-[var(--bg-muted)]/50 text-[10px] font-bold uppercase tracking-wider text-[var(--text-secondary)]">
                  <th className="px-3 py-2">Waktu</th>
                  <th className="px-3 py-2">Item</th>
                  <th className="px-3 py-2">Cabang</th>
                  <th className="px-3 py-2">Jenis Biaya</th>
                  <th className="px-3 py-2 text-right">Nominal</th>
                  <th className="px-3 py-2">Dicatat Oleh</th>
                </tr>
              </thead>
              <tbody>
                {(costQuery.data ?? []).map((row) => (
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
                      {LANDED_COST_TYPE_LABEL[row.adjustment_type] ?? humanize(row.adjustment_type)}
                    </td>
                    <td className="px-3 py-2 text-right font-semibold text-[var(--text-primary)]">{formatRupiah(row.amount)}</td>
                    <td className="px-3 py-2 text-[var(--text-secondary)]">{row.posted_by_name || 'Sistem'}</td>
                  </tr>
                ))}
              </tbody>
            </table>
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
  const [adjustmentType, setAdjustmentType] = useState('FREIGHT')
  const [amount, setAmount] = useState('')
  const [notes, setNotes] = useState('')
  const [error, setError] = useState<string | null>(null)

  const mutation = useMutation({
    mutationFn: () =>
      inventoryApi.createCostAdjustment({
        item_type: item?.item_type ?? itemType,
        product_id: item?.product_id ?? null,
        ingredient_id: item?.ingredient_id ?? null,
        outlet_id: outletId === '' ? null : Number(outletId),
        batch_id: null,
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
            <SelectInput value={outletId} onChange={(event) => setOutletId(event.target.value === '' ? '' : Number(event.target.value))}>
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
