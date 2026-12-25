import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query'
import { ArrowRightLeft, Boxes, Search, ShoppingCart, Sparkles } from 'lucide-react'
import { useEffect, useMemo, useState } from 'react'
import { Link } from 'react-router-dom'
import { extractErrorMessage } from '../../api/client'
import { PermissionGuard } from '../../components/PermissionGuard'
import { DebouncedOutletSelect } from '../../components/ui/DebouncedMasterSelect'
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
import { deviceTypeLabel } from '../master/device/labels'
import type { SearchItem, TriageFilter, TriageLineRow, TriageSummary } from '../inventory/types'
import { MetaItem, MetaList, Modal, Pagination } from '../purchasing/components'
import { todayISO } from '../purchasing/format'
import { ConfirmActionModal } from '../purchasing/components/ConfirmActionModal'
import { PurchasingToastProvider, usePurchasingToast } from '../purchasing/components/ToastNotification'

const PAGE_SIZE = 20

const TRIAGE_STAGE_LABELS: Record<string, string> = {
  MENUNGGU_PR: 'Menunggu PR',
  PR_DIAJUKAN: 'PR Diajukan',
  PO_AKTIF: 'PO Aktif',
  GRN_SEBAGIAN: 'GRN Sebagian',
  FAKTUR_TERCATAT: 'Faktur Tercatat',
  DEFISIT_TRANSIT: 'Defisit Transit',
  SELESAI: 'Selesai',
}

const TRIAGE_STAGE_TONES: Record<string, 'neutral' | 'info' | 'warning' | 'success' | 'danger'> = {
  MENUNGGU_PR: 'warning',
  PR_DIAJUKAN: 'info',
  PO_AKTIF: 'info',
  GRN_SEBAGIAN: 'warning',
  FAKTUR_TERCATAT: 'success',
  DEFISIT_TRANSIT: 'danger',
  SELESAI: 'success',
}

function triageStageLabel(stage?: string) {
  return TRIAGE_STAGE_LABELS[stage ?? ''] ?? 'Menunggu PR'
}

function triageStageTone(stage?: string) {
  return TRIAGE_STAGE_TONES[stage ?? ''] ?? 'neutral'
}

type TriageDocumentLink = { key: string; number: string; to: string }

function triageDocumentLinks(row: TriageLineRow): TriageDocumentLink[] {
  const links: TriageDocumentLink[] = []
  const push = (kind: string, numbers: string[] | undefined, basePath: string) => {
    for (const number of numbers ?? []) {
      if (!number) continue
      links.push({ key: `${kind}-${number}`, number, to: `${basePath}?search=${encodeURIComponent(number)}` })
    }
  }
  push('TRF', row.transfer_numbers, '/inventory/transfers')
  push('PR', row.purchase_request_numbers, '/purchasing/requests')
  push('PO', row.purchase_order_numbers, '/purchasing/orders')
  push('GRN', row.goods_receipt_numbers, '/purchasing/receipts')
  push('BILL', row.vendor_bill_numbers, '/purchasing/bills')
  return links
}

function rowTransferQty(row: TriageLineRow) {
  return row.quantity_transferred ?? 0
}

function rowPurchaseQty(row: TriageLineRow) {
  return row.quantity_purchased ?? 0
}

