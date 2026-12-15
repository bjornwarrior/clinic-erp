import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query'
import { ArrowRightLeft, Boxes, Search, ShoppingCart, Sparkles } from 'lucide-react'
import { useEffect, useMemo, useState } from 'react'
import { extractErrorMessage } from '../../api/client'
import { PermissionGuard } from '../../components/PermissionGuard'
import { useAuth } from '../../contexts/auth-context'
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
import { formatDate, formatNumber } from '../catalog/format'
import { humanize, itemRequestStatusLabel, itemRequestStatusTone } from '../inventory/format'
import { inventoryApi } from '../inventory/api'
import { DebouncedItemSelect } from '../inventory/ItemPicker'
import { deviceApi } from '../master/device/api'
import { deviceTypeLabel } from '../master/device/labels'
import type { SearchItem, TriageFilter, TriageLineRow, TriageSummary } from '../inventory/types'
import { MetaItem, MetaList, Modal, Pagination } from '../purchasing/components'
import { todayISO } from '../purchasing/format'
import { ConfirmActionModal } from '../purchasing/components/ConfirmActionModal'
import { PurchasingToastProvider, usePurchasingToast } from '../purchasing/components/ToastNotification'

const PAGE_SIZE = 20

export function ItemRequestTriagePage() {
  return (
    <PurchasingToastProvider>
      <ItemRequestTriageContent />
    </PurchasingToastProvider>
  )
}

