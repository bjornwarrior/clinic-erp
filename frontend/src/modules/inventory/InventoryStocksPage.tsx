import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query'
import { AlertTriangle, Boxes, CalendarClock, PackagePlus, Search } from 'lucide-react'
import { useMemo, useState } from 'react'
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
import { itemTypeLabel } from './format'
import type { InventoryItemType, OpeningBalancePayload, StockFilter } from './types'

const PAGE_SIZE = 20

export function InventoryStocksPage() {
  const { activeOutletId } = useAuth()
  const [outletId, setOutletId] = useState<number | ''>(activeOutletId ?? '')
  const [itemType, setItemType] = useState<InventoryItemType | ''>('')
  const [lowStock, setLowStock] = useState(false)
  const [search, setSearch] = useState('')
  const [page, setPage] = useState(1)
  const [openingOpen, setOpeningOpen] = useState(false)

  const optionsQuery = useQuery({ queryKey: ['inventory-options'], queryFn: inventoryApi.options })

  const filter: StockFilter = {
    outlet_id: outletId,
    item_type: itemType,
    low_stock: lowStock,
    search,
    page,
    limit: PAGE_SIZE,
  }

  const stocksQuery = useQuery({
    queryKey: ['inventory-stocks', filter],
    queryFn: () => inventoryApi.listStocks(filter),
  })
  const lowStockQuery = useQuery({
    queryKey: ['inventory-stocks-low', outletId, itemType],
    queryFn: () => inventoryApi.listStocks({ outlet_id: outletId, item_type: itemType, low_stock: true, page: 1, limit: 1 }),
  })
  const nearExpiryQuery = useQuery({
    queryKey: ['inventory-batches-near', outletId],
    queryFn: () => inventoryApi.listBatches({ outlet_id: outletId, expiry_status: 'CRITICAL', page: 1, limit: 1 }),
  })

  const rows = stocksQuery.data?.data ?? []
  const meta = stocksQuery.data?.meta
  const totalPages = meta?.total_pages ?? 1
  const currentPage = Math.min(page, Math.max(1, totalPages))

  return (
    <div className="space-y-6">
      <PageHeader
        eyebrow="Inventory"
        title="Saldo Stok"
        description="Pantau saldo stok per cabang, status stok menipis, batch terdekat kedaluwarsa, dan catat saldo awal persediaan."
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

      <div className="flex flex-col gap-3 rounded-2xl border border-[var(--border-card)] bg-[var(--bg-surface)] p-4 lg:flex-row lg:items-center lg:justify-between">
        <div className="flex flex-wrap items-center gap-2">
          <SelectInput
            aria-label="Filter cabang"
            value={outletId}
            onChange={(event) => {
              setOutletId(event.target.value === '' ? '' : Number(event.target.value))
              setPage(1)
            }}
            className="w-auto"
          >
            <option value="">Semua cabang</option>
            {(optionsQuery.data?.outlets ?? []).map((outlet) => (
              <option key={outlet.id} value={outlet.id}>
                {outlet.name}
              </option>
            ))}
          </SelectInput>
          <SelectInput
            aria-label="Filter jenis item"
            value={itemType}
            onChange={(event) => {
              setItemType(event.target.value as InventoryItemType | '')
              setPage(1)
            }}
            className="w-auto"
          >
            <option value="">Semua jenis</option>
            <option value="PRODUCT">Produk</option>
            <option value="INGREDIENT">Bahan Baku</option>
          </SelectInput>
          <Button
            variant={lowStock ? 'primary' : 'secondary'}
            onClick={() => {
              setLowStock((prev) => !prev)
              setPage(1)
            }}
          >
            <AlertTriangle className="h-3.5 w-3.5" />
            Stok Menipis
          </Button>
        </div>
        <div className="relative w-full lg:max-w-xs">
          <Search className="pointer-events-none absolute left-3.5 top-1/2 h-4 w-4 -translate-y-1/2 text-[var(--text-secondary)]" />
          <TextInput
            value={search}
            onChange={(event) => {
              setSearch(event.target.value)
              setPage(1)
            }}
            placeholder="Cari nama atau kode item..."
            className="pl-10"
            aria-label="Cari stok"
          />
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
            <table className="w-full min-w-[980px] border-collapse text-left text-sm">
              <thead>
                <tr className="border-b border-[var(--border-card)] bg-[var(--bg-muted)]/60 text-[10px] font-bold uppercase tracking-wider text-[var(--text-secondary)]">
                  <th className="px-5 py-3">Item</th>
                  <th className="px-3 py-3">Jenis</th>
                  <th className="px-3 py-3">Cabang / Lokasi</th>
                  <th className="px-3 py-3 text-right">Saldo</th>
                  <th className="px-3 py-3 text-right">Tersedia</th>
                  <th className="px-3 py-3 text-right">Batas Minimum</th>
                  <th className="px-3 py-3">Kedaluwarsa Terdekat</th>
                  <th className="px-3 py-3 text-center">Batch</th>
                  <th className="px-3 py-3 text-center">Status</th>
                </tr>
              </thead>
              <tbody>
                {rows.map((row) => (
                  <tr key={row.id} className="border-b border-[var(--border-card)] last:border-b-0 hover:bg-[var(--bg-muted)]/30">
                    <td className="px-5 py-3">
                      <p className="text-sm font-semibold text-[var(--text-primary)]">{row.item_name}</p>
                      <p className="mt-0.5 font-mono text-[11px] text-[var(--text-secondary)]">{row.item_code}</p>
                    </td>
                    <td className="px-3 py-3">
                      <Badge tone={row.item_type === 'PRODUCT' ? 'info' : 'primary'}>{itemTypeLabel(row.item_type)}</Badge>
                    </td>
                    <td className="px-3 py-3 text-xs text-[var(--text-secondary)]">
                      {row.outlet_name}
                      <span className="ml-1 rounded bg-[var(--bg-muted)] px-1.5 py-0.5 text-[10px] uppercase">{row.location_code}</span>
                    </td>
                    <td className="px-3 py-3 text-right text-sm font-semibold text-[var(--text-primary)]">
                      {formatNumber(row.quantity)}
                    </td>
                    <td className="px-3 py-3 text-right text-sm text-[var(--text-primary)]">{formatNumber(row.available_quantity)}</td>
                    <td className="px-3 py-3 text-right text-xs text-[var(--text-secondary)]">
                      {formatNumber(Math.max(row.reorder_point, row.min_stock_alert))}
                    </td>
                    <td className="px-3 py-3 text-xs text-[var(--text-secondary)]">
                      <span className="inline-flex items-center gap-1.5">
                        <CalendarClock className="h-3.5 w-3.5" />
                        {formatDate(row.nearest_expiry)}
                      </span>
                    </td>
                    <td className="px-3 py-3 text-center text-xs font-semibold text-[var(--text-primary)]">{row.batch_count}</td>
                    <td className="px-3 py-3 text-center">
                      <Badge tone={row.is_low_stock ? 'warning' : 'success'}>{row.is_low_stock ? 'Menipis' : 'Aman'}</Badge>
                    </td>
                  </tr>
                ))}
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
          productOptions={optionsQuery.data?.products ?? []}
          ingredientOptions={optionsQuery.data?.ingredients ?? []}
          defaultOutletId={outletId}
          onClose={() => setOpeningOpen(false)}
        />
      )}
    </div>
  )
}

