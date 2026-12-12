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
import type { SearchItem, TriageFilter, TriageLineRow, TriageSummary } from '../inventory/types'
import { MetaItem, MetaList, Modal, Pagination } from '../purchasing/components'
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

  useEffect(() => {
    const timer = window.setTimeout(() => {
      setSearch(searchInput.trim())
      setPage(1)
    }, 300)
    return () => window.clearTimeout(timer)
  }, [searchInput])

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
  }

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
                        <p className="font-mono text-xs font-semibold text-[var(--text-primary)]">{row.item_request_number}</p>
                        <p className="mt-0.5 text-[10px] text-[var(--text-secondary)]">Perlu tiba {formatDate(row.needed_by_date)}</p>
                      </td>
                      <td className="px-3 py-3 text-xs">
                        <span className="font-semibold text-[var(--text-primary)]">{row.item_name}</span>
                        <span className="mt-0.5 block font-mono text-[10px] text-[var(--text-secondary)]">{row.item_code}</span>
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
    sourceOutletId: central?.id ?? '',
    fulfilledItem: null,
    substitutionReason: '',
    notes: '',
  })

  const sourceOutletId = draft.channel === 'STOCK_TRANSFER' ? draft.sourceOutletId : central?.id ?? ''
  const substituted = useMemo(() => {
    if (!draft.fulfilledItem) return false
    if (line.item_type === 'PRODUCT') return draft.fulfilledItem.product_id !== line.product_id
    return draft.fulfilledItem.ingredient_id !== line.ingredient_id
  }, [draft.fulfilledItem, line])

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
                {options.outlets.map((outlet) => (
                  <option key={outlet.id} value={outlet.id}>
                    {outlet.name}{outlet.is_central_warehouse ? ' (Gudang Pusat)' : ''}
                  </option>
                ))}
              </SelectInput>
            </Field>
          )}
          <Field label="Item Pengganti (Opsional)">
            <DebouncedItemSelect
              outletId={sourceOutletId}
              value={draft.fulfilledItem}
              onChange={(item) => setDraft((current) => ({ ...current, fulfilledItem: item }))}
              ariaLabel="Pilih item pengganti"
              placeholder="Biarkan kosong bila sesuai permintaan"
            />
          </Field>
        </div>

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
