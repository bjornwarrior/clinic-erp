import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query'
import { CalendarClock, Layers, Search, ShieldAlert, ShieldCheck } from 'lucide-react'
import { useState } from 'react'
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
  TextArea,
  TextInput,
} from '../catalog/ui'
import { inventoryApi } from './api'
import { expiryStatusLabel, expiryTone, itemTypeLabel } from './format'
import { DebouncedItemSelect } from './ItemPicker'
import type { BatchFilter, BatchRow, InventoryItemType, SearchItem } from './types'

const PAGE_SIZE = 20

export function InventoryBatchesPage() {
  const { activeOutletId } = useAuth()
  const [outletId, setOutletId] = useState<number | ''>(activeOutletId ?? '')
  const [itemType, setItemType] = useState<InventoryItemType | ''>('')
  const [expiryStatus, setExpiryStatus] = useState('')
  const [includeInactive, setIncludeInactive] = useState(false)
  const [search, setSearch] = useState('')
  const [item, setItem] = useState<SearchItem | null>(null)
  const [page, setPage] = useState(1)
  const [quarantineTarget, setQuarantineTarget] = useState<BatchRow | null>(null)

  const optionsQuery = useQuery({ queryKey: ['inventory-options'], queryFn: inventoryApi.options })
  const filter: BatchFilter = {
    outlet_id: outletId,
    item_type: itemType,
    expiry_status: expiryStatus,
    include_inactive: includeInactive,
    search,
    product_id: item?.product_id ?? '',
    ingredient_id: item?.ingredient_id ?? '',
    page,
    limit: PAGE_SIZE,
  }
  const batchesQuery = useQuery({
    queryKey: ['inventory-batches', filter],
    queryFn: () => inventoryApi.listBatches(filter),
  })

  const rows = batchesQuery.data?.data ?? []
  const meta = batchesQuery.data?.meta
  const totalPages = meta?.total_pages ?? 1
  const currentPage = Math.min(page, Math.max(1, totalPages))

  return (
    <div className="space-y-6">
      <PageHeader
        eyebrow="Inventory"
        title="Batch & Kedaluwarsa"
        description="Radar kedaluwarsa batch, sisa stok per batch, dan karantina batch yang tidak layak pakai. Alokasi keluar otomatis mengikuti FEFO."
      />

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
                  setItemType(event.target.value as InventoryItemType | '')
                  setItem(null)
                  setPage(1)
                }}
              >
                <option value="">Semua jenis</option>
                <option value="PRODUCT">Produk</option>
                <option value="INGREDIENT">Bahan Baku</option>
              </SelectInput>
            </Field>
          </div>
          <div className="lg:col-span-4">
            <Field label="Item Tertentu" hint="Kosongkan untuk semua item.">
              <DebouncedItemSelect
                outletId={outletId}
                itemType={itemType}
                value={item}
                onChange={(next) => {
                  setItem(next)
                  setPage(1)
                }}
                ariaLabel="Cari item batch"
              />
            </Field>
          </div>
          <div className="lg:col-span-3">
            <Field label="Status Kedaluwarsa">
              <SelectInput
                aria-label="Filter status kedaluwarsa"
                value={expiryStatus}
                onChange={(event) => {
                  setExpiryStatus(event.target.value)
                  setPage(1)
                }}
              >
                <option value="">Semua kedaluwarsa</option>
                <option value="EXPIRED">Kedaluwarsa</option>
                <option value="CRITICAL">Kritis (&lt; 30 hari)</option>
                <option value="WARNING">Peringatan (31-60 hari)</option>
                <option value="NEAR">Mendekati (61-90 hari)</option>
                <option value="SAFE">Aman</option>
                <option value="NO_EXPIRY">Tanpa kedaluwarsa</option>
              </SelectInput>
            </Field>
          </div>
          <div className="lg:col-span-6">
            <Field label="Cari">
              <div className="relative">
                <Search className="pointer-events-none absolute left-3.5 top-1/2 h-4 w-4 -translate-y-1/2 text-[var(--text-secondary)]" />
                <TextInput
                  value={search}
                  onChange={(event) => {
                    setSearch(event.target.value)
                    setPage(1)
                  }}
                  placeholder="Cari item atau nomor batch..."
                  className="pl-10"
                  aria-label="Cari batch"
                />
              </div>
            </Field>
          </div>
          <div className="lg:col-span-3">
            <Field label="Batch Nonaktif">
              <Button
                className="w-full"
                variant={includeInactive ? 'primary' : 'secondary'}
                onClick={() => {
                  setIncludeInactive((prev) => !prev)
                  setPage(1)
                }}
              >
                <ShieldAlert className="h-3.5 w-3.5" />
                Tampilkan Nonaktif
              </Button>
            </Field>
          </div>
        </div>
      </div>

      {batchesQuery.isError && <Alert tone="error">{extractErrorMessage(batchesQuery.error, 'Gagal memuat batch')}</Alert>}

      {batchesQuery.isLoading ? (
        <LoadingBlock label="Memuat batch..." />
      ) : rows.length === 0 ? (
        <EmptyState
          icon={Layers}
          title="Belum ada batch"
          description="Batch muncul setelah saldo awal atau penerimaan stok dicatat."
        />
      ) : (
        <div className="overflow-hidden rounded-2xl border border-[var(--border-card)] bg-[var(--bg-surface)] shadow-xs">
          <div className="overflow-x-auto">
            <table className="w-full min-w-[1040px] border-collapse text-left text-sm">
              <thead>
                <tr className="border-b border-[var(--border-card)] bg-[var(--bg-muted)]/60 text-[10px] font-bold uppercase tracking-wider text-[var(--text-secondary)]">
                  <th className="px-5 py-3">Batch</th>
                  <th className="px-3 py-3">Item</th>
                  <th className="px-3 py-3">Cabang</th>
                  <th className="px-3 py-3 text-right">Sisa / Awal</th>
                  <th className="px-3 py-3">Kedaluwarsa</th>
                  <th className="px-3 py-3">Sisa Hari</th>
                  <th className="px-3 py-3 text-center">Status Batch</th>
                  <th className="px-5 py-3 text-right">Aksi</th>
                </tr>
              </thead>
              <tbody>
                {rows.map((row) => (
                  <tr key={row.id} className="border-b border-[var(--border-card)] last:border-b-0 hover:bg-[var(--bg-muted)]/30">
                    <td className="px-5 py-3">
                      <p className="font-mono text-xs font-semibold text-[var(--text-primary)]">{row.batch_number}</p>
                      <p className="mt-0.5 text-[11px] text-[var(--text-secondary)]">{row.supplier_name || 'Tanpa pemasok'}</p>
                    </td>
                    <td className="px-3 py-3">
                      <p className="text-sm font-semibold text-[var(--text-primary)]">{row.item_name}</p>
                      <div className="mt-1 flex flex-wrap items-center gap-1.5">
                        <Badge tone={row.item_type === 'PRODUCT' ? 'info' : 'primary'}>{itemTypeLabel(row.item_type)}</Badge>
                        <span className="font-mono text-[11px] text-[var(--text-secondary)]">{row.item_code}</span>
                      </div>
                    </td>
                    <td className="px-3 py-3 text-xs text-[var(--text-secondary)]">{row.outlet_name}</td>
                    <td className="px-3 py-3 text-right">
                      <span className="text-sm font-semibold text-[var(--text-primary)]">{formatNumber(row.quantity)}</span>
                      <span className="ml-1 text-[11px] text-[var(--text-secondary)]">/ {formatNumber(row.initial_quantity)}</span>
                    </td>
                    <td className="px-3 py-3 text-xs text-[var(--text-secondary)]">
                      <span className="inline-flex items-center gap-1.5">
                        <CalendarClock className="h-3.5 w-3.5" />
                        {formatDate(row.expiry_date)}
                      </span>
                    </td>
                    <td className="px-3 py-3 text-xs text-[var(--text-secondary)]">
                      {row.days_to_expiry === null ? '—' : `${formatNumber(row.days_to_expiry)} hari`}
                    </td>
                    <td className="px-3 py-3 text-center">
                      <div className="flex flex-col items-center gap-1">
                        <Badge tone={expiryTone(row.expiry_status)}>{expiryStatusLabel(row.expiry_status)}</Badge>
                        <Badge tone={row.is_active ? 'success' : 'danger'}>{row.is_active ? 'Aktif' : 'Karantina'}</Badge>
                      </div>
                    </td>
                    <td className="px-5 py-3 text-right">
                      <PermissionGuard permission="inventory:batch:manage">
                        <Button
                          variant={row.is_active ? 'danger' : 'secondary'}
                          onClick={() => setQuarantineTarget(row)}
                        >
                          {row.is_active ? (
                            <>
                              <ShieldAlert className="h-3.5 w-3.5" />
                              Karantina
                            </>
                          ) : (
                            <>
                              <ShieldCheck className="h-3.5 w-3.5" />
                              Aktifkan
                            </>
                          )}
                        </Button>
                      </PermissionGuard>
                    </td>
                  </tr>
                ))}
              </tbody>
            </table>
          </div>
          <div className="flex flex-col items-center justify-between gap-2 border-t border-[var(--border-card)] px-5 py-3 text-xs text-[var(--text-secondary)] sm:flex-row">
            <span>
              Menampilkan {rows.length} dari {formatNumber(meta?.total_items ?? rows.length)} batch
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

      {quarantineTarget && (
        <QuarantineDialog
          batch={quarantineTarget}
          onClose={() => setQuarantineTarget(null)}
        />
      )}
    </div>
  )
}