function rowProcessedQty(row: TriageLineRow) {
  return row.quantity_processed ?? rowTransferQty(row) + rowPurchaseQty(row)
}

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
            fulfilled_device_ids: line.item_type === 'DEVICE' ? draft.deviceIds : undefined,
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

  const allocatableRows = rows.filter((row) => row.quantity_remaining > 0)
  const pageIds = allocatableRows.map((row) => row.id)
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
    mutationFn: ({ mode, destinationId, sourceId, notes, devicePicks }: { mode: 'PURCHASE_REQUEST' | 'TRANSFER'; destinationId: number | null; sourceId: number | null; notes: string | null; devicePicks?: Record<string, number[]> }) => {
      if (mode === 'TRANSFER') {
        const deviceIds = selectedIds.flatMap((lineId) => devicePicks?.[lineId] ?? [])
        return inventoryApi.bulkTriageTransfer({ line_ids: selectedIds, source_outlet_id: sourceId, notes, device_ids: deviceIds })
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
              <DebouncedOutletSelect
                valueId={outletId}
                onChange={(outlet) => { setOutletId(outlet?.id ?? ''); setPage(1) }}
                placeholder="Semua Cabang"
                ariaLabel="Filter cabang peminta triage"
                testId="triage-filter-outlet"
              />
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
              disabled={bulkMutation.isPending || selectedIds.length === 0}
            >
              <ArrowRightLeft className="h-3.5 w-3.5" />
              Buat Transfer Barang
            </Button>
            <Button
              variant="primary"
              onClick={() => setBulkMode('PURCHASE_REQUEST')}
              disabled={bulkMutation.isPending || selectedIds.length === 0}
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
          <div className="overflow-hidden">
            <table className="w-full table-auto border-collapse text-left text-xs">
              <thead>
                <tr className="border-b border-[var(--border-card)] bg-[var(--bg-muted)]/60 text-[10px] font-bold uppercase tracking-wider text-[var(--text-secondary)]">
                  <th className="w-9 px-2 py-3">
                    <input
                      type="checkbox"
                      aria-label="Pilih semua baris triage di halaman ini"
                      checked={allSelected}
                      disabled={pageIds.length === 0}
                      onChange={toggleAll}
                      className="h-4 w-4 cursor-pointer rounded border-slate-300"
                    />
                  </th>
                  <th className="px-2 py-3">Permintaan</th>
                  <th className="px-2 py-3">Item</th>
                  <th className="px-2 py-3">Cabang Peminta</th>
                  <th className="px-2 py-3">Urgensi</th>
                  <th className="px-2 py-3 text-right">Kebutuhan &amp; Alokasi</th>
                  <th className="px-2 py-3 text-right">Penerimaan</th>
                  <th className="px-2 py-3 text-right">Sisa Kebutuhan Riil</th>
                  <th className="px-2 py-3 text-right">Real ATP Pusat</th>
                  <th className="px-2 py-3">Status</th>
                  <th className="px-2 py-3 text-right">Aksi</th>
                </tr>
              </thead>
              <tbody>
                {rows.map((row) => {
                  const canAllocate = row.quantity_remaining > 0
                  const shortage = Math.max(0, row.quantity_remaining - row.real_atp)
                  const processed = rowProcessedQty(row)
                  const transferred = rowTransferQty(row)
                  const purchased = rowPurchaseQty(row)
                  const good = row.quantity_good ?? row.quantity_delivered ?? 0
                  const damaged = row.quantity_damaged ?? 0
                  const deficit = row.quantity_deficit ?? 0
                  const unprocessed = row.belum_diproses ?? Math.max(0, row.quantity_requested - processed)
                  const remainingReal = row.sisa_kebutuhan ?? Math.max(0, row.quantity_requested - good)
                  const docLinks = triageDocumentLinks(row)
                  return (
                    <tr key={row.id} className="border-b border-[var(--border-card)] align-top last:border-b-0 hover:bg-[var(--bg-muted)]/30">
                      <td className="px-2 py-3">
                        <input
                          type="checkbox"
                          aria-label={`Pilih baris ${row.item_name} dari ${row.item_request_number}`}
                          checked={selectedIds.includes(row.id)}
                          disabled={!canAllocate}
                          onChange={() => toggleRow(row.id)}
                          className="h-4 w-4 cursor-pointer rounded border-slate-300 disabled:cursor-not-allowed disabled:opacity-40"
                        />
                      </td>
                      <td className="px-2 py-3">
                        <p className="font-mono text-[11px] font-semibold text-[var(--text-primary)]">{row.item_request_number}</p>
                        <p className="mt-0.5 text-[10px] text-[var(--text-secondary)]">Perlu tiba {formatDate(row.needed_by_date)}</p>
                        <div className="mt-1.5 flex flex-wrap items-center gap-1">
                          <Badge tone={triageStageTone(row.procurement_stage)}>{triageStageLabel(row.procurement_stage)}</Badge>
                        </div>
                        {docLinks.length > 0 && (
                          <div className="mt-1.5 flex flex-wrap gap-x-2 gap-y-1">
                            {docLinks.map((link) => (
                              <Link
                                key={link.key}
                                to={link.to}
                                className="font-mono text-[10px] font-semibold text-sky-700 underline decoration-sky-300 underline-offset-2 hover:text-sky-900 dark:text-sky-300 dark:hover:text-sky-100"
                              >
                                {link.number}
                              </Link>
                            ))}
                          </div>
                        )}
                      </td>
                      <td className="px-2 py-3">
                        <span className="font-semibold text-[var(--text-primary)]">{row.item_name}</span>
                        <span className="mt-0.5 block font-mono text-[10px] text-[var(--text-secondary)]">{row.item_code}</span>
                        {row.item_type === 'DEVICE' && (
                          <span className="mt-0.5 block text-[10px] text-[var(--text-secondary)]">
                            {[deviceTypeLabel(row.device_type), row.device_brand, row.device_model].filter(Boolean).join(' · ')}
                          </span>
                        )}
                      </td>
                      <td className="px-2 py-3 text-[11px] text-[var(--text-secondary)]">
                        {row.requesting_outlet_name}
                        <span className="mt-0.5 block text-[10px]">{row.department_name}</span>
                      </td>
                      <td className="px-2 py-3">
                        <Badge tone={row.urgency === 'EMERGENCY' ? 'danger' : row.urgency === 'URGENT' ? 'warning' : 'neutral'}>
                          {humanize(row.urgency)}
                        </Badge>
                      </td>
                      <td className="px-2 py-3 text-right text-[11px]">
                        <p><span className="text-[10px] text-[var(--text-secondary)]">Diminta </span><span className="font-semibold">{formatNumber(row.quantity_requested)} {row.unit_code}</span></p>
                        <p className="mt-0.5 text-[10px] text-[var(--text-secondary)]">Diproses <span className="font-semibold text-[var(--text-primary)]">{formatNumber(processed)}</span> · IT: {formatNumber(transferred)} · PR: {formatNumber(purchased)}</p>
                        <p className="mt-0.5 text-[10px] text-[var(--text-secondary)]">Belum Diproses <span className="font-semibold text-[var(--text-primary)]">{formatNumber(unprocessed)}</span></p>
                      </td>
                      <td className="px-2 py-3 text-right text-[11px]">
                        <p>Diterima Baik <span className="font-semibold text-emerald-600 dark:text-emerald-400">{formatNumber(good)}</span></p>
                        <p className="mt-0.5">Rusak/Ditolak <span className={damaged > 0 ? 'font-semibold text-rose-600 dark:text-rose-400' : 'text-[var(--text-secondary)]'}>{formatNumber(damaged)}</span></p>
                      </td>
                      <td className="px-2 py-3 text-right text-[11px]">
                        <span className="font-semibold text-[var(--text-primary)]">{formatNumber(remainingReal)}</span>
                        {deficit > 0 && (
                          <span className="mt-0.5 block text-[10px] font-semibold text-rose-600 dark:text-rose-400">
                            +{formatNumber(deficit)} Defisit Transit
                          </span>
                        )}
                      </td>
                      <td className="px-2 py-3 text-right text-[11px]">
                        <span className={row.real_atp > 0 ? 'font-semibold text-emerald-600 dark:text-emerald-400' : 'text-[var(--text-secondary)]'}>
                          {formatNumber(row.real_atp)}
                        </span>
                        {shortage > 0 && <span className="mt-0.5 block text-[10px] text-rose-500">Kurang {formatNumber(shortage)}</span>}
                      </td>
                      <td className="px-2 py-3"><Badge tone={itemRequestStatusTone(row.status)}>{itemRequestStatusLabel(row.status)}</Badge></td>
                      <td className="px-2 py-3 text-right">
                        <PermissionGuard permission="inventory:item_request:triage">
                          <Button
                            variant="primary"
                            onClick={() => setActiveLine(row)}
                            disabled={!canAllocate}
                            title={!canAllocate ? 'Kuantitas sudah dialokasikan dan menunggu dokumen penerimaan' : undefined}
                          >
                            <ArrowRightLeft className="h-3.5 w-3.5" />
                            Proses
                          </Button>
                          {!canAllocate && (
                            <span className="mt-1 block text-[10px] text-[var(--text-secondary)]">Menunggu Dokumen</span>
                          )}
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
          selectedRows={selectedIds
            .map((id) => rows.find((row) => row.id === id))
            .filter((row): row is TriageLineRow => Boolean(row))}
          busy={bulkMutation.isPending}
          onClose={() => setBulkMode(null)}
          onSubmit={(destinationId, sourceId, notes, devicePicks) =>
            bulkMutation.mutate({ mode: bulkMode, destinationId, sourceId, notes, devicePicks })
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
  selectedRows,
  busy,
  onClose,
  onSubmit,
}: {
  mode: 'PURCHASE_REQUEST' | 'TRANSFER'
  options: NonNullable<Awaited<ReturnType<typeof inventoryApi.itemRequestOptions>>>
  selectedCount: number
  selectedRows: TriageLineRow[]
  busy: boolean
  onClose: () => void
  onSubmit: (destinationId: number | null, sourceId: number | null, notes: string | null, devicePicks: Record<string, number[]>) => void
}) {
  const central = options.central_warehouse ?? options.outlets.find((outlet) => outlet.is_central_warehouse) ?? null
  const [destinationId, setDestinationId] = useState<number | ''>(central?.id ?? '')
  const [sourceId, setSourceId] = useState<number | ''>('')
  const [notes, setNotes] = useState('')
  const [devicePicks, setDevicePicks] = useState<Record<string, number[]>>({})

  const deviceRows = mode === 'TRANSFER' ? selectedRows.filter((row) => row.item_type === 'DEVICE') : []
  const incompleteDeviceLines = deviceRows.filter(
    (row) => (devicePicks[row.id]?.length ?? 0) !== Math.floor(row.quantity_remaining),
  )
  const deviceReady = incompleteDeviceLines.length === 0

  const toggleDeviceUnit = (lineId: string, deviceId: number) => {
    setDevicePicks((current) => {
      const list = current[lineId] ?? []
      return {
        ...current,
        [lineId]: list.includes(deviceId) ? list.filter((value) => value !== deviceId) : [...list, deviceId],
      }
    })
  }

  return (
    <Modal
      title={mode === 'PURCHASE_REQUEST' ? 'Buat Permintaan Pembelian Gabungan' : 'Buat Transfer Barang Massal'}
      description={`${selectedCount} baris triage terpilih akan diproses sekaligus.`}
      onClose={onClose}
      width="max-w-xl"
      footer={
        <div className="flex justify-end gap-2">
          <Button variant="secondary" onClick={onClose}>Batal</Button>
          <Button
            variant="primary"
            disabled={busy || (mode === 'TRANSFER' && !deviceReady)}
            onClick={() => onSubmit(
              mode === 'PURCHASE_REQUEST' ? (destinationId === '' ? null : Number(destinationId)) : null,
              mode === 'TRANSFER' ? (sourceId === '' ? null : Number(sourceId)) : null,
              notes.trim() || null,
              devicePicks,
            )}
          >
            {mode === 'PURCHASE_REQUEST' ? 'Buat Permintaan Pembelian' : 'Buat Transfer Barang'}
          </Button>
        </div>
      }
    >
      <div className="space-y-4">
        {mode === 'PURCHASE_REQUEST' ? (
          <Field label="Cabang Tujuan Permintaan Pembelian" required>
            <DebouncedOutletSelect
              valueId={destinationId}
              onChange={(outlet) => setDestinationId(outlet?.id ?? '')}
              placeholder="Pilih cabang tujuan"
              ariaLabel="Cabang tujuan permintaan pembelian"
              required
              testId="triage-bulk-destination-outlet"
            />
          </Field>
        ) : (
          <Field label="Cabang Sumber Acuan">
            <DebouncedOutletSelect
              valueId={sourceId}
              onChange={(outlet) => setSourceId(outlet?.id ?? '')}
              placeholder="Otomatis per cabang peminta"
              ariaLabel="Cabang sumber acuan transfer massal"
              testId="triage-bulk-source-outlet"
            />
          </Field>
        )}
        {deviceRows.length > 0 && (
          <div className="rounded-xl border border-[var(--border-card)] bg-[var(--bg-app-alt)]/50 p-3">
            <div className="mb-2 flex items-center justify-between text-[11px] font-semibold uppercase tracking-wide text-[var(--text-secondary)]">
              <span>Pilih Unit Perangkat Fisik</span>
              <Badge tone={deviceReady ? 'success' : 'warning'}>
                {deviceReady ? 'Seluruh unit terpilih' : `${incompleteDeviceLines.length} baris belum lengkap`}
              </Badge>
            </div>
            <div className="space-y-3">
              {deviceRows.map((row) => (
                <BulkDeviceUnitPicker
                  key={row.id}
                  line={row}
                  sourceOutletId={sourceId}
                  selected={devicePicks[row.id] ?? []}
                  onToggle={(deviceId) => toggleDeviceUnit(row.id, deviceId)}
                />
              ))}
            </div>
            <p className="mt-2 text-[11px] text-[var(--text-secondary)]">
              Setiap unit dipilih sesuai spesifikasi baris permintaan dan dikunci sebagai dalam perjalanan setelah transfer dibuat.
            </p>
          </div>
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

function BulkDeviceUnitPicker({
  line,
  sourceOutletId,
  selected,
  onToggle,
}: {
  line: TriageLineRow
  sourceOutletId: number | ''
  selected: number[]
  onToggle: (deviceId: number) => void
}) {
  const [searchInput, setSearchInput] = useState('')
  const [search, setSearch] = useState('')
  useEffect(() => {
    const timer = window.setTimeout(() => setSearch(searchInput.trim()), 300)
    return () => window.clearTimeout(timer)
  }, [searchInput])
  const unitsQuery = useQuery({
    queryKey: ['triage-device-units', line.id, sourceOutletId, search],
    queryFn: () => inventoryApi.listTriageDeviceUnits({ line_id: line.id, source_outlet_id: sourceOutletId, search }),
  })
  const units = unitsQuery.data ?? []
  const needed = Math.floor(line.quantity_remaining)
  const complete = selected.length === needed

  return (
    <div className="rounded-lg border border-[var(--border-card)] bg-[var(--bg-surface)] p-2.5">
      <div className="mb-1.5 flex flex-wrap items-center justify-between gap-2 text-[11px]">
        <span className="font-semibold text-[var(--text-primary)]">
          {line.item_name} <span className="font-mono font-normal text-[var(--text-secondary)]">{line.item_code}</span>
        </span>
        <Badge tone={complete ? 'success' : 'warning'}>
          {selected.length} dari {needed} unit dipilih
        </Badge>
      </div>
      <p className="mb-1.5 text-[10px] text-[var(--text-secondary)]">
        {[deviceTypeLabel(line.device_type), line.device_brand, line.device_model].filter(Boolean).join(' · ') || 'Perangkat'}
      </p>
      <div className="relative mb-2">
        <Search className="pointer-events-none absolute left-3 top-1/2 h-3.5 w-3.5 -translate-y-1/2 text-[var(--text-secondary)]" />
        <TextInput
          value={searchInput}
          onChange={(event) => setSearchInput(event.target.value)}
          placeholder="Cari kode, nama, atau nomor seri perangkat..."
          className="pl-8 text-xs"
          aria-label={`Cari unit perangkat ${line.item_name}`}
          data-testid={`triage-device-search-${line.id}`}
        />
      </div>
      {unitsQuery.isLoading ? (
        <p className="text-[11px] text-[var(--text-secondary)]">Memuat unit perangkat...</p>
      ) : units.length === 0 ? (
        <p className="text-[11px] text-rose-500">
          Tidak ada unit dengan spesifikasi sesuai di cabang sumber. Baris ini perlu dialokasikan melalui permintaan pembelian.
        </p>
      ) : (
        <ul className="grid gap-1.5 sm:grid-cols-2">
          {units.map((unit) => {
            const checked = selected.includes(unit.id)
            return (
              <li key={unit.id}>
                <label
                  className={`flex cursor-pointer items-start gap-2 rounded-lg border px-2.5 py-1.5 text-[11px] transition ${
                    checked
                      ? 'border-emerald-500 bg-emerald-50 dark:bg-emerald-500/10'
                      : 'border-[var(--border-card)] hover:border-slate-400'
                  }`}
                >
                  <input
                    type="checkbox"
                    aria-label={`Pilih unit ${unit.device_code} untuk ${line.item_name}`}
                    checked={checked}
                    onChange={() => onToggle(unit.id)}
                    className="mt-0.5 h-3.5 w-3.5 cursor-pointer rounded border-slate-300"
                  />
                  <span className="min-w-0">
                    <span className="block font-semibold text-[var(--text-primary)]">{unit.device_name}</span>
                    <span className="mt-0.5 block font-mono text-[10px] text-[var(--text-secondary)]">
                      {[unit.device_code, unit.serial_number].filter(Boolean).join(' · ')}
                    </span>
                    <span className="mt-0.5 block text-[10px] text-[var(--text-secondary)]">
                      {[deviceTypeLabel(unit.device_type), unit.device_brand, unit.device_model].filter(Boolean).join(' · ')}
                    </span>
                  </span>
                </label>
              </li>
            )
          })}
        </ul>
      )}
    </div>
  )
}

export interface FulfillDraft {
  channel: 'STOCK_TRANSFER' | 'PURCHASE_REQUEST'
  quantity: string
  sourceOutletId: number | ''
  fulfilledItem: SearchItem | null
  substitutionReason: string
  notes: string
  deviceIds: number[]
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
  const [draft, setDraft] = useState<FulfillDraft>({
    channel: 'STOCK_TRANSFER',
    quantity: String(Math.min(line.quantity_remaining, Math.max(0, line.real_atp)) || line.quantity_remaining),
    sourceOutletId: line.default_source_outlet_id ?? central?.id ?? '',
    fulfilledItem: null,
    substitutionReason: '',
    notes: '',
    deviceIds: [],
  })

  const [deviceSearchInput, setDeviceSearchInput] = useState('')
  const [deviceSearch, setDeviceSearch] = useState('')
  useEffect(() => {
    const timer = window.setTimeout(() => setDeviceSearch(deviceSearchInput.trim()), 300)
    return () => window.clearTimeout(timer)
  }, [deviceSearchInput])

  const sourceOutletId = draft.channel === 'STOCK_TRANSFER' ? draft.sourceOutletId : central?.id ?? ''
  const isDevice = line.item_type === 'DEVICE'
  const substituted = useMemo(() => {
    if (isDevice || !draft.fulfilledItem) return false
    if (line.item_type === 'PRODUCT') return draft.fulfilledItem.product_id !== line.product_id
    return draft.fulfilledItem.ingredient_id !== line.ingredient_id
  }, [draft.fulfilledItem, line, isDevice])

  const deviceAvailability = useQuery({
    queryKey: ['triage-device-units', line.id, sourceOutletId, deviceSearch],
    queryFn: () =>
      inventoryApi.listTriageDeviceUnits({
        line_id: line.id,
        source_outlet_id: sourceOutletId,
        search: deviceSearch,
      }),
    enabled: isDevice && draft.channel === 'STOCK_TRANSFER',
  })
  const availableDevices = deviceAvailability.data ?? []

  const toggleDevice = (deviceId: number) => {
    setDraft((current) => ({
      ...current,
      deviceIds: current.deviceIds.includes(deviceId)
        ? current.deviceIds.filter((value) => value !== deviceId)
        : [...current.deviceIds, deviceId],
    }))
  }

  const requestedQuantity = Number(draft.quantity)
  const exceedsCapacity = requestedQuantity > line.quantity_remaining
  const deviceSelectionReady =
    !isDevice ||
    draft.channel !== 'STOCK_TRANSFER' ||
    (draft.deviceIds.length > 0 && draft.deviceIds.length === Math.floor(requestedQuantity || 0))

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
            disabled={busy || requestedQuantity <= 0 || exceedsCapacity || (substituted && draft.substitutionReason.trim() === '') || !deviceSelectionReady}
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
          <MetaItem label="Diminta" value={`${formatNumber(line.quantity_requested)} ${line.unit_code}`} />
          <MetaItem
            label="Diproses"
            value={`${formatNumber(rowProcessedQty(line))} (IT: ${formatNumber(rowTransferQty(line))} · PR: ${formatNumber(rowPurchaseQty(line))})`}
          />
          <MetaItem label="Diterima Baik" value={formatNumber(line.quantity_good ?? line.quantity_delivered ?? 0)} />
          <MetaItem label="Rusak/Ditolak" value={formatNumber(line.quantity_damaged ?? 0)} />
          <MetaItem label="Belum Diproses" value={formatNumber(line.belum_diproses ?? 0)} />
          <MetaItem
            label="Sisa Kebutuhan Riil"
            value={`${formatNumber(line.sisa_kebutuhan ?? 0)}${(line.quantity_deficit ?? 0) > 0 ? ` (+${formatNumber(line.quantity_deficit ?? 0)} Defisit Transit)` : ''}`}
          />
          <MetaItem label="Sisa Kapasitas Alokasi" value={formatNumber(line.quantity_remaining)} />
          <MetaItem label="Real ATP Pusat" value={formatNumber(line.real_atp)} />
          <MetaItem label="Tahap Pengadaan" value={triageStageLabel(line.procurement_stage)} />
          <MetaItem label="Status" value={itemRequestStatusLabel(line.status)} />
        </MetaList>
        {triageDocumentLinks(line).length > 0 && (
          <div className="flex flex-wrap gap-x-3 gap-y-1 rounded-xl border border-[var(--border-card)] bg-[var(--bg-muted)]/30 px-3 py-2 text-[11px]">
            <span className="font-semibold text-[var(--text-secondary)]">Dokumen Terkait</span>
            {triageDocumentLinks(line).map((link) => (
              <Link
                key={link.key}
                to={link.to}
                className="font-mono font-semibold text-sky-700 underline decoration-sky-300 underline-offset-2 hover:text-sky-900 dark:text-sky-300"
              >
                {link.number}
              </Link>
            ))}
          </div>
        )}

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
              max={line.quantity_remaining}
              value={draft.quantity}
              onChange={(event) => setDraft((current) => ({ ...current, quantity: event.target.value }))}
            />
            <p className="mt-1 text-[10px] text-[var(--text-secondary)]">
              Maksimal kapasitas yang belum dialokasikan: {formatNumber(line.quantity_remaining)} {line.unit_code}
            </p>
          </Field>
          {draft.channel === 'STOCK_TRANSFER' && (
            <Field label="Sumber Stok">
              <DebouncedOutletSelect
                valueId={draft.sourceOutletId}
                onChange={(outlet) => setDraft((current) => ({ ...current, sourceOutletId: outlet?.id ?? '' }))}
                placeholder="Pilih gudang sumber"
                ariaLabel="Sumber stok pemenuhan"
                testId="triage-fulfill-source-outlet"
              />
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
                  {draft.channel === 'STOCK_TRANSFER'
                    ? 'Pilih unit fisik yang spesifikasinya sesuai dari cabang sumber.'
                    : 'Pengadaan melalui pemasok; unit didaftarkan ulang setelah penerimaan barang.'}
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

        {exceedsCapacity && (
          <Alert tone="error">
            Kuantitas melebihi kapasitas alokasi yang tersedia ({formatNumber(line.quantity_remaining)} {line.unit_code}).
          </Alert>
        )}

        {isDevice && draft.channel === 'STOCK_TRANSFER' && (
          <div className="rounded-xl border border-[var(--border-card)] bg-[var(--bg-app-alt)]/40 p-3">
            <div className="mb-2 flex items-center justify-between text-[11px] font-semibold uppercase tracking-wide text-[var(--text-secondary)]">
              <span>Pilih Unit Perangkat Fisik</span>
              <Badge tone={availableDevices.length > 0 ? 'success' : 'danger'}>
                {draft.deviceIds.length} dari {formatNumber(Number(draft.quantity) || 0)} unit dipilih
              </Badge>
            </div>
            <div className="relative mb-2">
              <Search className="pointer-events-none absolute left-3 top-1/2 h-3.5 w-3.5 -translate-y-1/2 text-[var(--text-secondary)]" />
              <TextInput
                value={deviceSearchInput}
                onChange={(event) => setDeviceSearchInput(event.target.value)}
                placeholder="Cari kode, nama, atau nomor seri perangkat..."
                className="pl-8 text-xs"
                aria-label={`Cari unit perangkat ${line.item_name}`}
                data-testid={`triage-device-search-${line.id}`}
              />
            </div>
            {deviceAvailability.isLoading ? (
              <p className="text-xs text-[var(--text-secondary)]">Memuat unit perangkat...</p>
            ) : availableDevices.length === 0 ? (
              <p className="text-xs text-[var(--text-secondary)]">
                Tidak ada unit dengan spesifikasi sesuai di cabang sumber. Gunakan saluran Permintaan Pembelian untuk pengadaan perangkat baru.
              </p>
            ) : (
              <ul className="grid gap-1.5 sm:grid-cols-2">
                {availableDevices.map((device) => {
                  const checked = draft.deviceIds.includes(device.id)
                  return (
                    <li key={device.id}>
                      <label
                        className={`flex cursor-pointer items-start gap-2 rounded-lg border px-2.5 py-2 text-[11px] transition ${
                          checked
                            ? 'border-emerald-500 bg-emerald-50 dark:bg-emerald-500/10'
                            : 'border-[var(--border-card)] bg-[var(--bg-surface)] hover:border-slate-400'
                        }`}
                      >
                        <input
                          type="checkbox"
                          aria-label={`Pilih unit ${device.device_code}`}
                          checked={checked}
                          onChange={() => toggleDevice(device.id)}
                          className="mt-0.5 h-3.5 w-3.5 cursor-pointer rounded border-slate-300"
                        />
                        <span className="min-w-0">
                          <span className="block font-semibold text-[var(--text-primary)]">{device.device_name}</span>
                          <span className="mt-0.5 block font-mono text-[10px] text-[var(--text-secondary)]">
                            {[device.device_code, device.serial_number].filter(Boolean).join(' · ')}
                          </span>
                          <span className="mt-0.5 block text-[10px] text-[var(--text-secondary)]">
                            {[deviceTypeLabel(device.device_type), device.device_brand, device.device_model].filter(Boolean).join(' · ')}
                          </span>
                        </span>
                      </label>
                    </li>
                  )
                })}
              </ul>
            )}
            {draft.deviceIds.length > 0 && draft.deviceIds.length !== Math.floor(Number(draft.quantity) || 0) && (
              <p className="mt-2 text-[11px] text-amber-600 dark:text-amber-400">
                Jumlah unit terpilih harus sama dengan kuantitas dialokasikan ({formatNumber(Number(draft.quantity) || 0)}).
              </p>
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
