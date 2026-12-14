import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query'
import { CalendarClock, Fingerprint, Info, Layers, Pencil, Plus, Search, ShieldAlert, ShieldCheck } from 'lucide-react'
import { useEffect, useState } from 'react'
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
  TabBar,
  TextArea,
  TextInput,
} from '../catalog/ui'
import { inventoryApi } from './api'
import {
  expiryStatusLabel,
  expiryTone,
  humanize,
  itemTypeLabel,
  serialStatusTone,
  SERIAL_STATUS_LABEL,
  WARRANTY_STATE_LABEL,
} from './format'
import { DebouncedItemSelect } from './ItemPicker'
import type {
  BatchFilter,
  BatchRow,
  InventoryItemType,
  InventoryOption,
  SearchItem,
  SerialNumberFilter,
  SerialNumberRow,
} from './types'

const PAGE_SIZE = 20

function BatchExpiryTab() {
  const { activeOutletId } = useAuth()
  const [outletId, setOutletId] = useState<number | ''>(() => activeOutletId ?? '')
  const [itemType, setItemType] = useState<InventoryItemType | ''>('')
  const [expiryStatus, setExpiryStatus] = useState('')
  const [includeInactive, setIncludeInactive] = useState(false)
  const [search, setSearch] = useState('')
  const [item, setItem] = useState<SearchItem | null>(null)
  const [page, setPage] = useState(1)
  const [quarantineTarget, setQuarantineTarget] = useState<BatchRow | null>(null)

  // Keep the page scoped to the outlet selected in the header, including when
  // the session/outlet resolves after the first render.
  useEffect(() => {
    setOutletId(activeOutletId ?? '')
    setPage(1)
  }, [activeOutletId])

  const resetFilters = () => {
    setOutletId(activeOutletId ?? '')
    setItemType('')
    setExpiryStatus('')
    setIncludeInactive(false)
    setSearch('')
    setItem(null)
    setPage(1)
  }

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
    <div className="space-y-4">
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
            <Field label="Item Tertentu">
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
          <div className="flex justify-end md:col-span-2 lg:col-span-12">
            <Button variant="ghost" onClick={resetFilters} aria-label="Reset Filter Batch">
              Reset Filter
            </Button>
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
                    <td className="px-3 py-3 text-right" data-testid="batch-quantity">
                      <span className="text-sm font-semibold text-[var(--text-primary)]">{formatNumber(row.quantity)}</span>
                      <span className="ml-1 text-[11px] text-[var(--text-secondary)]">/ {formatNumber(row.initial_quantity)}</span>
                      {row.global_initial_quantity !== row.initial_quantity && (
                        <span
                          className="ml-1 inline-flex cursor-help align-middle text-[var(--text-secondary)]"
                          title={`Total lot global: ${formatNumber(row.global_initial_quantity)}`}
                        >
                          <Info
                            className="h-3 w-3"
                            aria-label={`Total lot global ${formatNumber(row.global_initial_quantity)}`}
                          />
                        </span>
                      )}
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

export function InventoryBatchesPage() {
  const [tab, setTab] = useState('batches')

  return (
    <div className="space-y-6">
      <PageHeader
        eyebrow="Inventory"
        title="Batch, Kedaluwarsa & Nomor Seri"
        description="Radar kedaluwarsa batch, sisa stok per batch, karantina batch tidak layak pakai, serta registrasi nomor seri dan garansi perangkat ritel."
      />
      <TabBar
        active={tab}
        onChange={setTab}
        tabs={[
          { id: 'batches', label: 'Batch & Kedaluwarsa', icon: Layers },
          { id: 'serials', label: 'Nomor Seri & Garansi', icon: Fingerprint },
        ]}
      />
      {tab === 'batches' ? <BatchExpiryTab /> : <SerialNumbersTab />}
    </div>
  )
}

function SerialNumbersTab() {
  const { activeOutletId } = useAuth()
  const [outletId, setOutletId] = useState<number | ''>(() => activeOutletId ?? '')
  const [status, setStatus] = useState('')
  const [search, setSearch] = useState('')
  const [page, setPage] = useState(1)
  const [createOpen, setCreateOpen] = useState(false)
  const [editTarget, setEditTarget] = useState<SerialNumberRow | null>(null)

  useEffect(() => {
    setOutletId(activeOutletId ?? '')
    setPage(1)
  }, [activeOutletId])

  const resetFilters = () => {
    setOutletId(activeOutletId ?? '')
    setStatus('')
    setSearch('')
    setPage(1)
  }

  const optionsQuery = useQuery({ queryKey: ['inventory-options'], queryFn: inventoryApi.options })
  const filter: SerialNumberFilter = { outlet_id: outletId, status, search, page, limit: PAGE_SIZE }
  const serialsQuery = useQuery({
    queryKey: ['inventory-serial-numbers', filter],
    queryFn: () => inventoryApi.listSerialNumbers(filter),
  })

  const rows = serialsQuery.data?.data ?? []
  const meta = serialsQuery.data?.meta
  const totalPages = meta?.total_pages ?? 1
  const currentPage = Math.min(page, Math.max(1, totalPages))

  return (
    <div className="space-y-4">
      <div className="rounded-2xl border border-[var(--border-card)] bg-[var(--bg-surface)] p-4">
        <div className="grid gap-3 md:grid-cols-2 lg:grid-cols-12 lg:items-end">
          <div className="lg:col-span-3">
            <Field label="Cabang">
              <SelectInput
                aria-label="Filter cabang nomor seri"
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
          <div className="lg:col-span-3">
            <Field label="Status">
              <SelectInput
                aria-label="Filter status nomor seri"
                value={status}
                onChange={(event) => {
                  setStatus(event.target.value)
                  setPage(1)
                }}
              >
                <option value="">Semua status</option>
                {Object.entries(SERIAL_STATUS_LABEL).map(([value, label]) => (
                  <option key={value} value={value}>
                    {label}
                  </option>
                ))}
              </SelectInput>
            </Field>
          </div>
          <div className="lg:col-span-4">
            <Field label="Cari">
              <div className="relative">
                <Search className="pointer-events-none absolute left-3.5 top-1/2 h-4 w-4 -translate-y-1/2 text-[var(--text-secondary)]" />
                <TextInput
                  value={search}
                  onChange={(event) => {
                    setSearch(event.target.value)
                    setPage(1)
                  }}
                  placeholder="Nomor seri / nama produk..."
                  className="pl-10"
                  aria-label="Cari nomor seri"
                />
              </div>
            </Field>
          </div>
          <div className="lg:col-span-2">
            <PermissionGuard permission="inventory:batch:manage">
              <Button variant="primary" className="w-full" onClick={() => setCreateOpen(true)}>
                <Plus className="h-3.5 w-3.5" />
                Registrasi
              </Button>
            </PermissionGuard>
          </div>
          <div className="flex justify-end md:col-span-2 lg:col-span-12">
            <Button variant="ghost" onClick={resetFilters} aria-label="Reset Filter Nomor Seri">
              Reset Filter
            </Button>
          </div>
        </div>
      </div>

      {serialsQuery.isError && (
        <Alert tone="error">{extractErrorMessage(serialsQuery.error, 'Gagal memuat nomor seri')}</Alert>
      )}

      {serialsQuery.isLoading ? (
        <LoadingBlock label="Memuat nomor seri..." />
      ) : rows.length === 0 ? (
        <EmptyState
          icon={Fingerprint}
          title="Belum ada nomor seri terdaftar"
          description="Registrasikan nomor seri perangkat ritel untuk melacak status dan masa berlaku garansinya."
          action={
            <PermissionGuard permission="inventory:batch:manage">
              <Button variant="primary" onClick={() => setCreateOpen(true)}>
                <Plus className="h-3.5 w-3.5" />
                Registrasi Nomor Seri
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
                  <th className="px-3 py-3">Nomor Seri</th>
                  <th className="px-3 py-3">Produk</th>
                  <th className="px-3 py-3">Batch</th>
                  <th className="px-3 py-3">Cabang</th>
                  <th className="px-3 py-3">Masa Garansi</th>
                  <th className="px-3 py-3">Status</th>
                  <th className="px-3 py-3 text-right">Aksi</th>
                </tr>
              </thead>
              <tbody>
                {rows.map((row) => (
                  <tr key={row.id} className="border-b border-[var(--border-card)] last:border-b-0 hover:bg-[var(--bg-muted)]/30">
                    <td className="px-3 py-3">
                      <p className="font-mono text-xs font-semibold text-[var(--text-primary)]">{row.serial_number}</p>
                    </td>
                    <td className="px-3 py-3">
                      <p className="text-sm font-semibold text-[var(--text-primary)]">{row.product_name}</p>
                      <p className="mt-0.5 font-mono text-[11px] text-[var(--text-secondary)]">{row.product_code}</p>
                    </td>
                    <td className="px-3 py-3 font-mono text-[10px] text-[var(--text-secondary)]">{row.batch_number || '—'}</td>
                    <td className="px-3 py-3 text-xs text-[var(--text-secondary)]">{row.outlet_name || '—'}</td>
                    <td className="px-3 py-3 text-xs text-[var(--text-secondary)]">
                      <span className="block">
                        {formatDate(row.warranty_start)} — {formatDate(row.warranty_end)}
                      </span>
                      <Badge tone={row.warranty_state === 'ACTIVE' ? 'success' : row.warranty_state === 'EXPIRED' ? 'danger' : 'warning'}>
                        {WARRANTY_STATE_LABEL[row.warranty_state] ?? humanize(row.warranty_state)}
                      </Badge>
                    </td>
                    <td className="px-3 py-3">
                      <Badge tone={serialStatusTone(row.status)}>{SERIAL_STATUS_LABEL[row.status] ?? humanize(row.status)}</Badge>
                    </td>
                    <td className="px-3 py-3 text-right">
                      <PermissionGuard permission="inventory:batch:manage">
                        <Button variant="secondary" onClick={() => setEditTarget(row)}>
                          <Pencil className="h-3.5 w-3.5" />
                          Ubah Status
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
              Menampilkan {rows.length} dari {formatNumber(meta?.total_items ?? rows.length)} nomor seri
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
        <SerialNumberDialog
          outlets={optionsQuery.data?.outlets ?? []}
          defaultOutletId={outletId === '' ? activeOutletId ?? '' : outletId}
          onClose={() => setCreateOpen(false)}
        />
      )}
      {editTarget && (
        <SerialNumberDialog
          outlets={optionsQuery.data?.outlets ?? []}
          defaultOutletId={outletId === '' ? activeOutletId ?? '' : outletId}
          target={editTarget}
          onClose={() => setEditTarget(null)}
        />
      )}
    </div>
  )
}

function SerialNumberDialog({
  outlets,
  defaultOutletId,
  target,
  onClose,
}: {
  outlets: InventoryOption[]
  defaultOutletId: number | ''
  target?: SerialNumberRow
  onClose: () => void
}) {
  const queryClient = useQueryClient()
  const editing = Boolean(target)
  const [item, setItem] = useState<SearchItem | null>(null)
  const [serialNumber, setSerialNumber] = useState(target?.serial_number ?? '')
  const [outletId, setOutletId] = useState<number | ''>(target?.outlet_id ?? defaultOutletId)
  const [status, setStatus] = useState(target?.status ?? 'IN_STOCK')
  const [warrantyStart, setWarrantyStart] = useState(target?.warranty_start?.slice(0, 10) ?? '')
  const [warrantyEnd, setWarrantyEnd] = useState(target?.warranty_end?.slice(0, 10) ?? '')
  const [error, setError] = useState<string | null>(null)

  const invalidate = () => {
    void queryClient.invalidateQueries({ queryKey: ['inventory-serial-numbers'] })
    void queryClient.invalidateQueries({ queryKey: ['inventory-audit'] })
  }

  const mutation = useMutation({
    mutationFn: () => {
      if (editing && target) {
        return inventoryApi.updateSerialNumber(target.id, {
          status,
          outlet_id: outletId === '' ? null : Number(outletId),
          warranty_start: warrantyStart ? `${warrantyStart}T00:00:00` : null,
          warranty_end: warrantyEnd ? `${warrantyEnd}T00:00:00` : null,
          batch_id: target.batch_id ?? null,
        })
      }
      if (!item || item.product_id === null) {
        throw new Error('Produk wajib dipilih.')
      }
      return inventoryApi.createSerialNumber({
        product_id: item.product_id,
        serial_number: serialNumber.trim(),
        batch_id: null,
        outlet_id: outletId === '' ? null : Number(outletId),
        warranty_start: warrantyStart ? `${warrantyStart}T00:00:00` : null,
        warranty_end: warrantyEnd ? `${warrantyEnd}T00:00:00` : null,
      })
    },
    onSuccess: () => {
      invalidate()
      onClose()
    },
    onError: (err) => setError(extractErrorMessage(err, 'Gagal menyimpan nomor seri')),
  })

  const validate = (): string | null => {
    if (!editing) {
      if (!item) return 'Produk wajib dipilih.'
      if (!serialNumber.trim()) return 'Nomor seri wajib diisi.'
    }
    if (warrantyStart && warrantyEnd && warrantyEnd < warrantyStart) {
      return 'Tanggal akhir garansi tidak boleh lebih awal dari tanggal mulai.'
    }
    return null
  }

  return (
    <div className="fixed inset-0 z-50 flex items-center justify-center bg-slate-950/60 p-4 backdrop-blur-xs">
      <div className="w-full max-w-2xl rounded-2xl border border-[var(--border-card)] bg-[var(--bg-surface)] p-6 shadow-2xl">
        <div className="mb-4 flex items-start justify-between gap-3 border-b border-[var(--border-card)] pb-4">
          <div>
            <h2 className="text-lg font-bold text-[var(--text-primary)]">
              {editing ? 'Ubah Nomor Seri' : 'Registrasi Nomor Seri'}
            </h2>
            <p className="text-xs text-[var(--text-secondary)]">
              {editing
                ? `${target?.product_name} · ${target?.serial_number}`
                : 'Daftarkan nomor seri perangkat ritel beserta masa berlaku garansinya.'}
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
          {!editing && (
            <>
              <div className="sm:col-span-2">
                <Field label="Produk" required>
                  <DebouncedItemSelect
                    outletId={defaultOutletId}
                    itemType="PRODUCT"
                    value={item}
                    onChange={setItem}
                    ariaLabel="Cari produk nomor seri"
                  />
                </Field>
              </div>
              <Field label="Nomor Seri" required>
                <TextInput value={serialNumber} onChange={(event) => setSerialNumber(event.target.value)} placeholder="Contoh: LED-GLOW-0004" />
              </Field>
            </>
          )}
          {editing && (
            <Field label="Status">
              <SelectInput value={status} onChange={(event) => setStatus(event.target.value)}>
                {Object.entries(SERIAL_STATUS_LABEL).map(([value, label]) => (
                  <option key={value} value={value}>
                    {label}
                  </option>
                ))}
              </SelectInput>
            </Field>
          )}
          <Field label="Cabang">
            <SelectInput value={outletId} onChange={(event) => setOutletId(event.target.value === '' ? '' : Number(event.target.value))}>
              <option value="">Tanpa cabang</option>
              {outlets.map((outlet) => (
                <option key={outlet.id} value={outlet.id}>
                  {outlet.name}
                </option>
              ))}
            </SelectInput>
          </Field>
          <Field label="Mulai Garansi">
            <TextInput type="date" value={warrantyStart} onChange={(event) => setWarrantyStart(event.target.value)} />
          </Field>
          <Field label="Akhir Garansi" hint="Kosongkan bila perangkat tidak bergaransi.">
            <TextInput type="date" value={warrantyEnd} onChange={(event) => setWarrantyEnd(event.target.value)} />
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
            {mutation.isPending ? 'Menyimpan...' : editing ? 'Simpan Perubahan' : 'Registrasi Nomor Seri'}
          </Button>
        </div>
      </div>
    </div>
  )
}