function QuarantineDialog({ batch, onClose }: { batch: BatchRow; onClose: () => void }) {
  const queryClient = useQueryClient()
  const [reason, setReason] = useState('')
  const [error, setError] = useState<string | null>(null)
  const nextActive = !batch.is_active

  const mutation = useMutation({
    mutationFn: () =>
      inventoryApi.setBatchQuarantine(batch.id, {
        is_active: nextActive,
        reason: reason.trim() ? reason.trim() : null,
      }),
    onSuccess: () => {
      void queryClient.invalidateQueries({ queryKey: ['inventory-batches'] })
      void queryClient.invalidateQueries({ queryKey: ['inventory-stocks'] })
      void queryClient.invalidateQueries({ queryKey: ['inventory-audit'] })
      onClose()
    },
    onError: (err) => setError(extractErrorMessage(err, 'Gagal memperbarui status batch')),
  })

  return (
    <div className="fixed inset-0 z-50 flex items-center justify-center bg-slate-950/60 p-4 backdrop-blur-xs">
      <div className="w-full max-w-lg rounded-2xl border border-[var(--border-card)] bg-[var(--bg-surface)] p-6 shadow-2xl">
        <h2 className="text-lg font-bold text-[var(--text-primary)]">
          {nextActive ? 'Aktifkan Kembali Batch' : 'Karantina Batch'}
        </h2>
        <p className="mt-1 text-xs text-[var(--text-secondary)]">
          {batch.item_name} · <span className="font-mono">{batch.batch_number}</span> · sisa {formatNumber(batch.quantity)}
        </p>
        {error && (
          <div className="mt-4">
            <Alert tone="error" onClose={() => setError(null)}>
              {error}
            </Alert>
          </div>
        )}
        <div className="mt-4">
          <Field label="Alasan" hint="Alasan akan tersimpan pada audit inventory.">
            <TextArea rows={3} value={reason} onChange={(event) => setReason(event.target.value)} />
          </Field>
        </div>
        <div className="mt-5 flex justify-end gap-2">
          <Button variant="ghost" onClick={onClose} disabled={mutation.isPending}>
            Batal
          </Button>
          <Button variant={nextActive ? 'primary' : 'danger'} disabled={mutation.isPending} onClick={() => mutation.mutate()}>
            {mutation.isPending ? 'Menyimpan...' : nextActive ? 'Aktifkan Batch' : 'Karantina Batch'}
          </Button>
        </div>
      </div>
    </div>
  )
}