function ItemRequestTriageContent() {
  const { activeOutletId } = useAuth()
  const queryClient = useQueryClient()
  const toast = usePurchasingToast()

  const [outletId, setOutletId] = useState<number | ''>('')
  const [dateFrom, setDateFrom] = useState('')
  const [dateTo, setDateTo] = useState('')
  const [searchInput, setSearchInput] = useState('')
  const [search, setSearch] = useState('')
  const [page, setPage] = useState(1)
  const [activeLine, setActiveLine] = useState<TriageLineRow | null>(null)
  const [substituteConfirm, setSubstituteConfirm] = useState<{ line: TriageLineRow; reason: string; payload: FulfillDraft } | null>(null)
  const [selectedIds, setSelectedIds] = useState<string[]>([])
  const [bulkMode, setBulkMode] = useState<'PURCHASE_REQUEST' | 'TRANSFER' | null>(null)

  useEffect(() => {
    const timer = window.setTimeout(() => {
      setSearch(searchInput.trim())
      setPage(1)
    }, 300)
    return () => window.clearTimeout(timer)
  }, [searchInput])

  useEffect(() => {
    setSelectedIds([])
  }, [outletId, dateFrom, dateTo, search, page])

  const optionsQuery = useQuery({ queryKey: ['item-request-options'], queryFn: inventoryApi.itemRequestOptions })
  const options = optionsQuery.data

  const filter: TriageFilter = {
    search,
    outlet_id: outletId !== '' ? outletId : activeOutletId ?? '',
    date_from: dateFrom,
    date_to: dateTo,
    page,
    limit: PAGE_SIZE,
  }

  const query = useQuery({ queryKey: ['item-request-triage', filter], queryFn: () => inventoryApi.listTriageLines(filter) })
  const rows = query.data?.data ?? []
  const summary = query.data?.meta?.summary as unknown as TriageSummary | undefined
  const totalPages = query.data?.meta?.total_pages ?? 1
  const currentPage = Math.min(page, Math.max(1, totalPages))

  const invalidate = () => {
    void queryClient.invalidateQueries({ queryKey: ['item-request-triage'] })
    void queryClient.invalidateQueries({ queryKey: ['item-requests'] })
    void queryClient.invalidateQueries({ queryKey: ['item-request'] })
    void queryClient.invalidateQueries({ queryKey: ['inventory-transfers'] })
    void queryClient.invalidateQueries({ queryKey: ['purchasing-requests'] })
  }

  const fulfillMutation = useMutation({
    mutationFn: ({ line, draft }: { line: TriageLineRow; draft: FulfillDraft }) =>
      inventoryApi.fulfillItemRequest(line.item_request_id, {
        notes: draft.notes.trim() || null,
        allocations: [
          {
            item_request_item_id: line.id,
            channel: draft.channel,
            quantity: Number(draft.quantity),
            source_outlet_id: draft.channel === 'STOCK_TRANSFER' ? (draft.sourceOutletId === '' ? null : Number(draft.sourceOutletId)) : null,
            target_stock_transfer_id: null,
            target_purchase_request_id: null,
            fulfilled_item_type: draft.fulfilledItem?.item_type ?? line.item_type,
            fulfilled_product_id: draft.fulfilledItem?.product_id ?? line.product_id,
            fulfilled_ingredient_id: draft.fulfilledItem?.ingredient_id ?? line.ingredient_id,
            unit_id: draft.fulfilledItem?.unit_id ?? line.unit_id,
            substitution_reason: draft.substitutionReason.trim() || null,
          },
        ],
      }),
    onSuccess: () => {
      toast.success('Alokasi pemenuhan berhasil diproses.')
      setActiveLine(null)
      setSubstituteConfirm(null)
      invalidate()
    },
    onError: (err) => toast.error(extractErrorMessage(err, 'Gagal memproses pemenuhan')),
  })

  const resetFilter = () => {
    setOutletId('')
    setDateFrom('')
    setDateTo('')
    setSearchInput('')
    setSearch('')
    setPage(1)
    setSelectedIds([])
  }

  const pageIds = rows.map((row) => row.id)
  const allSelected = pageIds.length > 0 && pageIds.every((id) => selectedIds.includes(id))
  const toggleRow = (id: string) => {
    setSelectedIds((current) => (current.includes(id) ? current.filter((value) => value !== id) : [...current, id]))
  }
  const toggleAll = () => {
    setSelectedIds((current) => {
      if (pageIds.every((id) => current.includes(id))) {
        return current.filter((id) => !pageIds.includes(id))
      }
      const merged = new Set(current)
      pageIds.forEach((id) => merged.add(id))
      return Array.from(merged)
    })
  }

  const bulkMutation = useMutation({
    mutationFn: ({ mode, destinationId, sourceId, notes }: { mode: 'PURCHASE_REQUEST' | 'TRANSFER'; destinationId: number | null; sourceId: number | null; notes: string | null }) => {
      if (mode === 'TRANSFER') {
        return inventoryApi.bulkTriageTransfer({ line_ids: selectedIds, source_outlet_id: sourceId, notes })
      }
      const selectedRows = rows.filter((row) => selectedIds.includes(row.id))
      const destination = options?.outlets.find((outlet) => outlet.id === destinationId) ?? null
      const urgencyRank: Record<string, number> = { NORMAL: 0, URGENT: 1, EMERGENCY: 2 }
      const urgency = selectedRows.reduce(
        (best, row) => ((urgencyRank[row.urgency] ?? 0) > (urgencyRank[best] ?? 0) ? row.urgency : best),
        'NORMAL',
      )
      const neededDates = selectedRows
        .map((row) => row.needed_by_date)
        .filter((value): value is string => Boolean(value))
        .sort()
      const today = todayISO()
      const expectedDeliveryDate = neededDates.length > 0 && neededDates[0] >= today ? neededDates[0] : today
      return inventoryApi.bulkTriagePurchaseRequest({
        line_ids: selectedIds,
        destination_outlet_id: destinationId,
        buyer_company_id: destination?.company_id ?? null,
        requesting_department_id: selectedRows[0]?.requesting_department_id ?? null,
        urgency,
        expected_delivery_date: expectedDeliveryDate,
        notes,
        items: selectedRows.map((row) => ({
          item_request_item_id: row.id,
          quantity: row.quantity_remaining,
        })),
      })
    },
    onSuccess: (result, variables) => {
      if (variables.mode === 'PURCHASE_REQUEST') {
        toast.success(`Permintaan pembelian ${result.purchase_request_number ?? ''} berhasil dibuat dari ${result.line_count} baris.`)
      } else {
        toast.success(`${result.transfer_numbers.length} transfer barang berhasil dibuat dari ${result.line_count} baris.`)
      }
      setBulkMode(null)
      setSelectedIds([])
      invalidate()
    },
    onError: (err) => toast.error(extractErrorMessage(err, 'Gagal memproses triage massal')),
  })

  return (
    <div className="space-y-6">
      <PageHeader
        eyebrow="Persediaan"
        title="Triage Permintaan Barang"
        description="Periksa ketersediaan nyata (Real ATP) gudang pusat, lalu pisahkan pemenuhan melalui transfer stok antar-cabang atau permintaan pembelian ke pemasok."
        actions={<Badge tone="info"><Sparkles className="mr-1 inline h-3 w-3" />Prioritas FIFO</Badge>}
      />

      <div className="grid gap-3 sm:grid-cols-2 xl:grid-cols-4">
        <StatCard label="Baris Menunggu" value={formatNumber(summary?.pending_lines ?? 0)} subtext="Belum dialokasikan" tone="warning" />
        <StatCard label="Total Diminta" value={formatNumber(summary?.requested_quantity ?? 0)} subtext="Seluruh unit" tone="info" />
        <StatCard label="Tersedia di Pusat" value={formatNumber(summary?.available_quantity ?? 0)} subtext="Real ATP gudang pusat" tone="success" />
        <StatCard label="Kekurangan" value={formatNumber(summary?.shortage_quantity ?? 0)} subtext="Perlu pembelian" tone="danger" />
      </div>

      <div className="rounded-2xl border border-[var(--border-card)] bg-[var(--bg-surface)] p-4">
        <div className="grid gap-3 md:grid-cols-2 lg:grid-cols-12 lg:items-end">
          <div className="lg:col-span-3">
            <Field label="Cabang Peminta">
              <SelectInput
                value={outletId}
                aria-label="Filter cabang peminta triage"
                onChange={(event) => { setOutletId(event.target.value === '' ? '' : Number(event.target.value)); setPage(1) }}
              >
                <option value="">Cabang aktif</option>
                {(options?.outlets ?? []).map((outlet) => (
                  <option key={outlet.id} value={outlet.id}>{outlet.name}</option>
                ))}
              </SelectInput>
            </Field>
          </div>
          <div className="lg:col-span-2">
            <Field label="Dari Tanggal">
              <TextInput type="date" value={dateFrom} aria-label="Dari tanggal triage" onChange={(event) => { setDateFrom(event.target.value); setPage(1) }} />
            </Field>
          </div>
          <div className="lg:col-span-2">
            <Field label="Sampai Tanggal">
              <TextInput type="date" value={dateTo} aria-label="Sampai tanggal triage" onChange={(event) => { setDateTo(event.target.value); setPage(1) }} />
            </Field>
          </div>
          <div className="lg:col-span-5">
            <Field label="Cari">
              <div className="relative">
                <Search className="pointer-events-none absolute left-3.5 top-1/2 h-4 w-4 -translate-y-1/2 text-[var(--text-secondary)]" />
                <TextInput
                  value={searchInput}
                  onChange={(event) => setSearchInput(event.target.value)}
                  placeholder="Nomor permintaan / item..."
                  className="pl-10"
                  aria-label="Cari triage permintaan"
                />
              </div>
            </Field>
          </div>
          <div className="flex justify-end md:col-span-2 lg:col-span-12">
            <Button variant="ghost" onClick={resetFilter}>Reset Filter</Button>
          </div>
        </div>
      </div>

      {selectedIds.length > 0 && (
        <div className="flex flex-col gap-3 rounded-2xl border border-emerald-200 bg-emerald-50/80 p-4 text-sm dark:border-emerald-500/30 dark:bg-emerald-500/10 sm:flex-row sm:items-center sm:justify-between">
          <div className="flex items-center gap-2 text-emerald-800 dark:text-emerald-200">
            <Badge tone="success">{selectedIds.length} baris dipilih</Badge>
            <span className="text-xs">Pilih tindakan massal untuk baris triage ini.</span>
          </div>
          <div className="flex flex-wrap gap-2">
            <Button variant="secondary" onClick={() => setSelectedIds([])}>Kosongkan Pilihan</Button>
            <Button
              variant="secondary"
              onClick={() => setBulkMode('TRANSFER')}
              disabled={bulkMutation.isPending}
            >
              <ArrowRightLeft className="h-3.5 w-3.5" />
              Buat Transfer Barang
            </Button>
            <Button
              variant="primary"
              onClick={() => setBulkMode('PURCHASE_REQUEST')}
              disabled={bulkMutation.isPending}
            >
              <ShoppingCart className="h-3.5 w-3.5" />
              Buat Permintaan Pembelian
            </Button>
          </div>
        </div>
      )}

      {query.isError && <Alert tone="error">{extractErrorMessage(query.error, 'Gagal memuat triage')}</Alert>}

      {query.isLoading ? (
        <LoadingBlock label="Memuat triage permintaan..." />
      ) : rows.length === 0 ? (
        <EmptyState icon={Boxes} title="Tidak ada baris menunggu" description="Seluruh permintaan yang disetujui sudah dialokasikan atau belum ada permintaan baru." />
      ) : (
        <div className="overflow-hidden rounded-2xl border border-[var(--border-card)] bg-[var(--bg-surface)] shadow-xs">
          <div className="overflow-x-auto">
            <table className="w-full min-w-[1080px] border-collapse text-left text-sm">
              <thead>
                <tr className="border-b border-[var(--border-card)] bg-[var(--bg-muted)]/60 text-[10px] font-bold uppercase tracking-wider text-[var(--text-secondary)]">
                  <th className="w-10 px-3 py-3">
                    <input
                      type="checkbox"
                      aria-label="Pilih semua baris triage di halaman ini"
                      checked={allSelected}
                      onChange={toggleAll}
                      className="h-4 w-4 cursor-pointer rounded border-slate-300"
                    />
                  </th>
                  <th className="px-3 py-3">Permintaan</th>
                  <th className="px-3 py-3">Item</th>
                  <th className="px-3 py-3">Cabang Peminta</th>
                  <th className="px-3 py-3">Urgensi</th>
                  <th className="px-3 py-3 text-right">Diminta</th>
                  <th className="px-3 py-3 text-right">Sisa</th>
                  <th className="px-3 py-3 text-right">Real ATP Pusat</th>
                  <th className="px-3 py-3">Status</th>
                  <th className="px-3 py-3 text-right">Aksi</th>
                </tr>
              </thead>
              <tbody>
                {rows.map((row) => {
                  const shortage = Math.max(0, row.quantity_remaining - row.real_atp)
                  return (
                    <tr key={row.id} className="border-b border-[var(--border-card)] last:border-b-0 hover:bg-[var(--bg-muted)]/30">
                      <td className="px-3 py-3">
                        <input
                          type="checkbox"
                          aria-label={`Pilih baris ${row.item_name} dari ${row.item_request_number}`}
                          checked={selectedIds.includes(row.id)}
                          onChange={() => toggleRow(row.id)}
                          className="h-4 w-4 cursor-pointer rounded border-slate-300"
                        />
                      </td>
                      <td className="px-3 py-3">
                        <p className="font-mono text-xs font-semibold text-[var(--text-primary)]">{row.item_request_number}</p>
                        <p className="mt-0.5 text-[10px] text-[var(--text-secondary)]">Perlu tiba {formatDate(row.needed_by_date)}</p>
                      </td>
                      <td className="px-3 py-3 text-xs">
                        <span className="font-semibold text-[var(--text-primary)]">{row.item_name}</span>
                        <span className="mt-0.5 block font-mono text-[10px] text-[var(--text-secondary)]">{row.item_code}</span>
                        {row.item_type === 'DEVICE' && (
                          <span className="mt-0.5 block text-[10px] text-[var(--text-secondary)]">
                            {[deviceTypeLabel(row.device_type), row.device_brand, row.device_model].filter(Boolean).join(' · ')}
                          </span>
                        )}
                      </td>
                      <td className="px-3 py-3 text-xs text-[var(--text-secondary)]">
                        {row.requesting_outlet_name}
                        <span className="mt-0.5 block text-[10px]">{row.department_name}</span>
                      </td>
                      <td className="px-3 py-3">
                        <Badge tone={row.urgency === 'EMERGENCY' ? 'danger' : row.urgency === 'URGENT' ? 'warning' : 'neutral'}>
                          {humanize(row.urgency)}
                        </Badge>
                      </td>
                      <td className="px-3 py-3 text-right text-xs">{formatNumber(row.quantity_requested)} {row.unit_code}</td>
                      <td className="px-3 py-3 text-right text-xs font-semibold">{formatNumber(row.quantity_remaining)}</td>
                      <td className="px-3 py-3 text-right text-xs">
                        <span className={row.real_atp > 0 ? 'font-semibold text-emerald-600 dark:text-emerald-400' : 'text-[var(--text-secondary)]'}>
                          {formatNumber(row.real_atp)}
                        </span>
                        {shortage > 0 && <span className="mt-0.5 block text-[10px] text-rose-500">Kurang {formatNumber(shortage)}</span>}
                      </td>
                      <td className="px-3 py-3"><Badge tone={itemRequestStatusTone(row.status)}>{itemRequestStatusLabel(row.status)}</Badge></td>
                      <td className="px-3 py-3 text-right">
                        <PermissionGuard permission="inventory:item_request:triage">
                          <Button variant="primary" onClick={() => setActiveLine(row)}>
                            <ArrowRightLeft className="h-3.5 w-3.5" />
                            Proses
                          </Button>
                        </PermissionGuard>
                      </td>
                    </tr>
                  )
                })}
              </tbody>
            </table>
          </div>
          <Pagination page={currentPage} totalPages={totalPages} totalItems={query.data?.meta?.total_items ?? rows.length} onChange={setPage} />
        </div>
      )}

      {activeLine && options && (
        <FulfillModal
          line={activeLine}
          options={options}
          onClose={() => setActiveLine(null)}
          onSubmit={(line, draft) => {
            const substituted =
              line.item_type !== 'DEVICE' &&
              draft.fulfilledItem &&
              ((line.item_type === 'PRODUCT' && draft.fulfilledItem.product_id !== line.product_id) ||
                (line.item_type === 'INGREDIENT' && draft.fulfilledItem.ingredient_id !== line.ingredient_id))
            if (substituted) {
              setSubstituteConfirm({ line, reason: draft.substitutionReason, payload: draft })
              return
            }
            fulfillMutation.mutate({ line, draft })
          }}
          busy={fulfillMutation.isPending}
        />
      )}

      {substituteConfirm && (
        <ConfirmActionModal
          title="Konfirmasi Substitusi Item"
          description={`Item ${substituteConfirm.line.item_name} akan dipenuhi dengan item pengganti. Substitusi wajib disertai alasan yang dapat diaudit.`}
          confirmLabel="Konfirmasi Substitusi"
          tone="warning"
          withReason
          reasonRequired
          reasonLabel="Alasan Substitusi"
          reasonPlaceholder="Contoh: merek setara, stok item asli kosong..."
          loading={fulfillMutation.isPending}
          onCancel={() => setSubstituteConfirm(null)}
          onConfirm={(reason) => {
            const draft = { ...substituteConfirm.payload, substitutionReason: reason }
            fulfillMutation.mutate({ line: substituteConfirm.line, draft })
          }}
        />
      )}

      {bulkMode && options && (
        <BulkTriageModal
          mode={bulkMode}
          options={options}
          selectedCount={selectedIds.length}
          busy={bulkMutation.isPending}
          onClose={() => setBulkMode(null)}
          onSubmit={(destinationId, sourceId, notes) =>
            bulkMutation.mutate({ mode: bulkMode, destinationId, sourceId, notes })
          }
        />
      )}
    </div>
  )
}