function OpeningBalanceDialog({
  outletOptions,
  productOptions,
  ingredientOptions,
  defaultOutletId,
  onClose,
}: {
  outletOptions: Array<{ id: number; name: string }>
  productOptions: Array<{ id: number; code: string; name: string; unit_name?: string | null }>
  ingredientOptions: Array<{ id: number; code: string; name: string; unit_name?: string | null }>
  defaultOutletId: number | ''
  onClose: () => void
}) {
  const queryClient = useQueryClient()
  const [outletId, setOutletId] = useState<number | ''>(defaultOutletId)
  const [itemType, setItemType] = useState<InventoryItemType>('PRODUCT')
  const [itemId, setItemId] = useState<number | ''>('')
  const [quantity, setQuantity] = useState('')
  const [unitCost, setUnitCost] = useState('')
  const [batchNumber, setBatchNumber] = useState('')
  const [expiryDate, setExpiryDate] = useState('')
  const [reorderPoint, setReorderPoint] = useState('')
  const [reason, setReason] = useState('')
  const [error, setError] = useState<string | null>(null)

  const items = itemType === 'PRODUCT' ? productOptions : ingredientOptions

  const mutation = useMutation({
    mutationFn: () => {
      const payload: OpeningBalancePayload = {
        outlet_id: outletId === '' ? null : Number(outletId),
        item_type: itemType,
        product_id: itemType === 'PRODUCT' ? Number(itemId) : null,
        ingredient_id: itemType === 'INGREDIENT' ? Number(itemId) : null,
        quantity: Number(quantity),
        unit_cost: unitCost.trim() ? Number(unitCost) : null,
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
      onClose()
    },
    onError: (err) => setError(extractErrorMessage(err, 'Gagal menyimpan saldo awal')),
  })

  const validation = useMemo(() => {
    if (outletId === '') return 'Cabang wajib dipilih.'
    if (itemId === '') return 'Item wajib dipilih.'
    if (quantity.trim() === '' || Number(quantity) <= 0) return 'Kuantitas harus lebih besar dari 0.'
    return null
  }, [outletId, itemId, quantity])

  return (
    <div className="fixed inset-0 z-50 flex items-center justify-center bg-slate-950/60 p-4 backdrop-blur-xs">
      <div className="max-h-[92vh] w-full max-w-2xl overflow-y-auto rounded-2xl border border-[var(--border-card)] bg-[var(--bg-surface)] p-6 shadow-2xl">
        <div className="mb-4 flex items-start justify-between gap-3 border-b border-[var(--border-card)] pb-4">
          <div>
            <h2 className="text-lg font-bold text-[var(--text-primary)]">Catat Saldo Awal</h2>
            <p className="text-xs text-[var(--text-secondary)]">Membuat batch awal dan saldo stok dalam satu transaksi atomik.</p>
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
                setItemId('')
              }}
            >
              <option value="PRODUCT">Produk</option>
              <option value="INGREDIENT">Bahan Baku</option>
            </SelectInput>
          </Field>
          <div className="sm:col-span-2">
            <Field label={itemType === 'PRODUCT' ? 'Produk' : 'Bahan Baku'} required>
              <SelectInput value={itemId} onChange={(event) => setItemId(event.target.value === '' ? '' : Number(event.target.value))}>
                <option value="">Pilih item...</option>
                {items.map((item) => (
                  <option key={item.id} value={item.id}>
                    [{item.code}] {item.name}
                  </option>
                ))}
              </SelectInput>
            </Field>
          </div>
          <Field label="Kuantitas" required>
            <TextInput type="number" min="0" step="0.0001" value={quantity} onChange={(event) => setQuantity(event.target.value)} />
          </Field>
          <Field label="Harga Satuan" hint="Opsional, untuk valuasi awal.">
            <TextInput type="number" min="0" step="0.01" value={unitCost} onChange={(event) => setUnitCost(event.target.value)} />
          </Field>
          <Field label="Nomor Batch" hint="Kosongkan untuk memakai nomor otomatis.">
            <TextInput value={batchNumber} onChange={(event) => setBatchNumber(event.target.value)} placeholder="Contoh: BTH-2026-001" />
          </Field>
          <Field label="Tanggal Kedaluwarsa">
            <TextInput type="date" value={expiryDate} onChange={(event) => setExpiryDate(event.target.value)} />
          </Field>
          <Field label="Batas Minimum Stok">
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