function BulkTriageModal({
  mode,
  options,
  selectedCount,
  busy,
  onClose,
  onSubmit,
}: {
  mode: 'PURCHASE_REQUEST' | 'TRANSFER'
  options: NonNullable<Awaited<ReturnType<typeof inventoryApi.itemRequestOptions>>>
  selectedCount: number
  busy: boolean
  onClose: () => void
  onSubmit: (destinationId: number | null, sourceId: number | null, notes: string | null) => void
}) {
  const central = options.central_warehouse ?? options.outlets.find((outlet) => outlet.is_central_warehouse) ?? null
  const [destinationId, setDestinationId] = useState<number | ''>(central?.id ?? '')
  const [sourceId, setSourceId] = useState<number | ''>('')
  const [notes, setNotes] = useState('')

  const centralOutlets = options.outlets.filter((outlet) => outlet.is_central_warehouse)
  const otherOutlets = options.outlets.filter((outlet) => !outlet.is_central_warehouse)

  return (
    <Modal
      title={mode === 'PURCHASE_REQUEST' ? 'Buat Permintaan Pembelian Gabungan' : 'Buat Transfer Barang Massal'}
      description={`${selectedCount} baris triage terpilih akan diproses sekaligus.`}
      onClose={onClose}
      width="max-w-xl"
      footer={
        <div className="flex justify-end gap-2">
          <Button variant="secondary" onClick={onClose}>Batal</Button>
          <Button variant="primary" disabled={busy} onClick={() => onSubmit(
            mode === 'PURCHASE_REQUEST' ? (destinationId === '' ? null : Number(destinationId)) : null,
            mode === 'TRANSFER' ? (sourceId === '' ? null : Number(sourceId)) : null,
            notes.trim() || null,
          )}>
            {mode === 'PURCHASE_REQUEST' ? 'Buat Permintaan Pembelian' : 'Buat Transfer Barang'}
          </Button>
        </div>
      }
    >
      <div className="space-y-4">
        {mode === 'PURCHASE_REQUEST' ? (
          <Field label="Cabang Tujuan Permintaan Pembelian" required>
            <SelectInput value={destinationId} onChange={(event) => setDestinationId(event.target.value === '' ? '' : Number(event.target.value))}>
              <option value="">Pilih cabang tujuan</option>
              {centralOutlets.length > 0 && (
                <optgroup label="Gudang Pusat">
                  {centralOutlets.map((outlet) => (
                    <option key={outlet.id} value={outlet.id}>{outlet.name}</option>
                  ))}
                </optgroup>
              )}
              <optgroup label="Cabang Lain">
                {otherOutlets.map((outlet) => (
                  <option key={outlet.id} value={outlet.id}>{outlet.name}</option>
                ))}
              </optgroup>
            </SelectInput>
          </Field>
        ) : (
          <Field label="Cabang Sumber Acuan">
            <SelectInput value={sourceId} onChange={(event) => setSourceId(event.target.value === '' ? '' : Number(event.target.value))}>
              <option value="">Otomatis per cabang peminta</option>
              {centralOutlets.length > 0 && (
                <optgroup label="Gudang Pusat">
                  {centralOutlets.map((outlet) => (
                    <option key={outlet.id} value={outlet.id}>{outlet.name}</option>
                  ))}
                </optgroup>
              )}
              <optgroup label="Cabang Lain">
                {otherOutlets.map((outlet) => (
                  <option key={outlet.id} value={outlet.id}>{outlet.name}</option>
                ))}
              </optgroup>
            </SelectInput>
          </Field>
        )}
        <Field label="Catatan">
          <TextArea rows={2} value={notes} onChange={(event) => setNotes(event.target.value)} placeholder="Opsional" />
        </Field>
        <p className="text-[11px] text-[var(--text-secondary)]">
          {mode === 'PURCHASE_REQUEST'
            ? 'Satu permintaan pembelian gabungan akan dibuat dan setiap baris ditautkan ke dokumen sumbernya.'
            : 'Sistem mengelompokkan baris per cabang peminta sehingga terbentuk satu transfer untuk setiap cabang.'}
        </p>
      </div>
    </Modal>
  )
}

export interface FulfillDraft {
  channel: 'STOCK_TRANSFER' | 'PURCHASE_REQUEST'
  quantity: string
  sourceOutletId: number | ''
  fulfilledItem: SearchItem | null
  substitutionReason: string
  notes: string
}

function FulfillModal({
  line,
  options,
  onClose,
  onSubmit,
  busy,
}: {
  line: TriageLineRow
  options: NonNullable<Awaited<ReturnType<typeof inventoryApi.itemRequestOptions>>>
  onClose: () => void
  onSubmit: (line: TriageLineRow, draft: FulfillDraft) => void
  busy: boolean
}) {
  const central = options.central_warehouse ?? options.outlets.find((outlet) => outlet.is_central_warehouse) ?? null
  const centralOutlets = options.outlets.filter((outlet) => outlet.is_central_warehouse)
  const otherOutlets = options.outlets.filter((outlet) => !outlet.is_central_warehouse)
  const [draft, setDraft] = useState<FulfillDraft>({
    channel: 'STOCK_TRANSFER',
    quantity: String(Math.min(line.quantity_remaining, Math.max(0, line.real_atp)) || line.quantity_remaining),
    sourceOutletId: line.default_source_outlet_id ?? central?.id ?? '',
    fulfilledItem: null,
    substitutionReason: '',
    notes: '',
  })

  const sourceOutletId = draft.channel === 'STOCK_TRANSFER' ? draft.sourceOutletId : central?.id ?? ''
  const isDevice = line.item_type === 'DEVICE'
  const substituted = useMemo(() => {
    if (isDevice || !draft.fulfilledItem) return false
    if (line.item_type === 'PRODUCT') return draft.fulfilledItem.product_id !== line.product_id
    return draft.fulfilledItem.ingredient_id !== line.ingredient_id
  }, [draft.fulfilledItem, line, isDevice])

  const deviceAvailability = useQuery({
    queryKey: ['triage-device-availability', sourceOutletId],
    queryFn: () =>
      deviceApi.list({
        outlet_id: sourceOutletId === '' ? '' : Number(sourceOutletId),
        operational_status: 'AVAILABLE',
        limit: 100,
      }),
    enabled: isDevice && sourceOutletId !== '',
  })
  const availableDevices = deviceAvailability.data?.data ?? []

  return (
    <Modal
      title="Proses Pemenuhan"
      description={`${line.item_request_number} · ${line.requesting_outlet_name}`}
      onClose={onClose}
      width="max-w-3xl"
      footer={
        <div className="flex justify-end gap-2">
          <Button variant="secondary" onClick={onClose}>Batal</Button>
          <Button
            variant="primary"
            disabled={busy || Number(draft.quantity) <= 0 || (substituted && draft.substitutionReason.trim() === '')}
            onClick={() => onSubmit(line, draft)}
          >
            Proses Pemenuhan
          </Button>
        </div>
      }
    >
      <div className="space-y-4">
        <MetaList>
          <MetaItem label="Item Diminta" value={`${line.item_name} (${line.item_code})`} />
          <MetaItem label="Diminta" value={`${formatNumber(line.quantity_remaining)} ${line.unit_code}`} />
          <MetaItem label="Real ATP Pusat" value={formatNumber(line.real_atp)} />
          <MetaItem label="Status" value={itemRequestStatusLabel(line.status)} />
        </MetaList>

        <div className="grid gap-3 sm:grid-cols-2">
          <Field label="Saluran Pemenuhan" required>
            <SelectInput
              value={draft.channel}
              onChange={(event) => setDraft((current) => ({ ...current, channel: event.target.value as FulfillDraft['channel'] }))}
            >
              <option value="STOCK_TRANSFER">Transfer Stok Antar-Cabang</option>
              <option value="PURCHASE_REQUEST">Permintaan Pembelian</option>
            </SelectInput>
          </Field>
          <Field label="Kuantitas Dialokasikan" required>
            <TextInput
              type="number"
              min={0}
              value={draft.quantity}
              onChange={(event) => setDraft((current) => ({ ...current, quantity: event.target.value }))}
            />
          </Field>
          {draft.channel === 'STOCK_TRANSFER' && (
            <Field label="Sumber Stok">
              <SelectInput
                value={draft.sourceOutletId}
                onChange={(event) => setDraft((current) => ({ ...current, sourceOutletId: event.target.value === '' ? '' : Number(event.target.value) }))}
              >
                <option value="">Pilih gudang sumber</option>
                {centralOutlets.length > 0 && (
                  <optgroup label="Gudang Pusat">
                    {centralOutlets.map((outlet) => (
                      <option key={outlet.id} value={outlet.id}>{outlet.name} (Gudang Pusat)</option>
                    ))}
                  </optgroup>
                )}
                <optgroup label="Cabang Lain">
                  {otherOutlets.map((outlet) => (
                    <option key={outlet.id} value={outlet.id}>{outlet.name}</option>
                  ))}
                </optgroup>
              </SelectInput>
            </Field>
          )}
          {isDevice ? (
            <Field label="Spesifikasi Perangkat">
              <div className="rounded-xl border border-[var(--border-card)] bg-[var(--bg-app-alt)] px-3.5 py-2.5 text-xs text-[var(--text-primary)]">
                <span className="font-semibold">{line.item_name}</span>
                <span className="mt-0.5 block text-[10px] text-[var(--text-secondary)]">
                  {[deviceTypeLabel(line.device_type), line.device_brand, line.device_model].filter(Boolean).join(' · ') || 'Perangkat'}
                </span>
                <span className="mt-1 block text-[10px] text-[var(--text-secondary)]">
                  Sistem memilih unit fisik berstatus Tersedia dari cabang sumber secara otomatis.
                </span>
              </div>
            </Field>
          ) : (
            <Field label="Item Pengganti (Opsional)">
              <DebouncedItemSelect
                outletId={sourceOutletId}
                value={draft.fulfilledItem}
                onChange={(item) => setDraft((current) => ({ ...current, fulfilledItem: item }))}
                ariaLabel="Pilih item pengganti"
                placeholder="Biarkan kosong bila sesuai permintaan"
              />
            </Field>
          )}
        </div>

        {isDevice && draft.channel === 'STOCK_TRANSFER' && (
          <div className="rounded-xl border border-[var(--border-card)] bg-[var(--bg-app-alt)]/40 p-3">
            <div className="mb-2 flex items-center justify-between text-[11px] font-semibold uppercase tracking-wide text-[var(--text-secondary)]">
              <span>Unit Tersedia di Cabang Sumber</span>
              <Badge tone={availableDevices.length > 0 ? 'success' : 'danger'}>{availableDevices.length} unit</Badge>
            </div>
            {deviceAvailability.isLoading ? (
              <p className="text-xs text-[var(--text-secondary)]">Memuat unit perangkat...</p>
            ) : availableDevices.length === 0 ? (
              <p className="text-xs text-[var(--text-secondary)]">
                Tidak ada unit tersedia. Gunakan saluran Permintaan Pembelian untuk pengadaan perangkat baru.
              </p>
            ) : (
              <ul className="grid gap-1.5 sm:grid-cols-2">
                {availableDevices.map((device) => (
                  <li key={device.id} className="rounded-lg border border-[var(--border-card)] bg-[var(--bg-surface)] px-2.5 py-1.5 text-[11px]">
                    <span className="block font-semibold text-[var(--text-primary)]">{device.device_name}</span>
                    <span className="font-mono text-[10px] text-[var(--text-secondary)]">
                      {[device.device_code, device.serial_number].filter(Boolean).join(' · ')}
                    </span>
                  </li>
                ))}
              </ul>
            )}
          </div>
        )}

        {substituted && (
          <Field label="Alasan Substitusi" required>
            <TextInput
              value={draft.substitutionReason}
              onChange={(event) => setDraft((current) => ({ ...current, substitutionReason: event.target.value }))}
              placeholder="Contoh: merek setara dengan komposisi sama"
            />
          </Field>
        )}

        <Field label="Catatan Pemenuhan">
          <TextArea
            rows={2}
            value={draft.notes}
            onChange={(event) => setDraft((current) => ({ ...current, notes: event.target.value }))}
            placeholder="Opsional"
          />
        </Field>

        <div className="flex flex-wrap gap-2 text-[11px] text-[var(--text-secondary)]">
          <Badge tone={draft.channel === 'STOCK_TRANSFER' ? 'info' : 'warning'}>
            {draft.channel === 'STOCK_TRANSFER' ? <ArrowRightLeft className="mr-1 inline h-3 w-3" /> : <ShoppingCart className="mr-1 inline h-3 w-3" />}
            {draft.channel === 'STOCK_TRANSFER' ? 'Membuat draf transfer otomatis' : 'Membuat permintaan pembelian otomatis'}
          </Badge>
          {line.real_atp < line.quantity_remaining && <Badge tone="danger">Sebagian kekurangan perlu pembelian</Badge>}
        </div>
      </div>
    </Modal>
  )
}
